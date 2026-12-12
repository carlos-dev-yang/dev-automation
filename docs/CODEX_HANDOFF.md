# harness-builder 인계 · 4단계 상세 구현

**4단계만 실행한다.** [4단계 완료 기준과 5단계 검증 계획](HARNESS_STAGE_4_5.md)을 따라 구현과 해당 테스트를 진행한다. 5단계 검증안을 함께 준비하고 4단계 결과를 검토 스레드에 보고한 뒤 사용자 확인을 기다린다. 승인 전 full, 전체 코드 리뷰, 5단계 진입을 하지 않는다.

## 복구 기준

- 작업 공간은 `/Users/carlos/.codex/worktrees/feedback12/dev-automation`, 브랜치는 `codex/feedback12`다. `8ded139`까지 C1–C6 구조 교정과 C1 재확인을 마쳤다. 이 커밋은 비교 기준이다. 이후 문서와 작업을 보존하고 현재 HEAD에서 이어간다.
- `git status -sb`, `git diff`, `git diff --cached`, `git log -3 --oneline`과 [진행 기록 마지막 항목](HARNESS_IMPLEMENTATION_PROGRESS.md)을 대조한다. 다른 사람의 변경을 커밋에 섞지 않는다.
- [저장소 지침](../AGENTS.md), [결정 이력 D-16–18](DECISION_HISTORY.md), [설계 방향](HARNESS_FEEDBACK_FIRST.md), [F01–F11 인수 조건](HARNESS_FEEDBACK_IMPLEMENTATION.md), [C1–C6 경계 계약](HARNESS_BOUNDARY_REVIEW.md)을 기준으로 한다. [설계 기반 구현](../skills/impl-design-driven/SKILL.md), [요구사항 기반 테스트](../skills/test-spec-driven/SKILL.md), [범위 기반 리뷰](../skills/eval-checkpoint-review/SKILL.md)를 적용한다.

## 완료한 범위와 다음 작업

기존 MCP 거짓 완료 재현과 격리 교정, 기본 기능과 C1–C6 구조 연결, 독립 구조 검토 3/3은 종료했다. 같은 구조 감사를 반복하거나 기존 횟수를 초기화하지 않는다. 상세 구현에서는 신뢰할 수 있는 근거가 빠진 경계와 새로 재현된 결함에 집중한다.

1. 각 경계의 실제 소비자와 기존 근거를 대조한다. 정상 결과를 받아들이고 잘못된 결과를 거부하며 미관측을 구별하는지 확인한다. 입력, 기대 결과, 금지 효과, 관측 위치와 5단계 검증 후보를 먼저 정한다.
2. 필요한 테스트를 작성하고 부족한 동작을 교정한다. 상세 구현과 시나리오 선택은 빌더가 맡는다. 새 연결 문제가 발견되면 [지침 조정 절차](HARNESS_STAGE_4_5.md#구현-중-발견을-지침으로-돌려보내기)를 따른다. 작은 단위로 커밋하고 직접 영향만 검사한다. 리뷰 최대 3회와 동일 원인·목표 교정 실패 3회 상한을 지킨다.
3. [4단계 종료 조건](HARNESS_STAGE_4_5.md#4단계-종료와-인계)에 따라 근거, 남은 공백과 5단계 검증안을 기록한다. 중간 checkpoint에서 끝내지 않는다. 완료 또는 차단 시 검토 스레드 `01a269d3-b437-7410-a86c-b0e2fce6685b`에 최종 커밋과 결과를 보고한다. 5단계 진행은 검토 스레드의 명시적인 사용자 승인 후에만 가능하다.

운영 DB·설치본·활성 설정 변경, 유료 모델 실행, 원격 쓰기와 main 병합은 이번 범위 밖이다. 실행 상태는 저장소 밖 `~/.dev-automation/`에 둔다. 실제 운영 복구·모델 품질·자기 개발·장기 관찰은 후속 단계로 남긴다. 개발 완료와 운영 인수를 구분한다.
