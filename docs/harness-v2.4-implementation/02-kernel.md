# I02 — 공통 접수·커널·큐·예산

[오버뷰](README.md) · P1 · 선행 [I00](00-contracts.md), [I01](01-storage.md) · 연결 [I03](03-execution-lifecycle.md), [I06](06-quick-workflows.md)

## 1. 책임과 산출물

예정 파일: `internal/kernel/{commands,intake,dispatcher,transitions,budget,decisions,reconcile}.go`, `internal/workflow/{registry,planner}.go`.

커널은 어떤 작업을 실행할 수 있는지, 결과가 현재 계약에 해당하는지, 다음 단계로 갈 수 있는지를 결정한다. 큐는 실행 순서만 담당한다. AI와 어댑터는 상태를 직접 업데이트하지 않는다. 여기서는 fake port로 실행 흐름을 검증한다.

## 2. 접수와 계획

입력 DTO는 I00 envelope와 `project_id, repo_id, original_text, attachments, payload, external_identity, requested_goal, preferences`를 포함한다. 원문·payload·첨부 식별은 전체 보존하며 공급자 토큰 등 시크릿은 저장에서 제외한다. 실행 컨텍스트에는 필요한 부분만 전달한다.

canonical input hash는 의미 있는 입력 필드와 schema_version으로 계산한다. 수신 시각·재전송 번호 같은 변동 메타데이터는 제외한다. 같은 외부 키의 다른 본문은 새 Run으로 몰래 만들지 않고 conflict다. 명시적인 후속 요청이면 새 외부 키를 사용한다.

접수 시 지원 workflow와 위험 하한을 결정한다. 의미상 모호한 요청은 planning 상태에서 분류 Attempt를 발급하고 그 비용을 기록한다. 보호 경로·외부 쓰기 여부 등 결정론적 조건은 AI가 낮출 수 없다. 분류 자체가 끝없이 반복되지 않도록 분류 한도를 둔다.

계획 해석 입력: workflow@version, grade preset, trusted project profile, 사용자 한도, actor 권한, adapter 지원, 활성 통제. 출력: ExecutionPlan revision, Step 목록, 필요한 승인, 필수 평가 예비분, 선택 근거. 부족한 필수 설정이나 미지원 workflow는 Waiting이다.

AI 분류/계획이 필요한 경우 먼저 `phase=bootstrap` 계획을 만든다. 읽기 역할·trusted 기본 스킬·유한한 planning 예산만 포함하며 실제 변경 작업을 허용하지 않는다. 그 계약을 고정한 뒤 planning Attempt를 실행하고, 확정 계획은 새 revision의 `phase=execution`으로 발행한다. 신뢰 설정은 프로젝트 등록이 지정한 정확한 revision/blob 또는 runtime snapshot에서 해석하며 후보 설정을 다시 읽어 낮추지 않는다. 준비된 bundle/계약 hash가 없으면 해당 Step을 ready로 만들지 않는다. 규칙만으로 분류 가능한 요청은 이 AI Attempt를 생략한다.

## 3. 준비 작업 선택과 claim

ready 조건: Step ready, next_eligible_at 도달, 선행 Step 충족, 현재 revision, 필수 승인 충족, 실행 슬롯·예산 가용. Run planning에서는 bootstrap 계획/분류 역할만, active에서는 실행 계획의 작업/평가 역할만 허용한다. FIFO를 기본으로 하며 같은 우선순위는 ready_at/ID로 안정 정렬한다. 큐 조회 결과는 실행 허가가 아니다. claim tx에서 다시 확인한다.

