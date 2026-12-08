# I00 — 공통 계약·상태·패키지

[오버뷰](README.md) · 단계 P0 · 선행: [V2.4](../HARNESS_V2_4_DESIGN.md) §4~§8 · 후속: 모든 단위

## 1. 목적과 산출물

서로 다른 구현자가 Run·Attempt·revision·판정·취소를 같은 의미로 사용하게 한다. 산출물은 `internal/domain`, `internal/ports`, 공통 오류·직렬화 규격, 상태 전이 단위 테스트다. 이 단위는 DB·CLI·모델 호출을 구현하지 않는다.

이 문서의 enum과 필드는 상세안의 공통 계약이다. 필드 추가는 가능하지만 기존 의미 변경은 이 문서와 소비 단위를 함께 갱신한다. 예제 Go는 인터페이스 형태를 설명하며 전체 컴파일 파일은 아니다.

## 2. 식별자와 revision

- opaque 문자열 ID를 사용한다. `run_id`가 최상위 목표 ID이며 `step_id`, `slice_id`, `attempt_id`, `verdict_id`, `decision_id`는 하위 기록이다. ID 자체에 상태를 인코딩하지 않는다.
- `run_version`: 상태 CAS용 단조 증가 정수. 상태 변경마다 증가한다.
- `plan_revision`: 실행 계약의 변경 번호. 단순 로그 추가·평가자 결과 도착마다 바뀌지 않는다.
- `workspace_generation`: 해당 공간 실행권의 세대. 이전 작업의 결과가 새 점유에 적용되지 않게 한다. OS 쓰기를 중단하는 장치는 아니다.
- `evaluation_batch_id`: 같은 대상·기준의 검증 주기(기계 검사와 필요한 평가 역할 묶음). A 도착으로 run_version이 바뀌어도 B를 무조건 stale로 버리지 않는다.
- `command_id`: API 명령의 멱등 키. 재전송 시 payload hash와 actor/scope를 함께 대조한다.
- SHA는 문자열 길이 40에 고정하지 않는다. 저장소 object format을 고려한 Git OID 값으로 취급한다. 파일 내용 해시는 알고리즘을 포함해 저장한다.

시간은 저장 시 UTC를 사용한다. 실행 중 시간 경과는 실행기에서 측정하고 재시작 시 저장한 기한과 대조한다. 사용자 응답 대기를 자동으로 실행 시간에 합산하지 않는다.

## 3. 상태와 결과

| 객체 | 값 | 주의 |
|---|---|---|
| Run | `intake, planning, active, waiting, stopping, done, failed, cancelled` | stopping은 종료 요청, cancelled는 종료 확인 후 결과 |
| Step | `pending, ready, running, submitting, verifying, blocked, accepted, rejected, errored, cancelled, invalidated` | 복구로 뒤쪽 결과를 사용할 수 없으면 invalidated. 기록 삭제 금지 |
| Attempt | `allocated, starting, running, stopping, collecting, exited, failed, cancelled, unknown` | exited는 프로세스 성공/종료 기록이지 Step PASS가 아님 |
| Reservation | `free, held, blocked` | identity와 현재 점유를 구분. blocked는 재사용 불가 |
| Verdict | `PASS, FAIL, ERROR, INCONCLUSIVE` | 관찰·평가 결과. 원인 분류와 별개 |
| Effect | `pending, executing, succeeded, failed, unknown, cancelled` | 실행기 시작·Sync 등 외부 효과의 상태 |
| Cleanup | `pending, running, complete, blocked, warning` | execution 자원 정리 상태; 단계/정책은 resource에 기록 |
| PostRunFinalization | `pending, running, blocked, complete` | Run terminal 이후 관리 effect 요약. Run 상태 enum에 추가하지 않음 |

Run wait reason은 `decision, approval, budget, skill_review, provider_quota, process_unknown, cleanup_required, evidence_unavailable, sync_approval, sync_failed, unsupported_workflow, integration_required` 중 하나와 구체 detail을 가진다. 재개 명령은 사유가 해소됐는지 확인한다. 상태만 active로 바꾸는 API는 없다.

Attempt는 Step에 속하고 Slice는 선택이다. planning·평가·AI inquiry도 Attempt로 비용을 기록한다. assist의 기계 검사는 사용자 목표 Run을 새로 만들지 않고 별도의 검사 operation과 actor/workspace scope로 추적한다.

