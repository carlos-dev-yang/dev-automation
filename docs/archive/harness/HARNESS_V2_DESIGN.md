> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

# 하네스 v2 설계안: 결정이 쌓이는 강제형 개발 하네스

- 작성일: 2026-12-05
- 상태: 처음부터 다시 설계한 제안. 현재 구현과 [HARNESS_EVOLUTION_PLAN.md](HARNESS_EVOLUTION_PLAN.md)에서는 필요한 부분만 가져왔다.
- 함께 읽을 문서: [설계 재평가](HARNESS_EVOLUTION_REVIEW.md), [의사결정 이력](../../DECISION_HISTORY.md)
- 다이어그램은 Mermaid로 작성했다. GitHub과 공유 페이지 양쪽에서 그대로 렌더링된다.

## 0. 한 문장 정의

**사용자는 결정만 내리고, 그 결정이 스킬로 쌓이며, 하네스는 그 스킬을 MCP로 공급해 에이전트를 증거와 게이트로 묶어 일을 끝내고, 결과를 측정해 다시 스킬과 프로세스를 강화하는 폐루프 시스템.**

세 가지 역할을 분명히 나눈다.

| 구성 | 정체 | 믿는 것 |
|---|---|---|
| 사용자 | 의사결정자. 대화 상대가 아니다 | 자기 판단 |
| 스킬 | 사용자의 판단과 관례가 버전으로 쌓인 것 | 승인된 버전만 |
| 하네스 | 계약, 증거, 판정, 상태의 소유자 | 직접 재실행한 증거만 |
| 에이전트 | 교체 가능한 작업자 | 아무것도 믿지 않는다. 주장은 0점이다 |

## 1. 기존 하네스들과 무엇이 다른가

에이전트 안에서 프롬프트, 서브에이전트, 플러그인으로 작업을 조율하는 계열(oh-my-opencode 같은 도구)과 제어 개념 자체는 비슷하다. 계획 세우기, 역할 분리, 검증, 반복이 그렇다. 차이는 **제어가 어디에 있고, 무엇이 쌓이는가**다.

| 축 | 에이전트 내부 조율 계열 | v2 |
|---|---|---|
| 제어 위치 | 에이전트 세션 안(프롬프트, 플러그인, 서브에이전트) | 에이전트 밖의 커널. 에이전트는 커널이 열어 준 문으로만 진행한다 |
| 다음 단계로 가는 근거 | 에이전트의 판단과 완료 주장 | 하네스가 직접 재실행한 증거와 게이트 판정 |
| 지식 | 정적 프롬프트와 설정 | 버전이 있는 스킬, 결정 원장, 출처 추적 |
| 개선 방식 | 사람이 프롬프트를 손으로 고친다 | Finding에서 제안, 사례 재생 비교, 승인, 발행으로 이어지는 계량 루프 |
| 사람의 역할 | 대화하며 지시한다 | 구조화된 결정 요청에 답한다 |
| 비용 | 세션 단위로 체감한다 | Run 단위 원장. 사람의 시간도 비용으로 기록한다 |

**핵심 차별점은 "결정 → 스킬 승격" 경로다.** 사용자가 한 번 내린 결정은 그 Run에서 끝나지 않는다. 범위(이번만, 이 프로젝트, 전역)를 정해 스킬 규칙으로 승격되고, 다음 Run에서는 같은 질문을 다시 받지 않는다. 시간이 지날수록 결정 요청이 줄어드는 것이 이 시스템이 잘 돌아가고 있다는 지표다.

## 2. 전체 구조: 세 개의 평면과 하나의 루프

```mermaid
flowchart LR
  U(["사용자<br/>의사결정자"])
  subgraph KN["지식 평면"]
    SK["스킬 버전<br/>must · should · ref"]
    DL["결정 원장"]
    PP["프로젝트 프로필<br/>rd-project.yaml"]
  end
  subgraph CP["제어 평면 · 하네스 커널"]
    WF["Workflow 정의"]
    SM["Run · Attempt<br/>상태 기계"]
    PO["정책 · 예산<br/>위험도 하한"]
    GT["게이트 판정"]
    EV["증거 원장<br/>비용 원장"]
  end
  subgraph XP["실행 평면"]
    WT["Run별 worktree<br/>샌드박스 · 권한 프로필"]
    AG["에이전트<br/>CLI 또는 API 루프"]
  end
  subgraph LL["학습 루프"]
    FD["Finding"] --> PR["스킬 · 프로세스<br/>개정 제안"] --> RP["사례 재생 비교"]
  end
  U -- "결정" --> DL
  DL -- "승격" --> SK
  SK -- "MCP로 공급" --> AG
  PP --> PO
  WF --> SM
  PO -.-> SM
  SM -- "Attempt 발급" --> WT --> AG
  AG -- "MCP 조회 · 검사 · 제출" --> SM
  SM --> GT --> EV
  EV --> FD
  SM -- "결정 요청" --> U
  RP -- "발행 승인 요청" --> U
```

