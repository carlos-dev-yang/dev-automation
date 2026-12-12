# I11 — 검증·단계 게이트·운영 전환

[오버뷰](README.md) · 전 단계 공통 · 기준 [V2.4 §17](../HARNESS_V2_4_DESIGN.md)

## 1. 사용 방법

초기 개발 목적을 연결된 사용자 여정으로 검증하는 [전체 워크플로우 TC](../harness-workflow-acceptance/README.md)를 함께 사용한다. T01~T25는 기술 반례의 원본이며 TC-01~10은 그 반례를 실제 요청/결과/실패/정리 흐름으로 묶는다. 기존 함수 존재와 전체 여정 PASS를 구분한다.

이 문서는 마지막에만 읽는 테스트 목록이 아니다. 각 단위의 Slice를 만들 때 해당 인수 사례를 먼저 골라 정상/실패 경로를 함께 구현한다. 문서 작성·컴파일·기존 테스트 통과만으로 실제 제공 기능을 완료했다고 보고하지 않는다.

검증 수준을 구분한다.

| 수준 | 확인 대상 | 확인하지 못하는 것 |
|---|---|---|
| 순수 타입·정책 | 전이·goal·schema·예산 규칙 | 실제 DB·OS·remote 동작 |
| 실제 SQLite + fake ports | 경쟁 claim·중간 장애·기록 원자성 | 실제 CLI 종료·네트워크 효과 |
| 임시 프로세스·Git·파일시스템 | 자식 종료·dirty 변경·Sync·cleanup | 실제 provider/서버 보호 |
| 첫 CLI smoke | 설치 버전·출력·usage·종료 관측 범위 | 모든 모델·모든 CLI 지원 |
| 테스트 remote 인수 | 보호 규칙·신뢰 검사·PR·인수 경합 | 운영 환경 자동 적용 |
| 운영 시범 | 실제 프로젝트·사용자 채널·전환 | 모든 미래 위험의 제거 |

## 2. V2.4 T01~T25 추적표

| ID | 주 담당 | 필수 반례 | 검증 수준 |
|---|---|---|---|
| T01 | I01/I02/I04 | 동시 동일 입력, 동일 키 다른 payload, 본문·첨부 손실 | SQLite/API |
| T02 | I01/I02/I03 | 두 claim·두 daemon·assist 동일 공간 | SQLite/프로세스 |
| T03 | I02/I03 | claim/spawn crash, verifying 진입 후 검사 발급 전·검사 완료 후 A/B 발급 전 crash, 마무리 ready 복구 | fake + 실제 fixture |
| T04 | I02/I03/I04 | submit 응답 대기·worker 종료 상호 대기 | API/프로세스 |
| T05 | I02/I03 | 준비 실패, 실행·검증 중 취소, timeout | fake/프로세스 |
| T06 | I03 | child 생존, PID 식별 불명, 늦은 제출 | 프로세스 |
| T07 | I03 | 필수 cleanup 실패, 비필수 tmp 실패, 사용자 파일 보존 | 파일시스템 |
| T08 | I05 | 검사 중 tracked/new 파일 변경, HEAD 같지만 dirty, mutating gate 등록 거부·검사 ERROR/품질 FAIL 구분 | 임시 Git |
| T09 | I05/I06 | B 누락·CRITICAL·schema 오류·입력 잘림·A/B 경합, artifact 대상 판정·다른 hash/kind 거부, gate 단독 발급 | fake evaluator |
| T10 | I01/I05 | 파일 성공 DB 실패, evidence 소실·변조 | SQLite/파일시스템 |
| T11 | I08 | 같은 파일의 보존 Slice/통합 base, 선택 revert 충돌·불명 구간의 recovery 전환, 복구 중 crash | Git/SQLite |
| T12 | I07 | push 반영 뒤 응답 유실, 다른 원격 tip | 임시 bare remote |
| T13 | I07 | 직접 보호 branch push, required check 누락 | 실제 테스트 remote |
| T14 | I07 | PASS 후 새 head, base 전진, merge 방식별 결과, Run/PR/결과 OID의 관측 이력 | provider integration |
| T15 | I04/I05/I07 | worker의 PASS 주장·정책 변경·임의 check 출처 | API/remote |
| T16 | I03/I07 | push/merge in-flight 취소·응답 유실 | fake + 테스트 remote |
| T17 | I02/I06/I09 | usage unknown, child 중복 집계, 재분류 budget reset, quota 유한 대기 | policy/usage fixture |
| T18 | I04/I06 | assist 관리 공간, 미지원 workflow·검사·kernel 없음 | API/E2E |
| T19 | I00/I02/I04/I06 | dirty 질문 즉시 receipt·마무리 미호출·worktree 보존, lifecycle blocker 중 답변 저장·실행 금지, 같은 Run 재개 | fake + API/CLI |
| T20 | I03/I05/I06 | dirty/no-op/암묵적 제출·필수 보고 누락, 자동 마무리 1회·대기 분기·재시작 횟수 보존 | 임시 Git/프로세스 |
| T21 | I01/I04/I05/I06 | 미승인 checkout 공급 금지, trust 활성화 CAS·기존 Run snapshot 유지·승인 실패, 템플릿/실효값 | snapshot/설정 fixture |
| T22 | I01/I03/I06/I07 | worktree 분리·dirty 보존, stable 조회 중 ref 전진에도 cwd 고정·조회 공간 재사용·변조 차단, bootstrap 실패 | SQLite/임시 공간 |
| T23 | I01/I02/I13 | terminal 기록/트리거 중간 crash, 중복 완료/merge event, 정리 실패·유한 retry·Run 결과 유지 | SQLite/fake |
| T24 | I03/I07/I13 | merge 후 worktree/branch 실제 부재, Git bundle 복원, squash/rebase, 새 tip·dirty·경로 재사용·다른 참조 보호 | Git/파일시스템/SQLite |
| T25 | I03/I13/컨테이너 provider | 전용/공유 자원 구분, 생성 중 crash, 엔진 불명, 삭제 성공 기록 실패; 도입 전 비활성 | fake; 도입 시 실제 테스트 엔진 |

