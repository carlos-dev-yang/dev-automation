# I04 — 스킬 공급과 CLI·HTTP·MCP

[오버뷰](README.md) · P1 순수 공급 / P2 연결 · 선행 [I00](00-contracts.md), 실행 연결은 [I02](02-kernel.md)·[I03](03-execution-lifecycle.md)

## 1. 분리할 두 부분

`internal/skillset`은 파싱·선택·조합·스냅샷을 담당하며 DB·AgentExecutor를 호출하지 않는다. `internal/api`는 5개 출입구의 공통 서비스로서 권한·mode를 해석해 공급기 또는 커널에 위임한다. CLI·HTTP·MCP는 같은 서비스의 전송 어댑터다.

새 상태 머신이나 작업 큐를 이 패키지 안에 만들지 않는다. standalone guide/read만 필요한 경우 DB·실행기를 초기화할 필요가 없다. managed 호출은 반드시 실행 중인 커널과 연결한다.

## 2. SkillProvider 계약

입력 `SkillQuery`: role, step_kind, project/stack/service_type, channel, workflow/version, grade, context_budget, selection_version, trusted profile reference.

출력 `SkillBundle`: bundle_id/schema_version, selected skill ID/version/content hash, selection reasons, must/should sections, reference manifest, estimated context size, warnings/errors.

선택 순서:

1. `skills/<name>/SKILL.md` frontmatter를 파싱한다. 상태·scopes·stack·서비스 유형·프로젝트 하드 필터를 적용한다.
2. workflow 역할의 필수 core와 명시적 요구를 포함하고 결정론 ranking을 적용한다. 동일 점수는 stable key로 정렬한다.
3. 적용 규칙을 선택하고 알려진 우선순위로 중복을 제거한다. 의미상 충돌이 해결되지 않으면 그 사실을 반환한다. 자연어 규칙의 완전 자동 충돌 해결을 보장하지 않는다.
4. must 전체와 예산 내 should를 조합한다. must 초과는 `bundle_budget_exceeded`이며 silent truncation은 없다.
5. 실제 읽은 bytes와 reference manifest를 hash하고 runtime snapshot으로 확정한다.

mtime cache는 재탐색 최적화에만 쓴다. 계약의 identity는 실제 content hash다. 조회와 스냅샷 도중 파일이 변하면 안정된 읽기를 다시 시도하거나 명시 오류를 반환한다.

운영 SkillProvider 입력은 승인된 Git revision 또는 확정 runtime snapshot의 fs.FS다. 작업 checkout을 그대로 읽어 managed bundle을 만들지 않는다. 같은 저장소에 source와 작업 worktree가 있어도 immutable object/snapshot을 읽으면 허용한다. standalone preview는 변경 중 파일을 볼 수 있지만 unapproved로 표시하고 managed 활성 공급과 구분한다.

## 3. 기존 스킬과 reference

dev는 draft를 포함하고 prod는 official만 선택한다. 섹션 등급 표기가 없는 기존 공식 스킬은 필수 내용이 없다고 추정하지 않는다. 초기에는 본문 전체를 보수적으로 필수로 취급하고, 예산에 안 맞으면 조합/작업 재구성을 요청한다. 공식 스킬을 이 구현 작업에서 무단 개정하지 않는다.

reference는 skill root 내부의 canonical 경로만 허용한다. `..`, 절대경로, symlink 탈출을 차단한다. bundle의 reference ID가 지목한 버전의 내용을 제공한다. 원본이 바뀌었는데 최신 파일을 대신 반환하지 않는다. 필요한 content를 snapshot하거나 hash가 맞는 버전을 읽지 못하면 unavailable이다. 초기 snapshot은 SKILL.md와 references뿐 아니라 assets/scripts 등 스킬 루트의 일반 파일 전체를 제한 안에서 고정한다(파일당 1 MiB, 스킬당 1,024개/16 MiB, catalog 64 MiB). 로컬 symlink는 거부한다. 참조 bytes 제공은 스크립트 실행 권한이 아니며 본문에 모든 파일을 주입하지 않는다.

