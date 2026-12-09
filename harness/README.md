# 하네스 V2.4 구현

V1 제거 후 V2.4를 Go로 구현 중입니다. SQLite 커널·공통 실행권·실제 로컬 CLI·증거/검증·고정 stable 조회·Run worktree와 보존/후처리를 연결했습니다. macOS daemon의 inquiry와 quick/development workflow는 계획·Slice·검증·유한 복구·로컬 통합/정리 시나리오를 통과했습니다. 검증 후보의 승인 Sync, PR 연결/승인 draft 생성, acceptance 게시와 선언 검사 관측까지 구현했습니다. 서버 보호 qualification·최초 PR-ready/merged 목표·실제 원격 병합·채널 연결은 진행 전이므로 운영 가능한 전체 시스템 완료를 뜻하지 않습니다. 상세 완료 근거와 남은 작업은 [진행 기록](../docs/HARNESS_IMPLEMENTATION_PROGRESS.md)에 있습니다.

## 현재 CLI

저장소 루트에서:

```bash
go -C harness build -o /tmp/rd-harness ./cmd/rd-harness
/tmp/rd-harness guide --skills-root "$PWD/skills" <<'JSON'
{"schema_version":"v2","guide":{"role":"implementer","channel":"dev","required_ids":["impl-design-driven"],"context_budget_bytes":16384}}
JSON
/tmp/rd-harness read --skills-root "$PWD/skills" <<'JSON'
{"schema_version":"v2","read":{"resource_type":"catalog"}}
JSON
```

`--request FILE` 또는 기본 stdin으로 JSON을 전달합니다. guide 결과의 `preview=true`는 현재 checkout의 미승인 preview라는 뜻입니다. managed 실행의 활성 스냅샷으로 사용됐다는 뜻이 아닙니다. 필수 내용은 예산을 넘으면 오류이며 자동으로 자르지 않습니다. 같은 bundle ID의 reference는 해당 bytes에만 연결됩니다.

endpoint 없는 standalone의 `check/submit/report`는 `kernel_unavailable`, 종료 코드 2입니다. `--endpoint` 또는 `RD_ENDPOINT`가 있으면 등록된 loopback daemon으로 전달합니다. `--token-env`(기본 `RD_OPERATOR_TOKEN`)는 토큰 값이 아닌 환경 변수 이름입니다. worker 환경의 `RD_ATTEMPT_TOKEN`이 있으면 operator 토큰으로 대체하지 않습니다. standalone 조회는 DB나 dispatcher를 열지 않습니다. runtime 상태·증거·인증은 저장소 밖에 두며 구버전 운영 DB를 자동으로 열거나 이전하지 않습니다.

## 복구·참조 기준

- 제거 직전 전체 스냅샷: `03e7be3aad9c7b19617c488947050a5571d0e7fb`
- 기존 구현 검토 기준: `e73e542923809ede5ec9fb545e2250670a7ab092`

필요한 구버전 기능은 해당 커밋에서 읽고 새 계약에 맞게 이식합니다. 별도 `legacy/` 소스 복사본은 두지 않습니다. 예:

```bash
git show 03e7be3:harness/internal/runner/runner.go
git show 03e7be3:harness/internal/core/engine_test.go
```

## V1 제거 시점의 보존 기록

| 구분 | 내용 |
|---|---|
| 제거 | `cmd/`, `internal/`의 모든 Go 소스·테스트, 기존 코어·큐·DB migration·CLI·MCP·프로토콜·채널·실행기·스킬 공급 구현 |
| 제거 | 구버전 시크릿 설정 예제, 의존성 목록과 `go.sum`, 구버전 채팅·큐 전용 smoke |
| 보존 | Go 모듈 경로·언어 버전, 일반 린트·MCP SDK 격리·프로세스 실행 경계 규칙 |
| 보존 | 중앙 스킬·작성 규범·ADR·설계 문서, Git 훅과 저장소 검증 명령 |
| 별도 작업 | 새 커널·실제 실행기·데이터 이전·운영 전환·채널 연결 |