각 test fixture에는 expected state, 허용/거부한 effect, 남은 resource, budget 변화, evidence 상태를 확인한다. ‘오류가 반환됨’만 확인하고 중복 프로세스·누수·부분 상태를 놓치지 않는다.

## 3. 단계별 완료 게이트

### G0 — 계약

I00 타입·명령·revision·권한·goal 정의가 있고 I01 스키마와 모순이 없다. work/plan/gate, commit/artifact 대상, 검증 round/행동 유일성, 마무리 전이, dirty 질문 보존, stable_view/run_worktree 계약과 terminal/후처리의 원자 등록·자원 정리 단계·조회 상태를 고정한다. 범위 변경이나 ADR 변경은 항목별로 기록한다. 구체 driver/model 같은 선택은 구현 단위 시작 시 확정하며 unknown 값을 지원했다고 표시하지 않는다.

### G1 — 커널

I01~I03과 I05 fake 경로가 T01~T10/T17/T18 및 T19~T22의 제어 계약 반례를 통과한다. T23의 terminal/후처리 원자성·중복·부분 재개도 fake로 확인한다. 실제 OS/CLI 반례는 다음 게이트에서 확인한다. 중간 장애와 취소가 Workspace 실행권·비용·증거를 잃지 않는다. fake evaluator로 A/B Fan-in도 확인한다. 내부 구현은 접수→claim/취소→증거/Fan-in으로 나눌 수 있으나 일부 완료를 G1 전체 통과로 표시하지 않는다. 테이블은 I01의 물리 도입 Slice에서 만들며 Gate 요구에 쓰는 상태를 생략하지 않는다.

### G2 — 로컬 경량

I04~I06으로 inquiry·문서·코드 요청이 실제 첫 CLI에서 끝까지 수행된다. code A/B가 이미 연결되어 있다. usage/effort/종료 지원 범위와 T19~T22의 실제 입력/공간/제출/결정 경로를 기록한다. 실제 스킬 공급 전 신뢰 출처 활성화와 stable 조회 OID/cwd 계약을 검증한다. 미지원 adapter나 workflow는 명시 오류다.

P2에는 I13의 임시 자원/worktree 정리를 실제 Git·파일시스템으로 검증하고, I07 머지 지원과 함께 T24의 branch 폐기·결과 복원·잔여물 부재를 확인한다. T25 실제 엔진 테스트는 컨테이너 도입 시 필수이며 현재는 Docker 지원을 주장하지 않는다.

local stable 반영 capability는 I07의 임시 Git fixture에서 별도로 검증한다. 두 요청의 expected-old 경쟁, non-fast-forward, 사용자 checkout 거부, ref 반영 후 DB 기록 전 crash, 조회 중 view 비변경을 확인한다. 이 capability나 서버 인수 없이 `validated`를 stable 반영 완료로 보고하지 않는다.