| 평면 | 책임 | 결정론 여부 |
|---|---|---|
| 지식 평면 | 스킬, 결정 원장, 프로젝트 프로필. 무엇이 옳은 방식인지 | 내용은 사람이 승인하고, 선택과 조합은 결정론 |
| 제어 평면 | workflow, 상태, 정책, 예산, 게이트, 증거. 무엇을 언제 허용하는지 | 전부 결정론. AI 출력은 제안일 뿐이다 |
| 실행 평면 | 실제 코드 작업 | 비결정론. 그래서 격리하고 묶는다 |
| 학습 루프 | 결과에서 개선을 만들어 지식 평면에 되돌림 | 제안은 AI, 채택은 사례 재생 결과와 사람 승인 |

## 3. 설계 원칙 7개

1. **주장은 0점, 증거만 점수.** 에이전트가 "테스트 통과", "완료"라고 말해도 상태는 바뀌지 않는다. 하네스가 직접 검사를 재실행하고 저장한 증거만 다음 단계를 연다.
2. **진행 문은 하나.** 모든 상태 전이는 커널의 단일 함수가 처리한다. 기대하는 이전 상태와 revision을 조건으로 하는 compare-and-swap 방식이다. 큐, 채팅, MCP 어느 것도 이 문을 우회하지 못한다.
3. **실패는 닫힌 쪽으로.** 스키마 위반, 필수 필드 누락, 잘린 입력, 증거 저장 실패, 관찰하지 못한 항목은 모두 FAIL이다. 기본값은 통과가 아니다.
4. **평가는 결과물 해시에 묶인다.** 판정과 승인은 특정 결과물 해시에 대한 것이다. 결과물이 바뀌면 그에 묶인 판정과 승인은 자동으로 무효가 된다.
5. **사람은 결정만 한다.** 하네스는 사람에게 열린 질문을 던지지 않는다. 선택지, 추천, 영향, 비용을 담은 결정 요청으로 묻는다.
6. **결정은 쌓인다.** 모든 결정은 원장에 남고, 승격 여부를 함께 묻는다. 스킬 규칙은 자신을 만든 결정 ID를 출처로 갖는다.
7. **개선은 측정으로 채택한다.** 스킬과 프로세스 변경은 고정 사례를 재생해 이전 버전과 비교하고, 품질이 같거나 나으면서 비용이 낮을 때만 발행한다.

## 4. 핵심 개념과 데이터 모델

```mermaid
erDiagram
  PROJECT ||--o{ RUN : "실행 대상"
  WORKFLOW ||--o{ RUN : "workflow@version"
  RUN ||--o{ STEP : "단계 인스턴스"
  STEP ||--o{ SLICE : "작업 단위"
  SLICE ||--o{ ATTEMPT : "실행 시도"
  RUN ||--o{ CHECKPOINT : "복구 경계"
  ATTEMPT ||--o{ EVIDENCE : "증거"
  STEP ||--o{ VERDICT : "게이트 판정"
  RUN ||--o{ DECISION_REQUEST : "사람에게 질문"
  DECISION_REQUEST ||--|| DECISION : "답"
  DECISION }o--o{ SKILL_VERSION : "승격 출처"
  VERDICT ||--o{ FINDING : "실패 · 지적"
  FINDING }o--o| PROPOSAL : "개정 제안"
  PROPOSAL ||--o{ REPLAY : "사례 재생"
  CASE ||--o{ REPLAY : "고정 사례"
  RUN ||--o{ COST_ENTRY : "비용 원장"
```

| 개념 | 정의 | 비고 |
|---|---|---|
| Workflow | 단계, 게이트, 산출물 스키마, 전이, 기본 실패 규칙, 예산을 담은 버전 있는 선언 데이터 | Go 구조체로 2~4개만 정의한다. 범용 엔진이나 DSL은 만들지 않는다 |
| Run | 사용자 목표 하나의 전체 생명주기. 최상위 ID | `workflow@version`에 고정된다. 계약을 바꾸면 revision을 올린다 |
| Step | Run 안에서 workflow 단계 하나의 인스턴스 | 예: blueprint, build, verify, evaluate |
| Slice | 한 문장으로 표현되는 작업 단위. 정확히 한 레포에 속한다 | 소유 경로, VR-ID, 완료 조건을 선언한다 |
| Attempt | 에이전트가 실제로 한 번 실행하는 것 | 계약 스냅샷 해시와 Attempt 토큰을 가진다 |
| Checkpoint | 국소 재작업과 재개의 경계 | 소유 경로, 경계 계약 파일 해시, 검증 명령, 기준 커밋 |
| Evidence | 하네스가 직접 만든 검사 결과와 산출물 | 파일로 저장하고 해시를 기록한 뒤에 메타데이터를 쓴다 |
| Verdict | 게이트 판정. 스키마 검증을 통과해야 한다 | 결과물 해시, 평가 기준 버전, 평가자에 묶인다 |
| Decision Request / Decision | 사람에게 묻는 구조화된 질문과 그 답 | 승격 범위를 함께 기록한다 |
| Finding | 판정 실패, 사람의 사후 수정, 반복 오류에서 나온 지적 | 증거에 연결된다 |
| Proposal | 스킬, 프로세스, 하네스에 대한 개정 제안 | 사례 재생 결과가 붙어야 승인 대상이 된다 |
| Case | 재생 가능한 고정 사례 | 요청 스냅샷, 기준 커밋, workflow 버전, 기대 판정, 비용 기준치 |