Step kind는 `work | plan | gate`다. work는 변경 또는 답변 산출물, plan은 계획 artifact를 만들며 worker/planner Attempt 뒤 자신의 검증 주기로 들어간다. gate는 선행 산출물을 입력으로 받으며 worker 없이 `ready → verifying`로 간다. quick-code는 work의 내부 checks/A/B, dev-feature의 최종 full/A/B는 gate 하나의 순차 검증 주기다. 기계 검사 한 개마다 Step을 만들지 않는다. gate FAIL은 생산 Step 교정/명시적 repair work Step으로 연결하고 gate에 worker를 임의 발급하지 않는다.

`evaluation_batch_id`는 기계 검사부터 필요한 평가까지의 **검증 주기**를 식별한다. AI 역할이 없는 주기도 가능하며 필수 check/role 목록은 계약으로 정한다. Step별 round와 고정 대상·검사/역할 진행을 기록한다. 현재 주기의 각 `(batch, action kind, slot, retry ordinal)`은 유일하며 재시작은 새 주기를 만들지 않는다. 실제 교정으로 대상이 바뀌면 이전 주기를 무효화하고 새 round를 연다.

자동 복구 준비는 같은 Run의 `waiting/recovery`로 표시하고 사람 결정 대기인 `waiting/decision`과 구분한다. 전자는 기존 dispatcher가 이어갈 내부 준비 의도이며 새 큐/worker가 아니다. 준비 완료는 비용 보존형 revision 활성화, 한도/증거/source 등 준비 실패는 사유 event와 decision 대기로 한 번 전환한다. 사람 결정 대기를 polling만으로 recovery로 되돌리지 않는다. 취소는 두 대기 모두에서 우선하며 상태/실행권을 복구하지 않는다.

## 4. 목표와 결과물 계약

```go
type CompletionGoal string // answer | validated | synced | pr_ready | merged

type Run struct {
    ID, ProjectID, RepoID string
    Status RunStatus
    Version, PlanRevision int64
    Goal CompletionGoal
    WaitReason string
    CancelRequestedAt *time.Time
}

type EvaluationTarget struct {
    Kind string // commit | artifact; 정확히 한 payload만 허용
    Commit *CommitTarget
    Artifact *ArtifactTarget
}
type CommitTarget struct { RepoID, OID string }
type ArtifactTarget struct { ArtifactID, ContentHash string }

type CandidateRef struct {
    RunID, StepID string
    Target EvaluationTarget
    WorkspaceID *string // repository workspace가 없는 artifact는 nil
    PlanRevision int64
    WorkspaceGeneration *int64
    ContractHash, CheckDefinitionHash string
}
```

EvaluationTarget은 kind에 맞는 payload 하나만 허용한다. commit은 저장소 identity와 OID, artifact는 ready artifact ID와 알고리즘 포함 내용 hash를 검사한다. artifact에도 Run/Step/plan/contract 현재성은 적용하고, Workspace가 없다는 이유로 무효 입력을 허용하지 않는다.

`answer`에는 답변 artifact와 출처가 필요하다. `validated`에는 최종 인수 Verdict가 필요하다. `synced`는 지정 SHA 원격 동기화, `pr_ready`는 그 후보 PR과 필요한 인수 자료 준비, `merged`는 등록한 stable 대상의 실제 반영 확인까지 요구한다. 대상이 원격 보호 브랜치면 PR/서버 인수 조건도 필수다. 로컬 반영을 서버 보호 검증으로 보고하지 않는다. synced와 pr_ready만으로 merged를 보고하지 않는다. 배포 goal은 첫 버전에 없다.

## 5. 공통 명령 경계

명령 envelope: `command_id, actor, source, run_id?, expected_run_version?, plan_revision?, attempt_id?, workspace_generation?, payload`.

| 명령 | 호출 주체 | 필수 확인 |
|---|---|---|
| SubmitRequest | 인증된 사용자/자동화/assist | 프로젝트 접근, 멱등 키·입력 hash, 원문·첨부 |
| SetPlan | 커널/승인된 계획 조율 | 현재 상태, revision, 지원 workflow, 하한·한도 |
| ClaimReadyStep | dispatcher | 준비 상태, 의존 Step, 실행권, 예산, 취소 여부 |
| SubmitAttempt | managed worker | 현재 Attempt·계약·세대, 권한, 중복 payload; completed/needs_decision 결과 유형 |
| RecordExecution / RecordCheck / RecordEvaluation | 커널의 내부 수집기 | effect/Attempt/batch identity, 후보, 계약, 결과 스키마 |
| RequestCancel | 사용자/허용 운영자 | Run 접근·현재 상태; 반복 취소는 멱등 |
| AnswerDecision / ResumeRun | 사용자/허용 운영자 | 질문 대상·유효 범위·대기 해소; worker 불가 |
| RequestSync / ConfirmIntegration | 커널 + 해당 행동 권한 | 정확한 후보·판정·remote/branch·인수 조건 |