스냅샷 원본은 Core가 고정한 계약이다. 시작 때 push한 내용과 managed rd_guide가 pull한 내용은 같은 contract hash를 가리킨다. 수신 확인을 규칙 준수 증거로 쓰지 않는다.

### 3.1 ContextAssembler와 실행 입력

I04가 공통 조립을 소유한다. 입력은 고정 계약·역할·bundle·adapter capability·이전 진행/실패/결정 요약이고, 출력은 공통 지시문·비밀정보 없는 MCP 설정·보고 schema 참조·ExecutionInputManifest다. 스키마 원본은 I00/I05, provider별 인자/입출력 렌더링은 I03 어댑터다. 어댑터마다 업무 규칙을 하드코딩하지 않는다.

manifest에 계약/템플릿/조립기/schema/bundle 버전과 입력 snapshot·요약 참조를 연결한다. 실행기가 확인한 실효 model/effort/session/adapter 버전은 관측 기록으로 이어 붙인다. 요청값을 실제 적용값으로 추정하지 않고 unknown/미지원 상태를 보존한다. credential은 실행 때 별도 주입하며 snapshot/로그에 저장하지 않는다. canonical 계약 hash를 먼저 만들고 이를 포함한 최종 입력에는 별도 hash를 쓴다.

작업자 보고는 변경 의도·진행/후보 참조·실행한 검증·알려진 위험을 포함하고, needs_decision에는 질문/선택지/추천/영향을 더한다. 평가자 입력은 인수 기준·후보 변경·필요 증거·기준 변경 보고이며 구현자의 비공개 세션을 전달하지 않는다.

### 3.2 신뢰 출처 활성화

P2 실제 공급 연결 전에 사용자/운영 API `ActivateTrustSource`를 제공한다. 입력은 source kind(settings/skills), project/global scope, 승인된 immutable ref/hash, expected activation generation, 승인 근거·사유다. snapshot 존재·schema/필수 내용·권한을 확인하고 현재 포인터와 activation event를 CAS로 함께 갱신한다. 검증 실패는 기존 포인터를 유지한다. runtime executable/credential/위험 하한의 권한 경계를 이 명령으로 우회하지 않는다.

새 Run은 접수 시 활성 참조를 고정한다. 기존 Run 변경은 명시적 재계획이며 단순 파일 수정·branch 이동·발행만으로 활성화하지 않는다. official 스킬은 기존 PR/사람 검토 규칙을 유지한다. 보호 브랜치 병합을 모든 프로젝트의 필수 조건으로 만들지 않고, 승인된 로컬 snapshot도 허용한다. 발행 승인과 활성화 승인은 같은 사용자 명령에서 묶을 수 있지만 기록과 scope는 구분한다.

## 4. 다섯 출입구와 모드

| 출입구 | assist | managed |
|---|---|---|
| guide | 현재 프로필에 맞는 안내 bundle | 현재 Attempt 계약 조회 |
| read | catalog/reference, 권한 있는 Run/receipt 상태 | 현재 계약 reference, 허용된 자기 실행 상태 |
| check | 승인된 프로젝트 검사 요청, 경로/실행 한도 확인 | 현재 계약의 검사 요청; advisory 결과 |
| submit | 새 사용자 목표 접수 | 현재 Attempt completed/needs_decision 제출 receipt |
| report | 도구·스킬·하네스 제보 | 현재 Attempt와 증거를 연결한 제보 |

mode는 인증 문맥과 토큰으로 검증한다. body에 `assist=true`라고 썼다고 managed 제한을 우회할 수 없다. 승인·취소·재개는 사용자/운영 API이며 worker 도구에 사용자 권한으로 노출하지 않는다.

