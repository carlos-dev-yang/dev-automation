# R1–R6 구현 결과와 스킬 적용 보고

2026-12-10 갱신(착수 12-09) · 시작 기준 `57b6895` · 브랜치 `codex/scoped-review-test-skills`

이 보고서는 과거 회고의 R1–R6 미완료 항목을 실제 제품 경로로 연결한 결과다. 단계별 실행/실패/재시도는 [작업 로그](HARNESS_R1_R6_IMPLEMENTATION_LOG.md), 현재 설계는 [V2.4](HARNESS_V2_4_DESIGN.md)와 [구현 문서](harness-v2.4-implementation/README.md)가 기준이다. 최종 검증과 원격 반영 결과는 아래 완료 기록을 따른다.

## 1. 달라진 사용자 흐름

`고정 Case/비교 계획 → 공통 child Run 실행 → 실제 증거·관측 조건 수집 → 독립 기대값/비용 비교 → 개선 후보의 정확한 commit·snapshot과 사람 승인 결합 → 발행 기록 → 지정 scope 활성화 → 원래 Run 새 revision 재개`

단계별 승인과 실패를 서로 구분한다. 후보 검증 성공만으로 발행하거나, 발행 기록만으로 활성화/병합하거나, 활성화만으로 원래 Run을 재개하지 않는다. 진행 중 모델·스킬을 몰래 바꾸지 않고 원래 Run의 누적 예산과 이전 실패 이력을 보존한다.

| 항목 | 구현한 결과 | 주요 제한/실패 처리 |
|---|---|---|
| R1 Replay | Case×arm×반복 슬롯을 공통 intake/dispatcher의 child Run으로 생성. 입력·source snapshot·모델/effort 조건·호출/시간 한도 고정. 실제 Attempt/input/transcript/answer 증거를 수집하고 immutable 비교 결과 저장 | 첫 지원은 등록된 외부 효과 없는 환경의 read-only inquiry와 `output-equals`. 증거 누락·실효 조건 unknown·상이한 source commit·여러 Attempt로 조건 불명은 PASS가 아님. 임의 코드/workspace 재현과 외부 효과 대체 adapter는 미지원 |
| R2 발행 | 개선 Run/버전/후보 OID·Replay PASS·검토 증거·사람 승인·정확한 snapshot을 결합한 발행 receipt. 커밋의 원본 파일을 읽어 실제 일치 확인. 이전 활성 source를 rollback 기준으로 보존 | skills/settings 발행 기록 지원. 승인 참조는 PR merge 증명이 아니며 공식 개정의 PR/사람 검토 규칙 유지. 제어 바이너리 build/deploy는 운영 전환 범위 |
| R3 적용/재개 | 발행된 scope/snapshot만 generation CAS로 활성화. quiescent skill_review Run의 관련 Finding을 이력 보존 상태로 해결하고 새 plan revision으로 명시 재개 | 다른 미해결 skill Finding이 있으면 tx 전체 거부. 같은 Run/예산/이전 계획 보존. 과거 PASS를 새 계약의 PASS로 복사하지 않음. dev-feature는 planning부터 다시 영향 검토 |
| R4 요청 분류 | 짧은 질문의 lean inquiry, 변경/모호 요청의 확인 필요 proposal, 위험 신호와 grade, 승인 settings의 단계별 모델/effort 제안. 자연어 질문과 명시 `/work grade paths body`를 공통 접수로 연결 | 추가 모델 호출 없는 보수적 한국어/영어 규칙. 보편적 자연어 이해나 자유 채팅 승인 대화 전체는 아님. proposal이 없던 권한/외부 쓰기 승인을 생성하지 않음 |
| R5 재계획 | Frame/Blueprint/Gate 0 실패에서 기존 실패/증거를 실제 planner Prompt까지 전달하고 새 계획 revision 생성. API와 coordinator 연결 | 같은 Run에서 새 revision 최대 3개. 원래 시도 포함 최대 4개 계획. 상한/예산/증거 실패 시 대기 유지. 개발 에이전트의 교정 실패 3회 규칙과 별개 |
| R6 재승인 | 확정 실패한 Sync/PR/acceptance/merge에 새 명시 승인으로 별도 effect 발급. 현재 후보·Run version·권한·정책을 다시 확인하고 이전 effect 보존 | 최초 포함 행동별 총 3회. unknown/executing은 새 발송 금지. 같은 command는 재시작 후에도 같은 receipt. 최초 synced 목표의 sync_failed도 같은 Run에서 재시도/완료 |

