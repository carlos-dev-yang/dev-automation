# 실행 결과 원장

2026-12-10. `go test -json -count=1 <정확한 package> -run <정확한 selector>` 실행. `tc05`만 race. 전체 `./...` 실행 없음. 아래는 외부 runtime의 Go JSON 로그 요약이며, 최초 실패도 보존한다. 동일 테스트의 후속 통과는 이전 실패를 지우지 않는다.

기존 근거 표42개 테스트는 모두 실행/최종 PASS. 추가 시나리오/반례 포함 고유 top-level PASS56개, 신규 MCP 코드 여정1개는 FAIL/중단이다. 함수 수는 TC 전체 통과 수가 아니다.

원본 경로: `/tmp/harness-acceptance-20261210/`. 임시 DB/작업공간은 Go 테스트 종료 시 회수됨. 상세 명령은 같은 경로의 `index.jsonl`(TC01 최초 두 명령은 Go JSON 원본), 결과 해석은 [REPORT.md](REPORT.md).

| 로그 | 명령 결과 | 초 | 통과 top-level 테스트 | SHA-256 |
|---|---|---:|---:|---|
| `tc01-app.jsonl` | PASS | 4.529 | 1 | `bde258cd5ec1109eaf0327922151b7cdeb68255cd562c58cd2a56887d80c451e` |
| `tc01-intake.jsonl` | PASS | 0.453 | 2 | `9fbab5040daca355fb8ba8986640a240c15efd8f665f9f04e1f167c56982f1c0` |
| `tc01-mcp-and-advisory.jsonl` | PASS | 17.194 | 2 | `d7c9eb23c1b95cbcddf2a0db00aebaef9e9593de1fca1e71d0c0004c78b37abd` |
| `tc01-source.jsonl` | PASS | 2.081 | 2 | `fe6162e469afb9f3e04d977b8385e09893e14b1628046b034ac6a21125775752` |
| `tc01-view.jsonl` | PASS | 5.144 | 1 | `2c6488a63527792f145d8251dc90c7fd0178af093e97cc20a57bc307a9e25314` |
| `tc02-document.jsonl` | PASS | 20.461 | 1 | `e999d569afe5b0d4dd3273c3eaf13908ec4c58232f09a3ddc0c11850c3844aeb` |
| `tc02-evidence.jsonl` | PASS | 0.792 | 3 | `2f4283a61b3a609ca8886acc63278ca11f23d9ac94882063f01213c010a45b6c` |
| `tc02-mcp-diagnosis.jsonl` | FAIL | 36.610 | 0 | `9e771d912cc48e546a9d9763643520206659bea47a47af81326bc512bc355afd` |
| `tc02-mcp-fixed.jsonl` | FAIL | 11.291 | 0 | `52783a58e10dc4b16f43158d0960f8d6f064107e26b4dedc46f84f0b6a3ca7c2` |
| `tc02-mcp-green.jsonl` | FAIL | 9.573 | 0 | `1066f3a21d9c322d9101b1fa568b5bccf97bc7bfb840c4d8afd93023f806ddb1` |
| `tc02-mcp-red.jsonl` | FAIL | 7.236 | 0 | `ff49ce87fb274270a81ab99d42d6693461a85d9c4659b3778d8f4a0fc9d8e86d` |
| `tc02-usage-contract.jsonl` | PASS | 0.103 | 1 | `2c7dc18223096d9b363b89ccf58c729e2a3f6a7c9186641a5d4140810e564af1` |
| `tc03-development.jsonl` | FAIL | 60.374 | 0 | `54d7688aaed406d916f909fb56cf640a3bfb985edde650fd6808e43de5ec6f46` |
| `tc03-diagnosis.jsonl` | PASS | 28.942 | 1 | `cd87b00e1a091c1d0f2cf45e7ffd47e35a590594e627f72927ff2c406cfe37b9` |
| `tc03-limits.jsonl` | PASS | 2.080 | 2 | `4e090fd480e887f4b550e52b60e7df7125b6a0104fb38c8ee3cdfe4d7886f0ae` |
| `tc04.jsonl` | PASS | 0.413 | 4 | `22c7b4d171c36ede53703728e2b5b71193553a4a808ed901fbd7c520c6fe891f` |
| `tc05.jsonl` | PASS | 2.695 | 3 | `835a2562e590cff485977a45aeb619a6163a64b459248af745694ee61d4bee89` |
| `tc06-goals.jsonl` | PASS | 0.924 | 4 | `955aaf52816cdab49f6d4636c9ebb6ca42b1876fccb7052e9e23006ccb5da5ab` |
| `tc06-sync.jsonl` | PASS | 20.174 | 2 | `f1edac4cafc5a3abe9e653f80ae94904dfc30735f798c748bb7b5bc6c796bfe5` |
| `tc07-preservation.jsonl` | PASS | 18.124 | 2 | `9d3bf26248fb28408feac89acfa535ed9ad229690c903ae65fb9588264251cdf` |
| `tc07-recovery.jsonl` | PASS | 0.424 | 3 | `e2246a2fb7be6975c69f8fe97a34c9c683fdaaf08e3846fce1d24e96879ef340` |
| `tc08-collector-publication.jsonl` | PASS | 1.644 | 2 | `6983dc94340209ca25a1cb705661bffbb7582a54e556148651e29f3a6099ffc4` |
| `tc08-hold.jsonl` | PASS | 0.327 | 1 | `14b8877bc7456dace07ca88b234b453f50316e682aa4bcab25139ece40933eef` |
| `tc08-improvement.jsonl` | PASS | 27.434 | 1 | `3952955a022893069134edd9556d50b36f4ec1d69ac7862c79b8ab6228a81541` |
| `tc08-negative.jsonl` | PASS | 0.265 | 4 | `478ee2267a6d79326ffb19a340750bf2c47a0586d67f6ac86409df08cc70c9c8` |
| `tc08-tc09-completion-fixed.jsonl` | PASS | 1.493 | 2 | `7f9b568431ad0bd524a85a6a1f085d706a95b230b38489d59ca8d87bb3bd2d94` |
| `tc08-tc09-completion.jsonl` | FAIL | 0.000 | 0 | `89ab886bdd4ceeff6bb53c1b23a6085ca18fc517653ffada5e9831259336dfb3` |
| `tc09-control.jsonl` | PASS | 0.523 | 5 | `c1ce12612f0f3389b54794c405553321345a44314870e6f219195e3036acbe74` |
| `tc09-daemon.jsonl` | PASS | 3.045 | 3 | `69182f83dd11229c0a60563a160ca2a2c03cdbb63b6343d8fa93308dbad8ee4a` |
| `tc10-observation.jsonl` | PASS | 0.262 | 1 | `e539d6d8fc5596df2853e59d770ffc0de3835fb25cf81306c81e3084f08d6958` |
| `tc10-pinning.jsonl` | PASS | 0.282 | 1 | `118e2110337c67080061a08386ed7e4741063710a3956fed7c3d9e88aa6f1801` |
| `tc10-planning.jsonl` | PASS | 1.173 | 3 | `3f441e3e7c91bd2ba6b00b5d133c0088db2153aa0ad65fa797cdcf425af8e3c1` |