사용자 명령은 버전 충돌을 반환해 재조회하게 한다. 내부 결과 수집은 해당 Attempt/batch의 유효성을 확인하고 최신 Run에서 CAS를 재시도한다. 다른 평가자의 정상 도착 때문에 결과를 잃지 않는다. 취소·계약 변경·후보 변경은 stale 처리한다.

접수 성공과 결과 수락을 구분한다. SubmitAttempt는 durable receipt만 반환하며, 검증은 뒤에서 수행한다. 동일 receipt 재조회는 가능하지만 이전 토큰으로 새 행동을 수행할 수는 없다.

## 6. 권한과 계약 스냅샷

managed 권한은 caller identity와 opaque Attempt token을 분리한다. 토큰은 Run·Step·Attempt·plan_revision·workspace_generation·허용 행동·만료에 연결한다. DB에는 토큰 원문 대신 검증용 hash를 두고 일반 로그에서 제거한다. 서명만 맞는 오래된 토큰을 현재 상태 확인 없이 수락하지 않는다.

제출 후 token의 변경성 행동은 닫는다. receipt 읽기는 caller ACL과 receipt 식별로 처리한다. 종료·정리는 커널 권한으로 수행한다. 만료가 프로세스 종료를 의미하지는 않는다.

계약 스냅샷에는 workflow/version, effective plan, 사용자 인수 조건, trusted 설정 출처/revision/hash, 스킬 bundle/reference manifest, 검사 정의, 위험·승인 요건, 활성 통제 ID/버전/설정 hash, 템플릿·조립기·출력 schema 버전이 들어간다. canonical serialization 규칙과 schema_version을 정해 hash를 만든다. 자연어 지시를 결정론적으로 완전 해석한다는 뜻은 아니다.

실행 계획 확정 전에 AI 분류/계획이 필요하면 phase=bootstrap의 제한된 계획을 사용한다. 이 계획도 revision·스킬 snapshot·한도를 갖지만 변경성 작업을 허용하지 않는다. 확정된 phase=execution 계획으로 전환할 때 revision을 올린다. 상세 흐름은 I02가 소유한다.

ExecutionInputManifest는 contract_hash, 입력 snapshot 참조, 요청/실효 model·effort, adapter/version, 요청/실효 session_policy, summary 참조와 관측 한계를 가진다. 기본 session_policy는 fresh다. 고정 plan 참조와 실제 실행 차이를 연결하며 credential은 별도 주입한다. 계약 hash를 삽입한 최종 지시문은 별도 input hash를 가져 순환 참조를 피한다.

WorkerSubmission은 completed 또는 needs_decision과 역할별 보고를 가진다. needs_decision에는 질문·선택지·추천·영향·진행 참조·대상 revision이 필요하다. 진행 참조는 known HEAD(없으면 명시적 없음)·workspace/generation·dirty 관측/보존 상태를 포함하며 commit 완료를 요구하지 않는다. dirty 질문은 submission_finalize 대상이 아니다. 질문 receipt를 먼저 보존하고 종료/회수 실패는 별도 blocker로 기록한다. 답변을 받아도 blocker 해소 전 실행하지 않는다. 이는 Verdict가 아니다. ControlObservation은 통제 식별/버전·대상·observation/require_approval/block·reason·evidence·재개 조건을 가진다. 실행 오류는 별도이며 kernel이 대기/실패/교정을 선택한다. block을 전부 대기로 해석하지 않는다.

## 7. 포트와 오류 규격

```go
type OperationKey struct { RunID, AttemptID, EffectID string }
type ExecutionHandle struct { Adapter, SessionID, StartIdentity string }
type AgentExecutor interface {
    Start(context.Context, StartRequest) (StartResult, error)
    Observe(context.Context, ExecutionHandle) (Observation, error)
    Stop(context.Context, StopRequest) (StopResult, error)
    Collect(context.Context, ExecutionHandle) (ExecutionResult, error)
}
```

