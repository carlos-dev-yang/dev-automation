# I08 — 개발 workflow·Slice·체크포인트

[오버뷰](README.md) · P3 · 선행 [I06](06-quick-workflows.md), [I07](07-git-integration.md) · 검증 [I05](05-verification.md)

## 1. 범위

예정 위치: `internal/workflow/development.go`, 계획 schema, checkpoint/복구 조율. 기존 kernel·lifecycle·verifier를 조합한다. 개발 workflow 전용 worker나 별도 락을 만들지 않는다.

## 2. 단계와 산출물

| 단계 | 산출물 | 다음 조건 |
|---|---|---|
| Frame | 목표, 인수 조건, 제한, 미결 사실/결정 | 필수 미결 해소 |
| Blueprint | VR-ID, Slice, 범위, 의존 관계, checkpoint, 검증 계획 | Gate 0 |
| Gate 0 | schema/경계/검증 가능성의 기계 점검 + 필요한 AI 점검 | 유효 PASS + 청사진 승인 |
| Slice 실행 | 후보·fast 증거·범위 변경 보고 | 해당 Slice 인수 조건 충족 |
| 영역 checkpoint | 영역 검증·복구 커밋·완료 범위 | 필요 Sync 후 다음 영역 |
| full | 전체 기계 검사 | required 모두 PASS |
| A/B | 독립 최종 평가·커버리지 | 최종 Fan-in |
| 인수 | validated/Sync/PR/merged | 요청 goal과 승인 충족 |

Frame/Blueprint는 plan Step, 각 Slice는 work Step으로 저장한다. Gate 0는 Blueprint artifact 대상 gate Step, checkpoint는 명시한 범위의 gate Step, 최종 full→A/B는 마지막 commit 대상 gate Step 하나의 내부 순서다. 모든 gate는 I02의 동일 발급/복구 경로를 사용하며 빈 worker Attempt를 만들지 않는다.

계획 역할은 `plan-v1` 보고서 계약을 사용한다. envelope는 worker의 completed/needs_decision 구조를 재사용하고, completed에는 `artifact.format=json`과 본문을 요구한다. `worker-v2`와 `plan-v1` 생성 스키마는 단일 객체·타입·상태·nullable 필드로 제한한다. 완료/판단 요청의 상호 조건은 Go 검증에 두고, 완료 계획의 본문 필수 조건은 후보 수집에서 검사한다. `evaluation-v2`는 이번 출력 완화의 범위가 아니다. 후보 수집은 JSON 제안 본문을 그대로 고정하며 Blueprint의 의미/승인을 대신 판정하지 않는다. 계획 source는 Run 소유 worktree이고 비변경 실행·회수 관측 및 수집 전후 관측이 깨지면 자동 인수하지 않는다. source 변경은 계획 마무리 호출로 자동 수정하지 않고 보존/결정 경계로 보낸다.

`validated` 구현 목표의 terminal은 commit 후보를 필요로 한다. Frame/Blueprint 및 artifact Gate 0만 모두 인수된 상태는 Run 완료가 아니다. 조회 답변 artifact의 완료 목표는 `answer`다. 계획 승인·Slice 활성화·최종 full/A-B의 추가 조건은 dev-feature compiler/승인 경로에서 함께 보장한다.

청사진의 난도가 높으면 planning effort를 높이고 확정된 Slice는 낮출 수 있다. 같은 모델의 effort 지원도 어댑터가 확인한 범위에서만 사용한다.

### 2.1 설정 템플릿과 계획 phase

승인된 dev-feature 설정은 `frame`, `blueprint`, `gate0`, `slice`, `checkpoint`, `final` 순서의 여섯 템플릿과 역할별 모델/effort를 가진다. 이 여섯 개를 곧바로 실행하지 않는다. 최초 `Plan.phase=planning`에는 앞의 세 단계만 컴파일하며 변경성 Step은 없다. 인수/승인된 Blueprint의 Slice·checkpoint를 확장하는 실행 Plan은 이후 별도 revision으로 활성화한다. 같은 Run의 원문·신뢰 출처·기존 소비/예약 예산을 유지해야 한다.

실행 제안의 `DevelopmentSource`는 planning snapshot·Frame/Blueprint 후보/본문·Gate 0 batch ID/version을 고정한다. 이는 출처 기록이며 승인 증명 자체가 아니다. `CompileDevelopment`는 현재 active planning Run을 변경하지 않고 다음 revision의 계약을 준비한다. 검증/복원은 원래 planning snapshot의 원문·등급·경계·설정·스킬 및 본문 증거를 대조하고 같은 Run worktree를 유지한다. Blueprint의 revision은 작성 당시 번호를 유지하며, 실행 계약만 다음 revision을 사용한다.

초기 `SetPlan`은 execution phase를 거부한다. 실행 활성화는 전용 커널 `ActivateDevelopment` tx에서 실제 Gate 0 PASS·고정 출처·승인 모드/사용자 승인·미종료 효과 없음과 현재 예산을 대조해야 한다. 기존 비용/예약/추가 승인 예산을 초기화하는 `InsertBudget` 경로를 재사용하지 않는다. compiler의 예산 값은 원래 정책을 보존한 것이며 잔여 비용 확인이나 실행권 발급을 대신하지 않는다.

각 Slice 입력에는 해당 경로·VR의 기대 결과·done_conditions·의존 ID를 전달한다. 다른 Slice의 상세 작업 지시를 전부 반복하지 않는다. 최종 평가에는 전체 VR 의미와 목표를 전달한다. 역할별 effort는 각 템플릿을 사용하고 계획 역할의 effort를 복사하지 않는다. 각 execution contract는 `DevelopmentSource`를 포함하며 입력 복원 시 원래 계획 본문 증거도 검사한다.

Frame/Blueprint는 고정 native 검사만, Gate 0는 설정된 독립 검토, Slice는 Blueprint가 선택한 fast 검사, checkpoint는 지정 영역 검사, final은 필수 full 및 A/B를 사용한다. 설정의 final 필수 검사는 Blueprint가 빼거나 약화할 수 없다. 단계별 역할 설정은 서로 복사하지 않는다. 계획의 높은 effort를 Slice에 일괄 적용하지 않는다.