R1의 환경 등록은 호스트가 검토한 provider/fixture를 신뢰하는 계약이다. 이름을 등록했다고 OS/network sandbox가 생기는 것은 아니다. 기본 localexec에서 실효 모델/effort가 관측되지 않으면 unknown이다. 검토된 wrapper가 실제 provider 응답을 근거로 `rd.execution.observed` 이벤트를 출력하는 환경만 opt-in한다. 요청값을 관측값으로 복사하지 않는다.

## 2. 공개 경로와 구현 구조

모두 Go로 구현했고 별도 worker/queue/Job 루트를 추가하지 않았다. 공통 API와 인증 HTTP·CLI의 기존 관리·제어 전송을 통해 다음 경로를 사용한다.

| 경로 | 의미 |
|---|---|
| admin `start-replay`, `read-replay-execution`, `collect-replay`, `cancel-replay` | 승인된 슬롯 접수/조회/증거 수집/기존 취소·정리 |
| admin `publish-improvement`, `read-publication` | 검증된 정확한 후보의 발행 기록/조회 |
| admin `activate-publication`, `resume-publication` | scope 적용과 원래 작업 재개를 각각 명시 승인 |
| admin `propose-goal` / channel `/work <grade> <paths> <body>` | 제안 조회와 확인된 변경 요청 접수 |
| run `retry_planning` | 현재 실패 계획을 한도 내 새 revision으로 교정 |
| run `retry_remote`, `remote_retry_history` | 새 승인과 이전 원격 행동 이력 연결 |

SQLite migration 048–053은 Replay 실행/결과, Publication/적용 receipt, 계획 revision, 원격 재승인 원장을 추가한다. 기존 공통 transaction·CAS·예산·취소·후처리를 재사용한다. 운영 DB에는 적용하지 않았으며 임시 SQLite에서 구현을 검증했다. runtime state를 저장소에 넣지 않았다.

## 3. 요구 기반 테스트와 실제 검증

초기 요구/핵심 상태 전이를 정하고 미구현 API 또는 실제 결함의 Red를 먼저 확인했다. 구현 중에는 아래 지정 시나리오만 사용했다. 단순 getter/전달 함수별 테스트나 각 단계별 독립 E2E를 양산하지 않았다.

