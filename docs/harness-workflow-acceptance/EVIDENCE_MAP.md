# 기존 검증 근거와 인수 공백

[오버뷰](README.md) · [TC 본문](SCENARIOS.md)

기준 코드는 `52f7ecf`, 기존 결과는 [완료 보고서](../HARNESS_R1_R6_COMPLETION_REPORT.md)와 [이벤트 로그](../HARNESS_R1_R6_IMPLEMENTATION_LOG.md)를 따른다. 준비 작업에서는 아래 함수/연결을 정적으로 대조했다. 이후 사용자 요청으로 표의 42개 테스트를 실행했고 추가 연결을 보강했다. 현재 결과는 [실행 보고](REPORT.md)와 [결과 원장](RESULTS.md)을 따른다. 전체 race의 app 실패1건은 국소 교정 결과로 구분되어 있다. **테스트 존재 ≠ 이번 TC 전체 PASS**다.

## 1. 대표 근거

각 묶음은 한 번에 모두 실행하라는 목록이 아니다. 변경/미검증 경계에 해당하는 것만 선택한다. 아래 테스트들은 주로 실제 SQLite/Git/daemon에 제한된 fixture provider를 조합한다. P/R의 모델 품질·서버 보호 인수는 대신하지 못한다.

| 근거 | TC | 정확한 package / 기존 테스트 | 확인 범위와 한계 |
|---|---|---|---|
| E01 | 01/09 | `./internal/integration`<br>[TestDurableIntakePreservesRequestAndRejectsConflictingReplay](../../harness/internal/integration/intake_test.go)<br>[TestChannelIntakeKeepsOneRunAndOriginalEnvelopeAcrossReplayAndRestart](../../harness/internal/integration/channel_intake_test.go) | 접수/원문/멱등 경계. 서로 다른 전송 source를 무조건 한 요청으로 합치는 검증은 아님. |
| E02 | 01 | `./internal/app`<br>[TestDaemonAcceptsPlansExecutesAndCleansInquiryThroughHTTP](../../harness/internal/app/automatic_test.go) | 실제 daemon/process/조회/결과·정리. fixture 모델이므로 실제 답변 품질 미검증. |
| E03 | 02 | `./internal/app`<br>[TestDaemonManagedMCPGuideSubmitAndCleanup](../../harness/internal/app/automatic_test.go)<br>[TestDaemonVerifiesAndRetiresChangesThroughHTTP](../../harness/internal/app/automatic_test.go) | 기존 managed MCP inquiry와 quick-code/quick-document HTTP는 PASS. 새 MCP 코드 여정은 usage 기대값 오류로 중단했으므로 전체 연결 PASS는 아님. 새 admin tool의 MCP 노출도 아님. |
| E04 | 02 | `./internal/integration`<br>[TestVerificationBatchWaitsForChecksAndBothCollectedEvaluators](../../harness/internal/integration/verification_test.go)<br>[TestCandidateRequiresRealEvidenceAndCurrentCollectedAttempt](../../harness/internal/integration/candidate_test.go)<br>[TestIncompleteSubmissionFinalizationLimitPersists](../../harness/internal/integration/candidate_test.go) | 수락/필수 증거/마무리 한도 반례. 독립 모델의 의미적 평가 품질은 별도. |
| E05 | 03 | `./internal/app`<br>[TestDaemonDevelopsRepairsAndIntegratesTwoSlicesThroughHTTP](../../harness/internal/app/development_test.go) | 실제 두 Slice의 실패·국소 복구·최종 판정·통합/정리 연결. 52f7ecf 교정 후 지정 race35.123초 근거. |
| E06 | 03 | `./internal/integration`<br>[TestPlanningRetryPreservesFailureAndBudgetAndStopsAfterThreeRevisions](../../harness/internal/integration/planning_retry_test.go)<br>[TestRecoveryClaimsCountIssuedWorkAcrossRevisionsAndRestarts](../../harness/internal/integration/recovery_budget_test.go) | 계획/복구의 서로 다른 한도 및 재시작 보존. 실제 실패 Prompt는 planning/planning_retry_test.go에서 추가 확인. |
| E07 | 04 | `./internal/integration`<br>[TestDecisionReceiptSurvivesRevokeAndResumesSameRun](../../harness/internal/integration/submission_test.go)<br>[TestAnswerDuringCleanupFailureIsRetainedUntilCollectionRecovers](../../harness/internal/integration/submission_test.go) | dirty 질문 receipt·답변 보존·같은 Run 재개. 실제 채팅 송수신은 포함하지 않음. |
| E08 | 04 | `./internal/integration`<br>[TestBudgetResumeKeepsWorkAndRequiresEntireNextAllocation](../../harness/internal/integration/budget_resume_test.go)<br>[TestChildBudgetSettlementAndEvaluatorPairAreAtomicAcrossParent](../../harness/internal/integration/child_budget_test.go) | 누적 예산과 부모/평가 pair 원자성. 비용 unknown을 실제 금액으로 추정하지 않음. |
| E09 | 05 | `./internal/integration`<br>[TestClaimAtomicallyOwnsWorkspaceBudgetAndStart](../../harness/internal/integration/claim_test.go)<br>[TestDriverRestartObservesSpawnGapInsteadOfStartingAgain](../../harness/internal/integration/driver_test.go)<br>[TestDriverCancelRacingStartDoesNotLoseCleanup](../../harness/internal/integration/driver_test.go) | 경쟁 발급·spawn gap·취소의 직접 경계. 모든 OS 이탈 프로세스 종료를 증명하지 않음. |
| E10 | 06 | `./internal/integration`<br>[TestRemoteGoalsKeepOriginalRunUntilTheirEvidenceExists](../../harness/internal/integration/remote_goal_test.go)<br>[TestRemoteRetryRequiresConfirmedFailureAndNewApprovalWithinPersistentLimit](../../harness/internal/integration/remote_retry_test.go)<br>[TestAcceptanceAndMergeRetryRevalidateFrozenAuthorityBeforeDispatch](../../harness/internal/integration/remote_retry_test.go)<br>[TestObservedRemoteMergeConfirmsExactResultWithoutRewritingGoal](../../harness/internal/integration/remote_merge_test.go) | 원격 목표·재승인·실제 결과 연결의 provider fixture 근거. 서버 보호 운영 인수 아님. |
| E11 | 06 | `./internal/app`<br>[TestDaemonSyncsOnlyExplicitValidatedCandidate](../../harness/internal/app/sync_test.go)<br>[TestDaemonCompletesInitialSyncedGoalThroughApproval](../../harness/internal/app/sync_test.go) | 로컬 Git 원격을 사용하는 daemon 접수/전송 경로. 실제 GitHub PR 전체 여정과 구분. |
| E12 | 07 | `./internal/adapters/workspace`<br>[TestFinalizationPreservesBeforeDeletingAndKeepsUnmergedBranch](../../harness/internal/adapters/workspace/finalization_test.go)<br>[TestResultPreservationOwnsScratchAndPersistsRestorableBundle](../../harness/internal/adapters/workspace/preservation_test.go) | 실제 filesystem/Git 보존·worktree/branch 삭제 조건·bundle 복원. Docker 미지원. |
| E13 | 08 | `./internal/integration`<br>[TestReplayExecutionUsesCommonIntakeAndFrozenBoundedSlots](../../harness/internal/integration/replay_execution_test.go) | 공통 child Run/실제 compiler/증거 collector, executor 관측은 fixture. 실행 helper를 E14와 공유해 실제 collector 결과를 발행/원래 Run 완료까지 연결함(관측 실행기는 fixture). |
| E14 | 08 | `./internal/integration`<br>[TestPublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources](../../harness/internal/integration/publication_test.go)<br>[TestConfirmedSkillCauseStopsSourceWorkUntilExplicitReviewResume](../../harness/internal/integration/skill_review_test.go) | 발행/활성화/실제 compiler 재개와 skill hold. 현재 비교 완료 경계는 실제 collector 결과이며 원래 Run 새 revision Done까지 이어짐. 후보 source/실행기/검사는 fixture. |
| E15 | 08 | `./internal/app`<br>[TestDaemonImprovementCandidateValidatesAndChargesParentWithoutPublishing](../../harness/internal/app/improvement_test.go) | 실제 개선 후보/Go validator/A-B/부모 비용. 제목 그대로 발행까지 자동 완료하는 여정 아님. |
| E16 | 09 | `./internal/integration`<br>[TestNaturalQuestionAndConfirmedWorkUseSameChannelIntake](../../harness/internal/integration/channel_reception_driver_test.go)<br>[TestChannelPollAnswersOnlyExactDecisionAndKeepsOneAttempt](../../harness/internal/integration/channel_reception_driver_test.go) | 경량 질문/명시 work·정확한 답변 대상. 자유 자연어 승인 대화 전체/실제 Telegram은 아님. |
| E17 | 09 | `./internal/app`<br>[TestDaemonNotificationsAreOptionalAndFailureKeepsHTTPAvailable](../../harness/internal/app/channel_notifications_test.go)<br>[TestDaemonChannelRejectionProducesOneReplyWithoutRun](../../harness/internal/app/channel_refusal_test.go)<br>[TestDaemonChannelPollingIsOptionalAndSuspensionKeepsHTTPAvailable](../../harness/internal/app/channel_polling_test.go) | 채널 loop 조립·오류 분리·거절 알림. 하나의 실서비스 대화 여정 증거는 아님. |
| E18 | 10 | `./internal/planning`<br>[TestCompiledPlanRestoresOriginalRequestAndRefusesPolicyOrSourceSubstitution](../../harness/internal/planning/planning_test.go)<br>[TestDevelopmentCompilerFreezesPlanningPhaseAndPreservesStagePolicies](../../harness/internal/planning/development_test.go)<br>[TestMissingSourceAndUnsupportedRoleCapabilityBlockRealInput](../../harness/internal/planning/planning_test.go) | 계약 고정·단계별 정책·미지원 차단. 실제 모델 A/B 성능 비교는 별도. |
| E19 | 10 | `./internal/adapters/localexec`<br>[TestObservedConditionsRequireEnabledUniqueTopLevelProviderEvent](../../harness/internal/adapters/localexec/conditions_test.go) | 신뢰된 관측 이벤트/unknown 처리. 표준 CLI가 실제 값을 제공한다는 증거는 아님. |
| E20 | 07 | `./internal/integration`<br>[TestFinalizationRecoversRemovalBeforeDatabaseCommit](../../harness/internal/integration/finalization_driver_test.go)<br>[TestCleanupRetryGrantsBoundedCapacityWithoutErasingFailureHistory](../../harness/internal/integration/cleanup_retry_test.go)<br>[TestCleanupRetryCannotReissueAnUnknownRemoval](../../harness/internal/integration/cleanup_retry_test.go) | 후처리 record gap·유한 재승인·unknown 삭제 중복 방지. 실제 삭제는 E12와 합쳐 해석. |

