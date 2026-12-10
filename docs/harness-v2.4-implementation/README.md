# V2.4 상세 구현 오버뷰

이 문서는 리뷰·구현의 시작점이다. 실제 완료 단위·검증된 커밋·남은 경계는 [구현 진행 기록](../HARNESS_IMPLEMENTATION_PROGRESS.md)에서 확인한다. 전체 목표와 의존 관계를 여기서 확인한 뒤 담당 단위의 문서로 이동한다. **문서 묶음은 상세 설계이며, 아래 기능이 구현됐다는 뜻이 아니다.**

현재 위치와 지원 한계는 [현황 보고서](../HARNESS_IMPLEMENTATION_STATUS_REPORT.md)와 [R1–R6 결과](../HARNESS_R1_R6_COMPLETION_REPORT.md)를 읽는다. 초기 개발 목적에 따른 사용자 여정 인수는 [워크플로우 TC](../harness-workflow-acceptance/README.md)에 별도로 정리했다. 과거 미진행 책임/반복 원인은 [상세 회고](../HARNESS_IMPLEMENTATION_RETROSPECTIVE_2026_12_09.md)에 보존한다.

- 기준: [HARNESS_V2_4_DESIGN.md](../HARNESS_V2_4_DESIGN.md)
- 기준 문서 SHA-256: `48c8296990c2ce9bd67e8e265152b732afb45e6f39c3b249217047e8806f1441`
- 기준일: 2026-12-07
- 구현 시작 상태: V1 코드 제거 후 기반만 존재. [현재 기반](../../harness/README.md), [기존 결정](../DECISION_HISTORY.md), [저장소 지침](../../AGENTS.md)
- 이 폴더의 타입·패키지·테이블·API는 V2.4를 구체화한 현재 구현 계약이다. 상위 설계와 충돌하면 V2.4를 따르며 과거안의 대안을 다시 기본값으로 섞지 않는다. 기존 구현의 설명이 아니다. 코드·스킬·원격 설정 변경은 이 문서 작성에 포함하지 않는다.

추가 리뷰의 항목별 수용/수정/보류와 후속 사용자 결정은 [구현 리뷰 반영 보고서](../HARNESS_V2_4_IMPL_REVIEW_RESPONSE.md)에 정리했다. 현재 계약은 이 폴더에 통합했으며 원본 리뷰의 대안 전체를 추가 의무로 적용하지 않는다.

## 1. 만들 시스템

요청을 한 번 접수해 동일 Run으로 관리한다. 커널은 실행 순서·권한·예산·상태·판정을 집행하고, 에이전트는 작업 안에서 자율적으로 일한다. 결과는 검증한 후보에 묶고, 실패·취소·재시작에도 실행권과 기록을 잃지 않는다. 작업 브랜치는 자유롭게 활용하며, 지정 보호 브랜치는 PR 인수 조건을 통과한 통합 기준점으로 운영한다.

첫 작동 버전은 Go 단일 모듈/바이너리의 한 로컬 데몬, SQLite, 변경성 실행 1개, 첫 CLI 어댑터, 스킬 공급, 경량 workflow다. 컨테이너·도구별 훅·분산 scheduler·범용 DSL·전체 사례 상시 재생을 먼저 만들지 않는다.

```mermaid
flowchart LR
  E["CLI · MCP · 채팅"] --> I["접수 · Run"]
  I --> P["계획 해석 · 준비 상태"]
  P --> K["claim · 실행권 · 예산"]
  K --> A["계약/스킬 · AgentExecutor"]
  A --> S["제출 · 종료/정리 · 후보 확정"]
  S --> V["검사 · 독립 평가 · 증거"]
  V --> G["상태 전이 · 재작업 또는 수락"]
  G --> R["작업 브랜치 · PR · 보호 브랜치"]
  G --> F["Finding · 개선 · 새 버전"]
  G --> C["terminal 기록과 후처리 effect 등록"]
  R --> C
  C --> Z["결과 보존 · worktree/로컬 branch/임시 자원 정리"]
```

## 2. 문서 목차와 담당 단위