## 5. Workflow 카탈로그

모든 요청을 개발 파이프라인 전체에 태우지 않는다. 접수할 때 결정론 규칙으로 workflow를 고르고, 실행 중 위험 신호가 보이면 더 무거운 workflow로만 올라간다. 내려가는 경로는 없다.

| Workflow | 대상 | 게이트 | 사람 결정 지점 |
|---|---|---|---|
| `inquiry` | 조회, 분석, 설명. 쓰기 없음 | 없음(출처 표시만) | 없음 |
| `quick-change` | 범위가 작고 위험도 하한에 걸리지 않는 변경 | 기계 검사, 경량 검토 | 결과 확인(선택) |
| `dev-feature` | 기능 구현, 여러 영역을 잇는 변경 | Gate 0, Slice별 fast 검사, 체크포인트, full 검사, Golden A ∥ B | 청사진 승인, 미결 결정, 릴리스 |
| `skill-evolution` | 스킬, 정책, 게이트 정의의 개정 | 사례 재생 비교, 작성 규범 검증 | 발행 승인(항상) |

### 5.1 접수와 workflow 선택

```mermaid
flowchart TD
  IN["요청 접수<br/>CLI · MCP · 채팅 · 자동화"] --> DUP{"같은 이벤트<br/>이미 접수됨?"}
  DUP -- "예" --> RET["기존 Run 반환"]
  DUP -- "아니오" --> SAVE["원문 · 첨부 · 요청자 보존<br/>intake 기록"]
  SAVE --> W{"쓰기가 필요한가"}
  W -- "아니오" --> INQ["inquiry"]
  W -- "예" --> PROT{"보호 경로인가<br/>skills · 정책 · 게이트 정의"}
  PROT -- "예" --> SE["skill-evolution"]
  PROT -- "아니오" --> RF{"위험도 하한에 걸리나<br/>인증 · 권한 · 결제 · 마이그레이션 · 외부 쓰기"}
  RF -- "예" --> DF["dev-feature"]
  RF -- "아니오" --> SZ{"범위가 명확하고 작은가<br/>AI 제안 + 규칙 확인"}
  SZ -- "예" --> QC["quick-change"]
  SZ -- "아니오 · 애매함" --> DF
```

위험도 하한은 경로, 파일 종류, 작업 유형에 대한 결정론 규칙이다. 중앙 정책과 `rd-project.yaml`의 `protected_paths`, `risk_paths`에 선언한다. AI는 복잡도와 범위만 제안할 수 있고, 정책 함수가 `max(하한, 제안)`으로 확정한다. **요청 문장에 "간단한"이 들어 있어도 하한은 내려가지 않는다.**

### 5.2 `dev-feature`: 기본 개발 workflow

```mermaid
flowchart TD
  A["Frame<br/>목표 · 인수 조건 · 미결 결정 추출"] --> DR1{"미결 결정이 있나"}
  DR1 -- "예" --> Q1[/"결정 요청<br/>선택지 · 추천 · 영향"/]
  Q1 --> A
  DR1 -- "아니오" --> B["Blueprint<br/>설계 스킬 조합 · VR-ID · Slice 계획 · 체크포인트 선언"]
  B --> G0{"Gate 0<br/>결정론 검증 + AI 점검"}
  G0 -- "FAIL" --> B
  G0 -- "PASS" --> H0[/"청사진 승인<br/>사람"/]
  H0 --> S["Slice 실행<br/>Attempt 발급"]
  S --> F{"하네스 fast 검사<br/>범위 검사"}
  F -- "실패" --> RT["실패 규칙<br/>재시도 · 재계획 · 결정 요청"]
  RT --> S
  F -- "통과" --> CM["커밋 고정"]
  CM --> CK{"체크포인트 도달?"}
  CK -- "아니오" --> S
  CK -- "예" --> CV{"영역 검증<br/>경계 계약 해시 확인"}
  CV -- "실패" --> RT
  CV -- "통과 · 다음 영역" --> S
  CV -- "통과 · 마지막" --> FULL{"full 기계 검증<br/>하네스 직접 실행"}
  FULL -- "실패" --> RT
  FULL -- "통과" --> AB["Golden A ∥ Golden B<br/>같은 결과물 해시 · 독립 프로세스"]
  AB --> FI{"Fan-in<br/>A=PASS 그리고 B.CRITICAL=0"}
  FI -- "FAIL" --> RM["통합 교정<br/>원인 분류"]
  RM -- "스킬 결함" --> SEV["skill-evolution 하위 Run<br/>승인 후 재개"]
  RM -- "작업 결함" --> S
  SEV --> S
  FI -- "PASS" --> H1[/"릴리스 결정<br/>사람"/]
  H1 --> DONE(["완료 · 학습 루프로 회고 전달"])
```