### G2-R — 원격 인수

I07의 Sync는 임시 bare remote에서, 보호 브랜치 인수는 승인된 테스트 저장소에서 검증한다. PR 경유만이 아니라 필수 검사·신뢰 출처·후보 일치·bypass 정책을 확인한다. 실제 서버 검증 전에는 baseline_mode를 enforced로 설정하지 않는다.

### G3/G4/G5

G3는 여러 Slice의 국소 실패와 복구 후 최종 통합 검증을 재현한다. G4는 실제 Finding→원인→관련 사례→승인 발행→적용 Run 연결을 보여 준다. G5는 채팅에서 요청·결정·취소·결과 전달을 끝까지 확인한다. 모든 결과에는 사용한 버전·검사 범위·남은 제한을 남긴다.

## 4. 저장소 검사와 smoke

현재 명령은 [harness 기반 안내](../../harness/README.md)를 따른다. 새 소스가 생기면 다음 검사를 필요한 범위에서 수행한다.

```bash
# 변경한 기능의 지정 여정만 실행하는 예시
bash scripts/verify-go.sh checkpoint ./internal/app '^TestDaemonDevelopsRepairsAndIntegratesTwoSlicesThroughHTTP$' race
# 전체 구현 완료 후 개발 full 또는 목적/환경을 명시한 독립 검증에서만
bash scripts/verify-go.sh full
```

full은 현재 `scripts/smoke-harness.sh`의 실제 CLI guide/read preview 검사를 호출한다. daemon의 관리 실행 여정은 별도 app 테스트가 담당한다. 임시 repo/runtime을 사용하고 종료 trap으로 소유 프로세스만 정리한다. 모델 없는 deterministic smoke를 기본으로 두고 유료 provider smoke는 별도 명시 실행으로 구분한다.

기존 lint·depguard·MCP SDK 격리·main 직접 push 차단을 유지한다. 새 패키지 경계에 맞게 규칙과 반례를 함께 추가한다. 테스트 실패를 우회하려고 hooks나 required checks를 끄지 않는다.

`SCAFFOLD ONLY`는 기반 검사 결과이며 제품 검증이 아니다. 빈 Go 모듈의 build/test 성공과 같은 의미로 보고하지 않는다. 스킬을 실제 수정하면 해당 작성 규범과 `bash scripts/validate-skills.sh`를 반드시 적용한다. Go 검증기 전환은 실제 23개 스킬 출력 동등성과 핵심 실패 시나리오로 확인했다. AGENTS.md 4항·D-15/D-17·스크립트/훅·rd-project.yaml의 필수 명령도 함께 갱신했다.

## Go 구현 명세

### 패키지별 테스트 형태

| 패키지 | fixture/방식 | 반드시 관찰할 것 |
|---|---|---|
| domain/workflow | table-driven 순수 테스트 | 상태/입력별 허용 effect, 누락 값, stable 계획 |
| sqlite | t.TempDir DB·두 Store/connection·barrier | 한 claim·멱등/다른 payload·부분 rollback·migration checksum |
| kernel | 실제 SQLite + fake clock/executor + channel barrier | claim/spawn 틈·late result·결정/cancel·마무리 1회 |
| process/localexec/checks | Go helper subprocess·임시 파일 | 자식/pipe/TERM 무시·truncation·Wait 1회·join |
| skillset/contextassembly | YAML/JSON golden·MapFS + 실제 symlink fixture | 선택/필수내용/hash/경로 경계 |
| evidencefs/verification | 실제 파일 + 실패 주입 store/evaluator | 파일/DB 틈·소실·A/B 독립 수집 |
| api/protocol/mcp | 동일 Service fixture·httptest·SDK transport | 인증·body 크기·receipt·오류 매핑 |
| git/integration | 임시 bare remote + provider mock | exact OID·unknown 조회·Run/PR/결과 연결 |

fuzz는 JSON/policy/경로/manifest parser의 bounded 입력에만 적용한다. 임의 subprocess·네트워크 요청을 fuzz하지 않는다. 단순 구현 함수의 값을 그대로 기대값으로 복사하지 않고 I00/T01~T22의 금지 상태와 남은 자원을 검사한다.

### 현재 smoke와 연결 여정의 구분