| 검증 대상 | 대표 시나리오/관측 |
|---|---|
| Replay 여정 | `TestReplayExecutionUsesCommonIntakeAndFrozenBoundedSlots`: 접수/두 arm/한도/실제 compiler 입력/증거/비교/멱등. managed MCP 보고서와 raw transcript 분리, 큰 transcript 반례도 같은 여정에 포함 |
| 관측 신뢰 | `TestObservedConditionsRequireEnabledUniqueTopLevelProviderEvent`: 미등록·누락·중복·중첩 이벤트를 실제 관측으로 승격하지 않음 |
| 발행/적용/재개 여정 | `TestPublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources`: 후보 검증→발행→활성화→원래 Run 새 revision, 예산/이력 보존. 재개는 실제 Router/Compiler 사용 |
| 발행 근거 | `TestPublicationRequiresExactReviewedImprovementAndComparableReplay`, `TestPublicationReadsOriginalCommitDespiteReplacementObjects`: 정확한 계약 및 실제 Git replace object 우회 차단 |
| 요청 접수 | 자연어 proposal 단위 계약과 `TestNaturalQuestionAndConfirmedWorkUseSameChannelIntake`: 조회/확인 변경이 동일 채널 접수 사용 |
| 실패 계획 | `TestPlanningRetryPreservesFailureAndBudgetAndStopsAfterThreeRevisions`, `TestPlanningRetryBindsFailedEvidenceIntoNewPlannerInput`: 상한·재전송·누적 비용·실제 최종 Prompt의 실패 증거 |
| 원격 재승인 | `TestRemoteRetryRequiresConfirmedFailureAndNewApprovalWithinPersistentLimit`, `TestAcceptanceAndMergeRetryRevalidateFrozenAuthorityBeforeDispatch`: 총 3회·멱등·unknown 거부·현재 권한 |
| 실제 Git/최초 목표 | `TestSyncRetryUsesDistinctBoundOperationForSameReviewedCandidate`, `TestSyncedGoalRetriesConfirmedFailureAndCompletesSameRun`: 실제 로컬 bare Git의 retry operation ID, 같은 synced Run의 확정 실패→성공→후처리 |

증거의 층위를 구분한다. SQLite·입력 조립·Compiler·로컬 Git은 실제 구현을 사용했다. Replay 실행기의 provider 응답과 원격 GitHub 서버는 fixture다. 발행 여정의 비교 완료 경계는 저장 결과 fixture로 준비하고 실제 collector는 R1 여정에서 따로 확인한다. 이를 유료 모델부터 GitHub merge까지 실행한 단일 운영 E2E라고 주장하지 않는다.

### 최종 검증 기록

- 개발 중 full 실행: **0회**.
- 개발 완료 full: **한 종료 주기**. 최초 정적 검사에서 복잡도12건·nil 조건1건 교정 후 해당 패키지 lint 통과. 이어서 go vet·경계 검사·selector/pre-push fixture 통과.
- 전체 `go test -race -count=1 ./...`는 **1회 실행**했다. app의 `TestDaemonDevelopsRepairsAndIntegratesTwoSlicesThroughHTTP` 1건이 status 조회 conflict로 실패했고 나머지 패키지는 통과했다. 실패 결과를 숨기거나 전체 통과로 바꾸지 않는다. 해당 경계의 결정론적 반례를 고정해 Red→단일 transaction 조회→Green2.393초로 교정했다. 원래 실패 daemon 시나리오 race35.123초, 직접 영향 복구/발행재개3개 race16.560초로 통과했다.
- 최초 `go build ./...` 통과. 기존 두 fuzz target(domain/skillset) 각1초 실행 통과. 최종 상태 조회 교정 후 실제 바이너리를 빌드하는 runtime smoke도 통과했다. 변경한 sqlite/integration/kernel/ports의 lint0·compile-only 통과.
- 전체 재실행은 하지 않는다. 통과한 패키지의 근거와 이후 교정의 지정 시나리오 근거를 결합한다.
- 반복 상한: checkpoint self/별도/교정 리뷰를 합쳐 최대 3회. 동일 교정 실패가 3회에 도달한 경로는 없었다. 따라서 개발 작업의 실제 3회 중단 발동을 관측했다고 주장하지 않는다. 카운터를 이름/커밋/컨텍스트 변경으로 초기화하지 않았다.

## 4. 리뷰에서 수용한 교정

