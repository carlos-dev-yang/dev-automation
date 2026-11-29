# 프로젝트 AGENTS.md용 R&D 스킬 라우팅 템플릿

아래 섹션을 개별 프로젝트의 루트 `AGENTS.md`(및 필요 시 `CLAUDE.md`)에 복사해 사용하면, Gemini(Antigravity)·Codex·Claude Code 등 모든 AI가 작업 단계별로 중앙 스킬(`rd-skills`)을 주력으로 호출합니다.

---

## R&D Skill Governance & Stage Routing

이 프로젝트는 중앙 스킬 저장소(`rd-skills`)의 스킬을 `.agents/skills` 및 `.claude/skills` 심볼릭 링크로 공유합니다. 모든 AI 에이전트는 임의로 작업 방식을 발명하지 않고, 아래 단계별 주력 스킬을 먼저 로드해 따릅니다.

| 작업 단계 | 수행 조건 | 필수 주력 스킬 |
| :--- | :--- | :--- |
| **Stage 1: 사전 설계·청사진** | 신규 기능·구조·UI·데이터 설계 논의 및 개발 착수 전 최종 점검 | 도메인 설계 스킬(`design-system-arch`, `design-feature-spec`, `design-ui-ux`, `design-data-model`) + **`gate-blueprint-check`** (1문장 Slice + Blast Radius + 4축 검증 매트릭스 `VR-ID` 미확정 시 구현 착수 금지) |
| **Stage 2: 자율 구현 & 기계적 검증** | Gate 0에서 확정된 로드맵·`VR-ID`에 따라 구현 후 No-AI 기계적 관문 통과 | **`impl-autonomous-slice`**(2단 기계적 검증 관문 + `VR-ID` 1:1 테스트 + 중단 조건) + 스택/셋업 스킬(예: `setup-go-guardrails`, `rn-foundation-standard`, `product-ux-composition`, `supabase*`) |
| **Stage 3: 병렬 이중 골든셋** | Stage 2 **전체 기계적 관문 통과 후** PR/출시 가능성 및 코드·테스트 품질 검증 | **구현 AI와 분리된 독립 리뷰어 2명이 동시 병렬 실행:**<br>1. **`eval-release-pr-gate`** (골든셋 A: 기계 관문·`VR-ID` 1:1 충족·스모크 100% Hard Pass/Fail)<br>2. **`eval-senior-quality-gate`** (골든셋 B: 구조·Scope Creep·테스트 품질 감사·심각도 과락제 — `CRITICAL >= 1` 시 FAIL) |
| **Stage 4: 통합 교정 & 가드레일 승격** | 골든셋 A·B **모두 검토가 완료된 뒤** 하나라도 FAIL 발생 시 또는 스킬 생성·승격 시 | **`ops-remediation-director`** 실행 → A·B 통합 근본 원인 분석 및 단일 종합 교정 지시서 생성.<br>**필수 순서**: 반복 실수는 **기계적 가드레일(린트/경계/훅) → 실패-우선 회귀 테스트 → 스킬(`ops-skill-evolution`)** 순으로 가장 강한 계층에 선교정한 뒤 코드를 수정한다. |

### 핵심 금지 원칙
* 구현 AI가 스스로 골든셋 A 또는 B를 최종 통과 판정하지 않는다.
* Stage 2 구현 중 전역 중단 조건(청사진 전제 불일치, 허용 범위 이탈, 미승인 의존성, 동일 실패 2회 반복) 발생 시 임의로 우회 완성하지 않고 즉시 중단·보고한다.
* 골든셋 A·B 중 하나만 먼저 끝났다고 성급히 부분 수정을 시작하지 않고, **두 검토를 모두 완료한 뒤 한 번에 종합 교정 지시서로 수정**한다.
* 골든셋 실패 시 테스트만 통과시키기 위한 하드코딩·예외 무시·목(mock) 우회(Reward Hacking)를 금지한다.
