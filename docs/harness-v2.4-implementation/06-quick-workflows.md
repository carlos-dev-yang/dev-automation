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

| 경로 | 논리 Step과 내부 진행 | 검증·결과 |
|---|---|---|
| inquiry | 선택 plan → 답변 work(읽기 역할) | 답변 artifact·출처·비용·오류 기록. 쓰기 gate/A/B 없음 |
| quick-document | 선택 plan → work(구현 → 내부 검사/경량 검토) | 비규범 문서 기준 통과, validated goal |
| quick-code | 선택 plan → work(구현 → 내부 검사/A/B) | 완전한 Fan-in 이후 validated goal |

단순 catalog/reference tool call은 inquiry Run이 아니다. 사용자 목표인 분석·설명은 Run으로 관리한다. 조회로 접수했는데 쓰기가 필요해지면 같은 Run에서 재분류·필요 승인 후 진행한다.

quick-code eligibility: 요구사항 명확, 한 Slice, 사전 선언 범위, 위험 하한 비해당. 파일 수/줄 수만으로 낮은 위험도를 정하지 않는다. 문서 확장자의 정책·스킬·설계 결정은 quick-document에서 제외한다.

분류·계약 확인은 규칙으로 가능하면 AI를 호출하지 않는다. 모호한 요청의 짧은 planning Attempt는 별도 예산을 소비한다. ‘작은 작업’에 항상 분류·설계·검토 서브에이전트를 세트로 띄우지 않는다.

## 4. 실행 계약 생성

짧은 계약에는 목표, 인수 조건, 대상 범위, 하지 않는 일, 검증 명령, 필요한 스킬, 위험 판단, 예상 비용/한도가 있다. 강한 모델이나 더 큰 effort를 선택한 이유를 남긴다.

I04 ContextAssembler가 계약·bundle·schema를 조립하고 I03은 provider별 실행 입력으로 변환한다. 첫 실행부터 입력 snapshot·계약/템플릿/조립기·실효 모델/effort/session·adapter 버전을 보존한다. 기본 fresh 세션이며 교정은 구조화된 요약을 받는다.

worker 지시에는 제출 전 필요한 포맷/생성·검사와 commit을 포함한다. 질문은 그 전에 할 수 있으며 안전하지 않은 commit이나 추가 AI 마무리를 질문 조건으로 요구하지 않는다.

첫 모델/CLI는 운영 환경에서 하나를 선택한다. 설정에는 executable 경로, 지원 model/effort, 출력 형식, 시간 제한, usage 범위, 종료 관측 범위, 인증 공급 방식을 기록한다. 지원하지 않는 필드는 silently drop하지 않는다. 금액/usage unknown은 정상 표현이다.

V2.4의 서브에이전트·도구 자율성을 유지한다. CLI 내부의 위임을 차단하는 기능을 첫 버전 요구로 추가하지 않는다. 대신 전체 시간과 실제 관측 가능한 사용량을 기록한다.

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

workspace는 변경용 run_worktree와 프로젝트별 재사용 stable_view로 나누고 stable_ref·등록 경로, bootstrap 명령/기한/입력 버전, 허용 캐시, 보존 정책도 프로젝트별로 정한다. 풀/자동 GC는 요구하지 않는다. session_policy는 fresh, quota는 유한 재확인 또는 사용자 재개로 시작한다.

이는 새 설정 스키마의 예시다. `rd-project.yaml` 기존 profile/commands는 해석 어댑터로 읽되, CLI executable·시크릿·runtime 경로를 프로젝트 후보 코드에서 자동 덮어쓰지 않는다. 예시 timeout은 보장값이나 전 프로젝트 고정값이 아니다. 실제 limit와 필수 gate 예비분이 없으면 시작하지 않는다.

## 6. 미지원·실패·완료

- 위험 확대나 여러 Slice가 필요하면 같은 Run에 전환 사유를 남긴다. dev-feature가 미구현이면 `Waiting(unsupported_workflow)`다.
- worker가 필수 검사를 실패하면 한도 내 원인 기반 교정 또는 대기/실패다. 실패를 document workflow로 재분류해 A/B를 없애지 않는다.
- 목표가 validated면 final Verdict·cleanup 완료 후 Done. synced는 I07의 조립된 Sync capability에서 최종 검증 후 승인 대기로 진행한다. pr_ready/merged 요청은 해당 I07 capability가 준비되기 전 부족 상태로 대기한다. 임의로 목표를 낮추지 않는다.
- completed의 변경 결과는 committed HEAD를 기본으로 받는다. dirty/필수 보고 누락은 I05 §2에 따라 조건 충족 시 자동 마무리 Attempt 최대 1회, 이후 미완료면 decision 대기를 기본으로 한다. 소유/범위 불명·예산 부족·종료 불명은 각각 해당 사유로 먼저 대기하며 exit 0을 PASS로 간주하지 않는다. needs_decision은 종료·보존 뒤 같은 Run의 질문으로 연결한다.
- provider_quota는 실제 비용을 보존하고 별도 대기한다. 알 수 없는 재개 시각을 추정해 무한 polling하지 않는다.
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
7. 결정 요청→종료/보존→답변→같은 Run 재개, quota 유한 대기, dirty/no-op 결과 수집.
8. 신뢰 설정/템플릿/실효 모델 변경 기록과 관리 공간 재사용·bootstrap 실패 확인.