### 5.3 `quick-change`와 승격 경로

```mermaid
flowchart LR
  Q["단일 Attempt<br/>quick-change 계약"] --> M{"기계 검사<br/>범위 검사"}
  M -- "통과" --> R{"경량 검토<br/>평가 프로필"}
  R -- "통과" --> D(["완료"])
  M -- "실패" --> L{"지역 한도 내?"}
  L -- "예" --> Q
  L -- "아니오" --> X[/"결정 요청"/]
  M -- "위험 경로 변경 감지" --> UP["dev-feature로 승격<br/>지금까지의 결과는 증거로 보존"]
  R -- "범위 초과" --> UP
```

`quick-change`에서도 D-05의 독립 평가를 유지할지는 열린 결정이다(10장 Q-01). 이 설계의 기본값은 "기계 검사 + 독립 경량 검토 1회"다. 이 경우 D-05를 개정해 workflow별 평가 프로필을 공식화해야 한다.

### 5.4 Run 상태 기계

```mermaid
stateDiagram-v2
  state "접수" as Intake
  state "목표 정리" as Framing
  state "청사진" as Planning
  state "사용자 대기" as Waiting
  state "실행" as Executing
  state "기계 검증" as Verifying
  state "평가" as Evaluating
  state "교정" as Remediating
  state "릴리스 대기" as Release
  state "완료" as Done
  state "실패 종료" as Failed
  state "취소" as Cancelled
  [*] --> Intake
  Intake --> Framing
  Framing --> Planning
  Planning --> Executing: 청사진 승인
  Executing --> Verifying: 마지막 체크포인트 통과
  Verifying --> Evaluating: full 통과
  Evaluating --> Release: Fan-in PASS
  Evaluating --> Remediating: Fan-in FAIL
  Remediating --> Executing: 교정 계약 revision
  Verifying --> Executing: 실패 규칙
  Release --> Done: 사람 승인
  Framing --> Waiting
  Planning --> Waiting
  Executing --> Waiting
  Remediating --> Waiting
  Waiting --> Framing: 답변 · 재계획
  Waiting --> Executing: 답변 · 재개
  Waiting --> Cancelled: 취소 결정
  Executing --> Failed: Run 한도 소진 · 복구 불가
  Done --> [*]
  Failed --> [*]
  Cancelled --> [*]
```

`Waiting`에는 항상 사유가 붙는다: `decision`, `approval`, `skill_review`, `budget`, `external_unknown`. 대기 중에는 해당 Run의 Attempt를 새로 발급하지 않는다. 응답이 없다고 승인으로 보지 않는다.

## 6. 강제 구조: 에이전트를 어떻게 묶는가

에이전트는 블랙박스다. 그래서 강제는 **에이전트가 지나가야 하는 길목**에 둔다. 길목은 네 곳이다.

```mermaid
flowchart LR
  subgraph PRE["① 사전 차단"]
    P1["Run별 worktree"]
    P2["권한 프로필 생성<br/>허용 도구 · 쓰기 경로 · 네트워크"]
    P3["보호 경로 쓰기 금지"]
    P4["서브에이전트 · 원격 push 비활성화"]
  end
  subgraph RUN["에이전트 세션"]
    AGT["작업"]
  end
  subgraph HOOK["② 훅 브리지"]
    H1["도구 호출 직전<br/>rd hook → 정책 판정"]
  end
  subgraph VIA["③ MCP 경유"]
    V1["rd_guide · rd_read<br/>현재 단계 계약만"]
    V2["rd_check<br/>하네스가 실행"]
    V3["rd_submit<br/>스키마 검증"]
  end
  subgraph POST["④ 사후 검출"]
    Q1["검사 재실행"]
    Q2["diff 범위 검사"]
    Q3["보호 경로 · 지문 검사"]
    Q4["판정 해시 고정"]
  end
  PRE --> RUN
  RUN <--> HOOK
  RUN <--> VIA
  RUN --> POST
```