`Ixx`는 구현 단위, `P0~P5`는 V2.4의 제품 단계다. 번호가 가깝다고 무조건 병렬 구현 가능한 것은 아니다. 각 문서의 선행 조건을 따른다.

| 단위 | 문서 | 단계 | 주요 산출물 | 선행 |
|---|---|---|---|---|
| I00 | [공통 계약·상태·패키지](00-contracts.md) | P0 | 타입, 상태, 명령, 포트 경계, 오류 규격 | V2.4 |
| I01 | [SQLite·영속 기록](01-storage.md) | P1 | migration, 트랜잭션, 실행권, 비용·증거 기록 | I00 |
| I02 | [커널·접수·큐](02-kernel.md) | P1 | 멱등 접수, 계획, claim, 전이, 예산 | I00, I01 |
| I03 | [실행·취소·정리·복구](03-execution-lifecycle.md) | P1→P2 | fake/실제 실행기, Workspace, 종료·재시작 | I00, I01, I02 |
| I04 | [스킬 공급·CLI/MCP](04-skills-and-interfaces.md) | P1→P2 | 스킬 스냅샷, ContextAssembler·입력 manifest, 5개 출입구, 권한 검사 | 순수 공급은 I00, 실행 연결은 I02·I03 |
| I05 | [검사·평가·증거](05-verification.md) | P1→P2 | 후보 확정, 검사, A/B, Fan-in, 증거 | I00~I03; 실제 컨텍스트는 I04 |
| I06 | [경량 workflow·첫 수직 통합](06-quick-workflows.md) | P2 | inquiry, 문서/코드 quick-change, 완료 조건 | I02~I05 |
| I07 | [Git 동기화·보호 브랜치 인수](07-git-integration.md) | P2 | Sync, PR, 기준점 조건, 결과 불명 복구 | I00~I03, I05·I06 |
| I08 | [개발 workflow·체크포인트](08-development-workflow.md) | P3 | Gate 0, Slice, full, 국소 복구 | I06, I07 |
| I09 | [결정·스킬/하네스 개선](09-evolution.md) | P4 | Finding, Case, 발행·적용, control-change | I08; 기초 결정 기록은 I02부터 |
| I10 | [채팅·운영 채널](10-channels-and-operations.md) | P5 | 채널 접수·결정·취소·이벤트 전달 | I04, I06; 전체 제품은 I08·I09 |
| I11 | [검증·출시·운영 전환](11-validation-and-rollout.md) | 전 단계 | T01~T25 추적, 단계별 게이트, 전환 절차 | 각 단위와 함께 사용 |
| I12 | [Go 구현 기반·조립](12-go-foundation.md) | P0~P2 공통 | toolchain/의존성, import 경계, app/config, context, runtime, 첫 전달 순서 | I00와 함께 읽음. 새 제품 단계 아님 |
| I13 | [완료 후 결과 보존·작업 자원 정리](13-post-run-finalization.md) | P1→P2 / I07 연계 | 완료 트리거, worktree/로컬 branch 폐기, 자원별 재시도·정리 상태 | I00~I03/I05, 실제 merge는 I07. 새 workflow 단계 아님 |

## 3. 권장 읽기 경로

- **전체 리뷰:** 이 문서 → I00 → I02 → I03 → I05 → I07 → I13 → I11. 이후 관심 영역을 읽는다.
- **첫 구현:** I12 Go 기반 → I00 계약 고정 → I01 → I02 → I03 fake → I05 fake → I04 연결 → I06 실제 어댑터 → I07.
- **스킬 공급 담당:** 이 문서 → I00 → I04. 커널을 기다리지 않고 파싱·선택·스냅샷을 만들되 실행 우회 API는 만들지 않는다.
- **Git/인수 담당:** 이 문서 → I00 → I05의 후보·Verdict → I07 → I11의 원격 검증.
- **채팅 담당:** 이 문서 → I00 → I04 → I10. 별도 큐·별도 Run 상태 머신을 만들지 않는다.