```text
DispatchTick:
  reconcile 완료/서비스 ready 여부 확인
  candidates := ready Step + submitting/verifying 중 진행 가능한 Step 조회
  각 Step에서 상태·결과로 NextAction 계산 (순수 Go 함수)
  AllocateNextAction transaction:
    reload run/step/current cycle; assert state + plan + no cancel + dependencies
    check workspace owner/generation, role conflicts, action slot + retry ordinal
    reserve budget (A/B는 두 역할 모두 확보, 필수 gate 예비분 보호)
    work/plan/finalize/evaluator이면 Attempt + start effect
    checker이면 check effect + budget; 모델 Attempt를 억지로 만들지 않음
    상태/current pointer/행동 유일성/event를 함께 기록
  외부 lifecycle/check 호출은 transaction 밖에서 수행
```

처음에는 변경성 실행 하나만 허용한다. stable 조회는 별도 stable_view 공간에서 프로젝트당 하나로 제한하며 작업 worktree와 겹치지 않는다. 조회 중인 공간 갱신은 공통 reservation으로 막는다. 변경성·고정 후보 평가·독립 조회/계획·관리 명령을 구분한다. 관리 명령은 AI 작업의 완료를 기다리지 않으며, 독립 조회도 변경 중인 workspace를 고정 후보로 간주하지 않는다. A/B 병렬은 무제한 큐 병렬성과 다르다. evaluation batch를 생성하고 정해진 두 역할의 Attempt를 같은 후보 reservation 아래 예약한다. 기계 검사와 구현은 그동안 겹치지 않는다.

`NextAction`/`AllocateNextAction`은 kernel 내부 함수이며 별도 verification daemon/큐가 아니다. submitting의 후보/보고가 확정되면 verifying 전이와 batch 생성을 한 tx로 묶는다. gate는 ready에서 같은 batch 생성 경로로 진입한다. 검사 결과 저장 후 다음 평가 발급 전 crash도 DB의 미완료 행동 조회로 이어 간다. 기존 effect가 unknown이면 재발급하지 않고 I03으로 회수한다. 마무리는 submitting → ready(next_purpose=submission_finalize) 후 같은 발급 경로를 사용한다.

메모리 wake-up이 누락돼도 주기적인 ready 및 미완료 Step 진행 조회로 이어 간다. busy loop를 피하고 기다릴 일이 없으면 제한된 polling/event 대기를 사용한다. scheduler의 중단은 현재 Attempt의 종료 확인을 대신하지 않는다.

## 4. 제출·결과·상태 경합

SubmitAttempt는 현재 token, plan, Attempt, Workspace generation을 확인한다. BeginStart 토큰으로 starting 중 들어온 제출도 접수하되 종료 확정은 관측/회수 driver를 기다린다. 제출 receipt와 submitting 전이를 먼저 저장하고 응답한다. 이미 동일 제출을 접수했다면 동일 receipt를 반환한다. 다른 payload로 재제출하면 충돌이다. 그 뒤 lifecycle driver가 종료와 회수를 진행한다. needs_decision도 같은 접수/종료 경로를 사용하되 후보 검증 대신 Decision 생성과 blocked 전이로 연결한다. 종료 확인 전 정상 종료나 공간 해제를 선언하지 않는다.

재전송은 caller 인증과 기존 command/receipt의 actor·scope·payload hash를 먼저 대조한다. 이미 접수한 동일 명령의 receipt 반환은 새 행동이 아니므로 token revoke 이후에도 가능하다. 신규 명령은 반드시 현재 token 권한을 확인한다. 조회/계획처럼 Workspace가 없는 Attempt는 generation을 위조된 임의 값으로 채우지 않고 해당 계약의 optional 필드 규칙을 적용한다.

내부 결과 수집은 Attempt/effect/batch 식별과 후보·계약을 확인한다. Run version만 오래됐다는 이유로 정상 B 결과를 버리지 않는다. 최신 상태에서 CAS를 재시도하고, 실제 cancel/plan 변경/후보 변경이면 stale로 보존하되 진행 근거로 사용하지 않는다.

Run Done 조건은 I00의 goal predicate + 미확인 작업 실행 없음 + 필수 execution 정리 완료다. post_run 자원 폐기는 I13의 별도 상태로 계속한다. 에이전트 exit code 0, 제출 접수, artifact 저장 하나만으로 Done이 되지 않는다.