| 길목 | 수단 | 강제력 | 비고 |
|---|---|---|---|
| ① 사전 차단 | worktree, 샌드박스 수준, 허용 도구, 쓰기 경로, 네트워크, 타임아웃 | 강함 | 어댑터가 지원하는 만큼만 가능하다. 능력 매트릭스로 관리한다 |
| ② 훅 브리지 | 하네스가 Attempt마다 에이전트 CLI의 훅 설정을 생성한다. 도구 호출 직전에 `rd hook`이 커널 정책으로 허용 또는 거부한다 | 강함(지원 CLI 한정) | Claude Code의 PreToolUse 훅 같은 기능을 쓴다. 지원하지 않는 CLI는 ①과 ④로 대체한다 |
| ③ MCP 경유 | 진행에 필요한 모든 행동(계약 조회, 검사, 제출)은 Attempt 토큰을 가진 MCP 호출로만 가능하다 | 강함 | 토큰은 단계와 revision에 묶이고, Attempt가 끝나면 폐기된다 |
| ④ 사후 검출 | 하네스가 검사를 재실행하고, 선언 경로 밖 변경, 보호 경로 변경, 평가자 쓰기를 검출한다 | 확실함 | 위반하면 Attempt를 거부하고 커밋하지 않는다 |

### 6.1 Attempt 한 번의 강제 시퀀스

```mermaid
sequenceDiagram
  autonumber
  participant K as 커널
  participant W as Worktree
  participant A as 에이전트
  participant M as MCP 서버
  participant C as 검사 실행기
  K->>W: 기준 커밋에서 작업 상태 준비, 권한 프로필과 훅 설정 생성
  K->>K: 계약 스냅샷 생성과 해시 기록, Attempt 토큰 발급
  K->>A: Attempt 시작 (계약 + 토큰)
  A->>M: rd_guide(토큰)
  M-->>A: must 규칙, 인수 조건, 허용 경로, 남은 예산
  A->>A: 작업 (worktree 안에서만)
  A->>M: rd_check(토큰, fast)
  M->>C: 하네스가 직접 실행
  C-->>M: 결과와 증거 저장
  M-->>A: 실패 항목
  A->>M: rd_submit(토큰, 결과 보고)
  M->>K: 제출 접수 (보고는 참고 자료일 뿐)
  K->>C: 검사 재실행
  K->>K: diff 범위 검사, 보호 경로 검사, 스키마 검증
  alt 모두 통과
    K->>W: 커밋 고정, 체크포인트 갱신
  else 하나라도 실패
    K->>K: 실패 규칙 적용 (재시도, 재계획, 결정 요청)
  end
  K->>M: 토큰 폐기
```

### 6.2 강제 장치 목록

| # | 장치 | 막는 것 |
|---|---|---|
| E1 | 단일 전이 함수 + compare-and-swap | 우회 경로, 오래된 승인이나 결과의 반영 |
| E2 | Attempt 토큰(단계, revision 바인딩) | 엉뚱한 단계 진행, 끝난 Attempt의 늦은 제출 |
| E3 | Run별 worktree | 사용자 작업 손상, Run 간 간섭 |
| E4 | 권한 프로필과 훅 브리지 | 허용 밖 도구 사용, 네트워크, 원격 push, 서브에이전트 증식 |
| E5 | 보호 경로 | 작업 중인 에이전트가 스킬, 정책, 게이트를 바꾸는 것(Meta Reward Hacking) |
| E6 | 하네스 직접 검사 | 거짓 완료 보고 |
| E7 | 범위 검사 | Slice 선언 밖 변경 |
| E8 | Fail-closed 판정 | 빈 응답이나 필드 누락이 통과되는 것 |
| E9 | 결과물 해시 바인딩 | 평가 뒤에 바뀐 결과물이 그대로 승인되는 것 |
| E10 | 평가자 독립(별도 프로세스, 읽기 전용, 사후 지문 검사) | 확증 편향, 평가자의 수정 |
| E11 | 예산과 게이트 예비분 | 비용 폭주, 마지막에 검증을 생략하는 것 |

## 7. 스킬 공급: 결정론 조합과 MCP

스킬은 D-16 그대로 RAG 없이 frontmatter로 결정론적으로 고른다. 바뀌는 것은 **무엇을, 어떤 단위로 넘기는지**다.

```mermaid
flowchart LR
  IN1["Step · 역할"] --> SEL
  IN2["프로젝트 프로필<br/>stack · service_type"] --> SEL
  IN3["위험도 · 실행 계획"] --> SEL
  SEL["스킬 선택<br/>frontmatter 하드 필터 + 랭킹"] --> CMP["조합"]
  DEC["적용 범위에 맞는 결정<br/>프로젝트 · 전역"] --> CMP
  CMP --> MUST["must 섹션 전부"]
  CMP --> SHOULD["should 섹션<br/>예산 내에서"]
  CMP --> REF["ref 목록<br/>필요할 때 rd_read로 조회"]
  MUST --> SNAP["계약 스냅샷<br/>스킬 버전 + 해시 고정"]
  SHOULD --> SNAP
  REF --> SNAP
  SNAP --> ATT["Attempt"]
```