| 발견 | 실제 문제 | 교정과 범위 |
|---|---|---|
| R1 | MCP 제출 보고서와 CLI raw 출력을 같은 것으로 비교. producer와 collector의 transcript 크기 한도 불일치 | 기존 두 arm 여정에 반례 추가. 실제 제출 receipt와 raw_output을 분리, strict decode 한도 정렬 |
| R2 | Git replace object가 승인 commit의 파일 읽기에 개입 | 실제 Git 반례 후 원본 commit/tree/blob을 `--no-replace-objects`로 읽음 |
| R3 | waiting Run 복사본을 planning 전용 실제 compiler에 넘김 | 실제 Router/Compiler로 재현. 컴파일용 상태만 planning, DB 상태는 최종 tx까지 waiting 유지 |
| R5 | 실패 source가 저장 contract에만 있고 실제 executor Prompt에 없음 | 최종 Prompt의 고유 실패 이유/artifact ID를 검사하고 continuation에 실제 증거 전달 |
| R6 | 최초 synced 목표의 sync_failed가 재승인 준비/claim 조건에서 누락 | 확정 실패→새 승인→완료·후처리 여정으로 재현하고 상태 경계 교정 |
| 최종 race | 상태 조회의 여러 DB 읽기 사이에 Run version이 전진하면 정상 개발 진행 중 conflict 반환 | 기존 계획 실패 여정에 version 전진 failpoint를 넣어 Red 재현, Run/실패/질문/정리를 한 transaction에서 조회. 쓰기 승인 CAS는 유지 |
| 최종 정적 검사 | 여러 기능이 누적된 함수의 복잡도와 불필요 nil 조건 | 해당 함수 책임만 분리. lint 설정/판정/예산 가드를 완화하지 않음 |

스타일 취향·가정적 확장 때문에 통과한 checkpoint를 다시 전면 감사하지 않았다. R4처럼 2회에 통과하면 3회를 채우지 않았다. 실제 실행 불가/증거 누락은 필요한 교정으로 수용했다. 완료 연결 별도 리뷰는 PASS WITH ADVICE였고 MCP가 새 관리 명령을 노출한다는 오해를 줄이도록 보고서를 HTTP·CLI로 한정했다. 현재 MCP 노출은 guide/read/check/submit/report다. 최종 race의 상태 조회 교정도 별도 국소 확인 PASS로 종료했다. 완료 리뷰는 셀프1 + 별도 연결1 + 교정 확인1 = 총3/3이다. 별도 채팅 안에서 붙인 회차와 전체 합산을 구분한다.

## 5. 작업 운영에서 개선된 점과 남은 자기 피드백

- 작은 커밋과 검사 단위를 분리했다. 기능별 이름이 고정된 테스트, 직접 변경 패키지 lint/compile, 승인된 읽기 전용 리뷰를 사용했다. pre-push가 full을 다시 실행하지 않는다.
- 회고/보고를 중간 종료점으로 삼지 않고 R1→R6로 진행했다. 기능별 source/권한/예산 연결을 먼저 완성하고 과거 V1 호환이나 분산 큐를 끼워 넣지 않았다.
- 실패 횟수와 리뷰 결과를 한 [이벤트 로그](HARNESS_R1_R6_IMPLEMENTATION_LOG.md)에 남겼다. 제품의 재계획/재승인 한도는 SQLite에 저장하지만 **이 개발 채팅의 리뷰/교정 상한은 스킬과 로그로 준수한 것**이다. 자동 하네스가 이 채팅의 도구 호출을 막았다고 주장하지 않는다.
- fixture token·시간 예산·증거 필드 등 실제 계약을 충분히 읽지 않고 준비한 실수가 있었다. R1 token은 원인 확인 전 재실행 1회가 불필요했다. 최종 lint 교정에서는 작업 디렉터리 오기로 변경 없이 lint를 반복했다. 이후 같은 명령을 반복하지 않고 소비자 계약/정확한 경로를 확인했다.
- diff 행 기준 lint는 기존 함수 시작 행에 붙는 누적 복잡도 지적을 놓쳤다. 최종 static이 잡았지만 더 일찍 잡을 수 있었다. 개선 후보는 **직접 변경 패키지 범위를 유지하면서 함수 수준 lint 진단을 놓치지 않는 필터**다. 매 커밋 전체 테스트로 되돌릴 이유는 아니다.
- 테스트 추가는 실제 연결과 반례에 집중했지만, fixture 준비 비용이 여전히 크다. 새로운 fake를 늘리기보다 기존 여정의 실제 compiler/driver를 재사용하는 것이 우선이다. 분량만으로 기존 테스트를 일괄 삭제하지 않았다. R1–R6 기능 교정까지 테스트 변경은 13개 파일, 추가1252/삭제4행이다(52f7ecf 기준). 함수별 테스트 양산 없이 일부 기존 helper와 여정을 재사용했다. 이 수치는 품질 점수가 아니다.
- 전체 토큰·시간을 계측하지 않았으므로 절감률을 제시하지 않는다. 확인 가능한 개선은 개발 중 full 0회, 유한 리뷰, 실패 원인별 국소 교정, 다음 기능으로 진행한 기록이다.

