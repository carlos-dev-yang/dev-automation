# I01 — SQLite와 영속 기록

[오버뷰](README.md) · P1 · 선행 [I00](00-contracts.md) · 후속 [I02](02-kernel.md), [I03](03-execution-lifecycle.md), [I05](05-verification.md)

## 1. 범위와 파일

예정 위치: `internal/adapters/sqlite/{store,migrate,runs,steps,attempts,effects,evidence,budget}.go`, 같은 패키지의 migration과 테스트. DB driver는 이 패키지 밖으로 노출하지 않는다. V1 DB와 스키마를 그대로 열어 자동 변환하지 않는다.

새 runtime 경로 예시는 `~/.dev-automation/v2/`다. 배포 시 실제 경로를 설정하며, 테스트는 임시 경로를 사용한다. 네트워크 파일시스템·다중 호스트 동시 쓰기는 지원 범위가 아니다.

## 2. 트랜잭션 규칙

- 상태 테이블이 원본이다. 감사 event는 같은 트랜잭션에 추가하며 event replay를 상태 원본으로 만들지 않는다.
- 모든 연결에 foreign key 검사 등 필요한 설정을 적용한다. busy 대기·쓰기 트랜잭션 시간은 유한하게 둔다. WAL 사용 여부와 durability 설정은 driver 실험으로 정하고 기록한다.
- subprocess·모델·Git·파일 장기 쓰기를 DB transaction 안에서 수행하지 않는다.
- 커널은 Tx 포트를 통해 상태 조건 확인·변경·event·비용 예약을 묶는다. 구체 SQL은 저장 어댑터에 둔다.
- CAS 실패는 변화 없음으로 롤백한다. 동일 명령의 재전송과 새 명령의 충돌을 구분한다.
- migration 실패는 시작을 중단한다. schema가 예상보다 최신이면 구버전 바이너리로 쓰지 않는다.

## 3. 계약과 물리 도입 순서

공통 `id`는 TEXT, revision·시각·카운터는 명시적인 정수/UTC 표현을 선택해 일관되게 사용한다. 필수 상태·소유 필드는 SQL CHECK/NOT NULL과 Go 검증을 함께 둔다. JSON은 검색하지 않는 계약·증거 manifest에만 사용하고 claim 조건을 JSON 안에 숨기지 않는다. Attempt의 execution_input_ref는 I00/I04가 고정한 입력과 실효 설정/관측 기록을 연결한다. hash만 남기고 필요한 snapshot을 폐기하지 않는다.

