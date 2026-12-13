# harness-builder 인계 · 6단계 재개 · Chat Host와 사용량 인수

2026-12-13 · codex/feedback12 · 설치본 eced85c · [운영 전환과 A/B 사례](HARNESS_STAGE6_CLOSE.md) · [기존 검증](HARNESS_STAGE6_ACCEPTANCE.md)

[현재 설계와 검토표](HARNESS_STAGE6_CHAT.md)의 G1~G4를 우선한다. 아래는 이전 설치본 기록이다.

주 DB 조회 공간을 정상 접수로 복구했다. 2세대 free, 기존 취소 이력 보존, 재시작 후 조회 확인, 데몬 정지 상태다. 운영 경로에는 신규 설치본만 있다. 전체 검사 1회 통과 후 제품 변경 없음. 추가 A/B 8건의 판정과 후속 경로를 확인했다.

- 운영 조회 대상은 13544a87c336에 고정돼 있다. 7단계에서는 설치본과 일치하는 개발 기준 및 전용 복제본, 호출 한도와 허용 경로를 먼저 확인한다. 현재 주 DB는 조회 전용이며 공유 저장소 쓰기를 확대하지 않는다.
- 작업자·조회 사용량 미상과 한국어 ‘전송’ 문구의 외부 효과 과잉 감지는 이번 재인수 대상이다. 미상을 0으로 합산하지 않는다.
- 7단계는 사용자와 2~3회 직접 관찰한다. 자동 개시하지 않는다. 기존 횟수는 유지하고 새 결함은 원인과 직접 영향만 검증한다.

작업 공간은 /Users/carlos/.codex/worktrees/feedback12/dev-automation 이다. [진행 기록](HARNESS_IMPLEMENTATION_PROGRESS.md) 마지막 항목, 실제 HEAD와 git 상태를 대조한다. [저장소 지침](../AGENTS.md), [D-18](DECISION_HISTORY.md), [설계 방향](HARNESS_FEEDBACK_FIRST.md), [인수 조건](HARNESS_FEEDBACK_IMPLEMENTATION.md), [경계 계약](HARNESS_BOUNDARY_REVIEW.md)을 유지한다.
