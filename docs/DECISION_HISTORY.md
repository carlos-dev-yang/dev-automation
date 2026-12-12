# Architecture Decision History (의사결정 히스토리)

> 현재 변경 범위는 [D-18](#d-18)과 [구현 계획](HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따른다. 미변경 실행 계약은 D-17과 V2.4에 유지한다. 이전 결정은 명시적으로 대체한 범위 밖에서 유효하다.

---

## 의사결정 요약표

| ID | 주제 | 기각/폐기된 대안 | 최종 확정 결정 |
| :--- | :--- | :--- | :--- |
| **D-01** | 스킬 저장소 위치·배포 | 프로젝트 내부 복사·개별 관리 | 독립 중앙 레포(`dev-automation`) + 프로젝트별 단일 심볼릭 링크 |
| **D-02** | 폴더 구조·인덱싱 | 물리 계층 폴더 분리 + 수동 `skills-index.yaml` | 단일 플랫 `skills/<name>/SKILL.md` + 표준 YAML Frontmatter가 유일한 인덱스 |
| **D-03** | 벤더별 부가 YAML | 모든 스킬에 `agents/openai.yaml`, `grok.yaml` 생성 | 기본 `SKILL.md` 단독 유지 (특수 Codex 정책 필요 시에만 예외 추가) |
| **D-04** | Draft 운영·비대화 방지 | 물리 `drafts/` 폴더 분리, 규칙 단순 덧붙이기(Append) | 단일 `skills/` 내 `metadata.status: draft` (신규) + Git Draft PR & 클린 재작성 (기존) |
| **D-05** | 골든셋 실행 구조 | 단일 AI 자가 평가, 골든셋 A → B 순차 실행 | **3자 완전 분리** (`AI #1 ≠ #2 ≠ #3`) + **A·B 동시 병렬 실행 → 모두 완료 후 Fan-in** |
| **D-06** | 골든셋 B 판정 기준 | 100점 만점 중 80점 이상 통과 점수제 | **심각도 기반 과락제** (`CRITICAL >= 1` 시 FAIL, `MEDIUM`/`LOW`는 Advice) |
| **D-07** | 실패 교정 순서·해킹 방지 | 실패 로그만 전달해 코드부터 자동 재시도 | 통합 `ops-remediation-director` 지시서 발급 + **스킬 선교정 → 작업 후교정** 강제 |
| **D-08** | 전사 공용 디자인 시스템 | 앱별 자유도 영구 고정 vs 지금 즉시 공용 킷 구축 | 장기 목표는 공용 디자인 시스템(중간점) 도입, **현시점은 앱 출시 후로 보류(Deferred ADR)** |
| **D-09** | 하네스 엔진·AI 통합·격리 | Node.js 엔진, LangChain/LangGraph 선도입, Docker 격리 | **Go 단일 바이너리** + 단일 `AgentExecutor` 인터페이스 + 레포 락/프로세스/파일 경량 격리 |
| **D-10** | 채팅 구조·프로젝트 제어 | 단일 통합 채팅, 텔레그램 토픽, GUI 수동 검증 의존 | **수신부/처리부 분리** + 텔레그램 **프로젝트별 채팅방** + **CLI-Operable 프로젝트 계약** |
| **D-11** | 구축 우선순위 | 자동화 시스템부터 선구축 | **스킬 단단하게 적용·검증(1순위)** → Go 하네스 및 텔레그램 자동화(2순위) |
| **D-12** | 스킬 일원화·형제 배치·Git 링크 | 프로젝트별 별도 로컬 스킬 폴더, 비개발 스킬 물리 분리, 심볼릭 링크 `.gitignore` | **전 스킬(`core`/`stack:*`/`general`/`project:<repo>`) 단일 일원화** + **형제 디렉터리 고정(`../../dev-automation/skills`)** + **대상 프로젝트 Git(`120000`) 등록** |
| **D-13** | Go 하네스 통합·역할 배치·Telegram | 별도 하네스 레포 분리, Webhook 서버, 벤더 강제 3분리만 허용 | **`dev-automation/harness/` 단일 레포 통합**(런타임은 `~/.dev-automation/` 격리) + **프로세스/세션 완전 분리 기반 `gemini`/`claude` 역할 배치** + **로컬 실행기 + Telegram Long-Polling** |
| **D-14** | 외부 프로토콜·2계층 채팅/오케스트레이션·인증 격리 | 단일 채팅 모델(Gemini), Telegram 토큰 코어 `.env` 혼재, Claude 구독 CLI 봇 래핑, 로컬 Mac WIF 선도입 | **외부 송수신 프로토콜(`HTTP+JSON`+`SSE`) 1급 분리** + **앞단 채팅(`codex/gpt-6-luna`) ↔ 중앙 오케스트레이터(`anthropic-api/claude-haiku-5-5`) 2계층 분리** + **코어/어댑터 시크릿 분리** + **메인 비서(1)→오케스트레이터(1)→서브 스레드(N) & SQLite 영속 컨텍스트** |
| **D-15** | AI 작업 라인 기계적 검증 가드레일·명세 기반 테스트 | 모든 검토를 스킬·AI 리뷰에 의존, 사후 해피패스 테스트, 별도 테스트 설계 스킬 분리 | **변경 기계 검사·명세 기반 테스트·범위 리뷰와 개발 종료/독립 검증 분리**. 2026-12-09 사용자 재검토로 테스트/리뷰 스킬 분리, 매 Slice·push full 폐기, 3/3 상한 적용 |
| **D-16** | 외부 프로젝트 제공 인터페이스(CLI·MCP)·내부 스킬 딜리버리·피드백 격리 | 심볼릭 링크 단독 배포, 벡터 RAG 선도입, 스킬별 MCP 난립, 외부 직접 스킬 수정, MCP 프로토콜 수작업 구현 | **2-Track 격리(내부 `skills/` SSoT 유지 ↔ 외부 Black-Box Capability v1)** + **RAG 없는 4단계 결정론적 스킬 탐색·조합·Progressive Disclosure(`internal/skillset`, `dev`/`prod` 채널 분리, 기본 `dev`)** + **CLI 1급 인터페이스 + 공식 Go MCP SDK(`modelcontextprotocol/go-sdk`, `internal/mcp` 격리, 5개 도메인 툴, `stdio` & `/mcp`)** + **단방향 `evolve` 인박스(외부 쓰기 0)** |
| **D-17** | V2.4 실행 기반 | 과도기 문서 병렬 적용·초기 풀/강제 훅/다언어 확대 | **Go 통일·단일 커널·공간/점유/보존 분리·committed HEAD·이력 보존형 복구·단계적 강화** |
| **D-18** | [피드백 중심 교정](#d-18) | V2.4 절차의 일괄 재적용, 전체 재구현 | 기존 실행 기반 유지, 작업별 강도 조정, 독립 검증과 결정 재사용 |

---

## 상세 의사결정 기록

### D-01. 독립 중앙 스킬 레포 + 심볼릭 링크 배포
* **초기 출발점**: `app-automation` 모노레포 내부 `.agents/skills/`를 기준으로 멀티 AI(Gemini, Claude, Codex)가 스킬을 공유하도록 정비하려 했음.
* **전환 이유**: 향후 `app-automation` 외 다른 R&D 프로젝트에서도 동일한 R&D 프로세스와 스킬셋을 써야 하며, 관리 주체가 1명(사용자)이므로 스킬은 별도의 독립 프로젝트로 분리하는 것이 자연스러움.
* **최종 결정**: `/Users/carlos-yang/dev/rd-skills` (원격: `carlos-dev-yang/dev-automation.git`)를 단일 원본(SSoT)으로 두고, 개별 프로젝트는 `.agents/skills`와 `.claude/skills`를 심볼릭 링크로 연결해 머지 즉시 전 프로젝트에 반영.

### D-02. 단일 플랫 폴더 + 수동 인덱스(`skills-index.yaml`) 폐기
* **검토했던 대안**:
  1. 스킬을 `core/`, `stack/`, `app/` 물리 폴더로 계층 분리
  2. 물리 폴더는 플랫하게 두되 `skills-index.yaml` 또는 `skill-index.md`를 별도로 두고 다중 태그 관리
* **기각 이유**:
  * 물리 폴더 분리는 여러 성격이 겹치는 스킬(예: Core이면서 Golden Set에 쓰이는 스킬) 관리가 경직됨.
  * Antigravity(Gemini), Claude Code, Codex, Grok 등 **모든 주요 AI가 이미 `.agents/skills/*/SKILL.md` 상단의 YAML frontmatter를 기본 스캔해 자체 인덱싱**함. 수동 인덱스 파일은 AI 오픈 스탠다드 역행 + 이중 관리(Drift) + 토큰 중복을 유발함.
* **최종 결정**: 수동 인덱스 파일을 두지 않고, 각 `SKILL.md`의 표준 frontmatter(`name`, `description`, `metadata`)를 유일한 인덱스로 사용. 향후 스킬이 수천 개 규모로 커지면 그때 frontmatter를 파싱해 자동 생성하는 검색 CLI만 추가.

### D-03. `agents/openai.yaml` · `agents/grok.yaml` 기본 미사용
* **검토했던 대안**: 기존 `app-automation` 일부 스킬의 관례대로 모든 스킬마다 `agents/openai.yaml`과 `agents/grok.yaml`을 함께 생성.
* **기각 이유**: Codex와 Grok 모두 `SKILL.md`의 표준 frontmatter만으로 100% 정상 탐색·호출됨. `openai.yaml`은 UI 표시 문구나 암묵적 자동 호출 차단(`allow_implicit_invocation: false`) 등 특수 정책이 필요할 때만 쓰는 선택 파일임.
* **최종 결정**: 기본은 `skills/<name>/SKILL.md` 단일 파일만 유지해 이중 관리를 없앰.

### D-04. `draft` 운영(물리 폴더 없음) 및 클린 재작성(Rewrite)
* **검토했던 대안**:
  1. `official/`과 `drafts/` 물리 폴더 분리 + 심볼릭 링크 동기화 스크립트
  2. 피드백이 생길 때마다 기존 `SKILL.md` 맨 아래에 예외 규칙 계속 덧붙이기(Append)
* **기각 이유**:
  * 물리적 `drafts/` 폴더 분리는 AI 표준 경로(`.agents/skills/<name>/SKILL.md`)와 어긋나 별도 링크 동기화 스크립트를 요구하고, 승격 시 폴더 이동 비용이 발생함.
  * 단순 덧붙이기는 컨텍스트 비대화와 규칙 간 충돌을 일으킴.
* **최종 결정**:
  * 물리 폴더는 단일 `skills/`만 유지.
  * AI가 새로 제안하는 실험 스킬은 `metadata.status: draft`와 `[DRAFT]` 프리픽스를 달아 실전에서 정식 스킬과 함께 시험한 뒤 유용하면 `official`로 승격(또는 삭제/revert).
  * 기존 정식 스킬 개정은 Git Draft PR을 스테이징으로 삼고, 덧붙이기 대신 **기존 문제점과 신규 룰을 통합한 클린 재작성(Clean Rewrite)**으로 갱신.

### D-05. 3자 완전 분리 + 골든셋 A·B 동시 병렬 실행 후 Fan-in
* **초기 모델**: 골든셋 A(출시 PR 테스트) 통과 후 골든셋 B(시니어 리뷰) 순차 실행.
* **전환 이유**:
  1. 구현한 AI가 스스로 평가하면 확증 편향으로 게이트가 무력화되므로 `구현 AI` ≠ `골든셋 A AI` ≠ `골든셋 B AI` 3자 완전 분리가 필수.
  2. A와 B는 독립적이므로 동시에 병렬 실행해야 대기 시간이 줄어듦.
  3. A 통과가 B 무결함을 보장하지 않으며, A가 깨졌을 때 B의 아키텍처 결함도 같이 잡아야 **한 번의 종합 수정으로 핑퐁(A 고치고 → B 터져서 재작업)을 방지**할 수 있음.
* **최종 결정**: A·B 동시 병렬 수행 → **둘 다 검토가 끝난 뒤(Fan-in)** 결과를 합산.

### D-06. 골든셋 B의 ‘80점 점수제’ 폐기 → ‘심각도 기반 과락제’
* **초기 모델**: 골든셋 B(또는 제품 골든셋)를 100점 만점 중 80점 이상이면 통과하는 점수제로 설계.
* **기각 이유**: 100개 항목 중 치명적 결함 1개가 존재해도 99점으로 통과해 버리는 심각한 맹점이 있으며, 실제로는 경미한 리뷰 의견이 있어도 출시 가능한 경우가 많음.
* **최종 결정**:
  * **골든셋 A (출시 PR)**: 하나라도 깨지면 무조건 차단하는 **100% Hard Pass/Fail**.
  * **골든셋 B (시니어 리뷰)**: 우선순위·심각도 기반 **과락제** — `CRITICAL`이 1건이라도 있으면 무조건 `FAIL`, `MEDIUM`/`LOW`는 Advice(권고)로 남기고 통과 허용.

### D-07. Reward Hacking 차단 및 ‘스킬 선교정 → 작업 후교정’ 순서 강제
* **문제 인식**: 골든셋 실패 시 구현 AI에게 결과만 던져 자동 재시도하게 두면, AI는 근본 원인을 고치지 않고 테스트만 통과하는 하드코딩 땜질(Reward Hacking)을 하기 쉬움.
* **최종 결정**:
  * 사람 시니어 리드의 역할을 대리하는 전용 교정 지시 스킬(`ops-remediation-director`)을 신설.
  * A·B 검토가 모두 끝난 뒤 두 리포트와 작업 diff/경로를 통합 분석해 **단일 종합 교정 지시서**를 발급.
  * **순서 강제**: 원인 분석 결과 스킬/청사진 결함(Type S)이 있으면 **작업 코드를 먼저 고치지 않고 반드시 스킬 교정(PR/승인)을 선행한 뒤**, 교정된 스킬을 기반으로 작업(코드)을 교정.

### D-08. 전사 공용 디자인 시스템 — 출시 후 도입 (Deferred ADR)
* **긴장 지점**: 기존 `app-automation`의 `docs/rn-foundation-ui/README.md`는 앱별 시각 자유도를 최우선으로 두지만, R&D 속도와 UI 일관성 측면에서는 전사 모노레포 공용 디자인 시스템이 유리함.
* **최종 결정**: 장기적으로는 앱별 자유도를 존중하되 전사 공용 디자인 시스템을 기준점으로 두는 **적절한 중간점**(필요 시 `rn-foundation` 개정)으로 진화. 단, **현시점에서는 선구축하지 않고 앱이 실제 출시된 이후 도입**하며, 그전까지는 현행 `rn-foundation-ui/README.md` 기준을 준수.

### D-09. Go 기반 경량 하네스 + 단일 `AgentExecutor` (LangChain/LangGraph 보류, 컨테이너 미사용)
* **검토했던 대안**:
  1. Node.js/TypeScript 기반 워크플로우 엔진
  2. 멀티 모델(Gemini/Claude/Codex) 전환을 위한 LangChain / LangGraph 초기 도입
  3. 프로젝트/작업 격리를 위한 Docker 컨테이너
* **기각 이유**:
  * Node.js는 상시 백그라운드 데몬으로 두기엔 메모리 사용량이 높고 성능 이점이 적음.
  * LangChain은 파일 편집·터미널을 쓰는 코딩 CLI(`claude`/`codex`/`gemini`) 호출에 과잉 추상화이며, 단순 인터페이스 통일이 목적이라면 얇은 자체 인터페이스가 훨씬 단순·안정적임. (LangGraph 역시 추후 필요 시 재검토로 보류)
  * Docker 컨테이너는 1인 운영에 과도하게 무겁고, macOS의 Xcode/iOS 시뮬레이터·로컬 Gradle 환경과 호환성이 나쁨.
* **최종 결정**:
  * 하네스 엔진은 **Go** (저메모리 상시 데몬, `errgroup` 네이티브 동시성, 단일 바이너리) + 필요 모듈만 Python 서브프로세스 연결.
  * AI 호출은 Go의 단일 **`AgentExecutor` 인터페이스**로 Gemini · Claude · Codex(CLI/API) 통합.
  * 격리는 **레포 락(순차 큐) + OS 프로세스 분리(골든셋 B `ReadOnly`) + 파일 기반 산출물(`runs/`)**로 경량 구현.

### D-10. 채팅 수신부/처리부 분리 + 텔레그램 프로젝트별 채팅 + CLI-Operable 프로젝트
* **검토했던 대안**:
  1. 단일 메인 채팅방에서 모든 프로젝트 제어
  2. 텔레그램 슈퍼그룹 1개 + Forum Topic(주제별) 운영
* **기각 이유**:
  * 단일 채팅은 컨텍스트 오염과 승인 상태 추적이 어려워, 프로젝트별 개별 채팅을 1급 객체로 먼저 두어야 나중에 상위 메인 오케스트레이터/대시보드에서 서브 프로젝트 작업물에 깔끔히 접근 가능.
  * 텔레그램에서는 토픽보다 **프로젝트별 개별 채팅방(`1 Chat = 1 Project`)**이 운영상 더 명확함.
* **최종 결정**:
  * 채팅 플랫폼 종속 **수신·송신부(Channel Gateway)**와 플랫폼 무관 **내부 처리부(Chat Core)**를 분리(Telegram 우선 → 추후 Slack/Web UI/CLI 확장).
  * 하네스와 채팅이 프로젝트에 접근해 조작·보고할 수 있도록 **앱/프로젝트 자체도 표준 CLI 계약(`rd-project.yaml`)으로 빌드·테스트·E2E·상태 조회가 가능하게(CLI-Operable)** 설계.

### D-11. 실행 우선순위: 스킬 안착 우선 → 하네스·채팅 후속
* **최종 결정**: 초반에는 복잡한 자동화 시스템을 먼저 짓지 않고, **`rd-skills`를 단단하게 정비해 실전 프로젝트에 먼저 붙이는 것(1순위)**이 우선. 스킬이 검증되고 안정화되면(또는 병행 준비를 거쳐) 그 스킬을 기본 전제로 깔고 도는 Go 하네스와 텔레그램 채팅 시스템(2순위)을 구축.

### D-12. 전 스킬 단일 일원화 + 형제 디렉터리 고정 + 심볼릭 링크 Git 등록
* **검토했던 대안**:
  1. 공용 스킬과 프로젝트 전용 스킬·비개발 스킬을 별도 폴더나 프로젝트 내부 `.agents/skills` 실폴더로 분리 관리
  2. `.agents/skills`, `.claude/skills` 심볼릭 링크를 `.gitignore`로 제외해 환경마다 수동 재연결
* **기각 이유**:
  * 프로젝트의 `.agents/skills`와 `.claude/skills`를 단일 심볼릭 링크로 묶는 구조에서는 프로젝트 내부 별도 스킬 폴더를 병행할 수 없고, 비개발/전용 스킬을 분리하면 폴더 관리와 AI 자동 탐색이 복잡해짐.
  * `dev-automation`과 모든 대상 프로젝트를 항상 같은 부모 폴더 레벨(형제 디렉터리)에 두면 상대 경로가 예외 없이 `../../dev-automation/skills`로 고정되므로 `.gitignore`로 뺄 이유가 없음.
* **최종 결정**:
  * 공용(`core`), 스택(`stack:*`), 비개발(`general`), 특정 프로젝트 전용(`project:<repo>`)까지 **모든 스킬을 `dev-automation/skills/` 단일 플랫 구조로 일원화**하고, 오동작 차단은 `description`(레포·사용 조건 명시)과 `metadata.scopes`로 제어.
  * 스킬 실행에 필요한 추가 환경·런타임 요건은 `SKILL.md` 사전 요건에 명시. 범용/비개발 자체 스크립트는 `skills/<name>/scripts/`에 동봉하고, 프로젝트 종속 스크립트는 해당 프로젝트에 두되 `SKILL.md`에서 CWD 기준 경로로 참조.
  * 모든 대상 프로젝트는 기존 `.agents/skills`·`.claude/skills` 실폴더를 비운 뒤 `../../dev-automation/skills` 심볼릭 링크를 생성해 **대상 프로젝트 Git(`120000`)에 직접 등록**(`scripts/link-project.mjs`에서 형제 배치 검증).

### D-13. `dev-automation/harness/` 통합 + 프로세스 분리 역할 배치 + 로컬 실행기/Telegram Long-Polling
* **검토했던 대안**:
  1. Go 하네스를 별도 저장소(`rd-harness`)로 분리
  2. Telegram Webhook HTTPS 서버 구성
  3. 3자 분리를 반드시 서로 다른 3개 벤더로만 제한
* **기각 이유**:
  * 스킬 출력 계약(`Gate 0`, `Golden Set A/B`, `Remediation Sequence`)과 하네스 파서·상태 머신은 한 셋이므로, 레포 분리 시 버전 드리프트와 온보딩 복잡도만 증가함. (대상 프로젝트는 `../../dev-automation/skills`만 링크하므로 `harness/` 노출 없음)
  * 1인 로컬 Mac 데몬 환경에서는 공인 IP/TLS가 필요한 Webhook보다 Long-Polling(`getUpdates`)이 단순·안전함.
  * D-05 3자 분리의 본질은 **구현 컨텍스트와 평가 컨텍스트의 완전 단절(독립 스레드·별도 OS 프로세스)**이며, 실행기만 독립 분리하면 동일 벤더 CLI를 쓰더라도 확증 편향을 차단할 수 있음(설정 1줄로 타 어댑터 확장 가능).
* **최종 결정**:
  * 하네스 소스는 `dev-automation/harness/`에 두고, 런타임 상태(SQLite DB, `runs/`, 시크릿 토큰)는 레포 바깥 `~/.dev-automation/`에 격리.
  * 기본 역할 매핑(독립 프로세스 분리 실행): Stage 1 기획·Gate 0 = `gemini`, Stage 2 구현 = `claude`, Stage 3-A 골든셋 A = No-AI Runner + `claude`(신규 독립 프로세스), Stage 3-B 골든셋 B = `gemini`(Read-Only), Stage 4 진단·스킬 교정 = `gemini`.
  * 내부 테스트 가능한 로컬 실행기(`LocalCLIGateway`)와 외부 운영 창구(`TelegramGateway` Long-Polling + `allowed_user_ids` 화이트리스트)를 동일 `Chat Core` 위에 배치.
  * Stage 4 스킬 교정 AI(`ops-skill-evolution`)는 `skills/` 경로만 수정 가능하며 `harness/` 무단 수정을 금지(Meta Reward Hacking 차단).

### D-14. 외부 송수신 프로토콜 1급 분리 + 2계층 채팅·오케스트레이션 + 인증·시크릿 경계 + 멀티 스레드 방향
* **검토했던 대안**:
  1. Telegram 모듈이 `core.Engine`을 직접 호출하고, 채팅·오케스트레이션을 단일 모델(Gemini 구독 CLI)로 처리
  2. Anthropic Claude Pro/Max 소비자 구독 OAuth(`claude -p`)를 상시 봇/하네스 백엔드에 연결
  3. 로컬 Mac 데몬에서 Anthropic Workload Identity Federation(OIDC WIF) 즉시 도입
  4. `TELEGRAM_BOT_TOKEN`을 하네스 코어 `.env`에 함께 보관
* **기각 이유**:
  * 외부 채널(Telegram 등)이 하네스 코어에 강결합되면 프로토콜 단독 테스트와 향후 Slack/Web UI 확장이 어려움.
  * 앞단 대화와 중앙 작업 분배·우선순위·잔여 작업 계산을 한 모델에 몰면 채팅이 특정 작업에 종속되고 관리가 무너짐.
  * Anthropic은 2026년 소비자 구독 OAuth의 서드파티 하네스·봇 래핑을 명시 금지하고 계정 정지 단속을 강화함. 반면 최신 `claude-haiku-5-5` HTTP API는 입력 \$0.10/1M(캐시 \$0.01/1M), 출력 \$0.50/1M으로 1인 운영 시 월 \$1~2 수준이며 속도·캐싱·비용 통제 면에서도 압도적으로 유리.
  * Anthropic WIF(OIDC)는 공인 HTTPS JWKS를 제공하는 클라우드/CI(GitHub Actions, AWS, GCP 등)용이며, 로컬 Mac 데몬에는 공인 OIDC Issuer가 없어 오히려 복잡도만 증가(추후 클라우드 전환 시 `AnthropicAuthProvider` 인터페이스로 교체 가능).
  * 텔레그램 토큰은 특정 채널 어댑터의 자격 증명이므로 채널 중립 코어 `.env`와 분리되어야 함.
* **최종 결정**:
  * **외부 송수신 프로토콜(`internal/protocol`)**: `Transport` 인터페이스 + `HTTP+JSON`(`POST /v1/messages`, `GET /v1/health`) + `SSE`(`GET /v1/events`)를 1급 경계로 열고, Telegram·Local CLI를 순수 어댑터로 부착.
  * **2계층 대화·오케스트레이션 분리**:
    * 앞단 채팅(`internal/chat`, `ChatResponder`): 기본 `codex/gpt-6-luna` (ChatGPT 구독 CLI, 하네스 내부 `~/.dev-automation/auth/codex` 저장, ChatGPT 앱 번들 최신 바이너리 우선 선택) — 요구사항 전달과 결과 채팅 응답 변환에만 집중.
    * 중앙 오케스트레이터(`internal/orchestrator`, `Orchestrator`): 기본 `anthropic-api/claude-haiku-5-5` (Anthropic HTTP Messages API + Prompt Caching `ephemeral`) — 노드/스킬 카탈로그 탐색, 작업 순서·우선순위·잔여량 계산, 내부 지시 담당.
  * **시크릿 격리**: 코어 전용 `~/.dev-automation/.env`(`ANTHROPIC_API_KEY`, 선택 `RD_PROTOCOL_TOKEN`)와 어댑터 전용 `~/.dev-automation/adapters/telegram.env`(`TELEGRAM_BOT_TOKEN`, `TELEGRAM_ALLOWED_USER_IDS`)를 물리·로더 레벨에서 완전 분리.
  * **멀티 프로젝트·서브 스레드 & SQLite 영속 컨텍스트 방향**: 봇 1개의 메인 AI 비서 창구 → 중앙 오케스트레이터(스레드 매니저) → 프로젝트별 독립 서브 스레드(`WorkThread`/`runs`, N개) 3층 구조로 발전시키며, 전체 대화 기록(`chat_messages`)과 오케스트레이터 백로그(`orchestrator_tasks`)는 SQLite를 단일 원본(SSoT)으로 영속화해 API 호출 시 필요한 컨텍스트(최근 N턴 + 스레드 요약 카드)만 슬라이싱 주입.
  * **구축 순서 유지**: 앞단 통신·2계층 채팅·오케스트레이터 영속/스레드 관리 환경이 안착된 뒤 Stage 2~4 하네스 핵심 보장 기능(동적 스킬 선택, Living Blueprint, Slice 분할 루프)을 순차 고도화.

### D-15. Stage 2 작업 라인 No-AI 기계적 검증 관문 + 4축 검증 매트릭스 통합 + 스택별 셋업 스킬
* **현재 적용 교정 (2026-12-09)**: 사용자 명시 재검토로 테스트 작성과 리뷰 정책을 별도 스킬로 분리한다. `test-spec-driven`은 명세 기반 단위/회귀/E2E 작성 기준, `eval-checkpoint-review`는 범위·재사용·리뷰 3회/동일 교정 실패 3회와 개발/독립 검증 주기의 단일 원본이다. 아래의 별도 테스트 스킬 기각과 매 Slice full 결정은 이 범위에서 대체된다. Go 스킬 검증 명령은 `bash scripts/validate-skills.sh`를 유지한다.
* **검토했던 대안**:
  1. 모든 코드 품질·회귀 검증을 스킬 문구 보강과 AI 코드 리뷰(골든셋)에 의존
  2. 테스트 설계를 기존 코어 스킬과 별도 스킬(`design-test-plan`)로 분리
  3. 1인 운영 편의를 위해 Git 훅을 선택 사항으로 두거나 `main` 직접 push 허용
* **기각 이유**:
  * 기계적 결함(포맷·에러 무시·리소스 누수·아키텍처 의존 역전·레이스)을 AI 리뷰로 잡으면 느리고 비결정적이며, 사후 해피패스 테스트만으로는 UTF-8 깨짐·루프백 off-by-one·TOCTOU 락 경합 같은 결함이 그대로 통과함.
  * 테스트 설계를 별도 스킬로 떼면 기존 Gate 0·Stage 2·Stage 3 스킬의 검증 고리가 끊겨 이전 문서를 보강할 기회를 잃음.
  * 1인 개발이라도 `pre-commit`/`pre-push`와 PR 기반 머지를 강제해야 롤백과 브랜치 분리가 쉬움.
* **최종 결정**:
  * **기계적 검증 vs 스킬 역할 분리**: 문법·스타일·임포트·아키텍처 경계·리소스 누수·레이스·스모크는 AI 호출 없이 동작하는 **2단 기계적 관문(`fast` <2초 Inner Loop → `full` Exit Gate → `audit` 취약점/데드코드)**과 **필수 Git 훅(`.githooks/pre-commit`, `.githooks/pre-push`)**으로 Stage 3 진입 전에 강제 차단.
  * **스킬 집중 영역**: 기존 코어 `official` 6종(`gate-blueprint-check`, `impl-autonomous-slice`, `eval-release-pr-gate`, `eval-senior-quality-gate`, `ops-remediation-director`, `ops-skill-evolution`)을 `v2.0`으로 클린 재작성해 **구현 전 4축 검증 매트릭스(`VR-ID`)**, **1문장 Slice + Blast Radius**, **Red→Green 회귀 규율**, **기계적 가드레일 우선 승격**을 통합.
  * **Go 타겟 레퍼런스 셋업**: `dev-automation` 자체에 `harness/.golangci.yml`(v2 + `depguard`), `scripts/verify-go.sh`, `rd-project.yaml`, `.githooks/`를 먼저 적용(도그푸딩)하고, 타 Go 프로젝트에도 동일 적용할 수 있도록 `skills/setup-go-guardrails/SKILL.md`(`status: draft`)로 관리.

### D-16. 2-Track 격리 + No-RAG 결정론적 스킬 딜리버리 + CLI/MCP 듀얼 어댑터 + 단방향 `evolve` 인박스
* **배경 및 문제 인식**:
  * 다중 프로젝트에 `../../dev-automation/skills` 심볼릭 링크만으로 배포하면 프로젝트별 분기·관측성·강제력·피드백 수집에 한계가 있으며, 스킬 문서만 제공해서는 AI가 규칙을 그대로 이행하지 않음.
  * 동시에 내부 `skills/` 작성 규범(`D-02`, `D-04`)과 내부 하네스 강화 트랙은 외부 호출과 격리된 상태로 계속 진화해야 함.
* **검토했던 대안**:
  1. 스킬별 1:1 MCP 서버 난립 또는 언어별 물리 MCP 서버 분리
  2. 벡터 임베딩 기반 RAG 스킬 검색 도입
  3. Go 표준 라이브러리로 MCP JSON-RPC/Streamable HTTP 프로토콜을 직접 구현
  4. 외부 프로젝트가 `dev-automation` 스킬 파일을 직접 수정·커밋
* **기각 이유**:
  * 스킬/언어별 MCP 난립은 설정 피로와 매 턴 Tool Bloat(토큰 낭비 + 툴 선택 정확도 하락)를 유발함.
  * 소규모·규범형 스킬(20~수백 개)에 벡터 RAG를 쓰면 필수 코어 규칙 누락, 타 스택 오염, 비결정적 결과 등 품질 저하가 큼.
  * MCP 스펙(버전 협상, Streamable HTTP 세션, 클라이언트별 호환성)을 수작업 대응하는 것은 개발 범위·토큰·유지보수 면에서 비효율적임.
  * 외부 프로젝트의 직접 수정은 Meta Reward Hacking(`AGENTS.md` 규칙 6)과 거버넌스 오염을 초래함.
* **최종 결정**:
  * **No-RAG 결정론적 스킬 엔진(`internal/skillset`)**: 수동 인덱스 없이 `SKILL.md` frontmatter를 mtime 핫리로드 캐싱하고, `channel(dev|prod)`(테스트 기간 기본 `dev` = `draft` 포함, 정식 출시 시 `prod` = `official` 전용 전환) + `project`/`stack`/`service_type` 하드 필터 + 코어/스택/키워드 랭킹 + `compact`/`full` 계층 조합 + `references/` 온디맨드(Progressive Disclosure, 경로 탈출 차단)로 서빙.
  * **단일 블랙박스 코어 + 5개 좁은 외부 출입구(`internal/capability`)**: 외부 출입구는 행동 성격별 5개(`guide` 읽기·내부 의도 분기, `check` 기계검증·리뷰, `submit` 작업/결과/교정 인테이크, `read` 레퍼런스/카탈로그/상태 조회, `report` CLI·MCP·스킬 버그/사용성 개선 전용 제보)로 영구 고정하고, 모든 단계·스택·오토메이션 분기는 하네스 내부 라우터(`router.go`)가 담당. (`rd-project.yaml`의 `profile` 자동 반영)
  * **듀얼 외부 인터페이스 + 오토메이션/챗 합류**: 동일 블랙박스를 **HTTP(`/v1/{guide,check,submit,read,report}`) + CLI(`rd-harness guide|check|submit|read|report`)**와 **공식 Go MCP SDK(`github.com/modelcontextprotocol/go-sdk`, `depguard`로 `internal/mcp`에만 엄격 격리, 5개 툴 `rd_guide`/`rd_check`/`rd_submit`/`rd_read`/`rd_report`, `stdio` 및 `POST /mcp` Streamable HTTP 동시 지원)**로 노출.
  * **단방향 `report` 피드백 루프 & 주기적 트리아지**: 외부 프로젝트·CLI·챗 워커가 제기한 버그/불편/개선 제안은 `cli`/`mcp`/`skill`/`harness`로 자동 분류되어 SQLite `feedback_reports`에 누적(외부 쓰기 권한 0)되고, 중앙에서 CLI(`report list`/`report triage --decision accept|drop`) 또는 챗 명령(`/reports [accept|drop]`)으로 주기적 검토 후 개선 백로그(`orchestrator_tasks`)에 적재하거나 드랍.


### D-17. V2.4 실행 기반

- 결정일: 2026-12-07. 근거: 사용자의 Go 통일 및 V2.3/재조정안 통합·과도기 문서 정리 요청.
- 현재 기준: [V2.4 설계](HARNESS_V2_4_DESIGN.md), [상세 구현 문서](harness-v2.4-implementation/README.md). V2.1~V2.3과 리뷰는 [보관](archive/harness/README.md)이며 현재 지시가 아니다.
- 최신 구현 작업 지침(2026-12-09): 작은 커밋과 기능 checkpoint를 분리한다. 개발 중에는 해당 변경/직접 영향만 지정 테스트로 검증하며 전체 구현 종료 전 full을 하지 않는다. 개발 종료 후 full 1회·전체 리뷰 한 주기와 그 뒤 독립 검증자의 요구/운영 시나리오 검증을 구분한다. 독립 full은 필요성/범위를 명시해 수행할 수 있고 교정은 부분 재검증이 기본이다. 리뷰 최대 3회·동일 교정 실패 3회, 근거 있는 추가 full 한도는 `skills/eval-checkpoint-review/SKILL.md`를 따른다. 테스트는 구현 전 명세에서 정하며 `skills/test-spec-driven/SKILL.md`에 단위/회귀/E2E의 작성·생략·보강·기준 변경을 정의한다. pre-push의 무조건 full은 제거하고 명시 독립 검증만 허용한다. 구 V1·폐기된 개발 형식의 호환/이전은 요구하지 않는다.
- 결정: Go 단일 모듈/바이너리, SQLite·단일 커널/dispatcher. Rust/Python helper·범용 플러그인/DSL·분산 큐·강제 격리는 초기 미도입. 스킬 검증은 Go `rd-harness validate-skills`로 전환했다(개발용 `bash scripts/validate-skills.sh`). 실제 23개 스킬의 출력 동등성과 핵심 오류/경고 시나리오를 확인했고 AGENTS 4항·D-15 적용 내용·훅·rd-project.yaml·안내를 함께 갱신했다. 구 Node validator와 호환 경로는 제거한다. 작성 규칙 검사와 런타임 스킬 신뢰/입장 판정은 분리한다.
- 결정: Workspace identity·현재 reservation·Run 결과 보존을 구분한다. 2026-12-07 추가 사용자 결정에 따라 변경 작업은 Run worktree, 조회는 stable 브랜치의 고정 OID와 프로젝트별 재사용 조회 공간으로 분리한다. 조회마다 worktree를 만들지 않으며 풀은 필수가 아니다. 종료 불명/미보존 진행 공간은 재사용하지 않는다.
- 결정: 변경 결과는 committed HEAD를 후보로 받고 임의 파일 선별 자동 커밋을 하지 않는다. 자동 복구는 영향 범위를 새 커밋으로 적용한다. fresh 세션·구조화된 요약이 기본이며 resume은 후속 capability다.
- 결정: needs_decision과 quota를 같은 Run의 유한 대기/재개로 처리한다. 상태 전이·입력 조립/실효 설정·신뢰 출처·증거를 처음부터 기록한다. 강화는 원인 확인과 관련 사례 검증 후 적용한다.

- 추가 구현 리뷰 반영: work/plan/gate의 공통 발급과 영속 검증 주기, commit/artifact 판정 대상, 비변경 정식 검사, 승인 출처 활성화 이력을 구체화한다. dirty 질문은 접수하고 해당 worktree를 보존하며 질문 전 commit/마무리 호출을 강제하지 않는다. 국소 복구는 유한한 복구 Attempt 기본, 안전한 구간만 선택 revert한다. 근거는 [추가 리뷰와 반영 판단](archive/harness/v2.4/HARNESS_V2_4_IMPL_REVIEW_RESPONSE.md)이다.

- 추가 사용자 결정: 완료 후 별도 트리거로 Run 소유 작업 잔여물을 자동 정리한다. terminal+후처리 의도를 같은 tx에 저장하고 기존 effect/resource 경로를 재사용한다. 결과 보존·실제 merge 확인 후 worktree/로컬 Run branch를 제거하며 작업 결과와 후처리 상태를 구분한다. 기존 ‘명시적 청소만 제공’ 기본값을 대체하되 호스트 전체 GC·원격 branch 삭제·Docker 초기 도입은 추가하지 않는다. [I13](harness-v2.4-implementation/13-post-run-finalization.md).

| 기존 결정 | 유지 | 대체·구체화 |
|---|---|---|
| D-05/D-06 | 코드 결과의 독립 A/B·Fan-in, CRITICAL 과락 | inquiry/비규범 문서는 V2.4 workflow별 평가. A/B를 매 Slice에 반복하지 않음 |
| D-07 | 스킬 결함 확인 시 교정/승인 선행 | 모든 실패를 스킬 문제로 단정하지 않고 원인별 스킬/프로세스/하네스 개선 |
| D-09 | Go·작은 AgentExecutor·컨테이너 보류 | 초기 다른 언어 helper 없음, 전역 repo lease 대신 공통 Workspace reservation, OS 강제 격리 보장 없음 |
| D-13/D-14 | 같은 레포·외부 runtime, 채널/시크릿 분리, 채팅 역할 | 고정 벤더/모델은 설정으로 이동. AI는 제안, 커널이 실행권/상태/완료 집행 |
| D-15 | fast/full·기계 검증·인수 반례·개발 훅 | 초당 성능 숫자는 실측 대상. 서버 보호와 로컬 훅 구분, 모든 Slice 전체 Golden 없음 |
| D-16 | frontmatter 원본·No-RAG·공식 Go MCP SDK·5개 출입구 | old Capability/Store/큐 복원 안 함. 공통 api/커널, managed/assist, 고정 스킬 snapshot·ContextAssembler |

스킬 flat 구조·draft/official·official 개정 PR/사람 검토·skills 전용 교정과 하네스 변경 경계는 유지한다. 설계 정리는 스킬 원문이나 원격 보호 설정을 자동 변경하지 않는다. V2.4 구현, DB 이전, 운영 전환은 별도 완료 근거가 필요하다.

### D-18

**피드백 중심 하네스 교정 · 2026-12-12** — 사용자 결정에 따라 [설계 방향](HARNESS_FEEDBACK_FIRST.md)을 유지하고 [구현 계획](HARNESS_FEEDBACK_IMPLEMENTATION.md)으로 이번 변경 범위와 종료 조건을 정한다.

- D-17의 실행 기반은 유지한다. 작업 분량·불확실성·실패 비용을 분리하고 필요한 설계와 검증 강도를 조절한다. 승인 범위 안의 작은 실패는 원인에 따라 교정한다.
- 승인한 원칙은 Markdown 원본과 근거로 재사용한다. 실행 이력과 적용한 버전을 보존하며, 검증은 사용자 원문과 설계의 차이까지 확인한다. 개선 후보는 자신의 성공 기준을 바꾸지 못한다.
- 사용자가 요청하는 외부 감리는 개념으로 남긴다. 이 결정은 코드 구현·운영 인수·배포 또는 원격 작업 승인을 의미하지 않는다.

#### D-18 적용 사례 · 관리 경로 인수

<!-- rd-decision {"id":"D-18-MCP","version":"2026-12-12","project":"dev_automation","workflow":"inquiry","topic":"managed-completion","state":"approved","source":"docs/DECISION_HISTORY.md","managed_only":true} -->
[설계 원문](HARNESS_FEEDBACK_FIRST.md)의 “관리 경로 자체가 인수 대상일 때 파일 답변만으로 성공을 인정하지 않는다”를 적용한다. 12월 11일 시험은 두 도구가 실패한 채 완료됐다. 고정 답변과 같은 Attempt의 rd_guide 및 rd_submit 성공을 확인한다. 비대상 조회에는 강제하지 않는다. [당시 증거](HARNESS_MINIMAL_OUTPUT_IMPLEMENTATION.md)와 달라진 승인 조건이 있으면 해당 차이만 재검토한다.

<!-- rd-decision {"id":"D-18-VERIFY","version":"2026-12-12","project":"dev_automation","workflow":"quick-code","area":"harness/internal/kernel","topic":"completion-verification","state":"approved","source":"docs/DECISION_HISTORY.md"} -->
[설계 원문](HARNESS_FEEDBACK_FIRST.md)의 “실패 비용이 크면 작업이 작아도 그 위험을 확인한다”를 따른다. 완료 판정 변경은 정상, 잘못된 성공, 허용 예외를 독립 검증한다. 일반 문구 교정에 이 검증을 일괄 적용하지 않는다. 결정 변경은 사용자 승인 후 새 버전에 반영한다.
