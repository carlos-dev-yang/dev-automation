# 외부 프로젝트 R&D 하네스(MCP · CLI) 세팅 및 전환 가이드

이 문서는 **신규 외부 프로젝트** 또는 **기존 심볼릭 링크(`.agents/skills`, `.claude/skills`)를 쓰던 프로젝트**를 중앙 R&D 하네스(`dev-automation` / `rd-harness`)의 **CLI · MCP 기반 딜리버리(`D-16`)**로 세팅·전환하는 표준 절차서입니다.

> **AI 에이전트 필독**: 세팅을 시작하기 전에 반드시 [docs/DECISION_HISTORY.md](./DECISION_HISTORY.md) (`D-01` ~ `D-16`)을 확인하세요.
> **절대 대상 프로젝트에 `.agents/skills/` 로컬 스킬 폴더를 복사·복원하지 않습니다.** 모든 스킬 원본(SSoT)은 중앙 `dev-automation/skills/`에 단일 유지되며, 대상 프로젝트는 `rd-project.yaml` + MCP/CLI를 통해 동적으로 받아씁니다.

---

## 0. 사전 준비 (중앙 로컬 하네스 1회 설치·실행)

```bash
# 1) rd-harness 바이너리 빌드 (~/.dev-automation/bin/rd-harness)
cd /path/to/dev-automation/harness
go build -o ~/.dev-automation/bin/rd-harness ./cmd/rd-harness

# 2) (선택) PATH에 추가 (~/.zshrc)
export PATH="${HOME}/.dev-automation/bin:${PATH}"

# 3) 중앙 로컬 서버 실행 (HTTP + /v1/capabilities/* + /mcp Streamable HTTP 동시 오픈)
rd-harness serve --protocol-only
```

* 기본 스킬 채널은 테스트 기간 **`dev`(`draft` 스킬 포함)**이며, 정식 전환 시 `RD_SKILL_CHANNEL=prod` 또는 `config.yaml`의 `protocol.skill_channel: prod`로 `official` 전용 서빙으로 바꿀 수 있습니다.
* 중앙 서버 상태 확인: `curl -fsS http://127.0.0.1:8787/v1/health`

---

## 1. 대상 프로젝트 초기화 및 레거시 심볼릭 링크 정리

대상 프로젝트 루트에서 `rd-harness init-project`를 실행합니다. (기존 심볼릭 링크가 있으면 `--clean-links`로 안전하게 제거)

```bash
# 미리보기 (파일 변경 없음)
rd-harness init-project --project . --stacks rn,react,supabase --service-type mobile-app --clean-links --dry-run

# 실제 적용 (rd-project.yaml 생성 + 레거시 심볼릭 링크 제거)
rd-harness init-project --project . --stacks rn,react,supabase --service-type mobile-app --clean-links
```

기존 프로젝트에서 Git에 추적(`120000`) 중이던 심볼릭 링크를 제거한 경우, Git에서도 삭제를 반영합니다:
```bash
git rm --ignore-unmatch .agents/skills .claude/skills
```

> **주의**: 만약 제거 전에 대상 프로젝트에만 존재하던 미이관 실폴더 스킬이 있다면, 대상 프로젝트에 남기지 말고 [SKILL_AUTHORING_GUIDE.md](../SKILL_AUTHORING_GUIDE.md) 규격으로 중앙 `dev-automation/skills/`에 `scopes: [project:<repo>]`로 이관한 뒤 삭제하세요.

---

## 2. `rd-project.yaml` 프로필 및 검증 명령 완성

대상 프로젝트 루트의 `rd-project.yaml`에 스택 프로필과 No-AI 결정론적 검증 명령을 기입합니다:

```yaml
project_id: app-automation
repo_lock_key: app-automation
profile:
  channel: dev                    # dev (draft 포함) | prod (official 전용)
  service_type: mobile-app        # mobile-app | web-app | backend-api | cli | library
  stacks: [rn, react, supabase, postgres]
commands:
  status: "git status -sb"
  static_check: "pnpm typecheck && pnpm lint"
  test: "pnpm test"
  build_check: "pnpm build:check"
```

* 이 프로필이 있으면 AI가 `project_path: "."`만 넘겨도 중앙 하네스가 코어 + 스택 + 프로젝트 전용 스킬을 자동 조합해 줍니다.

---

## 3. MCP 클라이언트 연결 (택 1)

| 연결 방식 | 설정 값 | 추천 대상 |
| :--- | :--- | :--- |
| **Streamable HTTP (권장)** | URL: `http://127.0.0.1:8787/mcp` | `rd-harness serve` 상시 실행 환경, HTTP MCP 지원 IDE/클라이언트 |
| **stdio 프록시** | Command: `~/.dev-automation/bin/rd-harness`<br>Args: `["mcp", "--endpoint", "http://127.0.0.1:8787"]` | `stdio` 기반 MCP 클라이언트 (Claude Code, Codex, Cursor 등) |
| **stdio 단독(데몬 없이)** | Command: `~/.dev-automation/bin/rd-harness`<br>Args: `["mcp", "--standalone", "--channel", "dev"]` | 중앙 데몬을 띄우지 않고 바로 쓰고 싶을 때 |