`DevelopmentSettings.checks`는 구현 commit에서 사용할 승인 검사 카탈로그다. native Frame/Blueprint 정의를 이 목록에 혼입하지 않는다. 계획 작성 입력에 이 카탈로그·허용 경로·복구 상한과 `frame-v1`/`blueprint-v1` 본문 schema를 고정해 전달한다. 본문 schema는 외부 JSON Schema의 표준 키를 보존한 문자열로 summary에 포함한다. 하네스 wire의 snake_case/중복 키 제한을 풀지 않는다.

## 3. Blueprint 최소 schema

Frame의 최초 typed 계약은 `frame-v1`이다. `run_id`, `plan_revision`, `goals`, `acceptance_criteria`, `constraints`, `unresolved_decisions`를 보관한다. `harness.frame` native 검사는 identity·비어 있지 않은 목표/인수 조건·미결 결정 없음과 크기 제한만 확인한다. 내용의 적절성이나 사용자 승인을 추론하지 않는다. 미결 사항은 plan worker의 needs_decision 경로로 보내고, Frame 인수는 Blueprint 작성의 입력 준비일 뿐이다.

Blueprint 작성 입력에는 앞선 accepted plan Step의 `PlanningContext`(후보와 고정 본문 ref)를 연결한다. 같은 Run/revision·완료된 PASS batch·원래 producer 종료/회수·workspace를 확인하고 본문 증거를 검증한 뒤 claim한다. 공개 본문을 구조화된 진행 요약에 넣으며 이전 에이전트 대화나 평가자 비공개 입력을 넘기지 않는다. immutable input 복원과 후보 수집/저장에서도 같은 planning context를 확인한다. Gate 0는 Blueprint의 인수 batch에 기록된 동일 Frame을 함께 평가한다. 검증 batch의 `planning_context`를 고정하고 평가자 발급 및 최종 인수 tx에서 출처를 다시 대조한다. Frame의 본문 유실·출처 변경은 추가 평가자 발급 또는 최종 인수를 막는다. 이 연결은 의미 품질이나 Blueprint 승인을 대신하지 않는다.

artifact 평가 입력에는 현재 대상 본문 `target_body`도 고정한다. Frame·Blueprint의 공개 본문을 acceptance summary에 함께 제공하고 입력 복원 시 두 본문 증거를 검증한다. 보고서에 본문이 들어 있을 것이라고 추정하거나 참조 ID만으로 내용 검토를 완료했다고 보지 않는다. 기존 평가자 세션·다른 역할의 draft 평가는 전달하지 않는다.

```text
Blueprint:
  version, run_id, plan_revision, goals, non_goals
  acceptance_requirements: [{vr_id, expectation, evidence_kind}]
  slices: [{id, one_sentence_goal, paths, depends_on,
            done_conditions, vr_ids, fast_checks, checkpoint_after}]
  checkpoint_groups: [{id, slice_ids, checks, recovery_scope}]
  full_checks, final_review_scope, unresolved_decisions
```

Gate 0는 중복 ID, 누락 VR, 순환 의존, 없는 검사, 권한 밖 경로, 준비되지 않은 외부 Operation, 무한 재시도 예산을 확인한다. 이름만 있는 완료 조건을 통과시키지 않는다. 모든 미래 변경 경로를 완벽히 예측해야 하는 것은 아니다.

### 3.1 첫 Go 계약과 기계 검사의 한계

첫 DTO는 `domain.Blueprint`(`schema_version=blueprint-v1`)이며 `workflow.ParseBlueprint`가 1 MiB strict JSON과 승인된 `BlueprintBoundary`를 받는다. Boundary의 Run/revision·literal 변경 경로·CheckSpec·복구 횟수 상한은 하네스가 기존 승인 계약에서 공급한다. planner가 Blueprint 안에 승인값이나 임의 executable/args를 추가해 권한을 만들 수 없다. 초기에는 별도 외부 Operation 선언을 받지 않으며 이후 capability가 준비되면 계약을 명시적으로 확장한다.

VR의 `evidence_kind`는 처음에 `check | review`로 구분한다. Slice의 `done_conditions`는 `{vr_id, expectation, checks: [승인된 검사 ID]}`다. check 기반 조건은 해당 Slice의 fast 검사 참조를 필수로 갖는다. 모든 done_conditions.checks 참조는 카탈로그의 `Required=true` 검사여야 한다. 선택 검사는 fast/영역 목록에 진단 목적으로 추가할 수 있지만 완료 조건의 증거로 쓰지 않는다. 각 checkpoint 검사 목록에는 최소 한 필수 검사가 있어야 한다. review 기반 조건은 구체적인 기대 결과를 남기고 최종 역할별 coverage에서 확인하며, 해당 Slice에 불필요한 기계 검사/full을 억지로 붙이지 않는다. 빈 기대 결과·없는 VR·검사 참조는 거부한다. 문장이 충분히 구체적인지, 검사 내용이 실제 기대 결과를 증명하는지까지 문자열 길이나 키워드 규칙으로 PASS라고 판단하지 않는다. 이 부분은 Gate 0의 필요한 AI 점검·청사진 승인과 후속 실제 증거 평가가 담당한다.

기계 검사는 최대 128 Slice/256 VR·검사 참조에서 실행한다. 저장 배열 순서가 달라져도 ready Slice ID의 사전 순서로 같은 직렬 위상 순서를 만든다. checkpoint의 `checkpoint_after`는 그룹 구성 Slice가 모두 끝난 마지막 위치에 있어야 한다. recovery_scope는 해당 그룹 안의 Slice ID 집합이며 실제 복구 명령이나 파일 덮어쓰기 권한이 아니다. 명시 의존의 전이 closure만 `AffectedSlices`로 계산한다. 같은 파일을 수정했다는 이유로 관련 없는 Slice를 자동 무효화하지 않으며, 복구 시 그 진전 보존과 최종 통합 검증은 여전히 필요하다.