`~/.dev-automation/`의 운영 바이너리·DB·실행 증거·인증 파일은 수정하거나 삭제하지 않았습니다. 진행 중인 구버전 Run을 새 상태로 자동 재개하지 않습니다.

## 새 구현에 가져올 인수 사례

아래 v1 파일 경로는 위 기준 커밋의 경로입니다. 기존 테스트의 구조나 기대값 전체를 복원하라는 뜻은 아닙니다.

| 인수 사례 | v1 참고 파일 | v2에서 확인할 보장 |
|---|---|---|
| A/B 독립 평가와 Fan-in | `internal/core/engine_test.go` | 독립 평가가 모두 끝나고 유효한 판정·증거가 있어야 진행 |
| 스킬 선교정 | `internal/core/engine_test.go` | 스킬 결함 교정·승인 전에 작업 교정을 재개하지 않음 |
| 평가 중 변경 검출 | `internal/core/engine_test.go`, `internal/runner/runner_test.go` | 이미 변경된 파일·새 파일도 평가 범위에 포함하고 대상 스냅샷을 고정 |
| 저장소 동시 쓰기 | `internal/core/engine_test.go`, `internal/core/queue_worker_test.go` | Run·채널·검사 경로가 같은 writer 소유권 사용 |
| 취소와 재시작 | `internal/core/queue_worker_test.go`, `internal/store/store_chat_test.go` | 늦은 결과가 취소를 덮지 않고, 이전 writer 확인 전 새 실행 금지 |
| 쓰기 경계 | `internal/executor/executor_test.go`, `internal/core/engine_test.go` | 스킬 교정은 `skills/`만 변경; 이미 dirty인 보호 파일도 검사 |
| 프로세스 종료·사용량 | `internal/runner/runner_test.go`, `internal/executor/*_test.go` | 시간 초과·취소·자식 프로세스 종료, 관측 가능한 사용량 보존 |
| 스킬 공급 | `internal/skillset/skillset_test.go` | dev/prod·프로젝트·스택 필터, 경로 탈출 차단, 필수 규칙 누락 방지 |
| MCP·HTTP | `internal/mcp/server_test.go`, `internal/protocol/*_test.go` | 공식 SDK 연결과 오류 전달, 공통 커널 권한 경계 |

새 반례도 추가해야 합니다: 필수 검사 미설정, 판정 필드 누락, 증거 저장 실패, 오래된 Attempt/revision 제출, 검사 설정 변조, 같은 멱등 키의 다른 입력. 모두 성공으로 진행하지 못해야 합니다. 기존 `TestRunChecksWithOpenUnverified`의 `AllPassed=true` 기대값과 큐의 fast 검사만으로 완료하는 동작은 계승하지 않습니다.

## 검증 계약

검사 범위와 횟수는 [리뷰 정책](../skills/eval-checkpoint-review/SKILL.md), 테스트 작성 기준은 [요구 기반 테스트](../skills/test-spec-driven/SKILL.md)를 따릅니다.

- 작은 커밋: `bash scripts/verify-go.sh staged`의 직접 변경 기계 검사.
- 개발 중 기능 checkpoint: `bash scripts/verify-go.sh checkpoint <package> <Test-expression> [race]`. `'^TestParent$/^Subcase$'`처럼 Go의 하위 테스트 선택도 지원하며 실제 빈 선택은 실패합니다. 부모 전체를 먼저 실행하지 않습니다. 무관한 패키지를 실행하지 않습니다.
- 전체 개발 종료: `full` 1회. 전체 lint/vet·경계 반례·race·build·관련 fuzz·실제 바이너리 smoke를 포함합니다.
- 개발 완료 후 독립 검증: 요구·운영 시나리오와 기존 근거를 확인하고 목적/환경에 따라 full을 수행할 수 있습니다. 교정 확인은 부분 검사를 기본으로 합니다.
- pre-push의 기본은 보호 ref 확인입니다. 명시 `RD_PUSH_VERIFY=independent-full`/`RD_PUSH_VERIFY_REASON`만 full을 호출하며 기본 push 통과가 release 검증 완료는 아닙니다.
- `audit`는 별도 감사 목적의 명령입니다. 내부 full과 이미 수행한 검증의 중복을 확인합니다. 도구 미설치는 미실행으로 표시합니다.
- 스킬 validator는 Go `rd-harness validate-skills`이며 개발용 래퍼는 `bash scripts/validate-skills.sh`입니다. smoke/fixture는 운영 runtime을 변경하지 않습니다.