## 5. 예산과 비용

Run budget을 모델 호출·실행 시간·관측 가능한 토큰/금액으로 구분한다. step_budget은 상위 잔여 한도 안에서 배정한다. planning·repair·evaluation·분류도 예산 소비다. 사용자 대기는 별도 시계다.

- 실행 전 reserve, 결과 회수 후 settle한다. A/B는 둘 모두의 예상 자원을 예약한 뒤 실행한다. batch/role의 동일 budget owner key를 발급과 재시작에서 재사용하며 각 Attempt 시작 때 중복 예약하지 않는다.
- 실제 사용량이 예약보다 많아도 사실대로 기록한다. 초과를 0으로 자르지 않고 다음 실행을 막는다.
- 사용량이 unknown이면 0으로 정산하지 않는다. 설정한 보수적 예약을 유지하거나 계측 불명 상태를 표시하고 집행 가능한 한도로 운영한다.
- provider cumulative usage와 child usage 중복 여부를 source metadata에 남긴다.
- 하위 개선 Run의 사용량은 child ledger에 한 번 기록하고 parent 집계로 연결한다. 두 원장의 단순 합산으로 이중 과금 통계를 만들지 않는다.
- 종료·정리에 유한한 별도 시간 예비분을 둔다. 구현 예산이 끝났다고 Stop/Collect를 생략하지 않는다.

토큰 hard cap 미지원이면 시간 제한으로 대체할 수 있지만 금액 상한 보장이라고 보고하지 않는다. 전체 기본 한도가 없는 요청은 실행을 열지 않고 설정 부족을 반환한다.

## 6. 실패·재시도 정책

정책 입력: 실패 종류, 단계·오류 지문, 지역/Run 시도 수, 남은 예산, 실제 진전, 영향 범위. 출력은 `retry_same, replan, wait, fail, cancel` 중 하나다.

transient 기본 재시도 1회. 품질 FAIL은 교정 지시와 다음 후보가 있어야 재시도한다. 같은 실패 지문·동일 후보·새 정보 없음이 반복되면 자동 반복을 멈춘다. 지문은 검사 ID·정규화 오류·관련 경로 등으로 만들며 토큰/시각 같은 변동 텍스트에 좌우되지 않게 한다.

provider_quota는 일반 transient와 분리한다. 확인 가능한 retry-after, quota 재확인 횟수, Run 만료/사용자 재개 정책을 저장한다. 대기 시간을 active execution에서 제외하되 발생한 비용과 실패 호출은 보존한다. 품질 교정 횟수와 quota 재확인 횟수는 별개이고 둘 다 무제한이 아니다. 자동 provider 전환은 계획/권한/잔여 예산이 허용해야 한다.

종료 불명, 증거 저장 실패, sync 결과 불명은 작업을 재실행하는 문제가 아니다. 먼저 각 관리 operation을 확인·정리한다. 재계획·grade 변경이 누적 사용량이나 실패 횟수를 초기화하지 않는다.

## 7. 결정과 취소

기초 Decision은 P1에 구현한다. worker의 needs_decision 제출은 dirty 여부와 무관하게 질문/진행 상태를 먼저 영속화한다. 종료·회수 후 Run waiting(decision), Step blocked로 연결하며 미커밋 진행은 Run worktree를 그대로 보존/blocked로 둔다. 별도 마무리 AI를 질문 전에 실행하지 않는다. lifecycle 장애가 있으면 질문은 노출하되 그 장애를 primary wait reason으로 유지한다. 답변은 저장할 수 있어도 종료·정리·보존 blocker가 해소되기 전 새 Attempt를 시작하지 않는다. 유효 답변은 같은 Run/Step의 새 Attempt 입력이 된다. 범위/위험이 달라지면 plan_revision과 영향 결과를 갱신한다. 중복 요청·stale 답·취소 우선순위를 I00 전이로 검사한다. 공간은 재구성 가능한 진행을 보존했을 때만 반환한다. actor, kind, target plan/candidate, 요청 내용, 유효 조건, 답을 저장한다. AI는 답의 의미를 제안할 수 있지만 actor 인증이나 권한을 만들어내지 않는다. 모호한 고위험 답은 재확인으로 남긴다.