`harness.blueprint` native 정의는 이 필수 증거 규칙을 포함한 version 2/새 definition hash를 사용한다. 같은 version/hash로 판정 의미를 바꾸지 않는다. 이전 version 1 정의를 새 규칙으로 암묵 재실행하지 않으며 미지원 정의는 새 effect 발급 전에 거부한다. 아직 dev-feature 운영 활성화 전이므로 이번 변경은 운영 DB/진행 Run을 이전하지 않는다.

이 순수 검사 결과는 실행 순서를 나타내는 layout이며 **Gate 0 최종 PASS·청사진 승인·새 Plan 활성화가 아니다**. 첫 구현은 이 계약/기계 검사와 국소 영향 계산까지다. Frame/Blueprint 생성 Attempt, artifact gate, 승인 후 Plan 연결, progress/checkpoint 원장과 실제 recovery는 이어지는 구현 단위에서 같은 커널에 연결한다.

## 4. Slice 실행과 진전

초기에는 의존 가능한 Slice를 순서대로 실행한다. DAG 기반 병렬 구현은 기본값이 아니다. 각 Slice는 하나의 변경성 Attempt 주기를 사용하고 같은 Run의 누적 예산을 소비한다.

fast 검사 후 Slice를 수락하면 progress commit을 갱신한다. checkpoint 검증을 통과한 경우에만 checkpoint commit과 완료 범위를 갱신한다. 중간 commit은 worker가 정할 수 있지만 kernel이 인정한 진전과 복구 지점은 별도다.

### 4.1 Slice 변경 기준의 구현 계약

다음 변경성 Step의 입력과 후보 수집에는 같은 revision에서 앞선 Step들이 인수됐다는 사실과 마지막 commit 후보의 완료된 PASS batch를 함께 확인한다. 후보의 원래 producer·workspace·generation·contract와 증거를 확인하며, gate가 이어받은 후보를 새 worker의 산출물로 바꾸지 않는다. 이 인정 진전은 입력 manifest의 `progress`와 공개 진행 요약에 고정한다. claim 전 상태 재확인과 후보 저장 tx에서 동일 진전을 재확인한다.

첫 Slice는 Run worktree의 base OID, 이후 Slice는 이 인정 진전 OID부터 현재 committed HEAD까지 변경 범위를 계산한다. Git 조상 관계가 끊겼거나 현재 Slice 허용 경로를 벗어나면 인수하지 않는다. 후보 manifest에도 `progress`, `change_base_oid`를 보존한다. failed/current HEAD나 worker 보고서가 기준점을 정하지 않는다. 후속 Slice에 앞선 Slice의 정상 경로까지 요구하는 Run base→HEAD 비교는 사용하지 않는다.

이 연결은 기존 candidate/batch 원본을 사용하며 별도 진전 DB를 만들지 않는다. revision 간 재계획·checkpoint 인수·무효화/복구 원장은 후속 단위다. 이 계약 구현만으로 dev-feature 실행·청사진 승인·국소 복구가 완성됐다고 보지 않는다.

`workflow.ExpandDevelopment`는 승인 설정과 Blueprint 경계를 대조한 뒤 위상 순서의 `slice:<id>`, 해당 종료점의 `checkpoint:<id>`, 마지막 `final` 계약을 만든다. Slice에는 해당 fast 검사·경로·VR, checkpoint에는 그룹의 경로/VR 합집합·검사를 넣는다. final은 승인 설정의 검사에 Blueprint의 추가 full 검사를 중복 없이 합치고 템플릿 요구와 전체 VR·A/B를 보존한다. worker 역할과 evaluator 역할은 각 템플릿을 유지한다. 이 순수 확장은 실행 승인이나 예산 재발급이 아니다.

review 전용 Slice의 빈 fast 목록에 의미 없는 성공 검사를 생성하지 않는다. 실행 연결에서는 후보의 committed HEAD·범위·출처 확인을 거친 중간 진전 인수와 최종 A/B의 품질 인수를 구분해야 한다. compiler가 필수 fast 검사가 없는 Slice에만 `review_deferred`를 파생하고, kernel은 해당 실행 계약과 마지막 필수 full/A/B를 확인한 경로에서 빈 검증 목록을 허용한다. 관측 증거 없는 직접 판정은 거부하며 PASS 사유에 품질 이월을 기록한다. 설정에서 임의로 이 표식을 주입할 수 없고 일반 work/quick의 빈 검증 허용으로 확장하지 않는다.

Slice 사이에 전체 Golden 평가를 반복하지 않는다. 작은 수정마다 full을 실행하도록 기본 설정하지 않는다. 영향 범위가 예상보다 커지면 필요한 검사·checkpoint를 다시 정하고 plan revision을 올린다.

계획 전체가 인수됐더라도 실행 활성화 준비가 실패할 수 있다. coordinator는 준비의 증거 유실·정책/컴파일 오류·비용 부족을 같은 Gate 0 batch의 `development.activation_blocked` event로 기록하고 `waiting/approval`로 중단한다. 상태 조회의 `activation_block {batch_id, code}`로 원인을 알리며 Gate 0 PASS나 후보를 FAIL로 바꾸지 않는다. 반복 polling/재시작은 자동 활성화를 다시 호출하지 않는다. 실제 호출 context 종료는 영속 실패로 만들지 않고, 취소/version 경합은 현재 상태를 보존한다.

문제를 해결한 소유자는 기존 `blueprint_review`로 고정 출처/최신 Run version을 확인하고 `approve_blueprint`로 재시도한다. within_scope 정책에서도 이 오류 대기 뒤에는 명시 제어를 요구한다. call 한도 추가는 별도 owner 명령이며 재시도/새 revision이 한도를 초기화하지 않는다. 성공한 활성화/취소 뒤에는 과거 activation_block를 현재 오류로 표시하지 않는다. 준비 차단 조회는 원본 증거 본문을 다시 읽지 않으므로 본문 유실 원인도 안내할 수 있다.

## 5. 실패 후 국소 재작업

실패 입력은 후보, 검증 범위, 실패 VR/check, 원인 후보, affected slices다. 커널 정책은 다음 중 선택한다.

