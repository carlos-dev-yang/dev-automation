> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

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

AI 분류/계획이 필요한 경우 먼저 `phase=bootstrap` 계획을 만든다. 읽기 역할·trusted 기본 스킬·유한한 planning 예산만 포함하며 실제 변경 작업을 허용하지 않는다. 그 계약을 고정한 뒤 planning Attempt를 실행하고, 확정 계획은 새 revision의 `phase=execution`으로 발행한다. 준비된 bundle/계약 hash가 없으면 해당 Step을 ready로 만들지 않는다. 규칙만으로 분류 가능한 요청은 이 AI Attempt를 생략한다.

## 3. 준비 작업 선택과 claim

ready 조건: Step ready, next_eligible_at 도달, 선행 Step 충족, 현재 revision, 필수 승인 충족, 실행 슬롯·예산 가용. Run planning에서는 bootstrap 계획/분류 역할만, active에서는 실행 계획의 작업/평가 역할만 허용한다. FIFO를 기본으로 하며 같은 우선순위는 ready_at/ID로 안정 정렬한다. 큐 조회 결과는 실행 허가가 아니다. claim tx에서 다시 확인한다.

```text
DispatchTick:
  reconcile 완료/서비스 ready 여부 확인
  candidate := QueryReadyStep()
  transaction:
    reload run/step
    assert allowed run-state/role + current plan + no cancel + dependencies
    workspace가 필요한 역할은 reservation 획득 또는 기존 검증 주기의 허용 역할 확인
    reserve budget (필수 gate 예비분 침범 금지)
    allocate attempt + persist start effect
    CAS step -> running; append event
  call lifecycle driver outside transaction
```

처음에는 변경성 실행 하나만 허용한다. A/B 병렬은 무제한 큐 병렬성과 다르다. evaluation batch를 생성하고 정해진 두 역할의 Attempt를 같은 후보 reservation 아래 예약한다. 기계 검사와 구현은 그동안 겹치지 않는다.

메모리 wake-up이 누락돼도 주기적인 ready 조회로 진행한다. busy loop를 피하고 기다릴 일이 없으면 제한된 polling/event 대기를 사용한다. scheduler의 중단은 현재 Attempt의 종료 확인을 대신하지 않는다.

## 4. 제출·결과·상태 경합

SubmitAttempt는 현재 token, plan, Attempt, Workspace generation을 확인한다. 제출 receipt와 submitting 전이를 먼저 저장하고 응답한다. 이미 동일 제출을 접수했다면 동일 receipt를 반환한다. 다른 payload로 재제출하면 충돌이다. 그 뒤 lifecycle driver가 종료와 회수를 진행한다.

재전송은 caller 인증과 기존 command/receipt의 actor·scope·payload hash를 먼저 대조한다. 이미 접수한 동일 명령의 receipt 반환은 새 행동이 아니므로 token revoke 이후에도 가능하다. 신규 명령은 반드시 현재 token 권한을 확인한다. 조회/계획처럼 Workspace가 없는 Attempt는 generation을 위조된 임의 값으로 채우지 않고 해당 계약의 optional 필드 규칙을 적용한다.

내부 결과 수집은 Attempt/effect/batch 식별과 후보·계약을 확인한다. Run version만 오래됐다는 이유로 정상 B 결과를 버리지 않는다. 최신 상태에서 CAS를 재시도하고, 실제 cancel/plan 변경/후보 변경이면 stale로 보존하되 진행 근거로 사용하지 않는다.

Run Done 조건은 I00의 goal predicate + 미확인 실행 없음 + 필수 정리 완료다. 에이전트 exit code 0, 제출 접수, artifact 저장 하나만으로 Done이 되지 않는다.

## 5. 예산과 비용

Run budget을 모델 호출·실행 시간·관측 가능한 토큰/금액으로 구분한다. step_budget은 상위 잔여 한도 안에서 배정한다. planning·repair·evaluation·분류도 예산 소비다. 사용자 대기는 별도 시계다.

