# TC-02 실행기 토큰 누락 원인 재측정

2026-12-10 · 사용자 추가 요청에 따른 원인 측정 · 기준 HEAD `13544a8` + 보존 중인 TC02 시험 코드

## 결론

**시험용 provider에 토큰 출력 구현이 없었던 직접 원인과, MCP 제출 후 종료가 늦게 나오는 사용량을 막을 수 있는 구조적 원인을 분리해 확인했다.** 토큰 수집 parser는 정상 형식의 사용량을 받으면 해당 수치를 그대로 저장했다.

토큰 제공이 필수라는 현재 사용자 요구에 비추면, unknown을 정상 저장했다는 사실만으로 실행기가 요구를 충족했다고 볼 수 없다. 이전 보고의 “MCP 테스트 기대값을 unknown으로 바꾸자”는 권고만으로는 부족하며, 그 안만으로 TC02를 닫는 것은 권고하지 않는다. unknown은 거짓 수치를 만들지 않는 저장 표현이고, 필수 계측 완료 판정과는 별개다.

이번 작업은 원인 측정과 보고다. 제품 실행/종료 정책·TC02 인수 assertion·기존 시험용 provider를 수정하지 않았다. 새로운 진단 테스트만 작성해 한 번 실행했다. 기존 TC02 코드 변경 전체 여정과 다른 TC/full은 재실행하지 않았다.

## 1. 실제로 측정한 것

같은 Go daemon·MCP SDK·SQLite·process manager·local executor·evidence 수집 경로에서 **한 번의 MCP 조회 Attempt**만 실행했다. 코드 작업/A-B 전체를 반복할 필요 없이, 공통 사용량 생성→stdout→종료→수집 경계만 비교했다.

시험용 provider는 유료 모델을 호출하지 않는다. 13/7은 경로 검증을 위해 주입한 **합성 값**이며 실제 추론 토큰이 아니다. 사전에 정한 세 조건은 다음과 같다.

| 조건 | 바꾼 변수 | 관찰 목적 |
|---|---|---|
| current | 현재 provider 그대로 | 원래 출력이 있는가, 정상 종료했는가 |
| before_submit | provider 실행 전에 stdout으로 유효한 usage 한 줄 주입 | 출력이 실제 존재하면 parser/저장 경로가 그대로 보존하는가 |
| after_submit_delayed | provider의 MCP 제출 반환 후 30초 지연 뒤 같은 usage 출력 예약 | 제출에 따른 종료가 후속 usage 생성 전에 일어나는가 |

before_submit은 실서비스에서 모델 실행 전에 최종 사용량을 알 수 있다는 의미가 아니다. parser/수집 경로의 양성 대조군이다. after 조건의 30초는 실험용 지연이며 제품의 대기 시간을 30초로 바꾸자는 제안이 아니다. 실제 지연 대기 전에 종료돼 30초를 소비하지 않았다.

명령:

```sh
cd /Volumes/Sub/dev/dev-automation/harness
HARNESS_USAGE_PROBE_DIR=/tmp/harness-usage-probe-20261210 \
  go test -json -count=1 ./internal/app \
  -run '^TestManagedMCPUsageEmissionBoundary$'
```

세 조건을 포함한 테스트13.88초, 각 조건1회, 교정/재실행0회. 진단 test의 PASS는 예상한 현상을 재현했다는 의미이지 토큰 필수 요건이나 TC02가 PASS라는 뜻은 아니다. 지정 app lint는 0 issues였다.

## 2. 관측 결과

| 관찰 | 현재 provider | 사용량 선출력 | 제출 후 지연 출력 |
|---|---:|---:|---:|
| stdout 크기 | **0바이트** | 72바이트 | **0바이트** |
| stderr | 빈 값 | 빈 값 | `awaiting-final-usage` |
| 종료 코드 | **0** | 0 | **-1: signal 종료** |
| timed_out / truncated | false / false | false / false | false / false |
| 입력 토큰 | unknown | **13, known** | unknown |
| 출력 토큰 | unknown | **7, known** | unknown |
| 관측 실행시간 | 356ms | 186ms | 212ms |
| receipt | mcp-worker-result | mcp-worker-result | mcp-worker-result |
| Run / cleanup | Done / complete | Done / complete | Done / complete |

