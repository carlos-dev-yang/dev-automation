# 하네스 과거 설계 보관

현재 개발은 [설계 방향](../../HARNESS_FEEDBACK_FIRST.md)과 [구현 계획](../../HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따른다. [V2.4 실행 기반](../../HARNESS_V2_4_DESIGN.md)은 유지하며 당시 검토·회고 자료만 이곳에 분리했다.

보관 문서의 “확정”, “필수”, “미결”, 코드 경로·성능 수치·모델명은 당시 상태입니다. 현재 구현 지시로 읽지 않습니다. 파일에는 보관 안내와 이동 후 상대 링크만 반영하고 당시 논의는 보존했습니다. 본문에 남아 있는 원본 hash·라인 번호는 당시 검토 기준으로, 이동/안내 추가 이후 파일의 hash·라인 번호가 아닙니다.

| 시기·용도 | 보관 문서 |
|---|---|
| 기존 아키텍처 | [LEGACY_ARCHITECTURE.md](LEGACY_ARCHITECTURE.md) |
| 진화 계획과 초기 리뷰 | [계획](HARNESS_EVOLUTION_PLAN.md), [리뷰](HARNESS_EVOLUTION_REVIEW.md), [리뷰 응답](HARNESS_EVOLUTION_REVIEW_RESPONSE.md) |
| V2 비교·합의 후보 | [V2 설계](HARNESS_V2_DESIGN.md), [비교](HARNESS_V2_COMPARISON_REVIEW.md), [재조정](HARNESS_REVIEW_RECONCILIATION.md), [통합 반영안](HARNESS_V2_ADOPTION_PLAN.md) |
| 과도기 V2.1~V2.2 | [V2.1](HARNESS_V2_1_DESIGN.md), [V2.2](HARNESS_V2_2_DESIGN.md), [V2.2 리뷰](HARNESS_V2_2_REVIEW.md) |
| V2.4의 직접 기반 | [V2.3](HARNESS_V2_3_DESIGN.md), [구현 리뷰](HARNESS_V2_3_IMPL_REVIEW.md), [재조정 리포트](HARNESS_V2_3_IMPL_RECONCILIATION.md) |
| 당시 상세 구현안 | [V2.3 구현 오버뷰](harness-v2.3-implementation/README.md) 및 I00~I11 |

## V2.4 당시 검토와 현황 기록

- [V2.4 상세 구현 문서 설계 리뷰](v2.4/HARNESS_V2_4_IMPL_REVIEW.md)
- [V2.4 구현 리뷰 재검토와 반영 결과](v2.4/HARNESS_V2_4_IMPL_REVIEW_RESPONSE.md)
- [V2.4 구현 잔여 작업·설계 차이·재작업·테스트 회고](v2.4/HARNESS_IMPLEMENTATION_RETROSPECTIVE_2026_12_09.md)
- [V2.4 하네스 구현 현황 보고서](v2.4/HARNESS_IMPLEMENTATION_STATUS_REPORT.md)
- [동기화된 스킬 적용·보강 작업 기록](v2.4/HARNESS_SKILL_APPLICATION_LOG_2026_12_09.md)
- [모델 출력 형식 강제와 하네스 수용 계약 검토](v2.4/HARNESS_OUTPUT_CONTRACT_REVIEW.md)
- [단순 출력 계약과 Claude CLI 구독 연결 검토](v2.4/HARNESS_PORTABLE_OUTPUT_AND_CLAUDE_CLI_REVIEW.md)

## V2.3 구현 리뷰의 당시 처리 결과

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