비용 기록은 worker·planning·A/B·검사·repair를 구분한다. 매 호출의 전체 프롬프트를 반복 저장하는 대신 hash와 필요한 audit 자료를 사용하며 시크릿을 제외한다. 사용자가 보게 될 결과에는 goal 충족 수준, 검증 범위, 남은 대기 이유가 포함된다.

## Go 구현 명세

`workflow.Registry`는 workflow ID→Go Definition의 명시적인 map으로 만든다. 등록은 app 조립 때 하고 실행 중 임의 플러그인을 로드하지 않는다. eligibility/다음 단계 계산은 domain 값만 입력받는 순수 함수다. 단계를 실행하거나 Run status를 직접 변경하지 않는다.

```go
// 각 타입의 상세 필드는 I00/I05가 소유한다.
type Definition struct {
    ID string
    Version string
    Steps []StepTemplate
    RequiredGates []GateSpec
}
type StepTemplate struct {
    Kind string
    Role string
    Mutable bool
    SessionPolicy string
}
```

계획 해석 결과에는 각 Step의 effective model/effort·snapshot·budget·required gate를 채운다. 적격성 조건이 맞지 않으면 단순 document 분기로 보내지 않고 재분류/미지원으로 남긴다. testdata에 inquiry, 비규범 문서, 한 Slice 코드, 보호 경로 코드, 불명확 요청을 두고 생성 계획·필수 gate를 비교한다.

첫 실제 provider는 하나만 구현한다. `localexec.Provider`는 Capability 조회, 실행 입력 렌더링, 종료 결과/usage 해석을 맡는다. executable 절대경로·버전·지원 model/effort/report 형식을 등록 시 확인하고 어댑터별 비밀정보 없는 parser fixture를 둔다. 배포 시 실제 설치된 CLI의 지원 범위로 선택하며 세 벤더를 동시에 구현하지 않는다.

fixture provider는 동일 바이너리 helper 또는 테스트용 실행 파일로 보고서/결정/quota를 반환한다. G1/G2의 대부분 실패 경로는 이 fixture로 실행한다. 실제 provider smoke는 사용량/기한을 제한해 별도로 수행하고 정상 transcript와 취소 결과를 기록한다. fixture 통과로 실제 provider 지원을 선언하지 않는다.

app은 I12 순서로 구성하고 quick-code가 worker→정리→후보→checks→A/B→수락의 하나의 경로를 사용하게 한다. inquiry는 같은 비용/권한 기록을 사용한다. 코드 조회는 I03의 stable_view와 고정 OID, 코드가 필요 없으면 임시 cwd를 쓰며 코드 gate/A/B를 추가하지 않는다. CLI read/run status가 완료 goal과 wait reason을 표시하는 것까지 첫 수직 통합에 포함한다.

## 8. 구현 Slice와 완료

| Slice | 구현 | 인수 |
|---|---|---|
| I06-S1 | registry·eligibility·ExecutionPlan | quick 유형과 위험 하한, step effort가 일관됨 |
| I06-S2 | inquiry·document 경로 | 실제 접수부터 answer/validated, 과도한 agent fanout 없음 |
| I06-S3 | code 경로·A/B 연결 | required gate 유지, 독립 평가와 final Fan-in |
| I06-S4 | CLI 실제 어댑터 smoke | T17/T19~T22, 종료·usage/실효값 범위를 확인, unsupported를 성공시키지 않음 |

G2 완료는 실제 첫 어댑터 기준이다. 나머지 모델을 동시에 지원하거나 운영 원격에 push해야 G2가 되는 것은 아니다. 원격 인수는 별도 G2-R이다.

### 초기 registry의 구체적 계약

초기 `workflow.Registry` 구현은 한 work Step을 가진 세 정의로 시작한다. 선택 planning Step 및 다중 Slice는 후속 정의에서 추가하며 settings 파일로 임의 실행 topology를 늘리지 않는다. inquiry는 추가 AI 평가자 0, 비규범 문서는 경량 평가자 1, 코드는 독립 평가자 2 및 required 기계 검사를 최소로 둔다. lean은 모델/effort/선택 스킬 비용을 줄이는 preset이며 이 하한을 제거하지 않는다.