- **섹션 등급 표기.** 스킬 본문의 각 섹션을 `must`(항상 전달), `should`(예산 안에서 전달), `ref`(요청 시 조회)로 표시한다. 앞부분만 잘라 내는 방식은 없앤다. 스킬 작성 규범([SKILL_AUTHORING_GUIDE.md](../../../SKILL_AUTHORING_GUIDE.md))을 개정해야 하는 항목이다.
- **결정 출처.** 스킬 규칙에 그 규칙을 만든 결정 ID를 붙인다. 규칙이 왜 있는지 추적할 수 있고, 오래된 결정을 다시 검토할 때 영향 범위를 알 수 있다.
- **두 가지 MCP 모드.** 같은 5개 출입구(`rd_guide`, `rd_read`, `rd_check`, `rd_submit`, `rd_report`)를 두 모드로 쓴다.

| 모드 | 언제 | 토큰 | 할 수 있는 것 |
|---|---|---|---|
| 관리 실행(managed) | 하네스가 띄운 에이전트 | Attempt 토큰 필수 | 현재 단계 계약 조회, 검사, 제출. 상태를 진행시킬 수 있다 |
| 보조(assist) | 사용자가 다른 프로젝트에서 직접 쓰는 Claude Code 등 | 없음 | 스킬 안내, 검사, 제보, 새 요청 접수. 상태를 진행시키지 못한다 |

보조 모드는 사용자가 평소 쓰는 도구에서도 같은 스킬과 결정이 공급되게 한다. 그리고 그 사용 과정에서 나온 제보와 사후 수정도 학습 루프의 입력이 된다.

## 8. 결정과 학습 루프

### 8.1 결정 요청에서 스킬 승격까지

```mermaid
flowchart TD
  T["하네스가 결정이 필요한 지점을 만남<br/>미결 설계 · 예산 초과 · 위험 승격 · 릴리스"] --> R["결정 요청 생성<br/>선택지 · 추천 · 영향 · 추가 비용"]
  R --> U[/"사용자 답변"/]
  U --> L["결정 원장 기록"]
  L --> S{"앞으로도 적용할까"}
  S -- "이번만" --> RUNONLY["이 Run 계약에만 반영"]
  S -- "이 프로젝트" --> PC["프로젝트 스킬 후보"]
  S -- "전역" --> GC["전역 스킬 후보"]
  PC --> SE["skill-evolution Run<br/>클린 재작성 초안"]
  GC --> SE
  SE --> RP["사례 재생 비교"]
  RP --> AP[/"발행 승인"/]
  AP --> PUB["새 스킬 버전 발행<br/>결정 ID를 출처로 기록"]
  PUB --> NEXT["다음 Run부터 같은 질문 없음"]
```

### 8.2 개선 루프

```mermaid
flowchart LR
  SRC1["게이트 실패"] --> FD
  SRC2["사람의 사후 수정<br/>인수 후 사용자가 고친 diff"] --> FD
  SRC3["반복 오류 · 무진전"] --> FD
  SRC4["rd_report 제보"] --> FD
  FD["Finding<br/>증거 연결"] --> DG{"원인 분류"}
  DG -- "요구사항" --> P1["Frame · Blueprint 절차"]
  DG -- "스킬" --> P2["스킬 개정"]
  DG -- "실행 배치" --> P3["모델 · 작업 크기 · 실행 계획"]
  DG -- "하네스 · 평가기" --> P4["하네스 개선 Run<br/>dev-feature로 자기 자신을 개발"]
  P1 --> RP["사례 재생<br/>고정 사례 + 신규 사례"]
  P2 --> RP
  P3 --> RP
  P4 --> RP
  RP --> CMP{"품질 같거나 나음<br/>그리고 비용 같거나 낮음"}
  CMP -- "예" --> AP[/"사람 승인 · 발행"/]
  CMP -- "아니오" --> DROP["폐기 · 기록"]
```

- **사람의 사후 수정을 가장 강한 신호로 다룬다.** 하네스가 "완료"한 결과를 사용자가 나중에 고쳤다면, 그 diff는 스킬이나 게이트가 놓친 것이다. 인수된 결과물 해시와 이후 커밋을 비교해 Finding을 자동으로 만든다.
- **원인 분류는 4종으로 시작한다.** 요구사항, 스킬, 실행 배치, 하네스·평가기. AI가 분류를 제안하고, 스킬이나 프로세스를 바꾸는 쪽으로 이어지는 분류는 사람이 확정한다.
- **사례는 실제 Run에서 승격한다.** 끝난 Run 중 대표적인 것을 Case로 승격한다. 기준 커밋이 있으니 worktree에서 같은 계약으로 다시 돌릴 수 있다. 특정 사례에만 맞춘 개선을 막기 위해 고정 사례와 신규 사례를 구분한다.
- **하네스 자신도 같은 루프를 탄다.** 하네스와 평가기 변경은 `dev-automation`을 대상으로 한 `dev-feature` Run으로 개발한다. 실행 중인 worker가 자기 게이트를 바꾸는 일은 E5로 막혀 있다.

