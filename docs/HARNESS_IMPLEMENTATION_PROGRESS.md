# 하네스 구현 진행 기록

[구현 계획](HARNESS_FEEDBACK_IMPLEMENTATION.md)을 기준으로 마지막 checkpoint와 Git 상태를 대조한다. 아래 V2.4·R1–R6 기록은 각 시점의 근거다. 이후 진행은 관련 F 번호와 연결한다.

## R1–R6 당시 실행 지침과 상태

- 메인 에이전트가 구현. 서브에이전트 없음. 주요 phase별 읽기 전용 리뷰는 별도 채팅.
- 테스트 선작성→핵심 Red→구현→지정 시나리오 확인→작은 커밋. 기능 checkpoint에서 범위 리뷰, 전체 구현 종료 후 full 1회. 리뷰/동일 교정 실패 상한 3/3은 현재 리뷰 스킬을 따른다.
- 현재: R1–R6의 첫 지원 제품 경로를 구현했다. Replay child Run/실제 증거 수집, skills/settings 발행·적용·원래 Run 재개, 경량 요청 제안, 유한 계획 재구성/원격 재승인을 연결했다. 최종 검증은 마지막 checkpoint와 [결과 보고서](HARNESS_R1_R6_COMPLETION_REPORT.md)를 따른다. 범용 코드 Replay·외부 효과 대체·실제 provider 운영 인수는 완료로 표시하지 않는다.
- Go 단일 런타임/필수 validator를 사용한다. Node validator는 C5에서 제거했다. 선택적 과거 프로젝트 연결 스크립트는 필수 경로 밖에 남아 있다.
- 운영 DB·활성 source·운영 바이너리는 변경하지 않는다. 사용자 승인에 따라 개발 브랜치의 기존 기준을 먼저 push했으며, 검증한 구현을 같은 브랜치로 반영한다.

## 초기 단계의 당시 완료 근거

아래 표는 초기 phase 기록이며 현재 상태는 마지막 checkpoint와 Git을 대조한다.

| 단계 | 상태 | 핵심 검증 |
|---|---|---|
| 준비 | 완료 | 스킬 영속화, guardrail, 설계 기준 커밋 |
| P0 / I00 | 기본 계약·리뷰 교정 완료, DTO/포트는 소비 단위에서 확장 | 전이·후보/증거·취소 우선·goal·검증 fan-in 순수 계약 |
| P1 / I01~I05·I13 fake | 진행 | 실제 SQLite 접수/claim/CAS·예산·재시작·결정·증거·후처리 |
| P2 / I03~I07·I13 | 부분 구현 | 프로세스/워크트리/스킬/CLI·HTTP·MCP·실제 provider/머지 capability별 검증 |
| P3 / I08 | 로컬 daemon 연결·G3 핵심 시나리오 인수 | 실제 Git/SQLite/OS helper의 두 Slice→실패 교정→최종 A/B→로컬 통합/정리; 실제 외부 모델 운영·계획 gate 실패 재계획은 후속 |
| P4 / I09 | 조사/제안·정제 사례·고정 비교 계획·승인 후보 계획 연결 | 실제 SQLite·HTTP의 제보/검토·다대다 제안·정제 Case·선택/반복 계획, 정리 완료 뒤 실행 출처 복원·순수 기대값 비교·개선 접수/계획/상위 예산; 후보 실제 daemon·validator·A/B·상위 정산 인수; Replay 실행·승인 발행은 후속 |
| P5 / I10 | binding·공통 접수/제어·제한된 이벤트 구독 | 버전 연결/해제·원문/첨부/외부 메시지 보존·단일 Run/receipt tx·HTTP 관리 경로. 같은 Run 답변/취소·메시지 kind 공유·owner 이벤트 page/SSE/daemon drain·발신 claim/관측 원장. 실제 Telegram HTTP adapter·명시 dispatch·선택적 daemon 조립. 명시 수신 driver·유한 backoff·선택적 daemon 수신·상태 알림 집계·선택적 daemon 자동 발신/join. 현재 질문 preview·정확한 자유 답변 안내. 실제 거절 receipt 기반 안내와 공용 발신 한도. 자연어·운영 인수는 후속 |

## 검증·설계 교정·리뷰 이력

순수 계약과 임시 실제 SQLite 시나리오는 검증했다. 제품/실제 provider 운영 검증은 아직 없다.

## 당시 다음 작업 (R1–R6 착수 전)

현재 원격 목표/merge·Go validator의 C1~C5는 종료했다. 다음 제품 checkpoint는 R1 실제 Replay 실행이며, 이후 R2 승인 발행 → R3 적용/원래 Run revision 재개를 연결한다. R4 자연어 분류, R5 실패 계획 재구성, R6 확인된 실패 쓰기의 유한 재승인도 남아 있다. [회고의 잔여/책임 표](archive/harness/v2.4/HARNESS_IMPLEMENTATION_RETROSPECTIVE_2026_12_09.md#2-남은-작업과-미진행-이유)를 따른다. 로컬 구현을 외부 운영 승인 대기로 표현하지 않는다.

현재 스킬 적용 보강은 [작업 로그](archive/harness/v2.4/HARNESS_SKILL_APPLICATION_LOG_2026_12_09.md)에 별도로 기록한다. 검증 도구/테스트/상태 문서 교정이 위 제품 기능의 완료는 아니다. 과거 하단 이벤트의 “후속”은 당시 상태이며 현재 순서는 이 절이 기준이다. 운영 DB 이전·유료 provider·실제 원격 변경은 별도 운영 인수다.

### 준비 완료

- 설계·스킬 기준 커밋: `8a23a32`.
- `impl-design-driven`: 저장소 23개 스킬 검증 및 skill-creator quick_validate 통과. quick_validate의 PyYAML은 `/tmp` 전용 venv에만 설치했다.
- 경계 반례 Red: domain의 database/sql import가 기존 lint를 통과함을 확인.
- Green: domain SQL, 직접 exec 우회는 거부하고 process/spawn 경계만 허용하는 실제 lint fixture 통과.
- 기존 lint에 nilerr/nolintlint·domain/core/workflow depguard를 보강. G204 전역 제외를 spawn 한 파일로 축소. 전체 static 때만 boundary fixture 실행.
- 기존 공식 구현 스킬의 매 Slice full/중단 규칙보다 이번 사용자 지침(phase 검증·설계 결함 교정)을 우선한다. 공식 스킬 원문은 변경하지 않음.

### P0 공통 계약 첫 구현

- Red: domain 테스트만 작성한 상태에서 구현 부재로 실패. Attempt/goal 추가도 테스트 선작성 후 undefined API 실패 확인.
- Green: 취소 우선/terminal 재활성 금지, work 마무리 1회/gate 무worker, unknown 실행 관측 선행, PR/merge 목표 구분, commit/artifact A/B·증거·coverage·CRITICAL, 예산/unknown 정산 시나리오 통과.
- `bash scripts/verify-go.sh full`: lint/실제 경계 반례/vet/race/build/JSON fuzz 통과. executable 없음으로 smoke 미대상.
- 설계 대조: 도메인은 순수 계약만 소유. SQL/실제 증거 검증/실행 권한의 진실값은 후속 커널/어댑터가 구성한다. 순수 테스트 통과를 실제 실행 보장으로 표시하지 않음.
- 다음: 확정 커밋 독립 리뷰, I01/I02 실제 SQLite 접수·claim·결정·취소·검증 주기. 세부 DTO/포트는 호출자가 생기는 Slice에 추가.

- P0 커밋: `db2a2ff`. 독립 리뷰 채팅: `01a250f8-6514-7733-8247-ce46ae2331d9` (host `local`), 읽기 전용·확정 커밋 기준. 이후 phase도 이 채팅에 인계. 리뷰 결과는 wait_threads로 수집한다.

### P0 독립 리뷰 교정

- 리뷰 지적 3건 모두 수용: JSON case alias 덮어쓰기, waiting→planning 미해소 우회, gate ready→verifying 실행권 누락.
- `TestReviewRegressionsCannotBypassAcceptanceOrWait` Red에서 세 반례 모두 재현, 교정 뒤 domain 테스트 Green.
- wire key는 소문자 snake_case로 고정해 encoding/json의 case-insensitive alias를 거부하도록 I00도 명확화했다. 기존 판정/상태 기준을 낮추지 않음.

### P1-A 접수 저장

- modernc.org/sqlite v1.64.0 고정(최소 Go 1.26.0, 현재 module 1.26.3 유지). SQL/driver는 adapter 밖에 노출하지 않음.
- Red: 실제 SQLite+kernel 접수 테스트 선작성 후 미구현 import 실패. Green: 8개 동시 재전송→한 Run/한 event, 변경 본문 conflict, DB 재오픈 후 원문/payload/첨부 유지, 중간 오류 rollback.
- 파일 DB WAL/FULL/foreign_keys, 연결 수 1, tx 기한/제한 busy 재시도. tx는 짧은 쓰기 예약을 위해 driver의 immediate 방식을 사용하며 외부 I/O는 없음.
- 실제 app singleton·인증·워크플로우/실행은 아직 미연결. P1 전체 완료 아님.


### P1-B 실행권/취소

- 테스트 선작성 Red 후 claim 구현. 두 요청 중 한 요청만 reservation/예산/Attempt/start effect를 함께 저장한다. claim은 SQLite 조건 확인으로 결정하며 메모리 락을 원본으로 쓰지 않음.
- 취소 actor 확인·멱등 intent·token 폐기와 stop effect, 취소 후 ready 조회 및 직접 claim 차단.
- 실제 SQLite/race 집중 검증. schema 확장으로 migration fixture가 여러 행을 한 키로 바꾸던 테스트 오류를 교정하고 unknown migration을 사전 거부하도록 명시화.
- 아직 gate 발급/실제 실행/제출은 미연결. 미지원 gate를 worker로 실행하지 않고 명시 오류로 남김; 다음 Slice에서 같은 커널의 검증 행동으로 구현.

### P1-C 제출·결정·회수

- receipt를 stop 이전에 영속 저장하고, token 폐기 후 동일 요청의 receipt를 반환한다. payload 충돌·stale 권한은 거부한다.
- dirty 질문은 finalizer 없이 같은 Run에 보존하고 답변 후 새 Attempt로 재개한다. 불명 spawn은 workspace를 차단한다.
- 시나리오 Red→Green: 정리 실패 중 답변 저장 후 회수 복구가 재개되지 않던 전이 누락을 교정. I00에 동일 Attempt의 blocked→submitting 회수 복구를 명시했다.
- 취소 중 회수 실패 반례에서 stopping→waiting 전이 오류를 재현. stopping/cancel intent를 유지하며 cleanup blocker만 기록하도록 교정했다. 정상 경로와 취소 모두 필수 정리 전 workspace 재사용 불가.
- 집중 SQLite/race 및 lint 검증. 제출/회수는 내부 관측 API이며 실제 OS·증거 파일 검증은 다음 단위에서 연결한다.

### P1-D 증거 파일 기반

- evidencefs 핵심 시나리오 테스트를 먼저 작성해 미구현 Red 확인. 실제 임시 FS에서 같은 내용 dedup, bounded Stage 실패 시 임시 파일 제거, Stage 변조·확정 파일 변조/소실·경로 탈출 거부 Green.
- runtime root의 os.Root 안에서 전용 tmp/objects만 접근. SHA-256·크기 확인 후 exclusive hard link로 확정하여 기존 객체를 덮어쓰지 않는다. file/디렉터리 Sync 오류는 반환한다. Read도 매번 내용 검증.
- I05의 rename 예시는 동일 FS에서 no-replace 보장을 갖는 link→dir sync→tmp 제거로 구체화했다. 전원 장애/공유 FS 전체 보장은 주장하지 않으며 DB 연계는 다음 단위다.

### P1-E 후보·자동 마무리 한도

- 핵심 시나리오 선작성 Red 후, 종료된 현재 Attempt의 후보/manifest/보고서만 DB에 채택하는 경로 구현. 실제 evidencefs Verify 후 artifact/candidate를 같은 tx에 기록한다.
- dirty/필수 보고 누락은 같은 Step의 submission_finalize 최대 1회. 횟수 증가·예산 예약·Attempt·start 의도는 Claim tx에서 함께 확정한다. 새 Service로 재개해도 한도가 되살아나지 않음.
- 두 번째 incomplete와 소유 불명은 질문을 남기고 worktree를 보존한다. 예산 부족은 budget 대기. 이 후보 API는 trusted workspace 관측 경계이며 worker 제출을 후보 진실로 사용하는 공개 API가 아니다.
- 실제 Git 관측·검증 batch/A/B·최종 수락은 아직 미연결. 현재 P1 전체 완료 아님.

### P1-F 검증 배치·독립 평가

- 테스트 선작성 Red 후 evaluation_batches·check effect·평가 Attempt를 연결. 후보·계약·역할·검사 정의를 배치에 고정한다. 기계 검사 완료 전 A/B 발급 불가, 각 평가의 별도 Attempt/토큰/종료·회수/예산을 기존 경로로 처리한다.
- SQLite+실제 evidencefs 시나리오: 정상 checks→A/B→수락, A만 도착하면 대기, 수락 직전 취소·증거 삭제·후보 변경은 수락 차단, B schema 오류는 ERROR, 소스 변경 기계 검사는 ERROR 및 A/B 발급 차단. 관련 테스트/lint Green.
- 이 단위는 Step 판정까지다. 다음 Step/독립 gate·terminal/I13 후처리·실제 CheckRunner/OS는 다음 단위에서 연결한다. P1 전체 완료 아님.
- 별도 리뷰 채팅에 83ee6c8..91f2269를 전달했다. 이전 단위의 저장 JSON 크기·unknown 비용·artifact 본체·결정 후 행동·process_unknown 복구 지적 5건을 수신했으며 다음 교정 단위에서 재현·수용한다.

### P1 독립 리뷰 5건 교정

- 고정 범위 83ee6c8..91f2269의 지적 5건을 모두 수용. 리뷰 자체는 정적 검토였고 메인에서 `TestReview*` 반례를 작성해 전부 Red 재현했다.
- 저장 JSON의 EncodeStrict를 모든 SQLite JSON 쓰기에 적용해 읽기 한도와 일치. JSON escape로 커진 본문도 커밋 전 거부한다.
- StartOutcome을 영속화하고 unknown 호출 예약은 유지. 종료 관측 후 process_unknown과 cleanup_required를 동일 회수 복구에 연결. 평가 Attempt의 정리 복구도 집중 시나리오로 추가했다.
- artifact 후보 Body의 ID/hash/내용을 검증하고 DB에 등록하며, 검증 시작/수락 시 다시 확인한다.
- 결정 답변의 `decision_resume` 목적을 영속 기록. 자동 finalizer 횟수는 유지하면서 명시적 사용자 범위로 후속 실행을 허용한다.
- 다음: 다음 Step/독립 gate·terminal과 후처리 의도, dispatcher/재시작, 이후 P2 실제 OS·Git·스킬/인터페이스.

### P1-G terminal·후처리 트리거

- 정상 검증→done과 취소→cancelled 시나리오를 먼저 작성. 현재 Attempt 전부 종료/필수 회수·실제 로그/보고/후보 증거 확인 후 terminal을 기록한다. synced/pr_ready/merged는 Integration 연결 전 명시 미지원이며 supplied boolean으로 통과시키지 않는다.
- terminal 상태·고정 정리 정책·post_run_finalize unique effect·요약·event를 같은 tx로 기록. DB 실패를 finalization 삽입 지점에 주입하면 Run 전이도 rollback. 파일은 orphan으로 남으며 거짓 완료가 없다.
- 새 Service의 FinishRun 재전송에도 후처리 의도는 하나. 취소된 Step과 미발급 작업 효과를 함께 정리한다. 기존 결과와 후처리 pending은 별도 상태다.
- 집중 테스트와 lint 통과. 실제 자원 보존/폐기와 post_run effect 실행은 아직 다음 단위이며 잔여물 정리 완료를 주장하지 않는다.

### P1-H 순차 진행·독립 gate

- 선행 Step 수락 전 다음 Step을 ready로 만들 수 없는 시나리오 Red 후 구현. 순서가 고정된 현재 계획의 다음 Step만 전진한다.
- gate는 직전 수락 후보/증거를 이어받아 같은 검증 배치 경로로 들어간다. Claim으로 worker를 발급하지 않고, Workspace/현재 revision/선행 수락을 다시 확인한다.
- 실제 SQLite에서 work fast→gate full→Run done, 전체 worker Attempt 1개 유지 시나리오 및 기존 A/B 시나리오 통과. lint Green.

### P1-I 실행 드라이버·중간 주요 검증

- AgentExecutor의 Start/Observe/Stop/Collect 포트와 공통 ExecutionDriver를 연결. Start 권한 저장 뒤 취소가 도착해도 새 관리 context로 실제 종료/회수를 수행한다. 작업 context 취소를 정리 취소로 전파하지 않는다.
- fake 경계 시나리오: 시작 직후 취소→한 번 Stop/Collect→cancelled, starting 기록 뒤 재시작→Observe(unknown)→종료 관측→동일 Attempt 회수·unknown 예산 유지, 미시작 allocation 취소→호출 0회. 코드 미구현 Red 후 Green.
- `absent_confirmed`는 현재 부재이며 과거 미실행의 증거가 아니다. 별도 NotStartedConfirmed 관측만 0회 정산으로 사용한다. exit code도 known/unknown으로 저장한다.
- `bash scripts/verify-go.sh full`: 실제 lint 경계 fixture, lint/vet/race/build/JSON fuzz 통과. 아직 main 없음으로 smoke 미대상. 현재까지 동작은 실제 SQLite/FS와 fake executor 경계이며 실제 OS/provider 보장이 아니다.

### 중간 설계 대조와 남은 연결

| 설계 의도 | 현재 근거 | 후속 구현 전 열지 않을 경로 |
|---|---|---|
| 동일 Run·원자 실행권 | 접수/claim/취소 경합·실제 DB 재조회 | 공개 API·프로젝트 등록/인증 연결 전 외부 실행 |
| 작업 자율성·유한 마무리 | dirty 질문·1회 finalizer·명시적 decision_resume | 범용 무한 재시도 없음 |
| 고정 후보·증거·독립 판정 | 파일 Verify·batch·check·A/B·terminal 재확인 | 실제 Git 관측/별도 프로세스는 P2 |
| 종료와 비용 불명 보존 | StartOutcome·회수 복구·unknown 예약 | token/금액 ledger 및 실제 계측은 추가 필요 |
| 완료 후 별도 정리 | terminal+post_run effect atomic·중복 방지 | resources 소유/보존/삭제·유한 관리 retry는 미연결 |
| 입력/스킬 고정 | 현재 내부 Plan/InputRef 참조 | I04 snapshot/ContextAssembler 검증 전 실제 provider 실행 금지 |
| 하나의 dispatcher | 공통 kernel 발급/driver API | 주기 조회·NextAction·지속 재시도 정책은 다음 단위 |

P1 전체/G1 완료를 아직 선언하지 않는다. 다음 우선순위는 관리 retry·resource/usage 영속 범위와 dispatcher 연결, 이어 P2 process/workspace/skillset/api다.

### P1-J 유한 관리 재시도

- 회수 실패를 서비스 재생성 후 반복하는 시나리오를 선작성. 기존 effect에 execution_tries/management_deadline/next_eligible_at을 영속화했다.
- Stop/Collect는 최초 1회+자동 재시도 1회, 30초 관리 구간, 1초 backoff. 새 서비스/daemon 복구로 횟수를 초기화하지 않는다. 예산과 별도로 관리하며 한도 소진 시 기존 blocker·소유 공간을 유지한다.
- 재시작의 진행 중 Stop/Collect는 같은 소유 identity의 멱등 관리만 재개하고 이전 시도 비용을 유지한다. Stop은 먼저 Observe한다. 임의 외부 Operation으로 이 복구를 확대하지 않는다.
- 집중 테스트/lint 통과. 새 리뷰 범위 91f2269..1923d1b에서 평가자 dirty 판정 누락·exited 평가 보고서 연결 누락·취소 후 check 회수 차단 3건을 수신했다. 다음 교정 단위에서 각각 반례를 재현한다.

### P1 두 번째 독립 리뷰 3건 교정

- 리뷰의 평가자 소스 변경·평가 보고 연결 유실·취소된 checker 회수 불가를 모두 수용. 정상 코드 흐름을 사용한 Red 시나리오 4개(evaluator_dirty/report_gap/delayed_cleanup/cancelled check)에서 재현했다.
- 평가자의 dirty 관측은 batch.source_changed로 보존하고 ERROR 처리한다. 동일 HEAD라는 이유로 source 변경을 무시하지 않으며 terminal도 이를 재확인한다.
- 평가 Attempt의 exited·OutputRef와 batch member 보고 참조를 같은 tx에 저장한다. 다른 역할의 cleanup 대기/취소 중에도 결과 수집은 허용하고, 과거 exited 미연결 기록은 기존 artifact로 복구한다. AI 재실행 없음.
- RecordCheck는 기존 issued effect의 종료·증거를 취소 이후에도 기록한다. 수락/후속 발급은 기존 activeBatch 권한에서 여전히 거부한다.
- 집중 시나리오와 lint Green. immutable 후보 검증과 실행 종료 관측/권한은 서로 다른 계약으로 유지한다.

### I04-S1 스킬 catalog·선택 기반

- dev/prod·project/stack 하드 필터, 필수 본문 budget 초과, 고정 reference, 실제 symlink 탈출 반례 테스트 선작성 후 구현. `Parse` fuzz 약 19만 입력 및 실제 저장소 catalog 로드 통과.
- frontmatter는 YAML 조직의 유지보수 안정 API `go.yaml.in/yaml/v3 v3.0.6`으로 파싱한다. [공식 API](https://pkg.go.dev/go.yaml.in/yaml/v3), [유지보수 정책](https://github.com/yaml/go-yaml). 기존 Node 검증기/AGENTS 필수 명령은 대체하지 않았다.
- 이름/내용/상태·버전·scope를 확인하고 duplicate/alias/deep YAML·한도 초과를 거부한다. 로컬 읽기는 skill별 os.Root 경계, 메모리 catalog는 읽은 bytes를 복사해 참조 원문을 고정한다.
- workflow RequiredIDs가 기본 선택을 결정한다. 자동 후보 추가는 AutoSelect 명시 시에만 하며 project→stack→core/이름 순서로 결정한다. 관련 없는 스킬이 모든 작업에 자동 유입되지 않는다. 필수 본문은 자르지 않고 optional skill은 전체 단위로 제외 이유를 남긴다.
- 아직 승인 snapshot 활성화·ContextAssembler·공개 CLI/MCP 연결 전이다. mutable checkout preview를 managed 승인 공급으로 표시하지 않는다.

### I04 첫 Go CLI·공통 API

- CLI 테스트 선작성 Red 후 typed 공통 API와 standalone guide/read 연결. 원문 요청은 stdin/파일 strict JSON, 결과는 JSON stdout, runtime 미연결 명령은 구조화 kernel_unavailable/종료 2다.
- 전송 인증 문맥의 worker token은 body로 assist로 낮출 수 없다. CLI도 RD_ATTEMPT_TOKEN이 있으면 managed 경계를 유지한다. 조회만을 위해 DB/dispatcher를 초기화하지 않는다.
- 첫 main과 함께 scripts/smoke-harness.sh를 추가. 실제 임시 바이너리로 guide·catalog read·실행 미지원 확인. `bash scripts/verify-go.sh full`에서 lint/vet/boundary/race/build/두 fuzz/실제 smoke 모두 통과했다.
- harness/README와 오버뷰를 현재 부분 구현 상태로 맞췄다. CLI 성공을 전체 하네스 운영 가능으로 표시하지 않는다.

### 세 번째 독립 리뷰 교정

- 고정 범위 1923d1b..1ac3e74의 두 지적을 모두 실제 Red로 확인했다. 관리 timeout 뒤 evidence blocker 유실과 재시도 정체, 스킬 assets 의존 누락이 재현됐다.
- Stop/Collect 호출 후 결과 저장과 effect 종료 기록은 각각 새 유한 context로 수행한다. 외부 호출 5초 한도를 넘겨도 실패와 기존 재시도 횟수는 남는다. 정상 reconcile에서 남은 1회 재시도로 회수가 끝나는 테스트 Green.
- 스킬 루트 일반 파일 전체를 제한 내 snapshot/hash에 포함한다. assets 변경은 bundle ID를 바꾸며 이미 제공한 bundle 내용은 유지된다. 경로 이탈·symlink는 거부하고 파일을 실행하지 않는다.
- 집중 테스트/lint 통과. I03/I04에 구현 결정을 반영했다. OS 프로세스 primitive는 다음 별도 커밋으로 검증 중이다.

### I03 실제 macOS 프로세스 primitive

- 실제 /bin/sh·sleep으로 출력 제한/exit 7, 프로세스 그룹 종료, 잘못된 birth identity 거부, 저장 marker 재조회, deadline, 요청 취소 후 종료·회수 시나리오를 먼저 작성했다. 초기 macOS PID 조회 EIO와 종료/출력 flush 경합을 실제 Red로 확인 후 교정했다.
- exec.Command는 process/spawn.go 한 곳만 사용한다. argv 분리, 별도 process group, bounded stdout/stderr, WaitDelay, 임시 marker와 원자 갱신, PID+OS 시작 시각 확인을 적용한다. 동일 operation은 재시작하지 않는다. Lookup의 부재는 과거 미실행 증거가 아니다.
- Stop은 검증한 그룹과 시작 식별이 일치하는 자식만 종료한다. leader 소멸 뒤 미확인 자식·spawn 기록 공백·회수 파일 불명은 unknown/blocked로 남긴다. 임의 daemonized 자식/호스트 모든 자원 정리 보장은 없다.
- 집중 race·lint Green. 이 OS provider는 현재 darwin만 구현했다. Linux/Windows 지원과 실제 AI provider 연동을 완료로 표시하지 않는다. Run은 trusted Git/check용 유한 명령 실행이며 workflow/retry 정책을 소유하지 않는다.
- 다음: 실제 Git identity/stable_view/Run worktree, immutable 입력/공급 활성화, kernel·dispatcher 연결. 운영 runtime에는 접근하지 않았다.

### 프로세스 독립 리뷰 교정

- 1ac3e74..b3f779e의 spawn 후 marker 저장 실패·nil Env 상속 두 지적을 수용했다. 내부 영속 writer 장애 주입과 무해한 부모 환경변수로 두 실패를 실제 Red 재현했다.
- Run은 spawn 이후 오류에서 소유 identity가 있으면 새 유한 context로 Stop/Collect한다. 실패/unknown 반환에도 ExecutionError에 원래 핸들을 보존한다. 미확인 identity는 무작정 signal하지 않는다.
- nil Env도 명시 빈 환경으로 정규화한다. 환경 허용 목록은 실행 어댑터가 구성한다. PID 식별자는 환경·로그에 운영 비밀을 추가하지 않는다.
- 실제 process/Git 집중 race와 lint를 실행했다. Git adapter 신규 파일은 별도 단위로 커밋한다.

### I03/I07 Git 관측·유한 명령 경계

- 실제 임시 Git 저장소에서 stable ref→OID, dirty/index·untracked 관측, ignored 별도 목록, 공통 repository identity와 Run branch worktree, 사용 중 ref 삭제 거부 및 expected-old CAS 삭제를 선작성했다.
- 실제 Red에서 full branch ref를 worktree add에 넘기면 detached가 되는 Git 동작과 ignored 데이터가 기본 worktree remove로 삭제되는 동작을 발견했다. branch 생성 입력을 구분하고 dirty/ignored/다른 common-dir이면 제거를 거부하도록 교정했다.
- 모든 Git 호출은 process primitive의 명령/argv/출력 제한을 사용하며 ambient GIT_*·global config·credential을 상속하지 않는다. 현재 로컬 명령만 제공한다. 등록된 repo config 자체를 악성 입력 sandbox로 취급하지 않는다.
- 집중 실제 Git/process race·lint Green. 저수준 effect는 소유권/보존/승인 판정이 아니며 아직 API에 노출하지 않았다. DB resource와 workspace provider의 소유·보존 연결 후에만 자동 정리를 활성화한다.

### P1/I03 workspace 생성·소유 원장

- Run 전용 worktree를 다른 Run이 빌리는 반례와 생성 도중 취소·unknown 이후 늦은 관측 시나리오 선작성 후 구현.
- created_for_run_id는 현재 reservation owner와 분리한다. 이전 owner가 없는 기존 unbound Run worktree는 자동 채택하지 않는다. 테스트 fixture도 실제 생성 소유자를 지정하도록 맞췄다.
- PrepareWorktree는 blocked workspace·prepare_workspace effect·exclusive/post_run resource를 같은 tx에 만든다. 실제 호출 전 Begin으로 발급하며, 실패 불명은 동일 resource/effect에 unknown으로 보존한다. 확인된 늦은 결과는 취소 이후에도 수집하되 Run을 재활성화하지 않는다.
- 실제 SQLite 시나리오·lint Green. 현재 spec은 내부 trusted 등록 해석 결과만 허용하는 경계이며 외부 요청에서 경로/소유 token을 직접 받는 API는 없다. 실제 Git provider·프로젝트 등록 연결은 다음 단위다.

### I03 Run worktree 실제 provider·복구 driver

- 실제 임시 Git에서 원본 checkout dirty 보존, committed base에서 Run branch/worktree 생성, 고정 소유 marker 재관측, 다른 token 거부, 기존 외부 branch·부분 생성 재시도 거부 시나리오 Red→Green.
- provider marker는 worktree 밖 runtime에 저장한다. branch_pending→tree_pending→ready의 증거와 exact spec을 유지한다. 경로·common-dir·branch·Git worktree 등록·owner token이 맞아야 Inspect가 성공한다. 디렉터리 이름만으로 소유를 부여하지 않는다.
- WorkspaceDriver는 SQLite 발급 후 I/O를 수행하고 새 유한 context로 결과/unknown을 저장한다. 재시작 복구는 ObserveCreated만 호출하며 Create를 반복하지 않는다. 실제 확인 전 계속 blocked다.
- focused 실제 workspace race, kernel 복구 시나리오, lint 통과. stable_view·프로젝트 등록·결과 보존/최종 폐기는 후속 단위이며 현재 자동 삭제 기능은 열지 않았다.

### 실제 실행/작업 공간 주요 검증과 Git 리뷰 교정

- 8f33791에서 `bash scripts/verify-go.sh full` 전체 통과: 기계 경계 negative fixture, lint/vet/race/build, domain·skillset fuzz, 실제 CLI smoke. 실제 provider 운영·원격 보호 검증을 포함한 결과는 아니다.
- b3f779e..8f33791 독립 리뷰의 symbolic ref 대상 확장 지적을 수용했다. 실제 임시 저장소에서 삭제가 main으로 향하고 생성이 다른 unborn ref로 향하는 두 Red를 재현했다.
- CreateRef/DeleteRef는 symbolic ref를 거부하며 실제 update-ref에도 --no-deref를 지정한다. expected-old 값과 정확한 ref 이름 경계를 함께 지킨다. 집중 Git/workspace 검사와 lint Green.

### I04 고정 실행 계약·ContextAssembler

- 동일 입력의 결정론적 hash, 요청 model/effort와 실효 unknown 분리, 원문 치환·변조 bundle·미지원 effort·budget 초과 거부, 평가 대상 누락·worker private session 유입 거부를 선작성하고 Green 확인했다.
- lean/standard/deep은 계약의 비용 preset이고 각 역할의 adapter/model/effort/fresh/session/본문 예산을 명시한다. 실제 ExecutionPlan이 참조할 immutable 계약이며 별도 동적 라우터가 아니다.
- 계약·원문·bundle·source snapshot·템플릿·출력 schema의 identity를 연결하고 계약 hash를 삽입한 prompt에는 별도 hash를 만든다. 출력 schema 원본은 domain/schemas에 두며 provider의 schema 준수를 게이트 PASS로 간주하지 않는다.
- 입력은 필수 내용을 잘라 맞추지 않는다. reference는 본문에 전부 붙이지 않고 고정 bundle로 조회한다. evaluator는 고정 target과 명시 acceptance 요약만 받는다. 준비 이후 mutable planning slice 변경으로 manifest가 바뀌는 반례도 Red→Green 교정했다.
- 집중 contextassembly/domain/skillset 검사와 lint 통과. 아직 EvidenceStore 확정/신뢰 source 활성화/실제 executor 공급·worker report 수집 검증 연결 전이며 실제 AI 실행은 열지 않았다.

### I04 스킬 snapshot 증거 저장·재공급

- 실제 evidencefs에서 snapshot 저장→checkout 변경→고정 source로 reload, bundle 출처 일치, 같은 snapshot 재저장, 필수 객체 삭제 시 로드 실패 시나리오 Red→Green.
- catalog는 frontmatter 포함 원문 bytes도 보존한다. 파일별 content-addressed object와 정렬한 manifest를 확정하고 snapshot ID를 bundle identity에 포함한다. snapshot당 최대 4,096파일/64 MiB이며 파일·manifest의 기존 한도도 적용한다.
- ContextAssembler는 계약의 skills source와 bundle의 source snapshot이 다르면 거부한다. mutable checkout preview를 managed 입력으로 그대로 전환하지 않는다. 별도 원문 치환 반례로 확인했다.
- focused skillset/contextassembly/app 및 lint Green. 다음: 승인·활성화 포인터/CAS 이력과 Run 접수 시 source 고정, 이후 실제 executor 준비 입력 확정.

### I04 승인 source 활성화·Run 접수 고정

- 운영자 ACL, 실제 snapshot 검사, expected generation CAS, 활성 포인터/감사 이벤트 동일 tx, 기존 Run·멱등 접수의 source 유지, 신규 Run의 새 source 고정 시나리오 선작성 Red→Green.
- activation은 settings/skills의 immutable artifact만 받는다. scope·승인 근거·사유를 보존한다. settings schema는 모델/effort/workflow template만 담고 executable/credential 권한 확대 필드는 strict decode로 거부한다. 프로젝트 scope를 global로 바꾸는 입력도 거부한다.
- 현재 활성화가 없는 기존 내부 fake Run은 빈 source 목록을 보존한다. 실제 실행 입력은 settings+skills source가 모두 있어야 조립되며, 접수 뒤 자동으로 최신 source를 끼워 넣지 않는다. 실제 공개 실행 경로 활성화 전 SetPlan/claim의 고정 입력 연결을 완성해야 한다.
- focused trust/contextassembly/SQLite/integration 및 lint 통과. settings 역할 template에는 bundle ID를 넣지 않고 계획 확정 시 선택한 snapshot bundle에 바인딩한다. 실행 계약의 bound 역할과 구분한다.
- 다음: 프로젝트 등록·runtime config, 준비 입력 EvidenceStore 확정과 claim 연동, 실제 local executor·checks·단일 daemon/dispatcher. 이후 stable_view/후처리·workflow·evolution·channel 범위를 이어간다.

### P1/I03 프로젝트 등록·접수 권한

- 미등록 project, 다른 actor, 다른 repo로 접수하는 핵심 권한 반례를 선작성했다. 등록된 owner/repo만 같은 공통 intake에 진입하며 replay도 먼저 현재 프로젝트 접근을 확인한다.
- 프로젝트 등록은 운영자 권한과 ProjectInspector를 요구한다. 실제 Git inspector는 canonical repo/common dir, named stable ref의 commit, 별도 관리 root를 관측한다. 원본과 관리 root의 포함 관계는 파일 identity로도 비교하여 case-insensitive 경로를 고려한다.
- repositories identity와 project 설정을 같은 tx에 저장하며 기존 등록을 다른 root/owner로 덮지 않는다. PrepareWorktree의 spec도 등록된 repo/common-dir와 해당 Run의 정확한 관리 경로에 바인딩했다.
- SQLite fake lifecycle fixture에는 명시적인 등록 관측 fake를 사용한다. 실제 OS/Git 등록 경계는 별도 임시 저장소 테스트/race로 확인했다. focused integration/workspace와 lint Green.
- 새 독립 리뷰에서 worker schema의 needs_decision 질문/선택지/추천/영향 표현 누락을 확인했다. 다음 교정 단위에서 schema→typed report→Submission/Decision의 대응을 고정한다.

### worker 질문 schema 독립 리뷰 교정

- 8f33791..a1fd7ef 리뷰의 needs_decision 표현 누락을 수용. completed/needs_decision을 schema와 typed WorkerReport에서 구분하고, 후자에는 decision.question/options/recommendation/impact 및 progress_ref를 연결했다. 선택 없는 자유 답변은 명시적 빈 options로 표현한다.
- WorkerReport→Submission→receipt→Decision→답변→같은 Run 새 Attempt 흐름에서 질문·선택지·추천·영향·dirty 진행 참조가 DB 재조회 후에도 유지되는 시나리오로 검증했다. 누락된 질문과 completed에 섞인 decision은 거부한다.
- 기존 단독 Submission.question은 decision 구조로 통합했다. 개발 중 schema이며 구버전 operating API 호환을 주장하지 않는다. 이전 DB의 세부 맥락 미수집은 migration에서 명시적으로 표시한다.
- focused domain/contextassembly/integration, lint Green. 실제 provider Collect에서 보고서를 내부 observed submission으로 연결하고 report/log artifact를 구분하는 작업은 입력/실행 연결 단위에서 이어진다. 프로세스 exit 0을 completed/PASS로 바꾸는 우회는 허용하지 않는다.

### I04 실행 입력과 선택 bundle 확정·복원

- 고정 bundle 저장/재시작 복원에서 선택되지 않은 스킬 참조에 접근할 수 없는 시나리오, 준비 입력 저장→정확한 prompt 복원→prompt 객체 삭제 시 실행 입력 로드 차단 시나리오 선작성 후 Green.
- bundle 본문은 별도 artifact로 보존하고 metadata manifest에는 source/body/ref identity를 연결한다. 복원 시 승인 source의 실제 선택 스킬 본문·버전/hash·참조 목록을 재구성해 일치 여부를 확인한다.
- ContextAssembler Persist는 원문·summary·계약·템플릿·출력 schema·prompt·bundle을 증거 저장소에 확정한 후 마지막으로 입력 manifest를 반환한다. Load는 실제 source 검증과 현재 adapter capability를 적용해 동일 prompt/manifest를 재조립하고 누락/변조/미지원 버전을 거부한다.
- 입력의 요청값은 실효 관측으로 바뀌지 않는다. 실제 adapter 관측은 이후 Attempt 기록에 추가할 예정이며 immutable 입력은 덮지 않는다.
- focused skillset/contextassembly 및 lint Green. 다음은 이 ready manifest를 ExecutionPlan/Attempt에 연결하고 실제 local executor/report 수집·CheckRunner·dispatcher를 구성하는 단계다. 기존 fake lifecycle의 opaque 입력 경로를 공개 런타임으로 열지 않는다.

### I04 입력 준비와 실행권 발급 연결

- 입력 provider 미구성·준비 실패 시 Attempt/시작 효과/호출 예산을 발급하지 않는 Red→Green 시나리오를 추가했다. 준비 중 취소가 들어오면 저장된 입력이 있어도 stale 실행권을 발급하지 않는 경합을 확인했다.
- Claim과 평가자 할당은 DB 밖에서 ready manifest를 준비한 뒤 동일 tx에서 Run/Step/batch 버전·workspace 소유/세대·목적을 재확인한다. Attempt.InputRef에는 ready artifact만 기록한다. 완료 증거에는 입력 참조도 포함하고 provider의 실제 복원 검증을 요구한다.
- 기존 상태 전이 통합 테스트는 명시적 test-only 입력 provider를 사용한다. production 기본값은 미지원 오류이며 opaque 입력을 성공시키는 fallback은 없다. 실제 workflow compiler/provider 연결은 다음 단위다.
- 집중 integration 검사와 lint Green. terminal 증거 수집은 별도 함수로 분리하여 기존 복잡도 한도를 유지했다.

### 프로젝트/global scope 리뷰 교정

- a1fd7ef..0220130 독립 리뷰의 예약어 충돌을 수용했다. project ID `global`이 등록된 뒤 전역 activation과 같은 키를 쓰는 반례를 Red로 확인했다.
- project 등록에서 정확한 예약어 `global`을 거부한다. 저장 전 검증하며 다른 프로젝트 식별자의 허용 문자는 그대로다. 현재 문자열 scope 모델에서는 전역과 프로젝트 이름 공간을 혼동하지 않도록 이 제약을 유지한다.
- 집중 등록 시나리오 Green. 운영 DB의 기존 global 프로젝트 자동 변경/삭제는 수행하지 않는다.

### I06 경량 workflow 선택과 검증 하한

- 조회·비규범 문서·한 Slice 코드의 정상 분기, 모호한 요구/외부 쓰기 위험/규범 문서/상위 경로를 경량 경로로 낮추지 않는 시나리오를 선작성했다. lean 설정에서 B 평가 또는 필수 기계 검사를 제거하거나 gate 예비분을 줄이는 반례도 Green.
- 순수 Go registry가 inquiry(추가 평가자 0), quick-document(경량 평가자 1), quick-code(독립 평가자 2와 필수 기계 검사)의 초기 하한을 소유한다. P2 quick 경로는 한 work Step만 열고 임의 settings로 extra 단계나 DSL을 추가하지 않는다.
- Assessment는 명시적인 계획 판단이며 실제 쓰기 권한/격리 보장이 아니다. 변경 결과의 실제 범위 검사는 별도 후보 검증에 연결해야 한다. 파일 수만으로 위험을 판단하지 않는다.
- focused workflow/lint Green. 실제 snapshot 계획 compiler와 provider 연결은 다음 단위다.

### I04/I06 승인 source 기반 계획 compiler와 실제 입력 provider

- 실제 evidencefs에 접수 전체 내용(원문/payload/첨부/메시지 ID), workflow별 계약·역할 bundle·계획 snapshot을 확정한다. Plan.Snapshot은 실제 artifact이며 ContractHash/InputRef와 같은 identity로 묶는다. 단계 계약은 별도 artifact로 참조한다.
- kernel SetPlan도 입력 provider의 계획 검증을 요구한다. 승인 settings/Run의 고정 source·grade·workflow 하한과 다른 단계/인수 조건/예산은 활성화할 수 없다. Claim에서는 해당 Step/role의 확정 입력을 준비한다.
- 원문/첨부 손실, 계획 조건 변경, activation generation 치환, source 객체 삭제, adapter capability 부재를 실제 저장소 시나리오로 검증했다. 실제 SQLite의 계획 활성화→입력 준비→Claim→budget 예약까지 연결하여 opaque 입력 fallback 없이 통과했다.
- focused planning/integration/lint Green. 현재 실제 provider의 work/evaluate 입력만 지원하며 decision_resume/submission_finalize는 명시적 미지원이다. 다음 단위에서 실행 binding(Plan/Step/세대/목적)과 구조화된 재개 문맥·평가 계약 ID를 연결한다. 아직 공개 실행 API나 실제 AI CLI가 동작한다고 주장하지 않는다.

### 실행 binding·질문 재개·평가 계약 ID 교정

- 자체 설계 대조에서 단계 계약 artifact ID와 A/B 보고서의 전체 PlanHash를 혼동할 수 있음을 확인했다. 입력 manifest/prompt에 Run·Step·revision·PlanHash·workspace generation·role·purpose·batch ID를 고정하고 평가 보고서가 사용할 ID를 명시했다.
- decision_resume는 종료된 이전 Attempt, 질문/선택/영향/답변과 progress 참조를 새 세션에 전달한다. submission_finalize도 같은 진행/이전 보고 참조를 사용하며 receipt 미제출을 이유로 마무리 입력 자체를 만들지 못하던 연결을 교정했다. 이전 private session 전체를 전달하지 않는다.
- foreign Run의 Decision/batch를 붙이는 반례, 새 세션에서 답변/진행 보존, 실제 평가 target·PlanHash 구분을 선작성하고 Green 확인했다. 일반 work/evaluate/재개/마무리 모두 같은 provider를 쓴다.
- 역사 입력의 무결성 검증은 기록된 adapter 계약을 사용한다. 현재 adapter가 제거됐다는 이유로 이미 확정된 증거가 무효가 되지 않으며, 실제 시작 입력 로드는 계속 현재 capability를 검사한다.
- focused planning/contextassembly/integration와 lint Green. assembler는 context-v2다. 아직 실제 CLI provider와 운영 전환은 하지 않았다.

### 역할별 기한·Git metadata 경량 분류 리뷰 교정

- 0220130..0de9fc3 독립 리뷰 2건을 모두 수용했다. 평가자 30초/60초가 작업자 1초로 발급되는 계약 불일치와 대소문자 비구분 볼륨의 `.GIT` 경량 분류 우회를 교정했다.
- 입력 준비 결과 ReadyInput은 manifest와 그 역할 계약에서 해석한 timeout을 함께 반환한다. Claim/평가자 할당은 이 기한으로 Attempt deadline을 계산한다. 단계 timeout을 평가자에게 복사하지 않는다.
- SQLite 상태 시나리오에서 서로 다른 평가 기한 발급을 검증했고, `.GIT`/`.Git/config`는 선택 단계에서 거부하는 Red→Green을 확인했다. 실제 후보 변경 범위 검사에서도 동일 경로 규칙을 적용해야 한다.
- focused planning/workflow/integration 및 lint Green. 이후 실제 executor는 이미 발급된 deadline을 받아 실행하며 임의의 provider 기본값으로 확장하지 않는다.

### 주요 입력/계획 단위 검증과 실제 보고서 수집

- 0cf9470에서 `bash scripts/verify-go.sh full` 통과: lint/vet, 금지 의존 negative fixture, 전체 race/build, domain/skill fuzz, 실제 CLI preview smoke. G1/G2 또는 실제 모델/원격 인수 완료를 의미하지 않는다.
- CLI 최종 WorkerReport의 needs_decision을 실제 SQLite receipt/Decision과 같은 수집 tx에 연결했다. 미리 인증된 제출 receipt가 있다면 그것을 유지하고 최종 출력으로 덮어쓰지 않는다. 질문 결과는 종료·로그 보존 후 대기하고 사용자 답변으로 같은 Run을 재개한다.
- 보고서 Output과 별도 Transcript 참조를 Attempt에 보존한다(migration 014). 둘 중 필수 제출된 artifact의 저장/검증이 실패하면 collected 성공으로 진행하지 않는다. terminal 증거 검증에도 transcript를 포함한다.
- 실제 evidencefs+SQLite로 최종 질문→대기→답변→동일 Run 재개, 로그 파일 유실 시 종료 수집 차단 시나리오 Red→Green. 기존 integration/SQLite와 lint 통과.
- invalid/missing WorkerReport는 원문 증거로 남고 completed/PASS로 변환하지 않는다. 후보 수집에서 필요한 보고가 없으면 기존 유한 마무리/decision 정책을 적용한다. 실제 CLI adapter와 후보/검사 driver 연결은 계속 진행 중이다.

### I05 실제 기계 검사 driver/provider

- 실제 임시 Git·OS 프로세스로 PASS/비정상 exit FAIL/exit 0이지만 소스 변경 ERROR/미등록 명령 ERROR를 검증했다. 재시작 복구는 기존 operation marker의 프로세스만 종료·수집하며 같은 검사를 다시 실행하지 않고 interrupted ERROR를 남긴다.
- 명령 executable/env는 운영 등록 allowlist에서만 해석하고 검증된 check의 args/기한을 사용한다. 검사 전후 committed target·dirty 상태를 관측한다. 로그 bytes는 evidence artifact로 보존하고 저장 실패/프로세스 종료 불명은 결과 성공으로 반환하지 않는다.
- CheckDriver는 DB 검사 effect를 먼저 발급하고 I/O를 수행한다. 취소가 경합해도 결과 기록은 별도 유한 context로 완료하며, 취소된 Run이 A/B로 넘어가지 않는 SQLite 시나리오를 확인했다. 미해결 실행 effect는 그대로 남기며 Recover는 재실행하지 않는다. daemon의 유한 복구/대기 표시는 후속 조립에서 연결해야 한다.
- 집중 integration 및 실제 checkrunner race/lint Green. race helper의 Go 종료 대기 때문에 1초 한도에 걸리는 테스트 환경 문제는 helper의 GORACE 종료 대기만 0으로 지정해 교정했다. production timeout을 완화하지 않았다.

### I04 Go MCP stdio 전송

- 공식 Go MCP SDK v1.9.1을 고정하고 internal/mcp에만 SDK 의존을 둔다. 공식 server 문서와 설치 버전 API를 확인했으며 JSON-RPC를 수작업 구현하지 않았다: https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.1/docs/server.md
- rd_guide/read/check/submit/report가 CLI와 같은 typed API를 호출한다. strict 원문 decode는 중복/대소문자/권한 필드 유입을 막고, 인증 문맥은 프로세스에서 공급한다. preview의 실행 도구는 kernel_unavailable이며 자체 DB/dispatcher를 만들지 않는다.
- 실제 SDK client/server와 CLI stdio pipe로 공통 response/오류, worker preview 우회 거부, body actor 위조 거부, stdout protocol-only와 EOF 종료를 확인했다. focused MCP race/app/lint Green.
- managed daemon proxy는 후속 조립이다. transport 추가가 실행 capability의 완료를 뜻하지 않는다.
- 독립 리뷰 0de9fc3..e7ebc07에서 check spawn 후 부분 핸들 보존과 실제 repository/worktree identity 연결 2건을 받았다. 다음 단위에서 재현 후 교정한다.

### 검사 부분 spawn/실제 workspace identity 독립 리뷰 교정

- 0de9fc3..e7ebc07 리뷰 2건 모두 실제 Red를 재현했다. 동일 OID clone으로 관리 경로를 바꾸면 기존 검사는 PASS였고, spawn 후 오류는 이미 확보된 PID/birth를 버려 즉시 회수하지 못했다.
- CheckDriver는 등록 project/repo·고정 Run resource·workspace owner/generation을 묶어 CheckExecution에 전달한다. CheckRunner는 기존 WorkspaceProvider.Inspect로 marker/owner token/canonical path/common-dir/branch/Git 등록을 실행 전후 확인한다. OID만 같아서는 실행하거나 PASS를 기록할 수 없다.
- spawn 후 오류에서도 확인된 identity가 있으면 즉시 유한 Stop/Collect를 수행한다. 해결되지 않은 경우 typed partial handle을 반환하고 커널은 같은 effect payload에 저장한다. 새 driver가 이 저장된 hint와 기존 operation marker를 대조하여 복구하며 재시작하지 않는다.
- 실제 살아 있는 프로세스의 즉시 회수, Stop 일시 실패→이전 marker+보존된 hint로 후속 회수, 다른 clone 치환 차단, SQLite 새 driver의 partial identity 복구 시나리오 Green. focused checkrunner race 및 integration/SQLite/lint 통과.

### 후보 범위 준비: 고정 계약과 실제 Git diff

- 자체 설계 대조에서 Assessment의 선언 경로가 Plan snapshot에만 있고 실제 역할 prompt에는 빠져 있음을 확인했다. ExecutionContract.declared_paths와 context-v3 prompt에 동일한 literal 파일 범위를 고정했다. glob으로 확장하지 않는다.
- 공통 source path 규칙으로 상대 경로/상위 탈출/Git metadata 대소문자 우회를 통일했다. 실제 Git diff는 base가 HEAD의 ancestor임을 확인하고 no-renames 경로 목록을 사용해 rename의 삭제/추가 양쪽을 모두 대조할 수 있게 한다.
- 실제 rename 양쪽 경로와 한쪽만 허용한 범위 거부, 관련 없는 orphan 이력 거부, 승인 범위가 평가 입력 계약/prompt에도 보존되는 시나리오 Red→Green. focused Git/domain/planning/contextassembly/workflow 및 lint 통과.
- 다음 단위는 이 관측을 실제 CandidateCollector에 연결하고 inquiry 답변 artifact 완료 경로를 분리한다. 선언 범위의 prompt 전달만으로 실제 결과 검사를 완료했다고 간주하지 않는다.

### I06 inquiry 답변 artifact의 경량 완료

- 초기 입력/계획을 실제 완료 경로에 대조하면서, inquiry는 checks/A/B가 없는데 기존 BeginVerification이 무조건 하나 이상 요구한다는 연결 공백을 확인했다. dummy 검사나 평가자를 추가하지 않고 answer 전용 predicate를 구현했다.
- WorkerReport에 text/markdown ArtifactDelivery를 추가하고 inquiry 완료 입력(context-v4)에서 완전한 답변 본문을 요구한다. summary만 답변으로 추정하지 않는다. AcceptInquiry는 실제 저장 본문과 report artifact.content가 일치하는지, 종료/정리/소유, 원래 inquiry workflow와 answer goal, 비변경/추가 gate 없음 등을 확인한다.
- 성공 시 같은 검증 원장에 answer_artifact_ready 사유를 기록하고 Step을 accepted로 전이한다. 이는 코드 품질/A/B 통과라는 주장이 아니며 GoalAnswer에만 적용한다. terminal·post_run intent는 기존 공통 경로를 사용한다.
- 실제 SQLite/evidencefs의 한 Attempt→답변→Done→단일 후처리 트리거, 본문 치환 거부, 코드 workflow의 우회 거부, idempotent acceptance 시나리오 Red→Green. focused integration/domain/contextassembly/planning와 lint 통과.
- 실제 CandidateCollector와 AI CLI는 아직 연결 전이다. 이 상태 전이 테스트의 fake executor/input 경계와 실제 공급/프로세스 인수는 구분한다.

### 실제 후보 수집과 확정 입력→답변 완료 연결

- CandidateDriver가 현재 Run/Step/Attempt/계획·입력·출력과 workspace 소유권을 읽고, I/O 이후 커널이 취소·revision·세대를 다시 검사한다. collector는 저장된 실행 binding을 검증하며 worker의 PASS 선언을 사용하지 않는다.
- 코드 후보는 실제 소유 worktree 관측→clean HEAD→base ancestry/전체 변경 경로와 계약 범위 대조→manifest 저장→소스 재관측 순서다. 범위/소유 불명은 사용자 결정으로, dirty/보고 누락은 기존 한 번의 마무리 정책으로 연결한다. artifact 저장 실패나 관측 경합은 후보로 확정하지 않는다.
- inquiry는 보고서의 실제 artifact.content를 보존한다. 실제 승인 source/계획 compiler/입력 manifest/evidencefs/SQLite를 거쳐 Claim→보고 수집→CandidateDriver→답변 수락→Done까지 연결했다. AI 프로세스 경계만 시나리오가 공급하며, 추가 평가자를 만들지 않는다.
- focused candidate/planning/integration 및 lint Green. stable_view가 필요한 조회는 아직 명시적 미지원이며 실제 CLI executor/daemon 연결도 계속 구현 중이다. 독립 리뷰의 관리자 재시작 부분 identity 복구와 submodule diff 누락 2건은 다음 단위에서 교정한다.

### 관리자 재생성 복구·submodule 관측 리뷰 교정

- e7ebc07..50bd75d 독립 리뷰 2건을 수용했다. 같은 process.Manager를 재사용한 기존 partial-handle 테스트는 disk marker 복원 공백을 놓쳤다. 실제 새 Manager와 PID 없는 starting marker/저장 hint/살아 있는 프로세스로 시나리오를 보강했다.
- RecoverIdentity는 동일 operation의 좁은 starting→PID 저장 공백만 복원한다. birth/group이 다르거나 marker가 없으면 거부하고, 일반 recordFor 일치 검사는 유지한다. CheckRunner 복구도 이 경로를 사용한다. 새 관리자가 종료는 할 수 있지만 flush 증거가 없다면 Collect는 evidence_unavailable이다.
- diff.ignoreSubmodules=all에서 범위 밖 gitlink가 빈 경로 목록으로 숨겨지는 실제 Red를 확인했다. --ignore-submodules=none을 고정하여 전체 커밋 변경 범위에 포함한다.
- process/Git/checkrunner focused tests와 lint Green. 앞 단위 pre-commit에서 발견한 OS 종료→Wait flush 사이 테스트 임시 디렉터리 정리 경합도 Collect를 기다리도록 교정했다(운영 종료/회수 계약 완화 없음).

### I03 로컬 CLI executor와 실제 입력→프로세스→완료

- localexec는 Go 공통 process 위에서 Codex exec의 argv/stdin·fresh session·schema 출력만 구성한다. 현재 설치 CLI의 exec --help와 공식 CLI reference를 확인했다. model/effort·role deadline은 확정 입력에서 가져오며 저장된 binding과 다르면 spawn하지 않는다. 부모 환경을 복사하지 않고 명시 환경과 일회 토큰만 전달한다. 요청 정책을 실효 모델/effort로 단정하지 않는다.
- ExecutionDriver가 현재 실행권·입력 artifact·Run worktree resource를 읽어 전달한다. 입력/소유 자료 준비 실패는 새 관리 context로 not_started를 기록한다. allocated 취소와 확정 not_started의 회수에는 긍정적인 미실행 증거를 전달하며 marker 부재만으로 미실행을 추정하지 않는다.
- 원문/payload/스킬·계획 compiler→SQLite Claim→실제 Go CLI helper→회수→CandidateDriver→답변 수락→Done 시나리오로 수동 결과 공급을 대체했다. 정상 답변, 비정상 exit, 보고 누락, stdout 잘림, 취소, 조회 소스 변경, foreign 입력/중복 operation 거부를 검증한다. helper는 paid provider를 호출하지 않는다.
- 보고와 transcript를 별도 evidence로 보존하고 저장/flush 실패는 완료로 넘기지 않는다. 비정상/불완전 실행의 valid-looking 보고는 오류 artifact에 포함하여 completed/PASS로 파싱되지 않게 한다. runtime execution marker에는 토큰을 기록하지 않는다. 조회용 임시 cwd는 운영 root 밖의 테스트 fixture에만 생성했다.
- managed MCP capability, stable_view, provider usage 정산, runtime 임시 자원의 I13 원장/폐기는 후속 단위다. 현재 실제 AI 호출·daemon 운영·유료 provider 인수 완료를 의미하지 않는다. 다음 교정은 후보 범위 확인이 dirty/보고 누락보다 앞서야 한다는 독립 리뷰 사항이다.
- focused planning/integration race와 lint Green. 초기 연동 Red에서는 driver가 확정 input ref/binding과 미실행 증거를 전달하지 않아 막혔으며, 이를 커널 계약에 연결했다. mutable workspace fixture도 동일한 resource 소유 자료를 공급하도록 보강했다.

### 자동 마무리 이전의 전체 승인 범위 리뷰 교정

- 50bd75d..0d9e6ec 독립 리뷰 P1을 수용했다. dirty 결과/잘못된 보고는 범위 대조 이전에 반환되어 물리적 소유 확인만으로 자동 마무리가 가능했다.
- 실제 Red: dirty 범위 밖 파일, malformed 보고+범위 밖 commit, dirty인데 경로 자료가 없는 세 경우가 기존 collector의 소유 확인을 통과했다. Git snapshot은 index rename 양쪽·unstaged·untracked 경로를 보존하지 않아 실제 fixture도 실패했다.
- Git porcelain -z 경로를 구조적으로 읽고 전체 committed/working 경로를 먼저 대조한다. dirty인데 경로가 없으면 불완전 관측으로 취급한다. 보고가 없더라도 범위 검사는 생략하지 않고, incomplete 반환 전에도 소스 identity/HEAD/dirty/경로 집합을 재관측한다. 경량 마무리 정책이나 최대 1회 한도를 늘리지 않는다.
- candidate/Git/planning/integration 집중 테스트와 lint Green. 실제 Git 경로 관측과 collector 분기 반례를 검증했고 전체 골든셋/AI 평가를 반복하지 않았다.

### I13 실제 Git 보존·worktree 제거 primitive

- 이름이 지정된 한 결과 ref의 전체 이력을 bundle로 만들고 expected tip을 대조한다. 원본에 객체가 있다는 이유로 불완전 archive를 통과시키지 않도록 독립 bare 저장소에 fetch하여 tip과 필수 base/candidate 객체를 실제 복원한다. branch가 전진했거나 bundle이 잘렸으면 실패한다.
- WorkspaceProvider 제거는 retiring 권한과 기존 marker의 resource/owner token/spec, clean·ignored 없음·expected tip을 확인한다. 제거 의도를 먼저 marker에 남기고 정확한 worktree만 Git 명령으로 제거한 뒤 경로와 Git 등록 부재를 모두 확인한다. 일반 clean/prune/force 삭제가 없다.
- 제거 후 재호출은 같은 marker와 실제 부재를 확인하며, 같은 경로에 새 파일/디렉터리가 들어오면 삭제하지 않는다. 이 primitive는 미머지 local branch를 남긴다. branch 폐기는 I07 증거를 받는 별도 단계다.
- 실제 임시 Git의 bundle 복원/잘림 거부·stale tip·dirty/foreign owner 거부·반복 제거·재사용 경로 보존 테스트와 lint Green. 아직 커널의 후처리 원장/증거 저장/재시도와 조립 전이며 자동 정리가 완성됐다고 주장하지 않는다.
- 독립 리뷰 0d9e6ec..8ae8c1b: 추가 핵심 계약 위반 없음. 읽기 전용 정적 리뷰이며 테스트/유료 CLI 인수를 대체하지 않는다.

### 실행 임시 자원의 사전 소유 원장

- I13 조립 중 기존 Resource schema가 worktree만 허용해 CLI 임시 자원을 생성 전에 기록하지 못하는 구조적 누락을 확인했다. migration 015에서 같은 resources 원장에 local_execution을 추가하고 이 종류만 workspace FK 없이 등록할 수 있게 했다. 새 큐/가짜 workspace를 만들지 않았다.
- AgentExecutor.DescribeRuntime은 I/O 없이 생성 위치/operation identity를 설명한다. 커널은 별도 owner token과 현재 start effect를 묶어 creating resource를 저장한 뒤 Start를 호출한다. 임시 자원 식별은 로컬 실행 marker에도 보존하며 일회 worker 인증 토큰과 구분한다.
- 실제 SQLite 시나리오 Red는 spawn 시점에 runtime 소유 행이 없음을 재현했다. Green에서는 Start callback 이전에 같은 Run/effect의 자원 행을 확인한다. 기존 resource migration을 적용한 임시 DB를 재오픈해 worktree owner/spec/version·reservation generation이 그대로 유지됨도 확인했다.
- focused integration/planning/SQLite 및 lint Green. 현재 원장/생성 연결까지이며 실제 임시 파일 제거·전체 후처리 complete 판정은 계속 구현 중이다. 운영 DB는 변경하지 않았다.

### 실제 CLI 임시 자원의 멱등 제거

- RuntimeCleaner는 실제 보존된 input/report/transcript와 종료·출력 회수 증거를 대조한다. process operation과 local execution 디렉터리의 삭제 의도/완료를 밖의 영수증에 기록하고 device/inode를 확인한다. 미등록 파일이나 새로 생긴 디렉터리를 재귀 삭제하지 않는다. 이미 삭제한 operation은 재실행할 수 없다.
- 실제 CLI helper 시나리오를 확장해 미등록 파일 보존 → 해소 후 디렉터리 제거 → 중복 제거 → 같은 경로의 새 데이터 보존을 검증했다. 미실행 자원은 확정된 not_started와 실제 부재가 있어야만 정리된다. 이 경로의 최초 Red는 없던 execution marker를 필수로 읽는 오류였으며 양성 미실행 증거와 모호한 부분 생성을 구분해 교정했다.
- 전체 기계 검증 `bash scripts/verify-go.sh full` Green: lint/경계 차단/race/build/fuzz/실제 binary preview smoke. 현재 실제 테스트는 임시 OS/Git 자원과 CLI helper이며 유료 모델 호출은 하지 않았다. 다음은 terminal 후처리 원장에 이 primitive들을 연결하는 작업이다. 자동 후처리 조립·daemon은 아직 미완료다.

### I13 terminal→실행 임시 자원 정리 연결

- FinalizationDriver가 terminal 기록/manifest를 확인하고 기존 effects에 자원별 cleanup_runtime을 발급한다. 입력·출력·transcript와 종료 Attempt를 연결한 retiring 예약이 삭제보다 먼저 저장된다. 삭제 후 resource tombstone과 effect 성공은 같은 tx다. 작업 Run/AI 예산은 변경하지 않는다.
- local-v1 관리 기한·자원별 1회 재시도/backoff를 영속화했다. DB 저장이 실패한 실행 중 정리는 새 driver의 시작 복구에서 정확한 영수증/부재를 관측해 완료하며 삭제 호출을 반복하지 않는다. 실제 확인이 안 되면 소진 횟수를 유지한다.
- 테스트 먼저 작성해 미구현 API Red를 확인했다. 실제 CLI 입력→답변 완료 시나리오에 런타임 경로 제거·증거 보존·AI 호출 수 불변을 연결했고, SQLite 장애 주입으로 삭제 후 DB 실패/복구와 backoff·한도 유지를 확인했다. focused integration/planning race + lint Green.
- worktree 결과 보존/제거와 branch 통합은 아직 미연결이며 해당 자원이 있으면 후처리 complete가 되지 않는다. daemon 조립 전이므로 운영 자동 정리가 완료됐다는 의미가 아니다. 다음은 Git 결과 보존과 worktree retirement 연결이다.
- 독립 리뷰 8ae8c1b..89cb446: 새 핵심 계약 위반 없음. 정적 리뷰 범위는 primitive/사전 소유 원장이고 후속 finalizer 조립은 별도 검토한다.

### 실제 Git archive 보존 어댑터

- 결과 ref 전체 bundle의 독립 bare 복원과 필수 객체 확인을 보존 어댑터에 연결했다. bundle/검증 manifest는 증거 저장소에 확정하고 private restore scratch는 영수증/identity에 따라 제거한다. source의 dirty·ignored·tip 변경과 잘못된 owner는 거부한다.
- 테스트를 먼저 추가해 미구현 패키지 Red를 확인했다. 실제 Git에서 evidence에 저장된 bundle 바이트를 다시 꺼내 두 번째 독립 저장소에 복원했고, scratch 제거·반복 호출 시 같은 ref·foreign owner·재사용 경로 보존을 검증했다. focused workspace 테스트와 lint Green.
- export/restore 중 crash로 명령 종료가 불명확한 경우 자동 재실행/강제 삭제하지 않는다. 해당 scratch와 원본은 보존하고 blocker로 노출하는 초기 복구 경계다. 현재 P2의 단일 결과 ref에 도달 가능한 base/candidate를 보존하며, P3의 분리된 checkpoint history는 해당 단계에서 명시 ref 확장이 필요하다. 커널 후처리의 보존/제거 발급 연결은 다음 단위다.

### I13 결과 보존→worktree 폐기 영속 연결

- terminal done의 프로젝트/Run/공간 소유와 accepted 후보를 기준으로 보존 범위를 고정한다. 기존 workspace reservation을 후처리 effect에 넘겨 retiring으로 예약하고, scratch 설명/owner token/예상 tip/필수 객체를 effects payload에 저장한 후에만 보존 어댑터를 호출한다.
- bundle/manifest 검증·DB 참조 확정 후 별도 remove_worktree effect가 정확한 경로를 제거한다. workspace는 removed tombstone이 되지만 Resource는 로컬 branch까지 포괄하므로 retiring으로 유지한다. 미머지는 awaiting_integration이며, cancelled/failed 결과는 result_decision_required다. 완료 Run을 다시 active로 전환하지 않는다.
- 실제 Git+SQLite 테스트 선작성 Red→Green: 보존 실패 시 source 유지, 성공 보존만으로 source 미삭제, 물리 삭제 뒤 DB 장애/재시작 부재 관측 복구, 미머지 branch 유지, 반복 호출 무변화, 취소 결과 자동 폐기 금지. 셀프 리뷰에서 이미 끝난 worktree 정리를 전체 관리 기한 경과가 덮어 가리던 오류도 반례 Red로 확인하고 awaiting_integration을 유지하도록 교정했다.
- focused workspace/integration/planning race와 lint Green. primitive와 커널 조합으로 로컬 폐기 경계를 검증했으며, 운영 daemon/실제 merge ledger/branch 삭제는 아직 미구현이다. 후처리 API 조회·명시 재시도와 Git 관리 명령 자체의 임시 capture 수거도 조립 과정에서 남은 항목이다.

### I13 독립 리뷰: 기한 경과한 미확정 정리 표시 교정

- 89cb446..ff0e560 리뷰 P2를 수용했다. runtime 제거 성공/DB 저장 실패 후 executing effect는 개별·전체 기한이 지나도 running으로 표시됐다. 원래 사용 횟수/효과를 유지하되 recovery_required blocker를 표시하도록 교정했고 worktree의 개별 기한도 같은 기준으로 맞췄다.
- 장애 주입 테스트에 35초(개별 기한), 추가 6분(전체 기한), 이후 새 driver의 읽기 전용 부재 확인을 추가했다. Red에서 running 고착을 재현하고 Green에서 blocked→복구 완료를 확인했다. focused finalization 시나리오와 lint 통과. 모델/삭제 재호출 횟수는 늘리지 않았다.

### 프로젝트 재사용 stable_view 물리 어댑터

- 프로젝트 identity로 결정되는 하나의 detached view를 생성하고 같은 경로를 세대별로 재사용한다. stable ref가 전진해도 현재 조회 공간은 바뀌지 않으며, 관리 준비 요청에 고정된 OID로만 clean view를 갱신한다. 원본 checkout을 읽기 작업 cwd로 직접 넘기거나 reset/clean하지 않는다.
- 테스트 선작성 Red→Green: 실제 stable branch 전진 후 기존 view OID 유지, foreign owner/dirty 거부와 진행 파일 보존, 다음 세대 갱신에도 같은 디렉터리 inode 유지, Git worktree 수 증가 없음, 이전 세대 요청 거부. focused workspace 테스트와 lint 통과.
- 물리 provider는 공통 reservation을 획득한 커널 관리 effect가 호출하는 계약이다. 아직 프로젝트 소유 Resource/SQLite reservation 및 immutable 조회 source manifest에 연결 전이므로 코드 기반 inquiry 공개 지원 완료가 아니다. preparing marker만 남은 crash는 소유/완료가 확인되지 않은 상태로 보류하며 디렉터리 존재만으로 채택하지 않는다.

### stable_view 공통 소유·준비·취소 원장

- migration 017은 같은 resources에 프로젝트 소유 stable_view를 추가했다. Run/프로젝트 소유는 상호 배타적 DB 제약이며 프로젝트당 view는 하나다. 관리 준비 effect가 기존 workspace generation/점유를 먼저 획득하고 실제 완료 후 같은 generation을 Run에 넘긴다. 별도 reader lock이나 큐를 만들지 않았다.
- 준비 중에는 마지막으로 확인한 source record를 유지하고 새 OID는 effect payload에 기록한다. unknown 준비를 새 호출로 대체하지 않고 StableViewDriver가 관측으로만 회복한다. terminal tx는 취소 전 미실행 또는 종료/회수된 clean 조회의 점유를 해제하며 dirty view는 보류한다. 프로젝트 view는 Run 후처리 목록에 나타나지 않는다.
- 핵심 시나리오 선작성 Red→Green: 두 Run의 같은 view 경쟁, 준비 전 취소/준비 중 응답 유실 후 취소, 새 driver 관측 복구, 점유 반환, 동일 공간 다음 generation 재사용, 오래된 준비 callback 거부. 기존 worktree 소유와 reservation을 보존하는 실제 SQLite 업그레이드 테스트도 통과했다. 과거 schema fixture는 과거 SQL로 seed하도록 고쳐 운영 adapter에 호환 우회를 넣지 않았다.
- 공통 Resource/terminal 변경 단위의 `bash scripts/verify-go.sh full` Green: lint/경계 반례/vet/race/build/fuzz/preview smoke. 다음은 고정 source OID/ref를 계획·입력 manifest·실제 조회/candidate에 연결하는 작업이다. daemon/HTTP/managed MCP/원격 인수와 P3~P5는 여전히 미완료다.

### 독립 리뷰: stable_view 미실행 실패 복구

- ff0e560..a49db2c 리뷰 P2를 수용했다. preparing marker 이전 검사 거부도 unknown으로 굳어 점유를 반환하지 못했다. provider는 확실한 preflight 미실행만 구조화된 오류로 구분하고 커널은 failed+blocked로 보존한다. marker 쓰기 시작 이후의 오류는 계속 unknown이다.
- 읽기 전용 복구는 기존 세대의 소유·clean 상태 또는 최초 생성 전 실제 부재를 확인한 뒤 cancelled+planned로 전환한다. 그 전에는 terminal/점유 반환을 허용하지 않는다. 원인 해소 후 취소 완료가 가능하며 Prepare 호출을 다시 발급하지 않는다.
- 실제 Git dirty→해소 관측과 SQLite driver 재시작/취소/점유 반환 반례를 먼저 작성해 Red→Green을 확인했다. 미구현 source 입력 테스트와 구분하여 집중 검증했다.

### 고정 source→실제 조회→답변 증거 연결

- SourceBinding을 승인된 Plan snapshot·ExecutionContract·context-v5 manifest/prompt·답변 manifest에 연결했다. generation과 source는 별개이며 값 교체는 컴파일/활성화/claim/Start/candidate에서 거부한다. 준비 완료 시각을 저장하고 PreparedSource는 현재 프로젝트 소유/성공 effect/Run 점유에서만 도출한다.
- 실제 임시 Git+SQLite+OS CLI helper 테스트 선작성 Red→Green: stable main의 내용이 전진해도 최초 파일 내용을 읽고 해당 OID/ref로 답변 증거를 보존한다. 정상 완료는 점유만 반환하고 shared view를 삭제하지 않으며 runtime만 정리한다. 잘못된 OID 계획은 활성화할 수 없다.
- 읽기 전용 helper가 파일을 남긴 반례는 회수에서 dirty로 기록되고 candidate 단계가 사용자 결정/blocked로 전환한다. 추가 AI 마무리를 발급하지 않고 취소 후에도 파일/차단을 보존한다. 준비의 strict 검사와 실행 후 소유 관측을 분리해 dirty가 영구 collect 실패로 숨지 않도록 했다.
- focused planning/integration/workspace/candidate/context race와 lint로 영향을 확인한다. 실제 유료 모델/daemon은 아직 연결 전이며 helper가 provider sandbox를 보장한다는 의미가 아니다. context-v5 이전의 미지원 template은 조용히 최신 템플릿으로 재구성하지 않고 replan 대상이다.

### 독립 리뷰 후속: 최초 미실행 취소의 목표 ref 의존 제거

- a49db2c..6bf3b2f 리뷰에서 최초 view 미실행 후 목표 tracking ref가 사라지면 취소 관측도 목표 실행 가능성을 요구하는 고착을 지적했다. 실제 Git 반례를 먼저 추가해 Red로 재현했다.
- 준비 경로는 ref/OID 실행 가능성을 계속 검증한다. 확실한 미실행 복구는 등록 저장소 identity와 marker/view 실제 부재만 확인한다. 더 이상 실행하지 않을 목표 ref를 복원해야 취소할 수 있는 의존을 제거했고 foreign common dir 거부는 유지한다.

### SQLite 상태 기반 dispatcher와 inquiry 자동 진전

- buffer 1 Wake는 힌트이며 시작·유한 주기 조회로 누락 신호를 복원한다. keyset 페이지 순회로 오래된 blocked Run이 뒤 작업을 굶기지 않는다. Run당 관리 task 하나와 전역 goroutine 한도만 메모리에서 관리하며 실제 claim/reservation/예산은 기존 SQLite 커널이 결정한다.
- RunDriver는 한 번에 한 저장 상태 행동을 실행한다. inquiry의 claim→pending Start→종료/회수→candidate→답변 수락→terminal→post_run을 기존 서비스/driver로 연결했다. 시작 복구는 기존 Attempt/effect를 관측하고 새 Attempt로 대체하지 않는다. 다른 workflow/자동 계획은 현재 명시 unsupported이며 통합 완료로 표시하지 않는다.
- 핵심 선작성 Red→Green: Wake 없이 저장 작업 발견, 실행 중 Cancel tx 응답, 같은 Run 중복 task 없음, shutdown join/늦은 Wake 안전, page 1에서 blocked Run의 뒤 작업 진행. 실제 CLI helper 경로는 claim 직후 중단한 상태를 새 dispatcher가 이어 받아 단 1회 예산으로 답변과 runtime 정리를 완료한다. 집중 race와 lint Green.
- 오류 backoff는 스케줄링 힌트이며 실패한 AI 작업 재시도 권한이 아니다. 관리 effect의 영속 기한/한도를 유지한다. 아직 OS singleton/HTTP/운영 조립 전이다.

### daemon 시작 기반: OS singleton·명시 설정

- darwin의 runtime OS flock은 descriptor 수명 동안 유지하며 파일 존재/PID 문자열로 소유를 추정하지 않는다. lock 파일을 unlink하지 않아 같은 경로에서 두 개의 독립 락 inode가 생기는 경로를 피한다. 재시작/중복 close/심볼릭 링크 반례를 실제 OS에서 검증했다. 다른 OS는 아직 unsupported다.
- RuntimeConfig는 strict JSON과 loopback 주소, 유한 poll/shutdown/관리 동시성, 명시 provider 경로/허용 모델·effort를 검증한다. 인증은 env 참조이며 operator/Attempt 토큰을 provider 환경 허용 목록으로 전달할 수 없다. 설정 문자열만으로 실제 provider 기능을 인수했다고 주장하지 않는다.
- 테스트 선작성 Red→Green, app/daemonlock race와 lint 통과. 이 단위는 시작 기반이고 serve/HTTP·종료 조립은 아직 후속 작업이다.

### 공통 managed 사용자 API·인증 HTTP 경계

- api.Service의 managed 모드는 동일 kernel Submit/Cancel/AnswerDecision/상태 조회를 사용한다. 원문·payload·첨부·프로젝트·외부 메시지 ID를 보존하고 actor는 인증 principal에서만 가져온다. 접수는 Run ID/status/version으로 응답하고 receipt를 완료로 포장하지 않는다. 상태 응답에는 자격 증명/Attempt token hash/소유 marker를 노출하지 않는다.
- HTTP는 인증→1 MiB/strict JSON→공통 API 순서만 담당한다. operator bearer는 해시로 비교하며 본문 actor 위조/중복 키/혼합 principal을 거부한다. 사용자 제어는 별도 run 경로이고 worker의 5개 도구에 사용자 권한을 추가하지 않았다. worker managed guide/read/check/submit과 feedback은 아직 연결 전이며 명시 오류다.
- 테스트 선작성 Red→Green: 실제 SQLite 중복 intake/전체 원문 보존/다른 actor 조회 거부/worker 취소 거부/취소 receipt와 완료 구분, HTTP 익명·잘못된 token·키 alias·본문 actor·초과 body가 API에 도달하지 않는지 검증했다. 기존 CLI/MCP 조립이 actor와 worker token을 동시에 넣던 호환성 실패도 발견해 principal을 상호 배타적으로 만들었다. worker preview 거부와 혼합 권한 거부는 모두 유지한다. 교정 후 CLI/MCP/HTTP/managed API 집중 race와 lint가 통과했다. serve lifetime/네트워크 client·관리 MCP 조립은 다음 작업이다.

### 독립 리뷰: 미지원 workflow의 Start 선행 차단

- 6bf3b2f..5af8aef 리뷰 P2를 수용했다. ready 단계에서는 inquiry 외 workflow를 거부했지만 이미 저장된 pending Start는 먼저 실행할 수 있었다. quick-code claim 후 dispatcher 재시작 반례가 Red에서 실제 Start로 진전했다.
- RunDriver는 active plan 지원을 외부 실행 전에 검사한다. 같은 predicate를 BeginStart의 tx에서도 검사해 계획 변경과 pending effect 조회 사이의 경합으로 우회하지 못하게 했다. 기존 실행의 관측/Stop/Collect와 취소는 지원 범위 검사보다 먼저 계속 수행한다.
- pending unsupported는 spawn 0회, 이미 시작된 unsupported는 추가 spawn 없이 회수, 두 경우 모두 사용자 취소가 terminal까지 진행되는 집중 race 테스트가 통과했다. 현재 inquiry-only 조립 제한 자체는 유지하며 quick-code 연결 전 성공 stub을 만들지 않았다.

### CLI·MCP의 공통 daemon client

- CLI의 endpoint 모드와 공식 SDK stdio MCP proxy가 동일 인증 HTTP 경로를 호출한다. 별도 SQLite/큐를 열지 않고 daemon의 오류와 Run receipt를 전달한다. run status/cancel/answer는 사용자 전용 경로다. worker token이 있으면 operator 환경 변수로 fallback하지 않는다.
- 실제 임시 HTTP 서버·공식 SDK pipe 테스트 선작성 Red→Green: CLI request/Run receipt 전달, worker→operator 권한 대체 금지, 사용자 제어 경로 분리, MCP가 local catalog 없이 daemon을 조회, EOF join, redirect 인증 재전달 금지. 실패한 CLI를 감싼 테스트 pipe도 명시적으로 닫아 초기화 실패 시 fixture가 매달리지 않도록 교정했다.
- 상태 응답은 기존 원문에 wrapper가 추가돼 1 MiB보다 커질 수 있어 응답에만 최대 4 MiB strict decode를 적용했다. 요청/계약은 기존 1 MiB이고 중복 키·키 표기·깊이 규칙을 완화하지 않았다. 관련 경계/race/lint 통과. 실제 serve 조립과 managed worker 기능은 계속 남아 있다.


### I12 daemon 수명주기 첫 조립

- `898fb90` 전체 검증 통과: lint/vet/boundary/race/build/fuzz/실제 preview smoke. 독립 리뷰 `5af8aef..898fb90` 신규 핵심 계약 위반 없음. 자동 계획/운영 인수를 완료로 선언하지 않음.
- 테스트 선작성 Red(openRuntime/DrainRun 미구현)→Green: 임시 runtime에서 실제 OS singleton·SQLite·HTTP 인증 조회·중복 시작 거부·시작 실패 rollback·종료 join/잠금 반환. 실제 모델은 호출하지 않았다.
- 등록 CLI의 버전/help를 비용 없는 subprocess로 확인한 뒤 concrete adapter를 조립한다. runtime은 저장소 밖/0700, worker의 serve 진입 거부. provider 환경에 RD_* 권한 전달 금지.
- 종료는 dispatcher join 뒤 기존 공통 실행 관리로 Stop/Collect하며 사용자 취소로 기록하지 않는다. DrainRun의 바깥 기한은 취소 분리된 DB 기록에도 적용한다. 기한 소진 시 불명 Attempt를 성공 처리하지 않고 재시작 회수 시나리오로 확인했다.
- app/driver 집중 race 및 전체 lint 통과. 실제 유료 provider/자동 계획/공개 bootstrap/managed worker 도구/I07/P3~P5는 남아 있다. management Git capture 정리도 후속 범위다.

### I04 운영자 bootstrap 연결

- 테스트 선작성 Red 후 CLI→HTTP→공통 API에 register-project/import-skills/import-settings/activate 연결. 관리 요청은 worker 5개 도구에 노출하지 않고 운영자 권한을 커널에서 확인한다.
- 스킬 bytes를 불변 snapshot으로 가져오는 것과 승인 근거/CAS를 갖춘 활성화를 분리했다. import만으로 포인터가 바뀌지 않으며 손상 입력/오래된 활성화/worker·다른 actor는 거부한다. CLI는 로컬 경로 대신 snapshot bytes만 전송한다.
- 실제 임시 Git 프로젝트 등록→stable ref/common directory 관측→SQLite 저장을 HTTP로 검증했다. 현재 concrete provider의 runtime/workspaces 경계만 지원하고 다른 workspace root는 미지원이다.
- 집중 race/lint 통과. 자동 계획/managed worker 도구는 다음 연결 대상이다.
- 독립 리뷰 `898fb90..697ff91`에서 종료 기한 밖의 dispatcher join, manager close 실패 후 singleton 해제 2건을 수용했다. 다음 교정 단위에서 반례와 함께 수정한다. 종료 경계 수정 전 운영 인수 완료를 주장하지 않는다.

### daemon 독립 리뷰 종료 경계 교정

- 지적 두 건을 Red로 재현: 진행 중 관리 작업으로 join이 100ms 설정을 넘어 1초 대기, 실제 살아 있는 sleep 자식의 manager close 실패 후 다른 daemon이 singleton 획득. 둘 다 수용했다.
- 종료 요청 시 전체 관리 기한을 먼저 만들고 모든 detached kernel/process/check 관리 context에 같은 daemon lifetime을 보존한다. 작업 취소에는 cleanup을 유지하지만 daemon 종료 한도를 새 기록 context로 탈출하지 않는다.
- close 실패 지점 이후 자원과 singleton을 그대로 보존한다. fatal runtime은 강한 참조로 격리하고 CLI가 오류 종료할 때 OS가 잠금을 해제한다. 관리자를 회수해 close를 재시도하는 테스트도 통과. 실패를 무시하고 closers 목록을 비우지 않는다.
- 추가 같은 소유권 반례: HTTP socket close가 handler 종료를 보장하지 않으므로 admission을 먼저 닫고 실제 handler 반환을 추적한다. 미종료 handler가 있으면 DB/잠금을 해제하지 않는다. 종료 시간을 지키기 위해 실행 중 소유자를 두고 자원만 닫는 우회가 없다.
- app/lifecycle/driver 집중 race와 전체 lint 통과. 일반 work cancellation·유한 관리 retry의 기존 의미는 유지한다.
- 첫 커밋 훅의 병렬 테스트에서 새 테스트가 OS 종료 관측만 하고 logger/Wait join 전 close를 기대한 경합을 발견했다. production의 Stop→Collect 순서와 같게 실제 Collect를 먼저 확인하도록 fixture를 교정하고 해당 경합 시나리오 race 3회 통과했다. Close의 소유권 기준을 완화하지 않았다.

### 전체 검증의 조회 fixture 시간 경계 점검

- `36f22fc` full에서 source-answer 후보 조회가 not_found로 실패했다. 전체 통과로 기록하지 않는다. 같은 경로와 실제 workspace 패키지를 집중 race로 재실행하면 통과했으며 당시 실행 증거가 테스트 종료 후 제거되어 단일 원인을 확정하지 않았다.
- 출처 identity/불변 답변을 검사하는 OS·Git 수직 fixture가 1초 Attempt 한도를 공유하고 있었다. 이 테스트는 처리량 SLA 검사가 아니므로 source 시나리오에만 10초의 명시한 fixture 계약을 사용한다. 기본/기한 초과 테스트와 production 정책은 변경하지 않았다. 재발 시 Run 대기 상태와 실제 저장 보고서를 출력하도록 진단도 추가했다.
- 보강 후 출처 정상/변조 시나리오 집중 race 통과. 같은 커밋에서 full을 다시 확인한다. 독립 리뷰 `697ff91..36f22fc`는 신규 핵심 계약 위반 없음으로 종료했다.


### I06 조회 자동 계획부터 결과 전달

- `30a7ad8` full 통과: lint/vet/경계 반례/race/build/fuzz/preview smoke. 이전 실패를 덮어쓰지 않고 이 고정 커밋의 성공을 기록한다.
- 테스트 선작성 Red 후 PlanBuilder/StableSourceResolver를 붙인 PlanningDriver와 inquiry Router를 연결했다. 승인 snapshot·설정 등급을 쓰고 준비된 source를 재사용하며 별도 분류 AI를 호출하지 않는다. 미지원 goal은 원본 목표 그대로 Waiting(unsupported_workflow)에 기록한다.
- runtime `default_grade` 기본 standard, 명시 lean/standard/deep 지원. 해당 승인 설정이 없으면 다른 등급으로 낮추지 않는다. 요청별 자동 강도 추론·변경 workflow 분류는 아직 다음 단계다.
- 실제 임시 Git + 인증 HTTP + 실제 OS helper CLI로 register/import/activate→submit/retransmit→stable OID→계획→claim→실행→후보→답변→terminal→runtime 후처리까지 연결했다. 하나의 Run/Attempt 유지, 별도 plan/A/B 호출 0, 공유 view 반환/보존을 관찰했다. 유료 모델은 호출하지 않음.
- `read resource_type=result`는 actor·Run done·accepted 후보를 확인하고 증거 본문을 재검증해 답변/고정 출처를 반환한다. 임의 artifact 조회나 worker 권한 확대가 없다.
- app/planning 집중 race 및 lint 통과. 변경 workflow 자동 진행, 계획 대기의 명시적 재계획, usage ledger/managed worker/I07/P3~P5는 남아 있다.

### 관리 명령 capture 정리

- 자동 조회가 complete여도 Git 관측용 process 디렉터리가 남는 반례를 Red로 확인했다. app의 동기 Git 경로에 CommandRunner를 연결해 bounded output/종료 또는 확실한 미시작을 관측한 뒤 소유 capture를 정리한다. AI/기계 검사의 증거 회수 경로는 그대로 둔다.
- 실제 CLI 수직 테스트에서 process 하위 작업 디렉터리가 사라지고 retired 멱등 영수증만 남는 것을 확인했다. 정상·nonzero 출력 의미 유지, 같은 operation 재시작 차단, 불명 collision 실행/자료 보존, 확실한 미시작 정리도 실제 OS/race로 검증했다. unknown 자료를 무조건 삭제하지 않는다.
- 독립 리뷰 `36f22fc..80758fc`의 inquiry 추가 검사 미지원·필수 bundle budget 초과 대기 누락 2건을 수용했다. 다음 단위에서 실행 전 차단/공유 view 반환을 반례로 교정한다.

### inquiry 계약 오류의 실행 전 대기 교정

- 독립 리뷰의 두 반례를 Red로 재현: inquiry에 추가 검사 설정이 있으면 실행 후 완료 불가, 필수 스킬 budget 초과는 planning/view held에서 반복. 추가로 스킬은 맞지만 최종 prompt가 넘는 경우도 첫 Claim에서 같은 정체가 발생함을 재현했다.
- 현재 inquiry 완료 경로가 지원하지 않는 Checks는 workflow 설정 검증에서 unsupported로 거부한다. 승인된 검사를 삭제하거나 무시하지 않는다. 이미 저장된 동일 설정도 컴파일 때 막힌다.
- 입력 bytes budget 오류를 domain의 공통 sentinel로 연결했다(기존 bundle_budget_exceeded API code 유지). 첫 실행 전 계획/입력 준비에서 고정 계약 오류를 만나면 원자적으로 Waiting 사유·구조화 code를 기록하고 clean 공유 view 예약을 반환한다. Attempt/예산은 발급하지 않는다.
- 세 시나리오와 정상 HTTP 자동 조회를 집중 race로 검증하고 lint 통과. 실행 후의 복구/재계획은 기존 증거·소유 경계를 따르며 이 ‘미실행 계약 대기’ 경로로 간주하지 않는다.

### 변경 작업의 공통 검증 coordinator

- `80758fc..5d6f22b` 독립 리뷰는 신규 핵심 계약 위반 없음. 조회 계약 오류와 관리 capture 정리를 고정 커밋으로 확인했다.
- 테스트 선작성 Red 후 VerificationDriver를 추가했다. 발급된 기계 검사→공통 A/B Attempt 할당→둘 다 종료/증거 회수→실제 후보 관측→판정 순서다. 별도 evaluator 실행기/큐를 만들지 않는다.
- A만 완료하면 관측/수락하지 않으며, 평가 시작 전 HEAD 변경은 A/B 비용을 쓰지 않고 ERROR, 종료 후 HEAD/dirty 변경도 ERROR다. 최종 실제 관측을 불변 evidence와 event로 저장하고 batch version/계약/소유를 tx에서 다시 확인한다. caller가 기대 target을 그대로 관측값으로 재사용하지 않는다.
- 추가 Red 반례: 첫 기계 검사가 소스를 바꿔도 두 번째 검사를 실행했다. 이제 결과 기록 tx에서 아직 미시작인 같은 batch 검사를 취소하고 source_changed를 보존한다. 필수 검사 미실행을 PASS로 면제하지 않고 batch ERROR로 종료한다.
- coordinator의 실제 RunDriver/daemon 연결과 실패 후 명시적 재작업 입력은 다음 단위다. 이 단위만으로 quick-code 운영 완료를 주장하지 않는다.

### 변경 검증의 Run 진행·실패 대기·후속 입력

- RunDriver가 VerificationDriver를 조립한 경우에만 quick-document/quick-code를 실행한다. BeginStart tx에도 같은 capability predicate를 유지하며, 기존 실행/검사의 회수는 새 실행 지원 여부·취소보다 먼저 처리한다. daemon은 아직 자동 변경 계획/검사 설정을 조립하기 전이다.
- Red→Green: 기계 FAIL은 A/B나 자동 work 재발급 없이 Step rejected·Run Waiting(decision)·workspace blocked로 남는다. 명시적 답변 후 같은 Run/계약에서 새 decision_resume Attempt를 할당한다. 기존 batch 판정과 결과는 지우지 않는다.
- 후속 input에 해당 failed batch·검사 결과/참조·실패 출력·평가 보고를 포함한다. 별도 PreviousBatch authority로 연결해 새 worker가 과거 evaluator BatchID를 물려받지 않는다. 입력 한도는 그대로 적용하며 증거를 잘라 성공시키지 않는다. 호출 예산/입력 준비가 부족하면 quiescent 상태에서 Waiting 이유를 기록해 같은 입력을 계속 생성하지 않는다.
- 독립 리뷰 `5d6f22b..1d3c63c`의 복구 우선순위 지적을 수용했다. 앞 pending A, 뒤 executing B 상태가 기존 BeginCheck API상 가능했고 coordinator가 A만 시도했다. 활성/취소 두 반례를 Red로 재현 후 전체 batch에서 executing 회수를 먼저 선택하게 교정했다. RunDriver도 이미 발급된 check 회수를 먼저 수행한다.
- 영향 integration/planning race 및 전체 lint 통과. 실패 결과 override/자동 무한 교정은 없으며 예산 확장·재계획의 공개 운영 API는 후속 단위다.

### 명시적 변경 분류·등급과 worktree 준비

- 접수 원문에 optional RoutingRequest(Assessment·grade·risk_reviewed)를 보존하고 멱등 input hash에 포함한다. caller 제안은 실행 권한이 아니며 중앙 registry·승인 settings·runtime 보호 경로 하한을 통과해야 한다. 요청 등급에 맞는 설정이 없으면 다른 등급으로 낮추지 않는다.
- Red→Green: 명확한 단일 범위/위험 검토가 있는 코드만 quick-code A/B 계약으로 계획하고, 미확인 위험·불명확 요구·governance/설정 보호 경로·미지원 원격 goal은 경량 경로로 내리지 않는다. 별도 분류 AI를 호출하지 않는다. 자연어만 있는 변경 요청의 bootstrap 분류는 후속이며 현재 unsupported 대기로 남긴다.
- PlanningDriver는 변경 목표에 Run worktree 준비 의도를 먼저 저장한다. 준비된 base OID를 다음 stable branch 전진으로 교체하지 않고 동일 공간으로 Plan을 활성화한다. inquiry와 달리 shared stable view를 만들지 않는다. 이 경로는 아직 explicit WithQuickWorkflows를 제공한 host에만 열리며 daemon은 후속 실제 검사/후처리 조립까지 조회-only다.
- `1d3c63c..d8a18a3` 독립 리뷰 지적을 수용: worker progress_ref의 batch: 접두사를 내부 제어값으로 오인했다. 일반 질문 재개 Red를 확인하고 Decision.VerificationBatchID 저장 필드로 분리했다. migration 018은 커널 verification.decision 이벤트와 같은 Run/Step batch 연결로만 과거 결정을 복원하며 자유 문자열은 분류 근거로 쓰지 않는다. 실제 이전 schema 복원→재오픈 migration에서 두 경우가 구분됨을 검증했다.
- 영향 API/계획/재개/마이그레이션 race 및 lint 통과. 변경 작업의 실제 HTTP→OS provider→checks→A/B→완료 수직 조립은 다음 단위다.

### 기계 검사 capture의 공통 post_run 정리

- `d8a18a3..597f665` 독립 리뷰는 신규 핵심 계약 위반 없음으로 종료했다.
- Red→Green: concrete CheckRunner는 BeginCheck tx에서 check_capture resource를 기록한 뒤 실행한다. batch/check/operation key와 Run 소유를 연결하고 검사 결과/원본 출력·process identity는 삭제 전에 EvidenceStore에 보존한다. 순수 lifecycle fake에는 실제 OS capture를 요구하지 않는다.
- SQLite migration 019로 기존 자원 종류에 check_capture를 추가했다. 새로운 큐나 정리 상태 머신을 만들지 않고 기존 FinalizationDriver의 유한 실행/복구/증거 검증을 재사용한다. terminal 이전 삭제 금지, 결과 저장 실패/불명 실행 보존, 삭제 후 DB 기록 실패는 기존 observation 경로를 따른다.
- 실제 임시 Git/OS 검사에서 증거 hash 불일치 시 capture 유지, 정상 삭제 후 process directory 부재, 영수증 기반 Observe/repeated Remove, durable evidence 보존을 확인했다. no-spawn 결과는 record 파일 누락만으로 부재를 주장하지 않고 실제 capture directory 부재를 확인한다.
- 영향 checkrunner/sqlite/finalization race 및 lint 통과. app은 다음 단위에서 local execution/check cleaner를 자원 종류별로 조립하고 실제 변경 HTTP 흐름을 연다.

### 공통 검증·정리 phase 전체 검사와 큰 로그 반례

- `91f8e86` full 통과: lint/vet/실제 경계 차단/race/build/JSON fuzz/실제 preview binary smoke. app의 실제 임시 HTTP/OS 시나리오는 race suite에 포함되며 이 결과가 유료 provider나 G1/G2 운영 인수 완료를 뜻하지 않는다. smoke 출력의 오래된 ‘managed runtime 미구현’ 문구를 실제 분리된 검증 범위로 교정했다.
- 독립 리뷰 `597f665..91f8e86` 지적 수용: 800 KiB stdout은 capture 한도 이내지만 base64 evidence가 1 MiB를 넘어서 정리 parser만 거부했다. 실제 helper 출력으로 Red 재현 후 producer/consumer가 같은 4 MiB 상수를 사용하게 교정했다. 중복 키·필드·깊이 strict 검증은 유지한다.
- 큰 로그에서도 hash 불일치 삭제 차단, 정상 삭제/관측 복구/멱등과 원본 evidence 보존을 집중 race로 확인하고 lint 통과. 같은 작은 교정 때문에 full을 다시 반복하지 않는다.

### 독립 평가의 공개 후보 증거 입력

- 실제 변경 수직 경로를 조립하며 evaluator 입력에 고정 target만 있고 후보 manifest/보고서 참조가 누락된 것을 확인했다. 참조를 모델이 추측하도록 두지 않고 Red→Green으로 커널의 현재 Candidate와 batch를 함께 authority에 묶었다.
- 평가 입력에는 공개 후보 manifest·최종 제출 보고서와 target에 결합된 PASS 검사 결과/증거 참조를 제공한다. 다른 평가자의 세션·초안은 공유하지 않는다. 성공 검사 원문을 매 역할마다 복제하지 않으며 참조의 실제 hash는 확인한다. 필수 입력 한도는 그대로 적용한다.
- planning/integration 영향 시나리오 race 및 전체 lint 통과. Candidate JSON 표현에 snake_case 필드를 명시했으며 SQLite 컬럼 저장 방식은 바뀌지 않는다.

### daemon 변경 작업의 실제 수직 조립

- 테스트 선작성 Red 후 runtime 검사 명령 등록/환경 공급·프로젝트 보호 경로와 quick Router, CheckDriver/VerificationDriver, 종류별 RuntimeCleaner를 조립했다. 미등록 검사는 계획 단계에서 거부하며 실행 후 기준을 버리지 않는다.
- 실제 임시 Git·인증 HTTP·독립 OS helper로 코드(worker+A+B)와 비규범 문서(worker+A)를 실행했다. 실제 내용 검사와 후보/증거를 읽은 평가가 모두 PASS여야 완료한다. 원래 stable checkout은 유지하고 결과 bundle 보존→Run worktree 제거→AI/검사 capture 제거까지 확인한다. 유료 AI 검증이 아니다.
- 초기 수직 fixture가 구조화 blocker의 resource 접두사를 빠뜨려 완료를 놓쳤다. 실제 자료는 정리돼 있었으며 계약에 맞춰 관측 조건을 수정했다. local branch는 I07 실제 통합 확인 전이므로 `workspace:<run>:awaiting_integration`으로 남는다. 완전 정리를 주장하지 않는다.
- 시작/종료 drain에 이미 발급된 검사를 추가했다. pending 검사 실행 금지, Run 취소 의도 변경 금지, 중복 회수 금지, 전체 기한이 adapter detach로 사라지지 않음을 Red→Green으로 검증했다.
- app/planning/integration 영향 race와 전체 lint 통과. 기존 inquiry 경로도 함께 검증했다. 검증된 변경 결과를 읽는 공개 API는 다음 단위에서 제공한다.
- 첫 commit hook 전체 패키지 병렬 실행에서 수직 fixture의 15초 전체 대기를 초과했다. 기록상 Run은 done이고 자료 삭제도 진행 중이었다. 처리량 검사가 아니므로 fixture 전체 한도만 60초·종료 drain 10초로 조정하며 개별 Attempt/production 기한은 유지한다. 이 실패를 full 통과로 기록하지 않는다.

### 검증된 변경 결과 조회

- `91f8e86..a1bffc4` 독립 리뷰는 신규 핵심 계약 위반 없음. `a1bffc4..bf682cd`는 별도 읽기 전용 리뷰 진행 중이다.
- Red→Green: Run 소유자만 완료된 quick-code/document의 고정 후보·검증 batch를 읽는다. 최신 branch HEAD로 바꾸지 않고 candidate/step/plan/generation/계약과 실제 증거 hash·검사/A-B 판정을 확인한다. 아직 미완료·타 actor·증거 파일 손실은 성공 응답을 내지 않는다.
- `read resource_type=result`가 answer/validated goal에 해당하는 공통 API로 연결된다. 증거 참조 반환이 원격 병합·후처리 성공을 뜻하지 않는다. 실제 HTTP 변경 결과 전달 및 integration 반례 집중 race/lint 통과.

### 변경 수직 phase 전체 검사와 사용량 원장

- `17f68a6` full 통과: lint/vet/실제 경계 반례/race/build/JSON fuzz/preview smoke. `a1bffc4..bf682cd` 독립 리뷰는 신규 핵심 계약 위반 없음. 결과 조회 후속은 별도 리뷰 중이다.
- Red→Green: provider 최상위 완료 총계의 input/output/cached tokens만 기록하고 item/subagent 사용량을 중복 합산하지 않는다. 중복/부분/누락/음수/overflow는 unknown, 금액은 관측되지 않았으므로 unknown이다. stdout 원문을 보존한다.
- 실제 OS 경과 시간을 종료 record에 고정하고 재오픈 Collect에서도 동일하게 읽는다. SQLite migration 020의 Attempt usage는 회수/호출 예산 정산과 같은 tx에서 저장하며 같은 요청 재전송은 중복 차감하지 않고 변경 usage/transcript는 conflict다. legacy 행의 미관측 값을 0 비용으로 보정하지 않는다.
- 소유자용 `read resource_type=usage`는 Attempt별 역할/상태/usage/증거 참조만 제공한다. 실행 토큰·비공개 transcript 본문을 노출하지 않는다. token/cost 상위 예산 집행·quota 재개는 후속이며 호출 횟수만으로 이를 구현했다고 주장하지 않는다.
- process/localexec/integration 영향 race, 실제 HTTP 변경 사용량 조회 race, 전체 lint 통과. `bf682cd..17f68a6` 결과 조회 독립 리뷰도 신규 핵심 계약 위반 없음으로 종료했다.

### 현재 Attempt의 고정 스킬 조회 권한

- `17f68a6..d46cfc0` usage 독립 리뷰는 신규 핵심 계약 위반 없음. 금액/token 예산 집행은 관측 원장과 별도 범위로 유지한다.
- Red→Green: token hash의 유일 인덱스(migration021)로 현재 실행을 찾고 Run/plan/Step 또는 batch/기한/reservation을 검증한다. 시작 전 allocation 토큰·취소/revoke·다른 project·임의 역할/bundle·reference 경로 탈출을 거부한다.
- 공통 API의 managed guide/read가 실제 입력 manifest와 동일한 bundle을 공급한다. 파일 로딩 중 취소 반례에서도 반환 전 재검증으로 접근을 닫는다. HTTP는 operator와 worker principal을 혼합하지 않으며 worker의 사용자 cancel 권한을 거부한다.
- 실제 SQLite/불변 스킬 snapshot/인증 HTTP 시나리오와 기존 API·HTTP 경계 집중 race/lint 통과. provider MCP 자동 설정 주입과 worker submit/check/report는 후속이다. 기존 stdio proxy를 활용하며 새 DB/dispatcher를 만들지 않는다.

### 공통 API의 공식 MCP HTTP 전송

- `d46cfc0..1fb0e4e` 독립 리뷰는 신규 핵심 계약 위반 없음.
- Red→Green: 공식 Go MCP SDK의 Streamable HTTP를 daemon `/mcp`에 연결했다. 매 요청 Bearer 인증을 수행하며 세션에 이전 worker 권한을 유지하지 않는다. SDK stateless/JSON 응답과 본문 한도·동일 출처 보호를 사용한다. 별도 JSON-RPC 구현이나 상태 저장소를 추가하지 않는다.
- 공식 SDK client가 같은 연결에서 다른 worker 토큰을 사용했을 때 새 권한이 적용되고, revoke 후 공통 API가 호출되지 않는 시나리오를 race로 확인했다. 기존 공통 API/HTTP 인증 테스트와 lint 통과.
- provider 설정 자동 주입 및 실제 CLI↔MCP 실행 인수는 아직 별도다. 전송 지원만으로 ManagedMCP capability를 활성화하지 않는다.

### managed worker 제출·멱등 receipt·수집 보고서 연결

- 테스트 선작성의 미구현 API Red 후 공통 submit을 연결했다. 실제 SQLite/인증 HTTP/불변 evidence/후보 collector 시나리오에서 저장 실패 시 revoke·stop 없음, starting 중 접수, revoke 후 동일 receipt 재전송, 새 명령/변경 payload 거부를 확인했다.
- 설계 빈틈 교정: child가 부모 RecordStart보다 먼저 제출할 수 있어 starting의 발급 토큰도 접수한다. 인증은 신원 인식이고 각 API가 행동을 재검증한다. receipt·Step/revoke/stop/event는 원자적이며 재시도는 새 실행권을 만들지 않는다.
- 실제 종료 출력과 제출 보고서를 분리했다. local transcript가 수집 출력 artifact를 참조하며 공통 회수 driver는 고정 receipt 보고서를 후보 입력으로 선택한다. CLI 마지막 파일 누락 때문에 접수된 결과를 불완전 보고로 바꾸지 않는다. 종료 코드·dirty/usage 관측은 유지한다.
- 수집 중 제출 증거 읽기 실패는 Waiting(evidence_unavailable)·Attempt 회수 보류로 남고 복구 뒤 동일 Attempt의 답변 후보가 인수된다. 불필요한 finalizer가 추가되지 않는다. fake 프로세스 수명주기와 실제 SQLite/후보 증거를 검증했으며 provider 자동 MCP 연결/실제 CLI 호출 인수는 다음 단위다.
- 초기 추가 복구 fixture가 1초 management backoff 전에 즉시 재시도해 conflict로 실패했고 commit hook도 차단했다. production 한도는 유지하고 테스트 clock을 명시적으로 전진시켜 검증한다. evaluator MCP 제출과 advisory check/report는 미구현이며 작업자 경로로 우회시키지 않는다.

### 제출 경로 독립 리뷰: 원본 회수 증거 보존 교정

- `1fb0e4e..577bc7a` 리뷰의 원본 출력 검증 누락을 수용했다. MCP receipt 보고서를 후보로 선택한 뒤 원본만 손상시키면 terminal과 실제 runtime 삭제가 통과하는 두 반례를 Red로 재현했다.
- migration022로 RawOutputRef를 회수 tx에 별도 기록하고 terminal snapshot·정리 요청·삭제 receipt에 연결했다. 둘 모두 실제 원본 hash/크기를 검증하며 원본 손실 시 capture를 보존한다. 실제 exit/dirty/usage와 제출 보고서는 바꾸지 않는다. 과거 실행된 local 행의 미관측 원본 참조는 추정하지 않고 자동 완료/삭제를 차단한다.
- planning 실제 OS 삭제/SQLite terminal 두 반례 Green, 영향 integration race/lint 통과. 이 교정은 transcript 존재만으로 그 안의 참조까지 보존됐다고 간주하지 않는 계약을 명확히 한다.

### 실행기의 MCP 설정과 실제 SDK/OS 호출

- 테스트 선작성 Red 후 provider.managed_mcp 설정과 실행기 endpoint 단일 binding을 구현했다. RequireMCP 역할은 승인 입력에서 그대로 유지하며 endpoint 미준비는 실행 불가다. 유효한 loopback 주소 외 리다이렉션 목적·자격정보/쿼리·live rebind를 거부한다.
- 실제 임시 daemon/SQLite/Git stable source/독립 OS helper에서 공식 SDK로 guide→submit을 호출했다. 별도 CLI 보고서 파일 없이 receipt 보고서로 결과를 전달하고 process capture/Run 실행 자료가 삭제되며 공유 stable view는 보존된다. actual 원격 AI가 아니라 SDK/프로세스 전송 경계 검증이다.
- argv에는 endpoint·환경 변수 이름·required 설정만 전달한다. 토큰 값은 환경 전용이다. SDK는 internal/mcp 및 그 testdata 경계 안에 유지했다. 입력 loader 복잡도 lint를 넘긴 조건은 MCP 준비 검사 함수로 분리하고 기준을 완화하지 않았다.
- app/localexec 영향 race와 lint, 앞선 커밋 hook에서 전체 fast 회귀 통과. 다음은 공통 제출/증거/정리 phase full 검사이며 G1/G2 전체 완료는 아직 아니다.

### MCP/제출/증거 보존 phase 전체 검사와 legacy unknown 교정

- `7da3618`의 full 통과: lint/vet/실제 SQL·exec 경계 반례/race/build/JSON fuzz/preview binary smoke. 실제 app MCP helper도 race suite에서 검증했다. 실제 유료 provider와 G1/G2 전체 인수는 미완료다.
- `577bc7a..7da3618` 독립 리뷰의 legacy unknown 지적 수용. 이전 schema에서 실제 spawn 후 marker 실패→unknown→종료/회수된 행은 started만 검사한 원본 누락 차단을 우회했다. SQLite terminal과 실제 runtime 삭제 두 반례를 Red로 재현했다.
- 원본 누락 면제를 긍정적으로 미실행이 확인된 not_started로만 한정했다. unknown/빈 관측은 자동 완료·삭제를 차단한다. 해당 두 반례와 기존 미실행 증명 시나리오 race 통과. 작은 교정으로 full을 반복하지 않는다.

### Stop의 자연 종료 경합

- legacy 증거 교정 commit hook에서 실제 MCP fixture가 process_unknown 대기 중인 순간을 관측해 실패했다. 조사 중 running 관측 뒤 signal 전 소유 leader가 자연 종료되면 ESRCH를 곧바로 unknown으로 반환하는 경합을 확인했다. 실제 자식을 종료/회수한 뒤 신호 직전 경로를 호출해 Red를 결정론적으로 재현했다.
- leader 부재 때 전체 group을 다시 관측한다. group까지 사라진 경우만 exited이며 남은 자식/다른 birth/unreadable 상태는 계속 unknown이다. PID 부재만으로 완료하지 않는다.
- 실제 app 시나리오는 회수 중 보일 수 있는 process_unknown/cleanup_required/evidence_unavailable 전이를 기존 60초 한도 안에서 관측하고 최종 완료·증거·정리를 확인한다. 예산/결정/미지원 등 일반 대기는 계속 즉시 실패한다. 프로세스 race/소유권 검사와 MCP 실제 SDK/OS 시나리오 3회 집중 race, lint 통과. 전체 phase 재검사는 반복하지 않는다.

### Run 모델 실행 시간 예산

- 테스트 선작성 Red 후 승인 설정의 model_time_budget_millis와 기본 유한 호출 수×최대 역할 기한을 Plan snapshot에 고정했다. 필수 평가 시간 예비분도 유지한다. 명시 한도를 snapshot에서 제거/증가하는 변경은 거부한다. 이전 명시 한도 없는 plan의 호출/개별 기한 계약은 보존한다.
- migration023: 모델 시간 counter와 Attempt별 예약량을 추가했다. worker 및 A/B 전체의 호출/시간/발급을 같은 tx에서 예약한다. 실제 초과 시간은 그대로 정산하고 다음 A/B가 부족하면 부분 발급 없이 rollback한다. 미관측 시간은 예약 유지, 미실행 증명은 반환, 회수 재전송은 중복 차감하지 않는다.
- 실제 SQLite 시나리오(known/unknown/overrun/not_started), 승인 snapshot·legacy 계약, app 코드/문서/MCP 흐름 집중 race/lint 통과. HTTP budget 조회에서 실제 Attempt elapsed 합계와 집계 원장이 일치함을 확인했다.
- 자기 대조: 모델 프로세스 실행 시간 admission이며 사용자 대기·기계 검사·Stop/Collect 관리 시간과 분리한다. 모델 청구 시간/금액 hard cap이라고 주장하지 않는다. 토큰/금액은 관측 원장만 있고 상한 집행·예산 확장/재개는 후속이다.

### Run 한정 예산 증액 승인

- 시간 예산 커밋 `14a77a0`. `7da3618..14a77a0` 독립 리뷰에서 새 핵심 계약 위반 없음(정적 검토, 전체 재실행 없음).
- 실제 SQLite 경합/재전송/서비스 재구성, stale·본문 충돌·overflow·취소 거부와 실제 HTTP owner/worker 경계 테스트 선작성 Red→Green. 승인 원장(migration024)·증액 counter·Run CAS·event를 함께 저장한다. 증액은 spent/reserved/필수 gate 예비분을 초기화하지 않는다.
- 인증된 CLI/HTTP `run grant_budget`와 `read budget.grants`를 연결했다. 승인 사유·전후 상한·기존 사용량이 남으며 plan/설정 개정과 분리한다. legacy 시간 counter의 사후 활성화는 거부한다.
- 증액만으로 cleanup_required 등 대기를 해제하지 않는다. 별도 재개 predicate 구현이 다음 단위다. 관련 integration/protocol race 및 lint 통과. 전체 phase 검증은 아직 반복하지 않음.

### 실행 예산 부족의 한정 재개

- 증액 커밋 `74b9249`. worker/A-B 실제 발급 실패→영속 대기→부족한 증액 거부→충분한 승인→같은 Step 재개 시나리오를 선작성했다. 다른 input budget·미해결 effect·취소·foreign/stale 권한 반례와 dirty finalizer 공통 발급 시나리오 Red→Green.
- migration025에 다음 발급 전체의 요구량과 Step/revision을 저장한다. Run/Step 전이·workspace 예약 복원과 blocker 제거를 같은 tx에서 적용한다. 재개 자체는 새 Attempt/추가 비용을 만들지 않는다. 실제 발급은 기존 Claim/A-B 경로다.
- 자기 대조에서 기존 finalizer의 독립 예산 사전 검사가 필요한 양 없이 generic budget 대기를 만들던 불일치를 발견했다. 별도 사전 검사 대신 공통 발급에서 호출/시간을 확인하도록 교정했고 자동 마무리 1회 제한은 보존했다.
- CLI/HTTP `run resume_budget`는 최신 version과 소유자만 허용한다. 입력 bytes 부족/증거/정리/취소를 예산 증액으로 우회하지 않는다. 기존 candidate/batch·unknown 비용과 plan은 유지한다.
- 관련 integration/planning/protocol 집중 race 및 lint 통과. 예산 구현 묶음 완료 후 전체 phase 검증과 확정 커밋 독립 리뷰를 진행한다. 전체 하네스/G1/G2 완료는 아님.

### 예산 phase 검증과 최초 조회 예약 교정

- `4200ae0`에서 `bash scripts/verify-go.sh full` 통과: 23개 스킬, lint/vet, SQL/직접 exec 경계 반례, 전체 race/build, JSON/스킬 fuzz, 실제 preview binary smoke. app 80.4초/integration 78.7초. 실제 유료 provider/원격 G2-R은 포함하지 않는다.
- `14a77a0..4200ae0` 리뷰 P2 수용: 첫 inquiry의 예산 대기에서 공유 view 예약이 반환된 뒤 resume이 active만 만들고 다음 Claim은 unauthorized였다. 실제 Git/approved compiler/SQLite 시나리오로 원래 공간·다른 Run 준비 중·다른 Run 준비 완료의 세 경우 Red를 확인했다.
- 아직 Attempt를 발급하지 않은 원래 성공 preparation만 같은 tx에서 재점유한다. 고정 source/effect/generation 검증 실패는 전체 rollback한다. 다른 Run이 재준비한 view를 가로채거나 Plan.Source를 최신 ref로 교체하지 않는다. 그런 경우 별도 고정 출처 재준비/재계획은 후속이며 현재 waiting을 유지한다.
- 위 세 시나리오와 worker/finalizer/A-B budget resume의 집중 race, lint 통과. 전체 phase 검사는 작은 후속 교정에서 반복하지 않는다.

### 출처 보존 report 인박스

- stable_view 교정 커밋 `a71d7ac`; `4200ae0..a71d7ac` 독립 재검토에서 이전 지적 교정 확인, 새 핵심 계약 위반 없음.
- 사용자/worker 제보의 실제 SQLite 저장·DB rollback·멱등 재전송·취소 뒤 동일 receipt·본문 충돌·foreign/project/Run 지정 거부·소유자 조회를 선작성 Red→Green. 본문/출처와 Run event를 같은 tx에 저장하며, source_kind와 owner를 구분한다.
- 제보는 untriaged 관찰이다. 주장한 evidence ref를 자동 resolve/검증/인수하지 않는다. 제보가 worker 토큰을 폐기하거나 새 실행/Decision/스킬 활성화를 만들지 않음을 검사했다.
- 공식 SDK 실제 OS helper가 guide→report 2회 재전송→submit을 실행하는 실제 daemon 시나리오를 추가했다. report event 1건, 완료 후 HTTP로 원문·Run/Attempt/InputRef 조회, 추가 AI 호출 없이 정상 종료·정리를 확인했다. 정확한 테스트 이름 재확인 후 Red→Green(처음 no-tests 선택 결과는 근거로 세지 않음).
- 관련 integration/app race와 lint 통과. 상세/필드 검증 보강 후 집중 일반 테스트도 통과. P4 triage/원인 판정/교정 실행은 아직 미구현이며 인박스 저장을 개선 완료라고 표시하지 않는다.

### 평가자 제출과 MCP 공개 계약 교정

- 제보 커밋 `b1480a2`. `a71d7ac..b1480a2` 리뷰에서 MCP rd_read 공개 schema의 feedback_id 누락 지적 수용. 공식 SDK tools/list의 schema에 실제 API Request DTO를 적용하는 반례를 선작성해 nil guide=null 불일치도 확인했다. 새 필드 선언과 선택 객체 생략을 맞췄다. 이미 설치된 SDK 의존 jsonschema-go v0.4.3을 테스트의 직접 의존으로 표시했다(버전 추가/변경 없음).
- 평가자 제출 시나리오 Red→Green: token의 영속 역할로 schema를 선택하고 role/target/contract/batch를 재확인한다. receipt·토큰 폐기·stop intent만 기록하며 Step/batch는 검증 중을 유지한다. A만 접수/회수해도 최종 인수하지 않는다.
- report 저장/동일 receipt 비교와 회수의 원본 출력 보존은 worker와 공통 경로를 사용한다. 실제 SQLite/API 시나리오에서 starting 중 제출·재전송·역할 사칭·본문 교체·양쪽 stop/collect·원본과 제출 보고서 구분·최종 fan-in을 검증했다. OS 경계는 이 평가자 시나리오에서 fake이며 기존 실제 worker SDK/OS 시나리오도 관련 회귀로 함께 통과했다. 실제 유료 A/B provider MCP 인수는 아직 아니다.
- 관련 integration/planning/mcp/app race 및 lint 통과. 이전 전체 검증 이후의 좁은 API 확장으로 전체 full은 반복하지 않는다.

### 완료 후 정리의 유한 재시도 승인

- 평가자 제출 커밋 `be9514c`; `b1480a2..be9514c` 독립 리뷰에서 MCP schema 교정 확인 및 새 핵심 계약 위반 없음.
- 실제 SQLite/API 시나리오 선작성 Red→Green: 자동 2회 실패 뒤 owner 승인, 서비스 재구성/동일 command 재전송, 추가 2회 한도, stale·foreign·worker 거부, unknown 삭제의 재발송 금지, 최종 성공까지 기존 effect·실패 횟수·terminal Run 유지.
- migration027의 승인 영수증과 effect 한도/기한을 원자적으로 저장한다. 재시도는 AI/Run 재실행이나 실패 이력 초기화가 아니다. CLI `run cleanup status|retry`도 공통 control 경로로 연결했다(전송 시나리오 Red→Green).
- 실제 Git 보존/삭제 시나리오에서 retry가 취소 결과 폐기와 미머지 branch의 통합 대기를 우회하지 못함을 확인했다. 관련 integration/workspace/app 집중 race와 lint 통과. 삭제 성공 후 기록 불명은 기존 singleton 관측 복구가 선행하며 retry 자체에 별도 삭제/복구 실행기를 추가하지 않는다.

### 정리 retry 독립 리뷰의 회수 완료 unknown 교정

- `e7fa470` 리뷰 P2 수용: 실제 시작 관측 unknown 뒤 종료/회수가 완료되어도 start effect의 역사적 unknown은 남는다. 모든 unknown을 막는 retry 조건 때문에 이후 cleanup 실패의 owner 승인이 영구 거부되는 반례를 실제 SQLite 시작→unknown→회수→terminal→정리 한도 소진 흐름으로 Red 재현했다.
- 종료/회수된 같은 Run/Attempt의 start effect만 예외로 인정한다. 불명 start의 해당 Attempt에 대해 terminal 증거 수집 경로로 입력·원본·출력·transcript를 다시 검증하며 누락 시 승인을 거부한다. 시작의 unknown 이력을 성공으로 덮지 않는다. 실제 삭제 불명은 기존처럼 관측 선행이다.
- 집중 integration race와 lint 통과. 진행 중 I07 테스트/어댑터 파일은 교정 커밋 동안 명명된 stash에 보존했으며 이후 즉시 복구해 이어간다.

### 명시적 로컬 stable 반영의 첫 수직 경로

- unknown start 교정 커밋 `d43f7c5`; 독립 재검토에서 교정 확인 및 신규 핵심 계약 위반 없음. I07 작업 파일 stash는 복구·삭제 완료했다.
- 실제 Git 테스트 선작성 Red→Green: exact candidate 반영, 이후 작업 HEAD 비혼입, stale base/non-FF/symbolic ref/사용 중 checkout/다른 common dir 거부. SQL·권한 시나리오 선작성 Red→Green: 검증된 terminal 결과만 owner 승인, worker/foreign/다른 후보 거부, 같은 승인 재전송, 실행 전 의도, 응답 유실/DB 기록 실패 뒤 관측 복구, 증거 누락 시 미실행, pending 취소, Run goal/version·Attempt 수 유지.
- effect 자체에 `local-ff-v1` 승인·후보·batch/contract·repository identity·실제 관측을 저장한다. 새 큐/Job/상태 DB를 만들지 않는다. 결과 불명은 쓰기 재발송 없이 관측하며, unknown 관측은 대기로 남겨 재시도 루프나 terminal dispatch 누락을 피한다. 전송 전 거절은 failed로 구분한다.
- 실제 임시 daemon/HTTP/Git/OS provider helper의 quick-document worker→검사→평가→validated→owner 승인→local stable 반영 시나리오 race 통과. 사용자 checkout을 fixture에서 명시적으로 detach한 뒤 기존 checkout OID가 그대로이고 stable만 승인 후보로 전진하는지 확인했다. 실제 유료 AI/원격 PR 또는 보호 설정 검증은 아니다.
- 초기 capability는 완료된 validated Run의 별도 로컬 반영이다. 최초 merged goal·sync/PR/remote 보호·재승인·branch 폐기는 아직 미연결이다. 원래 goal을 소급 변경하지 않으며 지원 범위를 I07 §2.2에 명시했다. 관련 integration/Git/app 집중 race·lint 통과. 전체 phase 검사는 I07/I13 연결 경계에서 수행한다.

### 실제 로컬 통합 후 브랜치 폐기와 잔여물 수거

- 로컬 통합 커밋 `8183898`; `d43f7c5..8183898` 독립 리뷰에서 신규 핵심 계약 위반 없음. 원격/최초 merged goal 지원은 여전히 별도다.
- 실제 Git 테스트 선작성 Red→Green: 원본 worktree가 남아 있거나 Integration이 unknown이면 branch 삭제 거부, 통합·소유 확인 후 삭제, 같은 이름이 같은 OID로 재생성돼도 이전 key로 재삭제하지 않음.
- 기존 daemon HTTP 시나리오를 ‘통합됐지만 awaiting_integration 잔여 branch가 남음’으로 Red 재현했다. 기존 FinalizationDriver/effects/resources에 remove_branch를 연결하고 stable 포함 관계·expected tip·worktree 부재·bundle 복원 증거를 검사한 후 Green. 결과·안정 branch는 보존하고 Run 소유 자원 모두 removed와 finalization complete를 관측한다.
- 실제 Git+SQLite 장애 주입에서 삭제 성공 후 DB commit 실패→startup 부재 관측→최종 완료를 확인했다. 삭제 호출은 1회이며 이미 성공한 보존/워크트리 제거를 반복하지 않는다. 통합 성공 tx는 기존 부모 관리 기한을 한 번만 연장하고 새 단계 재평가를 예약한다. 일반 cleanup retry에도 통합이 확인된 branch action만 포함한다.
- 관련 workspace/integration 집중 race·lint 통과, 실제 HTTP/OS 최종 연결 시나리오 race 통과. 이 로컬 묶음 커밋 이후 phase full을 수행한다. Docker·원격 squash/rebase·cancelled 결과 폐기·미관측 이름 재사용의 새 승인 경로는 구현 완료로 표시하지 않는다.


### 로컬 통합/정리 phase 검증

- `55c96fd`의 전체 검사에서 23개 스킬·lint/vet·실제 경계 반례·전체 race 통과를 확인했다(app 104.1초, integration 95.7초, workspace 87.5초). 컨텍스트 복구 후 마지막 프로세스 결과를 가져올 수 없어 완료 여부가 남은 build/fuzz/smoke만 다시 실행해 통과했다. 이미 확인한 전체 race는 반복하지 않았다.
- `8183898..55c96fd` 독립 리뷰: 원본 보존·workspace/branch ownership·통합 근거·generation·삭제 전 marker 및 기록 실패 후 관측 복구에 새 핵심 계약 위반 없음. 실제 유료 모델·원격 서비스 검증은 포함하지 않는다.

### 작업 중 유한 참고 검사와 최종 게이트 분리

- 실제 Git/프로세스 테스트 선작성 Red→Green: dirty 상태에서도 승인 검사 PASS/FAIL·관측/출력 증거를 남기되 후보 target을 주장하지 않는다. 참고 결과가 정식 CheckOutcome/RecordCheck로 인수되지 않으며 capture 정리는 작업 파일을 변경하지 않는다.
- 실제 SQLite/API 시나리오 선작성 Red→Green: 현재 mutable worker·고정 check ID, command 멱등성/본문 충돌/다른 프로젝트 거부, Attempt당 3회, 실행 전 effect/capture 등록, 불명 spawn identity 보존/서비스 재구성 후 회수, 취소 후 동일 결과 조회. 입력/출력 증거 실패·pending 복구/취소의 미실행도 확인했다.
- 기존 Run dispatcher/CheckDriver/process/resource를 확장했다. 새 큐·검증 batch·모델 호출 없음. 완료 결과는 같은 Run/Step/Attempt에 정보만 추가하고 gate/상태 인수를 수행하지 않는다. daemon 도구 요청은 최대 20초 대기로 불필요한 모델 polling을 줄인다. 실행은 승인 검사 timeout·Attempt 남은 기한·30초 중 최소값이다.
- 실제 공식 MCP SDK/daemon/OS helper가 dirty 작업 중 check를 요청·재전송하고, 이어 commit→정식 검사→평가→보존/후처리로 진행했다. 참고 실행 1회·정식 검사 별도 유지·추가 Attempt 없음·모든 검사 capture 제거를 race로 확인했다(13.3초). 실제 유료 AI는 아니다.
- I04에 초기 policy와 비보장 범위(검사 중 파일 불변 증명 없음)를 명시했다. assist/evaluator 검사·일반 셸/인자 지정은 미지원이며 권한을 넓히지 않았다. 영향 integration/checkrunner/domain race와 lint를 실행하고 단계 커밋 후 독립 리뷰한다.


### 참고 검사 독립 리뷰: Start 전 장애 복구

- 참고 검사 커밋 `a1d35f3`의 기본 전체 hook 통과(app 114.6초). `55c96fd..a1d35f3` 독립 리뷰 P2 수용: effect/capture 소유 등록 뒤 process.Start 전 종료나 source.Inspect 실패 시 없는 marker의 Lookup 오류가 영구 executing을 남겼다. 참고 검사뿐 아니라 같은 어댑터의 정식 검사에도 적용된다.
- 실제 임시 Git/process 테스트를 선작성해 미시작 복구 실패 Red를 확인했다. partial handle 전체가 비어 있고 ObserveOperationAbsent가 캡처 디렉터리 전체 부재를 확인한 경우만 ERROR 증거를 저장한다. `recovered_capture_absent`는 PASS도 새 실행도 아니다. 원래 effect는 기존 기록/cleanup 경로로 정산한다.
- 관측된 spawn identity 또는 marker만 사라진 실제 capture는 오류/보존을 유지한다. 출력 증거 확인 뒤 부재 정리를 허용하며 source 검사 실패 후 복구도 같은 시나리오로 검증한다. 영향 checkrunner race/lint를 수행한다.
- 진행 중 Blueprint 순수 계약 파일 4개는 명명된 stash에 보존했고 이 교정 커밋 후 즉시 복원한다. 다음은 독립 교정 확인과 P3 기계적 Gate 0/의존 범위 계약이다. P3 실행 활성화나 G3 완료를 주장하지 않는다.


### P3-A: Blueprint 기계 계약과 의존 범위

- 미시작 복구 교정 커밋 `c0fdf7c`; `a1d35f3..c0fdf7c` 독립 재검토에서 이전 지적 교정과 신규 핵심 결함 없음을 확인했다. Blueprint 파일 stash는 충돌 없이 복원·삭제했다. 첫 Blueprint DTO/API 부재에서 테스트 선작성 Red→Green.
- 4-Slice 시나리오에서 JSON 저장 순서가 바뀌어도 같은 직렬 순서이며, 가운데 Slice 실패는 명시 의존하는 뒤쪽만 포함한다. 앞선 진전과 같은 파일을 쓰지만 독립인 Slice는 무효화 목록에 넣지 않는다. 이는 자동 파일 복원 권한이 아니다.
- 순환/없는 의존·VR 미커버·미등록 검사·승인 범위 이탈·stale Run/revision·미결 결정·복구 상한 초과·이른 checkpoint를 거부한다. review 기반 조건에 매 Slice full을 강제하지 않으며 planner의 자체 approved 필드는 strict JSON에서 거부한다.
- 경량 기계 검사의 한계를 I08 §3.1에 명시했다. 의미 품질·청사진 승인·실행 권한까지 문자열 검사로 대체하지 않는다. parser/graph는 외부 실행·저장 없이 순수 Go이며 새 scheduler/lock은 없다. 영향 workflow/domain race와 lint 통과.
- 아직 dev-feature를 router/daemon에서 활성화하지 않았다. 다음은 artifact 대상 plan/gate와 청사진 승인·동적 Slice 계약/누적 진전 연결이다. P2의 원격/추가 복구 제어와 G1/G2/G3 인수도 남아 있다.


### P3-B: artifact 대상 plan/gate의 검증 관측

- Blueprint 계약 커밋 `114d616`; workflow/domain race·lint 및 기본 전체 hook 통과. dev-feature 실행 활성화와는 분리된 계약이다.
- 실제 SQLite/evidencefs 시나리오 선작성 Red에서 기존 VerificationDriver의 commit 전용 conflict를 확인했다. artifact ref ID/hash와 실제 bytes를 관측하는 경로를 추가하고 공통 평가자/회수/fan-in을 그대로 사용해 Green.
- 연결 테스트에서 기존 evaluator input이 모든 Step에 자기 worker Attempt가 있다고 가정해 독립 gate에서 conflict를 내는 불일치도 드러났다. gate에 producer ID를 억지로 할당하지 않고 직전 인수 후보·모든 선행 Step 인수·원래 producer 종료/세대/소유를 다시 확인하도록 교정했다.
- plan 생산자→계획 평가→선행 후보를 이어받는 독립 gate→별도 평가에서 producer 1회+평가 2회만 발급되고 Git 관측 0회임을 확인한다. gate 후보의 producer 바꿔치기도 거부한다. 본문 유실은 평가 발급을 막고 평가 후 변조는 최종 인수를 막는다. 테스트 보고서의 nil coverage 배열은 schema가 요구하는 명시 빈 배열로 교정했다(판정 기준 유지).
- 영향 integration race·lint 통과. 실제 OS planner/유료 provider, artifact 기계 검사·청사진 승인·RunDriver의 dev-feature 실행 연결은 아직 미완료다. 기존 commit 검사/관측 경로의 회귀도 함께 확인했다.


### 반복 전체 테스트를 줄이는 커밋 검사 범위

- artifact gate 커밋 `879b8c1`의 기본 hook 통과(app 94.7초/integration 55.6초). P3 초입 `c0fdf7c..879b8c1`의 읽기 전용 리뷰에서 새 핵심 계약 위반 없음으로 확인됐다.
- 작은 변경마다 기존 pre-commit이 모든 실행 테스트를 반복하는 비용을 확인했다. 사용자의 ‘영향 검증 우선·전체 검증은 phase 경계’ 지침에 맞춰 staged package 검사 모드를 도입한다. 훅 우회가 아니라 전체 컴파일·린트는 유지하고 실행 범위만 명시적으로 구분한다.
- 임시 실제 Git/Go 프로젝트 테스트를 먼저 작성하고 선택기 부재 Red→Green. 변경 package/하위 testdata·rename 양쪽·삭제/기반 변경 fallback을 확인한다. 관련 없는 실행 테스트는 생략하면서 다른 package의 컴파일 오류는 전체 compile-only 검사에서 차단한다.
- 영향 시나리오는 메인 구현자가 별도 실행해 기록하며, 선택기가 의미적 영향까지 증명한다고 주장하지 않는다. static/full에 선택기 자체 시나리오를 추가하고 기존 fast/full 명령·Node 스킬 필수 검증은 유지한다. 기반 변경인 이 커밋 자체는 전체 기본 테스트 대상이다.

### 커밋 검사 리뷰: harness 밖으로 이동하는 파일

- `c7e978e` 독립 리뷰 P2 수용: 선택기는 rename 양쪽을 처리하지만 최초 hook 경로 분기가 새 경로만 보면 검증 자체가 누락된다. 실제 임시 Git에서 Go 파일을 docs로 이동하고 실제 hook을 호출하는 테스트를 먼저 추가해 Red 재현했다.
- hook 최초 목록에도 `--no-renames`를 적용한다. 전체 컴파일/린트·영향 package 선택에 원본 삭제가 전달되며 동일 반례 Green. 임시 fixture의 verifier는 호출 여부만 기록하며 제품 검증 성공을 대체하지 않는다.
- 진행 중 Slice 진전 테스트는 명명된 stash에 잠시 보존했고 교정 커밋 후 복원한다. 작업 트리의 미구현 테스트를 숨긴 상태로 기능 완료를 주장하지 않는다.

### P3-C: 인정 진전을 다음 Slice의 변경 기준으로 연결

- hook 교정 `0d4f64b`의 독립 확인에서 이전 지적 해결·추가 핵심 문제 없음. Slice 테스트 stash 복원/삭제 완료.
- 실제 SQLite/evidencefs 테스트 선작성 API 부재 Red→Green: 첫 Slice fast PASS→다음 Step 입력에 인정 후보 전달→수집 재확인. 인정 증거 유실 시 추가 Attempt/예산 소비 전 차단하며, 수집 후 선행 후보 교체는 저장 tx에서 거부한다.
- 후보 어댑터의 기존 Run base→HEAD 범위 비교는 여러 Slice에서 앞선 정상 경로까지 현재 Slice 범위 위반으로 처리한다. 입력 manifest에 고정한 인정 진전을 기준으로 delta를 계산하도록 교정했다. 실제 evidencefs/입력 복원과 관측 어댑터 시나리오에서 이전 경로 비혼입, 입력 기준 누락/변경, 조상 관계 단절 거부, 후보 manifest 기준 보존을 확인했다. 실제 Git의 조상/경로 계산 구현은 기존 검사된 ChangedPaths를 재사용한다.
- 인정 후보는 선행 accepted Step·finished PASS batch·contract/producer/workspace/세대와 일치해야 한다. worker 선언은 권한이 아니며 현재 Slice 재시도도 기준을 새 HEAD로 옮기지 않는다. 공개 진행 요약과 immutable input에만 연결하고 평가자 비공개 대화를 복사하지 않는다.
- I08 §4.1에 동일 revision 진전과 checkpoint/재계획 원장의 경계를 명시했다. 생산 compiler/router의 dev-feature 활성화는 아직 미완료다. 영향 integration/candidate/contextassembly/planning/domain race·lint와 커밋 hook으로 검증한다.

### P3-D: 계획 artifact 생산과 구현 완료 경계

- 진전 연결 `705325a`의 독립 리뷰에서 새 핵심 계약 위반 없음. 현재 HEAD를 진전으로 쓰지 않는 점과 입력/저장 재확인 경계를 확인했다.
- 계획 수집 테스트 선작성 unsupported Red→Green. 별도 `plan-v1` schema를 추가하고 기존 worker/evaluation schema bytes는 유지한다. JSON 제안의 고정 본문·수집 전후 source·원래 비변경 실행 관측을 연결한다. plan schema는 completed 본문과 needs_decision을 구분한다. 잘못된 Blueprint schema 내용도 제안 증거로 보관되며 Gate 0가 후속 판정한다.
- 실제 SQLite artifact 계획→gate 인수 시나리오를 연장하여 기존 FinishRun이 계획만으로 validated를 완료하는 Red를 재현했다. validated의 마지막 후보가 commit이어야 하고 마지막 Step이 plan이면 안 되도록 교정했다. 조회 answer 및 commit 최종 gate 완료는 유지한다. 최종 A/B·청사진 승인까지 이 조건만으로 보장한다고 주장하지 않는다.
- 계획 source의 dirty/이동/다른 소유, 본문 누락/형식 불일치 반례를 확인했다. source가 변한 계획은 ownership 판정을 보류하므로 자동 마무리로 코드 변경을 덮지 않는다. 영향 candidate/domain/integration race·lint 통과. localexec는 plan-v1 capability를 선언하며 실제 provider 호출은 아직 미검증이다.
- 다음: artifact 기계 검사와 dev-feature 계획/승인 compiler·dispatch 연결. 합성 승인 입력을 사용하는 수집 테스트이며 production compiler가 dev-feature를 이미 발급한다고 간주하지 않는다.

### P3-E: Blueprint 기계 검사와 공통 검증 effect

- 계획 산출물 `007ad33` 독립 리뷰: 새 핵심 계약 위반 없음. 계획 source 관측과 validated 완료 분리 교정 확인.
- 실제 SQLite/evidencefs 시나리오 선작성 패키지 부재 Red→Green. fixed artifact와 Plan의 승인 Boundary를 기존 run_check effect/CheckDriver/RecordCheck에 연결했다. 정상 제안 PASS·경로 확장 FAIL·본문 유실 ERROR를 실제 진단 증거와 함께 기록한다. 기계 PASS는 품질·청사진 승인·Run 완료를 의미하지 않는다.
- 출력 증거 실패 및 DB commit 실패 시 부분 PASS가 없고 기존 executing effect가 남는다. 재구성한 driver가 같은 고정 입력을 순수 재계산해 정산하며 추가 Attempt·외부 프로세스·check_capture는 0개다. native capability 미등록은 effect 발급 전에 거부한다. commit 셸 검사/참고 검사 경로는 기존 어댑터를 유지한다.
- BlueprintBoundary를 Go domain DTO로 옮겨 Plan에 고정하고 workflow는 타입 별칭으로 기존 순수 검증을 유지한다. native check는 고정 ID/version/hash/기한이며 임의 args/실행 파일을 받지 않는다. 입력/출력 evidence I/O 외 부수 효과가 없어 외부 실행의 ‘재발송 금지’와 다른 복구 조건을 I05에 명시했다.
- 관련 integration race와 domain/workflow 회귀·lint 통과. production daemon의 dev-feature admission/compiler 연결 전이므로 native capability의 daemon 등록도 그 연결 단위에서 수행한다. Frame 생성/연결·Gate0 승인·동적 Slice Plan·checkpoint/recovery 및 P2 잔여/P4~P5는 계속 남아 있다.

### P3 기반 묶음 전체 검사와 native 발급 리뷰 교정

- `5b3ac78`에서 `bash scripts/verify-go.sh full` 최종 exit 0 확인. 23개 스킬, lint/vet, 실제 SQL/exec 금지 반례, staged 선택기/rename hook 반례, 전체 race(app 122.5초/integration 106.4초/workspace 92.8초/planning 84.3초), build, JSON/스킬 fuzz, 실제 바이너리 preview smoke 통과. 실제 유료 AI·원격 인수·dev-feature 자동 실행 완료와는 구분한다.
- 독립 리뷰 P2 수용: native runner가 존재해도 미지원 version/hash/args는 beginCheck 후 거절되어 영구 executing이 될 수 있었다. 세 경우 모두 실제 SQLite에서 Red 재현했다. 전용 ArtifactCheckRunner 포트가 부수 효과 없는 Validate를 필수 제공하고 CheckDriver가 발급 전에 호출한다. 실제 계산/복구의 검증도 유지한다.
- 반례 Green은 오류 반환뿐 아니라 effect가 pending으로 남고 owner 취소가 cancelled terminal에 도달함을 확인한다. 관련 integration race/lint와 단계 hook을 수행하며 전체 phase 검사를 다시 돌리지 않는다.

### P3-F: Frame 계약과 고정 계획 본문 인계

- native 사전 검증 교정 `6c27814` 독립 리뷰에서 이전 지적 해결·추가 핵심 문제 없음.
- Frame DTO/검사·PlanningContext API 부재 Red→Green. Frame native 검사는 현재 Run/revision, 목표/인수 조건, 미결 없음만 확인한다. 의미 품질이나 승인까지 문자열 검사로 대체하지 않는다. 기존 순수 artifact runner와 effect를 재사용한다.
- 실제 SQLite/evidencefs에서 Frame 인수→본문 유실 시 다음 claim 차단→복원 후 Blueprint input 준비→고정 본문/후보 동일성→수집 시 context 누락 거부를 확인했다. Frame 검사로 추가 AI Attempt를 만들지 않으며 실제 작업자 두 번만 발급한다.
- PlanningContext는 immutable manifest에 고정되고 복원 시 본문/manifest/report 증거를 확인한다. 공개 본문은 compiler의 구조화된 진행 요약에 담고 이전 세션/평가자 입력을 전달하지 않는다. 다른 revision·유실 본문·누락 수집 context 반례와 실제 요약 본문 보존을 테스트했다.
- 영향 integration/workflow/contextassembly/planning/candidate race와 lint를 수행한다. Frame/Blueprint production compiler, Gate 0의 전체 계획 검토 범위·승인, dynamic Slice Plan/회복 및 daemon 활성화는 아직 다음 단위다. 자동 실행을 먼저 열지 않는다.

### P3-G: 개발 계획 compiler와 역할별 실행 계약

- Frame 인계 `f74902e` 독립 리뷰에서 추가 핵심 계약 위반 없음. compiler/설정 API 부재 Red→Green으로 dev-feature 계획 phase를 연결했다. 생산 router/daemon의 자동 실행은 계속 미지원이며 quick 활성화가 개발 실행까지 열지 않는 반례를 확인한다.
- 설정은 여섯 phase 템플릿과 구현 검사 카탈로그/복구 한도/승인 모드를 명시한다. 처음에는 Frame·Blueprint·Gate0만 고정 snapshot으로 컴파일한다. 변경성 작업 없음, 경계 변조 거부, 계획 high effort와 별도 구현 low 정책, 필수 final full/A-B·native 정의를 약화할 수 없음을 확인했다.
- 실제 조립 입력 테스트에서 작성자가 출력 schema와 승인 검사 목록을 받지 못하는 Red도 발견했다. planning_task에 본문 schema·boundary·제안/결정 지침을 추가해 Green. JSON Schema는 문자열로 인코딩하여 표준 camelCase 키 때문에 기존 wire 엄격성을 완화하지 않았다. schema와 native 핵심 예제의 일치·임의 approved 필드 거부도 검사했다.
- I08에 승인 출처를 구체화했다. within_scope는 설정으로 위임된 경계 내 독립 Gate0 PASS에 근거한 정책 승인, owner는 고정 후보의 사용자 승인이다. 모든 요청에 무조건 사람 승인을 추가하지 않으며 설정 누락도 승인으로 간주하지 않는다. owner의 AI 생략 경로는 native gate를 유지하고, 실제 승인/실행 revision 활성화는 후속이다.
- planning/workflow/domain 및 관련 integration race·lint 통과. 남은 연결: Gate0의 Frame+Blueprint 평가 입력, 승인 원장·예산 보존형 실행 revision, Slice/영역/final 생성, gate 실패/국소 복구, 실제 daemon/provider 시나리오. 이 compiler 단위만으로 dev-feature 인수를 주장하지 않는다.


### P3-H: Gate 0의 Frame/Blueprint 동시 검토 입력

- 계획 compiler `e5c7cf5` 독립 리뷰에서 추가 핵심 계약 위반 없음. Gate 0 context API 부재 및 공개 본문 누락 Red→Green. 기존 고정 artifact 검증/평가 경로를 확장했고 별도 worker나 AI 검사를 추가하지 않았다.
- 실제 SQLite/evidencefs에서 Frame→Blueprint native PASS→Gate 0 평가 1회→인수를 연결한다. Blueprint가 사용한 Frame을 batch에 고정하고 Gate 0에서도 같은 출처를 요구한다. Gate 시작 전 Frame 출처 변경이 기존 코드에서 수용되는 반례도 Red→Green으로 교정했다. 평가 발급 전/후 본문 유실과 평가 후 출처 변경은 인수를 막으며 복원 후 동일 batch로 회복한다. 총 planner 2회+평가 1회다.
- artifact 현재 본문 target_body와 공개 planning_context를 입력 manifest에 보존하고 복원 시 증거를 확인한다. production compiler/ContextAssembler 시나리오에서 실제 Frame·Blueprint 본문이 평가 prompt에 함께 들어가는 것을 확인했다. 다른 평가자의 대화는 전달하지 않는다. 검증 batch의 optional JSON 확장이며 별도 DB 원장은 만들지 않는다.
- 영향 integration/planning/contextassembly/domain race와 lint·단계 hook으로 검증한다. 합성 계획과 실제 저장/기계 검사·입력 조립에 대한 검증이며 실제 AI 의미 평가나 청사진 승인/실행 활성화 인수는 아직 아니다. 다음은 승인된 Blueprint의 실행 계약 확장 및 예산 보존형 revision 전환이다.


### P3-I: Blueprint의 실행 단위 확장

- Gate 0 입력 `686e2b1` 독립 리뷰에서 추가 핵심 계약 위반 없음. `ExpandDevelopment` API 부재 Red→Green. 네 Slice/한 checkpoint fixture로 fast와 영역 검사, 마지막 full/A/B를 분리했다. 저장 배열 순서와 무관한 동일 실행 순서·각 단위의 경로/VR·템플릿 요구·역할 보존을 확인한다.
- Blueprint가 다른 full 목록을 제시해도 설정의 필수 final 검사를 제거하지 않는다. approved boundary와 settings의 검사 카탈로그/복구 한도가 다르면 혼합하지 않는다. review-only Slice에 가짜 기계 검사나 매 Slice A/B를 추가하지 않는다. workflow race·lint 통과, 단계 hook 수행.
- 설계 대조에서 공통 커널의 빈 검증 거부와 review-only Slice의 차이를 확인했다. I08에 후보 구조 인수와 최종 품질 인수의 연결 필요를 명시했다. 현재 순수 확장만 추가했으며 실행 활성화/빈 검증 허용은 아직 하지 않았다. 후속 compiler는 이 단위를 고정 계약으로 저장하고 승인/비용 보존형 revision 전환에 연결한다.


### P3-J: 다음 실행 revision의 고정 compiler/입력

- 확장 단위 `6c24c01` 커밋 후 실행 compiler API 부재 Red→Green. `CompileDevelopment`는 동일 원문/설정/스킬/경계/예산 정책을 보존하고 다음 revision의 Slice/final 계약만 준비한다. 기존 Run 객체·DB·예산·workspace를 변경하지 않는다. source는 planning snapshot·Frame/Blueprint·Gate0 batch ID/version이며 승인 증명으로 취급하지 않는다.
- 실제 evidencefs/ContextAssembler에서 두 Slice의 각 경로·low effort·해당 done condition만 전달하며 최종 A/B에는 전체 VR의 의미를 전달함을 확인한다. 처음 입력에서는 조건 본문이 누락되는 Red가 있었고 development_task를 연결해 교정했다. final 역할 제거·이전 revision 혼용·다른 출처 revision·본문 유실 시 계약/입력 복원을 거부한다. 계약마다 전체 청사진을 AI에게 반복 전달하지 않는다.
- 초기 SetPlan으로 execution proposal을 등록하면 통과하는 실제 SQLite 반례를 Red 재현했다. 해당 초기 경로는 명시 unsupported이며 Run/예산에 변화가 없다. 후속 승인 활성화가 실제 Gate0/owner 또는 within_scope 정책과 현재 누적 비용을 검증하도록 I08 경계를 명시했다.
- 영향 planning/domain/contextassembly/workflow race 및 핵심 integration·lint·단계 hook으로 검증한다. 아직 승인 원장/활성화 tx·review-only 구조 인수·gate 실패 복구·daemon dev-feature dispatch는 연결 전이다. 현재 compiler 테스트는 고정 합성 Gate0 출처를 사용하며 실제 승인 완료나 개발 Run 인수를 주장하지 않는다.


### P3 실행 계약 독립 리뷰: 선택 검사로 완료 조건 우회

- `686e2b1..4c88db4` 독립 리뷰 P2 수용. 선택 fast 검사가 done condition의 유일한 증거인 제안을 확장하면 그 검사 FAIL도 Slice PASS가 되는 반례를 직접 Red 재현했다. 최종 A/B가 있어도 중간 진전 인정 기준이 비어 있으므로 교정한다.
- done_conditions.checks의 모든 참조는 필수 검사여야 하며, checkpoint에는 최소 한 필수 검사를 요구한다. optional 진단은 fast/checkpoint 목록에 추가할 수 있고 완료 조건으로 간주하지 않는다. 순수 parser·확장 반례와 optional 진단 유지 시나리오 Green.
- native Blueprint 의미가 바뀌므로 version 2와 definition hash를 함께 변경했다. 구 정의를 같은 ID/hash의 새 의미로 재해석하지 않는다. 기존 미지원 정의의 발급 전 거부 경로를 유지하며 dev-feature 운영 활성화/DB 이전은 하지 않았다.
- workflow/domain race, 관련 planning/integration race·lint 통과. 추가 전체 재검증 없이 단계 hook과 독립 교정 확인을 수행한다. 승인/활성화 작업은 이 교정 후 계속한다.


### P3-K: Gate 0 승인과 비용 보존형 실행 활성화

- 선택 검사 교정 `dd79d12` 독립 확인에서 이전 P2 해결·신규 핵심 결함 없음. 승인 API/포트/원장 부재 Red→Green. migration 028은 Run/명령 멱등성과 이전 revision당 한 전환을 저장한다. 기존 Run·plan·batch·workspace/예산 경로를 재사용하며 새 큐/락은 없다.
- 실제 SQLite/evidencefs·native Frame/Blueprint/Gate0 인수 후 within_scope/owner를 구분한다. owner의 무승인 호출·다른 target 거부, 동시 승인 2개→한 receipt, 서비스 재구성 후 동일 receipt, 변경 재전송 거부를 확인했다. 기존 planner 2회+review 1회에서 활성화로 추가 Attempt가 생기지 않는다.
- 초기 예산에 별도 owner grant를 한 뒤 spent/reserved/granted call·model-time hold를 모두 보존한다. 이전 accepted 단계는 그대로이고 같은 Run의 다음 revision 첫 Step만 ready다. 예산 부족·저장 실패·컴파일 중 취소/Gate 변경·증거 유실·종료 불명 외부 effect는 활성화를 막는다. 실패 시 새 Plan/receipt가 남지 않는 실제 rollback을 확인했다.
- 실제 활성화 state/DB 검증은 고정 compiler port fixture, 실제 compiler의 출처/입력 검증은 별도 evidencefs 테스트다. 전체 production compiler→daemon/provider 개발 Run 인수는 아직 아니다. 영향 integration/planning race·lint 통과, 단계 hook 수행. 다음: review-only Slice의 구조 인수·gate 실패/국소 회복·owner API/대기·daemon 연결. 운영 DB/원격은 변경하지 않았다.


### P3 활성화 리뷰 교정: 인용 증거와 역사적 unknown 시작

- `dd79d12..82fc0c1` 독립 리뷰 P1/P2 모두 수용. review-only 진행 변경은 명명된 stash `p3-review-only-wip-before-activation-review-fix`에 보존하고 이 교정을 먼저 수행한다.
- 실제 native 계획/Gate0 인수 뒤 별도 인용 증거만 유실되면 활성화가 허용되는 Red를 재현했다. verificationOutcome 재평가로 인용 증거/coverage/판정을 다시 확인하고 저장 시 검증한 batch version/출처를 대조한다. 새 AI 평가 호출은 없다.
- 첫 planner의 RecordStart(unknown)→실제 종료/회수→Frame/Blueprint/Gate0 PASS 뒤에도 활성화가 conflict인 Red를 재현했다. 동일 Run/Attempt가 종료·회수되고 고정 입력/출력/원본 출력/transcript가 검증된 역사적 시작 effect만 예외로 인정한다. 기존 terminal/cleanup 증거 규칙을 재사용하며 unknown 이력을 바꾸지 않는다. 입력 증거 유실 및 실제 unresolved effect는 계속 차단한다.
- 관련 integration race·lint 통과, 단계 hook 및 독립 재확인을 수행한다. 원래 review-only 변경은 교정 커밋 후 복원한다. 운영 데이터/원격/daemon admission 변경 없음.


### P3-L: review 전용 Slice의 구조 인수

- 활성화 교정 `f31b7fb`의 독립 확인에서 이전 P1/P2 해결·추가 핵심 결함 없음. review-only stash는 충돌 없이 복원/삭제했다. 필드/API 부재 Red→Green으로 필수 fast 검사가 없는 Blueprint Slice의 명시적인 review_deferred 계약을 연결한다.
- 실제 SQLite/evidencefs 승인→실행 revision→work 후보에서 새 check/평가자 없이 source를 1회 재관측하고 진전을 인수한다. PASS 사유 quality_deferred_to_final을 남긴다. Target만 선언하는 직접 판정 거부·dirty ERROR·마지막 full/A/B 의무·Run 미완료·모델 Attempt 추가 없음(계획2+Gate01+worker1)을 확인했다. source inspector/실행 compiler는 포트 fixture이며 실제 Git/OS 검증과 구분한다.
- production compiler의 review-only Slice 계약 복원과 입력 검증도 확인한다. 설정의 수동 표식·quick opt-out·필수 final 없는 계획은 거부한다. optional 진단은 유지하며 완료 조건의 required 검사를 약화하지 않는다. 영향 integration/domain/workflow/planning/contextassembly race·lint와 단계 hook 수행.
- 다음: 독립 gate 실패를 실제 producer에 연결하는 유한 대기/복구, owner 승인 전송/대기, RunDriver/daemon dev-feature admission 및 실제 여러 Slice 실행. 전체 개발 workflow 완료나 실제 AI 의미 평가 완료로 보고하지 않는다.


### P3 계획/활성화 묶음 전체 검증

- `f6e40d0`에서 `bash scripts/verify-go.sh full` 최종 exit 0 확인. 23개 스킬, lint/vet, SQL/exec 금지 반례, 변경 검사 선택기/rename hook 반례, 전체 race, build, JSON/스킬 fuzz, 실제 바이너리 preview smoke 통과. app 125.5초/integration 121.9초/workspace 94.2초. 실제 유료 AI·개발 workflow 운영 인수·원격 검증은 별도 미완료다.
- `f31b7fb..f6e40d0` 독립 리뷰: 새 핵심 계약 위반 없음. 구조 인수의 직접 설정 금지·실제 관측·dirty 거부·최종 full/A-B 유지 확인. 검사 재실행 없이 읽기 전용으로 수행했다.

### P3-M: 공개 계획 조회와 owner 승인 전송

- API/DTO 부재 Red→Green. 실제 HTTP 인증/공통 API→kernel→SQLite 원장으로 공개 Frame·Blueprint 조회와 정확한 버전의 승인을 연결했다. 일반 CLI의 기존 run control 전송을 사용하며 별도 승인 큐/락/DB를 만들지 않는다.
- 원문 본문/source/승인 모드·Run/plan/batch 버전 보존, 조회의 Run/비용 불변, stale 승인·worker/빈/혼합/다른 owner 신원 거부, 다른 action의 승인 payload 거부, 승인 재전송의 동일 receipt·기존 세 Attempt/비용 유지, 활성화 후 이전 계획 조회 거부를 확인했다. 증거 유실 및 조회 I/O 도중 취소 시 계획을 승인 대상으로 제공하지 않는다.
- HTTP/SQLite/증거는 실제 임시 자원이며 compiler는 기존 고정 port fixture다. 실제 production compiler→daemon/provider 연결과 owner 승인 대기 UI는 후속이다. 현재 daemon에 development planner가 없으면 명시 unsupported이며 dev-feature admission은 계속 닫혀 있다. MCP 도구를 추가하거나 worker에게 제어 권한을 주지 않는다.
- 관련 integration race 통과. 영향 protocol 회귀·lint와 단계 hook으로 검증하며 전체 검사를 반복하지 않는다. 다음은 독립 gate 실패의 유한 대기/복구와 승인 대기·dispatcher 연결이다.

### P3-N: Gate 0 이후 영속 승인 대기

- 공개 계획/owner 전송 `a51e509` 독립 리뷰: 신규 핵심 계약 위반 없음. 이번 단위는 Await API 부재 및 production compiler의 waiting 거부 Red→Green으로 연결했다.
- owner 모드에서 고정 Gate 0/증거/종료 상태를 확인한 뒤 기존 Run `waiting/approval`와 event를 한 tx에 저장한다. 승인 대상은 기존 immutable plan/batch이며 가짜 gate worker/Decision·별도 승인 큐/원장을 추가하지 않는다. 소유 worktree 점유와 인수 이력은 그대로 보존한다.
- 실제 HTTP/SQLite 시나리오를 approval 대기→서비스 재구성→같은 대기 조회→stale 거부→정확한 승인→active 새 revision으로 확장했다. 대기의 반복 호출/완료 차단/발급 없음/비용 보존/취소 우선과 within_scope의 불필요한 owner 대기 거부를 확인한다. 실제 compiler는 waiting/approval에서 동일 계약을 만들지만 budget 대기를 우회하지 않는다.
- 관련 planning/integration 검사 통과, 영향 race/lint 및 단계 hook 수행. kernel/HTTP 대기 기능까지이며 자동 coordinator 접수·대기 UI와 독립 gate 실패/국소 회복은 후속이다. 기존 전체 검증을 반복하지 않는다.

### P3-O: 독립 gate 실패의 보존형 중단

- 승인 대기 `82eaaa4` 독립 리뷰: 신규 핵심 계약 위반 없음. 기존 실패 대기는 step.CurrentAttemptID를 읽으므로 worker가 없는 독립 gate를 처리할 수 없었다. 공개 내부 coordinator API/상태 view 부재 Red→Green으로 이 경계를 교정한다.
- gate의 실제 원래 producer·상속 후보·현재 계약/revision·완료 batch·종료된 실행/점유를 확인하고 기존 Run waiting/decision과 event를 저장한다. gate에 producer를 CurrentAttemptID로 위조하거나 worker Decision을 만들지 않는다. 상태 조회 gate_failure는 기존 Step/batch에서 실패 범위·결과/check·후보/producer·source_changed를 보여 준다. 새 실패 DB/큐/락은 없다.
- 실제 SQLite/evidencefs에서 선행 work PASS→gate 필수 검사 FAIL 또는 source_changed ERROR→대기→서비스 재구성/동일 대기→취소/종료를 확인했다. 미완료 검증의 조기 실패 처리, answer로 실패 수락, 무승인 새 검증, 실패 Run 완료는 거부한다. 기존 accepted 진전/실패 batch·한 worker Attempt·비용 보존을 확인한다. 검사는 fixed CheckResult 시나리오이며 OS 실제 검사 실행은 기존 checkrunner 검증과 구분한다.
- 자동 국소 복구/실패 VR 영향 계산과 새 commit 실행은 아직 후속이다. 안전 중단 경계만 완료했다고 기록한다. dev-feature admission은 계속 닫힌 상태다. 관련 integration race·quick coordinator 영향 검사·lint/단계 hook을 수행하고 전체 회귀를 다시 반복하지 않는다.

### P3-P: 이력 보존형 국소 복구의 순수 계약 확장

- 독립 gate 중단 `2770f99` 리뷰: 추가 핵심 계약 위반 없음. 국소 복구에서 기존 candidate revision을 바꾸어 진전을 복제하면 출처 계약을 훼손한다. I08에 원래 revision의 Step/batch/candidate 보존, 새 execution revision과 명시 실패 baseline/보존·무효화 참조, 누적 발급 상한 재검증을 구체화했다.
- `ExpandDevelopmentRecovery` API 부재 Red→Green. 승인된 checkpoint recovery_scope/명시 의존 closure와 실패 위치에서 이미 실행한 영향 Slice만 한 repair work로 묶는다. 미래 Slice는 그대로 남기고 보존 Slice의 worker를 반복하지 않는다. 이전 checkpoint는 보수적으로 기계 재검증하고 마지막 필수 full/A-B를 유지한다. final의 좁은 확정 원인이 없으면 전체 Slice를 잠재 영향 범위로 잡되 교정 worker는 하나다.
- 네 Slice/영역 checkpoint 시나리오에서 b 복구→미래 c/d 유지→final, c 실패→이전 a/b worker 보존과 checkpoint 재검증, final 범위·역할 유지, review-only repair의 가짜 검사/평가 없음, 저장 순서 독립성, 미지 실패 단계/0회 grant 거부를 확인했다. 순수 workflow 제안이며 DB/실제 Git/AI 실행은 없다.
- 이 확장은 활성화/복구 실행권/비용 재발급이 아니다. 같은 Run 누적 복구 횟수·증거·현재 HEAD/dirty·소유권을 검증하는 compiler/원장/커널 활성화 및 복구 실패 후 후속 disposition은 아직 연결 전이다. 영향 workflow race/lint·단계 hook으로 검증한다.

### P3-Q: 복구 revision compiler와 고정 실패 입력

- 순수 확장 `0eff13a` 독립 리뷰: 신규 핵심 계약 위반 없음. Recovery DTO/compiler API 부재 Red→Green. 직접 부모 snapshot/revision·sequence·원래 실패 영역과 실제 원래 Gate0 DevelopmentSource를 분리한다. 두 번째 복구도 Blueprint 작성 revision/설정/스킬/역할/비용 정책을 그대로 유지한다.
- 실제 evidencefs/production compiler/ContextAssembler에서 waiting→다음 revision 제안, 로컬 repair 경로·low effort·해당 done condition·공개 실패 진단 전달, 원래 Run 불변과 failed baseline≠accepted_progress를 확인했다. 부모/원래 영역/후보 revision/sequence 변조·source_changed·복구 상한 초과를 거부하고, 부모 snapshot 또는 공개 진단 보고서 유실 시 입력 복원을 거부한다.
- 최초 Gate0 승인 port가 Recovery 필드를 주입한 실행 Plan을 받아들이는 실제 SQLite 반례를 추가 Red 재현했다. ActivateDevelopment는 Recovery가 있는 제안을 명시 거부하도록 교정했다. 초기 SetPlan 거부와 함께 전용 복구 활성화 경계를 유지한다.
- 영향 domain/contextassembly/planning 전체 race 및 development/독립 gate/review-only integration race·lint 통과. 단계 hook 수행. 공개 gate_failure에는 종료된 평가 보고서 ref도 추가했으며 비공개 입력은 포함하지 않는다.
- 아직 DB 복구 승인/이력·누적 repair Attempt 발급·현재 HEAD/dirty 관측·failed baseline delta 수집·실제 후처리 복구 참조 보존은 연결 전이다. sequence만으로 실제 비용 집행을 주장하지 않는다. dev-feature admission도 계속 닫혀 있다. 다음은 candidate의 명시 failed baseline과 복구 활성화/발급 및 결과 보존 연결이다. 공통 계약 변경의 전체 묶음 검증은 해당 연결 후 한 번 수행한다.

### P3 복구 compiler 리뷰 교정: 실행한 후반 Slice 재발급 방지

- `0eff13a..484b072` 독립 리뷰 P2 수용. final 실패→전체 교정→앞쪽 checkpoint 재실패에서 원래 Blueprint의 실패 위치만 사용하면 이미 실행한 후반 Slice를 미래 작업으로 다시 만들 수 있었다. candidate delta 작업은 명명된 stash `p3-recovery-candidate-before-frontier-fix`에 보존하고 먼저 교정한다.
- executed_through 출처/API 부재 Red→Green. 현재 원래 실패 위치와 부모의 누적 실행 지점 중 뒤쪽을 compiler가 대조하고 순수 확장/복구 입력에 일관되게 전달한다. 초기화·감소/임의 지점은 거부한다. 기존 experiment recovery source에는 없던 필수 의미이므로 이전 제안은 새 출처로 재컴파일하며 운영 DB/활성 실행을 변경하지 않는다.
- 네 Slice의 b/c 교정·a/d 보존과 c/d 신규 worker 미발급을 확인했다. 실제 production compiler/evidencefs에서도 final→첫 recovery→앞쪽 checkpoint 실패→두 번째 recovery의 계약에 이미 실행한 후반 worker가 다시 나타나지 않고, checkpoint/final만 재검증되는 시나리오를 추가했다. 누적 frontier를 이전 checkpoint로 낮추는 호출은 거부한다.
- 영향 workflow/planning/integration race·lint 및 단계 hook/독립 교정 확인을 수행한다. 실제 복구 발급/원장/현재 Git 관측은 계속 후속이며 이 순수/컴파일 교정으로 자동 실행을 열지 않는다. 커밋 후 후보 수집 stash를 복원한다.


### P3-R: 복구 후보의 고정 실패 기준 delta

- frontier 교정 `8c67529` 커밋 후 후보 수집 stash를 충돌 없이 복원/삭제했다. 첫 repair에서 worktree 최초 base를 사용하면 이전 정상 변경까지 scope 위반으로 계산되고, 바인딩이 다른 복구 출처도 Git 비교까지 도달하는 반례를 Red 재현했다.
- 실제 evidencefs/ContextAssembler의 immutable input과 collector port 시나리오에서 첫 repair의 fixed failed OID→HEAD, 이후 Slice의 새 accepted progress→HEAD를 구분한다. source 변조/누락·다른 repo/generation·후속 progress 누락은 Git 비교 전에 거부한다. ancestry 거부는 인수를 막으며 candidate manifest에 recovery 출처와 change_base_oid를 남긴다. 실패 후보를 accepted_progress로 승격하지 않는다.
- collector 테스트는 합성 고정 계약/실제 evidencefs/가짜 Git 관측 포트를 사용한다. production compiler 검증과 실제 Git ancestry/범위 검증은 각 기존 테스트와 구분하며 실제 개발 Run 복구 실행 완료로 보고하지 않는다. 영향 candidate race(11.5초)·lint 통과, 단계 hook 수행. frontier 교정 `8c67529` 독립 리뷰에서 이전 P2 해결·새 핵심 결함 없음 확인.
- 다음: 실제 실패/공간/증거 관측과 누적 repair 발급 한도를 묶은 복구 활성화, 후처리의 역사적 복구 commit 보존, production dispatcher 연결. 전체 phase 검증은 연결 단위 후 한 번 수행한다.


### P3-S: Run 누적 복구 발급 상한

- 후보 delta `7c5012a` 독립 리뷰: 신규 핵심 계약 위반 없음. 누적 한도 error 부재 및 실제 SQLite에서 같은/이전 revision의 두 발급 후 세 번째 Claim 성공·Blueprint 증거 유실 후 발급 성공을 Red 재현했다.
- Claim은 원래 승인 Blueprint의 실제 recovery_attempts를 증거에서 읽고 동일 authority를 다시 확인하는 tx 안에서 Run 전체 Attempt를 대조한다. 교정 Step의 재개/마무리까지 포함하며 평가자/일반 Slice와 구분한다. unknown/not_started도 이미 발급한 회수로 포함하고 call-budget 환급과 구분한다. revision·프로세스 재구성·추가 call grant가 이 한도를 초기화하지 않는다.
- 실제 SQLite/증거·승인 경로 뒤 recovery 이력은 persistence port로 명시 주입한 Claim 시나리오다. 최초/한 회 남음/평가 이력만 있는 경우 발급, 소진/본문 유실 시 Step·Attempt·예산 불변을 확인했다. 복구 활성화/현재 Git 관측/실제 자동 Run 완료로 주장하지 않는다.
- 관련 복구·claim 경합/취소·예산/마무리 integration race(12.6초)와 lint 통과. 기존 Claim 복잡도 한도에 따라 Step 상태 갱신 helper를 분리했으며 기준을 완화하지 않았다. 단계 hook 수행, 전체 검사는 연결 묶음 후 진행한다. 다음: 실제 복구 활성화와 발급 직전 Git 관측, 한도 대기/후처리/daemon 연결.


### P3-T: 실제 실패 이력에 연결한 복구 활성화

- 누적 상한 `b6ffbde` 독립 리뷰: 신규 핵심 계약 위반 없음. 복구 활성화 API/port 부재 Red→Green. 새 별도 큐/전환 table 없이 immutable child Plan/Recovery를 재전송 receipt로 사용한다. 기존 승인 출처·실제 실패/인수 batch와 증거·종료 상태·소유 공간을 확인하고 현재 clean HEAD=실패 후보 관측 후 same-state tx에서 다음 revision/Step/event만 활성화한다.
- 실제 SQLite/evidencefs에서 planning/Gate0 승인→work 인수→final check FAIL→대기→복구 활성화와 동시 두 호출/서비스 재구성/같은 receipt를 확인했다. 실패/accepted 이력·Attempt·call budget 불변, 취소 후 replay의 상태 불변, dirty/HEAD 변경·stale·실패 요약 변조·증거 유실·컴파일 중 취소·비용 정책 변조·event 저장 실패 rollback을 확인했다.
- compiler/HEAD 관측은 이 integration 시나리오에서 port fixture다. production compiler의 고정 입력 검증 및 실제 Git 관측 검증과 구분한다. 독립 gate commit 실패만 지원하며 worker/계획 artifact 실패, 실제 새 repair 발급 직전 관측·재개와 daemon 연결은 후속이다. 운영 DB/원격을 변경하지 않았고 자동 dev-feature admission을 열지 않았다.
- 영향 recovery/development integration race(22.5초)·lint 통과. readRecoveryState 복잡도는 소유 공간 helper 분리로 낮췄으며 lint 기준을 완화하지 않았다. 단계 hook/독립 리뷰를 수행하고 연결 묶음 전체 검증은 다음 경계에서 한 번 실행한다.


### P3-U: 복구 프로세스 시작 직전 기준 대조

- 복구 활성화 `7dfe425` 독립 리뷰: 신규 핵심 계약 위반 없음. 실제 production compiler/ContextAssembler가 만든 repair input을 local executor에 전달한 반례에서 dirty/다른 HEAD에도 OS helper가 시작하는 Red를 확인했다.
- local executor의 기존 Start source 관측에 고정 contract의 실패 후보/accepted progress 대조를 추가했다. fresh repair work의 dirty/HEAD 불일치는 프로세스 호출 전 not_started/conflict이며 별도 Git 조회나 AI 검사는 추가하지 않는다. 명시 decision_resume/submission_finalize의 기존 dirty 보존 규칙은 유지한다.
- clean 입력은 실제 OS helper 1개 시작, dirty/drift 입력은 process.Start 0회를 확인했다. source 관측은 fake port, compiler/immutable evidence와 프로세스는 실제 임시 자원이다. 실제 Git/전체 daemon 복구 인수와 구분하며 외부 변경을 OS 격리로 막는다고 주장하지 않는다.
- 영향 planning/local executor 시나리오 race(4.9초)·lint 통과. 단계 hook 후 공통 복구 연결 묶음 전체 검증을 수행한다. 후속: 역사적 복구 commit 후처리 보존, coordinator의 실패/한도 대기·개발 workflow admission.


### P3 복구 연결 묶음 전체 검증

- `f0b3ef3`에서 `bash scripts/verify-go.sh full` 최종 exit 0. 23개 스킬, lint/vet, SQL/exec 경계 및 검사 선택기/rename hook 반례, 전체 race, build, JSON/스킬 fuzz, 실제 바이너리 preview smoke 통과. app 128.4초/integration 144.0초/workspace 97.3초/planning 92.9초.
- `7dfe425..f0b3ef3` 독립 리뷰에서 신규 핵심 계약 공백 없음. 원격·유료 provider·전체 개발 workflow 자동 인수는 검증하지 않았으며 admission은 아직 닫혀 있다. 다음은 후처리의 복구 전 Git object 보존과 coordinator 연결이다.


### P3-V: 복구 부모의 Git object 후처리 보존

- 실제 임시 Git에서 base→accepted a→failed b→repair를 만든 뒤 terminal/recovery 원장을 명시 주입한 시나리오로, RequiredObjects에 현재 base/tip만 남는 Red를 재현했다. Git bundle에 우연히 도달 가능한 것과 필수 복원 검증 목록을 구분한다.
- 기존 후처리 scope가 immutable Recovery 부모 체인과 실제 실패 candidate·원래 경계/출처·sequence·소유 세대를 대조하고 부모 accepted mutable 후보/실패 OID를 합친다. 새 큐/락/GC/AI 호출 없이 기존 independent-bare bundle 복원과 제거 순서를 유지한다. ExpectedTip은 마지막 결과이며 과거 실패로 되돌리지 않는다.
- 실제 Git/SQLite/evidencefs에서 네 object 필수 복원·worktree 제거·bundle 유지, 부모 기록 유실 시 archive 호출 0·자원 present/원본 보존을 확인했다. 기존 삭제/기록 장애 시나리오까지 영향 race(17.9초)·lint 통과. terminal/복구 원장은 테스트 전제이며 실제 전체 개발 workflow 완료를 주장하지 않는다. 테스트의 최초 제거 확인은 최신 resource version을 읽도록 교정했다.
- 단계 hook 후 다음은 worker 실패/한도 중단과 자동 development coordinator 연결이다. 방금 통과한 전체 검증은 이 작은 후처리 변경에서 반복하지 않는다.


### P3-W: committed 개발 Slice 실패의 동일 복구 경계

- 후처리 `585ddb5` 독립 리뷰: 신규 핵심 계약 위반 없음. 실제 승인→첫 work 검사 FAIL 시 기존 일반 worker Decision만 생성하고 복구 실패 view/activation을 제공하지 않는 Red를 확인했다.
- dev-feature execution의 mutable work 검증 실패를 독립 gate와 같은 bounded revision 대기에 연결했다. 원래 worker CurrentAttemptID/후보와 실패 batch를 보존하고 producer의 Run/revision/세대/종료·회수를 재확인한다. worker를 gate로 바꾸거나 새로운 worker Decision을 위조하지 않는다. quick/계획 작성의 기존 명시적 재개 경로는 유지한다.
- 실제 SQLite/evidencefs에서 failed Slice→재구성된 상태 조회→recovery:slice:a 새 revision·기존 candidate/4개 Attempt 불변을 확인했다. compiler/HEAD는 기존 port fixture이며 자동 dispatcher 인수와 구분한다. 관련 recovery/gate integration race(10.3초)·일반 quick 명시 교정 회귀(1.7초)·lint 통과, 단계 hook 수행.
- 다음: 자동 복구 준비와 사람 결정 대기를 구분해 한도/증거/source 오류에서 무한 재시도하지 않는 coordinator, Gate0 승인/실제 dev-feature daemon 연결. 전체 검증은 직전 phase의 결과를 재사용한다.


### P3-X: 자동 coordinator용 복구 출처 계산

- committed Slice 연결 `aad4d96` 독립 리뷰: 신규 핵심 계약 위반 없음. RecoverySource API 부재 Red→Green. 기존 승인 Blueprint/직접 부모 계약과 kernel 실패 요약으로 origin·sequence·누적 frontier를 읽기 전용 계산한다. compiler의 기존 검증과 동일한 순수 origin/frontier helper를 사용하고 커널에 workflow 순서를 복제하지 않는다.
- 실제 compiler/evidencefs에서 최초 final 실패·repair 자체 실패의 원래 영역 유지·final 뒤 앞 checkpoint 재실패의 누적 frontier 유지, 미지 Step/다른 revision/source_changed 거부, 다음 sequence 상한의 recovery_limit_exhausted 구분을 확인했다. 이어지는 실제 계약 compile/Input 검증 시나리오를 유지한다.
- 영향 planning race(3.5초)·lint 통과, 단계 hook 수행. 이 계산은 실제 DB 실패 승인/누적 발급/프로세스 실행이 아니며 자동 coordinator의 준비/중단 상태 연결이 다음 작업이다.


### P3-Y: 자동 복구 준비와 사람 결정 대기의 영속 분리

- 새 queue/advance API 부재 Red→Green. 자동 준비와 사람 대기를 모두 decision으로 표시하면 재시작 후 재시도 여부가 모호하므로 같은 Run의 wait_reason에 recovery를 추가했다. 별도 상태 머신/큐/락/DB table은 없다. I00/I08의 준비→활성화 또는 decision 중단 의미를 명확화했다.
- QueueDevelopmentRecovery는 실제 execution commit 검증 실패만 준비하고 반복 호출은 상태/비용 불변이다. AdvanceDevelopmentRecovery는 recovery 사유만 소비하여 compiler의 결정론적 출처→기존 ActivateRecovery로 연결한다. preparation 오류는 batch/code event와 decision 사유를 같은 tx로 저장해 반복 polling/재시작의 재준비를 차단한다. context 종료는 실패로 고정하지 않고 취소/version 경합은 덮어쓰지 않는다.
- 실제 SQLite/evidencefs에서 queue→서비스 재구성→활성화, 한도/증거/dirty 실패→decision→다시 재구성/poll 2회에도 compiler 호출1, decision 자동재큐 거부, 취소 전/컴파일 중 취소 우선, Attempt/예산 불변을 확인했다. 실제 compiler도 recovery/decision 사유에서 동일 고정 source/Plan을 생성한다.
- 영향 integration race(15.3초)/planning race(3.1초)·lint 통과, 단계 hook 수행. 이 integration compiler/HEAD 관측은 port fixture다. RunDriver/daemon admission·blocked 안내/사용자 명시 재시도는 아직 후속이며 전체 개발 Run 완료로 보고하지 않는다.

### P3-Y 리뷰 교정: 호출 취소와 하위 작업 timeout 구분

- `aad4d96..2a4f528` 독립 리뷰 P2 수용. 살아 있는 호출 context에서 planner가 context.DeadlineExceeded/Canceled를 반환하면 영속 차단 없이 polling마다 재준비하는 반례를 Red 재현했다.
- 재시작 예외는 전달받은 ctx.Err()로 판정한다. 하위 작업의 자체 timeout/취소는 기존 준비 실패로 저장하며, 실제 호출 취소는 queued 상태를 유지한다. 실제 SQLite/evidencefs와 planner port 시나리오로 하위 오류 뒤 재시작/반복 polling 시 호출1, 호출 취소 뒤 새 context로 정상 활성화를 확인했다.
- 영향 integration race(7.9초/2.3초), lint 통과. 단계 hook 수행. 명시 재시도/API/자동 RunDriver 연결은 후속이다.

### P3-Z: 복구 차단 안내와 소유자 명시 재시도

- 공개 block DTO 부재 Red→Green. 현재 decision 실패 batch의 최신 차단 event를 `recovery_block`으로 조회한다. 별도 table/큐 없이 좁은 SQLite event 조회를 사용하며 원래 gate_failure 결과를 덮어쓰지 않는다. recovery 준비/새 revision/취소에서는 과거 blocker를 숨긴다.
- HTTP/CLI 공통 `retry_recovery`는 owner·현재 Run version·동일 실제 실패/점유·종료를 확인해 준비만 다시 요청한다. actor/version/batch event와 wait_reason 변경은 같은 tx다. 기존 복구 횟수/call/time/Blueprint를 변경하지 않으며 stale/중복·worker·다른 actor·answer payload·취소는 거부한다. I08에 재시도 계약을 명시했다.
- 실제 HTTP/SQLite/evidencefs에서 재구성 후 차단 조회→복원 뒤 명시 재시도→활성화, 한도 오류 재중단과 최신 사유 갱신, 취소 후 재시도 거부, Attempt/비용 불변을 확인했다. compiler/HEAD는 port fixture이며 실제 daemon 자동 접수와 구분한다. 영향 integration race(4.1초), protocol race(1.4초), lint 통과. Control 복잡도는 전용 helper로 낮추고 기준을 유지했다.
- 단계 hook/독립 리뷰 후 다음은 RunDriver의 독립 gate/계획 승인/자동 복구 분기와 실제 daemon 조립 인수다. dev-feature production admission은 아직 닫혀 있다.

### P3-AA: 개발 workflow 공통 coordinator 분기

- `2a4f528..2103adc` 독립 리뷰: timeout P2 교정 확인·신규 핵심 결함 없음. RunDrivers development 조립 옵션 부재 Red→Green으로 동일 실행 루프의 계획/독립 gate/복구 분기를 연결했다. 별도 큐·락·executor를 만들지 않는다.
- 실제 SQLite/evidencefs에서 accepted planning→owner 승인 대기/within_scope 새 revision, 재시작 승인 대기 불변, Slice PASS→ready final gate 검증(새 worker/비용 없음), failed Slice/독립 gate→recovery→한도 decision 중단과 이후 polling 무반복을 확인했다. 명시 조립 없이는 기존 unsupported 거부를 유지하고 기존 unsupported 실행의 관측/취소 회귀를 통과했다.
- 영향 coordinator race(5.3초), 복구/기존 budget·unsupported 회귀 race(8.9초), lint 통과. compiler/executor/HEAD는 port fixture이고 production daemon admission은 아직 닫혀 있다. native 검사 조립·활성화 준비 오류 중단/명시 재시도·복구 발급 한도 대기·실제 compiler→다중 Slice→최종 평가의 통합 인수가 다음이다.
- I08에 실행 흐름과 남은 admission 조건을 기록했다. 단계 hook/독립 리뷰를 진행하고 주요 연결 완료 시 전체 phase 검증을 수행한다.

### P3-AB: 실행 활성화 준비 실패의 명시 승인 대기

- coordinator 연결을 대조하면서 all-accepted planning의 컴파일/증거/비용 오류가 active 상태로 남으면 polling마다 활성화를 반복하는 공백을 확인했다. activation_block API 부재 Red→Green으로 기존 approval 대기와 fixed-target 승인 제어를 재사용했다.
- 같은 Gate 0/Run version/종료 상태를 다시 읽고 activation_blocked event와 waiting/approval을 원자적으로 저장한다. 실제 호출 context 종료/취소 경합은 덮어쓰지 않는다. 상태 조회는 증거 본문 없이 저장된 사유를 읽고, 원래 Gate 0 결과는 보존한다. 공통 PreparationBlock DTO/좁은 event reader로 recovery와 activation의 중복 저장 코드를 합쳤다.
- 실제 SQLite/evidencefs/API에서 compiler 내부 timeout·실제 call 부족·증거 유실→재구성 polling 3회에도 준비 반복 없음→증거/예산 복원→최신 fixed-target owner 승인→같은 Run 새 revision을 확인했다. stale 승인·과거 blocker 노출·Attempt 발급/비용 초기화를 거부한다. compiler는 port fixture이며 production admission 인수는 후속이다.
- 영향 integration race(9.6초 및 증거 유실 2.2초), lint 통과. I08에 기본 실패 disposition을 추가했다. 단계 hook 후 복구 Claim 시 한도 중단과 native 검사/daemon 실제 조립을 이어간다.

### P3-AC: 실제 복구 발급 상한의 영속 대기

- coordinator/활성화 `2103adc..4d062c3` 독립 리뷰: 신규 핵심 계약 위반 없음. 실제 Claim의 누적 복구 한도 오류가 active 상태에서 반복되는 Red를 재현했다. coordinator의 기존 allocation 중단에 `recovery_limit` 사유를 연결하고 일반 budget와 구분한다.
- 종료된 실행/불명 시작의 보존 근거를 확인한 대기는 새 작업을 발급하지 않는다. 기존 상한/Attempt/진전은 유지하며 resume_budget/retry_recovery로 해제하지 않는다. 원래 Blueprint 상한 변경 capability가 없는 동안 취소/새 Run 선택을 남긴다는 제한을 I08에 명시했다.
- SQLite 회수 fixture에서 InsertAttempt는 발급 필드만 저장하므로 cleanup/start outcome 지정만으로는 실제 종료 기록이 되지 않는 점을 확인했다. 이력 주입 후 WriteAttempt로 종료/not_started 필드도 저장하도록 테스트 전제를 교정했다. 불완전한 종료 기록의 대기를 허용하도록 구현을 완화하지 않았다.
- 동일/이전 revision·not_started·평가자 구분 Claim 상한과 coordinator 반복 3회 중단/우회 거부, 기존 budget 영향 race(10.8초)·lint 통과. 단계 hook 수행 후 coordinator 연결 묶음 전체 phase 검증을 한 번 진행한다. production dev-feature admission은 계속 후속이다.

### P3 coordinator 연결 묶음 전체 검증

- `0d41531`에서 `bash scripts/verify-go.sh full` 최종 exit 0. 23개 스킬·lint/vet·SQL/exec 경계 반례·staged 선택/rename hook 반례·전체 race·build·JSON/스킬 fuzz·실제 바이너리 preview smoke 통과. app 133.0초/integration 165.6초/workspace 112.1초/planning 92.4초.
- 마지막 `4d062c3..0d41531` 독립 리뷰에서도 신규 핵심 계약 위반 없음. 기존 inquiry/quick 실제 daemon 회귀이며 아직 실제 dev-feature 자동 접수/전체 개발 실행을 검증한 것은 아니다. 다음은 native 검사/라우팅/실제 다중 Slice·실패 복구·최종 평가/후처리 인수다.

### P3-AD: 실제 daemon의 개발 workflow와 최종 결과 전달

- 명시 development Router 옵션 부재, 실제 HTTP 개발 요청의 unsupported_workflow Red를 확인했다. Router는 개발 조립/기존 risk_reviewed·protected/governance·goal 경계를 유지한다. native artifact 검사·compiler·개발/복구 서비스·후보 관측을 기존 daemon/RunDriver에 조립했다. 별도 실행 경로/모델/큐/락은 없다.
- 실제 임시 Git/SQLite/evidencefs/OS CLI helper에서 계획2회→Gate0 평가1회→a 인수→b committed fast 실패→b 교정1회→checkpoint→full/A-B 2회→보존/worktree 제거를 통과했다. 이때 결과 조회가 quick-only여서 unsupported인 Red를 추가 발견했다. ReadValidatedResult는 현재 실행 revision 전체 Step/계약 인수와 마지막 final gate/실제 producer/후보·batch·증거를 확인하도록 교정했다. 계획/중간 결과를 완료로 내보내지 않는다.
- 동일 시나리오는 HTTP 결과 조회→명시 로컬 FF 인수→Run branch 제거/전체 owned resource 제거까지 통과했다. 8개 실제 helper Attempt(계획2/Gate0 1/work3/최종2)와 process check5개, native 검사의 무프로세스, accepted a/failed b 과거 이력·원래 Run·진전 보존과 재작업 범위, stable 사용자 checkout 불변을 확인했다. 외부 provider 모델 품질/원격 PR은 검증하지 않았다.
- 첫 일반 실행 28.6초, 추가 최종 gate 출처 검증 포함 race 30.8초, 기존 quick 결과/권한/증거 유실 회귀 race 5.2초, Router/quick 분류 race 2.1초, lint 통과. 테스트의 대기 조건 lint 권고를 적용했으며 검사 기준은 유지했다. 앞선 `0d41531` 전체 phase 검증 근거에 이 새 실제 경로·결과 영향 검사를 추가한다. 변경 패키지 전체 검사는 단계 hook에서 수행한다.
- I08/진행 요약을 실제 연결 범위로 갱신했다. 계획 gate 실패 뒤 자동 재계획·원격 완료 목표·P4/P5·운영 전환은 여전히 후속이다. 새로운 helper 이름/입력에 따른 production 성공 경로를 만들지 않았다.

### P2 remote-A: 정확한 후보 전송과 읽기 전용 재관측 primitive

- P3 `0d41531..7cade1e` 별도 채팅 리뷰: 핵심 계약 위반 없음. 단계 hook도 최종 exit 0(변경 app 전체 101.1초/planning 41.3초)으로 완료했다.
- Sync API 부재 Red→실제 임시 bare Git Green. 승인 commit 뒤 unreviewed HEAD/annotated tag가 있어도 정확한 후보/ref 하나만 전송한다. 같은 tip/정상 fast-forward, 분기된 후보 거절과 원격 tip 보존, 실제 push 후 응답 유실→두 번의 읽기 관측에도 write 1회를 확인했다.
- remote alias/자격 포함 URL/다른 ref 종류/동적 OID/URL rewrite는 전송 전에 거부한다. porcelain/ls-remote의 foreign·중복·forced·deleted·부족한 응답과 접속 실패를 성공/부재로 오인하지 않는다. 기존 process 경계·제한 출력/timeout을 재사용한다.
- 영향 Git race 4.7초·lint 통과, 단계 hook 수행. I07에 초기 transport의 제한·권한 상위 책임·보통 push의 expected-old CAS 미보장을 명시했다. 공개 Sync/등록 정책/effect/goal/PR은 아직 미연결이며 실제 네트워크 push나 서버 보호 검증을 수행하지 않았다. 다음은 승인된 프로젝트 remote 정책과 같은 effect 원장의 연결이다.

### P2 remote-B: 등록 대상과 소유자 승인/effect 원장

- 새 등록/Sync API 부재 Red→실제 SQLite/evidencefs Green. operator이면서 project owner만 불변 sync remote를 등록하고, 별도 승인에서 current Run version·final 후보·등록 ID·고정 Run branch를 묶는다. 같은 승인 재전송은 기존 effect를 반환하며 endpoint/승인 payload 교체·미등록 remote·외부 actor·stale version·stable 직접 전송은 거부한다.
- 기존 effects에 intent→executing→succeeded/failed/unknown과 관측 event를 저장한다. 발송 전 증거 유실은 failed로 멈추고, pending 취소/전송 전 거절·실제 call 뒤 응답 유실·결과 tx 유실·재시작 읽기 복구·원격 다른 tip/부재 대기를 검증했다. polling은 재발송하지 않으며 Run/goal/Attempt 이력은 불변이다. 완료된 후처리가 미해결 Sync를 숨기는 Red를 dispatcher의 기존 effect 검색 확장으로 교정했다.
- `b733865` 독립 리뷰 P1 수용: endpoint와 같은 이름의 configured remote가 url/pushurl을 바꿀 수 있었다. 실제 임시 bare에서 잘못된 저장소로 전송 성공하는 Red를 확인하고 push/관측 공통 preflight에서 같은 이름 충돌을 거부했다. domain endpoint 검증을 등록/transport 공통으로 사용한다.
- Sync+기존 local integration 영향 race 7.4초, 실제 Git Sync race 5.6초, lint 통과. 029 migration은 project별 불변 remote 등록만 추가하며 큐/실행 상태 머신을 만들지 않는다. integration의 원격 전송은 port fixture이고 Git transport는 별도 실제 bare 테스트다. I07에 첫 Run당 1회/후속 권한·credential·goal·PR 경계를 명시했다. 공개 API/daemon 연결은 다음 단위다.

### P2 remote-C: 공개 control와 실제 daemon→bare remote 전송

- `b733865..697cfd8` 별도 리뷰는 endpoint alias P1 해결·새 핵심 결함 없음. 단계 hook 최종 exit 0(Git 20.1초/integration 33.8초)을 확인했다.
- AdminRequest/ControlRequest 필드 부재 Red→같은 API/HTTP·CLI control·daemon RunDriver에 연결했다. `register-sync-remote`, `sync`, `sync_status`, `cancel_sync`는 기존 owner/operator/worker 경계와 서로 다른 command payload 검증을 사용한다. 새 실행 루프/큐는 없다.
- 실제 HTTP/SQLite/OS helper 최종 검증→worktree 회수→등록/전송 승인→임시 bare Git의 exact 후보 전송 11.3초 Green. 승인 뒤 local Run branch에 unreviewed commit을 추가해도 원래 OID만 전송되고 stable/사용자 checkout/그 이후 branch tip은 불변이다. 중복 승인에 requested/executing/succeeded event 각 1회와 원래 goal/version 보존을 확인했다.
- API worker/외부 actor·다른 command 혼합·질문 payload 거부, pending 취소, cleanup complete 뒤 unknown polling의 무재발송/무반복 관측을 실제 SQLite로 확인했다. 이 영향 integration race 2.7초 통과. Admin payload 단일성 검사를 helper로 분리해 lint 복잡도 기준을 유지했고 관련 Admin 회귀도 검사한다.
- I07/CLI 안내를 연결 범위로 갱신했다. 단계 hook 후 이 원격 전송 연결 묶음의 전체 phase 검사와 독립 리뷰를 한 번 수행한다. 실제 외부 서버 push·credential·PR/보호 규칙/처음부터 synced goal은 아직 미인수다.


### P2 remote-D: 관리 프로세스 회수와 독립 관측 예산

- `7d8176e` 단계 hook 최종 exit 0(app 167.0초/integration 119.2초). phase 전체 검증 전 셀프 검토에서 원격 exact tip만 확인하면 로컬 관리 subprocess가 남아도 Sync가 성공하는 반례를 실제 sleep 프로세스로 Red 재현했다. CommandRunner의 기존 소유 PID/birth/group 종료·capture 제거를 유한 ReconcileCommand로 연결하고 회수 실패 시 관측/성공을 막았다. 손상된 capture는 부재로 오인하거나 삭제하지 않는다. 같은 경계를 local integration에도 적용해 실제 반례 Red→Green을 확인했다.
- 별도 리뷰 `697cfd8..7d8176e` P2 수용: 후처리 manifest 유실로 RunDriver가 오류를 반환하면 dispatcher의 recovering 상태가 유지되어 원격 재조회가 반복됐다. 실제 SQLite에서 3회 반복 관측 Red 확인. Sync/local integration 각각 관측 전 effect에 driver 수명별 observation_session을 원자 기록하여, 후처리 오류·관측 결과 tx 실패와 읽기 기회 소진을 분리했다. 새로운 daemon 수명은 재관측할 수 있으며 쓰기 권한·원래 Run/goal은 바꾸지 않는다.
- 관리 process/Git 영향 race(3.1초/1.8초), 확장 local/Git race 7.3초, Sync 상태 integration race 6.1초 및 local/독립 관측 race 4.5초·관측 결과 tx 유실 추가 반례 통과. lint 통과. 원격/로컬 쓰기를 반복하거나 다른 process를 임의 제거하는 복구를 만들지 않았다. I07에 회수와 관측 예산을 명확화했다.
- 이 교정 커밋 이후 phase 전체 검사와 읽기 전용 리뷰를 수행한다. 원래 planned 범위의 최초 synced/PR/merged goal 및 P4/P5는 여전히 다음 구현이다.


### P2 원격 전송 연결 묶음 전체 phase 검증

- `71a4fbc`에서 `bash scripts/verify-go.sh full` 최종 exit 0. 23개 스킬·lint/vet·SQL/exec 경계 반례·staged/rename hook·전체 race·build·JSON/스킬 fuzz·실제 바이너리 preview smoke 통과. app 184.3초/integration 188.1초/workspace 117.3초/planning 96.9초/Git 70.4초.
- 설계 대조: 소유자 등록과 전송 승인은 별개, 기존 effect/dispatcher 재사용, exact final 후보만 전송, worker/임의 remote/stable 직접 push 거부, 원격 Sync와 protected baseline 인수 구분, 실패·취소·unknown이 새 worker/쓰기 loop를 만들지 않는다. 실제 서버 보호/PR/credential·처음부터 remote goal을 제공했다고 주장하지 않는다.

### P2 remote-E: 증거/저장소 재검증이 소유 process 회수를 막지 않도록 교정

- `7d8176e..71a4fbc` 별도 리뷰는 이전 P2 관측 반복 교정을 확인했고 local integration의 회수 순서 P2를 추가 지적했다. 증거 유실이 adapter 호출을 막고, repository identity 오류가 process 회수보다 먼저 반환되는 두 Red를 실제 SQLite/실제 프로세스에서 확인했다.
- 발송 전 증거/권한 검증은 유지한다. 복구는 영속 Run/effect/owner binding→소유 process 회수→현재 repository/ref 관측→완료 증거/후보 대조 순서다. 증거가 없으면 unknown·관측 OID를 남기며 succeeded로 만들지 않는다. 복원 뒤 새 복구 수명에서는 같은 결과를 수락하고 쓰기는 반복하지 않는다.
- 영향 Git/기존 Sync 회수 race 7.5초, local integration 상태 race 5.5초, 실제 daemon 로컬 반영 race 14.2초·lint 통과. 위 전체 phase 결과는 고정 commit 근거로 보존하고 이 좁은 교정은 영향 경로만 추가 검증했다. 단계 hook/독립 교정 리뷰 후 다음 단위를 진행한다.


### P2 remote-F: 소유자의 유한 재관측 승인

- `5bf54bd` 단계 hook 최종 exit 0(Git 23.7초/integration 35.2초), 독립 리뷰도 process 회수 순서 교정 확인·새 핵심 결함 없음.
- RequestSyncObservation/RequestLocalObservation 부재 및 공개 DTO 부재 Red→실제 SQLite와 API Green. unknown인 같은 effect에 current Run version/owner/command ID/reason으로 읽기 1회를 승인한다. receipt event와 permit은 원자 저장하며 rollback 때 남지 않는다. 동일 ID 재전송은 과거 receipt, 변경 payload·stale version·worker·타 소유자·미소비 permit 쌓기는 거부한다.
- 관측 전 request ID 소비를 저장한다. 같은 driver에서 일반 polling·중복 승인·결과 저장 실패는 읽기/쓰기를 늘리지 않는다. 새 명시 명령으로 결과를 해소하더라도 원래 Run goal/version과 발송 횟수는 유지한다. 기존 singleton 복구 1회 예산·소유 process 회수·후처리 경로를 재사용하고 새 큐/테이블은 만들지 않았다.
- 실제 daemon HTTP→임시 bare 원격의 non-FF 충돌→unknown→명시 관측→fixture의 원격 상태 교정→새 관측→succeeded를 인수했다. production write event는 1회이며 fixture 조작은 임시 remote에만 적용했다. 실제 성공 push 경로도 함께 race 25.0초 통과. 상태/승인/기존 복구 영향 integration race 6.1초·lint 통과. I07/CLI 안내를 현재 동작으로 맞췄다.
- 이 단위는 추가 쓰기 승인·원격 PR/보호·최초 remote goal 지원이 아니다. 전체 phase 검사는 직전 `71a4fbc` 근거를 유지하고 영향 범위만 추가했다. 단계 hook 이후 P4 Finding/원인 검토부터 이어간다.


### P2 remote-G: 관측 중 다음 승인 경합 교정

- `c3db1d5` 단계 hook 최종 exit 0(app 190.4초/integration 131.3초). 별도 리뷰 P2 수용: 관측 A가 permit을 소비한 뒤 I/O 중 B 승인을 받으면 payload CAS가 달라져 A의 확인 결과가 유실될 수 있었다. 두 effect 모두 실제 SQLite의 I/O 중 승인 반례 Red를 확인했다.
- 관측 시작 전 observation_active를 저장하고 결과 저장과 함께 해제한다. 진행 중 다음 command는 거부하며 기존 관측 결과가 정상 저장된다. 결과 tx 유실 때 active를 남기고 새 singleton 복구가 관측/기록을 끝내야 해제한다. 읽기 재허용과 종료 불명 관측 덮어쓰기를 구분했다.
- 영향 승인/관측·기존 결과 tx 유실 integration race 3.4초, lint 통과. I07의 다음 승인 조건을 'permit 소비'에서 '관측 결과 저장 완료'로 교정했다. 현재 P4 미커밋 단위는 지정 경로 stash로 보존했으며 이 교정 커밋 후 복원한다.


### P4-A: 제보 기반 원인 검토·개선 제안 원장

- `cfe3e3b` 독립 리뷰는 관측 경합 교정 확인·새 핵심 결함 없음. 저장해 두었던 P4 작업을 충돌 없이 복원하고 임시 stash를 제거했다.
- evolution API/타입 부재 Red→기존 실제 SQLite/evidencefs Green. source unique로 feedback을 candidate Finding에 연결하고 같은 tx에서 inbox triaged 상태를 기록한다. 제보 category/claimed evidence를 확정 원인으로 승격하지 않는다. 가설·owner 검토·version·증거·사유와 이후 판단 교정을 별도로 저장한다.
- 실제 증거 유실/빈 증거의 confirmed 거부, 결과 receipt tx 실패의 전체 rollback, stale/같은 ID 다른 payload 거부, 이후 재검토 뒤 과거 command replay의 원래 receipt 반환을 확인했다. 원래 Run/Attempt/effect/예산은 바꾸지 않는다. 증거 존재 검사가 원인의 자동 증명이라고 표현하지 않았다.
- Proposal은 같은 프로젝트의 Finding ID/version 다대다를 묶고 immutable proposed 상태만 생성한다. skill 제안의 harness 경로·중복 Finding·틀린 version·타 owner를 거부한다. 제안 비용은 예산 승인/새 worker 권한이 아니다. 현재 Case/Replay/발행 빈 테이블이나 성공 stub은 추가하지 않았다.
- 공개 DTO/history API 부재 Red→기존 관리자 HTTP·CLI 경로 연결. worker와 타 프로젝트 소유자는 검토 불가, 읽기 요청의 검토 payload 혼합 거부. 실제 httptest HTTP→SQL/Efs에서 제보→확정→제안→원인/이력 조회를 확인했다. history는 version cursor/5개 page로 제한한다.
- 영향 Evolution/Feedback/Admin race 3.3초·lint 통과. evolution package도 직접 SQL/adapter 접근 금지 대상에 포함하고 실제 SQL 우회 반례를 guardrail 스크립트로 차단했다. I09/CLI 설명을 실제 지원과 미구현 경계로 정리했다. 단계 hook/독립 리뷰 후 Case 정제와 관련 사례 선택을 이어간다.


### P4-B: 정제 Case와 실제 실행 출처 보존

- `1584445` 단계 hook 최종 exit 0(app 192.0초/integration 132.5초). 독립 리뷰는 원인/승인 경계와 receipt 보존 확인·새 핵심 결함 없음.
- Case 타입/서비스·공개 필드 부재 Red→실제 SQL/Efs/HTTP Green. owner가 정제한 입력과 외부 대체물을 별도 artifact로 저장하고 Finding version·고정 기대값·정제 근거·환경·원래 Run/Attempt/plan/input 참조를 연결한다. 원문 로그를 자동 복사하지 않는다. 같은 command의 기대값 변경·타 owner·stale Finding 거부, case insert 이후 tx 실패 rollback과 원래 budget/Attempt 불변을 확인했다.
- 관련 사례는 Proposal의 같은 Finding/version만 고르고 무관 사례를 제외한다. ID cursor/3개 page이며 자동 전체 골든셋 실행은 없다. source 자료가 부족하면 missing 항목을 남기고 사례 자체는 보존한다. replay executor는 아직 없어 prepare-replay는 명시 unsupported이며 새 실행이나 성공 stub을 만들지 않았다.
- 실제 daemon 테스트에서 plan snapshot과 Step 실행 contract를 같다고 본 잘못된 조립 가정이 conflict로 드러났다. 원래 Binding.PlanHash와 별도 contract hash를 각각 보존/대조하도록 교정했다. worktree 자원 종류도 기존 worktree 계약에 맞췄다. Run done/branch 통합 대기와 자원 완전 제거를 혼동한 테스트 전제는 기존 실제 로컬 FF/정리 완료 경로로 교정했다.
- 실제 quick Run→로컬 FF→worktree/branch 제거→HTTP 제보/Case 생성에서 원래 plan/contract·모델/effort·템플릿/bundle·source base 복원을 race 14.1초로 인수했다. 관련 Evolution/Feedback/Admin race 3.8초·lint 통과. Source 최초 base를 모든 Attempt 진입 상태로 오인하지 않도록 I09에 명시했다. source의 모델은 실제 OS helper 설정이며 유료 provider 운영 검증은 아니다.
- 다음은 관련 사례의 고정된 비교/반복 계약·실제 재생 capability와 개선 실행/상위 비용 귀속·발행 승인이다. 현재 Source missing이 없어도 replay 지원을 뜻하지 않는다. 단계 hook/독립 리뷰를 이어간다.


### P4-C: 고정 비교 계획과 독립 기대값 비교

- `5815c46` 단계 hook 최종 exit 0(app 202.1초/integration 132.0초). 별도 리뷰는 정제 입력·과거 출처/Case version·unsupported 경계 확인, 새 핵심 결함 없음.
- 순수 비교 API 부재 Red→고정 Case 기대값/arm 조건에 대한 Green. 부정 사례의 기대 FAIL, 실패 개선과 다른 사례 회귀 분리, 중복 execution/slot·미선택 사례 거부, coverage/반복/증거/실효 조건 누락을 통과로 바꾸지 않는 시나리오를 검증했다. 사례별 반복/최소 일치/허용 감소는 사전 명시하고 전체 골든셋을 자동 확장하지 않는다.
- 품질과 비용 결과를 분리한다. 승인된 비용 증가가 품질 PASS를 바꾸지 않으며 미관측 금액·다른 통화·정수 overflow를 0/정상 비용으로 만들지 않는다. 순수 함수는 진위 확인 수집자/실제 executor를 대체하지 않으며 공개 worker observation 수락 API는 없다.
- SQLite 서비스/공개 DTO 부재 Red→032 migration 및 같은 owner/operator HTTP·CLI admin에 연결. 명시 선택 Case에서 기대값/hash를 고정하고 최소 하나의 관련 Case와 선택 영향 회귀 사례를 허용한다. version 변경·타 owner·동일 ID 변경·제안 호출 상한 초과·입력 유실을 거부한다. 최종 저장 실패는 계획/Case FK까지 rollback하며 source Run/Attempt/budget/wake 불변을 확인했다. 과거 receipt는 재생 권한으로 간주하지 않는다.
- 초기 Evolution/Feedback/Admin 영향 race 4.2초; 추가 회귀 선택/입력 유실/overflow와 공개 API race 2.1초/domain 1.3초, lint 0 issues. I09/CLI 안내에 구체 계약과 남은 진위 수집·실행/비용 귀속 경계를 반영했다. `prepare-replay`는 실제 capability 조립 전 계속 unsupported다.
- 다음: 상위 목표의 비용 한도를 유지하는 개선/Replay 실행 귀속, 지원 환경에서 기존 Run 실행·관측 수집, skill/control 변경·발행 승인. 비교 계획을 실행 완료로 표시하지 않는다. 단계 hook/독립 리뷰를 이어간다.


### P4-D: 상위 목표 비용 귀속과 비교 리뷰 교정

- `7b1530c` 단계 hook 최종 exit 0(app 208.0초/integration 133.4초). 별도 리뷰 P2 수용: ERROR/INCONCLUSIVE criterion을 단순 불일치로 세면 baseline 결측이나 candidate 판정 불능이 tolerance에 흡수되어 PASS가 됐다. 양 arm의 재현 Red→해당 비교 상태로 전파하는 Green. ReplaySpec expected는 확정 가능한 PASS/FAIL만 받으며 부정 사례의 기대 FAIL은 유지한다. Case 원장 자체의 과거 판정 불능 기록은 지우지 않는다.
- parent DTO/API/조회 필드 부재 Red→공통 submit의 명시 BudgetParent와 migration033 parent_run_id FK/index 연결. 같은 owner/원래 Run 최신 version·사유·재전송 hash를 확인하고 parent version/event와 child intake를 원자 저장한다. 연결은 한 단계, 최대 1000개라는 유한 관리 경계이고 자식이 다시 새 budget tree를 만들면 unsupported다. JSON 원문과 관계형 parent 불일치도 읽기/쓰기에 거부한다.
- 두 자식이 부모의 마지막 여유를 경합하는 실제 SQLite 시나리오에서 하나만 발급한다. Claim·A/B 전체 발급·회수는 양쪽 호출/시간을 같이 예약/정산한다. 부모 gate reserve 보호, 자식 증액만으로 우회 불가, 미관측 시간 예약 유지·not_started 반환·중복 회수 불변·부모 정산 tx 실패 전체 rollback을 확인했다.
- 실제 coordinator의 부모 예산 부족→자식 BudgetWait→자식-only 증액/재개 거부→부모 승인 증액→명시 재개/발급을 인수했다. read budget.parent는 현재 공통 상한을 표시하고 합산 이중 집계를 경고한다. legacy 부모 시간 원장이 없으면 호출/기한 경계를 유지하며 새 시간 보장을 꾸미지 않는다.
- 부모 취소는 자식 intent/token/stop effect를 같은 tx에서 닫고 불명 예약은 유지한다. 이미 실제 검증 완료된 부모는 결과를 재활성화하지 않고 미완료 자식에 필요한 증액/취소만 처리한다. 셀프 검토의 취소 전 승인 경합 Red→terminal 부모의 실제 child 취소 때 version/event를 갱신하여 오래된 child 접수를 거부했다.
- 영향 domain/예산·정산·claim·취소·접수 race 10.1초, 관계형 parent/공개 JSON·추가 경합 race 4.4초, lint 0 issues. I01/I02/I09와 CLI 안내를 현재 계약으로 맞췄다. 실제 외부 모델·자동 Replay/coordinator·skill/control 실행 연결 완료로 표시하지 않는다. 다음은 이 공통 비용 출처를 승인된 개선 실행과 재생 수집에 연결하는 단위다.


### P2/P4 경계: 오래된 관리 승인이 후처리를 막지 않도록 교정

- `8e2a1e1` 단계 hook 최종 exit 0(app 202.7초/integration 134.6초). 별도 리뷰는 Replay P2 교정을 확인했고, parent version 갱신이 기존 pending sync/local integration의 claim을 영구 conflict로 만드는 P2를 지적했다.
- 실제 SQLite에서 두 행동 × child 접수/terminal 부모 grant/child 취소의 6개 시나리오가 coordinator 후처리 전에 conflict로 멈추는 Red를 재현했다. pending claim의 승인 version/revision/등록 identity 불일치를 같은 tx의 failed/approval_stale로 전환하고 dispatcher는 후처리를 계속하도록 교정했다.
- 실행 횟수 0·adapter 쓰기/관측 0·원래 승인 version 유지·관측 시각 0·반복 poll 후 failed/후처리 complete를 검증했다. 해당 fixture는 별도 제거 대상이 없는 종료 Run이며 실제 미통합 결과의 보존 규칙을 완화하지 않는다. 이미 발송된 executing/unknown에는 적용하지 않고 기존 복구/관측을 유지한다.
- 관련 Sync/local integration/re-observation 영향 race 12.8초, lint 0 issues. I07에 stale 승인과 후처리의 분리·새 쓰기 재승인 미지원 경계를 기록했다. 이 교정 커밋 후 별도 리뷰와 공유 예산 변경 묶음의 phase 검증을 수행한다.


### P4-E: 승인된 개선 후보의 공통 접수·계획 연결

- `db281e2` 커밋 확인, 별도 리뷰는 stale 관리 승인 교정 확인·새 핵심 결함 없음. 이 고정 HEAD에서 공유 예산 변경 묶음의 `verify-go.sh full` 최종 exit 0: race app 212.6초/integration 207.0초/planning 97.3초, 전체 정적/경계·build·두 fuzz·실제 binary smoke 통과. 같은 전체 검사를 이 작은 단위에서 다시 반복하지 않는다.
- 개선 DTO/권한 snapshot 부재 Red→공통 Submit 및 migration034 연결. operator/원래 프로젝트와 중앙 대상 프로젝트 owner·현재 확정 Finding/version·관련 상위 Run·명시 파일 범위를 같은 tx에서 확인한다. 보호 경로 허용은 일반 routing boolean이 아니라 저장된 제안에서 만든 별도 immutable 승인이다. receipt 저장 실패 시 부모 version과 child intake까지 rollback하는 실제 SQL 반례를 검증했다.
- Proposal 상한 초과 SetPlan/추가 grant가 성공하는 Red→커널과 compiler 양쪽의 호출 한도 경계로 교정했다. 기존 부모 비용/취소/수락·변경 파일 대조를 재사용하고 두 번째 큐/실행기를 만들지 않았다. 공개 UserGoal은 개선 의도만 받으며 worker는 접수 불가다. 원인 변경 뒤 같은 intake는 과거 Run을 반환하고 새 stale 제안 승인은 거부한다.
- 작은 skill은 quick-code, control은 dev-feature라는 실행 규모 분리를 I09에 구체화했다. 필수 ops-skill-evolution·실제 validator 호출 정의가 빠지거나 optional이면 계획 거부, runtime protected 경로·범위 교체도 거부한다. 저장된 승인/범위/예산이 계획 복원·Step contract까지 유지되고 control 후보는 변경 전 계획 gate부터 시작함을 검증했다.
- 셀프 검토에서 승인 snapshot을 저장해도 worker 프롬프트에는 가설/개정 이유가 전달되지 않는 Red를 추가했다. 기존 progress/acceptance summary에 같은 승인 Proposal을 넣는 Green으로 교정하고 전역 template 호환성을 불필요하게 바꾸지 않았다. 일반 local FF는 개선 후보에 unsupported로 차단해 발행/official PR 경계를 유지했다. 작업 branch sync는 기존 명시 승인 범위다.
- 영향 개선/Child/Evolution/기존 routing race integration 6.5초/planning 2.2초; 공개 DTO·budget helper 교정 후 개선 race 1.9초/1.8초, control 계획 1.6초, lint 0 issues. lint 복잡도 기준을 낮추지 않고 공통 budget/snapshot 검증 함수를 분리했다. 후속: 실제 daemon의 후보 변경·validator·A/B·상위 비용·로컬 반영 거부 인수, 실제 Replay/발행/활성화·D-07 원래 Run 대기/재개. 이 단위를 전체 P4 완료로 표시하지 않는다.


### P4-F: 개선 후보의 실제 daemon·validator·A/B 인수

- `f065ff8` 단계 hook 최종 exit 0(app 205.5초/integration 137.4초/planning 96.9초). 별도 리뷰는 승인/정확한 범위/스킬·검사/양쪽 예산·일반 FF 차단 유지 확인, 새 핵심 결함 없음.
- 실제 daemon 시나리오를 먼저 작성하고 setup API 부재 Red를 확인했다. 기존 helper와 공통 daemon fixture를 확장해 임시 Git 저장소에 실제 validate-skills.mjs·작성 가이드와 합성 official 스킬을 커밋한다. 공식 ops-skill-evolution을 import/activate한 뒤 HTTP 제보→검토→제안→승인 child→공통 실행으로 연결했다. 유료 모델 대신 기존 별도 OS helper를 사용하며 생산 코드에 fixture 분기는 없다.
- 실제 공식 스킬의 role metadata가 director라는 점을 놓친 writer 설정이 unsupported_workflow로 거부됐다. 스킬 필터를 완화하지 않고 개정 역할을 director, 독립 평가자는 별도 역할/스킬로 교정했다. I09/CLI 안내에 이 실제 설정 조건을 명시했다. validator evidence가 평문 stdout이 아니라 저장된 구조화 capture라는 테스트 전제도 실제 계약에 맞췄다.
- 실제 Node validator stdout/exit 증거와 후보 OID를 가진 check 1개→독립 평가자 2명→validated를 race 24.5초로 인수했다. work/evaluate 총 3회·모든 Attempt 회수·parent와 child의 3회 정산/예약 0·child 제안 상한 4·stable 파일 불변·활성 source snapshot 불변·integrate_local unsupported·미병합 결과 보존 대기까지 확인했다. 단순 PASS fixture 반환으로 validator를 대체하지 않았다.
- 이 단위는 기존 제품 조립의 인수와 실제 설정 안내 교정이며 새로운 runtime을 추가하지 않았다. 전체 phase 검사 근거는 db281e2를 유지하고 변경한 app helper의 단계 검사만 수행한다. 실제 모델의 행동 품질·Replay capability·발행/활성화·원래 Run의 교정 대기/재개는 후속이다.


### P4-G: 확정 스킬 결함의 변경 발급 대기와 원인 재검토

- `b593801` 단계 hook 최종 exit 0(app 141.2초). 별도 리뷰는 실제 validator capture·정산·활성 snapshot/FF 경계·미병합 보존 확인, 새 핵심 결함 없음.
- 오류/API 부재 Red→실제 SQL/기존 coordinator Green. 원인 확정이 먼저면 mutable Claim의 입력 준비/실제 발급 양 tx에서 차단하고 skill_review로 대기한다. 반대로 실행권이 이미 발급됐으면 모든 실행/관리 회수 전 confirmed/skill 검토를 거부하고 원장/receipt를 바꾸지 않는다. 가설 검토·과거 terminal Run 검토·읽기/평가·회수는 기존 경로다. 동일 DB 직렬화 경계로 기존 실행을 임의 취소하거나 시작 사실을 지우지 않았다.
- 대기 반복에 Attempt/예약/비용이 생기지 않고 원인 판단 교정 후에도 자동 재개하지 않음을 확인했다. owner/current version의 resume_skill_review만 원인 해소·quiescence·다음 ready Step·workspace를 확인해 복원한다. HTTP 공개 상태에 현재 Finding을 표시하고, 처음 internal_error로 떨어진 알려진 대기 원인을 skill_review_required/409로 연결했다. worker/타 owner·미해소 원인을 거부했다.
- 셀프 검토에서 교정 child의 후속 결함을 원래 root 예산으로 접수할 수 없는 Red를 추가했다. source가 같은 root 또는 직접 child인지 확인해 새 sibling으로 접수하는 Green으로 교정했다. 비용 tree를 늘리지 않고 원래 목표 상한과 명시 승인을 유지한다. 035는 현재 Finding JSON의 source/status/cause 조회 index이며 별도 실행 상태 원장을 만들지 않았다.
- 영향 원인/개선/Child/claim/budget race 8.8초, lint 0 issues. I09에 원인 확정 시점·명시 재개·교정 발행 수락 미구현 경계를 구분했다. 실제 skill 결함을 지워 재개하는 우회를 권하지 않는다. 다음은 실제 Replay/Publication/발행 수락 revision 연결이다.


### P4-G 후속: dispatcher 관측 전 원인 재판정 경합 교정

- `ded8ed6` 단계 hook 최종 exit 0(app 195.3초/integration 105.6초). 독립 리뷰의 P2: 확정 skill→dispatcher 대기 저장 전 model 재판정→Claim 발급 순서로 명시 재개를 우회하는 결함을 수용했다. 실제 SQLite 시나리오에서 Claim이 성공하는 Red를 재현했다.
- 현재 Finding만 보던 Claim에 immutable FindingReview와 기존 검토/재개 event sequence 대조를 추가했다. 확정 검토 tx는 비종료 Run version도 증가시켜 오래된 관리/재개 승인을 무효화한다. 원인 재판정만으로 미승인 중단 경계가 지워지지 않고 명시 재개 event가 해당 이력을 해소한다. 새 큐/원인 상태 테이블은 만들지 않으며 036은 조회 index만 추가한다.
- 실제 SQL에서 조기 재판정·반복 polling·Attempt/예약 0·검토 receipt 실패 시 Run version/hold rollback·이미 할당된 실행권과의 경합을 확인했다. 기존 API/개선 접수 테스트의 version 전제도 새 확정 경계에 맞췄다. 원래 결과/계획은 변경하지 않는다. 관련 영향 race 7.4초 통과, 재확정 뒤 stale resume 거부와 명시 재개 후 과거 receipt 재전송의 추가 반례 race 2.5초 통과, lint 0 issues.
- GitHub PR 관측 primitive의 테스트/코드는 별도 미커밋 단위로 작성 중이며 이 교정 커밋에 섞지 않는다. 실제 원격 PR·보호/발행 기능은 아직 열지 않았다.


### P2-PR-A: GitHub PR 사실 관측 primitive

- `2e0c65f` 경합 교정 hook 최종 exit 0(integration 25.9초), 독립 재검토 요청. 이후 작업은 원래 P4 발행에 필요한 PR/merge 근거를 먼저 갖추는 순서이며 별도 실행 엔진을 추가하지 않는다.
- PRReader/관측 DTO가 없는 컴파일 Red 후 Go 표준 HTTP adapter를 구현했다. 첫 제공자는 GitHub.com, API 2026-03-10이며 공식 API의 병합 전 test merge SHA와 실제 merge result 의미를 확인해 I07에 구분했다. 토큰은 host 조립 값이고 임의 endpoint/worker 자격을 받는 공개 옵션을 열지 않았다.
- 실제 TLS httptest에서 open/test merge·mergeable 미상·closed unmerged·실제 merged·삭제된 head repo·fork ID를 구분한다. repo ID/경로/PR 번호 불일치·필수 필드 누락·불완전 병합·OID 오류를 거부하고, 401/403/404/429/500은 1회 조회 실패로 보존하며 부재/성공으로 꾸미지 않는다. redirect 대상 호출 0·과대/다중 JSON·context 취소·잘못된 target의 HTTP 호출 0을 검증했다.
- focused race 1.6초 통과. 자체 검토로 HTTP idle 자원 소유·close와 제한 시간을 명확히 했다. 이 primitive만으로 PR 발행/원격 보호/병합 완료/정리를 지원한다고 주장하지 않는다. 다음 단위는 등록 identity와 공통 API의 Run/candidate 관측 이력 연결이다.


### P2-PR-B: 알려진 PR의 등록·공통 API·영속 이력·credential 조립

- `67589b2` primitive 단계 hook 최종 exit 0. `2e0c65f` 독립 재검토는 이전 P2 교정 확인·새 핵심 결함 없음. 이번 단위는 테스트를 먼저 추가해 등록/ObservePR API 부재 Red를 확인한 뒤 실제 SQLite 원장을 구현했다.
- 037은 기존 SyncRemote에 불변 PR repository ID를 연결하고 Run당 최초 검증 후보/final batch/contract/manifest와 PR identity를 고정한다. 최초 실제 final 증거 확인·head repo/ref/OID·base target 대조 후 link/관측/event를 같은 tx에 넣는다. 실패 tx는 최초 link도 롤백한다. 결과 응답 대기 중 Run version 변경은 기록을 거부한다.
- 동일 성공 command는 provider 재호출 없이 receipt를 반환한다. 후속 head/base drift·늦은 merge result OID는 별도 관측에 쌓이며 최초 candidate/Run goal·status/version 및 기존 실행/cleanup effect는 그대로다. PR identity 교체/불완전 merge·foreign/stale/missing registration은 거부한다. 실제 provider 실패는 기존 이력을 덮어쓰지 않는다. PRHistory는 provider 없는 service에서도 소유자에게 sequence 페이지를 반환한다.
- 공통 HTTP/CLI admin register-pr-repository, run observe_pr/pr_history를 연결했다. worker·다른 owner·다른 action에 섞은 payload를 차단하고 실제 HTTP의 등록 재전송/관측/이력 page를 확인했다. 별도 provider 포트 fixture는 상태 경계 테스트용이며 HTTP parser/TLS 제한은 PR-A의 실제 httptest로 검증한다.
- daemon 선택적 pr_provider 설정은 GitHub reader를 조립하고 모든 종료/실패 경로에서 idle 연결을 닫는다. credential 설정 부재 Red 뒤 operator token과 provider/check 환경 참조 공유·없는 명시 token을 차단했다. 실제 OS provider probe에서 관리 비밀이 보이면 실패하는 fixture로 전달되지 않음을 인수했다. provider endpoint를 임의 설정하는 우회는 추가하지 않았다.
- 영향 PR/HTTP/기존 control race integration 2.5초/provider 1.6초, 실제 startup credential 경계 race 2.2초. lint가 API 복잡도 증가와 불가능한 nil 조건을 발견해 관련 원격 등록/공통 요청 envelope를 분리했다. 기준 완화나 성공 stub 없이 교정했다. 마지막 영향 race integration 3.0초/app 3.2초/provider 1.6초, lint 0 issues 및 diff whitespace 검사 통과.
- 이 관측은 보호/acceptance 통과, PR 생성, merge 실행, Publication 활성화, 원격 병합 후 worktree 폐기의 근거를 모두 대신하지 않는다. 해당 쓰기/검사/보존 수직 단위와 운영 GitHub 인수는 남아 있다. 현재 구현·CLI·I01/I07 문서를 함께 맞췄다.


### P2-PR-C: 생성 복구에 필요한 범위 제한 PR 탐색

- `651f801` 단계 hook 최종 exit 0(app 225.6초/integration 139.1초/planning 97.8초). 별도 리뷰는 2e0c65f..651f801에서 새 핵심 결함 없음, 관측과 발행/정리 권한 분리를 확인했다.
- FindPR/lookup 계약 부재 Red 후 GET 전용 primitive를 추가했다. 현재 provider repository ID/이름 확인→exact head/base/all-state 목록→Run 표식 유일성→상세 응답 재대조로 연결한다. 총 10초/최대 10×100개 제한을 넘어가거나 목록이 불완전하면 없음으로 반환하지 않는다.
- 실제 TLS 서버에서 부재·유일 표식·closed unmerged·다음 페이지의 표식·두 표식·표식 없는 기존 PR·상세 ID/표식 변화·503·한도 소진·동명 저장소 교체를 검증했다. 모든 경로의 원격 write 호출 0, scoped query와 페이지 상한을 확인했다. 관련 read/find race 1.7초, 린트 0 issues.
- 이 탐색은 상관관계 확인이며 실제 creation 미발송 증명이나 새 쓰기 승인이 아니다. 다음은 승인된 draft 생성의 POST 전 범위/후보 확인과 응답 유실 처리 primitive, 이후 기존 effect/dispatcher로 연결하는 단위다. 공개 생성/병합/보호 정책은 아직 미지원이다.


### P2-PR-D: 고정 후보 draft 생성 transport와 불명 응답

- `e94e24b` 탐색 primitive hook 최종 exit 0. CreateDraft/요청 계약 부재 Red 후 별도 쓰기 포트를 구현했다. 유효 credential/고정 요청→등록 repository/표식 탐색→정확한 remote ref/OID→한 번의 draft POST로 제한한다. 같은 PR이 이미 있으면 별도 already_exists 관측이며 새 쓰기는 없다.
- TLS httptest에서 요청 title/body/Run 표식/head/base/draft/maintainer 권한을 관찰한다. repo 교체·발송 전 head 변경·표식 없는 PR·탐색 불가·credential 누락은 POST 0, 응답 유실은 POST 1 뒤 GET만으로 재관측, 발송 뒤 head 변화는 실제 PR identity와 오류를 함께 보존했다.
- 셀프 검토에서 Create 응답의 number=0이 기존 GET converter의 입력 가정을 우회하는 Red를 추가했다. 모든 DTO 변환 후 공통 PRObservation.Valid를 확인하는 Green으로 교정해 불완전 생성 응답을 성공/미발송으로 표시하지 않았다. HTTP/JSON helper는 GET/POST 공통 제한을 재사용하며 POST 자동 재시도는 없다.
- 관련 provider race 1.7초 통과. 추가 공통 postcondition으로 드러난 함수 복잡도 경계는 중복 repository identity 검사를 공유해 기준을 유지한다. 아직 실제 create 승인 원장/dispatcher/public action은 조립하지 않았으며 실제 원격 쓰기는 수행하지 않았다. 다음은 기존 effect와 같은 소유/유한 관측/취소/승인 stale 처리로 연결하는 수직 단위다.


### P2-PR-E: 생성 승인 원장·공통 제어·유한 복구

- `7808d57` transport hook exit 0 및 e94e24b/7808d57 독립 리뷰에서 추가 핵심 결함 없음. 생성 원장/driver와 공개 PRCreate API 부재의 컴파일 Red를 각각 먼저 확인했다.
- 기존 SQLite effects/dispatcher에 owner/current version/final 실제 증거/정확한 후보·project/remote snapshot을 고정했다. 별도 queue 없이 생성 요청 한 번을 실행하며 승인 전 취소·stale은 외부 호출 0으로 종료한다. 원래 validated Run/모델 비용/Attempt를 바꾸지 않는다.
- 응답 유실 이후 polling은 추가 호출 0, 복구는 FindPR 또는 알려진 identity의 ReadPR로만 진행한다. 관측 소비를 먼저 저장해 결과 저장 실패 뒤 같은 driver 생애에서 반복 호출하지 않는다. 새 생애나 explicit 단발 관측 승인만 추가 읽기를 허용한다. 성공 action/PRLink/관측/event는 같은 tx이며 rollback 뒤 부분 연결이 남지 않는다.
- 실제 HTTP의 create/status/cancel/observe_pr_creation을 연결하고 worker/다른 action 혼합·불명 발송 후 취소·조회 중 중복 permit을 거부했다. 동일 read command receipt 재전송은 호출을 늘리지 않는다. daemon은 선택적 provider와 동일 driver를 조립하며 미구현 보호/merge/발행 기능의 성공을 반환하지 않는다.
- 기계 검사에서 실행권 claim의 err 변수 가림을 발견했다. `TestPRCreationClaimStorageFailureNeverDispatches`에서 저장 실패를 숨기는 Red를 재현한 뒤 error 경로를 교정했다. 저장 실패 호출 0과 복구 뒤 단 한 번의 생성까지 Green으로 확인했다. 공개 분기는 기능별 helper로 나눠 cyclop 한도를 유지했다.
- PR 생성/관측·Sync/LocalIntegration/stale 관리 영향 race 17.0초, lint 0 issues. I07/CLI 문서에 현재 수직 경로와 새 쓰기 재승인·보호/PR ready/merge/원격 정리 미구현 경계를 맞췄다. 실제 원격 쓰기는 수행하지 않았다.


### P2-PR-F: 검사 ID·suite·출처의 읽기 관측

- `2196fe8` 생성 effect 단계 hook 최종 exit 0(app 225.8초/integration 139.6초/planning 97.3초), 별도 채팅에 고정 범위 리뷰 요청. 생성 API·저장 실패 교정 뒤 app/provider 추가 race 2.2/1.6초도 통과했다.
- RemoteCheckReader/DTO 부재 Red 이후 개별 Check ID와 suite 조회 primitive를 구현했다. 실제 TLS 테스트에서 success/neutral/skipped/queued와 이전 check success+재요청된 suite queued를 구분한다. repo ID/이름·check/suite ID·App·head SHA·필수 상태/완료 시각 누락과 불일치를 거부한다.
- suite 조회가 401/404/429/500이면 기존 check 성공을 사용하지 않고 전체 관측 불가로 반환하며 호출은 GET 두 번 이하, 잘못된 요청은 호출 0이다. 외부 응답 URL을 따라가지 않고 기존 timeout/body/redirect/secret 정제 경계를 재사용한다. focused race 1.6초, lint 0 issues.
- GitHub 공식 계약을 확인해 suite 재요청은 check 자체를 초기화하지 않을 수 있음을 반영했다. 이 개별 관측은 최신 required-check 전체 coverage·trusted reporter 승인·보호 규칙 수락이 아니며 아직 공개 인수 판정으로 조립하지 않았다. I07에 이 구분과 reference 목록 제한을 기록했다.


### P2-PR-E 리뷰 교정: 최초 PR 연결 경합과 실제 효과 보존

- `bb55bb0` 검사 출처 primitive hook exit 0. 7808d57..2196fe8 독립 리뷰 P2를 수용했다. 생성 A executing 중 별도 관측 B가 최초 링크를 선점하면 A 결과 저장이 반복 rollback되는 반례다.
- 실제 SQLite 테스트에서 생성 먼저/별도 read 먼저/생성 pending 세 순서의 링크 선점과 이미 상충한 과거 link의 관측 유실을 Red로 재현했다. 최초 링크 기록의 prepare tx에 생성 intent 귀속 확인을 추가해 read 전/후 양쪽에서 거부한다. 생성 취소 후에는 명시 조회가 정상 연결됨도 확인했다.
- 이미 충돌한 이력은 자동 교체하지 않고 실제 생성 관측을 effect/event에 저장해 unknown / pr_link_conflict로 유지한다. PRLink 및 기존 관측은 그대로 보존하고 단발 복구는 알려진 identity만 조회한다. 저장 실패를 성공으로 삼거나 새 쓰기로 우회하지 않는다. 과거 충돌 자체의 명시 조정 capability는 후속이다.
- 생성/관측 영향 race 7.1초, lint 0 issues. 기존 원자 성공 저장과 결과 저장 실패 rollback 시나리오도 함께 통과했다. 다음은 이 교정 확정 커밋 재검토 및 PR 원장/dispatcher 주요 phase 전체 검증이다.


### PR 접수·생성·복구 단계 검증 완료

- `dcab88a` 교정 hook 최종 exit 0(integration 27.0초). 2196fe8..dcab88a 독립 재검토는 최초 연결 경합 교정과 실제 효과 보존을 확인했고 새 핵심 결함 없음으로 종료했다. Check/suite provenance 역시 전체 required coverage/정책 PASS로 승격하지 않음을 확인했다.
- `dcab88a`에서 `bash scripts/verify-go.sh full` 최종 exit 0. lint/vet·실제 금지 의존/exec 경계 반례·검사 범위 fixture·전체 race(app 236.4초/integration 223.0초/planning 97.5초)·build·domain/skillset fuzz·실제 binary smoke가 통과했다. 검증 중 코드 변경은 없었다.
- 설계 대조: 공통 접수/한 Run/기존 effects·dispatcher 유지, 실제 증거에 고정한 행동 승인, 저장 후 발송, 불명 응답의 유한 읽기 복구, Run 결과와 후처리 분리, 서버 사실과 최종 인수 분리를 유지한다. 이번 단계는 원격 보호 enforcement나 원격 merge/폐기·P4 활성화·P5 완료가 아니다. 실제 GitHub credential/원격 작업은 사용하지 않았다.
- 다음은 I07의 보호 정책 관측과 trusted reporter/현재 검사 집합·후보/통합 대상 대응이다. 이후 실제 replay/승인 발행·최초 synced/pr_ready/merged goal·P5 채널을 이어간다. 같은 전체 검증은 이 단위에 반복하지 않는다.


### P2-PR-G: classic 보호 설정의 사실 관측

- phase 검증 기록은 `fa109b1`로 저장했다. 다음 단위는 BranchProtectionReader/DTO 부재의 컴파일 Red 후 Go provider read를 구현했다. 전체 검증을 반복하지 않고 변경 provider 시나리오만 실행했다.
- 실제 TLS 서버에서 repository ID 앞뒤 대조·slash 포함 branch path·정확한 응답 대상·GET 3회 이하를 확인했다. 설정된 admin/force/deletion·required context/App·review/bypass와 누락 필드를 분리한다. unknown을 false/빈 목록으로 바꾸지 않고 any-app(-1)을 trusted App으로 바꾸지 않는다.
- ID/branch 변경·잘못된 App/우회 ID·중복 검사·음수 review 수·403/404/429/500을 거부하며 invalid target은 HTTP 호출 0이다. focused race 1.5초, lint 0 issues. I07에 classic-only/비원자 관측 및 ruleset·현재 actor bypass·최종 enforcement 미구현 경계를 명시했다.
- 실제 원격 보호 변경/검증이나 GitHub 쓰기는 수행하지 않았다. 다음은 실제 required-check 선택/신뢰 reporter와 프로젝트 IntegrationPolicy를 같은 후보/계약에 묶는 인수 경로다.


### P2-PR-H: 고정 검사 결과 게시 transport

- `58b25d6` 보호 관측 hook 최종 exit 0. 테스트에 PublishCheck/DTO 부재 컴파일 Red를 먼저 확인한 뒤 provider transport를 구현했다. 기대 App ID는 독립 입력이며 token의 출처를 이름만으로 추정하지 않는다.
- 실제 TLS에서 exact repo/head/name/external ID/conclusion/output의 POST 한 번과 suite provenance 재대조를 검증했다. success/failure 모두 전달하며 자격/대상/입력 오류는 POST 0, 응답 유실·source/head/external ID 불일치·suite 읽기 실패·ID 누락은 POST 1 및 오류다. 응답 ID와 유효한 실제 관측은 성공 불가 상황에도 구분해 보존했다.
- 기존 ReadCheck의 provenance 변환을 공유해 공개 DTO의 필수 사실 검증을 중복 구현하지 않았다. 관련 read/publish race 1.6초, lint 0 issues. 전체 phase 검증은 반복하지 않았다.
- 이 port는 실제 kernel acceptance/승인 원장/불명 ID 탐색과 아직 조립하지 않았으며 외부 status 게시를 수행하지 않았다. 다음 단위는 unknown 게시 결과의 bounded 탐색, 이후 프로젝트 인수 정책/증거/현재 head-base와 연결하는 trusted reporter다.


### P2-PR-I: 불명 검사 게시 identity의 bounded 탐색

- `ea194de` 게시 primitive hook 최종 exit 0. 선행 lint의 테스트 HTTP 숫자 상수 지적은 정식 상수로 교정했고 lint 0 issues로 재확인한 뒤 커밋했다.
- FindCheck/lookup 계약 부재 Red 후 GET-only 복구를 구현했다. GitHub reference 목록의 1000 suite 제한을 먼저 App/name 필터 없는 count로 확인하고, exact App/name/head 범위의 전체 페이지와 unique external ID를 찾은 뒤 상세 check/suite를 재대조한다. count 전후 변화·중복·누락·범위 불일치·상한 소진은 부재로 반환하지 않는다.
- TLS fixture에서 게시 응답 유실→FindCheck 재확인의 POST 총 1회, 다음 페이지 marker, 완전 빈 결과, 두 marker, 중복 ID, 상세 변경, suite/list 한도, 불완전/null 페이지, provider 실패를 검증했다. 정확히 10페이지×100개 한도도 실제 응답으로 확인했다. 관련 read/publish/find race 1.7초, lint 0 issues.
- 총 10초/최대 GET 15회이며 같은 count에서의 동시 변경·이력 삭제·원자 snapshot까지 보장하지 않는다. 이 lookup은 unknown의 새 쓰기 승인이 아니고 required-check coverage가 아니다. 이후 action 원장과 acceptance를 조립할 때 이 경계를 유지한다.


### P2-SYNC-J: 최초 synced 목표의 한 Run 완료 경로

- `c263cab` hook 최종 exit 0. fa109b1..c263cab 독립 리뷰는 classic 보호/고정 게시/유한 조회의 핵심 계약에 새 결함 없음으로 종료했다. lookup과 protection transport를 최종 인수 성공으로 오인하지 않는 경계는 유지한다.
- GoalSynced로 실제 접수한 SQL/Efs 시나리오부터 작성했고 AwaitSyncApproval 부재의 컴파일 Red를 확인했다. 계획/검증 이후 같은 Run을 sync_approval로 대기시키고 exact candidate의 별도 승인·기존 effect 발송·관측 성공·terminal 증거 확인을 연결했다. 원문 hash/goal/Run ID가 유지되며 Sync에 추가 Attempt/모델 예산을 사용하지 않는다.
- Run 취소와 pending Sync 취소를 같은 tx로 기록한다. 전송 중 취소는 실제 원격 효과를 보존하면서 Run을 Cancelled로 완료한다. 응답 유실은 sync_failed에서 유한 재관측만 허용한다. 결과 tx 유실 뒤 재시작 읽기로 복구하고, 원격 성공만으로 유실된 최종 증거/후처리를 통과시키지 않는 시나리오를 확인했다.
- 라우터는 host가 SyncDriver를 조립할 때만 최초 synced를 허용한다. 미조립 거부와 기존 quick 검증 유지/PR-ready·merged 미지원 테스트를 먼저 작성했다. 실제 daemon에서 unsupported_workflow Red 후 host 조립을 구현했고 HTTP→worker/검증→소유자 승인→임시 bare Git exact OID→동일 Run Done을 통과했다. 기존 사후 validated Sync 경로도 유지한다.
- 영향 race: integration 12.4초, app 37.3초, planning 1.7초 통과. lint가 조정/종료 함수의 복잡도 초과를 발견해 취소 진행과 goal 판정을 별도 함수로 정리했고 lint 0 issues 재확인했다. I00/I06/I07/사용 안내에 최초 goal과 사후 행동을 구분해 교정했다. 단계 commit hook과 독립 리뷰/주요 phase 전체 검증 결과는 다음 기록에 남긴다.
- 미구현: 유한 쓰기 재승인, 초기 pr_ready/merged 목표, trusted acceptance/통합 정책, 보호/실제 merge, replay 발행·활성화, P5 채널. 실제 외부 remote/유료 모델/운영 DB 작업은 수행하지 않았다.


### 최초 synced phase 검증과 개발 계획 수집 교정

- `b01bce6` commit hook exit 0(app 237.7초, integration 141.6초, planning 97.9초). 이어서 동일 고정 HEAD에서 `bash scripts/verify-go.sh full` exit 0: lint/vet·금지 의존/exec 반례·검사 범위 fixture·전체 race(app 252.8초, integration 222.7초, planning 95.0초)·build·domain/skillset fuzz·실제 binary smoke 통과. 전체 검증 중 편집하지 않았다.
- c263cab..b01bce6 독립 리뷰 P2를 수용했다. router가 최초 synced의 dev-feature를 허용하지만 candidate.capturePlan이 GoalValidated만 허용하여 첫 계획 수집에서 멈추는 공백이다. 기존 quick 경로 검증만으로는 이 확장 경로를 인수할 수 없었다.
- 최초 요청/저장 입력부터 GoalSynced인 계획 artifact 시나리오에서 `unsupported_workflow` Red를 확인했다. 수집에서 GoalValidated/GoalSynced를 함께 허용하며 소유권·고정 계획·원문/증거·dirty/source 검증은 그대로 둔다. 전체 production GoalValidated 분기를 찾아 개선 Run의 validated 전용 정책과 달리 일반 개발 전달 목표를 제한하는 곳이 이 수집 경계였음을 대조했다.
- 실제 daemon/HTTP/SQLite/OS helper/임시 bare Git으로 dev-feature의 Frame→Blueprint→Gate 0→Slices→full/A-B→sync 승인→같은 Run Done을 검증했다. 승인 직전/이후 Attempt 수 일치로 Sync가 모델 작업을 추가하지 않음도 확인했다. 영향 race candidate 5.2초, app 31.1초, lint 0 issues. 기존 전체 검증은 반복하지 않고 교정의 정상 hook 및 독립 재검토를 진행한다.


### P2-POLICY-A: 프로젝트 인수 정책 선언·버전·공개 경로

- `ecbd96d` 교정 hook exit 0(candidate 15.0초, app 184.3초). b01bce6..ecbd96d 독립 재검토는 synced 개발 계획 수집/기존 증거 경계 교정을 확인했고 새 핵심 결함 없음으로 종료했다.
- 정책 타입/Set·Read 서비스 부재의 컴파일 Red 후 038 migration과 공통 StateTx 기반 registry를 구현했다. project owner+operator만 등록한 PRRepository/remote에 새 정책 revision을 승인할 수 있다. current revision CAS와 SQL MAX(revision) 조건을 함께 사용하고 command receipt는 불변이다. 같은 revision 교체 경합의 단일 성공, 과거 명령 replay의 비활성화, DB 재시작 뒤 역사 조회를 실제 SQLite로 확인했다.
- required check의 이름/App source를 명시하고 any-App·중복 이름·acceptance 누락·worker 승인 정책을 거부한다. off/manual에는 원격 검사/acceptance를 강제하지 않는다. requested_baseline_mode는 요구 선언일 뿐 서버 보호 관측이나 enforcement qualification이 아니며, 선택한 merge strategy도 실행 capability를 활성화하지 않는다.
- API DTO 부재 Red 후 공통 authenticated HTTP/CLI admin set-integration-policy/read-integration-policy를 연결했다. 실제 HTTP를 통한 생성/과거 조회, worker token·혼합 payload 거부를 검증했다. 선언 자체는 remote/network 작업·Run·effect를 생성하지 않는다. 최종 인수와 reporter/merge action은 아직 조립 전이다.
- 집중 race 1.9초 통과. 린트가 이미 nil임이 확정된 테스트 조건과 exported type 주석을 지적해 교정했고 lint 0 issues로 재확인했다. I01/I07/사용 안내에 명령·revision/hash·경량 수동 모드·서버 관측과의 분리를 기록했다. 새로운 전체 phase 검증은 반복하지 않으며, commit hook 결과와 후속 acceptance 연결은 다음 기록으로 이어간다.


### P2-TARGET-A: 현재 base가 포함된 고정 후보의 Git 관측

- `608b985` 정책 선언 commit hook exit 0(app 264.7초, integration 142.3초, planning 97.7초). ecbd96d..608b985 독립 리뷰는 권한·revision CAS·불변 receipt·snapshot hash와 선언/서버 보장 분리를 확인했고 새 핵심 결함 없음으로 종료했다.
- CandidateIntegration DTO/inspector 부재 컴파일 Red 후 exact head/base commit·등록 repository/common-dir·실제 tree와 ancestry를 읽는 port/Go Git adapter를 구현했다. 본문은 원격 PR/최종 Verdict를 추정하지 않으며 아직 reporter에 조립하지 않았다. base 미포함/미수집 object는 거부하고 새 worktree/fetch/ref 쓰기나 모델 호출을 하지 않는다.
- 실제 Git replace가 동일 OID의 ancestry/tree 해석을 바꾸는 Red를 추가 재현했다. 이 inspector의 object 조회/관계/tree 읽기에 --no-replace-objects를 적용하고 legacy info/grafts 존재는 거부했다. 공통 Git transport를 일괄 변경하지 않았다. 같은 호스트 metadata 변조의 OS 격리까지 보장하지 않는다.
- 최초 테스트의 worktree 목록 예상 경로는 macOS canonical 경로 차이를 무시했으므로, 실제 검사 전후 목록 동일성을 비교하도록 교정했다. 실제 temp Git의 candidate와 이후 HEAD·dirty 파일·replace/graft·base 전진·객체 누락·repository 변경 시나리오 race 3.4초, lint 0 issues 통과. 다음은 policy revision/hash·final 후보/evidence·현재 PR과 이 관계 증거를 승인된 acceptance 게시 원장에 묶는 작업이다.

### P2-ACCEPTANCE-A: 승인된 후보 검사 게시와 유한 복구

- `193cae1` fixed Git inspector hook exit 0(git 18.4초/domain 0.1초). Acceptance 타입/서비스/driver와 공개 DTO 부재 Red 후 기존 effects·dispatcher에 한 Run당 승인된 게시 행동을 연결했다. owner/current version·final 실제 증거·PRLink·정책 revision/hash·현재 PR head/base와 실제 base 포함 관계를 고정한다. provider credential은 daemon 안에 유지하고 worker가 검사 결론/출처/본문을 지정하지 않는다.
- 실제 SQL/Efs와 authenticated HTTP 시나리오에서 transport action 목록 누락으로 not_found Red를 추가 확인했다. client/server route 목록을 한 함수로 통합하고 공개 publish/status/cancel/observe를 연결했다. 후처리 완료 Run도 새 action을 발견하며 원래 goal/Run/Attempt/모델 예산은 바꾸지 않는다.
- 승인 취소·정책 변경(사전/PR 조회 중)·head/base 변경·통합 관계 불일치·실제 증거 소실은 POST 0으로 종료한다. 실행권 저장 실패도 POST 0, 게시 결과 저장 실패는 POST 총 1 후 조회로만 복구한다. 관측 소비 저장→조회→결과 저장 유실에서는 같은 driver 생애의 반복 읽기를 차단하고 새 생애만 한 번 읽는다. 입력 불일치 시 실제 PR 관측 유실 Red를 재현하고 실패 기록에도 유효한 실제 관측을 보존하도록 교정했다.
- focused acceptance race 6.9초, lint 0 issues 통과. I07/사용 안내에 고정 후보 acceptance 게시와 현재 전체 인수/보호 보장의 차이, Draft 허용, POST 이후 비원자 변경, Run당 첫 쓰기 한도와 후속 재승인을 명시했다. 실제 GitHub 쓰기·유료 모델·운영 DB 작업은 수행하지 않았다. 다음은 확정 commit 독립 리뷰와 정책/게시 연결 phase 전체 검증이다.


### 정책·후보 게시 phase 검증과 독립 리뷰 교정

- `d96e6b1` acceptance commit hook exit 0(app 264.9초/integration 145.7초/planning 98.7초). 고정 HEAD에서 `bash scripts/verify-go.sh full` exit 0: lint/vet·실제 금지 의존/exec 경계 반례·검사 범위 fixture·전체 race(app 279.6초/integration 231.7초/planning 97.0초)·build·domain/skillset fuzz·실제 binary smoke 통과. 실행 중 편집하지 않았다.
- 608b985..d96e6b1 별도 읽기 전용 리뷰의 P2를 수용했다. PR/Git 관측 후 claim tx에서 정책 변경을 발견하면 POST는 막지만 r=current로 수집한 관측을 잃는 공백이다. policy_changed_during_preflight 시나리오에 실제 PR/관계 보존과 원래 승인 revision 유지 assertion을 넣어 Red를 확인했다. 최신 stored approval을 유지하면서 이번 preflight의 실제 관측만 실패 기록에 함께 보존하도록 교정했다.
- 전체 검증으로 모든 진단 보존 경합이 확인됐다고 주장하지 않는다. 교정은 acceptance 영향 race/lint·정상 hook·고정 범위 재리뷰로 확인하며 같은 전체 phase 검증을 반복하지 않는다. Run goal/권한·원자 effect claim·유한 읽기·게시/현재 보호 qualification 분리 설계는 유지한다.

### P2-CHECK-J: 현재 검사 선택과 재실행 관측

- `9107005` 정책 경합 교정 focused race 7.0초/lint 0 issues, hook integration 27.9초 exit 0. d96e6b1..9107005 독립 재리뷰는 원래 승인/POST 차단과 관측 보존을 확인했고 새 핵심 결함 없음으로 종료했다.
- CurrentCheck DTO/port/method 부재 컴파일 Red 후, 과거 check ID를 받지 않는 fixed head/name/App 선택 조회를 구현했다. 공식 API의 latest가 완료 시각 기준이라는 계약을 확인해 전체 scoped 실행도 읽고, 선택 밖의 active 재실행을 무시하지 않도록 했다. 모호한 다중 latest는 자체 ID 정렬로 성공을 고르지 않는다.
- 실제 TLS 테스트에서 과거 실패→성공 재실행, 과거 성공→실패/queued, latest 밖 active, suite 재요청, 빈 결과, 조회 중 새 active/선택·상세 변경·출처/페이지/한도/provider 장애를 확인했다. 입력 오류 호출 0, GET-only이며 일반 10회/최대 28회·10초로 제한한다. 앞뒤 목록 비교는 원자 snapshot 보장이 아니다.
- 기존 bounded FindCheck 목록 읽기를 공유하고 게시 identity 복구/두 marker/10페이지 한도도 함께 검증했다. provider 전체 race 2.1초, lint 0 issues. I07에 현재 선택과 전체 coverage/보호 qualification의 경계를 추가했으며 공개 인수/goal 성공은 아직 활성화하지 않았다. 다음은 이 관측들을 정책의 required 전체 집합과 PR/base에 결합하는 인수 경로다.

### P2-CHECK-K: Actions 최신 workflow·attempt와 실제 job 연결

- `50027e5` 현재 선택 hook exit 0(provider 0.4초/domain 0.1초). 9107005..50027e5 독립 리뷰는 제한된 조회 계약과 기존 FindCheck에 새 핵심 결함이 없음을 확인했다. 동시에 공식 문서 대조에서 발견한 ‘새 workflow suite가 아직 named check를 만들지 않으면 옛 성공만 보인다’는 후속 인수 전 공백을 확인했다. 전체 coverage에 조립하기 전에 이 경계를 보강했다.
- 실제 TLS로 stable suite count와 all/latest가 옛 성공만 반환할 때 새 workflow를 놓치는 Red를 재현했다. check/suite의 App slug 관측을 추가하고 current 선택은 source 미확인을 거부한다. Actions는 exact suite/head→유일 workflow run→해당 workflow/head 최신 run_number→현재 attempt 전용 jobs의 실제 check URL/이름/상태→앞뒤 run/최신 실행 확인을 요구한다. 외부 App은 기존 경로를 유지한다.
- 현재 job, 새 workflow에 check 미생성, 이전 attempt job, 비대상 이벤트, 조회 중 attempt/새 실행 변화, Actions 권한 부재, workflow 1000건 한도, job 누락을 검증했다. 공식 jobs 예시에는 per-job run_attempt가 없어, 이를 필수로 가정한 구현이 정상 응답을 거부하는 Red도 확인했다. attempt 전용 endpoint를 근거로 삼되 응답에 상충 값이 있으면 거부하도록 교정했다.
- 영향 provider/domain race 2.2/1.2초 통과. 린트의 job 파서 복잡도 초과는 소속 검증 함수를 분리해 0 issues로 교정했다. Actions 전체 관측은 동일 10초·최대 70 GET(보통 16)이며 재시도/쓰기/AI 호출이 없다. 원자성·부분 재실행의 이전 job 재사용·fork/merge queue·현재 전체 coverage/보호 인수는 주장하지 않으며 미확인을 자동 재실행으로 바꾸지 않는다. I07에 이 한계와 공식 출처를 통합했다.

### P2-CHECK-L: 선언 검사 집합 관측과 불변 receipt

- `0b64fe2` Actions 출처 hook exit 0(provider 0.4초/domain 0.1초). 50027e5..0b64fe2 독립 리뷰는 S2 미생성 공백 차단·현재 attempt job 연결·앞뒤 실행 대조를 확인했고 새 핵심 결함 없음으로 종료했다. 부분 재실행/fork/merge queue와 전체 인수는 미지원으로 유지한다.
- 서비스/DTO 부재 컴파일 Red 후 실제 SQL/Efs의 정책 필수 검사 조회를 구현했다. 기존 final 후보·PRLink·policy/hash와 요청 head/base에 고정하고 acceptance의 실제 승인 게시 ID/marker도 대조한다. missing→pending→success의 새 관측 이력, 동일 명령 replay 호출 0, 다른 acceptance 성공 거부, 정책 변경 중 실제 관측 보존과 stale 결과를 확인했다.
- 039 receipt와 event를 같은 tx에 저장한다. event 저장 실패 반례에서 insert rollback/성공 receipt 없음과 사용자의 명시 읽기 재요청을 검증했다. 읽기에 별도 큐/자동 재시도를 추가하지 않았고 수집 30초/각 provider 한도·Run/모델 비용·goal 유지 경계를 기록했다. 저장 전 동시 요청/저장 실패 후 명시 요청의 읽기 중복 가능성도 숨기지 않았다.
- 공개 DTO 부재 Red 후 공통 HTTP/CLI observe_checks/check_observation 및 daemon reader 조립을 연결했다. 실제 authenticated HTTP의 worker/혼합 payload 거부와 저장 receipt 조회·외부 쓰기 0을 확인했다. reports는 policy_head_checks scope이며 서버의 effective required set·test-merge/동명 status·보호 qualification/PR-ready/merge 권한이 아니다.
- 선택적 job의 실패를 필수 check 실패로 확대하지 않는다. 현재 attempt job 소속이 확인돼도 suite의 선택적 job 실행 때문에 막히는 Red를 재현하고, 소속 증명된 Actions job 자체 상태를 사용하도록 교정했다. 출처 없는 Actions 성공은 여전히 unavailable이다. 영향 coverage/acceptance race 8.9초·lint 0 issues 통과. I01/I07/사용 안내에 범위·이력·불명·경량 조회 경계를 맞췄다.

### 기계 검증 비용 교정: 모듈 루트 문서의 검사 범위

- `5e81914` 선언 검사 집합 hook exit 0(app 265.1초/integration 147.6초/planning 98.7초). 모듈 루트 README 변경이 Go 패키지 미소속 파일 fallback에 걸려 매번 전체 회귀를 선택하는 원인을 확인했다.
- 루트 Markdown/패키지 내부 Markdown fixture/루트 Go 패키지가 있는 Markdown/미소속 설정 파일을 함께 추가했다. 루트 문서만 변경한 기대 빈 범위가 `./...`로 나오는 Red 후, 소유 Go 패키지가 없는 모듈 직하 Markdown만 테스트 실행 범위에서 제외했다. package-owned 파일과 알 수 없는 설정·삭제 fallback은 유지한다.
- 범위 fixture·실제 hook rename-out 반례 및 shell 문법 검사 Green. 전체 컴파일·린트·명시 영향 시나리오·주요 phase 전체 검증을 줄이지 않는다. 별도 리뷰의 acceptance suite 집계 실패 지적은 다음 교정 단위에서 처리한다.

### P2-CHECK-L 독립 리뷰: acceptance의 숨은 suite 성공 조건 교정

- `0330dbe` 검사 범위 교정 hook exit 0(기존 전체 Go 결과 캐시 재사용). 0b64fe2..5e81914 읽기 전용 리뷰 P2를 수용했다. coverage가 개별 필수 검사를 판정해도 acceptance 게시가 suite 전체 success를 요구해 선택적 검사 실패를 숨은 필수 조건으로 만들었다.
- 실제 SQL/Efs에서 completed/failure suite 안의 acceptance success가 unknown으로 남는 Red를 확인했다. 즉시 게시 확인과 queued suite→완료 후 명시 관측의 두 경로를 추가했다. exact repository/head/App/name/ID/marker·개별 check success·suite completed는 유지하며 집계 conclusion만 성공 조건에서 분리했다. coverage의 own acceptance ID/marker 연결과 쓰기 총 1회도 확인했다.
- 영향 acceptance/coverage race 9.9초·lint 0 issues. 미완료 suite는 여전히 unknown이고 자동 POST/재관측 루프를 만들지 않는다. I07 계약과 README의 오래된 미구현 표기를 함께 교정했다. 서버 required set·보호 qualification·원격 merge 인수는 여전히 후속이다.

### P2-PROTECTION-B: branch 적용 active ruleset 목록

- `6297d08` acceptance 교정 hook exit 0(integration 28.5초). 5e81914..6297d08 독립 재리뷰는 suite 조건/coverage 연결과 문서 검사 범위 교정을 확인했고 새 핵심 결함 없음으로 종료했다.
- DTO/port/reader 부재의 컴파일 Red 후 등록 repository/branch에 적용되는 서버 active rules 목록을 구현했다. classic 보호만으로 조직 수준 규칙을 누락하지 않도록 별도 관측으로 유지하며 wildcard/상속 엔진을 만들지 않는다. source/type/ID와 미지의 parameter 원문·정확한 정수 값을 보존한다.
- 실제 TLS 시나리오로 두 페이지의 repository/organization 규칙과 미지 규칙, 명시 빈 배열, null/중복 페이지/한도/잘못된 출처·parameters/ID 누락/403·404/조회 뒤 repository 변경을 확인했다. 읽기만 수행하며 정상 3GET/최대 12GET·10초이고 full 최종 페이지는 미확인이다. null/오류를 빈 보호로 바꾸지 않는다.
- focused provider race 1.6초 통과. 테스트의 HTTP magic number 린트 지적을 표준 상수로 교정한 뒤 lint 0 issues. I07에 active_rulesets 범위와 비원자 페이지 관측·branch 존재/actor bypass/전체 qualification 미증명 경계를 기록했다. 다음은 해당 ruleset 상세의 우회 사실과 classic 정책을 결합하는 상위 인수다.

### P2-PROTECTION-C: ruleset 상세의 우회 정보 가시성

- `5494cbd` active 규칙 hook exit 0(provider 0.4초/domain 0.1초). 6297d08..5494cbd 독립 리뷰는 출처·미지 parameter·빈값/불완전 구분에 새 핵심 결함 없음으로 종료했다.
- DTO/port/상세 reader 부재 컴파일 Red 후 known ID를 includes_parents=true로 읽는 경로를 구현했다. 공식 API의 bypass_actors 숨김을 확인해 nil(미확인)과 명시 []를 구분했다. target/enforcement/조건/규칙 및 미지 actor/mode를 관측 그대로 보존하며 자체 권한 판정은 하지 않는다.
- 실제 TLS로 조직 상세·숨겨진/빈/존재하는 bypass·DeployKey null ID·미지 actor/mode·disabled 상태·ID/source 변경·rules 누락·잘못된 actor/조건·403·조회 뒤 repository 변경을 확인했다. active 목록의 공통 source/parameter 검증을 공유하고 두 경로 focused race 1.6초 통과. 린트의 조건식 가독성 지적을 switch로 교정해 0 issues로 확인했다.
- 일반 3GET/총 10초로 제한하고 response URL을 따르지 않는다. 상세 관측만으로 branch 적용/현재 actor 권한/보호 qualification·병합 허가를 만들지 않는다. 다음은 classic+active 목록+상세의 일관된 사실을 정책 요구와 결합하는 인수 계층이다.

### P2-PROTECTION-D: 승인 정책에 연결한 보호 사실 원장·공개 조회

- `d8debbf` 상세 reader hook exit 0(provider 0.4초/domain 0.1초). 5494cbd..d8debbf 독립 리뷰는 bypass 가시성과 identity/출처·미지 actor 보존에 새 핵심 결함 없음으로 종료했다.
- 서비스/DTO 부재 Red 후 project owner/operator의 현재 정책 revision/hash·repository/stable에 묶인 명시 관측과 040 불변 원장을 구현했다. active 앞뒤/상세의 source/type/ID/전체 규칙·parameters를 대조하고 actual classic도 함께 저장한다. 수집 30초·상세 16개·JSON 1 MiB로 제한하며 Run/queue/외부 쓰기를 추가하지 않았다.
- 실제 SQL/Efs에서 hidden bypass/null과 명시 빈 목록, 동일 명령 무조회 replay·역사 보존·Run 불변, 조회 중 정책 변경의 당시 사실 보존, rule 집합/parameter 변경·다른 상세 ID·classic 불가·저장 실패를 확인했다. 정책 drift는 basis_current=false, 불완전/불일치 source는 failures와 sources_consistent=false다. 숨겨진 bypass가 있어도 출처 일치는 가능하므로 이 값을 enforcement 판정으로 쓰지 않는 계약을 분명히 했다.
- 공개 DTO 부재 Red 후 authenticated HTTP/CLI admin observe-protection/read-protection과 daemon reader를 조립했다. worker·혼합 payload 거부, 저장 receipt 조회의 네트워크 0·외부 쓰기 0을 확인했다. 전체 focused race 4.8초, 추가 parameter drift 포함 영향 race 3.9초 통과. admin 분기의 린트 복잡도 초과는 기존 project 등록을 전용 함수로 추출해 lint 0 issues로 교정했다.
- I01/I07/README에 역사적 관측과 최신 qualification 분리, 비원자 상세/bypass 변경·classic 404 미확인, 저장 실패/동시 최초 호출의 명시 재조회 가능성을 기록했다. 다음은 이 기록의 독립 리뷰와 검사/서버 사실 phase 검증, 이후 서버 보호 구조·실효 required target·actor/사람 인수 판정이다.


### 검사·서버 보호 관측 phase 검증

- `596ef45` 보호 사실 원장 hook exit 0(app 192.4초/integration 56.6초). d8debbf..596ef45 별도 읽기 전용 리뷰는 권한·snapshot/부분 관측·정책 drift·불변 receipt와 SourcesConsistent의 제한을 확인했고 새 핵심 결함 없음으로 종료했다.
- 고정 HEAD에서 `bash scripts/verify-go.sh full` exit 0: lint/vet·SQL/exec 우회 실제 차단·검사 범위 fixture·전체 race(app 281.1초/integration 247.4초/planning 99.8초)·build·domain/skillset fuzz·실제 binary smoke 통과. 검증 중 코드/문서를 편집하지 않았다. 이 결과를 이후 작은 변경마다 반복하지 않는다.
- 자기 설계 대조: 공통 Go/SQLite·owner 권한·원문/실행권·고정 정책·증거 저장·유한 복구 경계를 유지한다. 새 보호 관측은 명시 관리 조회이며 매 Slice 검증이나 새 실행 큐가 아니다. 선언 검사/서버 사실을 현재 보호 보장·PRReady·Merge로 승격하지 않는다.
- 다음 수직 단위는 이미 병합된 PR의 실제 commit/tree와 검증 후보 관계를 확인해 기존 I13 정리를 예약하는 경로다. 보호 qualification이나 원격 병합 요청을 완료한 것으로 표시하지 않는다. 원격 merge API는 별도이며, 최신 GitHub의 비동기 접수는 보호 검사/병합 완료가 아니고 stack에서는 다른 PR까지 병합될 수 있음을 후속 쓰기 계약에서 다뤄야 한다. 이번 phase는 실제 원격 변경·유료 모델·운영 DB를 사용하지 않았다.

### P2-MERGE-A: 결과 commit의 실제 tree·부모 관측

- `b100fef`에 앞선 전체 검증·독립 리뷰 결과를 보존했다. 원격 결과를 임의 candidate OID나 PR merged flag로 대체하지 않도록 exact commit object reader를 먼저 추가했다.
- DTO/port/method 부재 컴파일 Red 후 repository identity 앞뒤·exact OID·tree·순서 있는 부모 배열을 읽는 GET-only 경로를 구현했다. 실제 TLS로 merge/단일 부모/root, OID 변경·tree/parents 누락·중복 부모·repository 교체·404를 검증했다. focused race 1.4초/lint 0 issues 통과.
- 3GET/10초·최대 16 부모이며 fetch/ref/원격 쓰기는 없다. PR 병합·서명·후보 품질/정리 권한은 아직 이 관측 단독으로 주장하지 않는다. 다음은 PR 원장의 실제 merged 결과를 검증 후보 관계와 묶고 I13의 로컬 통합 전용 정리 권한을 원격 확인에도 명시적으로 확장하는 시나리오다.


### P2-MERGE-B: 실제 병합 관계 확인과 I13 정리 연결

- `6c49a24` commit reader hook exit 0(provider 0.4초/domain 0.1초). 서비스 경로의 컴파일 Red 후 실제 final 증거·PRLink·결과 commit/tree/부모·후보의 첫 부모 포함 관계·PR 재관측을 연결했다. 움직인 PR base를 과거 통합 base로 오해하지 않으며 최초 merged 관측도 같은 경로를 사용한다.
- 실제 SQL/Efs에서 tree/둘째 부모/후보에 없는 base/PR 변경/증거 소실에 정리 권한이 생기지 않고 당시 사실을 남기는 시나리오를 확인했다. receipt/event 저장 실패는 completed 확인 effect와 재개 trigger까지 rollback한다. Run goal/status/version은 유지하고 replay는 read/write/정리 예산을 늘리지 않는다.
- 기존 I13은 로컬 통합만 인정해 원격 proof가 있어도 branch가 남는 Red를 재현했다. 원격 proof를 별도로 전달하고 bundle·worktree 제거·소유 marker·exact tip/expected-old·자원별 횟수/복구는 기존 경로를 공유했다. 임시 실제 Git에서 로컬 stable에 포함되지 않은 후보 보존→worktree 제거→원격 증명 후 branch 삭제→DB 저장 유실→부재 관측 복구를 확인했다. 시험 precondition인 confirmation ledger와 실제 공개 관측 시나리오는 구분했다.
- blocked 후처리의 재개 상태에 옛 blocker가 남는 Red도 재현했다. 공통 schedule helper가 running으로 바뀔 때 blocker를 지우도록 교정했다. 이미 확정된 관계를 새 명령으로 관측해도 기존 예산을 재발급하지 않는다.
- authenticated HTTP의 최초/기존 PR 확인·worker 거부·strict receipt round-trip을 포함한 영향 integration race 7.3초/workspace race 17.3초 통과. lint의 복잡도는 권한/후보 준비 단위로 분리했고, HTTP helper 교체 뒤 불가능한 nil 검사는 제거했다. 최종 lint/hook와 고정 범위 독립 리뷰를 이어간다. I07/I13/README의 ‘원격 정리 미지원’ 표기를 실제 제한에 맞췄다. 원격 쓰기·보호 baseline·모든 rebase·최초 merged 목표 완료를 주장하지 않는다.


### P2-PROTECTION-E: 최소 서버 보호 구조의 근거별 판정

- `c72fcd7` 원격 병합/정리 hook exit 0(workspace 84.2초/app 223.1초/integration 101.5초). b100fef..c72fcd7 독립 리뷰는 실제 final/tree/부모·부분 실패 보존·정리 소유/복구·원자 trigger에 새 핵심 결함 없음으로 종료했다.
- 새 assessment DTO 부재 컴파일 Red 후 기존 보호 receipt에 순수 Go `baseline-structure-v1` 판정을 연결했다. PR 경유·ref force/deletion 차단·정확한 App의 strict 필수 검사 각각에 witness를 남긴다. supplied 결과와 실제 원본 사실이 다르면 저장을 거부한다. 추가 API 호출·큐·AI 실행은 없다.
- 실제 SQL/Efs에서 classic·ruleset·두 계층 조합, hidden/PR-only bypass·관리자 예외·누락 PR·다른 App·loose 검사·creation 예외·force 허용·정책 drift를 확인했다. off/manual은 not_requested이며 Run goal/권한을 만들지 않는다. 새 receipt replay·원장 무변경과 과거 assessment 없는 기록의 비소급 조회를 검증했다.
- ruleset 단독으로 모든 보장을 확인해도 classic 조회 오류 때문에 막히는 Red를 재현했다. 독립 계층의 source 대조를 분리해 확인된 계층끼리만 보장을 조합하도록 교정했다. classic 실패 사실과 sources_consistent=false는 그대로 남긴다. 미지 추가 규칙은 원문을 유지하고 최소 구조 판정이 전체 인수 충족으로 해석되지 않게 scope를 고정했다.
- 영향 protection race 12.3초, 공개 authenticated HTTP/strict receipt 및 추가 독립 시나리오 race 9.5초·lint 0 issues 통과. 저장 평가의 버전 의미/역사 보존·서버 규칙 결합·현재 인수와의 구분을 I01/I07/안내에 반영했다. 다음은 정상 hook/고정 범위 리뷰와 실효 required 대상의 인수 경로다. 실제 원격 변경·운영 정책 활성화는 수행하지 않았다.


### 원격 확인·정리 연결 및 보호 구조 phase 검증

- `c042ffd` 최소 구조 판정 hook exit 0(integration 30.8초). c72fcd7..c042ffd 독립 리뷰는 witness·독립 계층 결합·정책 drift·버전 평가/역사 보존에 새 핵심 결함 없음으로 종료했다.
- 고정 HEAD `c042ffd`에서 `bash scripts/verify-go.sh full` exit 0. lint/vet·SQL/exec 우회 차단 반례·staged 범위 fixture·전체 race(app 285.6초/integration 267.1초/planning 100.2초/workspace 127.5초)·build·domain/skillset fuzz·실제 binary smoke 통과. 검증 중 편집하지 않았다. 작은 후속 변경에서 이 검증을 그대로 반복하지 않는다.
- 설계 대조: 원격 merged 관측은 완료 Run을 재실행하지 않고 실제 검증 후보와 결과 관계가 확인될 때만 같은 후처리를 재개한다. 구조 판정은 요청된 enforced의 최소 서버 보장을 설명하며 개별 PR 인수/원격 쓰기 권한과 분리한다. 단일 kernel/SQLite, 소유 자원·보존 증거·유한 복구, off/manual 경량 경계는 유지된다.
- 다음은 I10 공통 채널 입구다. 원격 provider의 실효 검사/merge/goal 전체를 완료했다고 표시하지 않고, 이미 구현된 로컬 workflow를 채널에 연결하는 독립 경로부터 진행한다. 최초 채널 단위는 등록 binding에 따른 인증·원문/첨부 보존·중복 메시지의 단일 Run·동일 tx receipt이며 자연어 모델/Telegram 운영은 후속이다. 실제 원격 변경·유료 모델·운영 DB 작업은 수행하지 않았다.


### P5-A: 버전 채널 binding과 단일 Run 접수

- `35668a8`에 앞선 전체 phase 검증을 보존했다. I10의 선행 로컬 실행/공통 API가 준비돼 있어 원격 인수 capability의 미지원 범위를 유지하면서 독립 채널 경계를 시작했다.
- DTO/서비스 부재 컴파일 Red 후 041 binding/inbox 원장을 구현했다. 외부 account/conversation/actor를 등록 project owner에 연결하고 활성화/해제/재지정은 expected revision과 명령 receipt로 관리한다. 기존 Submit tx 본문을 공통 helper로 추출했으며 별도 queue/worker/Run 상태는 추가하지 않았다.
- 실제 SQLite에서 6개 동시 재전송→하나의 Run·접수/채널 event, DB 재오픈 뒤 원문/payload/첨부/reply와 최초 수신 시각 보존을 확인했다. 내용/발신자 변경 conflict·다른 conversation의 같은 ID 분리·외부 사용자 미등록/다른 owner/해제/옛 revision 거부·과거 등록 명령의 비재활성·프로젝트 재지정 뒤 과거 메시지 비재해석을 검증했다. receipt 저장 실패는 common intake/Run까지 rollback한다.
- 공개 DTO 부재 Red 후 operator 전용 set/read binding과 receive-channel-goal을 HTTP/CLI 공통 API로 연결했다. worker·혼합 payload 거부·strict receipt·dispatcher 알림을 확인했다. 초기 접수 영향 race 3.2초, 공개 경로/발신자 충돌 포함 race 3.4초·lint 0 issues 통과. 린트가 지적한 exported comment 형식도 교정했다.
- I01/I10/README에 operator/gateway identity 신뢰 경계, 같은 tx inbox/receipt와 offset 순서, 수신 시각 replay 예외·한도·운영 미지원 범위를 명시했다. 다음은 정상 hook/고정 범위 리뷰와 동일 inbox 경계의 Decision/Cancel·채널 운영 처리다. 실제 Telegram 호출/알림·유료 모델·운영 DB·원격 변경은 수행하지 않았다.


### P5-B: 같은 inbox의 Decision/Cancel 접수와 원자 전이

- `f327757` 채널 신규 접수 hook exit 0(integration 30.9초/sqlite 0.2초/protocol 0.1초). 35668a8..f327757 독립 리뷰는 binding owner/revision·해제/재지정 replay·외부 identity 충돌·공통 Run/receipt tx에 새 핵심 결함 없음으로 종료했다.
- 제어 DTO/서비스 부재 컴파일 Red 후 같은 활성 binding의 Run/Decision ID·현재 version을 검증하는 answer/cancel을 연결했다. 기존 핵심 전이를 공통 tx 함수로 추출했으며 채널 전용 실행/취소 상태를 만들지 않았다. 자유 답변은 같은 Run의 대기 해소, 취소는 기존 stopping/token 폐기/stop intent와 자식 취소를 유지한다.
- 하나의 message가 goal과 control로 각각 실행되는 구조를 막기 위해 042에서 기존 inbox JSON을 보존하며 공통 channel_messages와 kind로 확장했다. Run unique는 여러 명령을 위해 제거하고 external message PK·binding/Run FK는 유지한다. 실제 041 테이블/데이터 상태로 되돌린 임시 DB를 재오픈해 원본 goal receipt의 migration 보존을 확인했다.
- 실제 SQLite에서 늦은 답변 version·같은 version의 다른 Run Decision·다른 프로젝트 제어·goal/control 상호 중복·답변 replay·취소 replay·불필요 Attempt 미발급을 검증했다. control receipt 저장 실패는 질문 답변과 Run/stop 변경을 함께 rollback한다. 테스트에서 질문의 초기 상태를 pending으로 잘못 가정한 부분은 기존 open 원본과 전체 동등성 비교로 교정했다.
- 공개 DTO 부재 Red 후 authenticated HTTP/CLI receive-channel-control과 worker 거부를 연결했다. 영향 channel/기존 Decision/Cancel race 6.4초, 실제 migration race 1.8초, 추가 대상 식별/프로젝트 경계 race 2.2초·lint 0 issues 통과. I01/I10/안내에 현재성과 과거 receipt 구분, schema 확장 이유와 미지원 운영 경계를 반영했다. 다음은 정상 hook/읽기 전용 리뷰와 이벤트 조회·delivery/transport 연결이다.


### P5-C: 실행과 분리한 이벤트 page·SSE·구독 종료

- `de4ece9` 제어 접수 hook exit 0(integration 31.1초). f327757..de4ece9 독립 리뷰는 Run/Decision/project/version·공통 메시지 PK·receipt/state tx·041 이전의 원문 보존에 새 핵심 결함 없음으로 종료했다.
- ReadRunEvents/DTO 부재 Red 후 소유권을 같은 tx에서 확인하는 100개 metadata page를 구현했다. 실제 SQLite 121개 이벤트와 다른 Run의 sequence 공백을 통해 순서·두 page·빈 page cursor·replay·내부 payload 미노출·Run 무변경을 확인했다. worker/혼합 control 거부·조회 시 wake 없음도 검증했다. 기존 raw Events/내부 호출의 의미는 바꾸지 않았다.
- stream 수명 API 부재 Red 후 인증된 GET SSE를 연결했다. 실제 HTTP에서 최초 연결·연결 종료·Last-Event-ID 우선 재연결·이후 DB event 수신·JSON 개행 escape·owner/worker/cursor 오류와 JSON 공통 page를 검증했다. page/1초 polling/15초 heartbeat/5분 수명/5초 write cap이며 별도 큐·무한 버퍼·실행/모델 호출은 없다.
- 실제 daemon의 열린 구독이 shutdown deadline을 소진하는 Red를 재현했다. 먼저 역사 fixture의 누락 plan_revision을 바로잡았고, 이후 발생한 실제 종료 문제는 stopEventStreams를 신규 HTTP 차단 뒤 호출해 교정했다. 기존 command/worker lifetime을 바꾸지 않으며 HTTP join과 singleton/DB 소유권 반환을 유지한다. 해당 시나리오와 기존 종료/미회수 HTTP 보호 race 4.2초 통과.
- API 분기 증가를 lint가 차단해 events 제어 helper와 기존 remote payload 검증을 분리했다. 기준을 완화하지 않았다. 이벤트/공개 control 영향 race integration 4.2초/protocol 1.4초, lint 0 issues, diff check 통과. I10에 실제 cursor·metadata·transport/daemon 수명·delivery와의 경계를 반영했다. 다음은 정상 hook·고정 범위 독립 리뷰와 채널 delivery 원장이다. 전체 검증은 c042ffd phase 근거를 유지하며 이 작은 단위에서 반복하지 않았다.


### P5-D: 질문·회수·취소 전이의 이벤트 공백 교정

- `52e9d48` 이벤트 구독 hook exit 0(app 192.7초/integration 63.7초). de4ece9..52e9d48 고정 범위를 별도 읽기 전용 채팅에 전달했다. 이벤트 transport 이후 실제 알림을 연결하기 전, 질문 저장/실제 대기·회수/일반 취소 전이에 포인터가 빠진 것을 발견했다.
- managed 질문 제출과 회수 보고서 경로의 두 핵심 시나리오를 먼저 작성해 decision.opened 누락 Red, 답변/취소 이벤트 저장 실패가 전이를 막지 못하는 Red를 확인했다. 네 질문 생성 경로를 공통 insertDecision+event로 연결하고 run.waiting/attempt.collected/decision.answered/run.cancel_requested를 기존 tx에 추가했다. 상태 전이·예산·실행권 의미는 바꾸지 않았다.
- 실제 SQL에서 질문/회수/답변/취소 replay에 전이별 event 한 개와 같은 Run·Attempt 하나를 확인했다. 질문 event 실패 뒤 재접수, 회수 event 실패 뒤 Attempt/정산 rollback, 답변·취소 event 실패 뒤 Run/Decision/stop effect rollback을 검증했다. 질문 접수는 회수 완료를 뜻하지 않고 early answer도 기존 Stop/Collect를 우회하지 않는다. 동일 대기 사유의 재시도는 대기 event를 반복하지 않는다.
- 영향 질문/채널/마무리/검증 실패 race 7.0초, 추가 저장 실패 scenario race 2.5초·lint 0 issues·diff check 통과. I10 §11에 포인터의 의미와 아직 확정되지 않은 상태를 구분했다. 다음은 정상 hook/독립 리뷰, delivery 원장/운영 transport다. 과거 event를 소급 생성하거나 발송 성공을 가정하지 않는다.


### P5-E: 발신 원장·단일 claim·불명 결과 보존

- `b1a8466` 전이 이벤트 보강 hook exit 0(integration 32.5초). de4ece9..52e9d48 및 52e9d48..b1a8466 읽기 전용 리뷰 모두 새 핵심 결함 없음으로 종료했다. SSE/daemon 수명, 이벤트/전이 원자성과 early answer 경계 유지가 확인됐다.
- DTO/서비스 부재 Red 후 043 발신 원장을 구현했다. 원래 channel goal의 binding과 실제 Run event만 목적지/출처로 쓰며 immutable notice/content hash를 보존한다. 동시에 6개 prepare는 한 기록, 6개 begin은 한 claim만 발급한다. 별도 Run/worker/작업 budget/wake는 없다.
- 실제 DB 재오픈 뒤 sending을 unknown으로 보존하며 같은 delivery에는 재발송권을 주지 않는다. 동일 claim의 늦은 확실한 외부 receipt만 해소하고 pending/sending/unknown/sent 전 버전을 보존한다. 저장 실패 뒤 pending 또는 sending 유지, claim 위조/이미 확인된 receipt 충돌, binding 해제/다른 프로젝트 재지정 거부와 원래 프로젝트 복원 revision 기록을 검증했다.
- 공개 DTO 부재 Red 후 operator 전용 prepare/read/begin/record/recover/cancel을 HTTP/CLI 공통 관리 API로 연결했다. worker·혼합 payload를 거부하고 notification cancel이 Run cancel이 아님을 검증했다. 채널 출처 없는 Run·다른 Run event·단순 내부 receipt에는 알림을 만들지 않는다. 실제 provider Send를 성공 stub으로 대신하지 않으며 이 단계는 journal API다.
- 영향 race integration 2.5초/sqlite migration 1.8초·lint 0 issues 통과. 추가 취소/잘못된 출처 시나리오를 포함한 focused race 2.9초도 통과했다. I01/I10에 준비 당시 snapshot·전송권 유실·unknown/history·후속 자동 수집/renderer/provider/명시 재승인 범위를 명시했다. 다음은 정상 hook·고정 범위 독립 리뷰와 실제 채널 adapter/유한 delivery driver다.


### P5-F: Telegram identity/단일 발송 어댑터

- `e31fe74` 발신 원장 hook exit 0(integration 32.4초). b1a8466..e31fe74 읽기 전용 리뷰는 source/목적지 고정·단일 claim·unknown/역사·binding 해제 뒤 사실 기록에 새 핵심 결함 없음으로 종료했다.
- Client/생성자 부재 Red 후 Go 표준 HTTP의 bot identity 확인과 sending claim의 단일 Send를 구현했다. live token/외부 API는 호출하지 않았고 endpoint 고정·secret 비노출·10초/64 KiB/redirect 및 body replay 제한을 적용했다. 원장의 frozen notice만 상태 포인터로 렌더링하며 결과 완료와 후처리·stopping을 구분한다.
- 실제 httptest에서 getMe 일치 후 정확한 bot/chat/text/message ID 확인, 사전 미인증/잘못된 계정/사전 취소 거부, 명시 403/429 거절과 timeout/5xx/깨진 응답/크기 초과/외부 목적지 응답/redirect의 unknown 경계를 검증했다. 429 retry_after는 사실로 보존하되 자동 재발송은 없다. 발송 이후 취소를 not_sent로 바꾸지 않는다.
- 오류 envelope에 성공 result가 섞인 반례가 not_sent로 처리되는 추가 Red를 확인하고 성공/오류/result의 일관성을 검사하도록 교정했다. 잘못된 bot 테스트의 Content-Type을 명시해 실제 ID 불일치 분기를 검증했다. lint의 토큰 문자 검증 표현 지적을 교정했으며 adapter race 2.3초·원장 영향 race 2.8초·lint 0 issues 통과.
- I10 §13에 driver/daemon/수신·offset 미연결과 실제 운영 미검증을 명시했다. 다음은 정상 hook·독립 리뷰, kernel claim/관측과 실제 adapter를 잇는 유한 driver다. 같은 raw Send를 재호출해도 안전하다는 보장을 하지 않는다.


### P5-G: 명시 발신 driver·공통 API·관측 수명

- `bfc7639` Telegram 어댑터 hook exit 0(adapter 1.2초/domain 캐시). e31fe74..bfc7639 읽기 전용 리뷰는 실제 sent 사실 대조·unknown/redirect/replay·secret·기록 시점 문구에 새 핵심 결함 없음으로 종료했다.
- channels package/driver 부재 Red 후 커널 read/begin/record와 ChannelSender CheckDelivery/Send를 연결했다. owner/pending/version 및 로컬 preflight→kernel CAS→한 번의 외부 call 순서이며 자동 queue/retry·Run/Attempt 생성은 없다. 실패한 preflight는 전송권을 소비하지 않는다.
- 실제 SQL에서 6개 동시 dispatch 중 한 번 Send, Send 시점에 DB sending/claim 존재, 완료 뒤 재요청 비재발송을 검증했다. 사용자 request 취소 후 unknown 기록은 유한 detach로 유지하지만 daemon lifetime 종료는 따르며, 관측 저장 실패면 성공을 반환하지 않고 sending을 남긴다. 다른 claim의 부적합 Sender 응답은 원래 claim의 unknown으로 격리했다.
- 공개 option 부재 Red 후 선택적 WithChannelDeliveryDispatcher와 admin dispatch-channel-delivery를 연결했다. 미설정은 unsupported, worker 거부, HTTP replay는 conflict이며 외부 call을 반복하지 않는다. API/driver 영향 race integration 3.8초, Telegram preflight/Send race 2.4초·lint 0 issues·diff check 통과.
- I10 §12~14와 안내를 현재 구현에 맞췄다. driver는 port fixture, Telegram HTTP는 실제 httptest 검증이며 live operation 완료가 아니다. 다음은 정상 hook/독립 리뷰 후 선택적 daemon channel 설정·credential 분리·실제 조립, 수신 offset과 자동 알림 coalescing이다.


### P5-H: 선택적 daemon 채널 조립·자격 증명 경계

- `ff94fe0` 발신 driver hook exit 0(integration 32.6초). bfc7639..ff94fe0 읽기 전용 리뷰는 단일 claim/Send, 요청 취소와 daemon lifetime, 저장 실패와 기본 미설정·권한 경계에 새 핵심 결함 없음으로 종료했다.
- ChannelProviderConfig/조립 API 부재 Red 후 선택적 Telegram 설정을 연결했다. 설정 생략은 생성/네트워크 호출이 없고, 환경변수 이름/실제 값 alias로 operator·PR·worker·check에 채널 토큰을 공유하는 경우 시작을 거부한다. 봇 identity를 유한 시간 확인한 후에만 공통 API dispatcher에 주입한다.
- 실제 daemon 조립 fixture에서 HTTP dispatch가 기존 커널까지 도달하고 worker probe에 채널 secret이 전달되지 않는 것을 검증했다. identity 실패와 이후 worker probe 실패 모두 provider/singleton을 해제하며 정상 종료도 같은 소유 수명을 따른다. adapter HTTP 검증과 driver SQLite 시나리오는 이전 근거를 재사용했다.
- 시작 함수가 cyclop 31로 차단된 것을 수용해 HTTP/MCP 조립을 별도 함수로 분리했다. 기준을 낮추거나 lint를 제외하지 않았다. 집중 race app 2.5초·lint 0 issues 통과. 테스트 provider fixture와 실제 Telegram 운영을 구분한다.
- I10 §15/CLI 안내를 보강했다. 자동 poll/offset·발신 coalescing은 아직 미연결이며 다음은 durable 수신과 공통 명령 분류다. 실제 운영 token/외부 API는 호출하지 않았다.


### P5-I: 제한된 Telegram 수신·원문/미지원 보존

- `1817d80` 선택적 daemon 조립 hook exit 0(app 177.6초). ff94fe0..1817d80 독립 리뷰는 설정/secret alias·identity 선확인·자원 수명에 새 핵심 결함 없음으로 종료했다.
- Receive/DTO 부재 Red 후 한 번의 getUpdates를 구현했다. 공급받은 offset 외의 값을 자동 선택하지 않으며 20개·25초 poll·35초 context·64 KiB 응답 상한, 확인된 bot, ordered sequence와 전체 batch 검증을 적용했다. 실제 임시 HTTP에서 replay가 같은 source hash를 유지하고 adapter가 cursor를 앞당기지 않는 것을 확인했다.
- 원문·대화방/실제 actor·reply를 보존하고 익명 관리자/bot/business·topic·수정 update·미지원 첨부는 실행 envelope 대신 사유와 원문을 반환한다. 본문+첨부 조합이 본문만 접수되는 추가 Red를 확인해 복합 content도 거부하도록 교정했다. 첨부 ID를 내용 hash로 가장하지 않는다.
- domain race 1.2초·Telegram 실제 HTTP race 2.4초·lint 0 issues·diff check 통과. 해석 실패를 안전한 거절 자료로 분류하는 함수를 분리해 nilerr 규범도 유지했다. I10 §16에 offset의 실제 확인 효과, 장기 idle/random ID, 수신 loop/영속 receipt 미연결을 명시했다.
- 다음은 원문 batch의 영속화·접수/거절 receipt와 cursor의 일치, 단일 polling 소유권·실패 backoff다. 외부 운영 API/메시지/DB는 사용하지 않았다.


### P5-J: 실제 접수에 근거한 수신 receipt·cursor

- `d594991` 수신 adapter hook exit 0(Telegram 1.2초/domain 0.1초). 1817d80..d594991 독립 리뷰는 source/identity·미지원 입력·batch/offset 경계에 새 핵심 결함 없음으로 종료했다.
- 서비스/DTO 부재 Red 후 044 수신 receipt/cursor를 구현했다. accepted는 기존 공통 goal/control receipt의 같은 원문에만 연결되며 새 Run·제어·event를 생성하지 않는다. 접수 후 binding 해제나 재시작에서도 이미 일어난 사실만 복구한다. source 변조·외부 owner를 거부하고 최초 receipt 실패는 cursor 생성도 rollback한다.
- 실제 SQLite에서 일부 receipt 미저장 시 cursor 유지, 6개 동시 CAS 중 하나, cursor 저장 실패 뒤 재시도, 첫 수신 시각/receipt 보존, actual control과 원문 대조, 7일 idle의 낮아진 update ID 재조회/확정을 검증했다. 첫 receipt 이후 version이 달라지므로 driver는 처리 후 cursor를 재조회하되 실제 poll offset과 대조하도록 계약을 명시했다.
- 초기 replay 테스트는 반환 receipt와 테스트 입력이 같은 Envelope pointer를 공유한 채 fixture를 변경해 비교에 실패했다. replay 입력을 복사해 저장된 첫 receipt와 정확히 비교하도록 고쳤다. 구현 상태를 성공으로 가장하는 변경은 없었다.
- 집중 race integration 2.5초·실제 041→042 migration race 1.7초 통과. 린트는 exported comment 표현을 교정했다. I01/I10에 caller의 전체 batch 보존 책임과 public/worker 미노출, 미지원 명령/등록 거절 후속 경계를 기록했다. 다음은 정상 hook·독립 리뷰 후 공통 명령 gateway와 실제 polling 소유 수명이다.


### P5 기반 주요 단계: 전체 검증·설계 대조

- 고정 HEAD `27a939c`, `bash scripts/verify-go.sh full` exit 0. 검사 동안 파일 변경 없음. 스킬 23개, lint/vet, SQL/직접 exec의 실제 금지 반례, staged 범위/rename fixture, 전체 race, build, domain/skillset fuzz, 실제 바이너리 guide/read preview smoke 통과. 기존 humanizer 길이 권고만 남고 신규 오류 없음.
- 주요 race: app 289.9초, integration 287.5초, planning 100.4초, workspace 126.9초, checkrunner 81.9초, git 77.8초, sqlite 9.1초, Telegram 2.3초. 매 Slice 전체 검사를 반복하지 않았고 `c042ffd` 이후 누적 공통 계약/채널 기반을 이번 경계에서 한 번 검사했다.
- d594991..27a939c 독립 리뷰도 실제 intake/control 사실·receipt/cursor 원자성·batch/CAS·owner·binding 해제 뒤 복구·장기 idle 처리에 새 핵심 결함 없음으로 종료했다. 리뷰 채팅 cursor `f875f2ee-b9df-4fd7-9c69-f5d0f050bb84:145`까지 반영했다.

| 설계 의도 | 구현 대조 | 남은 경계 |
|---|---|---|
| 같은 Run/공통 접수 | channel goal/control이 공통 커널 tx와 원문/외부 메시지 receipt를 사용 | 자연어 typed proposal과 분류 비용 관리 |
| 별도 실행 큐 금지 | channels는 read/begin/record 포트만 사용; SQL·worker 발급·workflow 완료 권한 없음 | 자동 수신/발신 스캔도 이 경계를 유지 |
| 실패를 성공으로 숨기지 않음 | 원장/증거 저장 오류는 rollback 또는 sending 유지; receipt 누락은 offset 유지 | 일반 text의 미등록·해석 불가 사유를 검증 가능한 거절로 기록 |
| 재시작/불명 효과 | CAS claim 뒤 Send 한 번; unknown 비재발급, 수신 receipt/cursor 재오픈 | 외부 provider exactly-once나 서버 보존 기간 밖 복구 보장 없음 |
| 취소와 후처리 구분 | stopping/terminal/finalization 이벤트를 해당 상태 tx에 기록하고 상태 포인터로 구분 | 질문 본문·다음 행동을 포함한 실제 채널 UI |
| 경량성과 공급자 경계 | Go HTTP adapter와 결정론적 렌더링; 채널 metadata에 AI/Golden 반복 없음 | 유료 AI·live Telegram·운영 DB 검증은 미수행 |

전체 제품 구현 완료가 아니다. 초기 pr_ready/merged goal·실효 보호 인수/실제 merge 쓰기·유한 재승인, P4 실제 replay/발행, 채널 자동 수신/명령/알림 및 Go validator 대체는 진행 기록의 후속 범위를 유지한다. full을 통과한 고정 기반 위에서 다음 단위는 다시 집중 검사부터 수행한다.


### P5-K: 명시 명령 분류·거절과 공통 접수의 일치

- `ad008de`에 고정 HEAD 27a939c의 전체 검증/설계 대조를 기록했다. 새 단위는 전체 재검증 없이 집중 검사로 시작했다.
- parser/거절 API 부재 Red 후 ask/cancel/answer의 순수 명시 grammar와 현재 binding·grammar 기반 거절을 구현했다. 무대상 추정·자동 승인·미분류 자연어의 실행은 없고 자유 답변의 내부 whitespace를 보존한다. 실제 core receipt가 있으면 그 사실을 우선하며 저장 오류를 거절 성공으로 감추지 않는다.
- 추가 반례에서 거절 후 binding 등록을 하고 공통 SubmitChannelGoal을 직접 호출하면 오래된 외부 메시지가 접수되는 Red를 확인했다. 045 source key와 공통 goal/control tx의 확인으로 교정했다. 거절 재전송은 처음 receipt를 유지하며 새 외부 메시지만 새 접수가 가능하다. 앞단 기억에만 의존하던 구멍을 공통 권한 경계에서 닫았다.
- 실제 SQLite에서 미등록/미지원/잘못된 인자 거절과 Run 비생성, 알려진 정상 명령을 거절로 버리지 않음, 기존 접수 우선, 저장 실패와 cursor 불변, goal/control 직접 우회 거부를 검증했다. 영향 race domain 1.3초·integration 4.3초·기존 channel migration 1.7초·lint 0 issues·diff check 통과.
- I10 §17~18/I01을 교정했다. parser는 제안 값이고 실제 자동 명령 실행/AI 분류·polling·사용자 거절 안내는 아직 미연결이다. 다음은 고정 범위 독립 리뷰와 공통 접수 포트를 쓰는 gateway 수직 연결이다.


### P5-L: 공통 접수 포트 기반 단일 수신 driver

- `6b78956` 거절/grammar hook exit 0(integration 32.7초). ad008de..6b78956 독립 리뷰는 실제 접수 우선·거절 사유·공통 goal/control 우회 차단에 새 핵심 결함 없음으로 종료했다.
- ReceptionDriver/포트 부재 Red 후 한 batch의 read cursor→bounded Receive→전체 형식 검사→기존 receipt 복구/공통 ask·cancel·answer→전체 receipt 확인/CAS를 연결했다. 원문과 동일 Run을 유지하며 별도 worker/작업 큐가 없다. 메모리 guard는 중복 네트워크 poll만 막고 실행/전진 권한은 SQLite에 둔다.
- 실제 DB에서 core 접수 성공 직후 transport receipt 저장 실패를 주입하고, 재오픈 뒤 동일 Run/원문을 복구한 다음 전체 batch offset만 전진하는 것을 검증했다. stale 취소는 실제 version으로 판정한 거절, 다음 정확한 취소는 stopping, 잘못된 질문은 대상 없음, 정확한 자유 답변은 같은 Run 활성화와 기존 Attempt 한 개를 유지한다.
- 대상 거절 사유는 kernel의 현재 owner/project/Run/version/Decision/계획·Attempt로 확인하며 일반 읽기 오류를 영속 거절로 바꾸지 않는다. 알려진 정상 요청에 대한 거절 금지 계약을 유지한다. 동시 Poll 거부/foreign·잘못된 batch의 부분 저장 금지도 확인했다.
- 집중 race integration 3.3초, 추가 답변 경로 2.0초, lint 0 issues·diff check 통과. I10 §18~19를 실제 driver와 후속 운영 범위로 교정했다. 다음은 정상 hook/독립 리뷰 후 optional daemon 수신 설정·유한 backoff·polling 종료/join, 자동 결과 알림이다.


### P5-M: 수신 loop의 유한 재시도·중단·취소

- `915a5ec` 수신 driver hook exit 0(integration 33.0초). 6b78956..915a5ec 독립 리뷰는 전체 batch/offset·기존 사실 우선·공통 접수·부분 실패 복구에 새 핵심 결함 없음으로 종료했다.
- loop/오류 정책 DTO 부재 Red 후 전체 Poll 성공만 연속 실패를 초기화하고, 일반 실패 1/2초 backoff·3회 중단·성공 뒤 250ms 간격을 구현했다. 인증/외부 consumer 충돌/잘못된 요청은 즉시 중단하며 기존 Run은 취소하지 않는다.
- 실제 Telegram HTTP에서 401/409/429/500의 안전한 정책만 추출하고, rate limit의 지시가 기본 backoff보다 길면 존중하며 30초 초과는 자동 수신을 멈춘다. description/token/원문 비노출과 caller 취소 보존을 확인했다. write delivery 재시도와는 완전히 별개다.
- 주입한 대기 함수로 성공 이후만 실패 횟수 초기화·정확한 1/2초·rate limit·유한 호출 수를 관찰하고 실제 timer backoff 중 취소도 확인했다. channels race 1.4초·Telegram race 2.4초·lint 0 issues·diff check 통과. I10 §20에 메모리 네트워크 한도와 영속 Run/receipt 권한을 구분했다.
- 다음: 정상 hook/독립 리뷰 후 선택적 daemon 수신 설정·수신 상태/재개 시각·종료 join을 연결한다. 반복기는 아직 운영에 자동 활성화하지 않았다.


### P5-N: 선택적 daemon 수신·중단 관측·종료 join

- `ee492e3` 유한 수신 반복 hook exit 0(Telegram 1.2초/channels/domain 0.1초). 915a5ec..ee492e3 독립 리뷰는 유한 backoff·429 지시·취소·Run/발신 권한 분리에 새 핵심 결함 없음으로 종료했다.
- receive_enabled/receptionJoined 부재 Red 후 명시 설정에만 수신 driver를 조립했다. 검증된 bot과 같은 common service/dispatcher를 사용하며 시작 준비 후 한 goroutine을 운영한다. 기본 false에서는 polling하지 않는다. 수신 중단은 사유/대기 시간의 안전한 로그를 남기고 HTTP/기존 Run은 유지한다.
- 실제 daemon에서 첫 update의 영속 receipt 후 다음 offset 사용, 기본 비활성, 수신 중단 뒤 HTTP 응답, 요청 취소와 receiver/provider/singleton 정리를 검증했다. 취소를 무시하는 receiver는 유한 drain 실패를 반환하고 provider/DB/OS lock을 유지하다 실제 join 후에만 해제했다.
- 셀프 검토에서 선택적 receiver join이 기존 Run/HTTP drain 예산을 먼저 소비하지 않도록 순서를 조정했다. 집중 race app 5.6초, 순서 조정 후 수신/SSE 영향 race 4.4초·lint 0 issues·diff check 통과. mock endpoint를 운영 옵션으로 열거나 live token을 쓰지 않았다.
- I10 §15~21/CLI 안내를 현재 구조에 맞췄다. 중단 재개는 현재 daemon 재시작이며 로그의 retry_after를 따라야 한다. 영속 rate-limit 재개 scheduler/상태 UI·자연어 분류·자동 알림/거절 안내가 완료됐다는 보장은 하지 않는다. 다음은 고정 범위 독립 리뷰와 자동 이벤트 알림의 결정론적 집계/중복 제한이다.


### P5-O 상태 알림 집계와 의미 중복 억제

- 테스트 선작성 Red: MaterializeChannelNotifications/DTO 부재. Green: 실제 SQLite race 2.640s, 같은 페이지의 반복 wait→한 pending, 이전 pending만 취소, unknown 이후 같은 상태/version 증가 비재전송, 새 stopping 알림과 기존 unknown claim 보존.
- cursor 저장 실패의 새 delivery/head 전체 rollback, 6개 동시 집계 한 건, DB 재오픈 후 비재생, 미연결/해제된 경로 skip과 재활성화 뒤 새 이벤트만 전달을 검증했다. 전체 lint 0 issues.
- 046 cursor/head는 기존 발신 원장을 참조하며 새 Run 실행 큐/AI 호출은 없다. owner/account/실제 origin/현재 binding 확인을 tx 안에서 수행한다. 공개 API/자동 전송은 아직 연결하지 않는다.
- 설계 대조: 작은 상태 변화마다 메시지/토큰을 소비하지 않는다. 오류와 전송 불명은 숨기거나 재발급하지 않는다. 질문 본문과 미답변 Decision을 유지하는 UI는 후속 단위이며 현재 상태 포인터만으로 질문 기능 완료를 주장하지 않는다.
- 독립 리뷰 ee492e3..384b0b6: 새 핵심 결함 없음. receiver join 전 singleton/DB 유지와 기본 비활성 계약을 확인했다.
- 다음: 영속 pending 조회→기존 DeliveryDriver→유한 알림 반복/선택적 daemon 설정. 이후 질문/거절 안내·자연어 typed proposal 및 남은 원격/P4 capability.


### P5-P 영속 pending 수거와 발신 반복

- 선작성 Red: NewNotificationDriver 부재. 추가 Red: 운영 backoff/발신 identity 전달 타입 부재. Green: 실제 SQLite/race 4.302s에서 DB 재오픈 뒤 pending 발견→기존 claim 선저장→한 번 send, 다음 Tick 비재전송, 비활성 binding의 pending 취소/외부 호출 없음.
- unknown/receipt 저장 실패/429 모두 첫 발신 뒤 loop 중단. 명시 재시작도 issued/unknown/failed claim을 재발급하지 않는다. safe code·delivery ID·retry_after_seconds를 보존한다. 정상 간격 1초, Tick당 최대 한 send/100 metadata/10 pending 수거로 제한한다.
- 설계 대조: 메모리 Prepared 큐 대신 기존 DB head/발신 원장이 재시작 복구의 원본이다. disabled pending은 수거 시 취소하되 Begin에서도 현재 binding을 다시 검증한다. 원장 밖 성공 stub/새 Run worker/전체 골든셋 호출은 없다.
- 독립 리뷰 384b0b6..0cff917: 새 핵심 결함 없음. 후속 질문 UI/자동 발신 조립 경계를 확인했다.
- 다음: 기본 비활성 notify_enabled 설정·daemon 수명/join·안전한 중단 로그. 질문/거절 안내와 자연어 분류는 계속 미완료다.


### P5-Q 선택적 daemon 자동 상태 알림

- 선작성 Red: NotifyEnabled/notificationsJoined 부재. Green: 실제 daemon/SQLite/HTTP의 자동 알림 기본 비활성, 한 번 발신, 429에서 loop만 중단/HTTP 지속, safe delivery ID/code/retry_after 로그, 정상 종료를 확인했다. 로그 assertion의 text 형식 가정을 실제 JSON 형식으로 교정했다.
- 취소를 무시하는 sender 반례에서 100ms drain 후 종료 오류·provider/DB/singleton 유지, 실제 join 뒤 close/lock 재획득을 확인했다. 수신 시나리오 영향 포함 race 6.079s. app lint 0 issues.
- 설계 대조: notify_enabled와 receive_enabled는 독립적 기본 false. Run/HTTP drain을 먼저 하고 두 채널 goroutine의 join 전에는 공용 자원을 해제하지 않는다. 기존 Run 상태/실행큐에는 변화가 없다.
- 독립 리뷰 0cff917..4162de9: 새 핵심 결함 없음. durable pending/한 번 dispatch/오류 중단·안전한 실패 정보 계약을 확인했다.
- 다음: 현재 Decision을 일반 상태 이벤트가 가리지 않는 질문 전달, 명시 거절 안내·자연어 typed proposal. live provider/유료 모델 인수는 미실시.


### P5-R 현재 질문 preview와 자유 답변 안내

- 선작성 Red: Question/Preview DTO 부재. Telegram UI 추가 Red에서 실제 HTTP 요청에 본문·선택지·영향·답변 target이 없음을 확인했다. Green: domain+SQL race 1.363s/6.638s, Telegram actual httptest race 2.368s, 전체 lint 0 issues.
- 실제 channel Run의 claim→질문 제출→stop/collect→run.waiting 뒤에도 현재 질문을 유지한다. 안내된 version/Decision으로 자유 답변하면 같은 Run이 active로 돌아가고 새로운 Attempt를 채널이 직접 만들지 않는다. answered 이벤트가 새 상태를 만들고 이전 pending 질문은 취소한다.
- 설계 교정: 일반 이벤트로 coalesce하면서 질문이 가려질 수 있으므로 current plan/Attempt/batch의 open Decision을 별도 조회한다. actionable 질문의 version은 답변 권한의 전제라 StateHash에서 제외하지 않는다. 일반 상태는 기존 version churn 억제를 유지한다.
- preview는 rune/선택지 수로 제한하고 축약 여부를 드러낸다. 원본 Decision/답변/새 실행권은 변경하지 않는다. event payload/로그/전체 원문 답변을 발신하지 않는다. 기존 필드 없는 delivery hash/읽기 계약을 유지한다.
- 독립 리뷰 4162de9..0a46130: 새 핵심 결함 없음. notify 기본 비활성·독립 수명·join 전 공용 자원 보존을 확인했다.
- 다음: 명시 거절 안내 및 제한된 자연어 typed proposal, 현재 운영 중단/재개 조회. 전체 P5/live 인수는 아직 완료 전이다.


### P5-S 실제 거절 수신에 연결된 발신 원장

- 테스트 선작성 Red: ChannelReply/API 부재. Green: 실제 SQLite/race 4.704s에서 Run 비생성·source/receipt 연결, owner 거부, 6개 동시 Begin 한 권한, unknown→재오픈→재발급 거부→late sent/unknown 이력 보존을 확인했다.
- reply insert 실패 시 receipt/최초 cursor도 rollback하며 기존 reception driver의 offset 계약을 유지한다. binding 해제 뒤 발신권 거부, 최초 unregistered 거절은 이후 등록/replay에도 reply 비생성을 검증했다. 기존 rejection/reception 영향 검사 포함.
- 설계 대조: Run 없는 거절에 가짜 Run을 만들거나 기존 Run/event FK를 완화하지 않는다. 047 outbound reply 원장으로 실제 수신 source를 참조하며 공통 dispatch 상태/관측 validation을 재사용한다. 성공 stub·즉시 네트워크 발신은 없다.
- 독립 리뷰 0a46130..0e45afc: 새 핵심 결함 없음. current Decision/질문 version/기존 hash·unknown 유지와 preview-only 원본 보존을 확인했다.
- 다음: 제한된 refusal renderer/기존 Telegram 한 번의 HTTP send 재사용, 영속 pending 수거와 동일 notify loop의 총 발신 한도/join 연결.


### P5-T 거절 안내의 실제 발신과 공용 notify loop

- 선작성 Red: CheckReply/SendReply/ReplyDriver 부재, WithReplyNotifications/수거 부재. 실제 daemon Red에서도 수신 거절이 저장되지만 sender에 도달하지 않음을 확인했다. Green: adapter/integration race 2.582s/4.658s, 합산한도·disable 수거·기존발신영향 race 4.785s, daemon 수신→거절→reply·기존 알림/수신/join 영향 race 7.311s. 전체 lint 0 issues(테스트 조건의 De Morgan 규칙도 교정).
- Telegram sendPlain으로 기존 계정/endpoint/단일 HTTP/결과 bot·chat·text 확인을 재사용한다. 사유별 고정 설명과 명령 형식만 보내고 입력 원문/잘못된 target/내부 hash를 반사하지 않는다. 실제 httptest sent/429/unknown/foreign account 검증.
- 거절과 Run 상태 알림은 동일 NotificationDriver/notify_enabled/1초 간격·합계 최대한send/Tick·첫오류중단·join/quarantine을 공유한다. 별도 goroutine/실행큐/AI 비용은 없다. 6개 동시 dispatch 중 하나만 send, 결과 기록 실패도 재발급 없음.
- 독립 리뷰 0e45afc..b58a492: 새 핵심 결함 없음. reply/receipt/cursor 원자 저장과 source·binding·claim·unknown 보존을 확인했다.
- 다음: 이 고정 커밋의 독립 리뷰와 한 차례 phase 전체 검증. 이후 자연어 typed proposal·운영 중단/재개 조회 및 미지원 원격/P4 capability. 전체 구현 완료가 아니다.


### P5 명시 채널 연결 묶음의 전체 검증과 설계 대조

고정 기준 `ed41602`에서 `bash scripts/verify-go.sh full` exit 0. 실행 중 코드/문서를 수정하지 않았다. 이전 전체 기준 `27a939c` 이후 수신 loop·daemon 조립·알림 projection·현재 질문·거절 발신까지 공통 저장/수명 변경이 누적돼 한 번 전체 검증했다. 이후 작은 단위에서 이 검증을 반복하지 않는다.

| 근거 | 결과 |
|---|---|
| 23개 스킬/frontmatter·링크 | 통과. 기존 humanizer 길이 advisory만 유지 |
| lint/vet·SQL/직접 exec 우회 반례·실제 hook scope fixture | 통과, 기준 완화/훅 우회 없음 |
| 전체 race | app 296.505s, integration 291.569s, planning 95.193s, workspace 126.999s, checkrunner 80.161s, git 74.833s, sqlite 8.959s, telegram 2.341s 등 전체 통과 |
| build·fuzz | 통과. domain/skillset 각각 2초 fuzz 완료 |
| 실제 binary smoke | guide/read preview 경계 통과; managed daemon은 app 시나리오의 별도 근거 |
| 독립 리뷰 b58a492..ed41602 | 새 핵심 결함 없음. 읽기 전용 정적 리뷰; 테스트 재실행 없음 |

설계 대조: 외부 메시지는 같은 공통 접수·제어와 영속 receipt를 사용한다. 채널 반복기는 Run/Attempt 실행권을 만들지 않고 SQLite 커널·단일 daemon 소유권을 유지한다. 원문/메시지 identity를 보존하고 질문 답변은 같은 Run으로 돌아간다. 일반 상태 집계는 중복을 줄이며 질문의 답변 version만 필요한 예외로 유지한다. 거절은 가짜 Run 없이 실제 수신을 참조한다. 모든 발신은 저장된 단일 claim 이후 한 번 호출하고 결과 불명/저장 실패에 재발급하지 않는다. Run 결과와 후처리 상태를 분리 표시하며 미join goroutine이 있으면 provider/DB/OS lock을 먼저 해제하지 않는다. 채널 기능이 모델 호출/골든셋 반복/새 worker 큐를 추가하지 않았다.

남은 경계: 자연어 typed proposal/앞단 추론 비용·운영 중단 및 재개 조회·전체 질문 탐색 UI·live 채널 인수는 미완료다. 특히 reply의 내부 조회/관측은 존재하지만 운영 CLI/HTTP 경로는 다음 단위로 노출해야 한다. 공통 검증 통과를 전체 P5 또는 전체 V2.4 제품 완료로 해석하지 않는다. 원격 보호/최초 PR-ready·merged/실제 merge 승인, P4 실제 replay·승인 발행 등 기존 잔여 범위도 유지한다.


### P5-U 거절 발신 운영 API

- 테스트 선작성 Red: ChannelReplyRequest/관리 dispatcher option 부재. Green: 실제 인증 HTTP/SQLite에서 pending 조회→명시 dispatch unknown→재발송/취소/중복 recover 거부, 별도 sending의 unknown/interrupted 복구, pending 취소/이력과 Run 불변을 확인했다.
- worker/다른 owner, 조회·변경 필드 혼합, 다중 admin payload, 미구성 dispatcher 성공 위장도 거부한다. API는 reply 생성/Begin/임의 관측 제출을 노출하지 않는다.
- focused race: 기존 delivery API 영향 포함 integration 2.318s, 추가 혼합/미구성 및 실제 daemon composition app 3.056s/integration 2.036s. lint 0 issues. 전체 검증은 고정 ed41602의 근거를 재사용하고 반복하지 않았다.
- 설계 대조: recover는 sending을 unknown으로 보존하고 같은 claim을 유지한다. pending으로 돌아가는 경로가 없으며 답변/Run/예산/실행 wake에 영향을 주지 않는다. notify_enabled=false여도 명시 operator 발신은 설정된 provider에서만 가능하다.
- 다음: 발신/수신 loop의 운영 상태와 유한 재개 경계, 제한된 자연어 typed proposal. 원격·P4 등 전체 잔여 범위도 유지한다.

### P2-CHECK-M: 실제 검사 대상과 commit status

- P5-U `8f2d416..50a6d2f` 독립 리뷰: 새 핵심 결함 없음. 정적 읽기 전용 리뷰이며 테스트를 재실행하지 않았다. 추가 채널 UI보다 원격 인수의 미구현 경계를 먼저 연결한다.
- 테스트 선작성 Red: CommitSignals/PRCheckTarget port·adapter 부재. 실제 TLS HTTP Green: 101개 status의 페이지 수집과 동명 실패 보존, 명시 빈 target, test-merge check/status에 따른 대상 선택, 불명·부분·조회 중 변경의 HEAD 우회 거부. 대소문자 alias 중복도 Red 재현 후 거부했다.
- 집중 race github 1.546s. 이 단위는 명시 read port이며 Run/goal/version/예산·원격 쓰기·폴링 큐를 추가하지 않았다. 기존 head coverage를 서버 전체 인수 성공으로 바꾸지 않는다.
- 설계 대조: 서버가 보는 대상과 acceptance 게시 대상의 차이를 I07에 명시했다. exact head 성공만으로 머지 OID 검사·동명 status를 충족했다고 할 수 없다. 미래 kernel receipt와 실제 인수 평가에 사용할 사실을 확보한 단계이며 현재 PR-ready/merged 지원은 아니다.
- 다음: 실효 검사 집합과 이 관측의 커널 receipt 연결. 공통 qualification·원격 쓰기/유한 재승인·P4 Replay·자연어 등 잔여 범위는 계속 미완료다.

### P2-PROTECTION-F: 적용된 필수 status-check 목록

- `50a6d2f..4abea00` 독립 리뷰에서 새 핵심 결함 없음. target 선택을 성공이나 실행권으로 승격하지 않는 경계 확인. 읽기 전용 정적 리뷰이며 테스트 재실행 없음.
- 테스트 선작성 Red 후 실제 SQLite의 observe-protection receipt에 versioned `required_checks`를 연결했다. classic+ruleset의 선언 밖/legacy/any-App/bypass 포함 요구를 보존하고 tampered complete 저장·역사 기록 재해석·Run/remote 변화가 없음을 확인했다.
- 필수 목록/계층 미확인·미해석 parameter·정책/출처 변경은 incomplete다. 명시 null classic 체크와 필드 누락은 실제 HTTP adapter에서 구분했다. 다른 rule 종류는 원문/출처를 남기며 목록 complete로 그 규칙 충족을 주장하지 않는다. off/manual 경량 경로는 not_requested다.
- 집중 race: protection/inventory와 이전 구조 판정 integration 19.832s, 실제 HTTP github 1.531s; 경량 경로 보강 integration 2.016s. lint 0 issues. 전체 검증은 반복하지 않는다.
- 설계 교정: 최소 구조 보장과 전체 required_status_checks 목록의 완전성은 서로 다른 판정이다. 독립 ruleset이 최소 보장을 제공해도 미확인 classic 계층의 추가 요구를 없다고 가정하지 않는다. 이 한계를 I07·사용 안내에 명시했다.
- 다음: PR check target와 목록을 현재 후보 검사 관측/인수 receipt에 결합한다. 다른 규칙·현재 actor/사람 승인·실제 머지 쓰기까지 지원한 것으로 보고하지 않는다.

### P2-CHECK-N: 서버 검사 관측의 공통 원장·공개 경로

- `4abea00..85e51d0` 독립 리뷰에서 새 핵심 결함 없음. 과거 nil/미확인을 부재로 만들지 않고 inventory complete를 모든 규칙 충족으로 해석하지 않는 경계 확인.
- 테스트 선작성 Red 후 기존 체크 receipt에 server-status-checks-v1 관측을 연결했다. 실제 SQLite에서 선언 밖 검사, 동명 status 실패, 전후 target 변경, test-merge에 HEAD acceptance 재사용 거부, 출처 미지원/계층 미확인, replay·scope 충돌·tampered receipt·저장 rollback·Run 불변을 확인했다.
- 공개 API Red→Green: 명시 observe_server_checks와 기존 check_observation을 인증 HTTP에 연결하고 worker/mixed payload를 거부했다. 기존 observe_checks는 추가 target 조회를 하지 않는다. daemon의 선택적 PR provider에 같은 capability를 조립했다.
- 집중 race integration 6.921s, protocol 전체 13.123s, lint 0 issues. 전체 검증을 반복하지 않고 공통 저장/프로토콜의 영향 경로를 검사했다.
- 설계 결함 교정: kernel 60초 수집보다 HTTP 10초 header/30초 write 한도가 짧았다. 실제 지연 HTTP Red(10초 중단)를 재현하고 해당 action에만 유한 70초 response/client/header를 적용했다. 호출자 취소·일반 action 한도·redirect/credential 경계는 유지한다.
- 이 관측의 성공은 status-check 범위다. other_rules·현재 actor·사람 merge 승인·실제 병합 쓰기와 최초 PR-ready/merged goal은 아직 후속이다. 다음 qualification에서 이 경계를 우회하거나 이전 receipt를 현재 권한으로 쓰지 않는다.

### P2-CHECK-O: 선택 target의 합집합 평가와 리뷰 교정

- 셀프 리뷰의 HEAD 이중 조건과 독립 리뷰 `85e51d0..9e09da1`의 정책 전용 check/status 누락 지적을 수용했다. 정책 acceptance는 성공, 동명 status는 실패, 서버는 다른 security만 요구할 때 v1이 성공을 반환하는 Red를 실제 SQLite 경로로 재현했다. 동일 check를 3회 중복 수집하던 반례도 2개의 고유 요구만 조회하도록 교정했다.
- 새 server-status-checks-v2는 선택 OID에서 정책+서버 요구를 합치고 모든 항목에 동일 source/Actions/status/acceptance 제한을 적용한다. 별도 HEAD 성공 조건·중복 관측을 제거했다. policy-only 누락과 실패 status는 PASS가 되지 않는다.
- 기존 policy_head_checks는 유지한다. v1 receipt는 원래 형식/평가로 읽히는 저장 시나리오를 추가했고 새 v2나 현재 인수 근거로 소급 승격하지 않는다. 원격 쓰기/Run/예산에 영향을 추가하지 않았다.
- 집중 race 기존/새 coverage 시나리오 integration 6.619s. 앞 단계 고정 커밋 9e09da1의 hook은 app196.625s/integration69.419s/protocol11.216s 통과했으며 이번 순수 커널 교정으로 무관한 전체 검증을 반복하지 않는다.

### 반복 비용 추가 점검

- `9e09da1..237150c` 독립 리뷰 완료: 정책+서버 합집합, 선택 OID, 정책 전용 status 실패 차단과 v1 역사 조회를 확인했고 새 핵심 결함 없음. 읽기 전용이며 테스트 재실행 없음. 리뷰 채팅 `01a250f8-6514-7733-8247-ce46ae2331d9`, cursor `f875f2ee-b9df-4fd7-9c69-f5d0f050bb84:160`.
- 사용자 요청으로 [반복 작업 회고](archive/harness/v2.4/HARNESS_IMPLEMENTATION_RETROSPECTIVE_2026_12_09.md#4-재작업-원인과-책임)에 원격 판정 재작업·큰 패키지 훅·리뷰 세분화·기능 왕복·기록 재독 비용을 정리했다. 전체 시간/토큰 비율은 계측 근거가 없어 주장하지 않았다. 문서만 변경하므로 코드 검증은 반복하지 않는다.
- 다음 구현은 선택 target의 승인 acceptance 게시와 같은 target 검사 연결을 한 시나리오 묶음으로 진행한다. 작은 커밋은 유지하되 독립 리뷰는 기능 묶음/중요 계약 경계에서 수행한다. 기존 필수 훅은 유지한다.


### C1 — 사용자 교정: 반복 제한과 불필요 호환 제거

- 적용: `impl-design-driven` v2.0을 클린 재작성하고 AGENTS/D-17에 우선순위를 고정했다. `impl-autonomous-slice`의 범위·핵심 시나리오, `setup-go-guardrails`의 정적 경계를 사용하되 매 Slice/phase full은 폐기한다. 리뷰 최대 2회, 같은 작업 교정 실패 3회 중단, 전체 구현 종료 후 full 1회다.
- 검증: checkpoint 명령 부재 Red→선택한 실제 테스트만 실행 Green. 같은 패키지의 의도적 실패 테스트는 실행하지 않고, 빈 선택/전체 선택은 거부한다. 실제 staged 경로에서도 관련 없는 테스트를 실행하지 않음. fixture 포맷 교정 1회, 잔여 실패 0. `bash scripts/test-go-test-scope.sh` 통과.
- 서버 검사 폐기 형식 수락 Red→v1 판정/역사 조회 호환 분기 및 호환 테스트 제거. 현재 server coverage 5개 시나리오만 `checkpoint ./internal/integration '^TestServerCheckCoverage'`로 검증(0.643초). 구 하네스 V1 복원·DB 이전 없음.
- 리뷰: 셀프 검토 1회. 공식 스킬 전체를 개정하거나 운영 데이터에 영향을 주지 않는다. 다음 체크포인트 C2: 정확한 test-merge target acceptance 승인/게시→동일 대상 검사 관측. 정상 완료·대상 변경 거부·불명 쓰기 재관측을 하나의 묶음으로 검증, 전체 검사 없음.


### C2 — 정확한 test-merge acceptance와 서버 검사 연결

- 적용 스킬: impl-design-driven v2.0 / impl-autonomous-slice의 범위·핵심 전이. 승인 test_merge_oid → 실제 부모/tree 증명 → 한 번 게시 → 불명 읽기 복구 → 같은 target의 서버 검사까지 연결했다. field 생략은 HEAD, HEAD 전용 관측은 test_merge_oid를 거부한다.
- API 부재 Red→실제 SQLite 핵심 2개 시나리오(6개 경우) Green 0.674초. 대상 변경·tree/부모 불일치·capability 누락은 쓰기 0, 불명 복구 후 쓰기 총 1. 직접 영향받은 HEAD 게시/정책·서버 검사만 추가 검증했다. 전체 검사는 하지 않았다.
- 셀프 리뷰 1회, 교정 실패 0. 원격 provider는 fixture이며 live GitHub/운영 DB 작업은 없다. 선택 target의 게시를 merge 권한으로 해석하지 않는다. 다음은 승인된 원격 행동과 완료/후처리 연결이다.


### C3 — 승인된 병합 행동과 실제 결과/후처리 연결

- C2 독립 리뷰(900762e, cursor :161)는 발송 차단 정상, 마지막 변경 PR 관측의 진단 보존 누락 1건이다. 기능/권한 차단선에는 영향이 없어 Advice로 보류했다. C2 리뷰 2회 종료, 재검증하지 않았다.
- C3 적용: impl-design-driven v2.0의 한 기능 묶음·핀포인트 검증. 승인→새 현재 검사→단일 non-bypass async merge 요청→불명 일회 관측→실제 merge 증명/후처리를 기존 effect/dispatcher에 연결. API/worker·혼합 payload·조회/취소 및 실제 coordinator도 같은 경로다. 새 큐/마이그레이션 없음.
- 핵심 시나리오 선작성 Red→Green: SQLite 승인·불명/미완료·재발송 금지·실제 병합 후처리/검사 실패 0.385초, 실제 TLS의 exact head/direct_merge/bypass=false·5xx 재발송 없음 0.123초, 인증 HTTP/공통 dispatcher 0.297초. 전체 패키지 검사는 실행하지 않았다. 셀프 검토 1회. 훅에서 조건식 단순화 린트 1건 교정, 기능 재검증은 반복하지 않았다.
- 현재 지원은 완료 Run의 명시적 merge/squash 행동이다. 최초 pr_ready/merged 목표, 자동 draft 해제, 원격 재승인 및 실제 운영 인수는 별도 연결이 남는다. 다음은 최초 목표의 같은 Run 완료 경로다.

- C3 리뷰 2회 종료(cursor :162). 새 merge 승인에 과거 게시의 Run version까지 같게 요구하는 실제 접수 차단을 수용했다. 동일 후보/정책에서 Run version만 전진한 반례 Red→현재 merge command의 version CAS를 접수/claim에 적용하고 게시 증거는 원래 값 보존. 해당 시나리오만 재검증했고 추가 전체 리뷰는 요청하지 않는다.


### C4 — 최초 PR-ready/merged 목표와 같은 Run의 완료

- 적용: impl-design-driven v2.0. 기존 실행→최종 증거→remote_integration 대기→명시 원격 행동→PR-ready 인수 또는 실제 merge 증명→공통 terminal/후처리를 연결했다. PR capability를 조립한 host만 목표를 열고 goal/입력/ID/모델 호출 수는 유지한다. 새 worker·큐 없음.
- 선작성 시나리오의 첫 구현에서 wait reason 등록 누락 1회 교정. SQLite 두 목표·pending 취소·공통 API/RunDriver 0.544초, planning의 capability/goal 0.601초 통과. 직접 영향 Sync/merge/target acceptance만 추가 확인했다. 새로운 accept_pr_ready의 HTTP 응답 예산은 동일 서버 수집 한도에 맞췄고 짧은 write deadline 반례 Red→Green 0.241초. 전체 검사는 하지 않았다.
- 셀프 리뷰 1회. 훅의 복잡도 지적은 동일 PR-ready 조건 함수를 추출해 교정했다. 원격 성공 action과 Run 완료를 구분하며 pending 취소는 발송 0이다. 발송 불명은 보존 대기/명시 관측이며 취소했다고 이미 보낸 서버 작업을 취소됐다고 주장하지 않는다. 자동 draft 해제는 후속 편의 기능으로 남긴다.
- 다음은 개선 사례의 실제 replay/발행·적용 연결이며, 채널 자연어 접수와 Go validator 전환도 아직 남아 있다. C3 리뷰 교정은 :162 지적의 좁은 반례로 끝냈고 추가 전체 리뷰를 하지 않았다.

- C4 독립 리뷰(cursor :164)로 리뷰 2회 종료. 최초 ready 승인에서 기존 observe receipt 재사용과 dev-feature 계획 수집의 원격 goal 거부를 수용했다. 각각 반례 Red→새 nonce 관측/원래 승인 별도 보존, collector의 admission goal 정합성 교정. fixture의 서로 다른 PR reader 상태를 동기화하는 교정 1회, named integration 0.457초 / candidate 4.136초 Green. 추가 전체 리뷰·검증 없음.

### C5 — Go 스킬 검증기와 개선 작업 연결 (완료)

- 적용: impl-design-driven v2.0. 기존 스킬 검증의 오류/경고 판정을 유지하면서 Node 실행 의존을 Go 단일 바이너리 명령으로 대체한다. 승인 호스트의 skills.validate 실행·스킬 후보 기계검사와 훅/AGENTS/D-15/D-17/안내를 함께 맞춘다.
- 핵심 시나리오: 정상 스킬/상대 링크·잘못된 메타데이터 거부, 기존 23개 실제 스킬 결과 동등성, 실제 개선 Run의 검증 성공/실패. 지정 validator와 improvement 테스트만 실행한다. 리뷰 0, 교정 실패 0. 이후 실제 Replay 실행/발행 연결로 진행한다.

- C5 구현: `rd-harness validate-skills` 및 개발용 Go 래퍼를 연결하고 Node validator를 제거했다. 기존 23개 스킬의 요약·경고·오류 출력은 교체 전후 동일(diff 0). YAML 중복 키는 정상 parser로 거부하며 작성 규칙 검사와 런타임 승인 검사를 합치지 않았다. 공식 evolution 스킬은 이 작업 브랜치에서 명령 변경과 버전 2.1만 제안하고 승격·원격 머지는 하지 않는다.
- 명명한 핵심 테스트만 수행: validator 0.087초, standalone CLI 0.185초, 실제 Go 바이너리를 쓰는 개선 Run/부모 비용/비발행 26.573초, compiler 승인 계약 0.514초. 성공 stub 없음, daemon 불필요한 문서 검사는 로컬 파일만 읽는다. 셀프 리뷰 1회, 교정 실패 0. Node 의존의 선택적 과거 link-project 설치 편의 스크립트는 런타임/필수 gate에서 호출하지 않는다.

- C5 독립 정적 리뷰(cursor :166)에서 새 차단 결함 없음. 리뷰 2회 종료, 기존 검사 근거 재사용, 추가 테스트/빌드 없음. 현황 보고서를 `4c921f1` 기준으로 다시 작성하여 구 v1 호환 설명과 완료된 원격/Go 작업을 교정했다.
- 다음 Replay 연결에서 확인한 필수 간극: 현재 localexec transcript의 effective model/effort는 미관측으로 보존되며 요청값을 실효값으로 승격하지 않는다. 관련 Case/ReplayPlan과 순수 비교기는 있으나 실제 재생 실행·조건 수집·발행 연결은 아직 없다. 이 단계의 지원 여부를 성공 stub이나 validator PASS로 대신하지 않는다. 아직 C6 구현/검증 완료로 계산하지 않는다.

### 2026-12-09 — 테스트 작성·리뷰·독립 검증 정책 재정리

- 사용자 명시 교정으로 `test-spec-driven`(draft)과 `eval-checkpoint-review`(draft)를 추가했다. 전자는 구현 전 요구 기반 단위/회귀/E2E의 작성·생략·보강·기준 변경, 후자는 작은 커밋/기능 checkpoint/개발 종료/독립 검증의 범위와 증거 재사용을 소유한다. 현재 상한은 리뷰 3회·동일 교정 실패 3회다.
- 기존 구현·Gate 0·A/B·교정·Go 가드레일 스킬과 참조를 클린 재작성했다. 매 편집/매 Slice full, VR-ID별 함수 1:1, 매 교정 full+A/B 재실행을 없앴다. 개발 종료 full 1회와 독립 검증자의 별도 운영 시나리오/필요한 full은 구분한다. 테스트 통과를 위한 기대값 약화 금지·권한/증거/취소 핵심 경계는 유지한다.
- 공식 스킬 제안은 `codex/scoped-review-test-skills` 독립 브랜치에서 작성했다. draft 승격·외부 프로젝트 활성 source 변경·원격 PR/머지는 수행하지 않는다. D-15의 별도 테스트 스킬 기각은 이번 사용자 재검토 범위에서 대체했고 AGENTS/D-17/I11/검증 안내를 맞췄다.
- pre-push 기본 경로의 전체 검사 반복 반례를 먼저 작성하여 Red 확인 후 보호 ref 확인만 하도록 교정했다. 명시 independent-full은 사유가 있어야 한 번 실행하며 실패를 전파한다. 임시 fixture의 기본 모드·복수 ref 보호·사유/모드 거부·명시 실행/실패 전파 Green, 변경 shell 문법과 스킬 상대 링크 확인. 제품 전체 테스트는 수행하지 않았다.
- 셀프 검토 1회: 문서/작은 코드 변경, checkpoint 경계, 한 E2E 여정, 완료 후 독립 운영 시나리오의 선택 기준을 대조했다. 동일 교정 실패 0회. host skill-creator Python quick_validate는 PyYAML 미설치로 실행되지 않아 통과로 기록하지 않는다. 저장소 필수 Go validator 결과는 이번 커밋 훅에서 확인한다.


### 2026-12-09 — 동기화된 스킬의 실제 적용·회고 보강

- 이벤트와 횟수의 단일 기록은 [스킬 적용 작업 로그](archive/harness/v2.4/HARNESS_SKILL_APPLICATION_LOG_2026_12_09.md). S1 `0520241`: 하위 테스트 선택 최초 Red → fixture Green, 없는 선택 거부/실패 전파/무관 sibling 미실행. S2 `31946a8`: ReplayPlan 원장 조회 오류 처리, 기존 Replay 시나리오와 복구 한도 4개 subtest만 1회 확인(1.483초).
- S1/S2 각각 셀프+읽기 전용 별도 리뷰 2/3, 교정 실패 0/3으로 종료. S3는 현재 문서 연결을 교정, 사라진 과거 anchor 1건으로 문서 교정 실패 1/3 기록 후 해당 링크만 재확인. 스킬/훅의 변경 없는 기존 근거 재사용. 전체 검사/과거 전체 코드 감사 없음.
- 제품 런타임의 Blueprint 발급 상한과 개발 작업의 리뷰/동일 교정 실패 3/3은 별개다. 이번 검증에서 서비스 재구성·revision 변경 후 발급 소진 유지와 우회 불가를 확인했다. 개발 에이전트가 실제 실패 3회에 도달한 사례는 없으며 자동 집행 구현을 주장하지 않는다.
- 회고의 오래된 2회·스킬 분리 반대·pre-push full 문구와 현재 상태/다음 작업을 최신 결정으로 교정했다. R1~R6 기능 구현은 여전히 미완료이고 다음 제품 단위는 R1~R3의 첫 개선 순환이다. 로컬 구현을 외부 승인 대기로 돌리지 않는다. 이번 보강 완료는 전체 구현 완료가 아니다.


### 2026-12-10 — R1–R6 제품 구현과 최종 검증 종료

- 시작 기준 `57b6895`를 먼저 원격에 보존한 뒤 작은 구현/교정 커밋14개로 진행했다. 마지막 코드 `52f7ecf`. 상세 결과와 지원 한계는 [R1–R6 결과 보고](HARNESS_R1_R6_COMPLETION_REPORT.md), 실패·재시도 카운터는 [이벤트 로그](HARNESS_R1_R6_IMPLEMENTATION_LOG.md)가 현재 기준이다.
- R1 공통 child Run 재생/실제 증거 수집, R2 정확한 후보의 승인 발행 기록, R3 scope 활성화/원래 Run 새 revision 재개, R4 경량 요청 제안/확인 채널 접수, R5 실패 계획의 유한 재구성/실제 Prompt 증거, R6 확정 실패 원격 행동의 유한 재승인을 연결했다.
- 지원 범위: Replay는 등록된 외부 효과 없는 inquiry/output-equals, 발행은 skills/settings, 분류는 보수적 규칙이다. 임의 코드 재생/외부 효과 substituted adapter/제어 바이너리 배포/유료 provider·보호 저장소·Telegram 운영 인수는 미지원·미실행 경계를 유지한다.
- impl-design-driven3.0/test-spec-driven1.0/eval-checkpoint-review1.0 적용. 메인 구현, 서브에이전트 없음, 승인된 별도 리뷰 읽기 전용. R1/2/3/5/6 리뷰3회, R4 2회 종료. 최종 셀프/별도 연결/교정 합계3회. 같은 교정 실패3회 도달은 없었다.
- 개발 중 full0회, 종료 시 전체 race1회. 정적 복잡도 지적은 해당 함수 분리로 해소. 전체 race의 app status 경합1건은 결정론적 반례→단일 transaction 조회로 교정했다. 원래 실패 daemon만 race35.123초, 직접 영향3개16.560초, 반례2.393초 통과. 나머지 전체 패키지 근거 재사용, 전체 재실행0회. build/fuzz2개/smoke 통과. 최초 full 명령이 exit0이었다고 보고하지 않는다.
- 최종 리뷰에서 새 차단 없음. MCP 관리 명령 지원으로 오해되는 표현은 HTTP·CLI로 교정했다. 과거 V1 복원/호환·운영 DB 변경 없음. 현재 문서/로그 마무리 후 승인된 동일 개발 브랜치 push로 인계한다.


### 2026-12-10 — 초기 개발 목적 기반 전체 워크플로우 TC 준비

- 코드 기준 `52f7ecf`, 직전 완료 문서/원격 기준 `9d51119`; 착수 시 clean. 신규 runtime 기능/테스트 코드는 수정하지 않고 하네스 README의 구버전 복원 안내와 이미 구현된 기능의 미지원 설명을 현재 계약으로 정리했다. V1 역사 자체를 삭제하거나 복원하지 않았다.
- [워크플로우 인수 문서](harness-workflow-acceptance/README.md)를 별도 폴더로 작성했다. 목적8개→연결 여정10개→정상/실패 단계·금지 효과·증거/비용·정리·기존 테스트를 매핑한다. 질문, 작은 변경/MCP, 다중 Slice 복구, 사용자 결정/예산, 재시작/취소, PR/병합, 후처리, 개선 순환, 채널, 모델 교체를 포함한다.
- 기존 Go 테스트42개를20개 근거 묶음으로 연결했다. managed MCP inquiry와 quick-code의 별도 테스트를 하나의 MCP 코드 변경 PASS로 합치지 않았으며, Replay collector→발행/재개 사이의 fixture 비교 결과를 실제 연결 PASS로 승격하지 않았다. 실제 provider/보호 저장소/채널 운영 인수도 별도 미실행이다.
- 적용: test-spec-driven/eval-checkpoint-review. 이번 산출물은 TC 준비이므로 새 전체 여정 결과는 모두 NOT RUN. I11의 잘못된 인자 없는 fast 예시 및 preview smoke와 daemon E2E 혼동을 교정했다. 테스트·빌드·full 재실행 없음; 문서 링크/TC 추적/기존 함수 이름/변경 diff만 정적 확인한다.
- 셀프 검토1/3, 제품 교정 실패0/3. 확인한 문서 경계는 이번 범위에서 종료하고 기존 종료된 코드 리뷰를 재개방하지 않는다. 이후 실제 실행은 필요한 TC/연결 공백부터 선택하며 별도 운영 대상/권한/비용을 기록한다.


### 2026-12-10 — 전체 워크플로우 내부 TC 인수 및 사용량 설명

- 현재 결과: [내부 인수 보고](harness-workflow-acceptance/REPORT.md), [실행/실패 로그](harness-workflow-acceptance/EXECUTION_LOG.md), [결과 원장](harness-workflow-acceptance/RESULTS.md). 시작 `f8e53fb`; 기존 근거표42개 실행/최종 PASS, 추가 포함 고유 top-level PASS56개. 전체 `./...`/full 재실행 없음.
- `a797d87`: 실제 Replay collector 결과를 publication/activation/원래 Run 새 revision Done까지 연결; 채널 Run 질문 발신→poll 답변→검증/Done→결과 발신 추가. runtime 판정기 수정 없음. TC08 리뷰3/3, TC09 2/3 종료. 모의 실행기/검사/Git 후보 한계는 보고서에 명시.
- **TC02 중단/사용자 결정 대기:** 최초 조회전용 fixture Red 후 보강실패2+진단실패1, 보수적 한도3으로 중단. 마지막은 제품 Run Done 이후 token12/4 기대값을 usage 미출력 MCP fixture에 적용한 시험 오류. [TC02 상세/사용량 계약](harness-workflow-acceptance/TC02_FAILURE_AND_USAGE.md)에 실제 순서와 교정안 설명. 사용자는 설명을 확인한 뒤 결정한다고 했으며 추가 실행/교정 승인하지 않았다. app/automatic_test.go와 mcp/testdata/worker/main.go의 미해결 diff는 그대로 보존, push하지 않는다.
- TC03 첫 실행 실패 뒤 순차 재실행 PASS이나 첫 원인은 미확정. 실제 provider/모델 교체·개선 품질, GitHub 보호/Telegram 운영 인수는 미실행. Docker 미지원. 로컬 결과를 전체 포팅 승인으로 확대하지 않는다.
- `eval-workflow-acceptance` draft1.0 신규: fixture 계약/증거 관찰·실패 보존·유한 재개·환경별 판정/자기 피드백. 기존 official/active source 변경 없음. 필수 Go skill validator PASS; host 보조 Python validator는 PyYAML 부재 미실행.
- 다음 작업은 TC02 사용자 결정에 따른 기대값 분리/지정 테스트 추가1회 또는 중단 유지다. 통과한 TC/과거 코드 전체 감사부터 다시 시작하지 않는다. 재개 시 기존 카운터와 실패 이력을 초기화하지 않는다.


### 2026-12-10 — TC02 실행기 토큰 누락 원인 재측정

- 사용자가 토큰 제공 의무를 명확히 하고 해당 경계만 별도 측정/보고하도록 요청했다. 이전 중단 이력 유지, TC02 전체 재개/기대값 교정은 하지 않음. 최신 결과는 [원인 보고](harness-workflow-acceptance/TC02_USAGE_ROOT_CAUSE.md).
- 새 `TestManagedMCPUsageEmissionBoundary`의 공통 inquiry/MCP/OS 경로3조건 을1회  실행(13.88초): 현재 provider stdout 0/exit 0/unknown; 사용량 선출력13/7 은 정확히 수집; 제출후 지연출력은 stderr 표식 뒤signal 종료/usage 0/timeout 없음. 제품parser가 이미 나온 usage를 버리는 것과 provider 무출력/종료 시점 공백을 분리했다. 합성 수치는 실제 모델 사용량이 아님.
- 사용자 필수 계측 요구와 현재 구현에 차이가 있다. provider 출력 기능 누락, 정상 제출 후 최종 usage 수집 기회, 필수 usage 입장/완료 계약을 교정할 필요. unknown을 정직하게 저장한 것은 필수 계측 충족이 아님. 이전 unknown 기대값 교정만으로 종료하자는 권고를 대체했다.
- 제품/기존fixture/TC02assertion/스킬 변경 0. 새 진단 테스트와 보고서만 작성, 해당 app lint 0 issues. 전체검증·다른TC반복·유료 모델 호출 없음. 다음은 원인보고를 기준으로 한 종료/계측 계약 교정이며 이번 측정 PASS를 TC02 PASS로 합산하지 않는다.


### 2026-12-11 — 최소 출력 계약 교정 완료 / 운영 인수 일부 미완료

- 사용자 지시: Claude CLI 어댑터는 후속. worker/plan의 최상위 oneOf를 제거하고 필요한 7필드·타입·상태만 생성 계약으로 제공한다. completed+decision 및 needs_decision 무질문은 Go에서 계속 거부한다. checks/risks typed 필드는 기존 증거 소비를 위해 남기되 생성 목록/필수 검사는 제거했다. 내부 신뢰 검사·권한·평가 판정은 변경하지 않는다.
- impl-design-driven/test-spec-driven/eval-checkpoint-review 적용, 메인 구현·서브에이전트 없음. 최소 보고서/실제 provider schema 거부 반례를 먼저 작성해 Red 확인 → 교정 Green. domain 지정3개, candidate 계획 본문 경계1개, contextassembly 입력 고정2개 PASS. full0회. apply_patch 형식 오류1회는 파일 변동 없이 Python 파일 편집으로 해소(제품 교정 실패와 분리).
- assembler context-v6. 예전 실패 Run의 고정 입력/예산/증거를 교체하지 않고 새 계약 인수 실행에 이전 Run 참조를 기록한다. 기존 실패를 새 Run 생성으로 숨기거나 비용 카운터를 합산에서 제외하지 않는다. 실제 호출은 설치 후 읽기 전용1회/180초 한도로 진행한다.
- 셀프 리뷰1/3 완료, 승인된 별도 읽기 전용 리뷰2/3 요청. 동일 교정 실패0/3. TC02 dirty 파일과 사용량 종료 계약은 별도 미완료로 보존한다.

- `1fd3211`에 코드/설계 교정 커밋, clean archive에서 외부 release 설치. 별도 정적 리뷰2/3 PASS로 종료. 실제 시험과 한계는 [최소 출력 계약 구현 기록](HARNESS_MINIMAL_OUTPUT_IMPLEMENTATION.md).
- 실제 provider는 새 schema 수용, 읽기 전용 결과 JSON 저장·Run done·시험 후처리 complete. 추가 Attempt1회/52,365ms, 기존 실패 포함2회. provider CLI가 0.177.0-alpha.2.1로 바뀌어 버전 핀을 관측값으로 교정했다.
- MCP guide/submit은 비대화형 승인 부재로 실패했는데 파일 결과로 done이 됐으므로 운영 인수 FAIL. 제품 usage unknown이나 이번 transcript에는 실제 token totals가 존재한다. TC02를 PASS로 바꾸지 않았다.
- 구 입력 context-v5는 새 binary 종료 검증에서 unsupported. 원래 binary로 이전/대기 Run 취소·후처리 완료했지만 primary shared-view blocked 유지. 주 DB 강제 수정 없이 동일 source/승인 snapshot의 별도 시험 DB로 schema만 인수했다. 주/시험 daemon 모두 종료, current는 새 release. 이 한계로 자기 개발 준비 완료를 주장하지 않는다.

## 2026-12-12 · 문서 인계 — F01 착수 전

[D-18](DECISION_HISTORY.md#d-18)과 [구현 계획](HARNESS_FEEDBACK_IMPLEMENTATION.md)을 적용한다. 직전 운영 checkpoint의 MCP 필수 호출 실패, 주 DB 조회 공간 차단, 구 입력 종료와 TC02 사용량 문제는 열린 상태다. [당시 증거](HARNESS_MINIMAL_OUTPUT_IMPLEMENTATION.md)로 실패를 재현하고 인수 기준을 후보 밖에 고정하는 것부터 시작한다. 문서 정리로 F 항목을 통과 처리하지 않는다. TC02 재현 테스트와 worker fixture는 통합 대상이며 운영 인수는 미완료다. 다음 세션은 [Codex 인계서](CODEX_HANDOFF.md)를 참조한다.

## 2026-12-12 · D-18 F01–F11 외부 복구 착수

main c6215b9, codex/feedback12. 구현·테스트·리뷰 스킬 적용. 기존 운영본·활성 설정·과거 이력 보존, Go 커널과 직접 소비자만 교정. 리뷰 0/3, 동일 교정 실패 0/3, full 0.
- F01 지정 회귀 TestRequiredMCPFileOnly, TestManagedProof, TestUsageProviderDecember, TestUsageAcceptsOnlyOneUnambiguousProviderTotal. 연결 시험 TestDaemonManagedMCPGuideSubmitAndCleanup, TestDaemonManagedMCPCodeJourney, TestDaemonAcceptsPlansExecutesAndCleansInquiryThroughHTTP. 같은 시도 guide+submit 및 유효 답변만 허용, 파일·한쪽·혼합 거부. 일반 조회 유지. 실제 total 대조, 미상 금액 보존. TestStableDrain은 취소한 깨끗한 종료만 회수.
- F02–F06 TestFeedbackScope, TestDecisionReuse, TestIntentReview. 경로 없는 요청 탐색, 짧은 설계와 고위험 검증 분리, 고정 원문·예외·충돌과 잘못된 요약 거부.
- F07–F10 TestQuickRepair, TestFeedbackOutcome. 동일 Run 재검증과 범위·취소·상한, 원인·재발·예외와 비밀 없는 설명. F11 설치본 후속 변경은 실제 독립 검증과 분리해 기록.

### F01 · 후보 검증, 운영 인수 OPEN

- 후보 밖 ~/.dev-automation/feedback12/baseline.md SHA256 3e0dd5c3ba887efd766baff85378dc263337f9a167d10edb0fc784806486bdc2. 실제 ee4de4fb… 입력·답변·transcript 해시 일치, 두 도구 failed. 격리 데몬 파일만 done Red → 증거 대기 Green. 조회 역할 require_mcp와 provider 가용성을 분리. MCP SDK에서 발생한 해당 Attempt 이벤트만 인정. 실제 실패는 transcript, 서버 미도달은 미관측.
- 지정 F01 테스트와 TestManagedMCPUsageEmissionBoundary PASS. TC02는 제출 후 fixture total 12/4를 작업자 및 A/B에서 확인. 기존 실패 카운터 유지. 실제 18c626… transcript 별도 overlay TestActual PASS(178886/148736/1401, 금액 미상). 실제 모델 TC02 미확인.
- 주 DB는 읽기 전용. 예산 대기 blocked → 취소 후 held만 해제하던 문제. 백업 복사본 overlay TestStableDrain Red→Green. 실제 디렉터리 없음, ready marker 있음. TestStableViewPinsSourceAndReusesOneDetachedSpace에서 소유·등록 확인 뒤 사라진 view 재생성 Red→Green. 기존 취소/오염 보호 지정 테스트 통과. 구 context-v5는 기존 binary로 두 Run 취소와 후처리 완료한 기록 유지, 미종료 시 그 버전에서 drain 후 전환. 입력 재작성 없음.
- 셀프 검토 1/3, lint 복잡도 지적 1회로 조건 분리, full 0. 운영 복구·실제 호출·승격 대기. 다음 F02–06.

### F02–F06 · 범위와 승인 원문

- F01 staged 두 번째 검사에서 staticcheck 조건식 경고를 고치고 세 번째 검사 통과(제품 판정 실패 없음). 0ab228f.
- TestFeedbackScope, TestDecisionReuse, TestIntentReview 미구현 Red → PASS. 고정 Git 원문의 인용 문구 탐색, 경로 하나의 짧은 설계와 실패 비용 분리. 제안은 승인 권한 없음. 설정 import의 decision_markdown에 승인할 Markdown 섹션 원문(주석 포함)을 고정하고 기존 activation을 거친다. 승인 전 활성 변경 없음. 새 Run은 project/workflow/area/managed_only/상태/until(Unix ms)로 선택, topic 중복은 차이만 판단 요청. 버전과 예외는 원문 그대로 계약에 남긴다.
- 평가의 미검토와 확인된 설계 누락 구분. 고위험 반례와 필수 A/B 유지. 추론·개별 답변은 결정 입력에서 제외. 실운영 새 Run과 사용자 개입 감소는 미확인. 다음 F07.

### F07 · 같은 Run의 교정

TestQuickRepair에서 결함 커밋의 검사 실패 → 기존 사용자 대기 Red. 명시한 로컬 quick-code 범위, 확정된 검사 실패/평가 원인, 동일 세대·예약·정지·후보 검증 뒤 repair 배정. 실패 증거와 기존 요구를 재전달, 누적 예산·최종 검증 여력과 최대 세 번의 검토 유지. 같은 Run의 FAIL→수정 커밋→새 검사와 A/B→PASS, 작업자 2회와 평가 2회. 기존 명시 판단 대기·예산·취소 3개 지정 테스트 PASS. 환경·관측·권한 문제는 자동 코드 수정 배제. 설계 누락은 원문 대조를 교정 입력에 전달. 운영 환경 자체 복구는 별도. F02–07 셀프 검토 1/3, 동일 제품 교정 실패 0/3, full 0.

### F08–F10 · 실패에서 다음 조회까지

- ca76013. 12월 11일의 거짓 완료 원인은 관리 경로의 인수와 파일 전달을 구분하지 못한 판정이었다. 제공자의 도구 승인 실패는 별도다. 모든 조회의 파일 수용을 없애면 정상 예외를 깨므로 역할별로 한정했다. 필수 증거 누락을 해당 Attempt·입력·출력·transcript와 함께 미분류 피드백으로 저장한다. 승인 전 기존 정책 유지. TestRequiredMCPFileOnly, TestFeedbackOutcome 및 기존 제안 버전·개선 예산·사례 선택 지정 검사 PASS. 운영 이력 소급 변경 없음.
- 후보 밖 비교 절차와 별도 SQLite·Git·시험 제공자 사용. 운영본과 같은 실행 파일 A(50ee46e6…)는 a557d81b…에서 두 도구 실패 후 done. B(1208491a…)는 같은 조건 77fb931d…에서 evidence_unavailable 대기, 관측 후 취소. 이때 decision_markdown은 비어 있어 코드 교정 효과만 관측했다. 그 다음 격리 설정 세대 2에 D-18-MCP 원문을 활성화했다. 새 조회 7b5dc247…는 결정 버전과 같은 Attempt의 두 성공으로 done. 비대상 de11070e…는 같은 원문이 있어도 결정 제외, 파일 결과 수용. 세대 3까지 같은 조회 공간을 재사용했다. 실서비스 승인·적용과 사용자 반복 개입 감소는 미확인.
- 소유자 read의 supervision Markdown은 조회 시각, 설정 해시, 적용 결정, 검증과 미확인을 표시한다. 실패·미관측 구분 및 타인 접근 차단, 원문 및 토큰 비노출 확인. 독립 열람자에게는 허용한 문서만 전달한다. [운영 안내](../harness/README.md). 외부 비서의 별도 판정은 미확인.

### F06–F07 추가 확인과 F11 예행

- 7a9f13c. TestIntentEvidence에서 다른 후보의 근거로 통과하는 경로 차단. TestEnvironmentRecheck와 TestQuickRepairCauses에서 환경 단독, 혼합, 권한, 소스 변경 구분. 격리 실행 5025b45f…는 대문자 조건을 누락한 설계대로 소문자 구현·검사 성공 후 별도 B 프로세스가 원문과 대조해 FAIL, repair.design, budget 대기. ccd9a745…는 시험 환경 오류로 INCONCLUSIVE → repair.environment → 같은 후보 PASS. 작업자 1회, 평가 A/B 각 2회. 두 사례는 별도 시험 실행기에 고정한 규칙으로 판단했다.
- ca76013의 별도 설치본은 6c30594c…에서 경로 없는 교체 문구 탐색, 시험용 범위 확인, 커밋, 필수 검사와 별도 A/B, 제보까지 수행했다. 종료 시 pending 후 재시작하여 조회 3건 정리 완료, 변경 1건은 awaiting_integration 보존. 6개 Attempt의 원본 해시·ID와 DB 입력 12/출력 4 일치, 비용 미상. 실제 모델 및 본 저장소 후속 변경은 미실행이므로 **F11 미인수**.

### 개발 종료 검증 · 전체 판정 OPEN

- c6215b9..7a9f13c 전체 셀프 리뷰 1주기. 관리형 완료·취소·근거·재검증·후속 사용 경계 대조. F02–03의 탐색은 인용 구문과 경로 기반 추정이다. 복잡한 의존성 분석 및 비용 최적화는 미확인. F05 충돌은 접수 제안에서 주제와 두 ID를 제시하며 직접 계획 경로는 unsupported_workflow로 중지한다. F06–07의 짧은 설계는 교정 입력에서 원문을 재검토한다. 실제 모델이 검토를 수행하는지는 별도 인수가 필요하다.
- 개발 full 1회 FAIL. 스킬 27개, lint, 경계, vet, app race 등 통과. integration의 TestPublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources와 TestReplayExecutionUsesCommonIntakeAndFrozenBoundedSlots만 INCONCLUSIVE. main c6215b9 archive에서 동일 2건 재현. 기존 assembler가 context-v6인데 두 격리 계획이 context-v5로 고정됐다. ba36133에서 새 시험 계획만 v6로 고정하고 TestReplayCannotPoolUnknownConditionsOrIncompleteEvidence에 template 변경 거부를 추가했다. 판정·과거 원장은 불변. 3개 지정 race PASS, 미실행 build/fuzz/smoke 각각 PASS. 제품 코드 변경이 없어 full 반복 없음. 해당 교정 확인 2/3, 같은 목표 교정 실패 0/3.
- 마지막 제품 빌드 B2(f821d779…)에서 변경된 후보 근거 계약을 포함해 별도 프로세스로 재확인. 3c384e85… 대기 후 취소, 1d1e8b0e… 결정 적용, ab05daba… 예외 유지, 24b9a6ed… 후속 작업 검증·제보와 통합 대기 보존. 6건 transcript 해시·Attempt·수치 대조 PASS, daemon exit 0. 외부 기록은 ~/.dev-automation/feedback12/supervision2/CURRENT.md. 독립 검증자 판정과 구별한다.
- 다음은 별도 승인 범위에서 F01 주 DB 정상 경로 조회·종료, 실제 provider의 제한된 MCP 호출과 사용량 비교, 검증된 설치본 전환 후 F09–11 실제 후속 작업·독립 검증이다. 이전 시험 승인은 재사용하지 않는다. 전체 인수 전 main 병합 보류, 원격 변경 없음.

## 2026-12-12 · dc7321c 기준 구조 교정 인계

[구조 검토표](HARNESS_BOUNDARY_REVIEW.md)와 직접 반례를 먼저 고정했다. 후보 밖 `~/.dev-automation/feedback12/boundary/expected.md` SHA-256 35219a1bfaaee0395fa969af5f91c4cc7641a39f90d54df6d1e1756f6ae361b9. 아래 실행은 격리 프로젝트와 시험 제공자를 사용했다. [사용 방법](../harness/README.md)에 새 설정 필드와 검증 입력을 기록했다.

| 경계 | 연결과 최소 근거 | 남은 확인 |
|---|---|---|
| C1 2205f63 | admin propose-goal의 probe_key로 불확실한 변경만 기존 lean 조회에 접수. a2f1fdae… 재조회 포함 호출 1/1, 시간 18/15000ms, 추천 deep, 권한 미부여. TestScopeBoundary와 TestFeedbackScope 통과 | 추천을 담은 routing은 확인 후 제출한다. 판단 Run은 자체 원장에서 정산하며 변경 Run과 합산하지 않는다. 결과 수 추정과 실제 모델 비용·품질 미확인 |
| C2 b330f73 | Git 고정 일반 파일 → 결정별 구간·해시 → 승인 스냅샷 → 계획. TestDecisionPin, TestDecisionReuse, 두 기존 결정 재개 검사 통과. decision.answered 순서대로 원문·답변·적용 Step과 revision을 작업 및 평가 입력에 주입 | 복수 정정과 여러 revision 간 의미 충돌은 후속. 활성화는 운영자 승인 필요 |
| C3 435e1a4 | WithObligations에서 원문 대조와 위험별 필수 검사를 확정하고 계획 재개 시 재계산. TestObligationFloor에서 필수 관측이 빠진 계획 거부, 등록 계획 허용 | 고위험 3종 검사의 실제 의미와 등록은 승인된 프로젝트 검사 정의에 의존 |
| C4 4b09bdf | TestManifestAloneCannotProveBehavior 기존 PASS 재현 → INCONCLUSIVE, 실제 대상에 묶인 세 근거와 A/B 대조 통과, 누락 반례 거부. 관리 조회·파일 단독·일반 조회·MCP 코드 여정과 TestQuickRepair 통과. terminal에서도 역할 증거와 필수 호출 재확인 | 원문과 근거의 연결은 확인하지만 평가자 진술의 의미 정확성은 실모델 미확인 |
| C5 b9b54bf | TestMixedCheckNoWrite에서 FAIL+ERROR 쓰기 허용 재현 후 차단. TestQuickRepairCauses, TestEnvironmentRecheck, TestQuickRepair 통과. 9989d6d4…에서 설계 누락 FAIL → design.restored → 같은 Run 계획 2의 원문 조건과 이전 실패 재전달 → 작업자와 A/B 재실행 PASS | 자동 설계 복원은 승인된 로컬 quick-code만 지원. 환경 단독 분류 검사와 기존 동일 후보 예행을 구별. 복합 오류의 자동 환경 복구 미확인 |
| C6 57dde87 | 제보 → 확정 원인 → control 제안 → Git 결정 핀과 활성화 → 같은 검사 선택/필수 전환 → supervision. TestDecisionEffectRequiresComparableCheck, TestFeedbackOutcome, TestRequiredMCPFileOnly 통과 | 동일 요청과 동일 검사 정의의 선택 실패가 필수 실패로 달라진 사례만 비교한다. 단일 확정 finding 대상이며 일반 효과 추론과 구별한다 |

C6에서 기존 문자열만 주입하던 시험은 새 출처 검증으로 거부됐다. 시험 Git 커밋과 불일치 거부 반례로 교정했다. 첫 격리 비교는 비대상 조회에 MCP 전용 시험 실행기를 잘못 연결해 대기했다. 파일 제공 경로로 교정한 최종 비교에서 **동일 바이너리** SHA-256 15b518c1d550ba302e3089a7151b49d75b60bf3e70bc3dd0aa720b7bd561d9a1, 734edc1e… 선택 caps 실패와 전체 PASS → 335bfd5e… CAP 승인 후 필수 caps 실패와 전체 FAIL, 예산 대기 후 시험 취소. 31fd8d79… 비대상 조회는 적용 제외와 done. 기준 검사 유지. 해당 시점의 baseline.md, policy.md, unrelated.md는 위 외부 폴더에 보존했다. 12월 11일의 MCP 실패 차단은 코드 교정 근거로만 유지한다.

C2·C4·C5 연결 확인 f8b710d0…에서 첫 질문에 시험 사용자가 답한 뒤 decision_resume → 필수 검사 실패 → repair → 독립 evaluate A/B → PASS. 각 프로세스는 같은 정정 문자열이 없으면 실패하도록 구성했다. 5개 Attempt 종료. correction.md 포함 공개용 4개 문서에 시험용 비공개 원문·정정 표식·운영 토큰 변수·로컬 경로가 노출되지 않음을 확인했다.

구조 셀프 검토 1/3, 동일 제품 교정 실패 0/3. C1·C3의 정적 경고와 C5·C6의 함수 복잡도 지적은 각각 해당 단위에서 교정해 staged 통과. 이번 구조 범위 full 0회. 독립 구조 검토 뒤 상세 테스트와 세부 교정을 진행한다. 운영 F01·F09–11 미인수, 운영 설정·실제 유료 실행·원격 작업·main 병합 없음.

### 구조 재검토 2/3 · C1 제안 재계산

- 8e78e4e. 기존 실행 파일에서 두 경로에 결과 하나를 관측해도 standard 유지·workflow 누락 재현. 고정 소스 경로가 있고 단일 결과에 의존성·미상이 없을 때만 등급과 범위 확인 질문을 갱신한다. 활성 설정이 판단 시점과 일치하는지 확인하고 해당 프로필의 단계·검증 조건과 proposed_calls, proposed_model_time을 다시 계산한다. 미확인 시 자동 범위 확정 없음. 변경 권한은 별도 확인한다.
- 격리 판단 8b8c5673… 1/1, 13ms. 승인 전 risk_reviewed=false. 시험 승인 후 a2c1e420… 실제 계획 snapshot에서 quick-code lean, related.txt 및 source.txt, 한 Slice와 A/B, 호출 한도 4 및 검증 예약 2 확인. 별도 판단 원장 유지. 지정 TestAdviceRebindsOnlyObservedScope, TestScopeAdviceRouting, TestScopeBoundary, TestFeedbackScope, TestNaturalQuestionAndConfirmedWorkUseSameChannelIntake 통과. staged nilerr 지적은 미지원 제안과 내부 오류의 반환을 분리해 교정했다. full 0회. 최종 확인 3/3은 검토 스레드 담당.

### C1 구조 최종 확인 3/3 종료 · 4단계 인계

검토 스레드에서 8e78e4e와 8ded139의 C1 변경을 확인했다. TestAdviceRebindsOnlyObservedScope, TestScopeAdviceRouting, TestScopeBoundary, TestFeedbackScope 및 diff 검사 통과. C1–C6 구조 검토를 종료했다. 이번 구조 범위 full 0회. 실제 운영 인수는 여전히 미확인이다.

다음은 [4단계 상세 구현과 5단계 검증안 준비](HARNESS_STAGE_4_5.md)다. 4단계에서 발견한 경계별 신뢰 공백과 지침 변경 근거를 이 기록에 이어 쓴다. 4단계 종료 보고 후 검토 스레드의 사용자 확인 전에는 5단계로 진행하지 않는다.

### 2026-12-12 · 4단계 상세 구현 완료 · 5단계 승인 대기

codex/feedback12의 a0696e5에서 시작했다. 마지막 제품 변경은 971e217, 후속 지정 테스트까지 포함한 승인 대상은 **cdb9147**이다. 이 기록과 지침만 추가한 인계 커밋은 검토 스레드에서 식별한다. cdb9147 직후 작업 트리와 인덱스는 깨끗했다. 기존 구조 검토 3/3은 종료 상태로 유지했다.

#### 사전 기대와 직접 영향 확인

승인된 원문·판단 입력·계획·실제 관측이 소비 시점까지 일치할 때만 다음 행동을 허용한다. 미관측이면 완료·쓰기·효과 귀속을 보류한다. 이 기대와 다음 단계 위험은 교정 전 저장소 밖 feedback12/boundary/stage4.md에 기록했다. 아래 재현을 [상세 지침](HARNESS_STAGE_4_5.md)의 해당 행에 반영했다. 권한이나 기대 판정 변경은 없다.

| 경계와 커밋 | 교정 전 재현과 소비자 기준 | 교정 후 지정 검사와 관측 |
|---|---|---|
| C1 28f2903 | 탐색 후 기준이 옮겨져도 작업 공간을 예약했다. 요청·경로·설정 해시와 원본 OID를 준비 및 계획 시 대조한다. | TestMovedExplorationCannotPrepareWorkspace에서 evidence_unavailable 대기, 자원 없음. TestScopeContextRequiresSameInputs, 기존 고정 기준·제안·라우팅 검사 통과. 격리 두 경로 제안은 사용자 확인 후 055061b2… 완료. 역할·예산은 앞선 a2c1e420… 근거를 재사용한다. 해시는 제안 일치 확인용이며 권한을 부여하지 않는다. |
| C2 88d1043, cdb9147 | 결정 핀 없이 일반 요구사항에 승인 구간을 복사한 설정이 수입됐다. 원문은 검증 후 적용하며 Run 정정은 별도로 순서를 보존한다. | TestFeedbackOutcome에서 복사·본문 변조 거부, 정상 핀과 관리 조회 수용, 비공개 표식 미노출. TestDecisionPin, TestDecisionReuse, TestExecutionBindingAndDecisionAnswerSurviveFreshInput 통과. TestManifestAloneCannotProveBehavior에서 A/B 각각 정정 둘을 순서대로 수용하고 누락·역순·중복은 INCONCLUSIVE. 역할 전달은 기존 f8b710d0… 재사용. |
| C3 b1043b7 | src 범위에서 src/api의 승인 검사가 선택으로 남고 같은 적용 ID의 다른 주제를 함께 수용했다. | TestScopedDecisionFloor에서 상위·동일·하위 경로 필수화, src/apis·다른 경로·만료 제외, 미등록과 중복 ID 거부. 원본 설정 불변. TestObligationFloor, TestDecisionReuse, TestIntentReview 및 기존 세 가지 행동 관측 근거로 위험별 하한 확인. |
| C4 7b38c55 | 정정 배열 생략과 공백 답변이 수용됐다. 저장 PASS의 필수 결과·역할·배정 손실 뒤 FinishRun이 완료했다. | TestComparisonNeedsExplicitAnswersAndCurrentSource, TestWhitespaceIsNotAnAnswer, TestVerificationBatchWaitsForChecksAndBothCollectedEvaluators에서 잘못된 비교와 저장 손상 시 완료 차단. 정상 게이트 전진, 관리 MCP·일반 HTTP 조회 및 정리 검사 통과. 기존 같은 시도 MCP와 파일 단독 거부 근거 재사용. |
| C5 780786a | 재생성한 서비스가 필수 결과 일부가 사라진 FAIL에도 교정을 예약했다. 트랜잭션 밖에서 증거로 원인을 재계산하고 예약 시 버전을 대조한다. | TestRepairAfterReopenUsesStoredEvidence에서 확정 실패만 예약, 혼합·누락·취소는 예약 없음. 해당 전진에서 모두 기존 시도 하나, 새 실행 및 예산 변동 없음. TestQuickRepair, TestEnvironmentRecheck, 명시적 교정·비용 부족 관련 지정 검사 통과. 설계 복원은 기존 9989d6d4… 재사용. 초기 시험 드라이버의 검증기 누락은 시험 구성 오류로 분리했다. |
| C6 971e217 | 동시 필수 FAIL·ERROR·INCONCLUSIVE·누락에도 한 결정의 효과로 표시했다. 두 출력과 검사 정의를 대조하고 변경 후 관측에 이전 필수 여부를 적용해 다른 차단 원인을 확인한다. | TestDecisionEffectRequiresComparableCheck, TestDecisionEffectRequiresReadableOutputs 통과. 격리 바이너리 SHA-256 6b6559fc6f029f1810d9235047a218264c4fcadb4dab2c4a5926ce1bcf1f6f89에서 34d690e7… caps 선택 실패·전체 PASS → CAP 승인 후 1c0acf13… 필수 실패·전체 FAIL 및 예산 대기. supervision에 차이 기록, 비공개 본문 없음. 비대상 c8447e3f… 완료, CAP 없음. |

같은 원인의 제품 교정 실패 0회. 커밋별 staged와 지정 검사만 실행했다. 격리 실행은 로컬 시험 제공자와 임시 Git 프로젝트를 사용했다. 서비스 재생성 검사는 동일 저장소를 사용했으며 프로세스 강제 종료와 동시 재기동은 별도 검증 대상이다. 효과 표시는 해당 검사 정책의 관측 차이에 한정한다. 운영 모델의 의미 정확도·실비·실제 장애 복구·장기 재발률은 운영 환경과 별도 승인이 필요하다. F01–F11 운영 인수는 미완료다.

#### 5단계 검증안 · 미실행

검토 스레드의 명시적 사용자 승인 후 cdb9147과 인계 문서 이후의 변경을 대조한다. 개발 종료 검사 `bash scripts/verify-go.sh full` 1회와 전체 코드 리뷰 한 주기를 수행한다. 상태 전이·동시성·증거와 권한·비용과 취소·소비자 및 테스트 명세를 검토한다. 위 지정 검사와 중복되는 항목은 해당 결과를 재사용하고 아래의 미관측 연결만 추가한다.

| 요구·4단계 설계 근거 | 실패할 수 있는 연결 | 초기 상태·행동 | 기대 판정·금지 효과 | 관측 위치·기존 근거·추가 검사와 이유 |
|---|---|---|---|---|
| C1 탐색 일치와 검증 하한 | 제안 후 접수 사이 설정 교체 | 두 파일 단일 결과 제안 후 설정 교체·재접수, 고위험 한 줄과 대조 | 오래된 제안 대기, 신규 위험 필수 관측 보존, 무승인 쓰기 없음 | 기존 정상 계획과 해시 검사에 접수 경합 추가. 고정 설정·계획·두 예산 원장·workspace 확인 |
| C2 원문과 정정 순서 | revision 변경 시 후속 답변 손실 | 동일 버전 본문 변조 후 정상 승인, 두 정정 사이 재기동과 재계획 | 변조 거부, 새 원문으로 승격 없음, 작업자와 A/B에 적용 정정만 순서대로 전달 | 기존 단일 정정 여정과 두 답변 비교에 재기동 추가. 이벤트 순번·역할 입력·평가 근거 대조 |
| C3 조건 고정 | 하위 경로 예외가 설계에서 탈락 | 상위 범위 설계가 금지 효과를 누락하고 후보가 그 설계만 만족 | 원문 충돌 거부, 검사 미등록 시 실행 차단, 비대상 예외 보존 | 기존 경로·하한 단위 근거에 동결 계획 재개 추가. 원문·Gate 검사·배정 기록 확인 |
| C4 완료 재검증 | 수집 중단과 과거 성공 혼입 | 수집 직후 재기동, 이전 시도 호출이나 사라진 출력을 참조 | 미관측·수집 오류 구분, 완료와 정리 금지, 같은 시도 정상 근거만 수용 | 기존 저장 손상 검사에 프로세스 경계 추가. Attempt·Batch·최종 상태와 정리 효과 확인 |
| C5 재배정 제한 | 재기동과 취소·비용 경합 | 혼합 실패와 환경 단독, 설계 복원 직후 각각 한도 근처에서 재개 | 혼합 시 쓰기 없음, 환경은 동일 후보, 복원은 새 계획 재검증, 중복 예약·한도 초기화 없음 | 기존 서비스 재생성과 실제 복원 근거에 중단 시점 추가. 세대·예약·호출과 시간 원장 확인 |
| C6 효과 미확인 | 이력 재열람 시 증거 소실 | 기존 CAP 전후 격리 자료 복제 후 한쪽 출력에 접근 불가, 비대상도 재열람 | 관측 차이 미확인, 이력 보존, 비밀과 비대상 결정 미노출 | 기존 같은 바이너리 비교와 출력 단위 검사에 실제 읽기 장애 추가. 승인·제보 참조와 공개 supervision 대조 |

현재 남은 판단은 검토 스레드에서 이 범위의 5단계 진입 승인이다. 이번 단계 full 0회, 전체 리뷰 0회. 운영 변경·유료 호출·원격 쓰기·main 병합 없음.

### 2026-12-13 · 5단계 개발 종료 검사와 인수 판정

검토 스레드의 사용자 승인으로 ab7d475에서 시작했다. 4단계 이후 미반영 변경 없음. 3/3으로 종료한 구조 검토는 반복하지 않았다. 기존 F01–F11 기록 및 C1–C6 정상·거부 사례를 재사용하고, 위 검증안에서 남은 소비자와 재시작 경계를 확인했다.

#### 상세 코드 리뷰와 교정

개발 종료 전체 리뷰 1주기. 요구사항에서 실제 수신자까지 라우팅·계획 재개, 설정 활성화와 Git 원문, 실행 입력과 결정 원장, 시도별 수집과 판정, 복귀·취소·비용 예약, 최종 트랜잭션, 공개 문서의 출력 범위를 대조했다. 변경 전 실패를 확인한 세 경계와 승인된 검사 하한의 회귀를 아래 단위로 나눴다. 교정 확인은 해당 반례와 직접 영향에 한정했다.

| 경계·커밋 | 관측과 변경 | 지정 검사 selector 또는 근거 |
|---|---|---|
| C1·F02 6a234e9 | 사용자 정정으로 완료 판정 위험이 추가돼도 일반 계획이 새 쓰기를 허용했다. 변경 배정 전에 정정의 위험을 재판단한다. 기존 계획에 원문 대조와 세 필수 반례가 없으면 배정을 중단하고 재검토 사유를 남긴다. 하한이 있으면 기존 호출·시간 한도와 예약을 그대로 적용한다. | TestDecisionResumeReassessesNewRisk, TestCorrectionPreservesCoveredRisk, TestDecisionReceiptSurvivesRevokeAndResumesSameRun. 거부 시 기존 시도 하나, 예산 불변. 설정 교체 후 두 파일 제안 0d1c1969…은 evidence_unavailable 대기, 변경 시도·효과 0건. |
| C4 014699c | 외부 증거 확인 전후 Batch 버전과 후보 생산자가 바뀌어도 기존 최종 비교가 같다고 판정했다. 완료 트랜잭션에서 검증한 스냅샷 전체를 대조한다. | TestTerminalSnapshotDetectsReplacementDuringVerification, TestVerificationBatchWaitsForChecksAndBothCollectedEvaluators, TestInquiryCompletesFromMatchingAnswerArtifactWithoutEvaluatorFanout. 별도 프로세스가 수집된 DB와 파일을 열어 같은 시도 증거만 완료. 이전 시도 submit 혼입은 대기, 본문 소실은 근거 오류. 둘 다 최종화 없음. 호출 이벤트는 시험 주입이며 실제 SDK 연결은 기존 관리 조회 검사로 확인. |
| C5 d19af8c | 예약 뒤 일부 필수 결과를 지워도 재시작한 Claim이 새 작업자를 허용했다. 배정 직전에 실패 증거와 이전 설계 배치를 다시 검증하고 입력 준비 전후 정정과 설계 실패 버전을 대조한다. | TestRepairAfterReopenUsesStoredEvidence에서 복합 실패·누락·취소 및 예약 이후 증거 소실·취소·비용 소진을 확인. 새 시도와 비용 누수 없음. TestRunDriverDoesNotRepeatUnfundedRepair, TestQuickRepair, TestQuickRepairCauses, TestEnvironmentRecheck 통과. |
| C3 79697cf | 고위험 한 줄 변경의 고정 계획에 상위 경로가 포함하는 하위 결정 검사를 더해 다시 열었다. | TestFrozenRiskFloorSurvivesPlanReopen, TestExplicitQuickRoutingPreservesGradeAndRejectsUnreviewedOrProtectedScope. 미등록 거부, 승인 후 5개 필수 검사 유지, 하나씩 선택으로 변경하면 재개 거부. 인접 비대상 경로에서는 해당 결정 검사 선택 유지. |

#### 격리 시나리오 실측

시험 자료는 저장소 밖 `~/.dev-automation/feedback12/stage5/`에 둔다. scope.py, multi.py, recheck.py, resume.py, pair.py는 하네스의 internal 디렉터리에서 인자 B로 실행한 로컬 시험 제공자 여정이다. 실제 모델 호출은 없었다. 각 로그의 임시 상태 경로와 observed.py의 읽기 전용 대조 결과 observed.log를 보존한다.

- C2·C3·C5 — 원문은 대문자를 요구했고 작업 설계와 대소문자 무시 검사는 소문자를 허용했다. 00057218…에서 정정 사이 재기동을 확인하고 교정 후 c5b5049f…에서 설계 복원 직후에도 재기동했다. decision.answered 순번 10·18, 작업 입력의 정정 수 0→1→2, 이후 양쪽 평가자와 계획 2 작업자에게 두 정정 순서가 유지됐다. 저장 입력과 요약의 SHA-256을 확인했다. 최초 검사는 통과했으나 B가 원문 누락을 지적해 FAIL, design.restored 한 번, 새 후보 A/B PASS, run.terminal done. 8/8회 사용, 잔여 예약 0. 동일 버전 본문 변조 거부는 TestFeedbackOutcome 근거를 재사용했다.
- C5 — 환경 단독 16d9b980…에서 INCONCLUSIVE 뒤 환경 재검증이 잡혔을 때 데몬을 재시작했다. 동일 62522dd2… 후보에 작업자 1회, A/B 두 쌍, 5/5회 사용, 잔여 예약 0, PASS와 done. 혼합·취소·비용은 위 지정 검사에서 저장 시점을 나눠 확인했다. 재기동은 정상 종료 후 다시 시작한 경우이며 전원 손실이나 복수 운영 데몬 동시 장애는 확인하지 않았다.
- C6 — 같은 시험 실행 파일로 2e78a39d… 선택 실패와 전체 PASS, CAP 승인 후 6acb2bb6… 필수 실패와 예산 대기를 비교했다. 격리 사본에서 검사 출력 한쪽을 옮긴 뒤 supervision을 재열람하자 최초 실행과 조치 이력을 유지하면서 효과 미확인으로 바뀌었다. 출력 복원 후 비대상 4692bc88… 완료, CAP 없음. 공개 문서 5개에서 정정·비공개 본문·토큰 변수·사용자 경로 표식 미노출. 효과는 시험한 판정 차이에 한정한다.

#### 전체 검사와 국소 복구

로그 기준 디렉터리는 위 stage5 경로다. Go 1.27.4 darwin/arm64에서 실행했다.

1. `79697cfd4fd8e83f28672521f88df0219c0211ad`의 깨끗한 트리에서 `bash scripts/verify-go.sh full` **1회, 종료 코드 1**. full-79697cf.log의 SHA-256은 `ad7fb9df974839d36df3f23f6234d0b0ed12aad94ca0f426d6d3a717e01f2f2a`다. 스킬 27개 검증 통과, 기존 humanizer 길이 경고. 정적 검사와 경계·정책 검사 통과. race에서 TestPublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources 1건 실패. 데이터 경합 보고 없음.
2. publication-red.log에서 TC-08의 계획 2가 완료 전 A/B 모두 intent observation missing으로 INCONCLUSIVE임을 확인했다. 공용 시험 도우미가 후보 Manifest를 검사 출력으로도 사용하고 비교를 제출하지 않았다. b0d0a38은 테스트 파일만 수정했다. 별도 검사 출력과 원문·후보·생산자·배치 대조를 제공하고 FinishVerification 자체도 PASS를 요구한다. 제품 판정 완화 없음.
3. publication-race.log에 `go test -race -count=1 -v ./integration -run '^Test(PublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources|LocalIntegrationHasExplicitAuthorityAndRecoversWithoutReapplying|ChannelJourneyQuestionAnswerValidationAndResult)$'` 3건 PASS. 원래 Run d5ebddfc… 계획 2에서 새 작업자·검사·A/B를 거쳐 done. 같은 도우미를 쓰는 로컬 통합과 채널 응답 경로도 통과했다.
4. b0d0a38에서 중단된 `bash scripts/verify-go.sh build`, `fuzz` 두 대상, `smoke` 실제 바이너리 조회 경계만 이어서 통과했다. remaining-b0d0a38.log 종료 코드 0. 제품 코드는 full 대상과 동일하다. 전체 재실행은 하지 않았다.

**5단계 개발 인수 통과.** 최초 full 실패 이력과 국소 복구 결과를 합쳐 판정했다. 단일 커밋에서 full 전체가 성공한 이력은 없다. 전체 리뷰 1회, 지적 직접 확인 1회 이내, 동일 제품 교정 실패 0회. 초기 반례와 시험 작성 중 SQLite 접근자 컴파일 오류, TC-08 시험 자료 결함은 구분했다. 재현된 개발 차단 결함이나 실행하지 못한 개발 종료 검사 항목은 남지 않았다.

한계와 정지 범위는 다음과 같다. F02 위험 판단은 기존 탐색·위험 신호와 승인된 검사 범위에 의존한다. 자유문 정정의 모든 의미와 실모델 독립 평가 품질은 미확인이다. F01 주 DB 운영 복구·실제 제공자 TC02와 실비, F09–10 장기 효과·외부 환경 열람, F11 설치본 자기 개발은 운영 인수로 남는다. 이 결과로 F01–F11 전체 완료를 선언하지 않는다. 이번 작업에서 6–8단계 실행, 운영 변경, 유료 호출, main 병합, 원격 쓰기는 없었다. 후속 계획은 검토 스레드에서 준비한다.

### 2026-12-13 · 6단계 진입 전 교정

[실제 호출과 검증 기록](HARNESS_PRE6_RESULTS.md). 이번 사용자 승인 범위에 한해 교정 상한 5회. e318fbd 평가 스키마, 8771190 격리 Git과 한정 MCP, e97d999 평가 후 사용량 수집, a7693aa 동기화 실패 진단. 첫 코드 여정은 검증 성공이나 평가 사용량 미상, 교정 후 두 번째 여정과 조회에서 실제 CLI와 하네스 사용량 일치. 지정 race 4건과 관련 단위 회귀 통과, full 0회. 전용 복제본에서 6단계 진입 준비 완료. 운영 인수·설치·병합·원격 쓰기 미실행.

### 2026-12-13 · 6-1 점검, 6-2 전용 복제본 실측, 6-3 공동 진행 준비

cbda7a2 기준. [점검·검증 근거 및 시작 방법](HARNESS_STAGE6_CHECKPOINT.md)을 참조한다. 0766ae5에서 운영 구 입력의 실행 종료와 남아 있는 예약·실물 불일치를 기록했다. 22822ad에서 전용 복제본 실제 조회 1회와 문서 변경 3시도, 동일 시도 MCP와 사용량·후보·후처리를 확인했다. 6-3은 외부 기대값과 관찰표를 고정하고 무호출 검사만 통과했다. 실제 AI 판단 검증 0건. 운영 복구와 7단계는 미실행이다.

### 2026-12-13 · 6-3~6-5와 6-1 복원본, 전체 검사

[인수 보고](HARNESS_STAGE6_ACCEPTANCE.md). 독립 판단 5건 일치. 같은 본문 삭제에 A/B 모두 설계로 잘못 복귀한 사례를 eced85c에서 교정했다. 실제 구현 오류는 계획 1 유지·교정 후 PASS, 잘못된 설계 대조군은 계획 2·예산 대기였다. 지정 race 9건과 full 1회 종료 0. 교정 작업자 2건 사용량 미상. 복원본은 정상 조회와 예약 반환 성공, 주 DB 운영 반영은 보류다. 7단계 미시작.

### 2026-12-13 · 6단계 운영 인수 종료

[실제 전환 및 추가 A/B 결과](HARNESS_STAGE6_CLOSE.md). eced85c 단독 설치. 주 DB 새 조회 8f2d0521… done, 2세대 free, 재시작 확인. 격리 A/B 8건 16회가 예상 판정과 일치했고 후속 경로를 대조했다. 사용량 미상과 입력 과잉 감지는 추적한다. 7단계 미시작.

## 2026-12-13 · 6단계 Chat 재인수 · 빌더 인계

e762408에서 e3f5a2a까지 [변경별 결과와 검토 공백](HARNESS_STAGE6_CHAT_RESULTS.md)을 기록했다. 구독 CLI 격리 c05 후보 447d5c5는 영어 값 보존과 A/B PASS를 확인하고 통합 대기 상태로 보존했다. 외부 요청은 무효과였다. 0930ddc의 개발 full 1회 중 지연 수집 1건 실패를 국소 교정해 지정 검사와 중단된 build·fuzz·smoke를 통과했다. 구조 검토 1/3의 인용 없는 범위·정정 재확인·채널 답글과 승인 연결을 추가 검증했다. 로그는 저장소 밖 ~/.dev-automation/feedback12/chat6에 있다. 미추적 사용자 초안과 설치본을 유지하고 독립 검토에 인계한다.

## 2026-12-14 · 6단계 구조 검토 2/3 종료 교정

2ca820f, fb0964a, e8d7b25, b6b27f2. [종료 및 보존 복구 근거](HARNESS_STAGE6_CHAT_RESULTS.md)를 추가했다. 원본 Run c8384fa8e8a92a0a8412222131d0deea와 후보 11f7284를 보존했다. 지정 race 검사와 복사본의 독립 복원 통과. 원본 재시도와 운영 전환은 실행하지 않았다. 3/3은 검토 스레드에서 해당 경계만 확인한다.

### 2026-12-14 · 독립 리뷰 3/3

b6b27f2 개발·격리 인수 통과, 설치본 eced85c 운영 전환 대기. [재인수 결과](HARNESS_STAGE6_CHAT_RESULTS.md) 마지막 절 참조. 7단계 미개시.

### 2026-12-14 · 7-1 자기 개발 직전 기준

운영 A의 f229cba 조회와 재기동을 확인했다. 95c1281에서 관리형 제출 명세의 중첩 허용을 교정했다. [체크포인트](HARNESS_STAGE7_CHECKPOINT.md)의 준비본과 조회 운영을 분리한다. 실제 검증 결과는 준비본의 checkpoint.json과 로그를 대조한다. 7-2는 사용자 입회 전까지 대기한다.

### 2026-12-14 · 7단계 첫 순환 후 교정

`codex/stage7-debug-usage`의 9657332부터 ae4e356까지 [재실행 기준](HARNESS_STAGE7_EXECUTION_DECISIONS.md)에 따라 교정했다. [빌더 결과](HARNESS_STAGE7_BUILDER_RESULTS.md)에 중간 이력 유출과 고정 OID 복원 반례, 검사 대상별 기록과 한계를 남겼다. 가이드 독립 검증 대기 중이며 다음 실제 순환과 운영 적용은 수행하지 않았다.