완료 후 정리 담당자는 I13 → I01 자원/효과 기록 → I03 종료·소유 → I07 머지 확인 → I11 반례를 읽는다. I13-S1을 P1 terminal 처리와, S2/S4를 P2 workspace와, S3를 I07 인수와 함께 구현한다. 후처리 검증을 운영 이후 수동 청소로 미루지 않는다.

## 4. 구현 의존도와 전달 순서

```mermaid
flowchart TD
  C["I00 계약"] --> D["I01 저장"] --> K["I02 커널"]
  K --> X["I03 실행 생명주기"] --> V["I05 검증"]
  C --> S["I04 스킬 순수 공급"]
  K --> API["I04 CLI/MCP 연결"]
  S --> API
  API --> Q["I06 경량 통합"]
  V --> Q
  Q --> G["I07 Git/PR"] --> DEV["I08 개발 흐름"]
  DEV --> L["I09 개선"] --> CHAT["I10 제품 운영"]
  Q -. "기초 채널 연결 가능" .-> CHAT
  T["I11 단계별 검증"] -.-> K
  T -.-> Q
  T -.-> G
  T -.-> CHAT
```

I01의 DB 제약과 I02의 전이 계약은 함께 리뷰한다. I03의 종료 처리와 I05의 후보 확정도 공동 경계다. 파일 담당자가 서로 다른 기준을 만들지 않도록 공통 필드는 I00에만 정의하고, 물리 스키마는 I01이 소유한다.

## 5. 권고 패키지 구조

```text
harness/
  cmd/rd-harness/             조립·CLI 진입점
  internal/app/              설정 검증·concrete 조립·daemon 수명
  internal/domain/           ID·상태·불변 값·판정 타입
  internal/ports/            커널이 요구하는 좁은 인터페이스
  internal/kernel/           명령·scheduler·상태·비용·복구 조율
  internal/workflow/         Go workflow 정의·계획 해석
  internal/api/              5개 출입구의 공통 요청/응답 서비스
  internal/skillset/         파싱·선택·스냅샷 조합
  internal/contextassembly/ 공통 지시문·입력 manifest 조립 (I04)
  internal/mcp/              공식 MCP SDK 어댑터
  internal/protocol/         HTTP/이벤트 어댑터
  internal/adapters/sqlite/  상태 저장
  internal/adapters/process/ 공유 OS subprocess·signal·로그 primitive
  internal/adapters/localexec/ AI CLI 입력/출력 변환·실행 어댑터
  internal/adapters/checks/  기계 검사 명령·결과 어댑터
  internal/adapters/workspace/ 관리 경로·Git 작업공간
  internal/adapters/evidencefs/ 증거 파일
  internal/adapters/git/     동기화·PR 제공자
  internal/channels/        P5 채팅 어댑터
  internal/evolution/       P4 사례·개정 제안
```

경로는 생성 예정이며 빈 패키지를 모두 먼저 만들지 않는다. `domain`은 어댑터를 몰라야 하고, `kernel`은 `ports`에 의존한다. MCP SDK는 `internal/mcp`에만, SQL은 sqlite에만, subprocess 생성은 공유 process 경계에만 둔다. Git·checker·AI CLI는 그 primitive를 사용하되 큐/완료 권한을 갖지 않는다. 최상위 조립 코드가 구현을 연결한다. `workflow`와 AI 계획기는 DB나 실행기를 직접 호출하지 않는다.

## 6. 첫 버전에서 고정할 불변 조건