독립 gate에는 자기 worker Attempt가 없다. 실패 대기에서도 이전 producer를 gate의 CurrentAttemptID로 옮기거나 worker용 Decision을 위조하지 않는다. 종료된 실패 batch·상속 후보·원래 producer·동일 revision/계약/점유를 확인한 뒤 기존 Run을 `waiting/decision`으로 전환하고 `verification.recovery_waiting` event를 남긴다. 실패 Step/batch와 주변 accepted 진전·점유는 유지한다. 상태 조회의 `gate_failure`가 단계 이름, batch 버전, 후보/producer, 실패 결과·check 증거 참조·source_changed를 제공한다. 이는 저장된 실패 요약이며 증거의 현재 가용성 또는 복구 권한은 아니다. 실패 요약은 기존 Step/batch에서 읽고 별도 실패 원장을 복제하지 않는다.

이 대기 전환은 새 Attempt/검사를 발급하지 않으며 동일 실패 반복·재시작도 비용/버전을 추가하지 않는다. 미종료 검증을 최종 실패로 처리하지 않고 취소를 되돌리지 않는다. worker용 answer로 gate 실패를 수락하거나 새 batch를 임의 재시도할 수 없다. 준비된 국소 복구 capability가 해당 경계·증거·한도를 재검증하여 재개하기 전에는 대기/취소만 허용한다. 이 안전 중단 경계만 구현된 상태를 자동 국소 복구 완료로 간주하지 않는다.

- 현재 Slice 교정: 주변 진전을 유지하고 새 Attempt.
- 영역 복구: 영향 Slice·의존 결과를 invalidated하고, 기본은 영향/보존 범위를 지정한 유한한 복구 work Attempt로 새 commit을 만든다. 경로 전체를 checkpoint 내용으로 덮어쓰지 않는다. 전체 tree 복원도 통합 base/보존 범위와 충돌하면 허용하지 않는다.
- 재계획: Blueprint/계약 수정, 필요한 승인 갱신.
- 스킬 교정 대기: 확정 스킬 결함이면 I09 하위 Run 후 명시적 계약 revision으로 재개.
- 한도 소진/복구 불가: 대기 또는 실패 종료.

교정 Attempt는 fresh 세션과 이전 진행·실패·결정 요약이 기본이다. 명시적인 resume capability는 후속 확장이다. 기준 브랜치 전진은 I07에서 통합 검증/충돌을 구분한다. 충돌 해결은 같은 Run의 승인된 변경성 Step에서 수행하고 새 후보에 필요한 검사를 적용한다. 전용 base_update와 매 checkpoint 자동 갱신은 필수가 아니다.

복구 실행은 Git 작업과 DB 원자 tx가 아니다. 먼저 복구 effect·invalidation 의도를 기록하고 Git 작업 후 실제 상태를 확인한 뒤 Step 준비를 확정한다. 중간 장애면 새 writer를 시작하지 않고 reconcile한다.

첫 복구 계약은 새 execution revision으로 제안한다. 과거 accepted Step·실패 batch·candidate는 원래 revision에 남기고 보존/무효화할 Step 참조를 새 복구 출처에 기록한다. 이전 후보의 revision/producer를 새 번호로 바꾸어 인수된 것처럼 복제하지 않는다. 복구의 작업 기준은 명시적으로 고정한 실패 후보이며 품질을 인수한 progress와 구분한다. 새 writer를 발급하기 전에 실제 현재 HEAD/dirty·소유권·증거·누적 복구 횟수/전체 예산을 확인한다. source_changed/dirty를 그대로 자동 작업 기준으로 승인하지 않는다.

복구 실행 단위의 순수 확장은 다음 원칙을 따른다. checkpoint 실패는 승인된 recovery_scope와 명시 의존 관계를 사용하고, Slice 실패는 해당 Slice와 의존 결과를 사용한다. final 실패에 좁은 확정 원인이 없으면 전체 Slice를 잠재 영향 범위로 취급한다. 이미 실행한 영향 Slice만 한 교정 work 단위로 묶고, 미래 Slice를 미리 구현시키지 않는다. 이 단위의 경로/VR/fast 검사는 해당 Slice 계약의 합집합이고 구현 역할/effort를 유지한다. 이미 완료된 checkpoint는 보수적으로 재검증하며 새 worker를 만들지 않는다. 실패한 checkpoint와 아직 실행하지 않은 Slice/checkpoint, 필수 final full/A-B를 뒤에 배치한다. 보존 Slice를 다시 구현하는 worker는 추가하지 않는다. 경로를 공유하는 다른 Slice의 의미적 보존은 최종 인수에서 확인하며 경로 전체 복원을 지시하지 않는다.

`Blueprint.recovery_attempts`는 Run 전체에 누적할 복구 work 발급 상한이다. revision을 바꿔도 초기화하지 않는다. 실제 Claim에서 상한을 소진하면 coordinator는 `waiting/recovery_limit`과 allocation.suspended 사유를 저장하고 반복 발급을 멈춘다. 이는 추가 call 예산으로 해소되는 budget 대기가 아니다. 원래 청사진 한도 변경 capability가 없는 초기 구현에서는 사용자 취소/새 Run 선택을 남기며, resume_budget/retry_recovery로 우회하지 않는다. 순수 확장은 승인/예산 예약/무효화/Git 실행을 하지 않으며 원장/현재 증거를 대조한 커널 전환만 새 계약을 활성화할 수 있다. 한도가 0인 계획은 자동 복구를 생성하지 않고 대기한다.

발급 경로의 실제 상한은 고정된 원래 Blueprint 본문의 recovery_attempts다. 설정의 MaxRecoveryAttempts나 복구 revision sequence로 대체하지 않는다. Claim은 본문 증거를 읽은 뒤 동일 권한을 재확인하는 tx에서 기존 Run의 전체 Attempt를 세고 새 Attempt/예산 예약과 함께 집행한다. 각 recovery revision 첫 교정 Step의 work·decision_resume·submission_finalize 발급을 모두 포함하며, unknown/not_started도 발급 이력이므로 한도를 되돌리지 않는다. 실제 미시작에 대한 call budget 환급과 복구 발급 횟수는 별개다. 평가자와 이후 일반 Slice 발급은 복구 횟수에서 제외한다. 한도 소진은 recovery_limit_exhausted로 구분하며 일반 예산 추가 승인만으로 이 상한을 올리지 않는다. 자동 coordinator의 한도 대기 연결과 실제 복구 활성화는 별도 완료 근거가 필요하다.

