# rd-skills

멀티 AI(Antigravity/Gemini, OpenAI Codex, Claude Code, Grok 등)가 R&D 프로젝트 전반에서 공통으로 사용하는 **중앙 스킬 저장소 + Go 워크플로우 하네스(CLI · MCP)**입니다.

모든 스킬은 Agent Skills 오픈 스탠다드(`skills/<skill-name>/SKILL.md`)를 따르는 **단일 플랫 폴더(SSoT)**로 중앙에서 관리하며, 개별 프로젝트는 심볼릭 링크 대신 **로컬 중앙 하네스(`rd-harness`)의 CLI 및 공식 MCP 인터페이스(`D-16`)**로 프로젝트 프로필에 맞게 조합된 스킬과 검증 관문을 받아 사용합니다.

## 핵심 문서

- [ARCHITECTURE.md](./ARCHITECTURE.md) — Stage 1~4 파이프라인, 병렬 이중 골든셋, **스킬 선교정 → 작업 후교정** 피드백 루프, Go 하네스·CLI 계약, 디자인 시스템 지연 결정(Deferred ADR)
- [docs/DECISION_HISTORY.md](./docs/DECISION_HISTORY.md) — 모든 핵심 의사결정(D-01 ~ D-16)과 기각된 대안·근거 기록 *(다른 AI 참여 시 필독)*
- [docs/WORK_HISTORY.md](./docs/WORK_HISTORY.md) — 단계별 작업 히스토리, 검증 현황 및 다른 머신 이어하기 체크리스트
- [docs/PROJECT_SETUP_GUIDE.md](./docs/PROJECT_SETUP_GUIDE.md) — 외부 프로젝트에 CLI · MCP를 연결하고 레거시 심볼릭 링크를 전환하는 표준 가이드
- [harness/README.md](./harness/README.md) — Go 얇은 워크플로우 하네스(`rd-harness`) 빌드·로컬 서버·CLI/MCP 딜리버리·Telegram Long-Polling 운영 가이드
- [SKILL_AUTHORING_GUIDE.md](./SKILL_AUTHORING_GUIDE.md) — `SKILL.md` 표준 Frontmatter 규격, `draft` → `official` 승격 규칙, 클린 재작성(Rewrite) 원칙
- [AGENTS.md](./AGENTS.md) — 이 저장소 자체를 수정·관리하는 AI 에이전트 지침
- [templates/PROJECT_AGENTS_ROUTING.md](./templates/PROJECT_AGENTS_ROUTING.md) — 개별 프로젝트의 `AGENTS.md` / `CLAUDE.md`에 붙여 넣는 단계별 MCP/CLI 라우팅 템플릿

## 디렉터리 구조

```text
rd-skills/
├── README.md
├── AGENTS.md
├── ARCHITECTURE.md
├── SKILL_AUTHORING_GUIDE.md
├── docs/
│   ├── DECISION_HISTORY.md
│   ├── PROJECT_SETUP_GUIDE.md
│   └── WORK_HISTORY.md
├── harness/                      # Go 얇은 워크플로우 하네스 + 로컬 실행기 + Telegram Gateway
├── templates/
│   └── PROJECT_AGENTS_ROUTING.md
├── scripts/
│   ├── validate-skills.mjs       # Frontmatter·메타데이터·링크 정합성 검증
│   ├── verify-go.sh              # Go 하네스 기계적 검증 관문 (fast/full/audit)
│   └── link-project.mjs          # 레거시 심볼릭 링크 해제(--unlink) 및 호환 스크립트
└── skills/                       # 단일 플랫 구조 — core, stack:*, general, project:* 전부 일원화
    ├── design-data-model/        # (official 코어 10종 + status:draft 이관·실험 스킬)
    ├── design-feature-spec/
    ├── design-system-arch/
    ├── design-ui-ux/
    ├── eval-release-pr-gate/
    ├── eval-senior-quality-gate/
    ├── gate-blueprint-check/
    ├── impl-autonomous-slice/
    ├── ops-remediation-director/
    ├── ops-skill-evolution/
    └── ...                       # 각 스킬 SKILL.md frontmatter가 유일한 인덱스(SSoT)
```

## 빠른 시작

### 1. 스킬 정합성 검증

```bash
node scripts/validate-skills.mjs
```

### 2. 중앙 하네스 빌드·실행 및 개별 프로젝트 MCP/CLI 연결 (`D-16`)

상세 온보딩·심볼릭 링크 전환 절차는 [docs/PROJECT_SETUP_GUIDE.md](./docs/PROJECT_SETUP_GUIDE.md)와 [harness/README.md](./harness/README.md)를 참고하세요.

```bash
# 1) Go 하네스 빌드 및 로컬 중앙 서버 실행 (HTTP + /v1/capabilities/* + /mcp)
cd harness && go build -o ~/.dev-automation/bin/rd-harness ./cmd/rd-harness
rd-harness serve --protocol-only

# 2) 대상 프로젝트 초기화 (rd-project.yaml 프로필 스캐폴딩 + 레거시 심볼릭 링크 정리)
rd-harness init-project --project ../<target-project> --stacks rn,supabase --service-type mobile-app --clean-links

# 3) CLI 즉시 사용 또는 MCP 연결 (5개 좁은 출입구: guide, check, submit, read, report)
rd-harness guide --endpoint http://127.0.0.1:8787 --project-path ../<target-project> "리스트 캐싱 구현"
rd-harness report --endpoint http://127.0.0.1:8787 --project <target-project> "<CLI/MCP/스킬 버그 또는 개선 제안>"
```

> 개별 프로젝트는 루트 `AGENTS.md`(및 필요 시 `CLAUDE.md`)에 [templates/PROJECT_AGENTS_ROUTING.md](./templates/PROJECT_AGENTS_ROUTING.md)의 5개 좁은 출입구 라우팅 표를 배치해 각 AI가 `rd_guide`, `rd_check`, `rd_submit`, `rd_read`, `rd_report`를 호출하게 하고, 단계·스택·오토메이션 분기는 하네스 내부가 처리합니다.