RequestCancel tx는 cancel intent, stopping 상태, worker token revoke, stop effects를 기록한다. starting 중에도 취소할 수 있다. 아직 spawn하지 않았다면 effect를 cancelled로 끝내고, spawn 여부 불명이면 observe로 확인한다. 취소가 먼저 기록된 경우 이후 PASS는 감사 자료일 뿐 Done을 만들지 못한다.

waiting은 ‘모든 커널 작업 중지’가 아니다. 정리·remote 확인 같은 제한된 관리 effect는 가능하다. 새 구현·평가 Attempt는 정책이 허용한 재개 후 발급한다. 모든 wait에는 reason, blocker reference, resume predicate가 있어야 한다.

## 완료 후 후처리 연결

I13의 terminal 후처리 등록은 Run terminal CAS/event와 같은 tx에 둔다. commit 뒤 wake를 보내고 기존 관리 effect 처리 경로가 정리를 수행한다. terminal Run에서도 소유 자원 정리·결과 관측은 가능하지만 일반 실행 NextAction/새 Attempt는 발급하지 않는다. 늦은 Integration 관측과 cleanup retry는 같은 후처리의 미완료 자원만 재평가한다. 모델 실행 예산과 구분한 유한 관리 기한/재시도를 사용하고, 정리 실패를 코드 교정 작업으로 보내지 않는다.

## Go 구현 명세

`kernel.Service`는 state store, workflow resolver, lifecycle driver, 검증 서비스, clock·ID 생성기를 생성자에서 받는다. Clock은 현재시각/타이머를 테스트할 최소 포트만 제공한다. 전역 singleton·service locator를 만들지 않는다. API handler는 Service 명령을 호출하고 SQL을 알지 못한다.

```text
SubmitRequest(ctx, actor, cmd):
  envelope/domain.Validate; stable ID와 input hash 생성
  StateStore.Transact:
    동일 receipt/intake 조회 → hash/scope 일치면 기존 응답
    insert intake/run/bootstrap-or-ready-step/receipt/event
  commit 성공 뒤 dispatcher.Wake()
  durable receipt 반환

AllocateNextAction(ctx, stepID, expectedAction):
  StateStore.Transact:
    현재 Run/Step/plan/승인/cancel 재조회
    실행 입력 snapshot 준비·예산·workspace 조건 확인
    purpose=submission_finalize이면 Step의 누적 할당 이력 확인
    NextAction 재계산·action slot 유일성 확인
    reservation + budget + 필요한 Attempt/effect + current pointer + event
  commit 뒤 해당 lifecycle/check action 실행
```

고정 입력 snapshot 준비는 긴 파일 I/O를 tx 안에 넣지 않도록 사전에 수행하고 claim에서는 ready 참조와 hash를 검사한다. 실제 provider 적용값은 Start/Observe 이후 observation으로 연결한다. spawn과 DB를 한 tx로 보장하려고 하지 않는다.

Dispatcher는 buffer 1의 wake channel, 다음 eligible 시각 timer, 누락 회복용 유한 주기 조회를 select한다. Wake는 nonblocking send이며 shutdown은 context로 알린다. 실행 중 producer가 쓸 수 있는 channel을 임의로 close하지 않는다. 첫 구현은 nonterminal Run과 미완료 post_run을 ID keyset으로 유한 페이지 순회한다. 오래된 blocked Run이 첫 페이지를 독점하지 않으며 현재 활성 실행은 DB 조건으로 검사한다. 작업 우선순위·영속 eligible_at 확장 전에는 priority 기반 scheduling을 지원한다고 표시하지 않는다. 오류 시 메모리의 유한 backoff를 적용하되 재시작하면 DB의 effect 기한/사용 횟수를 다시 따른다. goroutine 수 제한용 semaphore는 보조 장치이며 실행권 원본이 아니다.