계획 시 Assessment에는 intent, 요구 명확성, 한 Slice 여부, 선언 경로, 비규범 확인, 위험 신호를 기록한다. 미확정 요구/위험이 있으면 경량 경로가 적격하다고 추정하지 않는다. 이 선언은 파일 시스템 차단이나 실제 결과 범위 검사 대신이 아니므로 후속 후보 수집에서 관측된 변경 경로도 대조한다. 문서 확장자만으로 정책/스킬을 비규범으로 판단하지 않는다.

### inquiry의 완료 predicate

조회는 형식적인 코드 검사나 A/B를 붙이지 않는다. completed WorkerReport는 `artifact.format`(text/markdown)과 `artifact.content`에 완전한 답변을 제공하고 evidence_refs에 출처 참조를 남긴다. 커널은 저장된 답변 본문과 보고서가 일치하고 실행 종료/정리·소유 조건을 만족하는지 확인해 answer_artifact_ready를 기록한다. 이 기록은 코드 품질 PASS가 아니며 원래 workflow=inquiry, goal=answer인 비변경 단계에서만 허용한다. 검증 원장과 terminal/post_run trigger는 공통 경로를 유지한다.


### 첫 자동 조회 조립

초기 Router는 명시한 goal=answer를 inquiry로 처리한다. default_grade는 운영 설정(생략 시 standard)이며 실제 승인 settings의 동일 workflow/grade를 요구한다. source resolver는 등록 프로젝트 identity·stable ref를 관측하고, PlanningDriver는 준비 의도→공통 reservation→확정 source→컴파일된 Plan을 연결한다. 이미 준비한 source를 재시작/branch 전진으로 교체하지 않는다.

현재 미지원 변경 목표는 조회로 축소하지 않고 unsupported_workflow 대기를 기록한다. 이후 변경 workflow/모호한 분류를 연결할 때 이 Router capability를 확장하며 별도 queue/직접 모델 호출을 만들지 않는다. 완료 조회는 read(resource_type=result)에서 인수한 후보의 실제 증거·답변·출처를 반환한다.

초기 inquiry는 추가 Checks가 있는 설정을 지원하지 않는다. 승인 설정에 있는 검사를 제거하지 않고 실행 전에 unsupported로 대기한다. 첫 Attempt 발급 전 스킬 또는 최종 prompt의 bytes 한도 초과도 비재시도 계약 오류로 기록한다. Waiting(budget)에는 bundle_budget_exceeded code를 붙여 호출 예산 소진과 구별하며, 미실행·안전한 공유 view의 예약은 반환한다. 같은 불변 입력을 매 dispatcher 주기마다 다시 컴파일하지 않는다.

### 명시적 접수 분류와 변경 공간 준비

초기 구조화된 요청은 optional `routing: {assessment, grade, risk_reviewed}`를 원문과 함께 저장한다. Assessment는 intent/requirements_clear/single_slice/non_normative_confirmed/paths/risk_flags이며 이것은 요청자의 제안이다. runtime Router가 고정 registry의 eligibility, 기본 governance 경계(AGENTS.md/SKILL.md/skills/.github/.githooks), 등록 프로젝트별 추가 보호 경로를 적용한다. 보호 경로는 literal 상대 경로/디렉터리 경계로 비교하고 후보 결과의 승인 범위 검사는 별도로 유지한다. 임의 regex/DSL이나 worker가 설정을 덮어쓰는 통로를 만들지 않는다.

등급은 routing.grade가 있으면 승인된 동일 workflow/grade 설정을, 없으면 runtime 기본값을 사용한다. 지원 설정 부재를 더 낮은 등급으로 대체하지 않는다. 코드의 A/B·필수 검사 하한은 등급과 독립적이다. 위험 검토가 없거나 요구가 모호한 자연어 변경 요청은 아직 quick 적격으로 추정하지 않으며 유한 bootstrap planning이 조립되기 전 unsupported 대기로 남긴다.

변경은 등록 stable ref의 OID를 base로 Run branch/worktree 준비 의도에 고정한다. 준비 완료 후 동일 workspace로 Plan을 컴파일한다. 재시작·stable 전진으로 이미 고정된 base를 갱신하지 않는다. 조회의 재사용 stable view와 변경 worktree의 별도 identity/공통 reservation 계약을 유지한다. host는 실제 변경 검증 capability를 조립한 뒤 WithQuickWorkflows를 켠다.
