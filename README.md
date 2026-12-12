# dev-automation · rd-skills

여러 프로젝트가 공유하는 중앙 AI 스킬 저장소와 Go 기반 개발 하네스입니다. 이번 작업의 목표는 하네스가 실제 실패를 교정하고 다음 작업에서 사용자의 결정을 재사용하는 것입니다.

## 새 세션에서 시작하기

Codex에서 작업을 재개할 때는 [구현 인계서](docs/CODEX_HANDOFF.md)에서 현재 브랜치와 구현 기준을 먼저 확인합니다.

1. [저장소 지침](AGENTS.md)과 [의사결정 이력](docs/DECISION_HISTORY.md)의 D-18을 확인합니다.
2. [설계 방향](docs/HARNESS_FEEDBACK_FIRST.md)에서 의도를, [구현 계획](docs/HARNESS_FEEDBACK_IMPLEMENTATION.md)에서 범위와 완료 조건을 확인합니다.
3. [진행 기록](docs/HARNESS_IMPLEMENTATION_PROGRESS.md)의 마지막 checkpoint와 실제 Git 상태를 대조합니다. 기존 V2.4 계약은 [문서 안내](docs/README.md)에서 필요한 부분만 찾습니다.

[하네스 CLI와 실행 경계](harness/README.md) · [프로젝트 연결](docs/PROJECT_SETUP_GUIDE.md) · [자기 개발 운영](docs/HARNESS_SELF_DEVELOPMENT_OPERATIONS.md)

스킬은 `skills/<name>/SKILL.md` 단일 플랫 구조로 관리합니다. 탐색 메타데이터와 상태의 원본은 각 파일의 frontmatter입니다. 개정 시 [작성 가이드](SKILL_AUTHORING_GUIDE.md)를 따릅니다.

## 검증과 작업 스킬

[구현](skills/impl-design-driven/SKILL.md), [테스트 작성](skills/test-spec-driven/SKILL.md), [리뷰·독립 검증](skills/eval-checkpoint-review/SKILL.md)의 책임을 구분합니다. 작은 커밋마다 전체 검사를 반복하지 않으며 리뷰/동일 교정 실패 상한은 3/3입니다.

```bash
bash scripts/validate-skills.sh
# 개발 중에는 실제 관련 package/Test만 선택
bash scripts/verify-go.sh checkpoint ./internal/skillvalidate '^TestCatalog'
# 전체 개발 종료 또는 종료 후 명시 독립 검증에만 사용
bash scripts/verify-go.sh full
```

pre-push는 기본으로 보호 ref만 확인하며 테스트/출시 승인을 주장하지 않습니다. 전체 구현 완료 후 독립 검증을 push 경로에서 수행할 필요가 있으면 `RD_PUSH_VERIFY=independent-full`과 `RD_PUSH_VERIFY_REASON`을 지정합니다. 동일 근거로 직접 full과 훅 full을 중복 실행하지 않습니다. 서버 보호 브랜치·PR 인수 경계는 그대로 유지합니다.

기존 `~/.dev-automation/`의 바이너리·DB·증거·인증 정보는 이번 소스 정리의 대상이 아닙니다. 데이터 이전과 운영 전환은 별도 작업입니다.