실행시간은 시험 프로그램의 한 Attempt에 대한 값이다. 모델 성능/요금이나 전체 테스트 시간으로 사용하지 않는다. 세 경우 모두 원본 transcript와 DB에 저장한 usage가 일치했다.

현재 provider는 **종료0·잘림 없음·타임아웃 없음·stdout0**이었다. 따라서 이 재현에서 “출력한 토큰을 parser가 놓쳤다”거나 “종료 신호가 원래 토큰 출력을 잘랐다”는 설명은 맞지 않는다. 처음부터 출력하지 않았다.

지연 출력 조건에서는 MCP provider 반환 이후의 stderr 표식이 보존됐지만, 이어질 usage는 나오지 않았고 signal로 종료됐다. 코드상 제출 receipt→토큰 회수→stop 의도→driver Stop 경로와 함께 볼 때, **제출 이후 최종 사용량을 생성하는 provider는 강제 종료에 의해 사용량 생성 기회를 잃을 수 있음**을 실제 process 경로로 재현했다. 특정 상용 CLI에서도 언제나 같은 순서라는 뜻은 아니다.

## 3. 왜 처음부터 출력하지 않았나

`internal/mcp/testdata/worker/main.go`는 공식 SDK로 승인된 스킬을 조회하고 `rd_submit`으로 작업/평가 보고를 제출하는 시험 프로그램이다. 정상 경로는 반환 후 프로세스가 끝난다. **최상위 usage 이벤트를 stdout으로 쓰는 코드가 없다.** 오류일 때 stderr를 쓰는 코드와 MCP 보고 전송은 존재하지만 토큰 telemetry 생성 기능은 없다.

기존 HTTP 시험 provider인 `runMutationProvider`에는 `turn.completed`와 입력12/출력4를 출력하는 코드가 있다. TC02는 MCP provider를 새 코드 여정에 연결하면서 그 숫자 보존 assertion을 재사용했다. 그러나 MCP provider에 대응하는 출력 계약을 구현하지 않았다.

책임은 시험 provider를 연결·보강한 구현 작업에 있다. AI가 자연어 지침을 무시해 임의로 토큰 출력을 생략한 사건이 아니다. 이 프로그램은 모델을 호출하지 않으며, 모델에게 지침을 더 강하게 주는 것으로 누락된 출력 기능이 생기지 않는다. “CLI 보고서 파일을 쓰지 않아도 MCP receipt가 남는가”라는 이전 시험 목적을 “코드 결과와 토큰 계측까지 완결되는가”로 확대하면서 provider 계약을 함께 맞추지 않았다.

실제 provider의 정확한 토큰은 provider가 제공한 실행 통계에서 가져와야 한다. 모델의 자기 보고, 텍스트 길이 추정, 모든 실행에 고정12/4를 출력하는 방식은 실제 계측을 대신하지 못한다. 합성 값은 시험에서 생성/수집 계약의 충실도를 확인할 때만 사용한다.

## 4. 구조적으로 드러난 누락

### 4.1 결과 제출과 provider 종료가 결합돼 있다

현재 [submission.go](../../harness/internal/kernel/submission.go)는 receipt와 함께 Attempt의 권한을 회수하고 stop 의도를 저장한다. [execution_driver.go](../../harness/internal/kernel/execution_driver.go)는 실행 중인데 권한이 회수됐으면 종료·수집한다. 평가자도 [evaluation_submission.go](../../harness/internal/kernel/evaluation_submission.go)의 같은 정책을 사용한다.

MCP 결과가 접수됐다는 사실은 provider의 최종 usage가 이미 생성됐다는 증거가 아니다. 이번 지연 조건은 그 둘을 하나의 종료 시점으로 취급할 때 생기는 공백을 보여 준다. 기존 TC02 마지막 실패의 직접 원인은 무출력이었지만, 단순히 provider 마지막 줄에 usage 출력만 추가하면 이 종료 경계 때문에 여전히 불안정할 수 있다.