| 테이블 | 주요 열·제약 | 도입 |
|---|---|---|
| schema_migrations | version PK, checksum, applied_at | P1 |
| projects / repositories | ID, canonical root/common dir, stable_ref, stable_view_workspace_id, trusted profile reference | P1 |
| intakes | id, source_scope, external_key, input_hash, raw_text, attachments_json, requester, project_id; UNIQUE(scope,key) | P1 |
| runs | id, intake_id UNIQUE, status, version, plan_revision, goal, wait_reason, cancel_requested_at, parent_run_id nullable FK/index, improvement_proposal_id nullable FK/index, improvement_json | P1, parent 연결은 033, 개선 승인 snapshot은 034 migration |
| execution_plans | (run_id,revision) PK, phase(planning/execution), schema_version, content_hash, plan_json, contract_hash | P1 |
| steps | id, run_id, plan_revision, kind(work/plan/gate), status, next_purpose, verification_round, priority, ready_at, next_eligible_at, current_attempt_id, current_evaluation_batch_id, slice_id nullable | P1 |
| step_dependencies | (step_id,depends_on_step_id) PK | P3; P1은 workflow 순서로 준비 상태 계산 |
| workspaces | id, project_id, repo_id, canonical_path UNIQUE, mode(run_worktree/stable_view), lifecycle(active/retiring/removed), reservation_owner_run_id nullable, reservation_owner_effect_id nullable, generation, reservation_state | P1 I01-S3 |
| run_workspaces | (run_id,workspace_id) PK, branch, base/progress/checkpoint/candidate OID, preservation_state(reconstructible/retained_in_place/unconfirmed), retention_reason | P1 I01-S3 |
| attempts | id, step_id, role, plan_revision, workspace_id nullable, generation nullable, status, purpose(work/submission_finalize 등), batch_id nullable, execution_input_ref, execution_handle_json, deadline, stop_reason | P1 |
| attempt_authorizations | attempt_id, token_hash UNIQUE, actions, expires_at, revoked_at | P1 |
| effects | id, scope_key, run_id nullable, attempt_id nullable, kind, step_id/batch_id nullable, action_slot/retry_ordinal, idempotency_key UNIQUE, payload_hash, state, request_json, result_json, next_retry_at | P1 |
| resources | id, effect_id, owner_run_id 또는 owner_project_id, owner identity/generation, ownership(exclusive/shared/borrowed), kind, handle_json, cleanup_phase(execution/post_run/project), disposition(remove/preserve), cleanup_required, cleanup_state, removed_at | P1 |
| post_run_finalizations | run_id PK/FK, effect_id UNIQUE, policy_version, trigger_revision, status, blocker, next_eligible_at, manifest_ref, completed_at | I13-S1/P1 |
| development_activations | (run_id,command_id) PK, UNIQUE(run_id,previous_revision), record_json(명령·승인 출처·이전/새 revision·계획 snapshot·전환 전 예산) | P3 / migration 028 |
| command_receipts | (actor_scope,command_id) PK, input_hash, run_id, result_json | P1 |
| events | sequence PK, scope_key, run_id nullable, kind, entity_id, payload, created_at | P1 |
| cost_entries | id, scope_key, run_id nullable, attempt_id/effect_id, source_key UNIQUE, amount/unit, measurement_kind | P1 |
| budget_reservations | id, scope_key, run_id nullable, owner_key UNIQUE, reserved resources, state | P1 |
| artifacts | id, hash, relative_path, size, state, owner_run_id nullable, owner_effect_id nullable | P1 |
| evaluation_batches | id, run_id, step_id, round, target_kind, target_repo_id/oid 또는 target_artifact_id/hash, contract_hash, plan_revision, generation nullable, required_checks, expected_roles, state, deadline; UNIQUE(step_id,round) | P1 I05-S2부터, A/B 역할은 S4 |
| verdicts | id, run_id, step_id, batch_id, target_kind, target_repo_id/oid 또는 target_artifact_id/hash, contract_hash, kind, value, report_artifact_id, invalidated_at | P1 |
| verdict_artifacts | (verdict_id,artifact_id) PK, evidence_role | P1 |
| decisions | id, run_id, kind, target_revision/target_ref, actor, request_json, answer_json, status, supersedes_id | P1 기초 |

target은 commit/artifact 판별 CHECK와 해당 FK를 둔다. commit OID만 다른 저장소에서 재사용하거나 artifact ID만 같고 bytes가 다른 결과를 수락하지 않는다. 검증 주기는 checker effect와 evaluator Attempt의 owner이며, 저장된 필수 목록과 역할별 이력으로 미발급/실행 중/완료를 구분한다. action slot별 retry ordinal은 명시적 재시도 결정만 증가시키고 새 operation ID로 한도를 우회하지 않는다.

P1에는 승인 snapshot 참조를 보존하고, I04/P2 연결 전 `trust_activations`에 source kind(settings/skills), scope, generation, immutable ref/hash, 이전 activation, actor/승인 근거·사유·시각을 추가한다. 현재 포인터 변경과 event는 CAS tx로 묶는다. 대상 snapshot은 먼저 확정하며 Run은 접수 시 참조를 고정한다. 변경 중 source bytes가 활성화되는 것을 막는다.

`step_dependencies` 설명의 초기 의미는 P1에서 범용 DAG를 만들지 않고 workflow가 다음 Step을 준비한다는 것이다. P3에서 필요한 관계만 저장한다.

P2에는 `sync_operations`, `integrations`를 effects의 타입별 상세 테이블로 추가하고, `report` 저장을 위한 `feedback_reports`(actor/project scope, 원문, 증거 참조, 처리 상태)를 둔다. integrations에는 run_id FK와 저장소/PR identity·head/base OID·관측 시각, 확인된 병합 결과 OID·전략·병합 시각을 연결한다(I07). PR/병합 미발생과 미확인을 구분하며 이 참조는 P4 사례화를 위해 보존한다. 로컬 전용 Run에 원격 기록을 요구하지 않는다. 이 시기의 Finding 후보는 source ID가 있는 `finding_candidate` event와 feedback 기록으로 수집한다. P4에는 `findings`, `proposals`, `proposal_findings`, `cases`, `replays`를 추가하고 기존 후보를 출처 ID 기준으로 중복 없이 연결한다. P5에는 채널 연결·수신 offset·발신 delivery 기록을 추가한다. 미래 테이블을 빈 채로 전부 먼저 만들지 않는다.