needs_decision은 report 인박스에만 저장하지 않고 커널 Decision으로 연결한다. 사용자 답변/승인은 worker가 제출할 수 없다. CLI/API로도 결정에 답할 수 있으므로 채팅 구현을 기다리지 않는다.

제보 인박스는 저장만 할 수 있다. 저장됐다는 응답이 개선 Run 생성·실행 승인·스킬 개정을 의미하지 않는다. triage는 권한 있는 별도 명령이다.

## 5. 요청·응답 형태

```json
{
  "schema_version": "v2",
  "command_id": "client-generated-stable-id",
  "project_id": "example-project",
  "payload": { "text": "사용자 원문", "completion_goal": "validated" }
}
```

actor identity는 신뢰하는 transport 인증에서 얻는다. body actor를 그대로 믿지 않는다. external event가 없는 로컬 요청은 caller가 생성한 command_id를 접수 멱등 키로 사용한다. 재전송은 같은 ID, 새 목표는 새 ID다.

성공 응답은 `schema_version, request_id/command_id, result`이고 접수는 `run_id/receipt_id, accepted=true, status`를 포함한다. `accepted`는 접수 의미이며 `done`과 다르다. 오류는 I00의 구조화된 code를 쓴다.

| 상황 | HTTP | CLI | MCP |
|---|---|---|---|
| 조회/검사 결과 | 200 | 결과 JSON; check FAIL은 종료 1 | 구조화 결과; Verdict FAIL 자체는 tool 장애 아님 |
| 비동기 접수 | 202 | receipt JSON, 종료 0 | receipt 결과 |
| 입력·권한 오류 | 400/401/403/404 | 구조화 오류, 종료 2 | tool error |
| stale/멱등/실행권 충돌 | 409 | 구조화 오류, 종료 2 | tool error |
| 미지원·커널 미연결 | 503 + kernel_unavailable 등 | 종료 2 | tool error |

구체 HTTP route는 `/v1/guide|read|check|submit|report`를 유지하고 payload schema_version으로 새 계약을 구분한다. 구버전 상태/DTO와 호환된다고 자동 주장하지 않는다. 신규 상태 조회는 read의 resource_type으로 표현한다. error에 시크릿·호스트 전체 환경을 넣지 않는다.

Run 상태 read는 작업 결과와 I13 finalization 상태·보류 사유·잔여 자원 요약을 함께 제공한다. cleanup status/retry는 사용자 API로만 노출하고 managed worker의 5개 도구에 삭제/재시도 권한을 추가하지 않는다. RetryFinalization은 같은 후처리 effect를 깨우며 새 Run을 접수하지 않는다.

## 6. 조립과 최소 운영

CLI 로컬 guide/read는 SkillProvider만 연결할 수 있다. 이 경우 check/submit·managed 상태 전이는 `kernel_unavailable`다. 5개 출입구 이름은 유지하고 지원 capability를 명확히 표시한다. 성공 stub은 없다.

stdio MCP는 스킬 조회 전용으로 시작하거나 활성 daemon의 API proxy로 연결한다. 실행 가능 MCP마다 별도의 DB/dispatcher를 띄우지 않는다. HTTP와 MCP는 임의 cwd의 설정을 trusted 검사 정의로 채택하지 않는다. 프로젝트 등록 경계에서 확인한 설정을 사용한다.

공식 MCP SDK는 `internal/mcp`에 격리하고 dependency guard를 복원한다. SDK의 구체 메서드·버전은 구현 시 공식 문서와 선택한 버전에 맞춘다. 이 상세안은 프로토콜을 수작업 재구현하라는 지시가 아니다.

## Go 구현 명세

`skillset`은 `fs.FS` 기반 catalog reader·YAML parser·선택/조합 함수로 분리한다. 운영에서는 승인된 불변 snapshot root 또는 Git object 기반 reader, 테스트에서는 fstest.MapFS/임시 디렉터리를 쓴다. 테스트용 in-memory FS만으로 symlink/권한 인수를 끝내지 않는다. 목록은 이름으로 정렬하고 동점 선택 규칙을 명시한다.

