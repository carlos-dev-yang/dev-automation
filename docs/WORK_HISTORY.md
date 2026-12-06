# Work History & Machine Handoff (작업 히스토리 및 이어하기 가이드)

> 현재 상태(2026-12-06): 사용자 요청으로 구버전 하네스 구현·전용 테스트를 전체 제거했습니다. 아래 운영·검증·다음 작업 기록은 당시 상태이며 현재 실행 가능성을 뜻하지 않습니다. 전체 보존 커밋은 `03e7be3`입니다. [재구축 기준](../harness/README.md)을 참고하세요.

> **목적**: 다른 머신 또는 새 AI 스레드에서 이 저장소(`dev-automation`) 작업을 즉시 이어갈 수 있도록, 현재까지의 작업 내역·검증 상태·최근 논의 합의·남은 작업(Next Actions)을 시간순으로 기록합니다.
> 아키텍처 확정 결정(D-01 ~ D-15)은 [docs/DECISION_HISTORY.md](./DECISION_HISTORY.md)를 우선 확인합니다.

---

## 1. 작업 타임라인

### Phase A — 중앙 스킬 저장소 초기 구축 (2026-11-21 ~ 2026-11-22)
* `7164e8c` — 중앙 `rd-skills` 저장소 초기화 (`ARCHITECTURE.md`, `SKILL_AUTHORING_GUIDE.md`, `validate-skills.mjs`, `link-project.mjs`, 코어 게이트 스킬 4종: `gate-blueprint-check`, `eval-release-pr-gate`, `eval-senior-quality-gate`, `ops-remediation-director`)
* `5c0a0e0` — 불필요한 벤더별 `agents/openai.yaml`·`grok.yaml` 제거 (`SKILL.md` 단독 원칙, D-03)
* `133b168`, `1a91c5e` — Go 하네스·`AgentExecutor`·Telegram 프로젝트별 채팅·CLI-Operable 아키텍처 문서화 및 의사결정 히스토리 D-01 ~ D-11 기록

### Phase B — Stage 1~4 코어 10종 완성 + 전 스킬 일원화·이관 (2026-11-22)
* `ea43fc9` — Stage 1~4 코어 공식 스킬 6종 추가 (`design-system-arch`, `design-feature-spec`, `design-ui-ux`, `design-data-model`, `impl-autonomous-slice`, `ops-skill-evolution`) → 총 코어 10종 `official` 완비 + [PROJECT_AGENTS_ROUTING.md](../templates/PROJECT_AGENTS_ROUTING.md) 및 [PROJECT_SETUP_GUIDE.md](./PROJECT_SETUP_GUIDE.md) 작성
* `a24490a` — **D-12** 확정 및 반영:
  * `dev-automation`과 모든 대상 프로젝트를 **형제 디렉터리**로 고정 (`scripts/link-project.mjs`에 배치 검증 가드 추가)
  * 대상 프로젝트의 `.agents/skills`·`.claude/skills` 심볼릭 링크(`../../dev-automation/skills`)를 **Git(`120000`)에 직접 등록**
  * 공용·스택·비개발(`general`)·프로젝트 전용(`project:<repo>`) 스킬까지 모두 `skills/` 단일 플랫 구조로 일원화
  * `app-factory` 기존 스킬 9종을 `status: draft`로 규격화 이관

### Phase C — Go 얇은 워크플로우 하네스 MVP 구현 (2026-11-25)
* `12ed437` — **D-13** 확정 및 `AGENTS.md` Meta Reward Hacking 방지 규칙(6번) 추가:
  * `harness/` Go 1.26 / Pure Go SQLite WAL 기반 Stage 1~4 상태 머신, `errgroup` 병렬 골든셋 A/B Fan-out → Fan-in, Read-Only 불변 가드, `skills/` 쓰기 경계 가드, `LocalCLIGateway` + `TelegramGateway` 구현