모든 핵심 의미는 I00/P0에서 확정하되 다음 순서로 물리 구현한다. 테이블 이름보다 유일성·원자성·조회 조건을 지키는 것이 우선이다. JSON snapshot은 불변 artifact 또는 execution_plans 참조로 재사용하며 모델/템플릿 정보를 여러 열에 중복 저장하지 않는다.

| 묶음 | 물리 도입 | 첫 검증 |
|---|---|---|
| migration·프로젝트 등록 | I01-S1 | 빈/손상/최신 schema |
| intake·Run·기초 plan/Step·receipt/event | I01-S2 | T01 |
| Workspace identity/Run 결과·reservation·Attempt·최소 start effect/resource | I01-S3 | T02/T03/T22 |
| 권한·비용·budget·Decision 기초 | I01-S4/I02 | T05/T17/T19 |
| 입력 snapshot·artifact·기초 Verdict/참조 | I01-S5/I04/I05-S1~S3 | T08/T10/T20/T21 |
| 검증 batch·행동 유일성·역할별 판정 | I05-S2부터; A/B는 S4, G1 완료 전 | T03 검증 재시작·T09 fake Fan-in |
| Sync/PR 타입별 세부 기록·feedback | I07/P2 | G2-R 관련 반례 |
| 일반 Finding/Case/Replay·채널 상세 | I09/P4, I10/P5 | G4/G5 |

Effect/Resource는 처음부터 범용 Operation 엔진을 의미하지 않는다. 초기에는 시작/종료·부분 준비 자원만 지원하고 새 kind는 실제 기능과 함께 추가한다. P1 내부 중간 성과를 G1 완료라고 보고하지 않는다.

## 4. 주요 유일성·정합성

- intake 멱등 범위는 `source_kind + source_account/channel + project_id + external_key`를 명시적으로 조합한다. 서로 다른 요청자의 이벤트 번호가 우연히 같다고 합치지 않는다.
- 최초 Run과 intake 연결은 unique다. request의 raw text와 payload를 title로 축약하지 않는다.
- Workspace identity는 프로젝트 자원이고 reservation은 커널 실행 주기 하나가 소유한다. owner가 없으면 free, held/blocked에는 유효 owner가 있어야 한다. managed는 Run 실행 주기, 독립 assist는 인증된 scope의 effect owner를 사용하며 둘 중 하나를 요구한다. Run 없는 assist에 가짜 Run ID를 채우지 않는다. Run의 branch/복구/후보 참조는 run_workspaces에 남아 공간 재사용 뒤에도 사라지지 않는다. A/B Attempt는 그 reservation의 자식으로 등록하며 별도 writer reservation을 얻지 않는다.
- steps.current_attempt_id는 현재 단일 작업/계획 Attempt이고, A/B의 현재성은 current_evaluation_batch_id와 batch의 역할별 Attempt로 확인한다. 한 필드에 A와 B를 번갈아 덮어쓰지 않는다.
- 같은 evaluation batch의 역할별 최종 결과는 unique다. 중복 전달은 hash 일치 시 기존 결과를 반환하고 다른 결과면 충돌을 기록한다.
- cost source_key는 보고 중복 집계를 막는다. ‘모델 총 사용량’과 그 안에 포함된 subagent usage를 두 번 합산하지 않는다.
- Step의 accepted만으로 Run goal을 충족했다고 보지 않는다. goal 판정은 커널에 있다.

assist 검사처럼 새 사용자 목표가 아닌 operation은 run_id가 없을 수 있다. 대신 인증된 actor/project scope_key와 effect owner가 반드시 있어야 한다. 임의의 null-owner 기록을 허용하지 않는다. managed 작업은 Run 연결을 필수로 검증한다. artifacts의 소유자도 Run 또는 effect 중 유효한 대상을 요구한다.

제약 표현 예시:

```sql
CREATE UNIQUE INDEX intake_external_identity
  ON intakes(source_scope, external_key);
CREATE UNIQUE INDEX one_role_verdict_per_batch
  ON verdicts(batch_id, kind)
  WHERE batch_id IS NOT NULL AND invalidated_at IS NULL;
```

