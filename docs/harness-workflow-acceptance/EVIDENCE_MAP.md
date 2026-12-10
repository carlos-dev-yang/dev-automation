# 기존 검증 근거와 인수 공백

[오버뷰](README.md) · [TC 본문](SCENARIOS.md)

기준 코드는 `52f7ecf`, 기존 결과는 [완료 보고서](../HARNESS_R1_R6_COMPLETION_REPORT.md)와 [이벤트 로그](../HARNESS_R1_R6_IMPLEMENTATION_LOG.md)를 따른다. 이번 작업은 아래 함수 존재/연결과 대표 assertion을 정적으로 대조했으며 테스트를 다시 실행하지 않았다. 전체 race의 app 실패1건은 국소 교정 결과로 구분되어 있다. **테스트 존재 ≠ 이번 TC 전체 PASS**다.

## 1. 대표 근거

각 묶음은 한 번에 모두 실행하라는 목록이 아니다. 변경/미검증 경계에 해당하는 것만 선택한다. 아래 테스트들은 주로 실제 SQLite/Git/daemon에 제한된 fixture provider를 조합한다. P/R의 모델 품질·서버 보호 인수는 대신하지 못한다.

| 근거 | TC | 정확한 package / 기존 테스트 | 확인 범위와 한계 |
|---|---|---|---|
| E01 | 01/09 | `./internal/integration`<br>[TestDurableIntakePreservesRequestAndRejectsConflictingReplay](../../harness/internal/integration/intake_test.go)<br>[TestChannelIntakeKeepsOneRunAndOriginalEnvelopeAcrossReplayAndRestart](../../harness/internal/integration/channel_intake_test.go) | 접수/원문/멱등 경계. 서로 다른 전송 source를 무조건 한 요청으로 합치는 검증은 아님. |
| E02 | 01 | `./internal/app`<br>[TestDaemonAcceptsPlansExecutesAndCleansInquiryThroughHTTP](../../harness/internal/app/automatic_test.go) | 실제 daemon/process/조회/결과·정리. fixture 모델이므로 실제 답변 품질 미검증. |
| E03 | 02 | `./internal/app`<br>[TestDaemonManagedMCPGuideSubmitAndCleanup](../../harness/internal/app/automatic_test.go)<br>[TestDaemonVerifiesAndRetiresChangesThroughHTTP](../../harness/internal/app/automatic_test.go) | managed MCP는 inquiry 여정, quick-code/quick-document는 별도 HTTP 여정이다. 둘을 합쳐 MCP 변경 작업 E2E PASS로 간주하지 않음. 새 admin tool의 MCP 노출도 아님. |
| E04 | 02 | `./internal/integration`<br>[TestVerificationBatchWaitsForChecksAndBothCollectedEvaluators](../../harness/internal/integration/verification_test.go)<br>[TestCandidateRequiresRealEvidenceAndCurrentCollectedAttempt](../../harness/internal/integration/candidate_test.go)<br>[TestIncompleteSubmissionFinalizationLimitPersists](../../harness/internal/integration/candidate_test.go) | 수락/필수 증거/마무리 한도 반례. 독립 모델의 의미적 평가 품질은 별도. |
| E05 | 03 | `./internal/app`<br>[TestDaemonDevelopsRepairsAndIntegratesTwoSlicesThroughHTTP](../../harness/internal/app/development_test.go) | 실제 두 Slice의 실패·국소 복구·최종 판정·통합/정리 연결. 52f7ecf 교정 후 지정 race35.123초 근거. |
| E06 | 03 | `./internal/integration`<br>[TestPlanningRetryPreservesFailureAndBudgetAndStopsAfterThreeRevisions](../../harness/internal/integration/planning_retry_test.go)<br>[TestRecoveryClaimsCountIssuedWorkAcrossRevisionsAndRestarts](../../harness/internal/integration/recovery_budget_test.go) | 계획/복구의 서로 다른 한도 및 재시작 보존. 실제 실패 Prompt는 planning/planning_retry_test.go에서 추가 확인. |
| E07 | 04 | `./internal/integration`<br>[TestDecisionReceiptSurvivesRevokeAndResumesSameRun](../../harness/internal/integration/submission_test.go)<br>[TestAnswerDuringCleanupFailureIsRetainedUntilCollectionRecovers](../../harness/internal/integration/submission_test.go) | dirty 질문 receipt·답변 보존·같은 Run 재개. 실제 채팅 송수신은 포함하지 않음. |
| E08 | 04 | `./internal/integration`<br>[TestBudgetResumeKeepsWorkAndRequiresEntireNextAllocation](../../harness/internal/integration/budget_resume_test.go)<br>[TestChildBudgetSettlementAndEvaluatorPairAreAtomicAcrossParent](../../harness/internal/integration/child_budget_test.go) | 누적 예산과 부모/평가 pair 원자성. 비용 unknown을 실제 금액으로 추정하지 않음. |
| E09 | 05 | `./internal/integration`<br>[TestClaimAtomicallyOwnsWorkspaceBudgetAndStart](../../harness/internal/integration/claim_test.go)<br>[TestDriverRestartObservesSpawnGapInsteadOfStartingAgain](../../harness/internal/integration/driver_test.go)<br>[TestDriverCancelRacingStartDoesNotLoseCleanup](../../harness/internal/integration/driver_test.go) | 경쟁 발급·spawn gap·취소의 직접 경계. 모든 OS 이탈 프로세스 종료를 증명하지 않음. |
| E10 | 06 | `./internal/integration`<br>[TestRemoteGoalsKeepOriginalRunUntilTheirEvidenceExists](../../harness/internal/integration/remote_goal_test.go)<br>[TestRemoteRetryRequiresConfirmedFailureAndNewApprovalWithinPersistentLimit](../../harness/internal/integration/remote_retry_test.go)<br>[TestAcceptanceAndMergeRetryRevalidateFrozenAuthorityBeforeDispatch](../../harness/internal/integration/remote_retry_test.go)<br>[TestObservedRemoteMergeConfirmsExactResultWithoutRewritingGoal](../../harness/internal/integration/remote_merge_test.go) | 원격 목표·재승인·실제 결과 연결의 provider fixture 근거. 서버 보호 운영 인수 아님. |
| E11 | 06 | `./internal/app`<br>[TestDaemonSyncsOnlyExplicitValidatedCandidate](../../harness/internal/app/sync_test.go)<br>[TestDaemonCompletesInitialSyncedGoalThroughApproval](../../harness/internal/app/sync_test.go) | 로컬 Git 원격을 사용하는 daemon 접수/전송 경로. 실제 GitHub PR 전체 여정과 구분. |
| E12 | 07 | `./internal/adapters/workspace`<br>[TestFinalizationPreservesBeforeDeletingAndKeepsUnmergedBranch](../../harness/internal/adapters/workspace/finalization_test.go)<br>[TestResultPreservationOwnsScratchAndPersistsRestorableBundle](../../harness/internal/adapters/workspace/preservation_test.go) | 실제 filesystem/Git 보존·worktree/branch 삭제 조건·bundle 복원. Docker 미지원. |
| E13 | 08 | `./internal/integration`<br>[TestReplayExecutionUsesCommonIntakeAndFrozenBoundedSlots](../../harness/internal/integration/replay_execution_test.go) | 공통 child Run/실제 compiler/증거 collector, executor 관측은 fixture. publication까지 같은 실제 결과로 잇지 않음. |
| E14 | 08 | `./internal/integration`<br>[TestPublicationAdoptsOnlyReviewedCandidateAndPreservesInactiveSources](../../harness/internal/integration/publication_test.go)<br>[TestConfirmedSkillCauseStopsSourceWorkUntilExplicitReviewResume](../../harness/internal/integration/skill_review_test.go) | 발행/활성화/실제 compiler 재개와 skill hold. publication 테스트의 비교 완료 경계는 fixture. |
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