StartResult는 started/not_started/unknown과 핸들·남은 자원을 표현한다. error가 있었다고 무조건 실행이 시작되지 않았다고 보지 않는다. StopResult도 stopped/unknown을 구분한다. EvidenceStore, WorkspaceProvider, SkillProvider, CheckRunner, GitIntegration의 세부 계약은 담당 문서가 소유한다. 포트는 DB를 직접 갱신하지 않는다.

공통 오류 코드는 `invalid_request, unauthorized, forbidden, not_found, idempotency_conflict, stale_revision, stale_attempt, workspace_busy, budget_exhausted, unsupported_workflow, kernel_unavailable, evidence_unavailable, execution_unknown, cleanup_required, sync_conflict, provider_quota, submission_incomplete, internal_error`다. 응답에는 `code, message, retryable, run_id?, receipt_id?`가 있다. retryable은 클라이언트가 작업을 무조건 재실행하라는 뜻이 아니다. 외부 효과 불명은 조회·확인이 우선이다.

API 오류와 Verdict를 섞지 않는다. 기계 검사의 품질 FAIL은 정상 형식의 검사 결과일 수 있다. MCP 실행 장애는 tool error이며, FAIL 판정은 `verdict=FAIL`로 전달한다. 상세 매핑은 I04.

## 8. 전이와 객체 간 불변식

### 8.1 Run

| 전이 | 조건 |
|---|---|
| intake → planning | 접수 영속화, 원문·권한 확인 |
| planning → active | 실행 계획·필수 설정·사용 가능한 workflow 확정 |
| active → waiting | 실패·승인·예산 등 사유와 재개 조건 기록; 실행 중이면 먼저 정지 절차 |
| active/planning/waiting → stopping | 취소 접수, 새 작업 금지 |
| stopping → cancelled | 관리 실행 종료 확인, 필수 기록·정리 완료 |
| active → done | goal 충족, 유효한 판정/필요 승인, 미확인 작업 실행·필수 execution cleanup 없음 |
| active → planning | 계약 변경; 실행 중 자원을 먼저 정리하고 영향 결과 invalidation |
| active/planning/waiting → failed | 복구 불가/한도 소진 결정, 관리 실행 종료·필수 기록/정리 확인 |
| waiting → active/planning | 원래 대기 사유 해소, 유효 승인·한도·현재 revision |

terminal Run을 동일 명령으로 다시 active로 만들지 않는다. 후속 사용자 목표는 새 Run이며 이전 Run을 참조한다. 종료 전 재시도·복구는 기존 Run을 사용한다.

### 8.2 Step

| 전이 | 원인·같이 확인할 것 |
|---|---|
| pending → ready | 현재 계획·선행 조건·필수 입력 충족 |
| ready → running | work/plan claim tx에서 Attempt·budget·필요 reservation 발급 |
| ready → verifying | gate의 고정 입력·실행권 확인과 검증 주기 생성, worker 없음 |
| submitting → ready | completed의 마무리 요건 충족 시 next purpose=submission_finalize, reservation 유지·종전 writer 종료 확인 |
| running → submitting | 제출 receipt 또는 자발 종료 결과 회수 시작. 아직 검증 아님 |
| blocked → submitting | 동일 Attempt 회수/정리 장애 해소, writer 종료·현재 receipt 확인. 작업을 다시 실행하지 않고 후보 수집/결정 처리를 이어 감 |
| submitting → verifying | 종료·회수·필수 정리, 후보/보고 유효. 같은 tx에서 검증 주기/필수 행동 확정, 필요한 reservation 유지 |
| running/submitting/verifying → blocked | decision/quota/증거 등 대기 사유 기록. 살아 있는 Attempt는 정지·회수, 결과 불명은 공간 blocked |
| verifying → accepted/rejected/errored | 현재 후보의 유효 판정. PASS/FAIL/ERROR 또는 복구 불가 INCONCLUSIVE 대응을 기록 |
| blocked/rejected/errored → ready | 대기 해소/한도 내 교정. 이전 Attempt 종료·정리 확인, 새 Attempt/필요 batch 발급 |
| 비종료 Step → cancelled | Run 취소 의도, 해당 실행 종료·필수 정리 확인 |
| 기존 영향 Step → invalidated | 복구/계약 변경으로 사용 불가. 실행 중이면 먼저 중지·회수 |
| invalidated → pending | 승인된 재계획에서 재실행 대상으로 선택. 과거 판정은 무효화 기록 그대로 보존 |

`ready`의 next purpose는 work/submission_finalize를 구분하며 자동 마무리 할당 한도는 claim tx에서 소비한다. 검증 자식 Attempt 발급은 Step을 running으로 되돌리지 않고 verifying 안에서 수행한다.