상태 변경은 tx로 직렬화하되 프로세스 작업은 그 밖에서 진행해 cancel/read를 막지 않는다. handle registry mutex는 lookup/갱신 때만 잡는다. 제출은 receipt/revoke/stop 의도 저장까지만 요청 context에서 처리하고 driver는 daemon 소유 관리 task로 회수한다. client disconnect가 접수된 Run 취소로 이어지지 않는다.

마무리 1회는 Step의 purpose 할당 이력으로 claim 안에서 검사한다. 일반 transient retry가 다른 purpose로 이 한도를 우회하지 못한다. needs_decision 답변은 Decision 상태·target revision·actor를 CAS한 뒤 다음 입력을 만들고 ready 조건을 다시 계산한다.

경합 테스트는 고정 clock/ID와 channel barrier로 타이밍을 조절한다. time.Sleep으로 우연히 경합이 나기를 기다리지 않는다. fake Start를 막아 둔 상태에서도 cancel/receipt 조회가 응답하고 늦은 callback은 Done을 만들지 못해야 한다.

## 8. 구현 Slice와 인수

| Slice | 작업 | 인수 |
|---|---|---|
| I02-S1 | SubmitRequest·canonical hash·계획 준비 | T01 본문/payload 보존·중복 충돌 |
| I02-S2 | dispatcher·claim·fake start | T02/T03 같은 공간 중복 없음, memory wake-up 손실 복구 |
| I02-S3 | 예산 reserve/settle·오류 정책 | T17 재분류·child 비용·unknown usage 처리 |
| I02-S4 | submit/cancel/decision·CAS | T04/T05 늦은 결과, A/B 정상 결과 경합 처리 |
| I02-S5 | goal predicate·resume/replan | T18 미지원 성공 금지, 무진전 종료, merged 의미 구분 |

완료: fake가 성공을 반환하는 경우뿐 아니라 unknown·오류·취소에서도 일관된 상태와 재개 사유가 남는다. 실제 실행기의 종료 정확성은 I03에서 검증한다.

### 모델 실행 시간의 예약·정산

승인 WorkflowSettings의 `model_time_budget_millis`를 Plan snapshot에 고정한다. 미지정이면 기존 호출 한도 × 역할별 최대 Attempt 기한으로 유한한 기본값을 도출한다. 같은 최대 기한 × gate 호출 예비분을 시간 예비분으로 보호한다. 임의의 모델 속도·토큰 가격을 추정하지 않는다.

migration023은 호출 budget과 별도의 모델 시간 counter와 Attempt별 예약량을 저장한다. worker claim과 A/B 전체 발급 tx에서 각 요청 timeout을 예약한다. 하나라도 부족하면 호출/시간/Attempt 발급을 함께 rollback한다. 종료 회수 tx에서 관측 elapsed를 정산하고 재전송은 중복 차감하지 않는다. 실제 사용이 예약보다 크면 그대로 기록하며 이후 실행을 막는다. unknown은 예약을 유지하고 긍정적인 not_started만 0 실행으로 반환한다.

`read resource_type=budget`는 Run 소유자에게 calls와 model_time_millis의 limit/spent/reserved/gate_reserve를 제공한다. 이 시간은 모델 프로세스의 실제 경과 시간이며 사용자 대기·검사/종료 관리 시간·provider 청구 시간과 구분한다. 기계 검사와 Stop/Collect의 별도 기한을 이 예산 부족 때문에 생략하지 않는다. provider 토큰 hard cap·금액 상한 집행은 아직 미지원이고 관측 usage 원장으로만 제공한다.