실제 DDL은 전체 FK·CHECK와 함께 작성한다. 위 일부 SQL만 복사해 migration 완료로 보지 않는다.

## 5. 원자적으로 묶을 변경

| 작업 | 한 transaction에 포함 |
|---|---|
| 접수 | intake + Run + 초기 Step/계획 준비 + receipt + event |
| 실행 발급 | ready work/plan 또는 verifying 행동 확인 + Run/주기 현재성 + reservation/generation + 비용 예약 + Attempt(모델일 때)/effect + action slot 유일성 + event |
| 검증 시작 | 제출/선행 산출물 ready 확인 + Step verifying + round/batch/대상/필수 행동 목록 + event |
| 제출 접수 | token 현재성 확인 + completed/needs_decision payload + Step submitting + 권한 revoke + receipt + stop/collect 의도 + event |
| 결정 대기/답변 | 종료·보존 확인 + Decision/blocked 이유 + Run waiting; 유효 답변 뒤 계획/Attempt 입력·ready 조건·event |
| 취소 | cancel intent + 새 작업 불가 상태 + 권한 revoke + 필요한 stop effect + event |
| 판정 수락 | artifact ready 참조 + 후보/계약 확인 + Verdict + Step 진행 + 비용 정산/후속 준비 + event |
| 개발 계획 활성화 | 현재 planning Run/version·accepted Frame/Blueprint/Gate0·종료/소유/증거 출처 재대조 + 승인 receipt + 새 Plan/Step + Run revision CAS + event; 기존 예산/이력 변경 없음 |
| 복구 계획 | 복구 의도 + 영향을 받는 Step/verdict invalidation + 권한 폐기 + event; 실제 Git 복구는 tx 밖 |
| remote 확인 | effect 결과 + Sync/Integration 상세 + goal 재평가 + event; terminal Run의 늦은 merge면 기존 후처리 재평가 예약 |
| terminal 확정 | 기존 완료 전제 + Run terminal + unique post_run_finalize effect/요약 + event |
| 자원 폐기 | 소유·generation·미사용 확인 + retiring/관리 effect 예약; 제거 후 부재 관측·resource 결과·tombstone·후처리 요약은 별도 tx |

I13의 `post_run_finalize:<run_id>`는 unique이며 기존 effects 조회/claim으로 처리한다. 후처리용 별도 큐는 없다. Workspace claim은 reservation뿐 아니라 lifecycle=active를 확인한다. retiring/removed는 새 작업에 제공하지 않으며 resource/workspace 행은 물리 자원이 없어져도 삭제하지 않는다. 경로 재등록 시 소유 identity/generation을 변경해 오래된 cleanup이 새 자원을 지우지 못하게 한다.

## 6. 파일과 DB 사이

EvidenceStore가 같은 파일시스템의 임시 위치에서 쓰기·해시 검증·확정을 수행한다. 파일 확정 뒤에 artifacts ready와 Verdict를 DB에 저장한다. 기록 전 파일만 남으면 고아이고, DB에 연결된 파일이 없으면 판정을 사용할 수 없다.

GC는 참조 검사와 보존 기간을 거쳐 고아만 지운다. 실행 중·상태 불명 자원, 복구 대상 커밋, 진행 중 Run evidence는 자동 청소하지 않는다. DB 백업과 evidence 백업의 일관된 기준을 운영 문서에 기록한다.

## 7. 재시작 조회와 DB 오류

시작 시 terminal Run의 미완료 post_run_finalizations와 retiring resources도 조회한다. 작업 상태가 terminal이라는 이유로 관리 effect 조회에서 제외하지 않는다.

시작 시 `allocated/starting/running/stopping/collecting/unknown` Attempt, 미완료 effects, blocked cleanup, reservation 보유 공간과 비종료 Step/검증 주기를 조회한다. submitting의 후보 확정, verifying의 미발급 검사/평가, 마무리용 ready도 같은 상태 기반 진행 계산으로 회복한다. 예약 만료 시각만 보고 실행권을 해제하지 않는다.

DB 쓰기 실패 시 외부 결과를 메모리에서 성공으로 완료하지 않는다. 알려진 artifact/result를 회수하고 기록 재시도 대상으로 둔다. DB가 회복되지 않으면 새 작업을 멈추고 운영 오류로 보고한다. 종료 요청·실제 프로세스 중단은 가능한 한 수행하되 DB 기록 실패 자체를 숨기지 않는다.