복구 compiler의 `DevelopmentRecoverySource`는 직접 부모 snapshot/revision, 복구 revision 순서(sequence), 원래 실패 영역(origin_step), 이미 실행한 원래 workflow의 최대 진행 지점(executed_through), 고정 실패 후보/batch·진단 참조를 보관한다. 원래 Gate 0의 DevelopmentSource와 Blueprint 작성 revision은 유지한다. 실제 부모 계약의 실패 단계와 origin을 대조하며 복구 work 자체의 실패만 같은 원래 영역으로 연결한다. sequence는 lineage 식별과 상한 검사에 쓰며 실제 발급/소비한 Attempt 수나 예산 원장을 대체하지 않는다. 커널은 같은 Run의 누적 발급을 별도로 집행해야 한다.

executed_through는 현재 실패 위치와 부모의 실행 이력 중 더 뒤쪽 지점으로 검증하며 감소시킬 수 없다. 예를 들어 final 실패 후 전체를 교정하고 재검증 중 앞쪽 checkpoint가 실패해도 이미 실행한 후반 Slice를 미래 작업으로 되돌리지 않는다. 누적 실행 범위 안의 영향 Slice는 교정 목록, 나머지는 보존 목록에 넣고, 누적 지점 뒤에 있는 Slice만 일반 worker로 남긴다. 이 지점을 누락/임의 변경한 복구 제안은 거부한다. 이전 실험 복구 snapshot은 새 출처로 재컴파일하며 실제 실행 이력을 새 번호로 다시 해석하지 않는다.

`RecoverySource`는 kernel이 읽은 실패 경계와 고정 부모/원래 Blueprint에서 origin·sequence·executed_through를 결정론적으로 조립한다. 모델 호출·증거 쓰기·Run 변경은 없으며 발급 권한이 아니다. 원래 workflow의 순서 계산을 커널/coordinator에 복제하지 않는다. 설정/청사진 상한을 넘는 다음 sequence는 recovery_limit_exhausted로 구분하고 실제 누적 Attempt 상한은 활성화/claim에서 다시 확인한다.

`CompileRecovery`는 execution phase의 waiting/recovery 또는 명시적인 waiting/decision에서 다음 revision의 제안만 작성한다. 원문/신뢰 snapshot·등급·모델/effort·검사·정책 비용은 직접 부모와 원래 승인 계획에 대조한다. 다른 저장소 후보, source_changed, 다른 부모/영역, 초기화한 순서, 상한 초과는 거부한다. 복구 중에도 초기 청사진 승인 `ActivateDevelopment` 경로로 새 계약을 밀어 넣을 수 없다. 해당 경로는 Recovery가 있는 Plan을 명시 거부한다.

복구 입력은 고정 실패 후보를 accepted_progress로 표기하지 않는다. 교정/보존할 Slice의 기대 결과와 공개 실패 check 출력·종료된 평가 보고서를 전달하며 평가자의 비공개 입력/세션을 전달하지 않는다. ContextAssembler는 직접 부모와 실패 증거, 원래 Frame/Blueprint 참조를 복원 시 확인한다. compiler/입력 조립은 실제 DB상의 실패와 예산/소유권 승인이나 현재 Git 상태 확인을 대신하지 않는다.

커널의 내부 coordinator 전용 ActivateRecovery는 현재 waiting/recovery 또는 waiting/decision Run/version과 실제 검증 실패 batch·candidate·원래 producer·직접 부모 Plan을 대조한다. 원래 활성 execution Plan의 DevelopmentSource와 Gate 0 PASS/인용 증거, 이전 accepted 단계/검증 증거, 종료·회수된 Attempt/effect 및 같은 세대의 소유 worktree를 확인한다. tx 밖에서 compiler 제안과 현재 clean HEAD=실패 후보를 확인하고, tx 안에서 같은 상태·누적 복구 한도·남은 call capacity를 재확인한 뒤 새 Plan/Step·Run revision·event를 함께 저장한다. 기존 cost/time budget을 쓰거나 초기화하지 않으며 Git 변경/새 Attempt도 발급하지 않는다.

복구 활성화의 멱등 receipt는 기존 (Run, parent_revision+1)의 immutable Plan과 그 Recovery 출처다. 같은 실패/source 재전송·동시 호출은 같은 PlanRecord를 반환하며 새 큐/전용 실행 원장을 만들지 않는다. 재전송이 이후 취소나 더 진행한 Run 상태를 되돌리지 않는다. 실패 판정과 accepted 기록은 원래 revision에 남긴다. 현재 entry는 commit을 대상으로 실패한 독립 gate와 dev-feature execution의 mutable work를 지원한다. Slice/repair의 검증 실패도 기존 worker를 무제한 재개하는 대신 같은 bounded revision 경로로 보존한다. 해당 worker의 CurrentAttemptID/producer는 유지하고 종료·회수·같은 세대 및 후보/계약을 대조한다. 공개 gate_failure는 이 검증 경계를 설명하며 worker를 gate로 바꾸는 뜻이 아니다. quick 작업과 계획 작성의 기존 사용자 Decision 경로는 유지한다. source_changed/dirty·계획 artifact 실패·프로세스 실패·자동 coordinator의 disposition 연결은 별도 처리하며 무조건 복구 work로 재발급하지 않는다. 초기 승인용 ActivateDevelopment와 섞지 않는다.