현재 구현 기준은 [V2.4 설계](../docs/HARNESS_V2_4_DESIGN.md)와 [상세 구현 오버뷰](../docs/harness-v2.4-implementation/README.md)입니다. 과도기 제안은 [보관 목록](../docs/archive/harness/README.md)으로 이동했습니다. 스냅샷의 테스트는 새 기준에 맞는 인수 사례만 이식하며 구버전 정책을 복원하지 않습니다.

### Go MCP standalone preview

`rd-harness mcp --skills-root /absolute/path/to/skills` serves `rd_guide`, `rd_read`, `rd_check`, `rd_submit`, and `rd_report` over stdio using the [official Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk), pinned to v1.9.1. Only guide/read preview is currently enabled; the remaining operations return `kernel_unavailable`. A worker token never downgrades to preview. The process owns no SQLite store or dispatcher. stdout is protocol-only and diagnostics go to stderr.

### 인증된 daemon client와 사용자 제어

`guide/read/check/submit/report --endpoint <loopback URL> --request <JSON>`와 `mcp --endpoint <loopback URL>`는 같은 HTTP API를 사용하며 로컬 SQLite를 열지 않습니다. `run status|cancel|answer`는 별도 사용자 제어 경로이며 worker 환경에서는 거부됩니다. macOS의 `serve --config FILE`은 OS singleton·SQLite·실제 adapter·시작 복구·HTTP/dispatcher·종료 회수를 조립합니다. 임시 runtime에서 인증 요청과 시작 실패/종료 시 잠금 반환을 검증했습니다.

managed API는 원문을 보존하는 사용자 submit·Run 조회/제어, 현재 Attempt 권한의 worker bundle/check/submit과 report 제보를 연결했습니다. 사용자 승인과 worker 실행 제출은 같은 권한으로 취급하지 않으며, 미지원 응답을 성공으로 해석하지 않습니다. 요청은 1 MiB, 응답 wrapper는 최대 4 MiB이며 JSON 중복·키 alias·깊이 제한은 동일하게 적용합니다. redirect에 인증을 재전달하지 않습니다.

### macOS daemon 시작과 제한

`rd-harness serve --config <absolute JSON file>`은 설정의 `token_env`로 운영자 토큰을 읽습니다. 설정 계약은 `internal/app/runtime_config.go`이며 runtime 경로는 저장소 밖의 별도 0700 디렉터리여야 합니다. 등록된 Codex CLI의 `--version` 및 `exec --help`를 비용 없는 subprocess로 확인한 뒤 설정의 모델/effort 목록을 사용합니다. 이 확인은 모델 접근 권한이나 유료 추론의 성공을 증명하지 않습니다.

시작 시 미완료 실행을 회수하고 HTTP/dispatcher를 엽니다. 종료 신호는 새 발급을 중단하고 실행을 회수하며, 사용자 취소 의도를 만들지 않습니다. 기한 내 종료/증거를 확인하지 못하면 DB에 기존 의도와 상태를 남겨 다음 시작에 복구합니다. 스킬 preview는 이 daemon을 요구하지 않습니다.

프로젝트 등록과 skills/settings 활성화 후 goal=answer 요청은 자동 조회 경로로 진행합니다. 지원하는 변경 workflow는 validated와 synced 목표를 계획·실행하며 synced는 로컬 검증 후 별도 전송 승인을 기다립니다. pr_ready/merged 자동 완료는 아직 지원하지 않으며 조회나 validated로 목표를 낮추지 않습니다. 일반 운영 전환·기존 DB 이전은 별도 작업입니다. 초기 macOS 외 `serve`는 명시 미지원입니다.

### 운영자 bootstrap