## Go 구현 명세

### 연결과 migration

`sqlite.Open(ctx, Config) (*Store, error)`만 driver를 구성한다. 첫 대상은 I12의 modernc driver다. 연결은 `SetMaxOpenConns(1)`, `SetMaxIdleConns(1)`로 시작하고 `PingContext`로 실제 open을 확인한다. 운영 DB는 파일 기반, 테스트는 t.TempDir 안 파일 기반으로 두어 별도 연결 경쟁을 검증한다. connection 제한은 SQL 실행권 조건의 대체가 아니다. [Go database/sql 계약](https://pkg.go.dev/database/sql)

초기 설정은 로컬 디스크에서 WAL + synchronous FULL + foreign_keys ON을 검증 대상으로 고정한다. WAL이 적용됐는지 실제 반환값을 확인한다. busy_timeout=100ms/tx 전체 2s는 I12 시작값이다. 모든 새 연결에 connection별 PRAGMA가 적용되도록 driver DSN/connection 초기화 기능을 사용하며 URL 인코딩된 경로와 코드가 허용한 PRAGMA만 생성한다. 외부 입력 DSN을 직접 받지 않는다. WAL/FULL은 [SQLite WAL](https://sqlite.org/wal.html), [동기화 설정](https://sqlite.org/pragma.html#pragma_synchronous)에 따라 검증하고 전원 장애까지 테스트 없이 보장하지 않는다.

`//go:embed migrations/*.sql`로 필요한 migration만 포함한다. 파일명은 `001_intake.sql`, `002_execution.sql`처럼 증가시키고 이미 적용한 내용의 checksum을 바꾸지 않는다. singleton 획득 후 각 migration과 schema_migrations 갱신을 같은 tx로 실행한다. newer schema/기존 checksum 불일치는 중단한다. legacy DB에 자동 migration하지 않는다.

### Tx 포트와 조건부 갱신

ports의 `StateStore.Transact(ctx, func(StateTx) error) error`는 kernel의 짧은 논리 작업을 실행한다. `StateTx`에는 현재 Slice에 필요한 ReadRun/ReadStep, CASRun/CASStep, ReserveWorkspace, InsertAttempt/Effect, 비용·receipt/event 메서드만 추가한다. 구현은 하나의 sql.Tx에 묶으며 `*sql.Tx`를 kernel로 노출하지 않는다. 조회 전용 페이지 메서드는 tx 밖에서 제한된 개수로 읽는다.

```go
// ports/state.go. domain qualifier는 실제 구현의 import에서 사용한다.
type StateStore interface {
    Transact(context.Context, func(StateTx) error) error
    FindActionCandidates(context.Context, ActionQuery) ([]StepRef, error)
}
type StateTx interface {
    ReadRun(context.Context, RunID) (Run, error)
    ReadStep(context.Context, StepID) (Step, error)
    CASRun(context.Context, Run, RunVersion) error
    CASStep(context.Context, Step, StepExpectation) error
    ReserveWorkspace(context.Context, ReservationRequest) (Reservation, error)
    InsertAttempt(context.Context, Attempt) error
    InsertEffect(context.Context, Effect) error
    AppendEvent(context.Context, Event) error
    // 접수/receipt/비용/판정 메서드는 해당 Slice의 원자적 작업과 함께 추가한다.
}
```

ReadRun의 not_found와 CAS의 stale_revision/workspace_busy를 구분한다. 모든 오류는 domain 오류로 변환하되 원본 driver 오류는 내부 cause에 보존한다. 이 예시는 전체 interface의 완성본이 아니며 SQL 생성기를 커널에 노출하는 Get/Put(any) 저장소로 확장하지 않는다.


```sql
-- ReserveWorkspace의 핵심 부분. 실제 DDL의 FK/CHECK 및 같은 tx의
-- Run/Step/예산/취소 검사를 함께 적용해야 한다.
UPDATE workspaces
SET reservation_state = 'held',
    reservation_owner_run_id = ?,
    reservation_owner_effect_id = NULL,
    generation = generation + 1
WHERE id = ? AND generation = ? AND reservation_state = 'free';

UPDATE runs SET status = ?, version = version + 1
WHERE id = ? AND version = ? AND cancel_requested_at IS NULL;
```

각 CAS의 RowsAffected가 정확히 1이어야 하고 0이면 의미상 conflict다. claim의 어느 단계든 실패하면 workspace/Attempt/budget/effect/event 모두 rollback한다. held/blocked에는 Run 또는 assist effect owner 중 정확히 하나, free에는 둘 다 NULL이라는 CHECK를 둔다. nullable CHECK가 NULL을 통과시키지 않도록 IS NULL/IS NOT NULL 조건으로 작성한다.

BeginTx 이후에는 tx 메서드만 사용한다. 최대 연결 1에서 tx 안에서 다시 db.Query를 호출하면 연결을 기다리는 교착을 만들 수 있다. Rows.Close/Rows.Err/Scan 오류와 Commit 오류를 모두 처리한다. callback은 외부 I/O·모델 호출·wake-up·mutable capture 변경을 하지 않는다.

SQLite busy 계열로 **rollback이 확인된 경우에만** 전체 짧은 tx를 최대 2회 재시도한다. constraint/conflict는 일반 busy 재시도가 아니다. 커밋 여부가 불명확한 장애는 명령 receipt/effect를 조회해 확인한다. 외부 프로세스·push를 tx 재시도로 다시 실행하지 않는다. ID·command key는 재시도 전에 만들고 동일하게 사용한다. wake-up은 commit 성공 뒤 한 번 보낸다.

Intake 중복은 UNIQUE(scope,key) 충돌 뒤 기존 hash·actor를 읽어 비교한다. `INSERT OR REPLACE`로 기존 Run/receipt를 덮지 않는다. receipt, usage source_key, role verdict의 중복도 동일 payload만 동일 결과를 반환한다.

## 8. 구현 Slice·테스트

| Slice | 구현 | 완료 기준 |
|---|---|---|
| I01-S1 | 새 DB open/migration/설정 | 빈 DB 생성, 재실행, 최신/손상 migration 거부 |
| I01-S2 | 접수·Run·receipt tx | T01 경쟁 요청에서 하나의 Run, 다른 payload 충돌 |
| I01-S3 | claim·reservation·Attempt·effect | T02 동시 tx 한쪽만 claim, tx 중 실패 시 반쪽 상태 없음 |
| I01-S4 | event·budget·권한 | 동일 usage 재전송 중복 차감 없음, revoke 영속화 |
| I01-S5 | evidence/verdict·restart query | T10 중간 장애·없는 파일, 살아 있는 reservation 복원 |

실제 SQLite로 테스트한다. fake repository만 통과해 저장 계층을 완료하지 않는다. 테스트에 subprocess나 AI 비용은 필요 없다.

### 구현 중 확정한 직렬화 경계

저장 JSON은 읽기와 동일한 strict schema/key/크기 한도를 쓰기 전에 검사한다. 원문 길이뿐 아니라 JSON escape 후 크기를 기준으로 하며, 읽을 수 없는 데이터를 성공 접수하지 않는다. 큰 본문은 별도 artifact 참조로 전달하는 인터페이스와 구분한다.


### P2 PR 관측의 실제 저장 단위

037 migration의 `pr_repositories`는 (project_id,remote_id) PK/FK로 기존 SyncRemote에 제공자 identity를 불변 연결한다. `pr_links`는 Run당 하나의 최초 검증 후보·final batch/contract/manifest·PR identity 연결이다. `pr_observations`는 global sequence와 UNIQUE(run_id,command_id), PRLink FK를 가지고 명시적 조회 결과를 누적한다. 최초 link/관측/event는 같은 tx이며 조회 실패·record 실패를 merged/absent 성공으로 기록하지 않는다. 이 테이블은 제공자 사실 이력이고 검증된 통합/발행 또는 cleanup effect를 대체하지 않는다. DTO JSON이 사실의 단일 원본이며 sequence와 조회/관계 키만 열로 유지한다. 이력 페이지는 Run scope와 after_sequence를 적용해 최대 100개다.


### 프로젝트 통합 정책 선언 이력

038 migration의 `integration_policies`는 PK(project_id,remote_id,revision), UNIQUE(project_id,remote_id,command_id), PRRepository FK를 가진다. record_json은 대상 snapshot·정책 정의·승인 명령·owner·content hash·created_at의 원본이다. 현재 revision을 tx 안에서 확인하고 SQL INSERT도 expected_revision과 MAX(revision)을 대조해 중복/건너뛰기 교체를 거부한다. revision 0 조회는 최신 선언이며 과거 revision은 덮어쓰지 않는다. DB 재시작 후에도 과거 receipt 재전송은 재활성화를 일으키지 않는다. 이력은 서버 보호 관측/Run action approval/최종 인수 기록을 대신하지 않는다.

039 migration의 `check_coverage_observations`는 Run FK와 UNIQUE(run_id,command_id), 증가 sequence를 가진 불변 관측 receipt다. record_json에 policy/PRLink snapshot·PR 앞뒤 사실·검사별 실제 출처/상태·acceptance marker·당시 basis 유효 여부를 보존한다. receipt와 checks.observed event를 원자 기록하며 저장 실패에는 receipt를 반환하지 않는다. 현재 조회나 merge authority를 캐시하는 테이블이 아니고 새로운 읽기 작업 큐를 만들지 않는다. 명시 command_id의 과거 조회만 제공하며 재전송은 저장된 당시 사실을 반환한다.

`policy_and_server_status_checks` scope도 같은 원장을 사용한다. 선택적 server 필드의 보호/필수 목록·전후 target·실제 check 관측은 root policy/link에 묶이며, 저장/읽기에서 scope·파생 상태·전체 coverage를 재계산 대조한다. 기존 policy_head_checks에는 server가 없고 과거 기록을 새 scope로 바꾸지 않는다. scope가 다른 같은 명령 ID는 conflict다. JSON 1 MiB를 넘으면 저장하지 않으며 event와 receipt는 동일 tx다. 새 migration이나 별도 실행 원장은 필요하지 않다.

040 migration의 `protection_observations`는 UNIQUE(project_id,remote_id,command_id), PRRepository FK와 증가 sequence를 가진다. 승인 정책 snapshot·owner/명령/사유·classic/active 앞뒤/ruleset 상세·부분 실패·당시 로컬 basis와 출처 대응을 record_json에 보존한다. Run이 필요하지 않은 프로젝트 관측이므로 Run event나 실행 effect를 만들지 않는다. 이 불변 record 자체가 관측 audit receipt이며 저장 실패에는 성공을 반환하지 않는다. write/read의 strict schema와 1 MiB 한도를 맞추고, 과거 receipt를 최신 서버 보호 캐시로 취급하지 않는다. 새 기록의 선택적 baseline_assessment는 수집 당시 정책/사실에 대한 버전 고정 순수 판정이며 같은 tx/JSON에 저장한다. assessment가 있으면 해당 버전의 계산과 대조하고, 과거 필드 없는 기록은 자동 판정/승격하지 않는다. 별도 table/queue는 추가하지 않는다.


### 채널 연결과 공통 접수 receipt

041의 `channel_bindings`는 exact external identity의 hash key/revision을 PK로 하며 command ID를 같은 scope에서 유일하게 보존한다. project FK와 SQL MAX(revision) expected 비교로 신규/교체를 원자 처리한다. enabled=false도 과거 원장을 덮지 않는 새 revision이다. `channel_intakes`는 account/conversation/message key PK, Run unique FK, binding key/revision FK와 원문 request·binding snapshot·입력 hash·Run receipt를 저장한다. 동일 tx의 공통 intakes에서 run_id/input_hash가 일치해야 inbox receipt를 삽입할 수 있다. 수신 시각은 최초 기록에 보존하되 replay identity hash에서만 제외한다. 운영자의 외부 identity 증명이 이 원장 자체에서 생기는 것은 아니며 gateway 인증은 별도 경계다.


042는 channel_intakes를 공통 `channel_messages`로 이전한다. 기존 JSON/수신 시각/Run/binding 참조는 유지하고 kind=goal을 부여한다. PK(message_key)는 goal/control 전체에서 공유하며 UNIQUE(run_id)는 제거해 같은 Run의 여러 명령을 허용한다. 제어 receipt에는 명령/원문·binding snapshot·결과 Run version/status를 저장하며 현재 runs의 ID/version/status와 일치할 때만 삽입한다. 종류가 다른 record를 재해석하지 않고 conflict로 반환한다. 답변/취소의 기존 커널 tx와 receipt/event를 함께 commit하며 재시작 migration에서도 과거 goal receipt를 유지한다.


### P5 발신 원장 (043)

`channel_deliveries`는 Run/event sequence와 원래 channel goal message 및 binding snapshot을 FK로 연결한다. `(run_id,event_sequence)`는 유일하며 ID도 이 쌍으로 결정한다. 기존 `(run_id,sequence)` events 인덱스를 사용해 실제 해당 이벤트 metadata만 읽고 payload를 복제하지 않는다. source/destination/notice content hash는 생성 후 변경할 수 없으며 현재 version/status/record_json은 CAS한다. `channel_delivery_history`는 `(delivery_id,version)` PK의 전체 이전 기록이며 최초 pending과 이후 각 전이를 같은 tx로 남긴다. unknown을 나중에 실제 receipt로 해소해도 이전 unknown 근거를 삭제하지 않는다.

pending→sending은 단일 전송권이며 lost response/재시작으로 재발급하지 않는다. 상태는 pending/sending/sent/failed/unknown/cancelled이고 아직 발급하지 않은 pending만 취소한다. provider 결과 저장 실패는 전송을 반복하는 근거가 아니다. 실제 provider 호출은 이 tx 밖에서 수행하고 같은 claim의 관측만 회신한다. Run/Attempt/작업 예산 또는 기존 execution queue는 변경하지 않는다. 새 schema를 자동 발송·offset·전체 P5 완료로 해석하지 않으며 상세 동작은 [I10 §12](10-channels-and-operations.md#12-발신-원장과-한-번의-전송권)를 따른다.


### 044: 채널 수신 완료 기록과 offset

channel_cursors(account_id PK, owner, version, next_offset, last_update_at)와 channel_receptions(account_id/update_sequence PK, owner, update_hash, disposition, run_id/message_key FK, record_json)를 추가한다. accepted는 실제 channel_messages의 같은 message/run 존재를 요구하며 rejected는 두 참조가 NULL이다. cursor 최초 생성과 첫 receipt는 같은 tx다. 후속 cursor CAS는 커널에서 전체 batch의 영속 receipt를 검사한 뒤 실행한다. 원문·수신 시각·source hash를 보존하고 동일 update의 수정은 허용하지 않는다. 기존 041→042 goal migration도 새 schema에서 재검증했다. 상세 수신/장기 idle 경계는 [I10 §17](10-channels-and-operations.md#17-수신-receipt와-cursor-확인-경계).


### 045: 거절 원문의 공통 접수 차단

channel_receptions에 source_message_key를 추가하고 rejected 행의 partial index를 둔다. 이 필드는 실제 접수를 뜻하는 message_key FK와 분리해, 아직 Run이 없는 거절의 Envelope identity도 보존한다. 기존 044 accepted는 기존 message_key로 채우고 이전 transport 거절은 Envelope가 없으므로 빈 값이다. 새 행 읽기/쓰기에서 원문의 계산된 MessageKey와 column을 대조한다. 공통 채널 goal/control의 새 접수는 같은 메시지의 영속 거절이 있으면 conflict이며, 기존 성공 receipt 조회는 유지한다. 거절 reason은 JSON의 선택 필드로 추가하고 기존 transport receipt도 계속 읽는다.


### 046: 상태 알림 projection의 진행점

channel_notification_cursors(account_id PK, owner, version, last_sequence)는 내부 metadata page의 진행점이며 수신 getUpdates offset과 분리한다. channel_notification_heads(run_id PK/FK, delivery_id FK, version)는 Run별 최근 집계 결과를 가리킨다. CAS 시 delivery가 같은 Run인지 확인한다. 별도 내용 복제나 의미 hash column 없이 head의 불변 notice에서 비교 hash를 계산한다. 새 발신/이전 pending 취소/head/cursor는 동일 tx에서 저장하며 head는 과거 channel_delivery_history를 삭제하지 않는다. metadata query는 payload 없이 global sequence 기준 최대 100개다.


### 047: Run 생성 없는 거절 응답 원장

channel_replies는 실제 channel_receptions(account_id,update_sequence)와 binding(key,revision)을 FK로 참조하고 source_message_key를 unique로 보존한다. source/update hash·사유·목적지 snapshot의 content hash는 불변이며 version/status/record_json만 CAS한다. 최초 pending과 각 후속 version은 channel_reply_history에 원자 기록한다. Insert는 동일 owner/source/update hash/rejected disposition/reason의 실제 receipt 존재를 SQL에서도 요구한다. owner/account/status index는 후속 제한된 pending 조회를 위한 것이다. 기존 channel_deliveries의 Run/event NOT NULL 계약을 느슨하게 바꾸지 않는다. 기존 수신 이력의 reply를 backfill하지 않는다.
