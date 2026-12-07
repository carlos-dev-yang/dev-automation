> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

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

## 3. 첫 스키마

공통 `id`는 TEXT, revision·시각·카운터는 명시적인 정수/UTC 표현을 선택해 일관되게 사용한다. 필수 상태·소유 필드는 SQL CHECK/NOT NULL과 Go 검증을 함께 둔다. JSON은 검색하지 않는 계약·증거 manifest에만 사용하고 claim 조건을 JSON 안에 숨기지 않는다.

| 테이블 | 주요 열·제약 | 도입 |
|---|---|---|
| schema_migrations | version PK, checksum, applied_at | P1 |
| projects / repositories | ID, canonical root/common dir, trusted profile reference | P1 |
| intakes | id, source_scope, external_key, input_hash, raw_text, attachments_json, requester, project_id; UNIQUE(scope,key) | P1 |
| runs | id, intake_id UNIQUE, status, version, plan_revision, goal, wait_reason, cancel_requested_at, parent_run_id nullable | P1 |
| execution_plans | (run_id,revision) PK, phase(bootstrap/execution), schema_version, content_hash, plan_json, contract_hash | P1 |
| steps | id, run_id, plan_revision, kind, status, priority, ready_at, next_eligible_at, current_attempt_id, current_evaluation_batch_id, slice_id nullable | P1 |
| step_dependencies | (step_id,depends_on_step_id) PK | P3; P1은 workflow 순서로 준비 상태 계산 |
| workspaces | id, repo_id, canonical_path UNIQUE, branch, owner_run_id, generation, reservation_state, base/progress/checkpoint OID | P1 |
| attempts | id, step_id, role, plan_revision, workspace_id nullable, generation nullable, status, batch_id nullable, execution_handle_json, deadline, stop_reason | P1 |
| attempt_authorizations | attempt_id, token_hash UNIQUE, actions, expires_at, revoked_at | P1 |
| effects | id, scope_key, run_id nullable, attempt_id nullable, kind, idempotency_key UNIQUE, payload_hash, state, request_json, result_json, next_retry_at | P1 |
| resources | id, effect_id, owner identity, kind, handle_json, cleanup_required, cleanup_state | P1 |
| command_receipts | (actor_scope,command_id) PK, input_hash, run_id, result_json | P1 |
| events | sequence PK, scope_key, run_id nullable, kind, entity_id, payload, created_at | P1 |
| cost_entries | id, scope_key, run_id nullable, attempt_id/effect_id, source_key UNIQUE, amount/unit, measurement_kind | P1 |
| budget_reservations | id, scope_key, run_id nullable, owner_key UNIQUE, reserved resources, state | P1 |
| artifacts | id, hash, relative_path, size, state, owner_run_id nullable, owner_effect_id nullable | P1 |
| evaluation_batches | id, run_id, step_id, candidate_oid, contract_hash, plan_revision, generation, expected_roles, state, deadline | P1 |
| verdicts | id, run_id, step_id, batch_id, candidate_oid, contract_hash, kind, value, report_artifact_id, invalidated_at | P1 |
| verdict_artifacts | (verdict_id,artifact_id) PK, evidence_role | P1 |
| decisions | id, run_id, kind, target_revision/oid, actor, request_json, answer_json, status, supersedes_id | P1 기초 |

`step_dependencies` 설명의 초기 의미는 P1에서 범용 DAG를 만들지 않고 workflow가 다음 Step을 준비한다는 것이다. P3에서 필요한 관계만 저장한다.

P2에는 `sync_operations`, `integrations`를 effects의 타입별 상세 테이블로 추가하고, `report` 저장을 위한 `feedback_reports`(actor/project scope, 원문, 증거 참조, 처리 상태)를 둔다. 이 시기의 Finding 후보는 source ID가 있는 `finding_candidate` event와 feedback 기록으로 수집한다. P4에는 `findings`, `proposals`, `proposal_findings`, `cases`, `replays`를 추가하고 기존 후보를 출처 ID 기준으로 중복 없이 연결한다. P5에는 채널 연결·수신 offset·발신 delivery 기록을 추가한다. 미래 테이블을 빈 채로 전부 먼저 만들지 않는다.

