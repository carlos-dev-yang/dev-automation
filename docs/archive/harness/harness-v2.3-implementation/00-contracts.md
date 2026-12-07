> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

# I00 — 공통 계약·상태·패키지

[오버뷰](README.md) · 단계 P0 · 선행: [V2.3](../HARNESS_V2_3_DESIGN.md) §4~§8 · 후속: 모든 단위

## 1. 목적과 산출물

서로 다른 구현자가 Run·Attempt·revision·판정·취소를 같은 의미로 사용하게 한다. 산출물은 `internal/domain`, `internal/ports`, 공통 오류·직렬화 규격, 상태 전이 단위 테스트다. 이 단위는 DB·CLI·모델 호출을 구현하지 않는다.

이 문서의 enum과 필드는 상세안의 공통 계약이다. 필드 추가는 가능하지만 기존 의미 변경은 이 문서와 소비 단위를 함께 갱신한다. 예제 Go는 인터페이스 형태를 설명하며 전체 컴파일 파일은 아니다.

## 2. 식별자와 revision

- opaque 문자열 ID를 사용한다. `run_id`가 최상위 목표 ID이며 `step_id`, `slice_id`, `attempt_id`, `verdict_id`, `decision_id`는 하위 기록이다. ID 자체에 상태를 인코딩하지 않는다.
- `run_version`: 상태 CAS용 단조 증가 정수. 상태 변경마다 증가한다.
- `plan_revision`: 실행 계약의 변경 번호. 단순 로그 추가·평가자 결과 도착마다 바뀌지 않는다.
- `workspace_generation`: 해당 공간 실행권의 세대. 이전 작업의 결과가 새 점유에 적용되지 않게 한다. OS 쓰기를 중단하는 장치는 아니다.
- `evaluation_batch_id`: 같은 후보·기준을 평가하는 A/B 묶음. A 도착으로 run_version이 바뀌어도 B를 무조건 stale로 버리지 않는다.
- `command_id`: API 명령의 멱등 키. 재전송 시 payload hash와 actor/scope를 함께 대조한다.
- SHA는 문자열 길이 40에 고정하지 않는다. 저장소 object format을 고려한 Git OID 값으로 취급한다. 파일 내용 해시는 알고리즘을 포함해 저장한다.

시간은 저장 시 UTC를 사용한다. 실행 중 시간 경과는 실행기에서 측정하고 재시작 시 저장한 기한과 대조한다. 사용자 응답 대기를 자동으로 실행 시간에 합산하지 않는다.

## 3. 상태와 결과

| 객체 | 값 | 주의 |
|---|---|---|
| Run | `intake, planning, active, waiting, stopping, done, failed, cancelled` | stopping은 종료 요청, cancelled는 종료 확인 후 결과 |
| Step | `pending, ready, running, submitting, verifying, accepted, rejected, errored, cancelled, invalidated` | 복구로 뒤쪽 결과를 사용할 수 없으면 invalidated. 기록 삭제 금지 |
| Attempt | `allocated, starting, running, stopping, collecting, exited, failed, cancelled, unknown` | exited는 프로세스 성공/종료 기록이지 Step PASS가 아님 |
| Verdict | `PASS, FAIL, ERROR, INCONCLUSIVE` | 관찰·평가 결과. 원인 분류와 별개 |
| Effect | `pending, executing, succeeded, failed, unknown, cancelled` | 실행기 시작·Sync 등 외부 효과의 상태 |
| Cleanup | `pending, running, complete, blocked, warning` | blocked는 필수 자원, warning은 비필수 청소 |

Run wait reason은 `decision, approval, budget, skill_review, process_unknown, cleanup_required, evidence_unavailable, sync_failed, unsupported_workflow, integration_required` 중 하나와 구체 detail을 가진다. 재개 명령은 사유가 해소됐는지 확인한다. 상태만 active로 바꾸는 API는 없다.

Attempt는 Step에 속하고 Slice는 선택이다. planning·평가·AI inquiry도 Attempt로 비용을 기록한다. assist의 기계 검사는 사용자 목표 Run을 새로 만들지 않고 별도의 검사 operation과 actor/workspace scope로 추적한다.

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