`admin register-project|register-sync-remote|register-pr-repository|import-skills|import-settings|activate --endpoint <URL> --request <JSON>`은 `/v1/admin/...`를 사용합니다. `admin import-skills --skills-root <local skills>`는 catalog를 검증해 bytes만 업로드합니다. import 반환값은 content hash 기반 snapshot 참조이며, 별도 `activate`의 `approval_ref`, `reason`, `expected_generation`이 있어야 실행 기준으로 활성화됩니다. 기존 Run의 고정 참조는 변경되지 않습니다.

`admin register-sync-remote`는 `sync_remote: {id, project_id, endpoint, stable_ref}`를 project owner/operator 권한으로 불변 등록합니다. Git remote 설정을 수정하거나 전송을 승인하지 않습니다. `run sync`는 완료된 validated Run에 별도 `sync: {command_id, expected_run_version, remote_id, candidate_oid, reason}` 승인을 받아 정확한 후보를 `refs/heads/codex/<run_id>`에 한 번 전송합니다. 등록 stable에는 직접 push하지 않습니다. `run sync_status`는 원장/실제 관측을, `run cancel_sync`는 current `version`으로 발송 전 취소를 제공합니다. worker token은 이 명령들을 사용할 수 없습니다.

완료된 validated Run의 사후 Sync는 기존 goal을 바꾸지 않습니다. 최초 synced 요청은 로컬 검증 후 sync_approval에서 소유자 승인을 기다리고, 정확한 후보의 전송 확인 후 같은 Run을 완료합니다. 첫 전송은 credential-free HTTPS/절대 local endpoint로 한정하며 SSH/자격 공급·보호 브랜치 인수는 후속입니다. unknown은 재시작 복구 또는 소유자의 `run observe_sync|observe_integration`으로 읽기 관측하고 자동 재발송하지 않습니다. 재관측 JSON은 `reobserve: {command_id, expected_run_version, reason}`이며 한 명령은 관측 한 번만 허용합니다. 같은 ID 재전송은 기회를 늘리지 않습니다. 상세 계약은 [I07](../docs/harness-v2.4-implementation/07-git-integration.md)입니다.

알려진 GitHub PR 읽기는 선택적 runtime `pr_provider: {provider: "github", token_env: "HARNESS_GITHUB_TOKEN"}`로 활성화합니다. operator/worker/check 환경 참조와 분리하며 명시한 token 값이 없으면 시작을 거부합니다. `token_env` 생략은 공개 저장소 무인증 읽기입니다. Git push 인증에는 자동 사용하지 않습니다.

`admin register-pr-repository`의 `pr_repository`에는 `{project_id, remote_id, repository: {provider: "github", host: "github.com", id: "숫자 repository ID", owner, name}}`를 넣습니다. 기존 SyncRemote의 GitHub HTTPS endpoint와 일치해야 합니다. 등록은 PR 생성/병합 승인이 아닙니다. `run observe_pr`는 `pr_observe: {command_id, expected_run_version, remote_id, number, reason}`으로 기존 PR을 검증 후보에 연결하거나 후속 사실을 관측합니다. 첫 연결은 정확한 candidate/head repo/work branch/base target을 확인합니다. `run pr_history`는 선택적 `pr_history: {after_sequence}`로 저장 이력을 최대 100개씩 읽습니다. 공통 외피는 `schema_version: "v2", run_id`입니다. 같은 성공 명령은 재조회 없이 기존 receipt를 반환합니다.

관측의 `head_matches_candidate`/`base_matches_target`는 해당 값의 일치 여부이며 보호 정책·통합 검사 PASS가 아닙니다. PR closed·test merge SHA를 actual merge로 바꾸지 않고, 늦은 병합 OID도 원래 Run 완료 결과와 별도 보존합니다. 승인된 acceptance 게시와 선언 검사 집합 관측은 아래 계약을 따릅니다. 실제 merged PR의 commit/tree/부모와 검증 후보가 일치하면 기존 보존·정리 작업을 재개합니다. 지원하지 못하는 관계는 관측과 branch를 보존합니다. 서버 보호 종합 판정·병합 실행·최초 merged 목표는 아직 미지원입니다. 확인 범위와 정리 조건은 [I07](../docs/harness-v2.4-implementation/07-git-integration.md)·[I13](../docs/harness-v2.4-implementation/13-post-run-finalization.md)을 따릅니다.

