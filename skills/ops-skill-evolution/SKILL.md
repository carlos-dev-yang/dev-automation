---
name: ops-skill-evolution
description: >-
  [Stage 4][Skill Curator] ops-remediation-director가 지목한 Type S(비기계적 스킬 결함)
  또는 신규 스택 가드레일 셋업 스킬을 생성(status: draft)·클린 재작성·승격·폐기한다.
  린트·훅으로 막아야 할 기계적 규칙을 스킬 문장으로 비대화시키지 않도록 경계를 관리한다.
  중앙 rd-skills 레포 갱신 시 사용. 프로젝트 코드 버그 수정이나 골든셋 평가에는 사용하지 않는다.
metadata:
  status: official
  version: "2.0"
  stages: [stage-4]
  scopes: [core]
  roles: [director]
---

# Stage 4: Skill Authoring, Clean Rewrite & Guardrail Boundary

실패 사례가 일회성 수정으로 사라지지 않고 중앙 자산으로 축적되도록 스킬을 관리하되, **기계적 도구(린트·포맷·아키텍처 경계·Git 훅)가 맡아야 할 규칙과 스킬이 맡아야 할 규칙을 엄격히 구분**한다.

## 필수 사전 확인

작업 전 아래 두 문서를 먼저 확인하고 위반하지 않는다:
- [docs/DECISION_HISTORY.md](../../docs/DECISION_HISTORY.md) — 확정 결정(D-01 ~ D-15) 준수, 기각된 대안(수동 인덱스, 물리 `drafts/` 폴더, 점수제 등) 재도입 금지.
- [SKILL_AUTHORING_GUIDE.md](../../SKILL_AUTHORING_GUIDE.md) — 플랫 구조, Frontmatter 규격, 클린 재작성, 150줄 이내 원칙.

## 기계적 가드레일 vs 스킬 경계 원칙

- **스킬에 쓰지 말 것**: 린터·포맷터·컴파일러·`depguard`/Archlint가 1초 만에 잡을 수 있는 문법·스타일·임포트·미사용 변수 규칙을 장황하게 나열하지 않는다.
- **스킬에 담을 것**:
  1. 프로젝트에 그 기계적 가드레일(린트·경계·검증 스크립트·Git 훅)을 **어떻게 표준 셋업할지**(예: `setup-go-guardrails`)
  2. 기계가 잡지 못하는 **아키텍처 설계 원칙, 언어별 치명적 런타임 함정, 명세 기반 테스트 설계, 검증·교정 절차**

## 케이스별 실행 절차

### Case A. 신규 실험·셋업 스킬 생성 (`status: draft`)
1. `skills/<kebab-case-name>/SKILL.md` 단일 구조로 생성한다(벤더별 `agents/openai.yaml`은 특수 정책 없으면 미생성).
2. `metadata.status: draft`와 `description` 앞 `[DRAFT]` 프리픽스, 사용/비사용 시점을 명시한다.
3. 상세 설정 템플릿·체크리스트는 `references/*.md`로 분리해 `SKILL.md` 본문을 150줄 이내로 유지한다.

### Case B. 기존 `official` 스킬 교정 (Clean Rewrite)
1. **덧붙이기(Append) 금지**: 기존 문제와 신규 규칙을 구조적으로 통합해 **클린 재작성**하고 `metadata.version`을 올린다.
2. **기준 완화(Reward Hacking) 금지**: 게이트 통과를 위해 기존 검증·안전 기준을 약화하지 않는다.
3. **충돌·비대화 점검**: `DECISION_HISTORY.md` 및 타 스킬과의 중복·모순을 제거한다.

### Case C. `draft` → `official` 승격 또는 폐기
1. 실전 과제에서 유효성과 부작용 없음이 확인된 `draft`만 `metadata.status: official`로 승격하고 `[DRAFT]`를 제거한다.
2. 효과가 없거나 노이즈만 만드는 `draft`는 즉시 삭제한다.

## 필수 검증

스킬을 생성·수정·승격한 뒤 반드시 저장소 루트에서 아래 검증을 실행해 에러 0건을 확인한다:

```bash
node scripts/validate-skills.mjs
```

## 보고 출력 형식

```text
Skill Evolution Action: [NEW DRAFT | CLEAN REWRITE | PROMOTE TO OFFICIAL | RETIRE]

1. Trigger Evidence & Mechanical-vs-Skill Check:
   - [발단 근거 / 린트·훅으로 대체 불가능한 이유 또는 셋업 스킬 필요성]

2. Target Skill & Structural Change Summary:
   - [skills/<name>/SKILL.md]: [버전 변경 / 통합 재작성 요약]

3. Conflict & Anti-Relaxation Check:
   - [DECISION_HISTORY 및 타 스킬 충돌 0건 / 기존 기준 완화 없음]

4. Validation Output:
   - `node scripts/validate-skills.mjs` 통과 결과
```