## 9. 비용 모델

| 항목 | 측정 | 집행 |
|---|---|---|
| 에이전트 호출 수 | 모든 어댑터 | Run, Step, Slice 한도 |
| 실행 시간 | 모든 어댑터 | Attempt 타임아웃, Run 총 시간 |
| 토큰 | API 어댑터만. 구독 CLI는 `unknown` | 측정 가능한 경우에만 한도 |
| 재작업 | Attempt 재시도, 체크포인트 재실행, 교정 루프 | 지역 한도, 상위 한도 |
| 사람 비용 | 결정 요청 수, 대기 시간, 사후 수정량 | 집행하지 않고 개선 지표로 쓴다 |

- **예산은 workflow가 정하고, 게이트 예비분을 먼저 떼어 둔다.** 구현이 예산을 다 써서 마지막 검증을 못 하는 경로를 없앤다.
- **재시도 주체는 하나다.** 어댑터 내부 재시도, Attempt 재시도, 체크포인트 재실행이 모두 같은 Run 원장에서 차감된다.
- **비교 단위는 총 인수 비용이다.** 첫 실행 비용이 아니라 분류, 실행, 검증, 교정, 사람 결정까지 합친 비용을 같은 사례에서 비교한다.

## 10. 사용자가 정할 결정

| ID | 결정 | 이 설계의 기본값 |
|---|---|---|
| Q-01 | `quick-change`의 평가 프로필 | 기계 검사 + 독립 경량 검토 1회. D-05 개정이 필요하다 |
| Q-02 | 실행자 방식 | CLI 에이전트 + 하네스 생성 권한 프로필과 훅 브리지(②)를 기본으로 한다. API 루프는 훅이 없는 경우의 대안으로 둔다 |
| Q-03 | 다중 레포 목표 | v1은 Run당 레포 하나, 다중 레포는 부모-자식 Run. 레포 간 계약은 부모 Run의 체크포인트로 검증한다 |
| Q-04 | 원본 저장 방식 | 상태 테이블이 원본, 이벤트는 감사 로그. 재생은 Case로 해결한다 |
| Q-05 | 오케스트레이터 AI(D-14) | 스케줄링과 우선순위는 결정론으로 옮긴다. AI는 Frame, Blueprint, 결과 설명만 맡는다 |
| Q-06 | 결정 요청 채널 | v1은 CLI와 MCP 보조 모드. Telegram은 v1 이후 |
| Q-07 | 구독 CLI를 자동화 백엔드로 쓰는 약관 문제 | 각사 약관을 확인한다. 문제가 되면 API 어댑터로 바꾼다 |

## 11. 시스템 구성 요소

```mermaid
flowchart TB
  subgraph EDGE["입구"]
    CLI["CLI"]
    MCPS["MCP 서버<br/>5개 출입구 · 두 모드"]
    CH["채팅 어댑터<br/>v1 이후"]
  end
  subgraph CORE["커널 (결정론)"]
    INT["Intake<br/>멱등 · 원문 보존"]
    REG["Workflow 레지스트리"]
    KER["상태 기계 · 전이 함수"]
    POL["정책 · 예산 · 위험도 하한"]
    GAT["게이트 판정기<br/>스키마 검증"]
    DEC["결정 서비스"]
  end
  subgraph EXEC["실행"]
    CTX["컨텍스트 조합기<br/>스킬 · 결정 · 계약 스냅샷"]
    WSM["Worktree 관리자"]
    RUNR["어댑터<br/>claude · codex · gemini · api"]
    HKB["훅 브리지"]
    CHK["검사 실행기<br/>rd-project.yaml"]
  end
  subgraph DATA["저장 (~/.dev-automation)"]
    DB[("SQLite<br/>상태 · 원장")]
    FS[("증거 파일<br/>해시")]
  end
  subgraph LEARN["학습"]
    FND["Finding 수집"]
    PRP["제안 · 재생"]
  end
  SKL[("skills/<br/>레포 · 단일 원본")]
  CLI --> INT
  MCPS --> INT
  MCPS --> KER
  CH --> INT
  INT --> KER
  REG --> KER
  POL --> KER
  KER --> GAT
  KER --> DEC
  KER --> CTX
  SKL --> CTX
  CTX --> RUNR
  WSM --> RUNR
  HKB --> POL
  RUNR --> CHK
  KER --> DB
  GAT --> FS
  FS --> FND
  FND --> PRP
  PRP --> SKL
```