| ID | 조건 | 소유 문서 |
|---|---|---|
| INV-01 | 사용자 목표의 Run ID와 누적 비용은 재시도·전환으로 바뀌지 않는다 | I00, I02 |
| INV-02 | 상태 변경은 커널의 권한·revision·현재 실행권 조건을 통과한다 | I00~I02 |
| INV-03 | 정상 경로에서 한 Workspace에 변경성 실행을 겹치지 않는다 | I01~I03 |
| INV-04 | 종료 미확인·필수 정리 실패 공간은 재사용하지 않는다 | I03 |
| INV-05 | 증거 없는 PASS, 빈 평가, stale 후보로 완료하지 않는다 | I05 |
| INV-06 | worker의 완료·승인 주장은 커널 판정을 대체하지 못한다 | I02, I04, I05 |
| INV-07 | 취소 확정 뒤 늦은 결과는 완료·새 업무 실행/push/merge를 만들지 못한다. 소유 자원 정리는 가능하다 | I02, I03, I07 |
| INV-08 | 작업 브랜치 Sync와 보호 브랜치 인수는 다른 결과다 | I07 |
| INV-09 | 지원하지 않는 검사·workflow·어댑터는 명시 오류/대기다 | I04, I06 |
| INV-10 | 스킬 교정은 skills/만, 판정기 개정은 별도 계약·승인으로 한다 | I09 |
| INV-11 | terminal과 후처리 의도를 원자 기록한다. 보존/소유 확인 없는 폐기와 잔여물이 있는 정리 완료 표시는 금지한다 | I01/I03/I13 |

호스트 직접 변조·모든 네트워크 효과·서브에이전트 내부 호출의 완전 관측은 이 조건에 포함하지 않는다. 후속 통제를 도입해도 정상 실행 계약을 우회하지 않는다.

## 7. 진행 수준과 완료 게이트

| 게이트 | 보여 줄 결과 | 아직 주장하지 않는 것 |
|---|---|---|
| G0 계약 준비 | I00의 상태·명령·공통 스키마를 리뷰 가능 | 실행 가능 |
| G1 커널 준비 | fake로 중복 실행·취소·증거 장애 반례 통과 | 실제 CLI/OS 종료 보장 |
| G2 로컬 경량 운영 | 실제 첫 어댑터로 inquiry·문서·코드 quick-change | 보호 브랜치 인수 |
| G2-R 원격 인수 | 정확한 SHA Sync, 실제 서버 규칙·신뢰 검사 연결 | 모든 원격 브랜치 검증·배포 |
| G3 개발 운영 | Slice·checkpoint·full·A/B와 국소 복구 | 자동 스킬 개선 |
| G4 개선 운영 | 관련 사례와 승인으로 스킬/하네스 발행·적용 | 자율 무승인 기준 완화 |
| G5 제품 운영 | 채팅 요청·결정·취소·최종 결과 연결 | 일반 외부 Operation·다중 레포 집계 |

P1의 접수→claim/취소→증거/Fan-in은 작은 순서로 구현하고 테이블은 I01의 물리 도입 Slice에 맞춰 만든다. 일부 중간 성과를 G1 전체 완료로 부르지 않는다.

각 게이트는 구현 결과·테스트 증거·지원 한계를 제출해야 한다. 문서의 각 게이트는 설계 계약이다. 현재 구현/미구현 범위와 실제 검증 근거는 [구현 진행 기록](../HARNESS_IMPLEMENTATION_PROGRESS.md)을 따른다. R1–R6의 현재 지원 범위·제한·검증 결과는 [구현 결과 보고서](../HARNESS_R1_R6_COMPLETION_REPORT.md)를 함께 읽는다. 일부 CLI나 내부 시나리오의 성공으로 전체 게이트를 완료 처리하지 않는다.

## 8. 다른 AI에게 넘기는 작업 방법

한 작업은 문서의 `구현 Slice` 하나 또는 서로 의존하는 작은 묶음으로 잡는다. 작업 지시에는 단위 ID, Slice ID, 선행 게이트, 수정 허용 경로, 인수 기준, 보류 기능을 포함한다. 모든 단위를 한 번에 만들거나 설계에 없는 성공 fallback을 만들지 않는다.

리뷰 결과는 `단위/Slice — 깨지는 계약 — 재현 시나리오 — 최소 수정 — 영향 문서` 형태로 남긴다. 타입 변경은 I00, 스키마 변경은 I01, 외부 응답 변경은 I04를 먼저 조정한다. 같은 개념의 다른 이름을 각 문서에서 만들지 않는다.

패키지·메서드 명칭은 구현 중 다듬을 수 있지만 INV 조건, 완료 의미, 승인 경계 변경은 명시적으로 설계에 반영해야 한다. 확정된 V2.4 선택을 임의로 V1 동작으로 되돌리지 않는다.