### 4.2 필수 사용량 제공 능력이 입장/완료 계약에 없다

현재 `ExecutorCapability`는 adapter/version/model/effort/report schema/fresh session/MCP 지원을 선언한다. `RolePolicy`와 `ProviderConfig`에도 정상 완료 시 입력·출력 토큰 total 제공을 필수로 선언·검증하는 항목이 없다.

`observeUsage`는 지원하는 단일 최상위 `turn.completed.usage`만 읽는다. 없음·중복·불완전·잘림은 unknown이다. 그 표현은 정직하지만, 원인이 “정상적인 미관측 가능 상황”인지 “필수 기능이 빠진 provider”인지 현재 결과에서 구분하지 않는다. 세 실험 모두 토큰 유무와 무관하게 Run Done이 된 것이 실제 관측이다.

따라서 현재 사용자 요구 기준으로는 다음이 빠져 있다.

- 정상 완료 경로에서 토큰을 제공할 수 있는 실행기인지 사전 확인하는 기준.
- 결과 제출 후 final usage가 생성·수집될 때까지의 유한 종료 절차.
- 필수 usage 누락을 코드 품질 실패/모델 재작업과 구분해 보고하는 원인.

기존 설계 문서는 usage unknown을 허용했다. 최신 사용자 지시는 토큰 제공이 실행기의 의무라는 점을 명확히 했다. unknown 저장은 유지하되, **unknown이면 요구를 충족한 정상 계측으로 인정한다는 결론은 유지할 수 없다.**

## 5. “연쇄 실패”의 범위

TC02의 앞선 “조회 전용 실행기”와 “평가 증거 참조 없음”은 토큰 누락 때문에 발생하지 않았다. 각각 시험 기능 누락과 평가 보고 누락이었다. 토큰 문제는 이를 보강한 뒤 마지막 사용량 assertion에서 드러났다.

현재 확인한 토큰 관련 연쇄는 다음이다.

`provider 출력 없음 → 수집기는 unknown 저장 → 공통 테스트가 known12/4 요구 → assertion FAIL → 후속 receipt/정리 확인 미도달 → TC02 전체 미완료`

실제 제품이 이 누락으로 무한 AI 재시도를 수행한 증거는 없다. 반복한 것은 개발 에이전트의 시험·진단이었다. 잘못된 원인 분류와 부족한 최초 관찰 정보로 반복 비용을 늘린 점은 작업상의 책임이다.

## 6. 권고하는 교정 순서 — 이번에는 구현하지 않음

1. **필수 정상 계측의 정의부터 고정한다.** 지원 provider의 정상 완료 Attempt는 실제 입력·출력 total과 신뢰 가능한 출처/Attempt 결합을 제공해야 한다. 취소·타임아웃·프로세스 손실에서는 얻지 못한 값을 unknown으로 보존하고 누락 사유를 표시한다. 관측 불가능한 값을 꾸며서 제공 의무를 충족시키지 않는다.
2. **provider 계약을 검사한다.** 시험 provider에는 통제된 합성 usage를 제공할 책임을, 실제 adapter에는 provider 통계를 읽을 책임을 둔다. 지원 여부/출력 형식/완료 시점을 확인할 수 없으면 검증된 실행기로 분류하지 않는다. 자연어 스킬만으로 강제하지 않는다.
3. **정상 결과 제출 후 유한 수집 기회를 제공한다.** receipt와 작업 도구 권한 회수는 유지하고 기존 실행권/자원을 보유한 채 종료 정리·usage 수집을 유한하게 기다리는 방식을 검토한다. 기존 Attempt/소유·deadline 경로를 재사용하고 새 큐/무제한 대기를 만들지 않는다. 취소·기한 초과·종료 불명은 이 대기로 우회하지 않는다. 실제 provider가 지원하는 종료/usage 시점부터 확인해야 한다.
4. **필수 계측 실패를 따로 다룬다.** 이미 만든 후보/검사/receipt는 보존한다. `usage_missing`에 해당하는 원인으로 실행기 계약 미충족을 알리고, 코드 수정이나 새 AI 호출로 토큰을 “재생성”하려 하지 않는다. 품질 결과와 계측 완료를 구분하며 필수 계측이 없는 것을 전체 인수 PASS로 만들지 않는다. 정확한 상태/API 명칭은 후속 구현 설계에서 고정한다.
5. **TC02를 원래 기준으로 확인한다.** provider가 실제로 출력한 수치와 원본 transcript·DB·사용량 조회 결과의 일치, 중복 합산 없음, 늦은 total/취소 경계만 확인한다. unknown 기대값으로 바꿔 종료하지 않는다. 나머지 통과 TC의 전체 반복도 하지 않는다.