`scripts/smoke-harness.sh`는 빌드한 실제 바이너리의 guide/read preview 경계를 확인한다. serve 시작→요청/receipt→실행→검증/취소→정리는 app의 실제 daemon/provider fixture 시나리오에서 확인한다. 두 근거를 구분하며 preview smoke를 전체 workflow 통과로 보고하지 않는다. 임시 runtime/repo, 유한 대기, 생성한 PID/경로만 정리하는 규칙을 사용하고 운영 기본 state-dir이나 유료 모델을 자동 호출하지 않는다. 테스트 provider와 배포 설정을 분리한다.

현재 개발 작업은 변경 시나리오를 `bash scripts/verify-go.sh checkpoint <package> <test-regexp>`로 지정한다. 작은 커밋과 기능 checkpoint를 분리하고 개발 중 전체 검사를 하지 않는다. 전체 구현 종료 후 개발 full 1회와 이후 독립 검증자의 요구/운영 시나리오 검증을 구분한다. 독립 full은 목적/환경을 명시해 필요할 때 수행하고 교정은 국소 확인을 기본으로 한다. 리뷰 3회·동일 교정 실패 3회와 추가 full 한도는 [리뷰 스킬](../../skills/eval-checkpoint-review/SKILL.md)을 따른다. 단위/회귀/E2E의 작성·생략·명세 변경은 [테스트 스킬](../../skills/test-spec-driven/SKILL.md)이 기준이다. pre-push는 기본으로 보호 ref만 확인하며 명시 독립 검증만 full을 호출한다. fast는 실제 lint/test, full은 race/build·탐색된 fuzz·실행 package smoke를 수행한다. 처음 domain만 생겼을 때와 main이 생긴 뒤의 요구를 구분한다. 첫 process 경계에 I12의 forbidigo/depguard 교정도 포함하고, 새 경계 밖 exec 호출 반례가 실제 거절되는지 확인한다.

테스트 시간·리소스 제한은 CI/OS에 맞게 유한하게 설정한다. Linux 지원은 Linux fixture 수행 결과로, 실제 provider는 제한된 live smoke로, 보호 브랜치는 서버 인수 기록으로만 완료 처리한다. 이 문서 작성 자체는 그 테스트를 실행한 근거가 아니다.

## 5. 구현 완료 보고 형식

```text
단위/Slice:
변경한 계약·파일:
달성한 게이트:
인수 사례/실행 명령/증거 위치:
미지원·실측하지 않은 것:
남은 자원/운영 영향:
다음 단위와 필요한 입력:
```

테스트를 실행하지 않았다면 이유와 미검증 상태를 남긴다. 설계 문서의 현재 상태를 자동으로 완료로 바꾸지 않는다. 운영 DB·시크릿·증거를 Git에 커밋하지 않는다.

## 6. 운영 전환은 별도 작업

1. 현재 운영 바이너리·DB·프로세스·진행 Run을 목록화한다. 소스 삭제가 데몬 중지를 의미하지 않는다.
2. 기존 실행의 종료/정리 여부를 확인하고 새 writer가 같은 작업 공간에서 겹치지 않게 한다.
3. 새 runtime 경로·DB schema·config를 준비하고 테스트/시범 프로젝트로 검증한다. 구 DB를 새 schema로 자동 open하지 않는다.
4. 이관할 자료는 완료 기록·프로젝트·명시적 결정 등으로 구분한다. 진행 중 V1 상태를 새 Step 상태로 추정 재개하지 않는다.
5. 새 바이너리·설정·baseline_mode·어댑터 버전과 운영 시작 시점을 기록한다.
6. 문제가 생기면 새 실행을 멈추고 확인·정리한 뒤 복귀한다. DB downgrade를 자동 수행하지 않는다. 기존 바이너리로 돌아가도 신규 코드 결과의 Git 복구는 별도 판단이다.

DB 백업은 evidence와 참조 일관성을 확인한다. 복원 후 pending effects·살아 있는 프로세스·remote 결과를 reconcile하기 전 dispatcher를 열지 않는다. 복원은 이미 일어난 push/merge를 취소하지 않는다.

## 7. 문서 검증과 변경 규칙

문서 수정 시 상대 링크, 문서 간 타입·enum·단계 명칭, T-ID의 담당 단위, 코드 fence를 검사한다. README의 단위 목차와 의존도는 새 문서를 추가할 때 함께 갱신한다.

공통 개념의 원본은 I00, 물리 스키마는 I01, 외부 DTO는 I04, 인수 추적표는 이 문서다. 서로 다른 파일에 같은 규칙을 복제해 독립 수정하지 않는다. 기존 계약의 변경은 [구현 계획](../HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따르고 근거와 영향 범위를 명시한다.
