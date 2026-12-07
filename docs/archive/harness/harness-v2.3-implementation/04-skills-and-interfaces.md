> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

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

## 3. 기존 스킬과 reference

dev는 draft를 포함하고 prod는 official만 선택한다. 섹션 등급 표기가 없는 기존 공식 스킬은 필수 내용이 없다고 추정하지 않는다. 초기에는 본문 전체를 보수적으로 필수로 취급하고, 예산에 안 맞으면 조합/작업 재구성을 요청한다. 공식 스킬을 이 구현 작업에서 무단 개정하지 않는다.

reference는 skill root 내부의 canonical 경로만 허용한다. `..`, 절대경로, symlink 탈출을 차단한다. bundle의 reference ID가 지목한 버전의 내용을 제공한다. 원본이 바뀌었는데 최신 파일을 대신 반환하지 않는다. 필요한 content를 snapshot하거나 hash가 맞는 버전을 읽지 못하면 unavailable이다.

스냅샷 원본은 Core가 고정한 계약이다. 시작 때 push한 내용과 managed rd_guide가 pull한 내용은 같은 contract hash를 가리킨다. 수신 확인을 규칙 준수 증거로 쓰지 않는다.

## 4. 다섯 출입구와 모드

| 출입구 | assist | managed |
|---|---|---|
| guide | 현재 프로필에 맞는 안내 bundle | 현재 Attempt 계약 조회 |
| read | catalog/reference, 권한 있는 Run/receipt 상태 | 현재 계약 reference, 허용된 자기 실행 상태 |
| check | 승인된 프로젝트 검사 요청, 경로/실행 한도 확인 | 현재 계약의 검사 요청; advisory 결과 |
| submit | 새 사용자 목표 접수 | 현재 Attempt 제출 receipt |
| report | 도구·스킬·하네스 제보 | 현재 Attempt와 증거를 연결한 제보 |

mode는 인증 문맥과 토큰으로 검증한다. body에 `assist=true`라고 썼다고 managed 제한을 우회할 수 없다. 승인·취소·재개는 사용자/운영 API이며 worker 도구에 사용자 권한으로 노출하지 않는다.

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

## 6. 조립과 최소 운영

CLI 로컬 guide/read는 SkillProvider만 연결할 수 있다. 이 경우 check/submit·managed 상태 전이는 `kernel_unavailable`다. 5개 출입구 이름은 유지하고 지원 capability를 명확히 표시한다. 성공 stub은 없다.

stdio MCP는 스킬 조회 전용으로 시작하거나 활성 daemon의 API proxy로 연결한다. 실행 가능 MCP마다 별도의 DB/dispatcher를 띄우지 않는다. HTTP와 MCP는 임의 cwd의 설정을 trusted 검사 정의로 채택하지 않는다. 프로젝트 등록 경계에서 확인한 설정을 사용한다.

공식 MCP SDK는 `internal/mcp`에 격리하고 dependency guard를 복원한다. SDK의 구체 메서드·버전은 구현 시 공식 문서와 선택한 버전에 맞춘다. 이 상세안은 프로토콜을 수작업 재구현하라는 지시가 아니다.

## 7. 구현 Slice와 인수

| Slice | 작업 | 인수 |
|---|---|---|
| I04-S1 | parser/filter/ranking | dev/prod·project/stack·동점 결정론, 수동 index 없음 |
| I04-S2 | bundle/reference snapshot | 필수 누락·budget 초과·symlink 탈출·읽기 중 변경 거부 |
| I04-S3 | API DTO·mode·권한 | worker의 승인/다른 Run/새 접수 차단, stale token |
| I04-S4 | CLI/HTTP/MCP 동일 service | 5개 출입구 contract test, 오류 매핑·receipt 의미 동일 |
| I04-S5 | check/submit 커널 연결 | T04/T18 assist 공간 충돌·중복 제출·기존 payload 전달 |

frontmatter 검사·스킬 회귀는 fixture를 사용한다. 실제 스킬을 개정했다면 저장소 규칙대로 `node scripts/validate-skills.mjs`를 실행한다. 이 단위 자체는 스킬 개정을 요구하지 않는다.