판정 재수집만 필요하면 blocked → verifying를 허용하되 살아 있는 writer 없음·동일 후보/계약·현재 batch 조건을 확인한다. 잘못된 입력으로 전체 구현 Attempt를 다시 실행하지 않는다. 기계 오류와 품질 거절은 별도 원인을 남긴다.

### 8.3 Attempt·reservation

| 객체·전이 | 조건 |
|---|---|
| Attempt allocated → starting → running | start 의도 저장 후 호출, started 핸들 확인 |
| starting → collecting | not_started 확인. 부분 준비 자원 회수 후 failed/cancelled |
| starting/running/stopping → unknown | 실행/종료 확정 불가. 권한 닫고 reservation blocked |
| running → stopping → collecting | 제출/취소/timeout, 실제 종료 확인 후 회수 |
| running → collecting | 자발 종료 확인 |
| collecting → exited/failed/cancelled | 결과/실제 사용량·필수 정리 기록. exited는 작업 품질 PASS가 아님 |
| unknown → stopping/collecting | 관측으로 생존/종료 확인. 자동 새 실행 금지 |
| reservation free → held | claim tx에서 owner/generation 확정 |
| held → held | 구현→검사→A/B, 같은 주기의 허용 역할. 별도 writer 발급 금지 |
| held → blocked | 종료 불명·필수 정리 실패·보존되지 않은 진행 |
| blocked → held | 원인 해소 후 같은 Run의 검증/복구를 계속할 조건 확인 |
| held/blocked → free | 모든 소유 실행 종료·필수 정리·진행 결과 보존, 검증 주기 종료 또는 안전한 대기 전환 |

종료된 Attempt는 재개하지 않는다. 새 작업은 새 Attempt이며 session resume도 그 원칙을 바꾸지 않는다. collecting의 필수 회수/정리 실패는 그 상태와 Run wait reason으로 남기고 성공 terminal로 바꾸지 않는다. cancel intent가 있으면 결정 답변·PASS보다 우선하며, 대기 중에도 정리 관리 effect는 실행할 수 있다.

### 8.4 객체 조합과 자원 분류

- Step verifying이면 변경성 worker는 없거나 종료·회수됐고 필요한 reservation은 held다. evaluator Attempt는 그 주기의 자식이다. unknown writer가 있으면 verifying을 계속하지 않고 blocked로 전환한다.
- Run done/failed/cancelled에는 미확인 작업 실행·필수 execution cleanup이 없다. 이후 I13의 자원 폐기 effect는 실행할 수 있다. 보존 목적 자료는 남기되 일회성 자원 부재까지 확인해야 finalization complete다. Run terminal과 후처리 등록은 같은 tx다.
- Run stopping은 새 작업을 발급하지 않는다. 하위 Step은 중지·회수가 끝날 때까지 기존 진행 상태와 cancel intent를 유지한다.
- Run waiting의 실행 슬롯 해제와 Workspace 해제는 다르다. 진행이 보존돼 재구성 가능할 때만 공간을 재사용한다. Run 상태/하위 전이를 같은 tx에서 갱신한다.
- 변경성 작업은 초기 전체 1개, 평가 A/B는 같은 고정 후보에서 병렬, 독립 조회/계획은 별도 역할이다. 처음부터 N개 병렬을 구현할 필요는 없다. 관리 명령은 AI 실행 큐와 별도로 처리한다.
- Effect와 Cleanup은 I03/I07의 호출 의도·결과 및 자원 상태다. Effect succeeded만으로 Step accepted가 되지 않는다.

## Go 구현 명세

파일은 `domain/ids.go`, `state.go`, `commands.go`, `contract.go`, `errors.go`, `transitions.go`로 시작한다. 다음은 타입 모양이며 모든 DTO/enum을 생략 없이 구현하는 것은 I00-S1/S2의 산출물이다.

```go
type RunID string
type StepID string
type AttemptID string
type PlanRevision int64
type RunVersion int64
type WorkspaceGeneration int64

type SubmissionKind string
const (
    SubmissionCompleted SubmissionKind = "completed"
    SubmissionNeedsDecision SubmissionKind = "needs_decision"
)

type KnownInt64 struct {
    Value int64
    Known bool
}

type ExecutionUsage struct {
    InputTokens KnownInt64
    OutputTokens KnownInt64
    CostMicros KnownInt64
    Currency string
    SourceKey string
}
```