후보 수집은 Plan의 Recovery와 immutable input contract의 Recovery/원래 DevelopmentSource가 일치하고 같은 Run/저장소/revision/공간 generation인지 먼저 확인한다. 첫 `recovery:<origin>` work는 progress가 없어야 하며 고정 실패 OID→현재 committed HEAD의 delta만 승인 경로와 대조한다. 이후 Slice는 새 revision에서 인수한 progress OID를 사용하며 실패 OID로 되돌아가지 않는다. 현재 HEAD를 임의로 기준점으로 삼지 않고 기존 Git ancestry 검사로 이력 재작성도 거부한다. candidate manifest에는 별도 recovery 출처와 change_base_oid를 남기며 실패 후보를 accepted progress로 바꾸지 않는다. 활성화 시 현재 HEAD/dirty를 관측하며 실제 local executor의 Start에서도 기존 Git 관측을 재사용해 immutable recovery contract와 대조한다. fresh work는 progress가 없으면 고정 실패 후보, 있으면 새 revision의 accepted progress와 clean HEAD가 일치해야 한다. 불일치면 프로세스 호출 전에 not_started/conflict로 거부한다. 명시적인 decision_resume/submission_finalize는 기존 dirty 진행 보존 규칙을 유지하며 질문 전 커밋을 강제하지 않는다. 관측과 프로세스 생성 사이의 외부 사람/도구 변경을 OS 격리로 차단한다고 주장하지 않으며 소유권·사후 후보 검증을 유지한다. 자동 dispatcher와 실패 disposition 연결은 후속 단위다.

같은 파일을 두 Slice가 순차 수정하는 것은 정상일 수 있다. 경로 겹침만으로 실패시키지 않는다. 영향이 불명확하면 뒤쪽 단계와 최종 통합 검증을 재실행한다. 정교한 자동 dependency inference는 보류한다.

### 자동 복구 준비와 사람 결정의 구분

`QueueDevelopmentRecovery`는 실행 phase의 실제 committed 검증 실패를 `waiting/recovery`로 고정하고 event를 남긴다. 반복 호출은 같은 상태를 반환하며 비용/Attempt를 발급하지 않는다. `AdvanceDevelopmentRecovery`는 이 사유만 소비하여 결정론적 RecoverySource 계산→검증된 ActivateRecovery를 수행한다. 프로세스 종료 뒤 daemon이 재시작해도 같은 실패/부모를 사용한다. 원래 decision/approval/budget 대기를 자동 준비로 재해석하지 않는다.

준비의 한도 소진·증거/정책 문제·HEAD/dirty 등 오류는 실패 batch ID와 분류 code를 `development.recovery_blocked` event에 기록하고 같은 tx에서 `waiting/decision`으로 바꾼다. 이후 polling/재시작은 준비를 반복하지 않는다. 호출 context의 종료는 영속 실패로 만들지 않고 다음 복구 시점에 이어간다. 준비 중 취소/다른 명령이 version을 바꿨으면 그 상태를 덮어쓰지 않는다. decision 대기를 다시 자동 준비로 바꾸는 권한은 이 내부 queue API에 없으며 명시적 사용자 제어/조건 재확인을 별도로 제공해야 한다.

상태 조회의 `recovery_block {batch_id, code}`는 현재 decision 대기의 실패 batch에 연결된 가장 최근 차단 event를 보여 준다. 원래 `gate_failure` 결과와 분리하고 recovery 준비/새 revision/취소 상태에서는 과거 blocker를 현재 오류로 표시하지 않는다. 별도 실패 table이나 상태 캐시는 만들지 않는다.

소유자는 HTTP `/v1/run/retry_recovery` 또는 CLI `run retry_recovery`에 `{schema_version:"v2", run_id, version}`을 전달해 현재 차단된 준비를 다시 큐에 넣는다. 소유자·현재 버전·실제 같은 실패/점유·실행 종료를 tx 안에서 재확인하고 actor/version/batch 감사 event와 wait_reason 변경을 함께 저장한다. stale/중복 명령은 conflict로 반환하므로 상태를 다시 조회한다. worker 토큰, answer payload, 일반 decision 대기, 취소 상태는 이 명령으로 재개할 수 없다. 재시도는 실패 수락/원래 Blueprint 변경/복구 회수·call/time 예산 증가가 아니다. 실제 준비/활성화가 다시 증거·HEAD·정책·누적 한도를 검사하며 여전히 문제가 있으면 decision으로 다시 중단한다. 복구 한도 소진은 call 예산 추가나 이 명령으로 해제하지 않는다.

공통 RunDriver는 명시적인 development 조립과 개발 planner/자동 복구/관측/검증 port가 있을 때만 이 workflow를 실행한다. ready gate는 worker Claim 없이 BeginVerification으로 진행한다. planning 전체 인수는 Run 완료가 아니라 원래 승인 정책의 owner 대기 또는 within_scope 활성화로 연결한다. execution commit 검증 실패는 recovery 준비로, recovery 대기는 준비 소비로 연결하고 기존 decision/approval 대기는 자동 재해석하지 않는다. 미조립 workflow도 기존 실행 관측/회수와 취소는 유지한다.

로컬 daemon은 native Frame/Blueprint 검사·compiler·개발 활성화·자동 복구·후보 관측을 같은 커널에 조립하고 Router/RunDriver에 development capability를 명시한다. 기본 Router 또는 quick-only 조립은 개발 요청을 수락하지 않는다. 현재 자동 접수는 인증된 명시 분류·risk_reviewed·validated 목표에 한정하며 기존 보호/거버넌스 경로 제한을 유지한다. 자연어 자동 분류·원격 PR/merged 목표를 이 조립으로 암묵 개방하지 않는다.

실제 임시 Git/SQLite/evidencefs/OS CLI helper 시나리오는 Frame→Blueprint→Gate 0→Slice a→Slice b의 committed 검사 실패→b만 교정하는 새 revision→checkpoint→full/A-B→결과 보존/worktree 제거→명시 local integration→branch 폐기를 확인한다. 보존 a의 worker 재호출, gate의 가짜 worker, 매 Slice A/B 반복, 이전 실패 이력 교체가 없어야 한다. 외부 유료 모델이나 운영 repository 전환을 대신 검증한 것은 아니다.

