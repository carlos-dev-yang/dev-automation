# 하네스 과거 설계 보관

2026-12-07 사용자 요청으로 기존 설계·과도기 제안·리뷰를 이 폴더로 이동했습니다. **현재 구현 기준은 [V2.4](../../HARNESS_V2_4_DESIGN.md)와 [상세 구현 오버뷰](../../harness-v2.4-implementation/README.md)입니다.**

보관 문서의 “확정”, “필수”, “미결”, 코드 경로·성능 수치·모델명은 당시 상태입니다. 현재 구현 지시로 읽지 않습니다. 파일에는 보관 안내와 이동 후 상대 링크만 반영하고 당시 논의는 보존했습니다. 본문에 남아 있는 원본 hash·라인 번호는 당시 검토 기준으로, 이동/안내 추가 이후 파일의 hash·라인 번호가 아닙니다.

| 시기·용도 | 보관 문서 |
|---|---|
| 기존 아키텍처 | [LEGACY_ARCHITECTURE.md](LEGACY_ARCHITECTURE.md) |
| 진화 계획과 초기 리뷰 | [계획](HARNESS_EVOLUTION_PLAN.md), [리뷰](HARNESS_EVOLUTION_REVIEW.md), [리뷰 응답](HARNESS_EVOLUTION_REVIEW_RESPONSE.md) |
| V2 비교·합의 후보 | [V2 설계](HARNESS_V2_DESIGN.md), [비교](HARNESS_V2_COMPARISON_REVIEW.md), [재조정](HARNESS_REVIEW_RECONCILIATION.md), [통합 반영안](HARNESS_V2_ADOPTION_PLAN.md) |
| 과도기 V2.1~V2.2 | [V2.1](HARNESS_V2_1_DESIGN.md), [V2.2](HARNESS_V2_2_DESIGN.md), [V2.2 리뷰](HARNESS_V2_2_REVIEW.md) |
| V2.4의 직접 기반 | [V2.3](HARNESS_V2_3_DESIGN.md), [구현 리뷰](HARNESS_V2_3_IMPL_REVIEW.md), [재조정 리포트](HARNESS_V2_3_IMPL_RECONCILIATION.md) |
| 당시 상세 구현안 | [V2.3 구현 오버뷰](harness-v2.3-implementation/README.md) 및 I00~I11 |

## V2.3 구현 리뷰의 현재 처리 결과

| 리뷰 | V2.4의 결정과 위치 |
|---|---|
| R-01 | 새 커밋 국소 복구, §9.5 / I07·I08 |
| R-02 | identity·reservation·결과 보존 분리, 풀 비필수, §6 / I01·I03 |
| R-03 | needs_decision→종료/보존→같은 Run 재개, §7 / I00·I02·I04 |
| R-04 | 상태 전이·금지 조합·역할별 자원 분류, §7 / I00·I02 |
| R-05 | committed HEAD 기본·암묵 제출과 PASS 구분, §9.1 / I03·I05 |
| R-06 | 통제 기록·reason, 모든 block을 Waiting으로 강제하지 않음, §8 / I00·I05 |
| R-07 | ContextAssembler·버전/입력 manifest, §11 / I04 |
| R-08 | 첫 실행부터 출처·실효값 기록, 자동 감시는 보류, §12 / I01·I04·I09 |
| R-09 | 등록된 신뢰 출처·revision·우선순위, §9.3 / I02·I05·I06 |
| R-10 | fresh 기본·resume 후속 capability, §11 / I03·I06 |
| R-11 | base 통합 검사·대기/재개, 자동 merge 비필수, §10 / I07·I08 |
| R-12 | quota 분류·유한 재확인·실제 비용 보존, §7·§13 / I02·I06 |
| R-13 | 계약/물리 도입/게이트 분리, §14 / 오버뷰·I01·I11 |

현재의 결정은 V2.4 본문에 통합돼 있습니다. 이 표는 추적 안내이며 별도 정책 원본이 아닙니다. 과거 코드 참고는 [재구축 기준](../../../harness/README.md)의 Git 스냅샷을 사용합니다.