이전 snapshot에 명시적 시간 한도가 없으면 기존 호출 수·Attempt 기한의 유한 경계를 그대로 유지하며 `legacy_call_deadline_bound`로 표시한다. 새 compiler는 시간 counter를 항상 확정하고 `reserved_elapsed`로 표시한다. 승인 source에 명시된 시간 한도를 snapshot에서 제거하는 것은 허용하지 않는다. 상한 확장/재개는 별도 권한 있는 명령으로 처리하며 현재 counter를 초기화하지 않는다.

### Run 한정 예산 증액

`run grant_budget` / `POST /v1/run/grant_budget`는 소유자의 인증과 `budget_grant.command_id`, `expected_version`, 양수 증액분(`additional_calls`, `additional_model_time_millis`), `reason`을 받는다. Run version CAS, counter 증가, 승인 원장, event를 한 tx에 기록한다. 같은 command와 본문의 재전송은 원래 승인 결과를 반환하고 다른 본문·stale version은 거부한다. 취소 이후 새 증액은 금지한다. done/failed인 원래 Run은 명시 승인된 미완료 하위 Run이 있을 때만 후속 비용을 증액할 수 있으며 원래 종료 상태·goal·plan은 바꾸지 않는다. terminal 자식 Run 자체의 증액은 허용하지 않는다.

이 명령은 해당 Run의 유효 상한만 늘린다. spent/reserved/gate reserve, immutable Plan/설정, 대기 이유는 유지한다. `read budget`에서 원래 값과 증액 승인 목록을 확인한다. 증액은 재개 권한이 아니며 별도 재개 명령이 중단 사유·미회수 실행·현재 Step 조건을 확인해야 한다. 기존 모델 시간 원장이 없는 legacy Run에 새 시간 제한을 덧씌우는 것은 미지원이다. 기존 실행의 예약을 만들어 내지 않는다.

### 예산 대기의 재개 predicate

발급 tx가 호출/시간 부족으로 rollback되면 coordinator가 `BudgetWait`를 저장한다(migration025). 값은 Run·계획·Step version과 다음 발급 전체의 calls/model_time_millis/gate다. A/B는 두 역할의 합계이며 Step의 candidate·batch·finalizer 횟수는 유지한다. `read budget.wait`로 필요량을 제공한다. 입력 조립의 bytes 부족에는 이 기록을 만들지 않는다.

`run resume_budget` / `POST /v1/run/resume_budget`는 소유자와 최신 Run `version`을 요구한다. 현재 reason=budget, 동일 Step/revision, 모든 실행의 종료·필수 회수 완료, 미해결 위험 effect 부재, 필요량 및 필수 gate 예비분 충족을 한 tx에서 확인한다. workspace 예약을 복원하고 active로 전이하되 Attempt를 직접 발급하지 않는다. 이후 공통 Claim/A-B 발급이 실제 입력/증거/소유권을 다시 확인하고 예약한다. 부족하면 대기 상태를 유지하며 무효·stale 재개는 conflict다. 응답 유실은 status 조회로 확인하며 무조건 active로 덮지 않는다.

제출 마무리도 같은 경로를 쓴다. 후보 회수 단계의 별도 호출 예산 사전 대기를 제거하고, 적격 마무리 Step을 ready로 만든 뒤 실제 Claim에서 예산과 재개 predicate를 결정한다. 자동 마무리 최대 1회는 Claim tx에서 그대로 집행한다. 과거 버전에 저장된 일반 budget 대기에 현재 필요량 기록이 없으면 이를 추정해 풀지 않는다.

첫 inquiry Attempt가 아직 발급되지 않아 stable_view 예약이 반환된 경우에도 재개 tx가 공간을 확인한다. 원래 성공한 준비 effect·고정 Source·같은 generation이 유지되고 그 Run/view에 발급된 Attempt가 전혀 없을 때만 반환된 준비 예약을 복원한다. 이는 새 preparation이 아니므로 filesystem marker의 기존 세대를 바꾸지 않는다. 다른 Run의 준비/재사용이 있었다면 전체 재개를 rollback하고 기존 대기 기록을 유지한다. 그 경우 별도 고정 출처 재준비/재계획이 필요하며 현재 재개 API가 최신 stable로 자동 변경하지 않는다.


