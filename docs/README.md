# 하네스 문서 안내

## 지금 구현할 내용

[Codex 인계서](CODEX_HANDOFF.md)에서 작업 브랜치와 F01 재현 조건을 확인합니다.

[결정 이력 D-18](DECISION_HISTORY.md#d-18) → [설계 방향](HARNESS_FEEDBACK_FIRST.md) → [구현 계획 F01–F11](HARNESS_FEEDBACK_IMPLEMENTATION.md) 순으로 읽습니다. 계획에서 변경한 범위만 V2.4의 기존 절차를 대체합니다. 문서의 목표와 실제 가동 상태를 구분합니다.

| 확인할 내용 | 근거 |
|---|---|
| 작업 재개 | [저장소 지침](../AGENTS.md), [진행 기록](HARNESS_IMPLEMENTATION_PROGRESS.md)의 마지막 checkpoint와 Git 상태 |
| 첫 실패와 남은 운영 문제 | [출력 계약과 MCP 인수 결과](HARNESS_MINIMAL_OUTPUT_IMPLEMENTATION.md), [TC02](harness-workflow-acceptance/TC02_FAILURE_AND_USAGE.md) |
| 자기 적용과 외부 열람 | [운영 안내](HARNESS_SELF_DEVELOPMENT_OPERATIONS.md), [설치 당시 기록](HARNESS_SELF_INSTALLATION_REPORT.md) |
| 코드와 프로젝트 접근 | [CLI와 실행 경계](../harness/README.md), [프로젝트 연결](PROJECT_SETUP_GUIDE.md) |
| 유지하는 실행 계약 | [V2.4 기반](HARNESS_V2_4_DESIGN.md), [I00–I13 목차](harness-v2.4-implementation/README.md)에서 변경과 직접 관련된 부분 |
| 기존 동작과 검증 범위 | [R1–R6 결과](HARNESS_R1_R6_COMPLETION_REPORT.md), [기존 사용자 여정](harness-workflow-acceptance/README.md). 이 결과만으로 F 항목을 통과시키지 않습니다. |
| 스킬 개정 | [작성 가이드](../SKILL_AUTHORING_GUIDE.md), [검증 및 승인 규칙](../AGENTS.md) |

## 이력 조사

[이전 설계와 V2.4 검토 자료](archive/harness/README.md) 및 [작업 이력](WORK_HISTORY.md)은 당시 선택의 배경을 확인할 때만 사용합니다. 과거 보고서에 있는 다음 작업이나 완료 선언을 현재 지시로 가져오지 않습니다.