`run create_pr`는 `pr_create: {command_id, expected_run_version, remote_id, candidate_oid, title, body, reason}`으로 검증 완료 후보의 draft PR 생성만 승인합니다. 원격 작업 branch가 이미 해당 OID를 가리켜야 하며 자동 push를 추가하지 않습니다. `run pr_creation_status`로 상태를 읽고 발송 전에는 `run cancel_pr_creation`과 현재 `version`으로 취소합니다. 불명 결과는 재발송 없이 재시작 복구 또는 `run observe_pr_creation`의 단발 `reobserve` 승인으로 조회합니다. 같은 명령 재전송은 실행/조회 횟수를 늘리지 않습니다. 생성 성공은 보호 정책이나 merge/정리 승인이 아닙니다. 이 경로는 선택적 GitHub provider에 연결되며 실제 운영 PR 인수는 별도입니다.


등록 요청은 `{"schema_version":"v2","project":{"id":"example","repo_id":"repo","repo_path":"/absolute/repo","stable_ref":"refs/heads/main"}}` 형태입니다. 현재 daemon의 workspace root를 사용하며 다른 provider root는 미지원입니다. 운영자 인증만 허용하고 worker나 MCP 도구에 관리 권한을 추가하지 않습니다. 각 요청은 기존 1 MiB 전송 한도를 지키며 큰 catalog는 묵시적으로 잘라서 가져오지 않습니다.


### 자동 조회와 결과 전달

`default_grade`는 runtime 설정의 선택 항목이며 생략 시 `standard`입니다. 승인된 settings에 해당 workflow/grade가 실제로 있어야 합니다. 다른 등급으로 조용히 대체하지 않으며 역할별 model/effort·스킬·시간/호출 한도는 승인 snapshot에서 고정됩니다.

`submit`의 goal=answer는 등록한 stable ref의 OID를 고정하고 프로젝트 공통 조회 공간을 예약해 같은 커널에서 실행합니다. 별도 분류 모델이나 코드 A/B를 호출하지 않습니다. 준비된 source가 있으면 도중 branch 전진으로 바꾸지 않습니다. `read`의 `resource_type=result`, `run_id`는 완료된 자신의 Run의 답변과 source/ref/OID를 돌려줍니다. 임의 artifact ID로 다른 증거를 읽는 API가 아닙니다.

변경 workflow의 자동 계획과 unsupported/evidence 대기에서의 명시적 재계획은 후속 범위입니다. 현재 이 대기는 status로 확인하고 같은 Run을 cancel할 수 있습니다. 입력 원문·목표·기존 신뢰 snapshot을 새 접수로 대체하지 않습니다.


`admin triage-feedback|review-finding|read-finding|finding-history|propose-improvement|read-proposal`은 기존 `--endpoint`, `--request` 경로로 제보 조사와 개선 제안을 관리합니다. JSON은 `{"schema_version":"v2","evolution":{"id":"<feedback-or-finding-id>"}}` 형식이며, 검토/제안에는 각각 `review`/`proposal`이 필요합니다. owner/operator만 검토하고 worker는 제보만 할 수 있습니다. 검토 이력과 제안은 실행·스킬 발행 승인이 아닙니다. 필드와 전이 계약은 [I09](../docs/harness-v2.4-implementation/09-evolution.md)에 있습니다.


`admin create-case|read-case|related-cases`는 명시적으로 정제한 입력·기대값과 원래 실행의 출처를 보관합니다. `create-case`에는 `evolution.project_id`와 `evolution.case`를, 관련 사례 조회에는 Proposal `id`를 사용합니다. `prepare-replay`는 실행 환경을 아직 조립하지 않아 `unsupported`를 반환하며 새 AI 작업을 시작하지 않습니다.

`admin create-replay-plan|read-replay-plan`은 선택 Case·사례별 반복/허용 오차·전후 모델/스킬/정책/환경 조건·호출/시간/선택 금액 한도를 고정합니다. 생성은 `evolution.project_id`와 `evolution.replay_plan`, 조회는 계획 `evolution.id`를 사용합니다. 기대값은 저장된 Case에서만 가져옵니다. 계획 저장은 실행/예산/발행 승인이 아니며 실제 Replay 실행은 아직 지원하지 않습니다. 상세 계약은 [I09](../docs/harness-v2.4-implementation/09-evolution.md)를 따릅니다.