## 2. 필요한 범위만 실행하는 방법

저장소 루트에서 package와 위 표의 정확한 함수 이름을 지정한다. 여러 함수는 `^(TestA|TestB)$`로 묶되 같은 package의 직접 영향만 선택한다. 동시성/재시작 경계에만 `race`를 붙인다. 빈 선택은 실행 스크립트가 실패시킨다.

```bash
# 예: TC-03의 기존 연결 여정만 확인할 때
bash scripts/verify-go.sh checkpoint ./internal/app '^TestDaemonDevelopsRepairsAndIntegratesTwoSlicesThroughHTTP$' race

# 예: TC-08 collector를 바꾼 경우 해당 경계만 확인할 때
bash scripts/verify-go.sh checkpoint ./internal/integration '^TestReplayExecutionUsesCommonIntakeAndFrozenBoundedSlots$'
```

위 두 명령은 준비 예시이며 이번에는 실행하지 않았다. 원래 테스트 명세/입력/환경이 유효하면 과거 근거를 재사용한다. 기존 테스트 함수를 선택 실행한 결과와 새 TC의 step별 관측 결과를 별도 기록한다. 테스트 추가가 필요하면 TC 기대값을 먼저 고정하고 그 공백만 구현한다.

## 3. 실행 후 남은 인수 범위

