# R1–R6 제품 구현 작업 로그

시작: 2026-12-09 · 기준 `57b6895` · 브랜치 `codex/scoped-review-test-skills`

## 적용 규칙과 완료 범위

`impl-design-driven` 3.0 / `test-spec-driven` 1.0 / `eval-checkpoint-review` 1.0을 적용한다. 메인 에이전트가 구현하고 별도 승인 리뷰 채팅은 읽기 전용이다. 작은 커밋마다 전체 검사하지 않는다. 각 기능의 요구 기반 테스트를 먼저 작성하고 지정 시나리오만 실행한다. 리뷰 합계 최대 3회, 동일 원인·목표 교정 실패 3회면 해당 경로 중단하며 다른 독립 작업은 계속한다. 최초 미구현 Red와 교정 실패는 구분한다.

| 기능 | 연결할 사용자 결과 / 핵심 인수 | 현재 리뷰 / 교정 실패 |
|---|---|---|
| R1 | 고정 Case와 baseline/candidate 조건 → 기존 Run으로 유한 실행 → 실제 증거 비교. 입력/조건 누락·예산 초과·취소를 PASS로 바꾸지 않음 | PASS · 리뷰 3/3 · 수집 교정 2/3, token fixture 2/3 |
| R2 | 비교 근거와 정확한 후보/버전에 대한 사람 승인 → immutable 발행 receipt. 미승인·다른 후보·반복 발행 차단 | PASS · 리뷰 3/3 · 구현 교정 1/3 |
| R3 | 발행 승인 → 해당 scope 활성화 → 원래 Run 새 revision 재개. 원인·누적 비용·유효 증거 보존 | PASS · 리뷰 3/3 · 기계 교정 2/3, fixture 각 1/3 |
| R4 | 자연어 → typed proposal/등급·단계 강도 → 확인/공통 접수. 분류가 권한을 생성하지 않음 | PASS · 리뷰 2/3 · 교정 실패 0/3 |
| R5 | 계획 gate 실패 → 유한 새 계획 revision 또는 대기. 같은 Run/비용/실패 이력 유지 | PASS · 리뷰 3/3 · 구현 교정 1/3 |
| R6 | 실패 확인된 쓰기 → 새 명시 승인 → 한도 내 새 시도. unknown은 재발송 금지 | PASS · 리뷰 3/3 · 교정 실패 0/3 |
| 최종 | 전체 구현 후 full 한 종료 주기 / 실패 국소 교정 / 전체 리뷰 / 보고·push | PASS · 완료 리뷰 총3/3 · 정적 교정 실패2/3, 조회 교정 실패0/3 |


## 지원 범위

첫 재생은 등록된 재생 환경에서 read-only inquiry 실행을 지원한다. 입력/조건과 baseline/candidate source snapshot을 승인 시 고정하고 기존 공통 Run/dispatcher를 사용한다. 자동 외부 쓰기와 임의 과거 workspace 재현은 지원하지 않는다. 실제 관측 모델/effort가 없는 결과는 비교 불능이며 요청값으로 채우지 않는다. 첫 독립 판정은 Case에 고정한 출력 기대값과 실제 answer artifact의 결정론적 비교로 제공한다. 임의 자연어 기대값을 자동 PASS로 해석하지 않는다. 지원 범위 밖 사례는 명시 unsupported다.

## 이벤트