`read(result)`는 execution phase의 모든 Step 인수를 확인하고 마지막 `final` gate의 후보·완료 batch·증거를 반환한다. gate에 worker를 위조하지 않으며 원래 producer/이전 인수 후보를 대조한다. Frame/Gate 0 또는 중간 Slice의 PASS를 최종 결과로 제공하지 않는다. 이 결과를 기존 I07 local integration과 I13 후처리가 사용한다. planning artifact gate의 실패 뒤 새 계획을 자동 재구성하는 기능, 초기 원격 완료 목표는 별도 capability이며 현재 안전 대기/취소 경계를 유지한다.

## 6. 커버리지와 A/B

큰 변경은 VR·영역·경계별 검토 manifest를 만든다. A/B 입력이 잘리면 누락 영역을 남기고 INCONCLUSIVE로 처리한다. 입력을 나눌 경우 영역 간 상호작용도 통합 검토에 포함한다. 한 평가가 보지 않은 파일을 다른 평가가 봤다는 사실만으로 역할별 필수 검토를 충족했다고 추정하지 않는다.

최종 A/B는 현재 candidate와 full evidence를 사용한다. checkpoint Verdict는 부분 증거이지 최종 인수 대체가 아니다. final PASS 뒤 Integration은 I07에 위임한다.

## 7. 계획·승인 무효화

승인 출처는 승인된 설정의 `blueprint_approval_mode`로 명시한다. `within_scope`는 최소 한 독립 Gate 0 검토의 PASS와 기존 승인 경계 확인을 전제로 커널 정책 승인을 기록하는 방식이다. `owner`는 고정 Blueprint 후보에 대한 요청자의 명시 승인을 필요로 한다. 이 경우 Gate 0의 AI 검토를 생략하려면 같은 고정 본문의 native 검사를 Gate 0에도 두며, 기계 PASS를 사용자 승인으로 간주하지 않는다. 누락된 설정을 암묵적 승인으로 해석하지 않는다. 이 옵션은 승인 출처를 구분하며, 필수 full/A/B·예산·범위나 기준 변경 승인을 낮추는 옵션이 아니다. 커널의 `ActivateDevelopment`는 실제 완료된 Frame/Blueprint/Gate 0, 같은 후보·batch version·Run version·소유 공간·종료된 Attempt/effect를 확인하고 고정 증거를 검증한다. 활성화 직전 기존 verificationOutcome으로 Gate 0의 보고서·인용 EvidenceRefs·coverage·판정을 다시 확인한다. 보고서 파일만 남았다고 과거 PASS를 그대로 승인하지 않는다. 종료·회수된 Attempt에 남은 역사적 unknown/executing 시작 이력은 동일 Run/Attempt의 입력·출력·원본 출력·transcript 증거를 기존 종료/후처리 규칙으로 검증한 경우만 허용한다. 실제 미종료 effect와 pending 시작은 차단하고 역사적 시작 결과를 성공으로 덮어쓰지 않는다. tx 밖에서 다음 계약을 컴파일한 뒤 같은 상태를 tx 안에서 다시 대조한다. owner 호출은 인증된 요청자와 명시한 대상에만 허용하며, 빈 actor는 내부 within_scope 정책 경로 전용이다. transport에서 누락된 사용자 신원을 빈 actor 정책 경로로 바꾸면 안 된다.

승인 receipt·새 Plan/Step·Run revision CAS·event를 한 tx에 저장한다. 명령 재전송/동시 호출은 같은 receipt를 반환하고, 같은 command ID의 다른 내용은 거부한다. 활성화는 Attempt를 만들거나 기존 비용/예약/추가 승인 한도를 초기화하지 않는다. 남은 최소 작업 호출과 최종 평가 호출이 현재 call budget 안에 들어가는지 확인한다. model-time 예약/한도는 그대로 유지하고 이후 각 claim에서 기존 규칙으로 확인하며 활성화가 전체 실행 시간 확보를 보장하지 않는다. 중간 저장 실패는 revision/Step/receipt를 함께 롤백한다.

사용자 제어는 기존 인증된 HTTP/CLI 경로의 `blueprint_review`와 `approve_blueprint`를 사용한다. `rd-harness run blueprint_review`는 `{schema_version:"v2",run_id}` 요청으로 승인 가능한 고정 Frame·Blueprint 공개 본문, source 참조, Run/plan/batch 버전과 승인 모드를 반환한다. 이전 대화나 평가자의 비공개 입력을 제공하지 않는다. 조회는 컴파일·승인·새 Attempt·예산 변경을 하지 않고, 증거 I/O 후 취소/계획 변경을 다시 확인한다. 조회한 내용은 승인 권한이나 실행 완료가 아니다.

`rd-harness run approve_blueprint`의 control payload는 `development: {command_id, expected_version, gate_batch_id, gate_batch_version, target}`를 포함한다. target은 조회의 `source.blueprint.candidate.target`, batch 정보는 같은 source, expected_version은 조회의 run_version이다. command_id는 사용자 클라이언트가 한 승인에 부여하고 재전송 시 그대로 유지한다. 인증된 owner만 제어하며 작업자 토큰·빈 신원·다른 Run 소유자는 거부한다. 다른 action에 approval payload를 넣어도 무시하지 않고 거부한다. stale target/version은 conflict이며 다시 조회한 계획을 검토해야 한다. 성공과 동일 명령 재전송은 같은 승인 receipt를 반환하고 dispatcher를 깨울 수 있지만 직접 모델을 호출하지 않는다.

owner 모드의 Gate 0 인수 후 coordinator는 `AwaitDevelopmentApproval`로 Run을 `waiting/approval`에 둔다. 실제 고정 Gate 0/source를 대조하고 기존 Run CAS와 event를 한 tx에 저장한다. gate의 가짜 worker/질문 Decision이나 별도 승인 큐를 만들지 않는다. 인수된 Step·후보·batch는 유지하고 Run worktree의 점유도 보존한다. 같은 상태에서 반복 호출/서비스 재시작은 버전·비용을 추가하지 않는다. within_scope 정책에 불필요한 owner 대기를 적용하지 않는다.