## 실행된 테스트의 최종 관측

숫자는 중복 실행을 제외한 함수 단위이며 TC 전체 통과 수가 아니다. 서로 다른 subtest·fixture를 하나의 연결 여정으로 합산하지 않는다.

- PASS `internal/adapters/localexec/TestObservedConditionsRequireEnabledUniqueTopLevelProviderEvent` — `tc10-observation.jsonl`
- PASS `internal/adapters/localexec/TestUsageAcceptsOnlyOneUnambiguousProviderTotal` — `tc02-usage-contract.jsonl`
- PASS `internal/adapters/workspace/TestFinalizationPreservesBeforeDeletingAndKeepsUnmergedBranch` — `tc07-preservation.jsonl`
- PASS `internal/adapters/workspace/TestResultPreservationOwnsScratchAndPersistsRestorableBundle` — `tc07-preservation.jsonl`
- PASS `internal/adapters/workspace/TestStableViewPinsSourceAndReusesOneDetachedSpace` — `tc01-view.jsonl`
- PASS `internal/app/TestDaemonAcceptsPlansExecutesAndCleansInquiryThroughHTTP` — `tc01-app.jsonl`
- PASS `internal/app/TestDaemonChannelPollingIsOptionalAndSuspensionKeepsHTTPAvailable` — `tc09-daemon.jsonl`
- PASS `internal/app/TestDaemonChannelRejectionProducesOneReplyWithoutRun` — `tc09-daemon.jsonl`
- PASS `internal/app/TestDaemonCompletesInitialSyncedGoalThroughApproval` — `tc06-sync.jsonl`
- PASS `internal/app/TestDaemonDevelopsRepairsAndIntegratesTwoSlicesThroughHTTP` — `tc03-diagnosis.jsonl`
- PASS `internal/app/TestDaemonImprovementCandidateValidatesAndChargesParentWithoutPublishing` — `tc08-improvement.jsonl`
- PASS `internal/app/TestDaemonManagedAdvisoryCheckKeepsFormalValidationAndCleansCapture` — `tc01-mcp-and-advisory.jsonl`
- FAIL `internal/app/TestDaemonManagedMCPCodeJourney` — `tc02-mcp-fixed.jsonl`
- PASS `internal/app/TestDaemonManagedMCPGuideSubmitAndCleanup` — `tc01-mcp-and-advisory.jsonl`
- PASS `internal/app/TestDaemonNotificationsAreOptionalAndFailureKeepsHTTPAvailable` — `tc09-daemon.jsonl`
- PASS `internal/app/TestDaemonSyncsOnlyExplicitValidatedCandidate` — `tc06-sync.jsonl`
- PASS `internal/app/TestDaemonVerifiesAndRetiresChangesThroughHTTP` — `tc02-document.jsonl`
- PASS `internal/domain/TestPublicationRequiresExactReviewedImprovementAndComparableReplay` — `tc08-negative.jsonl`
- PASS `internal/domain/TestReplayBudgetsDoNotTreatUnknownCostAsZeroOrOverrideQuality` — `tc08-negative.jsonl`
- PASS `internal/domain/TestReplayCannotAbsorbIndeterminateVerdictsIntoTolerance` — `tc08-negative.jsonl`
- PASS `internal/domain/TestReplayCannotPoolUnknownConditionsOrIncompleteEvidence` — `tc08-negative.jsonl`
- PASS `internal/integration/TestAcceptanceAndMergeRetryRevalidateFrozenAuthorityBeforeDispatch` — `tc06-goals.jsonl`
- PASS `internal/integration/TestAnswerDuringCleanupFailureIsRetainedUntilCollectionRecovers` — `tc04.jsonl`
- PASS `internal/integration/TestBudgetResumeKeepsWorkAndRequiresEntireNextAllocation` — `tc04.jsonl`
- PASS `internal/integration/TestCandidateRequiresRealEvidenceAndCurrentCollectedAttempt` — `tc02-evidence.jsonl`
- PASS `internal/integration/TestChannelDeliverySingleDispatchSurvivesRestartAndDoesNotRepeatUnknown` — `tc09-control.jsonl`
- PASS `internal/integration/TestChannelIntakeKeepsOneRunAndOriginalEnvelopeAcrossReplayAndRestart` — `tc01-intake.jsonl`
- PASS `internal/integration/TestChannelJourneyQuestionAnswerValidationAndResult` — `tc08-tc09-completion-fixed.jsonl`
- PASS `internal/integration/TestChannelPollAnswersOnlyExactDecisionAndKeepsOneAttempt` — `tc09-control.jsonl`
- PASS `internal/integration/TestChannelPollRefusesStaleTargetThenAppliesExactCancel` — `tc09-control.jsonl`
- PASS `internal/integration/TestChildBudgetSettlementAndEvaluatorPairAreAtomicAcrossParent` — `tc04.jsonl`
- PASS `internal/integration/TestClaimAtomicallyOwnsWorkspaceBudgetAndStart` — `tc05.jsonl`
- PASS `internal/integration/TestCleanupRetryCannotReissueAnUnknownRemoval` — `tc07-recovery.jsonl`
- PASS `internal/integration/TestCleanupRetryGrantsBoundedCapacityWithoutErasingFailureHistory` — `tc07-recovery.jsonl`
- PASS `internal/integration/TestConfirmedSkillCauseStopsSourceWorkUntilExplicitReviewResume` — `tc08-hold.jsonl`
- PASS `internal/integration/TestDecisionReceiptSurvivesRevokeAndResumesSameRun` — `tc04.jsonl`
- PASS `internal/integration/TestDriverCancelRacingStartDoesNotLoseCleanup` — `tc05.jsonl`
- PASS `internal/integration/TestDriverRestartObservesSpawnGapInsteadOfStartingAgain` — `tc05.jsonl`
- PASS `internal/integration/TestDurableIntakePreservesRequestAndRejectsConflictingReplay` — `tc01-intake.jsonl`
- PASS `internal/integration/TestFinalizationRecoversRemovalBeforeDatabaseCommit` — `tc07-recovery.jsonl`
- PASS `internal/integration/TestIncompleteSubmissionFinalizationLimitPersists` — `tc02-evidence.jsonl`
- PASS `internal/integration/TestNaturalQuestionAndConfirmedWorkUseSameChannelIntake` — `tc09-control.jsonl`
- PASS `internal/integration/TestObservedRemoteMergeConfirmsExactResultWithoutRewritingGoal` — `tc06-goals.jsonl`
- PASS `internal/integration/TestPlanningRetryPreservesFailureAndBudgetAndStopsAfterThreeRevisions` — `tc03-limits.jsonl`
- PASS `internal/integration/TestPublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources` — `tc08-tc09-completion-fixed.jsonl`
- PASS `internal/integration/TestQuestionNotificationSurvivesLaterWaitEventAndAnswerResumesSameRun` — `tc09-control.jsonl`
- PASS `internal/integration/TestRecoveryClaimsCountIssuedWorkAcrossRevisionsAndRestarts` — `tc03-limits.jsonl`
- PASS `internal/integration/TestRemoteGoalsKeepOriginalRunUntilTheirEvidenceExists` — `tc06-goals.jsonl`
- PASS `internal/integration/TestRemoteRetryRequiresConfirmedFailureAndNewApprovalWithinPersistentLimit` — `tc06-goals.jsonl`
- PASS `internal/integration/TestReplayExecutionUsesCommonIntakeAndFrozenBoundedSlots` — `tc08-collector-publication.jsonl`
- PASS `internal/integration/TestTrustActivationRequiresAuthorityCASAndKeepsExistingRunPinned` — `tc10-pinning.jsonl`
- PASS `internal/integration/TestVerificationBatchWaitsForChecksAndBothCollectedEvaluators` — `tc02-evidence.jsonl`
- PASS `internal/planning/TestAutomaticInquiryPlanningReusesPreparedSourceWithoutReclassificationCall` — `tc01-source.jsonl`
- PASS `internal/planning/TestCompiledPlanRestoresOriginalRequestAndRefusesPolicyOrSourceSubstitution` — `tc10-planning.jsonl`
- PASS `internal/planning/TestDevelopmentCompilerFreezesPlanningPhaseAndPreservesStagePolicies` — `tc10-planning.jsonl`
- PASS `internal/planning/TestInquirySourceIsPinnedInPlanPromptAndManifest` — `tc01-source.jsonl`
- PASS `internal/planning/TestMissingSourceAndUnsupportedRoleCapabilityBlockRealInput` — `tc10-planning.jsonl`