| 순서 | 단계 | 사실·결과·다음 행동 |
|---|---|---|
| 01 | 기존 작업 push | `57b6895`까지 origin의 동일 브랜치로 push 성공. 훅은 ref 정책만 검사하고 테스트 미실행. 운영 배포/머지 없음 |
| 02 | R1 착수 | I09의 기존 공통 Submit/child Run·상위 예산·외부 효과 대체·독립 비교 원칙 확인. Case/ReplayPlan/순수 비교는 있으며 실행 연결은 없음. 별도 큐/실행 엔진을 만들지 않음 |
| 03 | R1 접수 테스트 선작성 | 공통 접수·정제 입력·두 arm·재전송 멱등·미등록 환경 거부를 한 시나리오로 작성. 미구현 API 컴파일 Red 후 구현 Green 0.910초. 교정 실패 0 |
| 04 | R1 한도 반례 | 동일 시나리오에 계획 한도 확대 거부 추가. 미구현 guard Red 후 SetPlan 한도/compile 설정·공개 intake 내부 binding 거부 보강 Green 0.483초. 최초 계약 Red 2건, 교정 실패 0 |
| 05 | R1 작은 커밋 | `bb70af8`: 공통 child Run 접수/원장/고정 assertion·호출/시간 한도. staged 직접 패키지 lint 0 issues·compile-only 통과, 행동 테스트 반복 없음. R1 리뷰 아직 0회 |
| 06 | R1 연결 시나리오 확장 | 같은 여정 fixture를 실제 compiler/skill snapshot·입력 조립으로 교체하고 실행 관측→비교/멱등 수집 계약 선작성. collector/API 부재 초기 컴파일 Red |
| 07 | R1 수집 교정 실패 | collector에서 CandidateObservation의 Body 필드를 영속 Candidate에 잘못 적용해 컴파일 실패. R1 collector 동일 교정 실패 1/3. 저장된 artifact target 참조로 교정; 기대값 변경 없음 |
| 08 | R1 실제 실행 계약 대조 | fixture가 effect key `start:`를 transcript operation key로 쓰던 차이 발견. 실제 localexec/driver 계약 `attempt:`로 fixture 교정 후 기존 collector conflict Red 재현, collector binding 교정. 기존 수집 교정 실패 1/3 유지(새 프로토콜 반례의 최초 Red) |
| 09 | R1 관측 adapter | host opt-in `rd.execution.observed` v1 top-level event만 모델/effort 근거로 허용. 미등록/누락/중복/부분·중첩 출력은 unknown. 명명 단위 시나리오 최초 미구현 Red→Green 0.286초. 표준 Codex가 이 이벤트를 낸다고 가정하지 않음 |
| 10 | R1 연결 확인 | 실제 compiler/SQLite/입력 조립/시뮬레이션 executor/결정론적 answer 비교·재수집 멱등과 API wake 연결의 지정 여정 재확인. 다음은 R1 범위 리뷰와 R2 발행 연결; 전체 검사 없음 |
| 11 | R1 커밋 기계 검사 실패 | collector 복잡도 45/28, 테스트의 이미 확인된 nil 재검사, export 주석 3건. R1 수집 교정 실패 누적 2/3으로 보수적 기록. 입력/실행 증거 검증을 helper로 분리하고 의미 없는 조건/주석 교정. 전체 테스트로 확대하지 않음 |
| 12 | R1 별도 리뷰 2/3 | `57b6895..60051ad`만 읽기 전용 검토. managed MCP 제출 보고서와 raw CLI 출력 분리, 1 MiB stdout의 base64 transcript 소비 크기 불일치 두 지적 수용. 테스트/빌드 실행 없는 리뷰 |
| 13 | R1 지적 재현 준비 | 기존 두 arm 여정에서 baseline은 실제 제출 receipt와 raw 출력 분리, candidate는 800 KiB JSONL transcript로 보강. BeginStart가 token을 교체하는 fixture 계약을 놓쳐 unauthorized 2회. 첫 실패의 원인 확인 전 다른 준비 한도만 고치고 재실행한 1회는 불필요했음. 동일 fixture 원인 실패 2/3 후 실제 시작 token 사용으로 해소. 제품 기대값 약화 없음 |
| 14 | R1 지적 교정 / Green | 실제 제출 뒤 collector conflict 최초 Red 확인. raw_output을 transcript와 대조하고 별도 제출 receipt로 후보 report 검증. transcript strict decode 한도를 producer와 같은 4 MiB로 정렬. 보강된 동일 여정 Green. 기존 수집 교정 실패 2/3, 새 지적 교정 후 실패 0, fixture token 실패 2/3 유지 |
| 15 | R1 리뷰 종료 | 별도 교정 확인 PASS. 셀프 포함 리뷰 3/3 종료, 새 감사 없음. 19f268c에 두 지적 교정 저장 |
| 16 | R2 계약 Red→Green | 정확한 개선 Run/버전/후보·동일 제안 replay·관측 비용·snapshot·사람 승인 불변조건 단위 테스트 먼저 작성. 미구현 컴파일 Red 후 Green 0.403초 |
| 17 | R2 구현 중 실패 | Finding에 Evidence 필드가 있다고 잘못 읽어 컴파일 1회 실패. 증거가 있는 immutable FindingReview를 조회하도록 교정. 같은 원인 교정 실패 1/3 |
| 18 | R2 연결 fixture 교정 | 확인 원인을 hypotheses에 포함하지 않은 fixture 오류 1회. 이후 usage source_key 누락으로 비교 ERROR인 fixture를 PASS로 가정해 conflict. 진단 1회 후 실제 usage 식별자 추가하고 비교 결과 자체 확인. 기대값 약화 없음; source_key 오류 교정 실패 0, 원인 진단 재실행 1회 |
| 19 | R2 연결 Green | 실제 SQLite의 개선 접수→A/B 후보 검증→저장 비교→정확한 커밋 파일 대조→발행 receipt/재시작 멱등. 활성화·원인 해소는 발생하지 않음. 지정 여정 0.489초. replay 수집은 R1 근거 재사용, 여기서는 수집 완료 경계를 fixture로 준비 |
| 20 | R2 리뷰 2/3 지적 | Git replace object가 후보 blob을 다른 내용으로 대체하는 재현 가능한 지적 수용. 실제 Git 반례 Red→publication reader의 commit/tree/blob 읽기에 --no-replace-objects 적용→Green 0.942초. 새 지적 교정 실패 0 |
| 21 | R3 계약 선작성 | 기존 R2 여정 끝에 scope 활성화 멱등→동일 Run 새 revision→예산·이전 계획·원인 이력 보존 시나리오 추가. 미구현 API 컴파일 Red |
| 22 | R3 fixture 경계 교정 | Finding 확인은 Run version을 바꾸지만 dispatcher가 실제 skill_review 대기를 기록한다는 기존 계약을 누락해 최초 conflict. 실제 RunDriver.Advance를 거쳐 대기한 뒤 재개하도록 준비 교정. 연결 여정 Green 0.639초. 동일 fixture 오류 1/3, 제품 교정 실패 0 |
| 23 | R3 기계 검사 실패 | daemon 조립에 PlanBuilder가 아닌 Compiler를 전달하여 compile-only 실패. 기존 Router가 실제 PlanBuilder인 계약으로 조립 순서 교정. R3 조립 교정 실패 1/3. 전체 검사는 수행하지 않음 |
| 24 | R3 기계 검사 교정 | resume 함수 복잡도 상한 초과. 권한/관련 Finding 읽기, 계획 준비, tx 내 해결을 각 경계 helper로 분리. R3 구현 기계 실패 누적 2/3으로 기록; 런타임 동일 실패 반복은 아님 |
| 25 | R2 종료 | 마지막 교정 리뷰 PASS, 3/3 종료. 새 전체 감사 없음 |
| 26 | R3 리뷰 2/3 | 실제 Router/Compiler는 planning 상태만 받는데 재개 복사본이 waiting으로 전달되는 지적 수용. 기존 fixture planner를 실제 Router/Compiler로 교체해 conflict Red 재현 |
| 27 | R3 실제 compiler 교정 | 컴파일용 복사본만 planning으로 전환하고 DB 대기는 최종 tx까지 보존. 이후 synthetic 원래 계획에 시간 예산이 없던 fixture 때문에 budget_exhausted 1회. 실제 settings와 일치하는 초기 5000ms/예약2000ms를 준비하여 Green0.682초. 한도 가드 약화 없음. 새 제품 지적 교정 실패 0, 실제 compiler fixture 시간 예산 오류 1/3 |
| 28 | R4 계약/연결 | 자연어 질문은 lean inquiry 제안, 변경/모호/외부효과는 확인이 필요한 typed proposal. 별도 모델 호출 없음. 명시 /work grade paths 요청만 기존 변경 접수로 연결. 최초 API Red→명명 domain 시나리오 Green0.366초, 채팅 공통 intake 여정 Green0.502초. 별도 queue/원격 승인 생성 없음 |
| 29 | R3 종료 | 마지막 교정 리뷰 PASS 3/3. 실제 compiler 대조 후 다음 기능 진행 |
| 30 | R5 선작성/교정 | 4개 실패 Frame을 연결한 여정으로 3개 새 revision 상한·command 멱등·누적 예산·실패 배치 보존을 먼저 지정. fixture import 경로 오류 1회 후 실제 미구현 Red. 구현 중 기존 input port 이름 오기 컴파일 실패 1회(교정 실패1/3) 후 Green0.775초 |
| 31 | R5 실제 입력 확인 | 실제 Compiler 재계획과 planner 입력 contract에 이전 실패 source/증거가 포함됨을 명명 테스트로 확인 Green0.765초. 실패 검증 증거 재확인·coordinator/API 연결 및 tx helper 분리 후 영향 여정만 Green0.767초. full 없음 |
| 32 | R4 종료 | 별도 리뷰 PASS 2/3에서 종료. 불필요한 3차 리뷰 없음 |
| 33 | R5 리뷰 2/3 | 저장 contract에는 실패 정보가 있지만 실제 executor Prompt에는 빠진 지적 수용. 기존 compiler 테스트에 고유 실패 이유와 artifact ID의 최종 Prompt 포함 기대 추가, 실제 Red 재현 |
| 34 | R5 교정 | continuation에 고정 실패 source와 실제 검사/보고서 증거 내용을 전달하고 입력 저장/로드 시 참조 무결성 확인. 동일 명명 테스트 Green0.810초. 지적 교정 실패0 |
| 35 | R6 계약/연결 | 최초 미구현 Red 후 확정 not_sent 실패→새 승인/effect→재시작 멱등→3회 총 쓰기 상한, unknown PR 재발송 금지와 과거 effect 보존 여정 Green0.646초 |
| 36 | R6 실제 Git 경계 | adapter가 최초 effect ID만 허용하던 실제 소비자 계약 차이를 발견. 승인된 retry ID로 로컬 bare 원격에 push하는 지정 반례 Red→동일 Run의 한정 retry ID 허용→Green1.570초. foreign Run ID는 거부. 실제 외부 서비스에는 쓰지 않음 |
| 37 | R6 추가 연결 | 원격 acceptance 사전 검사 실패→새 승인→실제 driver 성공, merge 사전 검사 실패→새 승인→unknown 관측 유지까지 같은 후보·정책 경계로 확인. R6 두 핵심 여정 Green0.682초. provider는 fixture이며 실제 GitHub 쓰기 없음 |
| 38 | R5 종료 | 별도 교정 리뷰 PASS 3/3. 최종 Prompt의 실패 내용/artifact ID까지 확인. 읽기 전용, 추가 테스트/빌드 없음 |
| 39 | 개발 완료 full 시작 | 2e84023 이후 full 1회 착수. 스킬 validator 통과(기존 humanizer 길이 권고 1건). 정적 검사에서 복잡도 12건·불필요 nil 조건 1건으로 중단; race/build/fuzz/smoke는 아직 미실행 |
| 40 | 정적 지적 국소 교정 | 해당 API/설정/계약/커널/계획 함수의 역할을 helper로 분리, 판정/상한 약화 없음. 직접 6개 패키지 lint에서 Control 복잡도 1건 잔여(교정 실패1/3). 후속 수정 경로를 잘못 지정하고 shell이 계속 lint를 실행한 불필요 실패1회(같은 교정2/3). 경로 수정과 set -e 적용 후 api lint0으로 해소. 다른 패키지 재실행 없음 |
| 41 | full 미실행 단계 계속 | go vet·아키텍처 경계·test selector fixture·pre-push 정책 통과 후 go test -race -count=1 ./...를 최초 실행. full 명령 자체를 재시작하지 않고 이미 통과한 검사는 재사용 |
| 42 | R6 리뷰 2/3 지적 | 최초 GoalSynced의 첫 확정 Sync 실패는 waiting/sync_failed인데 재승인/claim이 sync_approval만 허용하는 차단 발견. 같은 Run의 실패→새 승인→성공→terminal/정리 핵심 반례 먼저 작성해 conflict Red |
| 43 | R6 교정 Green | sync_failed를 승인 가능한 대기 경계에 포함. 실제 새 effect의 발급은 기존 failed-only·새 command·후보/version·총3회 가드 유지. 새 반례와 직접 영향 unknown 관측/취소/재시도 상한 4개 지정 시나리오 race Green9.713초. 지적 교정 실패0, R6 최종 리뷰3/3 예정. 진행 중 전체 race는 5e90163 내용 기준이며 이 교정은 부분 근거로 별도 기록 |
| 44 | R6 종료 | 교정 리뷰3/3 PASS. 준비·claim에서 sync_failed 허용, 기존 failed-only/권한/unknown 차단 유지 확인. 추가 전면 감사 없음 |
| 45 | 완료 연결 리뷰(통합2/3) | PASS WITH ADVICE. 공개 HTTP·CLI/kernel 조립과 기능 간 연결 확인, 새 차단 없음. MCP 관리 경로 지원으로 오해될 문장만 실제 guide/read/check/submit/report 노출에 맞춰 교정 |
| 46 | 전체 race 결과 | 5e90163 내용 기준 최초 race1회: app의 두 Slice daemon 여정1건 status conflict 실패, 나머지 패키지 통과(integration323.570초, planning99.411초, protocol12.451초). 전체를 재시작하지 않음. build 통과, domain/skillset 기존 fuzz각1초 통과 |
| 47 | 조회 일관성 반례/교정 | 2026-12-10. 기존 R5 여정에 첫 status transaction 직전 Run version 전진을 주입해 결정론적 conflict Red. Run/실패/결정/후처리 조회를 같은 transaction에 모아 Green race2.393초. 쓰기 CAS·원인·검증 가드는 유지. 교정 실패0/3. 원래 실패 daemon 여정과 직접 영향3개만 추가 확인 중 |
| 48 | 최종 실패 국소 확인 | 상태 조회 교정의 직접 영향 복구/재개3개 지정 시나리오 race16.560초, 원래 실패한 TestDaemonDevelopsRepairsAndIntegratesTwoSlicesThroughHTTP만 race35.123초 통과. 전체 재실행0. I04에 일관된 조회와 쓰기 CAS 구분을 기록 |
| 49 | 최종 smoke/기계 검사 | 52f7ecf의 조회 교정 변경 패키지 lint0·compile-only 통과. 실제 바이너리 build를 포함한 guide/read preview smoke 통과. 관리 runtime은 별도 app race 근거를 사용 |
| 50 | 완료 리뷰 종료 | 상태 조회 교정의 별도 확인 PASS. 최종 셀프 범위 확인1 + 별도 연결 리뷰1 + 교정 확인1 = 총3/3으로 보수적 합산. 리뷰 채팅 자체 표기1/3·2/3과 혼동하지 않음. 추가 전체 감사/재실행 없음 |
| 51 | 보고/인계 정리 | 2026-12-10. 결과 보고서·현황·진행·과거 회고의 현재 안내를 갱신. I09의 오래된 미구현 표현을 실제 R1–R3 계약/미지원 확장과 구분. 문서 변경은 링크·diff만 확인하며 코드 검사 재실행 없음 |