승인 대기에서는 일반 claim·완료가 불가능하다. 조회와 정확한 owner 승인 및 취소는 가능하며, 승인 tx만 새 execution revision과 `active` 전환을 함께 수행한다. 대기 이유가 budget/decision 등 다른 것인 Run을 이 경로로 풀 수 없다. compiler는 active 또는 approval 대기에서 계약 제안만 준비하며 Run 상태를 바꾸지 않는다. 대기 중 예산 추가 승인이 Run version을 바꾸면 최신 공개 계획을 다시 조회하고 승인한다.

이 제어/대기 경로는 준비된 커널 API이며 daemon의 개발 planner/자동 dispatch·approval 안내 UI·MCP 사용자 제어 확장은 아직 연결 전이다. 미조립 capability는 unsupported로 응답한다. 실패/취소·review-only 진전 처리와 함께 연결하여 개발 workflow를 활성화한다.

정상적인 구현 commit마다 Blueprint 승인을 다시 받지 않는다. 목표·범위·위험·필수 검사·예산이 승인된 경계를 벗어나면 영향 부분에 대해 다시 확인한다. 인수 승인은 현재 후보/통합 대상에 연결한다.

quick-change에서 dev-feature로 전환할 때 Run ID와 원본 증거를 유지한다. 이미 수행한 작업은 Blueprint 입력으로 쓸 수 있지만 Gate 0·승인을 자동 완료했다고 기록하지 않는다.

## Go 구현 명세

`workflow/development.go`는 Frame/Blueprint/Gate0/Slice/Checkpoint/Full/Evaluation의 Go 정의를 조합한다. Blueprint JSON은 typed DTO로 decode/Validate하며 VR/Slice ID unique, dependency 존재, cycle을 검사한다. 저장 순서와 별개로 stable topological order를 생성하고 동일 입력의 다음 ready Slice가 바뀌지 않게 한다. 병렬 DAG scheduler는 만들지 않는다.

progress/checkpoint 갱신은 해당 Slice의 현재 candidate/검사 범위를 확인한 수락 tx에서 수행한다. checkpoint 이전의 수락된 결과를 보호하고, `AffectedSlices(blueprint, failureScope)`는 명시 dependency의 전이 closure를 계산한다. 영향 불명은 최종 통합 검증 확대 정책으로 남기며 파일명만으로 완전한 의미 의존성을 추정하지 않는다.

복구 spec에는 checkpoint, 현재 expected HEAD, 영향/보존 Slice, Slice별 시작/종료 progress OID와 commit 구간, 통합 base, 계획 revision을 기록한다. 기본은 같은 커널의 purpose=recovery work Attempt이며 새 commit/diff와 보존 요구를 검증한다. 자동 최적화는 구간 소유가 명확한 비병합 커밋을 중복 없이 역순 revert할 때만 허용한다. merge/rebase로 구간이 불명확하거나 후속 변경에 간섭하면 자동 revert를 하지 않는다. 충돌은 임의 해결/전체 파일 복원하지 않고 중간 상태를 보존한 뒤 한도 내 recovery Attempt 또는 사용자 결정으로 보낸다. revert exit 0도 의미 의존성 보존의 증거가 아니므로 영향/인접 영역과 최종 통합 검증을 수행한다. Git commit 전/후 crash를 각각 주입해 이미 반영된 복구를 다시 적용하지 않게 한다. branch reset/force는 자동 복구 경로에 없다.

Integration 대기로 생긴 수정 Step도 같은 kernel claim/AgentExecutor를 사용한다. 전용 dev worker/메모리 lock을 추가하지 않는다. 여러 Slice fixture는 3~4개로 시작해 가운데 실패·앞선 진전 보존·필요한 뒤쪽 무효화·최종 A/B를 관찰한다.

## 8. 구현 Slice·인수

| Slice | 구현 | 완료 |
|---|---|---|
| I08-S1 | Frame/Blueprint/Gate 0 | 불완전 계획·검증 불가·순환 의존 거부 |
| I08-S2 | Slice/VR/진전 기록 | progress/checkpoint 분리, 다음 Slice가 진전을 잃지 않음 |
| I08-S3 | 복구 effect·invalidation | T11 push 후 새 복구 commit·영향 밖 진전 보존·DB 재개 일치·중간 장애 복구 |
| I08-S4 | full/coverage/final A/B | 필요한 검토 범위 누락·잘림으로 성공하지 않음 |
| I08-S5 | quick 전환·승인·하위 교정 대기 | 같은 Run ID, 비용 유지, 새 gate 우회 없음 |

완료: 실제 여러 Slice의 프로젝트 fixture에서 한 영역을 실패시키고, 전체를 처음부터 반복하지 않으며 같은 Run에서 검증된 결과까지 복구한다. 매 Slice 전체 Golden을 돌리는 구현은 완료 조건과 맞지 않는다.

### R5 계획 실패의 유한 재구성

Frame/Blueprint/Gate 0 실패는 기존 증거 수집·종료 뒤 같은 Run에서 decision 대기에 둔다. coordinator는 원래 planning 계약 내 최대 3개의 새 planning revision을 만들 수 있다. SQLite planning_revisions 원장은 스킬 발행 재개나 커밋/프로세스 재시작으로 초기화되지 않는다. 동일 승인 command는 기존 계획 receipt이며 다른 의미 재사용은 conflict다.

`retry_planning` control의 planning_retry는 command_id·expected_version·step_id·reason을 받는다. 실패 batch/candidate/검사 증거와 실행 종료, skill_review 경계를 재확인한다. source 변경/근거 유실/예산 부족/한도 초과는 대기를 유지하고 자동 재시도하지 않는다. coordinator의 준비 실패는 planning.retry_blocked 이벤트로 남기며 재시작이 새 모델 호출을 발급하지 않는다.

새 compiler snapshot/ExecutionContract는 이전 실패·증거 참조·revision·사용한 재계획 수를 포함한다. 새 Frame부터 영향 계획을 다시 작성하고 이전 PASS를 자동 승계하지 않는다. 기존 원문·Run ID·총/사용 예산·이전 계획과 증거는 보존한다. 실행 단계의 기존 국소 recovery와 별도 정책이지만 큐/실행권/비용 원장은 공유한다.