## 3. 준비 수준과 추가 확인

| TC | 지금 사용 가능한 근거 | 전체 인수를 위해 추가로 필요한 것 | 현재 TC 판정 |
|---|---|---|---|
| 01 | E01/E02, source 고정·조회 공간 테스트 | 원문/첨부가 실제 입력까지 전달되는 하나의 여정 증거, 실제 provider 답변 정확성 | NOT RUN |
| 02 | E03/E04, 승인 snapshot/skill 선택 경계 | managed MCP를 통한 변경 작업·독립 평가를 하나로 연결한 여정 결과(기존 MCP fixture는 inquiry) | NOT RUN |
| 03 | E05/E06, 실패 Prompt/예산 경계 | 대표 프로젝트의 인수 조건·검사 범위/비용 설정 후 같은 시나리오 적용. 기존 fixture는 강한 연결 근거로 재사용 | NOT RUN |
| 04 | E07/E08 | 실제 사용자 답변과 budget 결정을 채널/실행으로 연결한 관측. 제품 두 종류 wait를 합쳐 버리지 않음 | NOT RUN |
| 05 | E09와 OS lifecycle 경계 | 선택 provider의 stop/collect/restart 조건 확인. 일반 락/취소 테스트 전체 재작성 불필요 | NOT RUN |
| 06 | E10/E11, 실제 Git adapter/PR HTTP fixture | 승인된 실제 보호 저장소에서 exact candidate→PR→checks→merge 인수 | NOT RUN; R 환경 준비 필요 |
| 07 | E12/E20, 결과/후처리 원자성 | 대상 프로젝트의 자원 inventory·완료 후 실제 잔여물·복원 관측 | NOT RUN; Docker는 N/A |
| 08 | E13/E14/E15 각각의 경계 | collector의 실제 결과 ID를 publication→activation→원래 Run 재개로 그대로 잇는 연결 시나리오, P 환경의 관측 wrapper | NOT RUN; 코드/외부효과 Replay는 BLOCKED(미지원) |
| 09 | E16/E17와 delivery/answer 원장 | 테스트 채널에서 접수→질문→답→결과/취소의 연결된 대화, 발신 unknown 확인 | NOT RUN; R 환경 준비 필요 |
| 10 | E18/E19와 trust 활성화 CAS | 실제 지원 모델/설정 두 조합·동일 인수 기준·역할별 관측/비용 비교 | NOT RUN; P 환경 준비 필요 |