노출되는 **5개 좁은 MCP 툴** (CLI `guide`, `check`, `submit`, `read`, `report`와 1:1 동일):
1. `rd_guide` — 작업 의도·컨텍스트 전달 → 하네스 내부 라우터가 단계(`design`/`dev`/`verify`/`evolve`)와 스택을 자동 판단·조합
2. `rd_check` — No-AI 프로젝트 검증(`rd-project.yaml`) 실행 + Stage 3 검증 번들 (실패 시 내부 인테이크 자동 기록)
3. `rd_submit` — 외부 작업 요청·결과물·교정 요청을 내부 오토메이션/오케스트레이터 큐로 투입
4. `rd_read` — `reference`(온디맨드 문서), `catalog`, `intake`, `report` 단일 읽기 조회
5. `rd_report` — **CLI/MCP/스킬 버그·사용성 불편·개선 제안 전용 통로** (중앙 SQLite 인박스에 누적 → 챗 `/reports` 또는 `report triage`로 주기적 수용/드랍)

---

## 4. 대상 프로젝트 `AGENTS.md` 라우팅 반영

1. [templates/PROJECT_AGENTS_ROUTING.md](../templates/PROJECT_AGENTS_ROUTING.md)의 `## R&D Harness Governance & Stage Routing (MCP / CLI)` 섹션을 대상 프로젝트 루트 `AGENTS.md`에 반영합니다.
2. 대상 프로젝트 고유 규칙(도메인, 아키텍처, UI, 배포 규칙)은 그대로 보존하고, 옛날 **“`.agents/skills` 심볼릭 링크를 읽어라”** 문구만 제거·교체합니다.
3. `CLAUDE.md`가 있다면 `AGENTS.md`를 따르도록 짧은 포인터만 유지합니다.

---

## 5. 전환 검증 체크리스트

```bash
# 1) 현재 프로젝트 프로필 + 의도 기반 자동 분기 가이드 확인
rd-harness guide --endpoint http://127.0.0.1:8787 --project-path . --json "구현 가이드"

# 2) No-AI 규격/테스트 + 검증 번들 확인
rd-harness check --endpoint http://127.0.0.1:8787 --project-path . --mode fast

# 3) CLI/MCP/스킬 불편·버그 제보 테스트
rd-harness report --endpoint http://127.0.0.1:8787 --project . --cmd "rd-harness guide" "출력 요약 옵션 제안"
```

- [ ] `.agents/skills`, `.claude/skills` 레거시 심볼릭 링크가 제거되었고 로컬 스킬 복원 없이 중앙 SSoT만 참조하는가?
- [ ] `rd-project.yaml`에 `profile`(`channel`, `service_type`, `stacks`)과 `commands`가 정확히 채워져 있는가?
- [ ] `rd-harness guide --project-path . "구현 가이드"` 응답에 의도한 코어·스택 스킬만 포함되고 타 스택 오염이 0건인가?
- [ ] `AGENTS.md`가 5개 좁은 출입구(`rd_guide`, `rd_check`, `rd_submit`, `rd_read`, `rd_report`) 호출 계약으로 갱신되었는가?

---

## 6. 타 프로젝트 AI 스레드용 바로 실행 프롬프트 (복사용)

```text
../dev-automation/docs/PROJECT_SETUP_GUIDE.md 가이드를 읽고,
현재 프로젝트를 레거시 심볼릭 링크 방식에서 중앙 R&D 하네스(CLI · MCP) 방식으로 전환해줘.

필수 준수 사항:
- `.agents/skills`, `.claude/skills` 심볼릭 링크는 제거하되, 대상 프로젝트에 옛날 스킬 폴더를 복사·복원하지 않는다. (모든 스킬 SSoT는 중앙 dev-automation/skills/ 유지)
- 프로젝트 고유 문서(docs/, AGENTS.md의 프로젝트 고유 규칙)는 보존한다.
- 루트 `rd-project.yaml`에 이 프로젝트에 맞는 `profile(channel: dev, service_type, stacks)`과 실제 검증 `commands`를 작성한다.
- 루트 `AGENTS.md`의 R&D 라우팅 섹션을 `../dev-automation/templates/PROJECT_AGENTS_ROUTING.md` 기준으로 5개 좁은 출입구(`rd_guide`, `rd_check`, `rd_submit`, `rd_read`, `rd_report`) / CLI 호출 계약으로 교체한다.
- 전환 후 `rd-harness guide --endpoint http://127.0.0.1:8787 --project-path . --json "구현 가이드"`로 의도한 스택 스킬이 정상 서빙되는지 검증 결과를 보고한다.
- Git commit / push는 내 명시적 승인 전까지 수행하지 않는다.
```