선택 cache는 immutable catalog snapshot을 mutex/RWMutex로 교체한다. lock을 잡은 채 파일 전체 읽기·모델 호출을 하지 않는다. mtime은 재탐색 힌트이고 반환 bundle identity는 실제 bytes/hash다. reference 경로는 clean + canonical root 포함 검사로 검증하고, 존재하지 않는 참조·symlink 탈출은 오류다. 같은 사용자 호스트의 모든 TOCTOU 공격 방어를 주장하지 않는다.

`contextassembly.Assemble(Contract, Bundle, Role, Capability, Summary) (InputManifest, error)`는 순수 변환으로 구현한다. template는 Go embed와 text/template로 버전을 관리하고 누락 변수는 오류로 처리한다. 파일 확정은 Evidence/Input store에 위임한다. capability 부족으로 effort/MCP/report 형식을 조용히 버리지 않는다. schema 원본은 domain, provider 인자 변환은 localexec에 남긴다.

API DTO는 api에, net/http handler는 protocol에 둔다. `http.MaxBytesReader` + 엄격 JSON decode + actor 인증 + domain Validate 후 동일 Service 메서드를 호출한다. auth actor는 body의 actor 필드로 덮지 않는다. request deadline은 접수까지만 적용한다. SSE는 event cursor의 권한 scope를 재확인하고 pagination/재연결을 지원한다.

stdio MCP는 SDK adapter→동일 API client로 연결한다. stdout을 SDK 전송 전용으로 유지하고 slog는 stderr로 보낸다. tools/list는 실제 capability를 설명하며 runtime 부재 실행 요청은 kernel_unavailable이다. 공식 SDK 버전별 streamable HTTP/stdio 기능을 contract test하고 수작업 JSON-RPC를 작성하지 않는다.

테스트는 동일 typed request를 CLI·HTTP·MCP 세 경로에 보내 receipt/오류/code 의미를 비교한다. fixture는 권한 다른 actor, 재전송, 오래된 token, 다른 payload, 너무 큰 본문, reference 탈출을 포함한다. template/hash golden은 secret placeholder만 사용하고 운영 credential을 기록하지 않는다.

## 7. 구현 Slice와 인수

| Slice | 작업 | 인수 |
|---|---|---|
| I04-S1 | parser/filter/ranking | dev/prod·project/stack·동점 결정론, 수동 index 없음 |
| I04-S2 | bundle/reference snapshot·ContextAssembler/입력 manifest | T21 템플릿/실효값 출처, 필수 누락·budget 초과·symlink 탈출·읽기 중 변경 거부 |
| I04-S3 | API DTO·mode·권한 | worker의 승인/다른 Run/새 접수 차단, stale token |
| I04-S4 | CLI/HTTP/MCP 동일 service | 5개 출입구 contract test, 오류 매핑·receipt 의미 동일 |
| I04-S5 | check/submit 커널 연결 | T04/T18 assist 공간 충돌·중복 제출·기존 payload 전달 |

frontmatter 검사·스킬 회귀는 fixture를 사용한다. 실제 스킬을 개정했다면 저장소 규칙대로 `bash scripts/validate-skills.sh`를 실행한다. 이 단위 자체는 스킬 개정을 요구하지 않는다.

초기 선택 API의 `RequiredIDs`는 고정 workflow/profile이 제공하며 필수 core를 포함한다. 자동 추가 후보는 `AutoSelect`를 명시한 preview/정책에서만 사용한다. 기본 managed 계약에 모든 역할 일치 스킬을 무조건 넣지 않는다. 섹션 등급이 없는 스킬은 선택된 전체 본문이 필수이고, optional 후보는 본문 전체가 맞을 때만 추가한다. 현재 context budget 단위는 UTF-8 bytes로 명시하며 실제 provider token 수라고 주장하지 않는다.