## 4. 추가 자동화의 우선순위

1. **TC-08 연결 공백:** 기존 Replay/Publication helper를 재사용하되 fake 비교 PASS를 넣지 않고 collector 결과를 그대로 넘긴다. 같은 시나리오 안에서 원래 Run 재개까지 확인한다. 지원되는 inquiry 사례부터 시작한다. 개발 코드 Replay를 지원한 것으로 꾸미지 않는다.
2. **TC-02 연결 공백:** 기존 managed MCP inquiry helper와 quick-code 여정을 같은 변경 작업으로 연결해 실제 skill 조회·제출·후보 검증을 확인한다. 별도 테스트 둘의 PASS를 연결된 PASS로 합산하지 않는다.
3. **실제 환경 인수:** 대표 프로젝트 하나에서 TC-01/03/06/07/09의 필요한 여정을 수행한다. 새 기능을 한꺼번에 구현하거나 모든 모델·채널 조합을 반복하지 않는다.
4. **실제 결함만 회귀로 보강:** 실패가 발생하면 그 요구/반례를 기존 단위 또는 연결 여정에 추가한다. 함수별·행별 테스트나 전면 재검증 횟수를 늘리는 방식으로 대응하지 않는다.

이 목록은 다음 작업의 준비안이다. 이번 작성에서 새 제품 기능/유료 호출/원격 PR·메시지 발송을 실행하지 않았다.