공통 `submit`의 선택 `budget_parent: {run_id, expected_version, reason}`은 동일 owner가 하위 작업의 비용을 원래 목표에 귀속시키는 명시 승인입니다. 각 발급/회수는 양쪽 호출·시간 한도를 함께 예약/정산하고 `read budget.parent`로 부모 한도를 표시합니다. 자식 한도 증액만으로 부모 한도를 우회할 수 없습니다. 부모 취소는 자식도 기존 Stop/Collect 경로로 중단하되 이미 완료된 부모 결과는 유지합니다. 첫 버전은 한 단계 연결을 지원하며 자동 Replay/개선 실행을 시작하는 옵션은 아닙니다.

명시적인 개선 후보 작업은 같은 `submit`에 `improvement: {proposal_id, reason}`, `budget_parent`, `goal: "validated"`, 정확한 파일 목록의 `routing`을 함께 제공합니다. operator/양쪽 프로젝트 owner·현재 확정 Finding·상위 목표 연결을 확인해 저장된 제안에서 승인 snapshot을 만듭니다. 작은 skill 후보는 quick-code, control 후보는 dev-feature이며 원래 비용 한도와 제안 호출 상한을 함께 적용합니다. 현재 `director` 개정 역할의 필수 `ops-skill-evolution` bundle과 required `skill-validation` check(`skills.validate`에 승인된 Go rd-harness 바이너리 등록, args `["validate-skills", "--skills-root", "skills"]`)가 없는 settings는 실행하지 않습니다. 후보 검증과 발행은 다르며 개선 Run의 일반 로컬 FF는 지원하지 않습니다. 관련 사례 재생·발행·활성화는 후속 구현입니다. [상세 승인·실행 경계](../docs/harness-v2.4-implementation/09-evolution.md)를 참고하세요.

`run resume_skill_review`는 현재 `skill_review` 대기 Run의 원인 판단이 교정됐을 때만 최신 `version`으로 재개합니다. status의 `skill_review`에 현재 확정 원인이 표시되며 하나라도 남아 있으면 HTTP 409 `skill_review_required`입니다. 검증 후보 PASS나 예산 증액은 이 대기를 해제하지 않습니다. 실제 스킬 교정 발행을 수락하고 새 revision으로 재개하는 경로는 후속 구현입니다.


프로젝트 원격 인수 요구는 `admin set-integration-policy`로 버전 관리합니다. `integration_policy`에 command/project/remote ID, `expected_revision`(최초 0), reason과 definition을 전달합니다. definition은 `requested_baseline_mode`, `approval_policy: owner_exact_candidate`, `merge_strategy`, `required_checks: [{name, app_id}]`, 선택적 `acceptance_check`입니다. enforced 요청에는 정확한 App 출처의 acceptance 검사가 필요합니다. `admin read-integration-policy`의 `integration_policy_query`로 최신( revision 0 ) 또는 과거 선언을 읽습니다. 정책 선언만으로 서버 보호·게시·병합 권한이 생기지 않습니다. 상세 필드와 경계는 [I07 §2.3](../docs/harness-v2.4-implementation/07-git-integration.md)을 참고하세요.

검증된 후보의 승인된 검사 게시에는 `run publish_acceptance`의 `acceptance: {command_id, expected_run_version, remote_id, candidate_oid, base_oid, policy_revision, policy_hash, reason}`을 사용합니다. 실제 final 증거·현재 PR·base 포함 관계·정책을 대조한 daemon만 고정 acceptance 결과를 게시합니다. `acceptance_status`는 기록 조회, `cancel_acceptance`는 현재 version으로 발송 전 취소, `observe_acceptance`는 기존 reobserve 형식의 단발 읽기 복구입니다. 응답 유실은 자동 재발송하지 않습니다. 게시 성공은 현재 서버 보호/전체 required-check 충족/PR-ready/merge 완료가 아닙니다. [I07 §5.1](../docs/harness-v2.4-implementation/07-git-integration.md)에 범위와 제한을 명시했습니다.