초기 ContextAssembler의 계약은 `domain.ExecutionContract`로 직렬화해 ExecutionPlan에서 참조한다. `lean/standard/deep`과 별도로 역할별 `RolePolicy`에 model/effort·fresh session·MCP 필요 여부·context bytes 한도를 고정한다. 실행기가 미지원 값을 조용히 버릴 수 없으며 실효 관측은 초기 unknown이다. 계약/템플릿/schema/prompt는 각각 content hash를 갖는다. schema 원본은 `internal/domain/schemas`이고 실제 판정은 기존 domain/kernel 검증기를 거친다. 평가자 요약은 명시 acceptance 자료만 허용하며 private session을 전달하지 않는다.

Worker 출력의 `worker-v2`는 completed와 needs_decision을 구분한다. 생성 스키마는 `schema_version`, `intent`, `summary`, `progress_ref`, `evidence_refs`, `decision`, `artifact` 7개 필드의 단일 객체다. 미사용 decision/artifact는 null이며, 조건부 oneOf/not은 사용하지 않는다. 별도 checks/risks 목록은 생성 입력에서 제외하고 실제 검사 증거는 기존 수집 경로로 유지한다. 상태별 의미 검사는 Go 커널이 수행한다. 후자는 `decision: {question, options, recommendation, impact}`와 `progress_ref`를 필수 맥락으로 제공하며 typed WorkerReport→Submission→Decision 저장에서 같은 값을 보존한다. options는 자유 답변일 때 명시적 빈 배열이며 recommendation은 추천 없음일 때 빈 문자열일 수 있다. completed에 decision을 섞지 않는다. 기존 단독 question 필드와 병렬로 유지하지 않는다.

### 승인 계획과 실행 입력의 연결

`planning.Compiler`는 Run에 고정된 source의 설정과 순수 workflow registry를 해석하여 Plan snapshot 및 역할별 bundle/단계 계약을 EvidenceStore에 확정한다. 계획에는 typed snapshot ref를 두고 기존 `contract_hash/input_ref`와 동일한 계획 identity를 유지한다. 단계별 입력은 해당 단계 계약을 별도 참조한다. 접수 원문 외 payload·첨부 참조·외부 메시지 ID도 원문 snapshot에 포함한다.

`SetPlan`은 이 snapshot과 승인 설정/Run source의 대응을 확인한 뒤 활성화한다. `Claim`/평가자 할당은 DB 밖에서 입력 manifest를 준비하고, 원자적 할당 tx에서 버전·소유·세대·목적을 다시 확인한다. 준비가 실패하거나 그 사이 취소되면 실행권/예산을 발급하지 않는다. 테스트용 lifecycle fake와 production provider를 구분하며 production에서 opaque 문자열 입력을 허용하는 fallback을 두지 않는다.

입력의 `binding`에는 Run/Step/revision/PlanHash/workspace generation/role/purpose/batch를 기록한다. 단계 입력 계약 artifact의 hash와 평가 보고서가 제출할 전체 PlanHash는 별개이며 prompt에서 구분한다. 질문 재개는 명시적인 Decision 답변/진행 참조를 새 세션 입력으로 조립한다. receipt 없이 끝난 불완전 제출도 관측된 이전 Attempt/보고 참조를 기반으로 허용된 1회 마무리를 준비할 수 있다. 역사 증거의 무결성 검증과 현재 adapter의 실행 가능성 검사는 구분한다.

### 현재 Attempt의 guide/read 연결

managed `guide`는 `{"schema_version":"v2"}`로 현재 고정 계약을 요청한다. preview용 guide 선택 필드로 역할·등급·필수 스킬을 다시 고를 수 없다. 응답의 binding/contract/bundle은 worker 시작 입력과 동일하다. managed reference는 응답의 bundle_id와 skill_id/path를 사용하고 최신 catalog로 대체하지 않는다.