type CandidateRef struct {
    RunID, StepID, WorkspaceID string
    CommitOID string
    PlanRevision, WorkspaceGeneration int64
    ContractHash, CheckDefinitionHash string
}
```

`answer`에는 답변 artifact와 출처가 필요하다. `validated`에는 최종 인수 Verdict가 필요하다. `synced`는 지정 SHA 원격 동기화, `pr_ready`는 그 후보 PR과 필요한 인수 자료 준비, `merged`는 실제 보호 브랜치 반영 확인까지 요구한다. synced와 pr_ready만으로 merged를 보고하지 않는다. 배포 goal은 첫 버전에 없다.

## 5. 공통 명령 경계

명령 envelope: `command_id, actor, source, run_id?, expected_run_version?, plan_revision?, attempt_id?, workspace_generation?, payload`.

| 명령 | 호출 주체 | 필수 확인 |
|---|---|---|
| SubmitRequest | 인증된 사용자/자동화/assist | 프로젝트 접근, 멱등 키·입력 hash, 원문·첨부 |
| SetPlan | 커널/승인된 계획 조율 | 현재 상태, revision, 지원 workflow, 하한·한도 |
| ClaimReadyStep | dispatcher | 준비 상태, 의존 Step, 실행권, 예산, 취소 여부 |
| SubmitAttempt | managed worker | 현재 Attempt·계약·세대, 권한, 중복 payload |
| RecordExecution / RecordCheck / RecordEvaluation | 커널의 내부 수집기 | effect/Attempt/batch identity, 후보, 계약, 결과 스키마 |
| RequestCancel | 사용자/허용 운영자 | Run 접근·현재 상태; 반복 취소는 멱등 |
| AnswerDecision / ResumeRun | 사용자/허용 운영자 | 질문 대상·유효 범위·대기 해소; worker 불가 |
| RequestSync / ConfirmIntegration | 커널 + 해당 행동 권한 | 정확한 후보·판정·remote/branch·인수 조건 |

사용자 명령은 버전 충돌을 반환해 재조회하게 한다. 내부 결과 수집은 해당 Attempt/batch의 유효성을 확인하고 최신 Run에서 CAS를 재시도한다. 다른 평가자의 정상 도착 때문에 결과를 잃지 않는다. 취소·계약 변경·후보 변경은 stale 처리한다.

접수 성공과 결과 수락을 구분한다. SubmitAttempt는 durable receipt만 반환하며, 검증은 뒤에서 수행한다. 동일 receipt 재조회는 가능하지만 이전 토큰으로 새 행동을 수행할 수는 없다.

## 6. 권한과 계약 스냅샷

managed 권한은 caller identity와 opaque Attempt token을 분리한다. 토큰은 Run·Step·Attempt·plan_revision·workspace_generation·허용 행동·만료에 연결한다. DB에는 토큰 원문 대신 검증용 hash를 두고 일반 로그에서 제거한다. 서명만 맞는 오래된 토큰을 현재 상태 확인 없이 수락하지 않는다.

제출 후 token의 변경성 행동은 닫는다. receipt 읽기는 caller ACL과 receipt 식별로 처리한다. 종료·정리는 커널 권한으로 수행한다. 만료가 프로세스 종료를 의미하지는 않는다.

계약 스냅샷에는 workflow/version, effective plan, 사용자 인수 조건, trusted 설정 hash, 스킬 bundle/reference manifest, 검사 정의, 위험·승인 요건이 들어간다. canonical serialization 규칙과 schema_version을 정해 hash를 만든다. 자연어 지시를 결정론적으로 완전 해석한다는 뜻은 아니다.

실행 계획 확정 전에 AI 분류/계획이 필요하면 phase=bootstrap의 제한된 계획을 사용한다. 이 계획도 revision·스킬 snapshot·한도를 갖지만 변경성 작업을 허용하지 않는다. 확정된 phase=execution 계획으로 전환할 때 revision을 올린다. 상세 흐름은 I02가 소유한다.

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

공통 오류 코드는 `invalid_request, unauthorized, forbidden, not_found, idempotency_conflict, stale_revision, stale_attempt, workspace_busy, budget_exhausted, unsupported_workflow, kernel_unavailable, evidence_unavailable, execution_unknown, cleanup_required, sync_conflict, internal_error`다. 응답에는 `code, message, retryable, run_id?, receipt_id?`가 있다. retryable은 클라이언트가 작업을 무조건 재실행하라는 뜻이 아니다. 외부 효과 불명은 조회·확인이 우선이다.

API 오류와 Verdict를 섞지 않는다. 기계 검사의 품질 FAIL은 정상 형식의 검사 결과일 수 있다. MCP 실행 장애는 tool error이며, FAIL 판정은 `verdict=FAIL`로 전달한다. 상세 매핑은 I04.

## 8. 기본 전이 조건

| 전이 | 조건 |
|---|---|
| intake → planning | 접수 영속화, 원문·권한 확인 |
| planning → active | 실행 계획·필수 설정·사용 가능한 workflow 확정 |
| active → waiting | 실패·승인·예산 등 사유와 재개 조건 기록; 실행 중이면 먼저 정지 절차 |
| active/planning/waiting → stopping | 취소 접수, 새 작업 금지 |
| stopping → cancelled | 관리 실행 종료 확인, 필수 기록·정리 완료 |
| active → done | goal 충족, 유효한 판정/필요 승인, 미확인 실행·필수 cleanup 없음 |
| active → planning | 계약 변경; 실행 중 자원을 먼저 정리하고 영향 결과 invalidation |
| waiting → active/planning | 원래 대기 사유 해소, 유효 승인·한도·현재 revision |

terminal Run을 동일 명령으로 다시 active로 만들지 않는다. 후속 사용자 목표는 새 Run이며 이전 Run을 참조한다. 종료 전 재시도·복구는 기존 Run을 사용한다.

## 9. 구현 Slice와 인수

| Slice | 작업 | 인수 기준 |
|---|---|---|
| I00-S1 | ID·enum·오류·후보 타입 | 누락/알 수 없는 값이 default PASS로 변환되지 않음 |
| I00-S2 | 명령 envelope·권한·snapshot schema | 계획 revision과 상태 version의 역할이 분리됨 |
| I00-S3 | 상태 전이·goal predicate | cancel/late completion, pr_ready/merged 차이를 순수 테스트로 검증 |
| I00-S4 | 최소 포트·fake 형태 | unknown start/stop과 부분 준비 자원을 표현 가능 |

완료: I01~I05 담당자가 공통 타입으로 연결할 수 있다. 실제 프로세스·SQLite·MCP SDK 도입은 후속 단위다. 새 포트를 추가할 때는 현재 필요한 호출자가 있어야 한다.
