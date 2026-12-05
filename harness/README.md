# `rd-harness` (Go 얇은 워크플로우 하네스 + 외부 송수신 프로토콜 + 2계층 채팅·오케스트레이션 + Telegram 어댑터)

`dev-automation`의 Stage 1~4 스킬 계약을 코드(SQLite 상태 머신 + OS 프로세스 격리)로 강제하고, 채널 중립 **외부 송수신 프로토콜(`HTTP+JSON` + `SSE`)** 위에 **앞단 채팅 모델(`gpt-6-luna`) ↔ 중앙 오케스트레이터(`claude-haiku`) 2계층 구조**와 **Telegram 연동 모듈(`1 Chat = 1 Project`, Long-Polling)**을 결합합니다.

> 모든 런타임 상태(SQLite DB, 실행 산출물 `runs/`, 하네스 내부 인증 `auth/`, 텔레그램 봇 토큰)는 레포 바깥 **`~/.dev-automation/`**에 저장됩니다.

## 아키텍처 경계

```text
[외부 채널 어댑터]                  [외부 송수신 프로토콜 v1]
- Telegram Adapter (Long-Polling) ──┐
- Local CLI / curl / 테스트 스크립트 ──┼─► protocol.Transport (POST /v1/messages, GET /v1/events SSE, GET /v1/health)
- 향후 Slack / Web UI / Webhook   ──┘                │
                                                     ▼
                               [앞단 채팅 모듈: internal/chat]
                               ChatResponder (기본: codex / gpt-6-luna)
                               - 작업 비종속적: 요구사항 수신·전달 + 결과 채팅 응답 변환
                                                     │  HandoffRequest / OrchestrationResult
                                                     ▼
                               [중앙 오케스트레이터: internal/orchestrator]
                               Orchestrator (기본: anthropic-api / claude-haiku-5-5)
                               - 노드/프로젝트 & 스킬 카탈로그(SKILL.md frontmatter) 탐색
                               - 작업 분해·순차 실행 순서·우선순위·잔여 작업 계산·내부 지시
                                                     │
                                                     ▼
                               [하위 실행 계층: internal/core + runner + executor]
                               Stage 1~4 워크플로우 엔진 / No-AI CLI / AI Provider Adapters
```

## 빌드 및 기계적 검증 가드레일 (D-15)

```bash
# 최초 1회: Git 훅 활성화 (.githooks/pre-commit, .githooks/pre-push)
bash scripts/install-hooks.sh

# Tier 1: AI 편집 직후 초고속 루프 (gofmt + 증분 golangci-lint + 단위 테스트)
bash scripts/verify-go.sh fast

# Tier 2: Stage 2 완료 / Stage 3 진입 전 전체 기계 관문 (전체 lint + depguard + vet + -race + CLI 스모크 + validate-skills)
bash scripts/verify-go.sh full

# Tier 3: 보안 취약점(govulncheck) + 데드코드(deadcode) + 커버리지 요약
bash scripts/verify-go.sh audit

# 바이너리 설치
cd harness && go build -o ~/.dev-automation/bin/rd-harness ./cmd/rd-harness
```

## 빠른 시작

### 1. 런타임 설정 및 로컬 `.env` 시크릿 생성 (`~/.dev-automation/`, `0600`)
```bash
rd-harness init-config
```
- `~/.dev-automation/config.yaml` (`0600`)과 `~/.dev-automation/.env` (`0600`, 샘플은 [harness/.env.example](./.env.example))가 레포 바깥에 자동 생성됩니다.
- 기본 대화·오케스트레이션 역할 매핑:
  - `conversation.chat_responder`: `adapter: codex`, `model: gpt-6-luna` (앞단 채팅 — ChatGPT 구독 CLI)
  - `conversation.orchestrator`: `adapter: anthropic-api`, `model: claude-haiku-5-5` (중앙 오케스트레이터 — Anthropic HTTP API + Prompt Caching)
- `~/.dev-automation/.env`에 `ANTHROPIC_API_KEY=sk-ant-...`를 입력하면 `rd-harness`가 시작 시 자동 로드합니다(프로세스 환경변수가 있으면 최우선 적용).

### 2. ChatGPT 구독 인증을 하네스 내부에 저장 (`~/.dev-automation/auth/codex`)
```bash
# 현재 저장된 인증 상태 확인 (하네스 내부 auth dir + 글로벌 ~/.codex)
rd-harness auth chatgpt --status

# ChatGPT 구독 OAuth 인증 요청 후 ~/.dev-automation/auth/codex 에 저장
rd-harness auth chatgpt --device-auth
```

### 3. 텔레그램 없이 외부 프로토콜 + 2계층 채팅 먼저 검증
```bash
# 터미널 1: 외부 송수신 프로토콜 서버만 먼저 실행 (연결 전 테스트는 --mock)
rd-harness serve --protocol-only --mock

# 터미널 2: 헬스체크 / 프로토콜 왕복 / 2계층 채팅 / 백로그·노드 조회
curl -s http://127.0.0.1:8787/v1/health
rd-harness send --endpoint http://127.0.0.1:8787 --channel http --chat-id test-1 "/ping"
rd-harness send --endpoint http://127.0.0.1:8787 --channel http --chat-id test-1 "/chat 우선순위대로 남은 작업 정리해줘"
rd-harness send --endpoint http://127.0.0.1:8787 --channel http --chat-id test-1 "/tasks"
rd-harness send --endpoint http://127.0.0.1:8787 --channel http --chat-id test-1 "/nodes"
```