## 9. 남은 선택과 기본값

| 선택 | 이번 상세안의 기본값 | 확정 시점 |
|---|---|---|
| 변경성 동시성 | 1, 독립 A/B는 같은 평가 batch에서 병렬 | I02 |
| Workspace | 변경은 Run worktree, 조회는 stable OID·재사용 stable_view. 질문 전 commit 불필요, 풀 비필수 | I00/I01 계약, I03 제공자 |
| 후보/복구 | committed HEAD, 자동 복구는 영향 범위를 새 commit으로 적용 | I03/I05/I08 |
| 세션/컨텍스트 | fresh + 구조화된 요약, 조립/실효 입력 버전 기록 | I04/I06 |
| 결정/quota | 같은 Run에서 종료·보존 후 대기, 유한 재개 조건 | I02/I06 |
| 첫 CLI·모델 | 설정으로 지정. 현재 설치·인증·사용량·종료 확인 후 하나 선택 | I06 |
| SQLite driver | database/sql + modernc.org/sqlite를 1차 대상으로 호환 버전·WAL/FULL 검증 후 고정 | I01-S1 / I12 |
| Go/OS | 기존 go 1.26.3 유지, darwin/arm64 우선. Linux fixture 통과 후 지원 | I12 / I03 |
| 보호 브랜치·검사 제공자 | 프로젝트 설정. 연결 전 baseline 모드는 off/manual | I07 |
| 재시도 | transient 기본 1회, 상위 Run 한도 우선 | I02 |
| 시간·토큰·금액 값 | 프로젝트의 유한한 설정이 필수. 누락을 무제한으로 해석하지 않음 | I06 |
| 일반 외부 쓰기·컨테이너·분산 큐 | 비활성·보류 | 실제 요구 시 별도 설계 |

이 선택들이 첫 계약 문서 작성을 막지는 않는다. 실제 실행을 여는 단위에서는 선택값과 검증 결과를 남겨야 한다. 문서 작성은 실행·커밋·push·PR·운영 전환의 승인으로 해석하지 않는다.


## 10. Go 구현 명세를 찾는 위치

공통 코드 조립은 [I12](12-go-foundation.md)가 소유한다. 다음 각 문서의 **Go 구현 명세**는 정책을 실제 Go 코드·SQL·fixture로 옮길 담당 경계를 정한다. 예시는 부분 골격이며 구현/테스트 완료 표시가 아니다.

| 구현할 것 | 직접 읽을 명세 |
|---|---|
| named ID·누락 값·canonical hash·오류 타입 | [I00](00-contracts.md#go-구현-명세) |
| connection/PRAGMA·migration·StateTx·CAS SQL | [I01](01-storage.md#go-구현-명세) |
| Service 주입·submit/claim·wake·goroutine 경계 | [I02](02-kernel.md#go-구현-명세) |
| 공유 process·Start/Wait/Stop·로그 cap·재시작 | [I03](03-execution-lifecycle.md#go-구현-명세) |
| YAML/catalog·ContextAssembler·HTTP/CLI/MCP | [I04](04-skills-and-interfaces.md#go-구현-명세) |
| Git 후보 캡처·보고 parser·Fan-in·evidence 확정 | [I05](05-verification.md#go-구현-명세) |
| Go workflow registry·provider 하나·첫 수직 통합 | [I06](06-quick-workflows.md#go-구현-명세) |
| Git argv·provider HTTP·Sync/PR unknown 재조회 | [I07](07-git-integration.md#go-구현-명세) |
| Blueprint·stable 순서·복구 effect | [I08](08-development-workflow.md#go-구현-명세) |
| Finding/Case·Replay·발행 경계 | [I09](09-evolution.md#go-구현-명세) |
| 채널 inbox/delivery·cursor·SSE | [I10](10-channels-and-operations.md#go-구현-명세); 공통 접수/제어 §8~9, 제한된 이벤트 조회/구독 §10 |
| 패키지별 fixture·첫 main smoke·실제 guardrail 교정 | [I11](11-validation-and-rollout.md#go-구현-명세) |