- Go 단일 바이너리, SQLite, 컨테이너 미사용(D-09)을 유지한다. 격리는 worktree와 각 CLI의 샌드박스로 한다.
- 커널 패키지는 실행 패키지에 의존하지 않는다. 실행 쪽은 인터페이스로만 커널에 결과를 넘긴다. depguard로 경계를 강제한다.
- 런타임 상태와 증거는 저장소 밖 `~/.dev-automation/`에 둔다(D-13).

## 12. 현재 구현과 계획서에서 가져오는 것

| 출처 | 가져오는 것 | 방식 |
|---|---|---|
| `skills/` 전체 | 스킬 내용 | 그대로 유지. 섹션 등급 표기는 개정 절차로 추가 |
| D-01~D-16 | 원칙과 기각된 대안 | 유지. 바뀌는 항목은 D-17로 기록(D-05 평가 프로필, D-14 오케스트레이터 역할) |
| HARNESS_EVOLUTION_PLAN | Run 단일 ID, 체크포인트 개념, 범위별 실패 규칙, 등급이 품질 기준을 못 낮춘다는 원칙 | 개념으로 흡수 |
| v1 executor | CLI별 실행 특이사항 | 새 어댑터 인터페이스에 맞춰 다시 작성 |
| v1 runner, skillset | 명령 실행, 원자적 쓰기, frontmatter 파싱, 경로 탈출 차단 | 읽고 옮겨 쓴다 |
| v1 테스트 | A/B 동시 판정, 읽기 전용 위반, 레포 락, B-01~B-07 회귀 | 새 인수 시나리오로 변환 |
| 가드레일 | `.golangci.yml`, Git 훅, `verify-go.sh`, `rd-project.yaml` 계약 | 유지하고 새 구조에 맞춤 |

## 13. 구현 순서

```mermaid
flowchart LR
  P0["P0 명세<br/>workflow · 상태 · 능력 매트릭스<br/>계약 · 정책 표"] --> P1["P1 커널<br/>전이 함수 · worktree · Attempt 토큰<br/>MCP managed · 하네스 검사 · 비용 원장"]
  P1 --> P2["P2 quick-change<br/>위험도 하한 · 범위 검사<br/>Finding 수집 시작"]
  P2 --> P3["P3 dev-feature<br/>Gate 0 · Slice · 체크포인트<br/>Golden A ∥ B · 결정 요청"]
  P3 --> P4["P4 학습 루프<br/>Case 승격 · 재생 비교<br/>결정 승격 · skill-evolution"]
  P4 --> P5["P5 강화<br/>훅 브리지 · 부모-자식 Run<br/>채팅 채널"]
```

| 단계 | 끝났다고 볼 기준 |
|---|---|
| P0 | 명세 문서를 다른 AI가 교차 검토하고 사용자가 승인한다. D-17 기록 |
| P1 | 커널을 거치지 않고는 상태를 진행할 수 없다. 필드가 빠진 판정은 통과하지 못한다. 토큰 없는 MCP 제출은 거부된다 |
| P2 | 작은 문서·코드 변경이 개발 파이프라인 전체로 번지지 않는다. 위험 경로를 건드리면 자동으로 승격된다 |
| P3 | 실패한 영역만 재작업한다. 평가 뒤 결과물이 바뀌면 판정이 무효가 된다. 미결 결정은 구조화된 요청으로만 묻는다 |
| P4 | 스킬 개정이 사례 재생 결과 없이는 발행되지 않는다. 승격된 결정이 다음 Run에서 질문을 줄인다 |
| P5 | 지원 CLI에서 허용 밖 도구 호출이 실행 전에 차단된다. 다중 레포 목표를 부모-자식 Run으로 완주한다 |

P2에서 Finding을 모으기 시작하는 이유는, P4에 도달했을 때 비교할 실제 사례가 쌓여 있어야 하기 때문이다.

## 14. 이 설계가 성공했는지 보는 지표

| 지표 | 의미 | 바라는 방향 |
|---|---|---|
| Run당 결정 요청 수 | 결정이 스킬로 쌓이고 있는가 | 시간이 지날수록 감소 |
| 인수 후 사람 수정률 | 게이트가 사용자 기준을 따라잡았는가 | 감소 |
| 총 인수 비용 | 같은 품질을 더 싸게 내는가 | 같은 사례 기준 감소 |
| 게이트 첫 통과율 | 스킬이 구현 단계에서 지켜지는가 | 증가 |
| 동일 원인 재발률 | 학습 루프가 실제로 고치는가 | 감소 |
| 강제 장치 위반 검출 수 | 에이전트가 길목을 우회하려 했는가 | 0이 아니어도 된다. 검출되고 막혔다는 것이 중요 |
