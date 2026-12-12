# rd-skills Agent Instructions

이 저장소는 여러 개발 프로젝트가 중앙 하네스(`rd-harness` CLI · MCP, `D-16`)를 통해 공유하는 **중앙 AI 스킬 저장소 및 워크플로우 하네스**입니다. 스킬을 추가·수정·승격할 때는 아래 규칙을 반드시 준수합니다.

## 기본 규칙

0. **의사결정 히스토리 우선 확인**
   - 아키텍처 변경, 새 도구/인덱스 도입, 판정 방식 변경을 제안하기 전에 반드시 [docs/DECISION_HISTORY.md](./docs/DECISION_HISTORY.md)를 먼저 읽습니다. 사용자가 명시적으로 재검토를 요청하지 않는 한, 이미 기각·확정된 대안을 반복 제안하지 않습니다.

1. **표준 단일 플랫 구조 유지**
   - 모든 스킬은 `skills/<skill-name>/SKILL.md`에 배치합니다.
   - 수동 인덱스 파일(`skills-index.yaml`, `skill-index.md`)이나 물리적 `drafts/` 폴더를 만들지 않습니다. 모든 탐색 메타데이터와 `draft`/`official` 상태는 각 `SKILL.md`의 YAML frontmatter가 단일 원본(SSoT)입니다.
2. **작성 및 개정 규범 준수**
   - 스킬을 생성하거나 교정하기 전에 [SKILL_AUTHORING_GUIDE.md](./SKILL_AUTHORING_GUIDE.md)를 먼저 읽습니다.
   - 기존 스킬을 수정할 때 맨 아래에 예외 조항을 덧붙이지 않고, 기존 문제점과 신규 규칙을 통합해 **클린 재작성(Clean Rewrite)**합니다.
3. **Draft 및 승인 경계**
   - AI가 제안하는 신규 실험 스킬은 `metadata.status: draft`와 `description`의 `[DRAFT]` 프리픽스로 등록합니다.
   - 기존 `official` 스킬의 개정은 독립 브랜치/PR로 제안하며, 사람의 검토 없이 무단으로 기준을 완화하거나 머지하지 않습니다.
4. **변경 후 필수 검증**
   - 스킬을 추가하거나 수정한 뒤에는 반드시 `bash scripts/validate-skills.sh`를 실행해 frontmatter·네이밍·메타데이터·상대 링크에 오류가 없는지 확인합니다.
5. **원격 작업 경계**
   - Git 원격 등록, push, PR 생성 및 머지는 사용자가 명시적으로 요청하거나 승인한 범위에서만 수행합니다.
6. **스킬 교정 ↔ 하네스 수정 경계 (Meta Reward Hacking 차단)**
   - Stage 4 스킬 교정(`ops-skill-evolution`) 작업은 오직 `skills/` 하위 경로만 수정할 수 있으며, `harness/`의 게이트 판정·상태 머신 코드는 사용자의 명시적 요청 없이 수정하지 않습니다.
   - 하네스 런타임 상태(SQLite DB, `runs/`, 텔레그램 토큰 등)는 반드시 레포 바깥(`~/.dev-automation/`)에 저장하고 저장소에 커밋하지 않습니다.

## 장기 구현·테스트·리뷰 작업

구현은 [설계 기반 구현](skills/impl-design-driven/SKILL.md), 테스트 작성은 [요구사항 기반 테스트](skills/test-spec-driven/SKILL.md), 리뷰/검증 주기는 [범위 기반 리뷰](skills/eval-checkpoint-review/SKILL.md)를 적용합니다. 새 두 스킬은 draft이며 이 작업에서는 사용자 지시로 적용합니다. 다른 프로젝트의 활성 source/official 승격을 자동 변경하지 않습니다.

하네스 교정은 [설계 방향](docs/HARNESS_FEEDBACK_FIRST.md)과 [구현 계획](docs/HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따릅니다. V2.4는 D-18에서 유지한 실행 계약에 적용합니다. 현재 상태는 [진행 기록](docs/HARNESS_IMPLEMENTATION_PROGRESS.md)의 마지막 checkpoint와 git 상태에서 복구합니다. 승인된 별도 리뷰 채팅은 읽기 전용입니다.

작은 커밋은 유지하되 검증·리뷰 단위와 분리합니다. 개발 중에는 변경 기능/해당 checkpoint의 지정 테스트만 수행하고 **전체 구현 종료 전 full을 실행하지 않습니다. 리뷰 최대 3회, 동일 원인/목표의 교정 실패 3회면 중단**합니다. 개발 완료 후 full 1회와 전체 리뷰 한 주기, 이후 독립 검증자의 요구/운영 시나리오 기반 검증을 구분합니다. 독립 full은 목적/환경을 명시해 필요할 때 수행하고, 교정은 부분 확인을 기본으로 합니다. 근거 있는 추가 full의 상한/종료 기준은 리뷰 스킬이 단일 원본입니다.

테스트는 구현 전에 요구/설계에서 정합니다. 단위는 코어 불변조건, 회귀는 실제 재현, E2E는 한 사용자 여정의 연결된 단계로 작성합니다. 구현에 맞춰 기대값을 약화하지 않습니다. 삭제된 V1·폐기 형식의 불필요한 호환은 만들지 않습니다. 중간 보고나 checkpoint 통과를 전체 작업 종료로 간주하지 않습니다.