ID는 `crypto/rand`로 생성한 opaque 문자열이며 서로 다른 ID 타입을 인자에서 구분한다. SQL INTEGER와 Go int64를 사용하고 시간 저장은 UTC Unix milliseconds, API는 RFC3339Nano로 일관되게 변환한다. 금액은 통화+정수 micros, 토큰/횟수는 비음수 int64이며 float 비교를 상태 판단에 쓰지 않는다. 미관측을 0으로 초기화하지 않는다.

외부 JSON DTO와 domain 타입은 분리한다. wire schema의 필드 이름은 소문자 snake_case이며 대소문자를 바꾼 alias도 거부한다. encoding/json의 case-insensitive 매칭을 유효 입력 규칙으로 사용하지 않는다. 필수 입력은 pointer 또는 명시적 presence 검사를 사용하고, decode → unknown/duplicate key·trailing JSON 검사 → Validate → domain 변환 순으로 처리한다. `omitempty`는 출력 생략이지 입력 유효성 검사가 아니다. Verdict 원문의 result/role/candidate/coverage/evidence 누락이 빈 값·0값으로 통과하지 않게 한다.

계약 hash는 schema_version과 typed DTO의 명시적 필드 순서로 만든다. 순서 없는 집합은 정렬하고, 의미 있는 Slice/명령 인자 순서는 유지한다. 줄바꿈/본문을 임의로 정규화해 서로 다른 요청을 합치지 않는다. arbitrary map/float/raw JSON을 그대로 hash 원본에 넣지 않고 허용된 값으로 해석한다. 동일 입력 golden fixture로 JSON bytes/hash를 고정한다.

공통 오류는 domain `Code`와 `OpError{Code, Op, Cause}`로 표현하고 Error/Unwrap을 구현한다. API는 code와 정제 message만 노출한다. 구현은 `errors.Is/As`를 사용하고 문자열 contains로 stale/busy/quota를 판정하지 않는다. `context.Canceled`도 사용자 취소, daemon 종료, 시간 제한의 저장된 원인과 함께 해석한다.

전이 함수는 `CheckRunTransition`, `CheckStepTransition`, `CheckAttemptTransition`처럼 현재 상태·이벤트·명시적 사실을 입력받는 순수 함수로 둔다. 함수 안에서 time.Now/DB/프로세스를 호출하지 않는다. 커널이 tx에서 현재 데이터를 읽고 같은 함수로 검사한 뒤 CAS한다. Go enum이 SQL CHECK와 서로 다른 값을 허용하지 않도록 상태 목록 fixture를 대조한다.

후처리는 I13의 terminal 범위 관리 명령이며 새로운 Step/Attempt를 만들지 않는다. 읽기 응답은 Run 결과와 finalization 상태/잔여 자원/보류 사유를 분리한다. `RetryFinalization`은 사용자/운영자만 호출하며 소유·미사용·보존 전제와 현재 effect를 확인한다. cleanup 재시도는 결과 폐기 승인이나 작업 재개 권한이 아니다.

## 9. 구현 Slice와 인수

| Slice | 작업 | 인수 기준 |
|---|---|---|
| I00-S1 | ID·enum·오류·후보 타입 | 누락/알 수 없는 값이 default PASS로 변환되지 않음 |
| I00-S2 | 명령 envelope·권한·snapshot schema | 계획 revision과 상태 version의 역할이 분리됨 |
| I00-S3 | 상태 전이·goal predicate | cancel/late completion, T19 결정 경합, reservation 조합, pr_ready/merged 차이를 순수 테스트로 검증 |
| I00-S4 | 최소 포트·fake 형태 | unknown start/stop과 부분 준비 자원을 표현 가능 |

완료: I01~I05 담당자가 공통 타입으로 연결할 수 있다. 실제 프로세스·SQLite·MCP SDK 도입은 후속 단위다. 새 포트를 추가할 때는 현재 필요한 호출자가 있어야 한다.

회수 정리 실패 시 정상 Run은 waiting(cleanup_required), 취소 중 Run은 stopping을 유지하고 cleanup_required 원인을 기록한다. 두 경우 모두 workspace reservation을 blocked로 보존하며, 회수 성공만으로 취소 의도를 해제하지 않는다.

allocated Attempt는 start effect가 pending인 사실을 같은 tx에서 확인한 취소에 한해 NotStarted 증명으로 collecting에 들어갈 수 있다. starting 이후 PID/handle 부재만으로 이 경로를 선택하지 않는다.