기존 표42개 테스트의 최종 실행 결과는 모두 PASS다. 최초 실패·신규 연결 결과까지 포함한 판단은 [실행 보고](REPORT.md)와 [결과 원장](RESULTS.md)을 따른다. 이것을 전체 TC/P/R 통과로 확대하지 않는다.

| TC | 이번 L 확인 | 남은 범위 |
|---|---|---|
| 01 | inquiry·접수·source 고정·MCP 조회 PASS | 실제 provider 답변 정확성 |
| 02 | 기존 코드/문서/증거 반례 PASS, 신규 MCP 코드 여정 중단 | 필수 사용량 출력·종료/수집 계약 교정. 후속 원인 측정은 완료했으나 TC02 전체 미재실행 |
| 03 | 최초 실패 후 순차 재실행 PASS, 계획/복구 한도 PASS | 최초 실패 원인 미확정, 대표 포팅 환경 재현성 |
| 04/05 | 질문/예산·부모 비용·정리 중 답변, 실행권/재시작/취소 race PASS | 선택 실제 provider의 종료/수집 범위 |
| 06 | fixture 원격 목표/재승인/결과 및 bare sync PASS | 실제 보호 저장소 PR/check/merge |
| 07 | 보존/복원·자원 삭제/unknown 재발급 차단 PASS | 포팅 대상 inventory; Docker N/A |
| 08 | 실제 collector→발행/활성화→원래 Run 새 revision Done 연결 PASS | 실제 스킬 개선 효과·실제 provider; 코드/외부효과 Replay 미지원 |
| 09 | 같은 채널 Run 질문/답변/검증/결과 발신 연결 PASS | 실제 Telegram, 최초 자연어 poll부터의 단일 daemon 여정 |
| 10 | profile/pinning/관측 unknown/미지원 거부 PASS | 두 실제 provider의 같은 요구 실행/품질·비용 비교 |

새 연결 테스트는 `TestDaemonManagedMCPCodeJourney`(현재 중단), `TestChannelJourneyQuestionAnswerValidationAndResult`다. TC08은 기존 `TestPublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources`를 실제 collector 결과와 원래 Run 완료까지 확장했다. 원본 테스트를 함수별로 복제한 suite를 만들지 않았다.

## 4. 다음 실행

1. [TC02 토큰 누락 원인 재측정](TC02_USAGE_ROOT_CAUSE.md)을 기준으로 provider 출력과 종료/수집 계약을 교정해야 한다. unknown 기대값 변경만으로 닫지 않는다. 원인 측정 요청을 TC02 전체 재실행으로 확대하지 않았다.
2. 이미 통과한 연결은 재실행보다 증거 재사용이 기본이다. TC03 최초 실패 원인은 관측 자료가 불충분하므로 포팅 인수에서 실패 증거 보존을 먼저 준비한다.
3. P/R 실행은 대상/권한/비용을 명시하고 대표 모델·저장소·채널로 범위를 제한한다. fixture 통과만으로 외부 환경을 승인하지 않는다.