`run observe_checks`는 같은 고정 후보·base·정책 필드를 `check_coverage`에 넣어 선언된 head 검사 집합을 명시 조회합니다. `run check_observation`의 `check_observation: {command_id}`는 저장된 당시 receipt를 읽습니다. 누락/진행 중/실패/출처 불명과 조회 중 정책·대상 변경을 구분하며 게시·Run 실행을 반복하지 않습니다. `requirements_satisfied`는 선언한 head 검사에만 해당하고 서버 보호나 PR-ready/merge 완료가 아닙니다. Actions 출처 확인에는 Actions read 권한이 추가로 필요하며 [I07의 현재 지원 범위](../docs/harness-v2.4-implementation/07-git-integration.md)를 따릅니다.

owner/operator는 `run observe_server_checks`에 같은 `check_coverage`를 전달해 enforced 정책의 서버 필수 status-check 목록·실제 head/test-merge 대상·동명 status까지 명시 조회할 수 있습니다. scope는 `policy_and_server_status_checks`이며 기존 `check_observation`으로 읽습니다. 최대 60초 수집/5초 저장이고 해당 HTTP action에만 70초 응답 한도를 사용합니다. 일반 head 조회의 비용은 늘리지 않습니다. 다른 서버 규칙·사람의 merge 승인까지 완료한 판정은 아니며, HEAD acceptance를 test merge 검사로 재사용하지 않습니다. 저장 실패/미지원 출처/대상 변화는 성공이나 자동 재발송으로 바뀌지 않습니다.

### 보호 설정의 명시 관측

`admin observe-protection`은 `protection_observe: {command_id, project_id, remote_id, policy_revision, policy_hash, reason}`으로 현재 승인 정책과 서버의 classic/active ruleset 사실을 함께 저장합니다. owner/operator 권한과 선택적 `pr_provider`가 필요하며 작업 Run이나 원격 쓰기를 만들지 않습니다. `admin read-protection`은 `protection_observation: {project_id, remote_id, command_id}`로 당시 receipt를 읽습니다.

`sources_consistent`는 수집한 출처/규칙의 일치이며 보호 완료·병합 가능을 뜻하지 않습니다. 숨겨진 bypass 정보는 null로 남고, 조회 중 정책 변경은 `basis_current=false`, 일부 조회 실패는 실제 부분 사실과 failure code로 보존합니다. 동일 명령 replay는 재조회하지 않습니다. 상세 한도·미확인·후속 qualification 경계는 [I07](../docs/harness-v2.4-implementation/07-git-integration.md)에 있습니다.

새 보호 관측에는 `baseline_assessment`가 포함됩니다. `confirmed`는 우회 없는 PR 경유·ref 보호·신뢰한 strict 검사라는 최소 서버 구조를 당시 확인했다는 뜻이며, 특정 PR의 병합 가능이나 현재 보호 완료를 보장하지 않습니다. off/manual은 `not_requested`로 유지합니다. 실패한 독립 계층을 보존하면서 다른 확인된 계층의 보장을 조합할 수 있고, 과거 receipt를 읽을 때 새 평가로 덮지 않습니다. 세부 조건은 [I07의 구조 판정](../docs/harness-v2.4-implementation/07-git-integration.md)을 따릅니다.

`required_checks`는 선언 밖의 서버 요구까지 포함한 required_status_checks 목록입니다. `complete`는 목록 수집 완료이며 검사 성공이 아닙니다. 계층 누락/권한 불명/미해석 조건은 `incomplete`, off/manual은 `not_requested`입니다. 다른 종류의 ruleset 요구는 `other_rules`에 남기며 이후 PR 인수에서 별도 확인해야 합니다. 기존 기록을 읽을 때 없던 목록을 새로 만들지 않습니다.

