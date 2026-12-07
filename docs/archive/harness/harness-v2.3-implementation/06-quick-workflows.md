> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

# I06 — 경량 workflow와 첫 수직 통합

[오버뷰](README.md) · P2 · 선행 [I02](02-kernel.md)~[I05](05-verification.md) · 원격 확장 [I07](07-git-integration.md)

## 1. 목표

실제 CLI/MCP 요청 하나가 접수·계획·실행·검증·완료 또는 실패까지 가는 첫 제품 경로다. inquiry, 비규범 문서 quick-change, 코드 quick-change만 연다. dev-feature·개선 workflow는 아직 활성화하지 않는다.

예정 파일: `internal/workflow/{inquiry,quick_document,quick_code}.go`, `cmd/rd-harness/`, runtime smoke. 커널 상태 머신을 workflow마다 복제하지 않는다.

## 2. Workflow 정의 형태

```text
WorkflowDefinition:
  id, version, eligibility, required_controls
  step_templates, gate_specs, completion_predicate
  default_grade, retry_profile
```

Go 구조체로 정의한다. 외부 DSL·조건식 interpreter는 만들지 않는다. workflow는 다음 Step·필요 gate를 제안하고 실제 준비/claim은 커널이 한다.

## 3. 세 경로

| 경로 | Step | 검증·결과 |
|---|---|---|
| inquiry | 분류/사실 확인(필요 시) → 답변 Attempt | 답변 artifact·출처·비용·오류 기록. 쓰기 gate/A/B 없음 |
| quick-document | 짧은 계약 → 구현 → 기계 검사 → 경량 검토 | 비규범 문서 기준 통과, validated goal |
| quick-code | 짧은 계약 → 구현 → 기계 검사 → 독립 A/B | 완전한 Fan-in 이후 validated goal |

단순 catalog/reference tool call은 inquiry Run이 아니다. 사용자 목표인 분석·설명은 Run으로 관리한다. 조회로 접수했는데 쓰기가 필요해지면 같은 Run에서 재분류·필요 승인 후 진행한다.

quick-code eligibility: 요구사항 명확, 한 Slice, 사전 선언 범위, 위험 하한 비해당. 파일 수/줄 수만으로 낮은 위험도를 정하지 않는다. 문서 확장자의 정책·스킬·설계 결정은 quick-document에서 제외한다.

분류·계약 확인은 규칙으로 가능하면 AI를 호출하지 않는다. 모호한 요청의 짧은 planning Attempt는 별도 예산을 소비한다. ‘작은 작업’에 항상 분류·설계·검토 서브에이전트를 세트로 띄우지 않는다.

## 4. 실행 계약 생성

짧은 계약에는 목표, 인수 조건, 대상 범위, 하지 않는 일, 검증 명령, 필요한 스킬, 위험 판단, 예상 비용/한도가 있다. 강한 모델이나 더 큰 effort를 선택한 이유를 남긴다.

첫 모델/CLI는 운영 환경에서 하나를 선택한다. 설정에는 executable 경로, 지원 model/effort, 출력 형식, 시간 제한, usage 범위, 종료 관측 범위, 인증 공급 방식을 기록한다. 지원하지 않는 필드는 silently drop하지 않는다. 금액/usage unknown은 정상 표현이다.

V2.3의 서브에이전트·도구 자율성을 유지한다. CLI 내부의 위임을 차단하는 기능을 첫 버전 요구로 추가하지 않는다. 대신 전체 시간과 실제 관측 가능한 사용량을 기록한다.

## 5. 최소 런타임 설정

```yaml
runtime:
  state_dir: "~/.dev-automation/v2"
  mutable_concurrency: 1
adapter:
  name: "configured-cli"
  executable: "/configured/path"
  model: "configured-model"
budgets:
  attempt_timeout_seconds: 600  # 예시값; 프로젝트 운영 시 확정
  transient_retries: 1
git:
  baseline_mode: "off"         # I07 활성화 전
```

이는 새 설정 스키마의 예시다. `rd-project.yaml` 기존 profile/commands는 해석 어댑터로 읽되, CLI executable·시크릿·runtime 경로를 프로젝트 후보 코드에서 자동 덮어쓰지 않는다. 예시 timeout은 보장값이나 전 프로젝트 고정값이 아니다. 실제 limit와 필수 gate 예비분이 없으면 시작하지 않는다.

## 6. 미지원·실패·완료

- 위험 확대나 여러 Slice가 필요하면 같은 Run에 전환 사유를 남긴다. dev-feature가 미구현이면 `Waiting(unsupported_workflow)`다.
- worker가 필수 검사를 실패하면 한도 내 원인 기반 교정 또는 대기/실패다. 실패를 document workflow로 재분류해 A/B를 없애지 않는다.
- 목표가 validated면 final Verdict·cleanup 완료 후 Done. synced/pr_ready/merged 요청은 I07이 준비되기 전 capability 부족으로 대기한다. 임의로 목표를 낮추지 않는다.
- 취소·시간 초과도 같은 lifecycle을 사용한다. ‘경량’이라는 이유로 정리·증거·권한 검사를 생략하지 않는다.
- code A/B는 여기서 반드시 존재한다. P3 개발 workflow까지 미루고 P2 코드를 단일 자기 평가로 성공시키지 않는다.

## 7. 첫 smoke와 관찰값

임시 Git 저장소와 별도 runtime에서 다음을 실행한다.

1. 작은 설명 요청 → answer artifact와 같은 run_id 조회.
2. 일반 문서 fixture 수정 → 관련 검사·경량 평가·validated.
3. 단순 코드 fixture 수정 → 기계 검사·독립 A/B·validated.
4. 검사 실패·누락 평가·증거 실패 → 성공하지 않음.
5. 취소와 프로세스 잔존 → 종료/정리 후 terminal 또는 명확한 대기.
6. 보호 경로/외부 쓰기 요청 → 미지원 또는 더 강한 workflow 대기.

비용 기록은 worker·planning·A/B·검사·repair를 구분한다. 매 호출의 전체 프롬프트를 반복 저장하는 대신 hash와 필요한 audit 자료를 사용하며 시크릿을 제외한다. 사용자가 보게 될 결과에는 goal 충족 수준, 검증 범위, 남은 대기 이유가 포함된다.

## 8. 구현 Slice와 완료

| Slice | 구현 | 인수 |
|---|---|---|
| I06-S1 | registry·eligibility·ExecutionPlan | quick 유형과 위험 하한, step effort가 일관됨 |
| I06-S2 | inquiry·document 경로 | 실제 접수부터 answer/validated, 과도한 agent fanout 없음 |
| I06-S3 | code 경로·A/B 연결 | required gate 유지, 독립 평가와 final Fan-in |
| I06-S4 | CLI 실제 어댑터 smoke | 종료·usage 범위를 확인, unsupported를 성공시키지 않음 |

G2 완료는 실제 첫 어댑터 기준이다. 나머지 모델을 동시에 지원하거나 운영 원격에 push해야 G2가 되는 것은 아니다. 원격 인수는 별도 G2-R이다.
