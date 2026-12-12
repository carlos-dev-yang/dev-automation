# V2.4 구현 리뷰 재검토와 반영 결과

> 과거 검토 기록. 현재 작업 범위는 [구현 계획](../../../HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따른다.

- 작성일: 2026-12-07
- 검토 원문: [HARNESS_V2_4_IMPL_REVIEW.md](HARNESS_V2_4_IMPL_REVIEW.md). 원문은 수정하지 않았다.
- 현재 기준: [V2.4 설계](../../../HARNESS_V2_4_DESIGN.md), [상세 구현 오버뷰](../../../harness-v2.4-implementation/README.md), [D-17](../../../DECISION_HISTORY.md#d-17-v24-실행-기반).
- 상태: 아래 결정을 현재 설계·구현 문서에 반영했다. 코드 구현·제품 검증 완료를 의미하지 않는다.

## 1. 결론

리뷰는 실행 발급·판정 대상·신뢰 출처 갱신의 실제 계약 공백을 짚었다. V2.4의 골격을 바꿀 이유는 없지만, V-01과 V-07은 I00/I01 구현 전에 정해야 한다. V-02도 정식 검사와 작업 중 수정 도구를 구분해 반복 비용을 줄일 필요가 있다.

문제 제기와 해결책의 채택은 구분한다. 모든 검증을 독립 Step으로 만들기, 조회마다 새 worktree 만들기, 질문 전에 commit 강제하기, 모든 국소 복구를 자동 revert로 해결하기는 채택하지 않았다. Go 단일 커널과 기존 포트를 유지하면서 필요한 계약을 보완했다.

추가 사용자 결정은 **변경 작업은 worktree, 조회는 stable 브랜치, 검증된 결과만 stable에 반영**이다. 이전의 ‘관리 디렉터리 또는 worktree 선택’은 이 결정으로 대체한다. OS 격리·컨테이너 도입을 뜻하지 않는다.

## 2. 항목별 판단

| 항목 | 판단 | 반영한 결정 | 시점·담당 |
|---|---|---|---|
| V-01 검증 실행 주체 | 수용 | work/plan/gate, 커널 공통 발급, 영속 검증 주기, 마무리 전이와 재시작 진행 계산 | G0 계약, G1 실제 SQLite+fake. I00~I03/I05/I06/I08 |
| V-02 소스를 바꾸는 검사 | 취지 수용·실패 분류 수정 | 정식 gate는 비변경 검사. 포맷/생성은 제출 전 worker 작업. 계약을 어긴 검사 변경은 ERROR, 읽기 전용 검사로 확인한 품질 결함은 FAIL | G0 계약, P2 실제 검사. I05/I06 |
| V-03 신뢰 출처 전진 | 수용·범위 조정 | immutable source와 승인된 활성 참조 변경. 같은 저장소 사용 가능, 변경 중 checkout 직접 공급 금지. 발행과 활성화 구분 | P1 출처 계약, P2 실제 공급 전. I01/I04/I09/I12 |
| V-04 읽기 역할 실행 위치 | 공백 수용·해법 대체 | stable OID 고정 + 프로젝트별 재사용 stable_view. 조회마다 생성하지 않음. 기존 DB reservation으로 점유·갱신 관리 | G0 자원 계약, P2 실제 조회. I02/I03/I06 |
| V-05 국소 복구 | 문제 수용·일괄 revert 거절 | 영향/보존 범위를 지정한 유한한 recovery Attempt 기본. 구간이 명확한 안전한 경우만 선택 revert | P3 착수 전 구체 Git fixture. I08 |
| V-06 dirty 질문 | 강제 clean 제안 거절 | 질문 즉시 접수, 종료·회수 뒤 해당 worktree 보존. 답변 후 같은 Run 재개. 질문 때문에 자동 마무리 호출하지 않음 | G0 의미, P1 제어, P2 실제 보존. I00/I02/I03/I05 |
| V-07 commit 외 대상 | 수용 | commit(repo+OID) 또는 artifact(ID+hash)의 판별 타입. 판정·검증 주기·보고서 모두 같은 대상 사용 | G0 타입, G1 저장/판정. I00/I01/I05 |

### V-01: 별도 검증 엔진을 만들 필요는 없다

quick-code의 work Step은 구현 후 내부 verifying에서 검사/A/B를 진행한다. dev-feature는 Slice별 work 뒤 최종 full→A/B를 수행하는 gate Step을 둔다. Blueprint는 plan Step 산출물이고 Gate 0는 artifact를 받는 gate Step이다. 표의 업무 순서를 모두 별도 Step으로 해석하지 않게 교정했다.

커널의 `NextAction`이 DB 상태에서 다음 행동을 계산하고 `AllocateNextAction`이 상태·취소·예산·실행권·행동 유일성을 한 tx에서 확인한다. 모델 실행은 Attempt/start effect, 기계 검사는 check effect로 발급한다. 검증은 `evaluation_batch_id`로 식별하는 round를 저장한다. 검사 완료 후 평가 발급 직전 crash가 발생해도 기존 round를 이어 간다. 새 검증 큐나 DB 밖 실행권은 없다.

모든 검사를 독립 gate Step으로 바꾸는 안도 가능하지만, 기존 work의 전이를 전면 교체할 이득이 부족하다. 필요한 독립 게이트만 같은 실행 규칙에 연결한다. 마무리는 `submitting → ready(next_purpose=submission_finalize)`로 명시하고 기존 1회 한도를 유지한다.

### V-02: 논리적으로 불가능하다기보다 반복 비용을 만드는 정책이었다

기존 문서에도 마무리 Attempt를 통한 새 commit 경로는 있었다. 따라서 두 규칙을 동시에 만족할 방법이 전혀 없다는 평가는 과하다. 다만 매번 포맷 수정 때문에 추가 모델 호출이나 사용자 대기를 유발할 수 있다는 지적은 맞다.

정식 gate는 `mutates_source=false`만 허용한다. 소스를 고치는 도구는 worker가 제출 전에 실행한다. 검사 중 변경을 발견하면 원래 후보를 통과시키지 않는다. 검사 계약 위반을 자동으로 worker의 품질 FAIL로 돌리지 않고 ERROR로 분리해 검사 설정/프로세스 원인도 조사한다. 일반 품질 교정은 기존 유한 예산·실패 지문 정책을 사용하며 마무리 한도를 우회하는 무제한 재시도가 아니다.

### V-03: 같은 저장소 사용과 신뢰 출처 혼용은 다르다

하네스로 하네스를 개발해도 승인된 Git object나 runtime snapshot을 읽으면 작업 중인 스킬과 분리할 수 있다. 저장소나 경로가 같다는 이유만으로 등록을 거절할 필요는 없다. dev/draft 선택도 명시적으로 승인한 source 안에서 가능하다.

`ActivateTrustSource`는 설정/스킬·적용 scope·승인 참조·이전 generation·승인자/사유를 받아 활성 포인터를 CAS로 갱신한다. 새 Run은 접수 시 그 참조를 고정한다. 기존 Run은 명시적 재계획 전까지 유지한다. publication은 승인된 버전의 발행, activation은 어느 프로젝트가 그 버전을 쓸지의 결정이다. 이를 한 사건으로 합치면 원하지 않는 프로젝트까지 즉시 바뀔 수 있다.

보호 브랜치 병합을 모든 활성화의 필수 조건으로 만들지 않는다. 기존 official 스킬의 PR/사람 검토 규칙은 유지하고, 로컬 설정 snapshot은 승인된 별도 출처로 허용한다.

### V-04/V-06: stable 조회와 작업 중 질문은 다른 경로다

사용자의 코드 조회는 stable의 특정 OID를 읽는다. 프로젝트마다 재사용하는 detached 조회 공간을 두고 조회 사이에만 갱신한다. 초기에는 그 공간의 조회를 순차 실행하면 충분하다. 작업 worktree의 writer와는 다른 자원이므로 구현 완료를 기다릴 필요가 없다. 공간 점유·종료·정리는 기존 SQLite 계약을 사용하며 ‘읽기 역할이므로 소유권 기록이 없다’는 설계는 채택하지 않는다.

worker가 작업 중 묻는 `needs_decision`은 자기 Run의 진행 상태를 대상으로 한다. stable로 옮기거나 commit해야 질문할 수 있는 것이 아니다. 미커밋 상태를 worktree 안에 보존하고, 답변 후 동일 소유·세대·종료/정리 상태를 확인해 이어 간다. clean commit만으로 공간 반환이 보장되는 것도 아니다. 자식 프로세스·필수 정리·ignored 입력 확인은 여전히 필요하다.

질문 receipt는 즉시 저장한다. 종료/회수 장애가 생겨도 질문을 숨기지 않으며 답변은 저장할 수 있다. 다만 답변을 받았다는 이유로 살아 있는 writer나 불명 상태 위에 새 Attempt를 시작하지 않는다. 미커밋 worktree의 보존은 공간을 다른 Run에 재사용해도 된다는 뜻이 아니다.

### V-05: 커밋 구간은 복구 근거이지 의미 보존의 보증이 아니다

경로 전체 복원이 다른 Slice의 진전을 지울 수 있다는 지적은 타당하다. 다만 리뷰의 Slice 2/4 예시는 선택한 checkpoint 시점에 따라 결과가 달라진다. 더 확실한 반례는 되돌릴 Slice 이후에 같은 파일을 수정한 보존 대상 Slice나 통합 base가 있는 경우다.

역순 revert도 merge·rebase·중간 commit 소유·후속 의미 의존성까지 해결하지 않는다. 기본은 보존 조건을 명시한 작은 recovery Attempt이고, 명확한 비병합 구간에 한해 자동 revert를 최적화로 허용한다. 충돌/불명 구간은 한도 내 복구 또는 사용자 결정으로 전환한다. 새 commit/diff·영향 밖 진전·최종 통합 검증을 확인하며 reset/force나 전체 파일 덮어쓰기로 해결하지 않는다.

### V-07: artifact ID만으로는 부족하다

판정 대상은 판별 타입으로 받고 commit에는 저장소 identity, artifact에는 확정 bytes의 hash를 포함한다. 다른 kind·다른 저장소·변경된 artifact에 과거 PASS를 재사용하지 않는다. Blueprint에 commit을 요구하지 않고, inquiry에 코드 A/B를 추가하지도 않는다.

## 3. stable과 worktree의 전체 흐름

```text
요청 → 동일 Run 접수 → workflow/강도·승인 출처 고정
  조회/초기 계획 → stable ref를 OID로 고정 → 재사용 조회 공간 → 답변/계획 artifact
  변경 작업     → Run worktree → 작은 작업·fast 검사 → 완료 후보 commit
                                      └ 질문 → dirty 보존·종료/회수 → 답변 후 재개
완료 후보 → 필요한 full/독립 평가 → 유효 판정
  validated goal → 검증 결과 제공
  stable 반영 goal → 현재 base/권한/통합 조건 확인 → 실제 반영 기록
실패/관측 → 원인 확인 → 스킬·프로세스·하네스 개선 → 승인 발행/선택 활성화
```

조회가 시작된 뒤 stable이 전진해도 진행 중 cwd를 바꾸지 않는다. 기존 답변은 기록한 OID에 대한 답변이며 다음 조회가 새 버전을 사용한다. 반영 목표가 원격이면 PR/서버 인수 경로를 유지한다. 로컬 stable의 초기 자동 반영은 검증된 후보의 fast-forward와 expected-old 확인으로 한정하고, 충돌은 worktree에서 해결한다. `validated`나 작업 branch push를 stable 반영 완료로 표시하지 않는다.

stable 기준점과 trusted 스킬/검사 설정도 다르다. stable이 전진했다고 활성 스킬/검사 출처가 자동으로 바뀌지 않는다. 기준 변경은 위 활성화 절차를 따른다.

## 4. 구현 전에 고정할 것과 후속으로 둘 것

G0에서 Step 종류·공통 발급·검증 round/action identity·판정 대상·dirty 질문·stable/worktree 의미를 고정한다. G1에서 DB 경합과 발급 전후 crash를 fake로 재현한다. P2 실제 공급 전에 신뢰 출처 활성화, stable 조회 cwd, 비변경 검사, dirty 보존/재개를 연결한다. stable 반영은 I07의 로컬/원격 capability별 인수를 거친다.

P3에서는 실제 여러 Slice fixture로 복구 전략을 구현한다. 자동 revert 최적화, 조회 병렬성 확대, worktree 풀/GC, OS read-only 강제, 자동 신뢰 버전 전진은 초기 필수가 아니다. 조회별 새 worktree와 질문 전 강제 commit은 후속 필수 기능으로도 예약하지 않는다.

현재 [I11](../../../harness-v2.4-implementation/11-validation-and-rollout.md)의 T03/T08/T09/T11/T19/T21/T22에 관련 반례를 통합했다. 별도 대규모 검증 체계나 매 Slice 전체 골든셋을 추가하지 않았다. 원본 리뷰와 이 보고서는 판단 근거이며 구현의 단일 기준은 갱신된 V2.4와 I00~I12다.
