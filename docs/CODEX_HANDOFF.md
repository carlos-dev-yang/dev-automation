# harness-builder 인계 · 6단계 독립 구조 검토 종료 · 운영 전환 대기

2026-12-14 · main 통합 기준 · 설치본 eced85c · [운영 전환과 A/B 사례](HARNESS_STAGE6_CLOSE.md) · [기존 검증](HARNESS_STAGE6_ACCEPTANCE.md)

독립 리뷰 3/3에서 b6b27f2의 개발·격리 검증을 인수했다. [독립 판정과 운영 조건](HARNESS_STAGE6_CHAT_RESULTS.md) 마지막 절을 기준으로 재개한다. 격리 시험 원본 cleanup_blocked와 운영 주 DB를 구분한다.

[현재 설계와 검토표](HARNESS_STAGE6_CHAT.md)의 G1~G4를 우선한다. [개발 결과와 근거](HARNESS_STAGE6_CHAT_RESULTS.md)를 먼저 읽는다. e3f5a2a 이후 구조 검토 2/3에서 발견한 종료와 보존 복구 경계까지 b6b27f2에서 교정했다. 2026-12-14 결과 문서 마지막 절을 확인한다. 원본은 정리 재시도 없이 보존한다. 0930ddc 대상 full은 지연 수집 1건 실패 후 해당 검사와 남은 단계만 통과했다. 설치·통합·원격 작업·7단계를 시작하지 않는다.

## 이전 설치본 기록

주 DB 조회 공간을 정상 접수로 복구했다. 2세대 free, 기존 취소 이력 보존, 재시작 후 조회 확인, 데몬 정지 상태다. 운영 경로에는 신규 설치본만 있다. 전체 검사 1회 통과 후 제품 변경 없음. 추가 A/B 8건의 판정과 후속 경로를 확인했다.

- 운영 조회 대상은 13544a87c336에 고정돼 있다. 7단계에서는 설치본과 일치하는 개발 기준 및 전용 복제본, 호출 한도와 허용 경로를 먼저 확인한다. 현재 주 DB는 조회 전용이며 공유 저장소 쓰기를 확대하지 않는다.
- 작업자·조회 사용량 미상과 한국어 ‘전송’ 문구의 외부 효과 과잉 감지는 개발 브랜치의 격리 사례에서 다시 확인했다. 설치본에는 미적용이다. 미상을 0으로 합산하지 않는다.
- 7단계는 사용자와 2~3회 직접 관찰한다. 자동 개시하지 않는다. 기존 횟수는 유지하고 새 결함은 원인과 직접 영향만 검증한다.

다음 작업은 최신 main의 커밋을 확인하고 별도 작업 공간을 준비한다. 이전 codex/feedback12 작업 경로를 재사용하지 않는다. [초기 제안서](HARNESS_AI_INTAKE_PROPOSAL.md)는 보존용이며 현재 설계는 HARNESS_STAGE6_CHAT.md다. [진행 기록](HARNESS_IMPLEMENTATION_PROGRESS.md) 마지막 항목, 실제 HEAD와 git 상태를 대조한다. [저장소 지침](../AGENTS.md), [D-18](DECISION_HISTORY.md), [설계 방향](HARNESS_FEEDBACK_FIRST.md), [인수 조건](HARNESS_FEEDBACK_IMPLEMENTATION.md), [경계 계약](HARNESS_BOUNDARY_REVIEW.md)을 유지한다.