토큰 계측이 갖춰져도 금액 계산/통화/요금 상한은 별도다. 이번 요구를 이유로 가격 추정이나 과금 엔진을 추가하는 것은 범위를 넘는다.

## 7. 자기 피드백과 스킬 제안

이전 [사용량 설명](TC02_FAILURE_AND_USAGE.md)은 unknown의 정직한 표현을 설명했지만, 필수 제공 요구와의 차이를 충분히 강조하지 못했다. 테스트 expectation 교정만 먼저 제안한 순서를 바로잡는다.

`eval-workflow-acceptance`의 “미관측은 unknown으로 검증한다”는 문구는 다음 취지로 보강할 필요가 있다.

> 미관측은 unknown으로 보존한다. 다만 필수 관측 요구가 있다면 unknown은 요구 미충족이며, producer 누락·수집 실패·종료 시점·미지원 여부를 분류한다. 기대값을 unknown으로 바꿔 인수를 통과시키지 않는다.

이는 스킬 개정 제안이다. 이번 요청은 원인 측정/리포트이므로 스킬·제품 정책·TC02 기대값을 바꾸지 않았다. 기존 중단 이력은 유지하고, 이번 명시 요청으로 추가된 **측정 범위 1회**만 실행했다. 진단 성공을 기존 TC02의 통과나 제품 교정 완료로 합산하지 않는다.

## 증거와 재현 범위

- 진단 코드: [usage_boundary_test.go](../../harness/internal/app/usage_boundary_test.go).
- 원본 결과/비밀 없는 fixture transcript: `/tmp/harness-usage-probe-20261210/measurement.jsonl`, `current.transcript.json`, `before_submit.transcript.json`, `after_submit_delayed.transcript.json`.
- current Run: `deddd579e2611baa0c03239dd7dea449`; before: `41f5277dc3f5fa17471f4d51ff548962`; delayed: `84cd67788f3ed7580b250e51ecb8d7e3`.
- 수집 parser: [localexec/usage.go](../../harness/internal/adapters/localexec/usage.go), 저장 envelope: [localexec/lifecycle.go](../../harness/internal/adapters/localexec/lifecycle.go), 기존 assertion: [mutation_test.go](../../harness/internal/app/mutation_test.go).
- 실제 상용 모델·설치 CLI의 usage 생성/과금 정확도는 이번에 호출하지 않았으므로 미검증이다. 정확히 확인한 것은 현재 시험 provider와 실제 하네스의 공통 제출/종료/수집 경계다.

원본 파일 SHA-256:

- `measurement.jsonl`: `da1055a4dfdcf742a2564587b28ea98b4885bb4c5d92e4afd114cc36f6dea766`
- `current.transcript.json`: `b6c4becf881cc246d79a8754259ae69537c77ad398a6620d74a593a9f30c64f3`
- `before_submit.transcript.json`: `3a0b2a2c61f1284ada804807c729debde43006b039b8ba14df6221e198c39f4b`
- `after_submit_delayed.transcript.json`: `d5c2bf900b775539a127a7263c4153d0ff6d221a98eb0a5e9bad7a723ed3dddf`

셀프 검토1 + 승인된 별도 읽기 전용 리뷰1 = 2/3에서 종료했다. 원본 transcript와 인과 설명이 일치하며 차단 지적은 없었다. 실제 제품 교정이나 추가 실행은 하지 않았다.