`admin set-channel-binding`/`read-channel-binding`으로 정확한 채널 계정·대화방·외부 사용자와 소유 프로젝트의 연결을 버전 관리합니다. 인증된 운영자나 신뢰 gateway는 `admin receive-channel-goal`로 원문·payload·첨부·reply 참조와 고정 binding revision을 공통 접수에 전달할 수 있습니다. 중복 수신은 같은 Run/receipt를 반환하고 binding 해제나 저장 실패를 접수 성공으로 바꾸지 않습니다. 이 관리 API는 공개 Telegram webhook이나 실서비스 채널 인증이 아닙니다. 현재 명령/한도와 후속 channel 기능은 [I10](../docs/harness-v2.4-implementation/10-channels-and-operations.md)에 있습니다.

기존 Run의 답변·취소는 `admin receive-channel-control`의 `channel_control`로 전달합니다. 현재 binding revision, Run ID/version과 action을 지정하고 answer에는 해당 Decision ID·자유 답변을 넣습니다. reply_to만으로 대상을 추론하지 않습니다. goal/control은 메시지 중복 원장을 공유하고, receipt 저장 실패면 상태 변경도 rollback합니다. 취소 접수의 stopping과 실제 종료를 구분하며, receipt의 결과 상태는 당시 snapshot입니다.


`run events`는 `events: {after_sequence: 0}`와 Run ID를 받아 owner 권한의 100개 metadata page를 반환합니다. `GET /v1/events?run_id=...&after=...`는 같은 Bearer 인증으로 SSE를 제공하며 재연결 시 `Last-Event-ID`를 우선합니다. payload/로그는 전송하지 않고, 연결 종료·데몬 구독 drain은 Run 취소가 아닙니다. 한 연결은 최대 5분이며 마지막 처리 sequence로 다시 연결합니다. [I10 이벤트 계약](../docs/harness-v2.4-implementation/10-channels-and-operations.md#10-제한된-run-이벤트-조회와-sse-재연결)을 참고하세요.


알림 발신 원장은 `admin prepare-channel-delivery|read-channel-delivery|begin-channel-delivery|record-channel-delivery|recover-channel-delivery|cancel-channel-delivery`의 `channel_delivery` payload로 관리합니다. 원래 채널 goal과 실제 Run event만 연결하며, 전송권 발급 후 응답 유실/재시작은 unknown으로 보존합니다. 선택적 dispatcher를 주입한 공통 API에서는 `dispatch-channel-delivery`로 한 번의 Send와 관측 기록을 연결할 수 있습니다. daemon의 선택적 `channel_provider: {provider: "telegram", account_id: "123", token_env: "HARNESS_TELEGRAM_TOKEN"}` 설정은 시작 시 봇 identity를 확인한 뒤 dispatcher를 연결합니다. 토큰은 operator/PR/worker/check 환경과 분리하며 설정이 없으면 unsupported입니다. `receive_enabled: true`를 함께 설정하면 명시 `/ask`·`/cancel`·`/answer` 수신을 공통 커널에 연결합니다. 기본값은 수신 비활성이며, 연속 오류/인증·poll 충돌은 수신만 멈추고 운영 로그에 사유를 남깁니다. `notify_enabled: true`는 수신 설정과 독립적으로 상태 알림을 자동 집계·발송합니다. 기본 비활성이며 오류/429/불명 발신에서는 발신 loop만 중단하고 delivery ID·대기 시간을 로그로 남깁니다. 이미 발급한 전송권은 재시작해도 재발급하지 않습니다. 현재 질문이 있으면 제한된 본문/선택지/영향과 정확한 `/answer` 명령을 안내합니다. 전체 질문은 기존 작업 상태에서 확인합니다. 등록된 발신자의 잘못된 명령/오래된 대상에는 실행하지 않았다는 안내를 같은 notify loop로 보냅니다. 미등록 발신자에게는 응답 권한을 만들지 않습니다. 거절 발신은 `admin read-channel-reply|channel-reply-history|dispatch-channel-reply|recover-channel-reply|cancel-channel-reply`의 `channel_reply` payload로 조회·조치합니다. recover는 결과 불명을 보존하며 재전송하지 않습니다. 자연어 분류는 아직 미연결입니다. 명령별 필드·상태와 후속 범위는 [I10 발신 계약](../docs/harness-v2.4-implementation/10-channels-and-operations.md#12-발신-원장과-한-번의-전송권)에 있습니다.