## 6. 운영 전환과 미지원 확장

로컬 코드 구현/검증과 실제 운영 적용은 다르다. 이번 작업은 운영 바이너리 교체·기존 DB 이전·활성 source 변경·공식 스킬 merge·실제 Telegram/GitHub 작업을 수행하지 않는다. 요청한 개발 브랜치 push만 원격 변경한다.

후속 운영 인수는 (1) 실제 provider wrapper의 관측 신뢰, (2) 사용할 Replay 환경/Case의 지원 범위, (3) 보호 브랜치·PR 사람 검토·게시/병합의 실제 provider 동작, (4) 배포 및 DB 백업/전환을 확인해야 한다. 현재 원격 저장소 전체가 검증 기준점인 것은 아니며 보호된 PR merge 대상 branch와 검증 후보 OID가 기준이다.

별도 확장은 코드 변경 재생 환경, 외부 효과 substituted adapter, 범용 자연어 분류, 제어 바이너리 배포다. 현재 API가 이 기능을 지원한다고 응답하지 않는다. Docker·추가 OS 격리·분산 큐·Rust helper·호스트 전체 GC는 이번 필수 구현으로 다시 추가하지 않았다. V1 복원/운영 DB 호환도 만들지 않았다.


## 7. 커밋과 최종 인계

기존 `57b6895`를 먼저 원격에 보존한 뒤 제품 구현/교정을 작은 커밋 14개로 나눴다. 마지막 코드 기준은 `52f7ecf`다. 문서 마무리 커밋은 별도다.

| 구간 | 커밋 |
|---|---|
| R1 접수/수집/실행 증거 교정 | bb70af8, 60051ad, 19f268c |
| R2 발행과 원본 Git 증명 | 0a0e2c2, d32a92b |
| R3 활성화/재개와 실제 compiler 연결 | c10b932, ef1ec85 |
| R4 요청 제안/채널 접수 | b74f319 |
| R5 유한 재계획/실제 실패 Prompt | 766e8ec, 085a145 |
| R6 유한 원격 재승인/최초 synced 목표 | 2e84023, f73a942 |
| 최종 검사 교정 | 5e90163, 52f7ecf |

최종 판정은 코드 검증 항목의 통과/국소 교정 근거와 완료 리뷰를 결합한다. 처음 `full` 명령이 exit0이었다는 뜻은 아니다. 전체 suite를 재실행해 마지막 실패를 가리는 대신, 최초 실패와 고친 범위·재검증 결과를 그대로 남겼다. 운영 인수·지원하지 않는 확장은 §6을 따른다.

완료 판정: 첫 지원 R1–R6의 기능별 리뷰와 최종 교정 리뷰를 종료했다. 코드 기준 `52f7ecf`의 알려진 차단 결함은 남아 있지 않으며, 범용 확장·실제 운영 인수는 위에서 분리했다. 문서 마무리를 커밋한 뒤 동일 개발 브랜치에 push하며, 원격 HEAD 일치 여부는 마지막 사용자 보고로 확인한다. 보호 브랜치 merge/배포는 하지 않는다.