### Phase D — 외부 송수신 프로토콜 1급 분리 · 2계층 채팅/오케스트레이션 · 실전 모델 검증 (2026-11-25 ~ 2026-11-27)
* **D-14** 확정 및 구현:
  * **외부 송수신 표준 프로토콜 (`harness/internal/protocol`)**:
    * 채널 중립 `IngressMessage` / `EgressMessage` / `HealthStatus` 스키마 및 `Transport` 인터페이스
    * 인프로세스 `Broker`(비동기 이벤트 fan-out) + 네트워크 `Server`/`HTTPClient`(`GET /v1/health`, `POST /v1/messages`, `GET /v1/events` SSE, 선택적 Bearer 인증)
    * `TelegramGateway`와 `LocalCLIGateway`에서 `core.Engine` 직접 의존을 제거해 순수 `protocol.Transport` 어댑터로 분리 (채팅방별 순차 비동기 워커, `typing` 액션, `getMe` 검증, 독립 브릿지 `rd-harness telegram --endpoint ...` 지원)
  * **2계층 대화 · 오케스트레이션 모듈 분리**:
    * 앞단 채팅 모듈 (`harness/internal/chat`, `ChatResponder`): 기본 **`codex/gpt-6-luna`** — 작업 비종속적으로 사용자 의도 수신·정규화 전달(Intake, OpenAI strict JSON Schema) + 오케스트레이터 결과를 자연어 채팅 응답으로 변환(Presentation) 및 비동기 중계(`RelayResult`)
    * 중앙 오케스트레이터 모듈 (`harness/internal/orchestrator`, `Orchestrator`): 기본 **`anthropic-api/claude-haiku-5-5`** — `LocalContextRegistry`(SQLite 노드 + `skills/*/SKILL.md` frontmatter 자동 스캔), 작업 분해·순차 순서·우선순위(P1~P5)·잔여 작업 수 결정론적 재계산, `TaskDispatcher` 브릿지
    * Chat Core 커맨드 추가: `/ping`, `/chat <msg>`, `/tasks`, `/nodes`, `/ask <msg>`, `/reset`
  * **프로바이더 어댑터 및 인증/시크릿 격리**:
    * `CodexAdapter` (`harness/internal/executor/adapters.go`): `codex exec` + `--output-schema` + `CODEX_HOME` 자동 연결 + `ResolveCodexBinary`(ChatGPT 앱 번들 최신 바이너리 `0.171.0` 우선 선택으로 `gpt-6-luna` 카탈로그 호환 해결) + `rd-harness auth chatgpt [--device-auth|--status]`로 `~/.dev-automation/auth/codex`에 구독 인증 저장
    * `AnthropicAPIAdapter` (`harness/internal/executor/anthropic_api.go`): Anthropic HTTP Messages API 직접 호출, 시스템 블록 `cache_control: ephemeral` Prompt Caching 적용, `TokenUsage` 파싱, 추후 클라우드 WIF(OIDC) 전환용 `AnthropicAuthProvider` 인터페이스 분리
    * `GeminiAdapter` 실측 교정: `gemini 0.22.5`의 유효 플래그 `--approval-mode default` 수정, `GOOGLE_CLOUD_PROJECT` 전달, 구조화 에러 파싱, 세션 폴백
    * 시크릿 물리/로더 완전 분리 (`harness/internal/config/dotenv.go`):
      * 코어 전용: `~/.dev-automation/.env` (`0600`, 샘플 [harness/.env.example](https://github.com/carlos-dev-yang/dev-automation/blob/e73e542923809ede5ec9fb545e2250670a7ab092/harness/.env.example)) — `ANTHROPIC_API_KEY` 등 코어 자격 증명만 로드
      * 어댑터 전용: `~/.dev-automation/adapters/telegram.env` (`0600`, 샘플 [harness/adapters/telegram.env.example](https://github.com/carlos-dev-yang/dev-automation/blob/e73e542923809ede5ec9fb545e2250670a7ab092/harness/adapters/telegram.env.example)) — `LoadTelegramAdapterEnv`로 Telegram 어댑터만 로드 (`rd-harness telegram --init`)

### Phase E — Stage 2 No-AI 기계적 검증 가드레일 · Go 린트/훅 기반 · 코어 스킬 v2.0 클린 재작성 (2026-11-29)
* **D-15** 확정 및 구현 (AI 작업 결과의 사후 해피패스 편향·검증 누락 근본 해결):
  * **Go 타겟 결정론적 기계 검증 기반 (`harness/`, `scripts/`, `.githooks/`, `rd-project.yaml`)**:
    * [harness/.golangci.yml](../harness/.golangci.yml) (`golangci-lint` v2): `errcheck`, `govet`, `staticcheck`, `errorlint`, `bodyclose`, `sqlclosecheck`, `rowserrcheck`, `gosec`, `gocritic`, `cyclop`, `nestif`, `unparam` + **`depguard` 패키지 계층 경계 강제**(`protocol`/`gateway`/`orchestrator`/`chat`/`executor` 역전 차단)
    * [scripts/verify-go.sh](../scripts/verify-go.sh): `fast`(Inner Loop <2초) / `static` / `test`(`-race -count=1`) / `smoke`(실빌드 바이너리 CLI·HTTP 왕복) / `full`(Stage 2 Exit Gate) / `audit`(`govulncheck` + `deadcode` + 커버리지)
    * [rd-project.yaml](../rd-project.yaml) 루트 도그푸딩 + `.githooks/pre-commit`·`.githooks/pre-push` (`main` 직접 push 차단 + 전체 게이트) + [scripts/install-hooks.sh](../scripts/install-hooks.sh)
    * 베이스라인 린트 실행 중 즉시 적발된 기계적 결함 3건 선수정(`guards.go` `SA4011` 비효율 `break`, `store.go` `rows.Err()`/`defer rows.Close()`, `adapters.go`/`runner.go` `errorlint`)
  * **코어 스킬 `v2.0` 클린 재작성 + Go 셋업 스킬 추가**:
    * `gate-blueprint-check`, `impl-autonomous-slice`, `eval-release-pr-gate`, `eval-senior-quality-gate`, `ops-remediation-director`, `ops-skill-evolution` 6종을 `v2.0`으로 통합 재작성(구현 전 4축 검증 매트릭스 `VR-ID`, Stage 2 2단 기계 관문, 테스트 품질 감사·Scope Creep 탐지, 기계적 가드레일 우선 승격)
    * 신규 `skills/setup-go-guardrails/SKILL.md` (`status: draft`) + `references/go-guardrails-blueprint.md` 추가

### Phase F — 채팅·오케스트레이션 SQLite 영속 큐 · 슬라이딩 컨텍스트 · B-08 해결 (2026-11-30)
* MCP/CLI 딜리버리 트랙(`internal/skillset`, `internal/capability`, `internal/mcp`)과 직교하도록 채팅·오케스트레이션·큐 모듈을 분리해 구현:
  * **SQLite 영속 계층 (`harness/internal/store/store_chat.go`)**: `chat_messages`(전체 대화 원문 + 최근 N턴 시간순 슬라이싱), `orchestrator_tasks`(원자적 Upsert 작업 큐), `scoped_chat_sessions`(`chat`/`ask` 세션 분리), `ListActiveRunSummaries`(활성 프로젝트 스레드 요약 카드) 추가
  * **멀티턴 슬라이딩 히스토리 (`harness/internal/executor/executor.go`, `anthropic_api.go`)**: `ChatTurn` + `Request.History` 추가, `AnthropicAPIAdapter`의 `user`/`assistant` 교대 정규화 + 시스템 블록 `cache_control: ephemeral` 유지
  * **영속 백로그 & 의존성 큐 (`harness/internal/orchestrator/`)**: 메모리 백로그를 SQLite `BacklogStore`로 전환, ID 기반 부분 응답 병합 + `DependsOn` 미완료/순환 의존성 게이팅 + 활성 스레드 요약 카드 주입
  * **앞단 채팅/세션 격리 (`harness/internal/chat/`, `core/engine.go`, `config/config.go`)**: Intake stateless 분리(스키마 오염 차단), `/chat`↔`/ask` 세션 격리, `ChatHistoryTurns=10`/`OrchestratorHistoryTurns=6` 슬라이딩 주입, `verify-go.sh smoke`에 **프로세스 재시작 후 `/tasks` 영속 복원 검증** 추가

---

## 1-1. 보존된 하네스 버그 백로그 (Red→Green 구조적 수정 현황)

| ID | 상태 | 심각도 | 위치 | 결함 요약 및 검증 장치 |
| :--- | :---: | :---: | :--- | :--- |
| **B-01** | ✅ 해결 | High | `harness/internal/core/engine.go` | `IncrementRetryCount` 후 `run.RetryCount` 동기화 + `remediationArtifactPath` 단일화 (`TestStage4RemediationDirectiveDeliveredToNextStage2` Red→Green) |
| **B-02** | ✅ 해결 | High | `harness/internal/core/engine.go` | `handlePlainText` 도입으로 미바인딩/무활성 Run 시 `/chat` 폴백 (`TestPlainTextRoutingFallbackToTwoTierChat` + `verify-go.sh smoke` 일반 텍스트 검증) |
| **B-03** | ✅ 해결 | High | `harness/internal/gateway/telegram.go` | `splitMessage` rune 단위 절단 재작성 (`TestSplitMessageKoreanNoNewlinesUTF8Valid` + `FuzzSplitMessage` 1s 스모크) |
| **B-04** | ✅ 해결 | High | `harness/internal/runner/runner.go`, `adapters.go`, `engine.go` | `GitWorkingTreeFingerprint`(porcelain + diff SHA-256 + untracked SHA-256), `GitDiffSummary` untracked 신규 파일 포함, `ClaudeAdapter` ReadOnly `Bash` 차단 |
| **B-05** | ⏳ 대기 | High | `harness/internal/config/config.go` | D-14 Anthropic 소비자 OAuth 금지 정책과 Stage 2/3-A 기본값(`claude` CLI) 불일치 — 정책 확정 필요 |
| **B-06** | ✅ 해결 | Med | `harness/internal/store/store.go`, `engine.go` | 단일 SQLite 트랜잭션 `ClaimQueuedRunForRepoLock` 도입으로 TOCTOU 구조적 차단 (`TestConcurrentRepoLockAtomicClaim` 5고루틴 배리어 경합 + `-race`) |
| **B-07** | ✅ 해결 | Med | `harness/cmd/rd-harness/main.go`, `runner/runner.go`, `.golangci.yml` | `internal/runner` 단일 서브프로세스 래퍼 통합 + `ResolveCodexBinary` 경유 + **`forbidigo`로 `exec.Command` 직접 호출 영구 차단** |
| **B-08** | ✅ 해결 | Med | `harness/internal/chat/responder.go`, `orchestrator.go`, `engine.go`, `store_chat.go` | Intake stateless 분리, `scoped_chat_sessions`로 `/chat`·`/ask` 격리, `computeBacklog` ID 병합·`DependsOn` 게이팅·SQLite 영속화 (`VR-1..VR-7` 통과) |
| **B-09** | ⏳ 대기 | Low | `main.go`, `adapters.go`, `engine.go` | `cmdSend --sync`의 `"local"` 하드코딩, `ClaudeAdapter` 대형 프롬프트 stdin 전환, Stage 2/3-A `ExtraEnv` 전달 |
| **B-10** | ⏳ 대기 | Low | `store/store.go` | `chat_bindings`의 `1:1` 제약과 D-14 `1:N 허브` 스키마 전환 (1~2순위 착수 전 확정) |

---

## 2. 최근 아키텍처 논의 요약 (2026-11-26 ~ 2026-11-27)

1. **구독 CLI vs HTTP API 정책 및 비용 검토**:
   * Anthropic 소비자 구독 OAuth(`claude -p`)를 상시 봇/하네스에 연결하는 것은 2026년 ToS 위반 및 계정 정지 리스크가 높아 **Claude는 HTTP API 키(`claude-haiku-5-5`, 입력 \$0.10/1M·캐시 \$0.01/1M·출력 \$0.50/1M, 개인 2계층 채팅 월 ~\$1~2)**로 확정.
   * OpenAI는 우선 ChatGPT 구독 CLI(`codex/gpt-6-luna`)로 운영하면서 추후 비용/확장 필요 시 API 어댑터로 스위칭 가능하게 유지.
   * Anthropic Workload Identity Federation(WIF/OIDC)은 로컬 Mac에 공인 OIDC Issuer가 없어 실익이 낮으므로 클라우드/CI 배포 시점으로 보류(`AnthropicAuthProvider` 확장점만 확보).
2. **메인 AI 비서(1) → 중앙 오케스트레이터(1) → 프로젝트별 서브 스레드(N) 구조 합의**:
   * 텔레그램 봇 1개의 메인 채팅 창구(`ChatResponder`)에서 전 프로젝트 작업을 지시·보고받고, 중앙 `Orchestrator`가 하위 프로젝트들의 독립 서브 스레드(`WorkThread`/`runs`) 생성·라우팅·우선순위·잔여 작업을 총괄하며, 실제 작업은 각 서브 스레드의 격리 컨텍스트에서 실행.
3. **SQLite 단일 원본(SSoT) 기반 대화 기록 & 슬라이딩 컨텍스트 주입 합의**:
   * 현재 `chat_messages`(전체 대화 원문)와 `orchestrator_tasks`(백로그)는 아직 미영속 상태(백로그는 메모리 보유).
   * 다음 구현 단계에서 전체 대화 원문·백로그·스레드 요약을 SQLite에 영속 저장하고, HTTP API 호출 시 **앞단 채팅은 최근 N턴 + 압축 요약**, **오케스트레이터는 프롬프트 캐시 영역(규칙·스킬·프로젝트) + 활성 서브 스레드 요약 카드 + 백로그 + 최근 대화**만 슬라이싱 주입하기로 정리.

---

## 3. 현재 검증 완료 범위 vs 미관찰/남은 범위

### 검증 완료 (2026-11-27 기준)
* `cd harness && go vet ./... && go test -race ./...` — **9개 패키지 전체 통과** (`chat`, `config`, `core`, `executor`, `gateway`, `orchestrator`, `protocol`, `runner`, `store`, 레이스 0건)
* `node scripts/validate-skills.mjs` — 총 19개 스킬(`official` 10 + `draft` 9) 오류 0건 통과
* **실전 2계층 채팅·프로토콜 왕복 검증 (`--mock` 없이 실제 모델 호출)**:
  * `~/.dev-automation/auth/codex` (ChatGPT 구독 인증) + `~/.dev-automation/.env` (`ANTHROPIC_API_KEY`) + `rd-harness serve --protocol-only`로 실제 HTTP 통신 검증 완료:
    * `GET /v1/health` → `chat_responder: codex/gpt-6-luna`, `orchestrator: anthropic-api/claude-haiku-5-5`
    * 단순 인사 (`/chat 안녕, 반가워`) → `codex/gpt-6-luna` 단독 응답 (오케스트레이터 미호출)
    * 작업 요청 (`/chat ...`) → `codex/gpt-6-luna`(Intake) → `anthropic-api/claude-haiku-5-5`(노드/스킬 19종 탐색 + 작업 2건·우선순위 P2·잔여 2건 분해 + 질의 생성) → `codex/gpt-6-luna`(자연어 채팅 응답 변환) → `/tasks`·`/nodes` 정상 확인

### 미관찰 런타임 범위 (`OPEN / UNVERIFIED`)
1. **실제 Telegram Bot 토큰 실전 송수신**: `httptest` 기반 HTTP 프로토콜 + SSE 통합 테스트 완료. 실제 BotFather 토큰을 `~/.dev-automation/adapters/telegram.env`에 넣어 실전 채팅방 왕복 검증 필요.
2. **Stage 2~4 실제 `claude`/`gemini` 코딩 CLI 풀 루프**: 현재 Stage 1~4 파이프라인은 `MockAdapter`로 검증 완료. 앞단 채팅·오케스트레이터 영속화 이후 실전 프로젝트 1바퀴 검증 예정.

---

## 4. 다음 작업 체크리스트 (Next Actions)

### ① SQLite 대화 원문 · 오케스트레이터 백로그 영속화 + 슬라이딩 컨텍스트 주입 (1순위)
* `store.go`에 `chat_messages`(전체 사용자↔비서 대화 로그)와 `orchestrator_tasks`(스레드/스코프별 작업·우선순위·잔여 상태) 테이블 추가
* `AnthropicAPIAdapter`에 멀티턴 `messages` 슬라이딩 컨텍스트 주입 지원 추가
* `Orchestrator`가 등록된 하위 프로젝트(`projects`)와 활성 서브 스레드(`runs`)의 **요약 카드**를 컨텍스트로 받아 멀티턴 대화를 이어가도록 연결

### ② 메인 AI 비서 → 프로젝트별 서브 스레드(`WorkThread`/`runs`) 생성·라우팅 연결 (2순위)
* 형제 프로젝트 자동 스캔/등록 + `Orchestrator` 액션(`CREATE_THREAD`, `ROUTE_TO_THREAD`, `REORDER_BACKLOG`, `REPORT_STATUS`)을 실제 `store.runs`와 연결

### ③ Telegram 봇 실전 부착 검증 (3순위)
* `~/.dev-automation/adapters/telegram.env`에 `TELEGRAM_BOT_TOKEN`, `TELEGRAM_ALLOWED_USER_IDS` 입력 후 `rd-harness serve` 또는 `rd-harness telegram --endpoint http://127.0.0.1:8787`로 실전 텔레그램 송수신 점검

### ④ 후속 백로그 (앞단 환경 안착 후)
* 하네스 핵심 보장 기능 고도화: frontmatter 기반 동적 스킬 선택·강제 주입, 구조화 기준 문서(Living Blueprint), Gate 0 `Roadmap` 기반 Slice 단위 Stage 2 분할 루프
* `app-factory` 이관 `draft` 9종 실전 검증 후 `official` 승격 또는 폐기
* macOS `launchd` 백그라운드 데몬 등록 스크립트