### 4. Telegram 연동 모듈 부착 (어댑터 전용 시크릿 분리)
텔레그램 토큰은 코어 `.env`가 아닌 **어댑터 전용 파일** `~/.dev-automation/adapters/telegram.env` (`0600`, 샘플은 [harness/adapters/telegram.env.example](./adapters/telegram.env.example))에서 관리합니다.

```bash
# 어댑터 전용 시크릿 템플릿 생성 (~/.dev-automation/adapters/telegram.env)
rd-harness telegram --init

# 방식 A (통합 실행): 프로토콜 서버 + Telegram 어댑터를 한 프로세스로 실행
rd-harness serve

# 방식 B (분리 브릿지): 실행 중인 프로토콜 서버에 Telegram 어댑터만 외부 모듈로 부착
rd-harness serve --protocol-only
rd-harness telegram --endpoint http://127.0.0.1:8787
```

텔레그램 채팅방 점검 순서:
1. `/ping` — 텔레그램 ↔ 프로토콜 ↔ 하네스 왕복 확인 (No-AI)
2. `/chat <메시지>` — 앞단 채팅(`gpt-6-luna`) ↔ 중앙 오케스트레이터(`claude-haiku`) 2계층 대화 확인
3. `/tasks` / `/nodes` — 오케스트레이터 백로그(잔여 작업·우선순위) 및 컨텍스트/스킬 레지스트리 확인
4. `/bind <sibling-project>` → `/new <title>` → 기획 대화 → `/gate0` → 인라인 버튼 승인

### 5. 외부 프로젝트용 5개 좁은 출입구 (CLI · MCP · HTTP) 및 주기적 제보 트리아지 (`D-16`)
`rd-harness serve`는 기존 채팅 프로토콜과 함께 **5개 좁은 HTTP 출입구(`/v1/{guide,check,submit,read,report}`)** 및 **Streamable HTTP MCP(`/mcp`)**를 같은 주소(`http://127.0.0.1:8787`)에 자동으로 엽니다. 외부는 5개 문만 호출하고, 단계·스택·오토메이션 분기는 하네스 내부 라우터가 담당합니다. (기본 스킬 채널은 테스트 기간 `dev` = `draft` 포함; 정식 출시 시 `RD_SKILL_CHANNEL=prod`로 `official` 전용 전환)

```bash
# 1) guide — 의도만 넘기면 내부 라우터가 design/dev/verify/evolve + 스택 자동 분기
rd-harness guide --endpoint http://127.0.0.1:8787 --project-path ../app-automation "리스트 캐싱 구현"
rd-harness guide --endpoint http://127.0.0.1:8787 --project-path ../app-automation --mode gate0 --detail full "DB 스키마 설계"

# 2) check — No-AI 프로젝트 규격/린트/테스트 실행 + Stage 3 검증 번들 (실패 시 내부 인테이크 기록)
rd-harness check --endpoint http://127.0.0.1:8787 --project-path ../app-automation --mode fast

# 3) submit — 외부 작업/결과/교정 요청 투입 → 내부 분류 후 오케스트레이터 큐(intake:global) 자동 적재
rd-harness submit --endpoint http://127.0.0.1:8787 --project app-automation --title "오프라인 재시도 백오프 추가" "모바일 동기화 큐 작업"

# 4) read — 온디맨드 레퍼런스 / 카탈로그 / 인테이크 / 제보 목록 단일 조회
rd-harness read --endpoint http://127.0.0.1:8787 --kind reference --skill gate-blueprint-check --file references/vr-matrix.md
rd-harness read --endpoint http://127.0.0.1:8787 --kind catalog
rd-harness read --endpoint http://127.0.0.1:8787 --kind report --target cli --status open

# 5) report — CLI/MCP/스킬 버그·사용성 불편·개선 제안 전용 통로 (자동 분류 + SQLite 누적, skills/ 직접 수정 0)
rd-harness report --endpoint http://127.0.0.1:8787 --project app-automation --cmd "rd-harness guide" "플래그 이름이 헷갈림"

# 6) 중앙 내부 주기적 제보 파악 (CLI 또는 챗 `/reports` 명령으로 수용/드랍)
rd-harness report list --endpoint http://127.0.0.1:8787 --status open
rd-harness report triage --endpoint http://127.0.0.1:8787 --id <fb_...> --decision accept --note "다음 배치에 반영"
rd-harness report triage --endpoint http://127.0.0.1:8787 --id <fb_...> --decision drop --note "의도된 동작"

# 7) MCP 연결 (공식 Go MCP SDK, 5개 좁은 툴: rd_guide, rd_check, rd_submit, rd_read, rd_report)
# - Streamable HTTP: http://127.0.0.1:8787/mcp
# - stdio 브릿지:    rd-harness mcp --endpoint http://127.0.0.1:8787  (또는 --standalone --channel dev)
```