## 4. 주요 유일성·정합성

- intake 멱등 범위는 `source_kind + source_account/channel + project_id + external_key`를 명시적으로 조합한다. 서로 다른 요청자의 이벤트 번호가 우연히 같다고 합치지 않는다.
- 최초 Run과 intake 연결은 unique다. request의 raw text와 payload를 title로 축약하지 않는다.
- Workspace의 reservation은 커널 실행 주기 하나가 소유한다. A/B Attempt는 그 reservation의 자식으로 등록하며 별도 writer reservation을 얻지 않는다.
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
| claim | Step ready 확인 + Run 상태 확인 + Workspace reservation/generation + Attempt allocated + 비용 예약 + start effect + event |
| 제출 접수 | token 현재성 확인 + Step submitting + 권한 revoke + receipt + stop/collect 의도 + event |
| 취소 | cancel intent + 새 작업 불가 상태 + 권한 revoke + 필요한 stop effect + event |
| 판정 수락 | artifact ready 참조 + 후보/계약 확인 + Verdict + Step 진행 + 비용 정산/후속 준비 + event |
| 복구 계획 | 복구 의도 + 영향을 받는 Step/verdict invalidation + 권한 폐기 + event; 실제 Git 복구는 tx 밖 |
| remote 확인 | effect 결과 + Sync/Integration 상세 + goal 재평가 + event |

## 6. 파일과 DB 사이

EvidenceStore가 같은 파일시스템의 임시 위치에서 쓰기·해시 검증·확정을 수행한다. 파일 확정 뒤에 artifacts ready와 Verdict를 DB에 저장한다. 기록 전 파일만 남으면 고아이고, DB에 연결된 파일이 없으면 판정을 사용할 수 없다.

GC는 참조 검사와 보존 기간을 거쳐 고아만 지운다. 실행 중·상태 불명 자원, 복구 대상 커밋, 진행 중 Run evidence는 자동 청소하지 않는다. DB 백업과 evidence 백업의 일관된 기준을 운영 문서에 기록한다.

## 7. 재시작 조회와 DB 오류

시작 시 `starting/running/stopping/collecting/unknown` Attempt, 미완료 effects, blocked cleanup, reservation 보유 공간을 조회한다. 예약 만료 시각만 보고 실행권을 해제하지 않는다.

DB 쓰기 실패 시 외부 결과를 메모리에서 성공으로 완료하지 않는다. 알려진 artifact/result를 회수하고 기록 재시도 대상으로 둔다. DB가 회복되지 않으면 새 작업을 멈추고 운영 오류로 보고한다. 종료 요청·실제 프로세스 중단은 가능한 한 수행하되 DB 기록 실패 자체를 숨기지 않는다.

## 8. 구현 Slice·테스트

| Slice | 구현 | 완료 기준 |
|---|---|---|
| I01-S1 | 새 DB open/migration/설정 | 빈 DB 생성, 재실행, 최신/손상 migration 거부 |
| I01-S2 | 접수·Run·receipt tx | T01 경쟁 요청에서 하나의 Run, 다른 payload 충돌 |
| I01-S3 | claim·reservation·Attempt·effect | T02 동시 tx 한쪽만 claim, tx 중 실패 시 반쪽 상태 없음 |
| I01-S4 | event·budget·권한 | 동일 usage 재전송 중복 차감 없음, revoke 영속화 |
| I01-S5 | evidence/verdict·restart query | T10 중간 장애·없는 파일, 살아 있는 reservation 복원 |

실제 SQLite로 테스트한다. fake repository만 통과해 저장 계층을 완료하지 않는다. 테스트에 subprocess나 AI 비용은 필요 없다.