HTTP 인증은 operator와 worker를 구분하고, 커널은 token hash로 찾은 현재 Attempt의 Run/계획/Step 또는 batch/기한/회수·취소/Workspace generation을 확인한다. BeginStart가 이미 발급한 토큰은 starting 중에도 읽기를 허용한다. 파일 로딩 후 같은 권한을 다시 확인해 취소 중 반환을 막는다. 이 토큰으로 사용자 run control/admin을 호출할 수 없다.

stdio MCP의 기존 daemon proxy도 같은 API를 사용한다. daemon은 공식 SDK Streamable HTTP `/mcp`도 제공한다. 실행기의 MCP 사용은 runtime `provider.managed_mcp`와 고정 RolePolicy의 `require_mcp`를 모두 명시했을 때 열린다. 데몬 listener 주소를 dispatch 전에 한 번만 binding하며, endpoint 없는 실행이나 live endpoint 재지정은 거부한다. worker advisory check는 아래의 제한된 참고 검사 경로를 사용한다. assist 검사와 평가자 검사는 아직 이 경로를 사용하지 않는다. 평가자 제출은 아래 같은 receipt/회수 경로로 연결한다. report는 아래 저장 전용 인박스로 연결한다.

### managed worker 제출과 회수

worker `submit`은 stable `command_id`와 `payload`의 worker-v2 보고서를 보낸다. caller가 Attempt ID·보고서 artifact ID·PASS 판정을 지정하지 않는다. 커널은 token의 Attempt/프로젝트/plan/generation을 찾고 보고서의 strict schema·크기를 확인한다. 증거 확정/등록 뒤 현재성을 다시 검사하여 receipt·Step submitting·revoke·stop 의도·제출 event를 같은 tx에서 기록한다. HTTP/SDK 응답은 접수만 뜻한다.

프로세스는 BeginStart에서 발급된 토큰으로 부모의 RecordStart보다 먼저 요청할 수 있다. 따라서 starting에서도 제출은 접수할 수 있지만 실제 종료/회수는 handle 관측 후 기존 driver가 담당한다. 토큰의 신원 확인과 행동 권한 확인을 분리해 revoke 뒤 동일 command/payload의 기존 receipt만 반환한다. 새 제출·guide/read·사용자 제어는 허용하지 않는다.

접수 후 종료 신호로 CLI 마지막 보고서 파일이 생략될 수 있다. local executor는 실제 종료 코드·dirty·usage·원본 출력 artifact를 transcript에 보존하고, 커널은 검증한 receipt의 보고서를 후보 입력으로 선택한다. 접수 보고서 유실/불일치는 evidence_unavailable 회수 대기이며 CLI 보고서로 덮어쓰지 않는다. 이 선택은 종료 성공이나 PASS를 만들지 않는다. 후보의 실제 작업 공간/범위·기계 검사·workflow별 인수 기준은 그대로 적용한다. 별도 마무리 Attempt를 무조건 발생시키지 않는다.

### local provider의 MCP 연결 설정