### 원래 목표에 귀속되는 하위 Run 예산

공통 submit의 선택 `budget_parent`는 `{run_id, expected_version, reason}`이다. 인증된 동일 owner가 원래 Run의 최신 version을 대상으로 명시한다. I01의 `runs.parent_run_id` FK/index가 비용 연결의 원본이며 원문 요청에는 승인 version/사유를 보존한다. 읽을 때 둘의 불일치를 거부한다. 접수 tx는 부모 version 갱신·승인 event·자식 Run/intake를 함께 저장한다. 동일 intake 재전송은 원래 자식 ID, 부모를 제거/교체한 재전송은 conflict다. 서로 다른 프로젝트라도 양쪽 owner가 같은지 확인한다.

첫 구현은 원래 Run→하위 Run의 한 단계 연결만 지원한다. 자식을 다시 부모로 삼으면 unsupported이며, 원래 목표에 직접 연결해야 한다. 한 부모에 최대 1000개 접수라는 관리 상한을 두고 취소 조회도 유한하게 한다. 이는 새 실행 예산이 아니다. 자동 Replay/개선 coordinator는 후속 연결에서 이 승인된 비용 출처를 반드시 지정해야 하며, 지금은 명시 submit의 비용 연결만 지원한다. 일반 새 사용자 목표를 기존 Run의 자식으로 추정하지 않는다.

커널은 별도 실행 큐/예산 서비스 없이 기존 work Claim·A/B 발급 tx에서 **자식과 부모의 호출/시간 counter를 모두 예약**한다. 하나라도 부족하면 Attempt·effect·두 예약이 전부 rollback된다. 자식의 상한은 부분 작업의 추가 한도이고 부모 counter는 원래 작업과 모든 자식을 합한 한도다. 두 값을 합산하면 이중 집계가 된다. `read budget.parent`에 부모 counter와 시간 관측 모드를 함께 보여 준다. child-only grant는 부모 한도를 늘리지 않는다.

부모가 아직 진행/대기 중이면 그 gate reserve는 원래 workflow의 마지막 검증용으로 보호한다. 자식 A/B도 이를 소비할 수 없다. 부모 done/failed 뒤에는 더 실행할 원래 gate가 없으므로 남은 reserve를 후속 작업이 쓸 수 있다. 기존 legacy 부모의 시간 원장이 없을 때는 호출 한도/각 Attempt 기한을 유지하며 시간 합산 보장을 만들어 내지 않는다. 새 compiler의 부모는 시간도 함께 제한한다. 정산은 같은 회수 tx에서 양쪽 counter에 한 번만 반영하고, 미관측 usage는 예약 유지·확인된 not_started만 0 반환이다. 실제 초과 시간도 숨기지 않는다.

부모 부족으로 자식이 멈추면 기존 `BudgetWait`를 사용한다. `resume_budget`은 다음 전체 발급량을 자식과 부모 양쪽에 대해 확인한다. 자식 grant만으로 재개할 수 없으며 부모 증액 뒤에도 자식의 명시 재개와 공통 Claim 재검증이 필요하다. 금액/토큰 hard cap을 제공한다고 주장하지 않는다.

부모 `cancel`은 미완료 자식의 cancel intent·token 회수·stop effect도 같은 tx에서 기록한다. Stop/Collect·증거·후처리는 기존 경로가 수행하며 취소만으로 불명 예약을 풀지 않는다. 부모가 이미 done/failed이면 그 결과는 유지하고 자식만 중단한다. 이 경우 실제 자식 취소가 있었을 때 부모 version/event를 갱신하여 취소 전 version으로 준비한 새 child 승인을 거부한다. 중복 취소는 다시 version을 올리지 않는다. 최신 version에 대한 새로운 owner 승인과 취소 전의 오래된 승인을 구분한다.