- 실행 전 reserve, 결과 회수 후 settle한다. A/B는 둘 모두의 예상 자원을 예약한 뒤 실행한다.
- 실제 사용량이 예약보다 많아도 사실대로 기록한다. 초과를 0으로 자르지 않고 다음 실행을 막는다.
- 사용량이 unknown이면 0으로 정산하지 않는다. 설정한 보수적 예약을 유지하거나 계측 불명 상태를 표시하고 집행 가능한 한도로 운영한다.
- provider cumulative usage와 child usage 중복 여부를 source metadata에 남긴다.
- 하위 개선 Run의 사용량은 child ledger에 한 번 기록하고 parent 집계로 연결한다. 두 원장의 단순 합산으로 이중 과금 통계를 만들지 않는다.
- 종료·정리에 유한한 별도 시간 예비분을 둔다. 구현 예산이 끝났다고 Stop/Collect를 생략하지 않는다.

토큰 hard cap 미지원이면 시간 제한으로 대체할 수 있지만 금액 상한 보장이라고 보고하지 않는다. 전체 기본 한도가 없는 요청은 실행을 열지 않고 설정 부족을 반환한다.

## 6. 실패·재시도 정책

정책 입력: 실패 종류, 단계·오류 지문, 지역/Run 시도 수, 남은 예산, 실제 진전, 영향 범위. 출력은 `retry_same, replan, wait, fail, cancel` 중 하나다.

transient 기본 재시도 1회. 품질 FAIL은 교정 지시와 다음 후보가 있어야 재시도한다. 같은 실패 지문·동일 후보·새 정보 없음이 반복되면 자동 반복을 멈춘다. 지문은 검사 ID·정규화 오류·관련 경로 등으로 만들며 토큰/시각 같은 변동 텍스트에 좌우되지 않게 한다.

종료 불명, 증거 저장 실패, sync 결과 불명은 작업을 재실행하는 문제가 아니다. 먼저 각 관리 operation을 확인·정리한다. 재계획·grade 변경이 누적 사용량이나 실패 횟수를 초기화하지 않는다.

## 7. 결정과 취소

기초 Decision은 P1에 구현한다. actor, kind, target plan/candidate, 요청 내용, 유효 조건, 답을 저장한다. AI는 답의 의미를 제안할 수 있지만 actor 인증이나 권한을 만들어내지 않는다. 모호한 고위험 답은 재확인으로 남긴다.

RequestCancel tx는 cancel intent, stopping 상태, worker token revoke, stop effects를 기록한다. starting 중에도 취소할 수 있다. 아직 spawn하지 않았다면 effect를 cancelled로 끝내고, spawn 여부 불명이면 observe로 확인한다. 취소가 먼저 기록된 경우 이후 PASS는 감사 자료일 뿐 Done을 만들지 못한다.

waiting은 ‘모든 커널 작업 중지’가 아니다. 정리·remote 확인 같은 제한된 관리 effect는 가능하다. 새 구현·평가 Attempt는 정책이 허용한 재개 후 발급한다. 모든 wait에는 reason, blocker reference, resume predicate가 있어야 한다.

## 8. 구현 Slice와 인수

| Slice | 작업 | 인수 |
|---|---|---|
| I02-S1 | SubmitRequest·canonical hash·계획 준비 | T01 본문/payload 보존·중복 충돌 |
| I02-S2 | dispatcher·claim·fake start | T02/T03 같은 공간 중복 없음, memory wake-up 손실 복구 |
| I02-S3 | 예산 reserve/settle·오류 정책 | T17 재분류·child 비용·unknown usage 처리 |
| I02-S4 | submit/cancel/decision·CAS | T04/T05 늦은 결과, A/B 정상 결과 경합 처리 |
| I02-S5 | goal predicate·resume/replan | T18 미지원 성공 금지, 무진전 종료, merged 의미 구분 |

완료: fake가 성공을 반환하는 경우뿐 아니라 unknown·오류·취소에서도 일관된 상태와 재개 사유가 남는다. 실제 실행기의 종료 정확성은 I03에서 검증한다.