Codex CLI에는 `mcp_servers.rd_harness.url`, `bearer_token_env_var="RD_ATTEMPT_TOKEN"`, `required=true`를 argv의 개별 `-c` 설정으로 공급한다. 토큰 값은 환경에만 있고 argv/config snapshot에 쓰지 않는다. endpoint는 자격정보/쿼리 없는 loopback HTTP `/mcp`로 제한한다. 사용자 설정을 무시하는 기존 실행 옵션을 유지한다. 설정 필드 근거는 [공식 config reference](https://learn.chatgpt.com/docs/config-file/config-reference)다.

실제 OS 테스트용 provider는 공식 MCP SDK client로 현재 bundle을 읽고 보고서를 제출하며 마지막 CLI 파일을 쓰지 않는다. 이 경로의 receipt→회수→결과 전달→runtime 정리를 검증한다. 실제 설치 Codex의 모델 호출·인증·MCP 운용(G2)은 별도이며, helper 통과를 유료 provider 운영 인수라고 표현하지 않는다. MCP가 필수인 정책을 미설정 runtime에서 조용히 파일 출력 모드로 낮추지 않는다.

### 출처를 보존하는 report 인박스

`report`의 payload는 `category`, `summary`, `details`, `claimed_evidence_refs`와 사용자 제보의 선택 `run_id`다. category는 skill/tool/model/process/harness/result/other 중 제보자가 고른 분류이며 원인 확정이 아니다. 본문은 64 KiB, summary는 4 KiB, details는 48 KiB, 주장 참조는 최대 32개로 제한한다. 참조는 파일/URL을 자동 조회하거나 검증 증거로 승격하지 않는다.

인증된 사용자는 자신이 소유한 프로젝트에 제보하며 완료/취소 후 Run도 연결할 수 있다. managed worker는 Run을 지정하지 않고 token에서 현재 Run/Step/Attempt/revision/batch/InputRef를 연결한다. 시작 중/실행 중의 현재·미취소·기한 내 권한과 workspace 세대를 확인한다. `owner`는 프로젝트/Run 소유자이며 `source_kind=user|attempt`와 Attempt ID가 실제 제보 주체를 구분한다.

migration026의 SQLite feedback 원장에 본문과 출처를 저장한다. `(project, user 또는 attempt identity, command_id)`로 멱등 처리하고, 본문이 달라진 재전송은 conflict다. Run에 연결된 경우 원장과 feedback.received event를 같은 tx에 쓴다. 실패하면 receipt를 반환하지 않는다. 토큰 회수 후에는 동일 제보 receipt만 재조회할 수 있으며 새 제보는 거부한다.

응답은 ID와 `status=untriaged`인 저장 기록이다. 제보만으로 Run/Attempt/Decision을 생성하거나 토큰을 폐기하거나 dispatcher를 깨우지 않는다. 스킬·정책 활성화도 하지 않는다. 소유자는 `read {resource_type:"feedback", feedback_id:"..."}`로 원문/출처를 조회한다. 원인 분류·Finding/Proposal·개선 Run·승인은 I09의 별도 후속이다. 공식 SDK/HTTP·CLI proxy는 같은 API 경로를 사용한다.

### 평가자 submit과 공개 MCP schema

managed submit의 보고서 schema는 token이 가리키는 영속 Attempt에서 선택한다. 일반 작업은 worker-v2, batch member는 evaluation-v2를 받는다. 평가 보고서는 해당 role·고정 target·contract hash·현재 batch/revision/generation과 일치해야 한다. 다른 평가자 역할이나 작업자 보고서로 바꿔 제출할 수 없다.

평가자의 보고서 artifact를 먼저 확정하고 권한을 재확인한 뒤 receipt/revoke/stop effect/event만 같은 tx에 저장한다. Step은 verifying, batch는 evaluating이며 이 시점의 receipt는 게이트 판정이나 회수된 report가 아니다. 동일 command/body 재전송은 회수 후에도 같은 receipt이고 다른 본문은 conflict다. 실제 Stop/Collect 이후 원본 CLI output·usage·exit·dirty를 유지하면서 접수 보고서를 유효 output으로 연결한다. A/B 양쪽 회수 및 실제 후보/검사/증거에 대한 기존 판정이 모두 끝나야 PASS가 가능하다.

MCP `tools/list`가 공개하는 rd_read schema에도 feedback_id를 제공한다. 선택적인 Read.guide는 nil일 때 생략하며 null object를 보내지 않는다. 실제 API Request DTO를 공식 SDK의 공개 스키마로 검증하는 회귀 테스트를 두어 HTTP에서만 되는 요청이 MCP 계약에서 누락되지 않게 한다. 검사에는 SDK가 이미 사용하는 jsonschema-go 동일 버전을 재사용한다.


### 작업 중 managed advisory check (`advisory-v1`)

`rd_check`/HTTP·CLI 공통 `check`는 현재 mutable worker의 토큰으로 요청한다. payload는 `{"check_id":"승인된 검사 ID"}`만 허용한다. Run·Attempt·명령·인자·경로·PASS를 호출자가 지정하지 않는다. 현재 Step의 고정 CheckSpec과 입력 증거, Run worktree 소유·generation을 확인하고 기존 effects에 `advisory_check`를 저장한다. 별도 검증 batch·큐·AI 호출은 만들지 않는다. 초기 정책은 **Attempt당 새 요청 3회, Run당 미완료 참고 검사 1개, 회당 승인 timeout·남은 Attempt 기한·30초 중 최소값**이다. 같은 command/check 재전송은 같은 receipt/결과이며 횟수가 늘지 않는다. 기존 요청의 check ID 변경은 conflict다. 이 초기 상한은 별도 모델 비용 예산과 구분하며 향후 승인 정책으로 조정할 때 policy version을 남긴다.

미커밋 작업에서도 실행할 수 있다. 결과의 `advisory=true`와 빈 candidate `target`은 정식 후보 검증이 아님을 뜻한다. `observed_source`는 회수 시점 HEAD/dirty 관측일 뿐 검사 중 전체 파일 내용의 불변 증명은 아니다. `PASS`는 해당 프로세스의 정상 종료 결과이며 Step 인수·최종 gate·정식 검사 재사용을 허용하지 않는다. 정식 RecordCheck와 CheckOutcome 양쪽에서 참고 결과를 거부한다. 최종 committed 후보 검사는 기존 경로로 별도 수행한다.

기존 Run dispatcher 슬롯과 CheckDriver/process 어댑터를 사용한다. 실제 시작 전에 effect executing과 check capture 소유 자원을 같은 tx에 기록하고, 출력 증거 확정 뒤 결과/아티팩트/event를 함께 저장한다. 입력·출력 저장 실패를 성공으로 반환하지 않는다. spawn 불명은 원래 identity를 보존해 회수하며 같은 요청을 다시 실행하지 않는다. 의도 기록 후 Start 전 장애는 partial identity가 전혀 없고 캡처 디렉터리 전체 부재를 실제 관측한 경우에만 `recovered_capture_absent` 오류 증거로 정산한다. marker 하나만 유실된 캡처나 기존 spawn identity는 이 예외에 해당하지 않는다. 정식 검사도 같은 복구 조건을 사용한다. 취소·제출·기한 종료로 권한이 끝난 pending은 실행 없이 cancelled가 된다. 실행 중인 검사는 회수 후 결과를 남기며 미회수 상태는 terminal/정식 검증을 막는다. shutdown/startup drain은 발급된 검사만 회수하고 pending을 새로 시작하지 않는다.

daemon의 한 도구 호출은 최대 20초 동안 결과를 기다린다. 한도 내 완료되지 않으면 pending/executing receipt를 돌려주며 동일 command로 조회한다. 연결 취소는 새 요청이나 실행 취소로 오해하지 않는다. 토큰 revoke 후에도 같은 요청의 기존 receipt만 조회할 수 있다. 최종 후처리는 기존 check_capture 자원 경로에서 참고 결과의 증거를 확인하고 임시 capture만 제거한다. 원본 작업·증거는 보존한다. 이 경로는 임의 셸 실행이나 evaluator의 추가 쓰기 권한을 제공하지 않는다.

### 상태 조회의 일관된 스냅샷

`InspectRun`/status는 Run·skill_review·GateFailure·복구/활성화 차단·열린 질문·후처리 상태를 같은 SQLite transaction에서 읽는다. 정상 dispatcher가 revision/version을 전진시켰다는 이유만으로 조회가 서로 다른 시점의 레코드를 섞거나 conflict를 반환하지 않는다. 이는 읽기의 일관성 계약이며 실행/재개 권한이 아니다. 쓰기 명령은 현재 version·후보·소유를 기존 CAS 경계에서 다시 확인한다. 전체 race에서 관측한 개발 중 status conflict를 결정론적 version 전진 반례로 고정하여 교정했다.
