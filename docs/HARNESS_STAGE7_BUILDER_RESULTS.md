# 7단계 재실행 전 구현과 검증

2026-12-14 · `codex/stage7-debug-usage` · 시작 `9657332` · [인수 기준](HARNESS_STAGE7_EXECUTION_DECISIONS.md) · [첫 순환 관측](HARNESS_STAGE7_FIRST_LOOP_REVIEW.md)

이 문서는 모의 CLI와 임시 저장소를 사용한 개발 근거다. 운영 설치본, 활성 정책, 사용자 작업공간과 실제 원격은 변경하지 않았다. 다음 자기 개발 순환과 소유자 관찰은 별도다.

## 변경과 직접 검사

| 구간 | 변경 | 대조한 근거 |
|---|---|---|
| 선택과 활성화 | `71a0bdb`에서 명시 ID의 역할 제한을 제거하고 자동 추천과 분리했다. 직접 활성화와 게시 활성화 모두 같은 트랜잭션에서 유효 조합을 검사한다. 이전 번들은 저장된 버전대로 검증한다. | TestSelectionKeepsRequiredContentAndImmutableReferences, 컴파일과 게시 관련 지정 검사 |
| 관리형 전달 | `eafb32e`, `d4815bc`에서 역할별 관리 여부, 입력 템플릿, 번들, 스키마와 본문 해시를 고정한다. 배정 전에 최초 입력과 필수 응답을 합산한다. | TestInputFreezesContractSkillsAndRequestedSettingsWithoutInventingObservedModel, TestDeliveryReplayAndBudget, TestManagedGuideUsesCurrentAttemptSnapshotAndRevokesAccess |
| 제출과 인수 | 같은 시도에서 인증한 guide와 submit 접수, 보고서 참조를 대조한다. CLI 결과만으로 작업이나 평가를 인수하지 않는다. | TestRequiredMCPFileOnly, TestDaemonManagedAdvisoryCheckKeepsFormalValidationAndCleansCapture, TestDaemonManagedMCPCodeJourney |
| 계측과 종료 | `08fddae`, `b440c81`, `e7f9e77`에서 잠정 이벤트와 검증 합계, 중단된 출력과 정상 종료, 모델별 실행 시간과 제출 후 지연을 구분한다. | TestStreamingUsageNeedsCompleteFrame, TestManagedMCPUsageEmissionBoundary, TestEvaluatorCanFlushUsageWithoutRenewingAuthority, TestReviewReopenedManagerRecoversOnlyMatchingPartialIdentity, TestWindowStopExcludedFromNormalLatency |
| 회수 | `1605d59`, `19aef2b`에서 경로와 전용 마커, 디렉터리 장치·inode, Git 등록과 OID를 대조한다. | TestOwnedRetirementWithIgnoredDependencies에서 2,097,152바이트 무시 파일이 있던 트리 제거 후 경로와 등록이 사라졌다. TestRetirementRemovesOnlyOwnedCleanWorktreeAndRetainsUnmergedBranch에서 미보존 변경·다른 소유자·재생성 경로를 거부했다. |
| 처분과 복구 | `b290b29`, `0b5d6b2`, `57a62ae`에서 처분 의도, 별도 소스 체크포인트, 승인한 보관·복구를 연결했다. | TestDisposableSourceCheckpoint, TestGuideCheckpointHistory, TestPauseCheckpointPublicationAndRecovery, TestCancelWithoutPaths, TestFinalizationPreservesBeforeDeletingAndKeepsUnmergedBranch의 failed와 cancelled |
| 정적 검사 | `f918cc7`에서 복잡도 한도를 넘은 함수 5개의 책임을 나누고 CLI 확인 필드를 제한했다. | 정적 검사와 저장소 경계 검사 통과 |

## 다음 독립 검사에서 볼 지점

### 실행과 계측

- 역할 설정의 `require_mcp`를 각 사용처에서 확인한다. 새 번들의 관리형 입력에는 사용자 요청, 역할, 대상, 요구, 진행 근거, 스킬 ID와 번들 식별자를 전달한다. `rd_guide`는 본문과 보고 규격을 준다. 본문 수신이나 모델의 이해를 서버 기록만으로 증명할 수 없다. 셸 실행 전 읽기를 강제하는 별도 권한 개방 절차도 없다.
- `rd_read`의 reference는 고정 번들의 경로와 UTF-8 경계에 맞는 바이트 범위만 허용한다. skill은 ID와 이유가 필요하며 같은 스냅샷에서 검사한다. 동일 명령 재전송은 추가 사용 가능 분량을 줄이지 않고 전송 바이트에 포함한다. 다른 명령으로 재열람하면 잔여 분량을 사용한다. 실제 전송 시도는 events의 mcp.guide와 mcp.read에 남는다.
- 구현자가 중간 커밋과 최종 커밋을 만든 모의 여정에서 작업자와 A/B의 개별 접수, 최종 후보 검사, 범위 읽기와 재전송, 번들 바꿔치기 거부를 대조했다. 3개 호출의 모의 입력 합계는 36이었다. 검증 결과를 다른 OID에 이전하지 않는다.
- read의 resource_type을 calls로 지정한다. timeline의 provisional은 합계에 더하지 않는다. 모델별 통계는 요청 모델로 묶고 관측 모델·추론 등급은 확인된 호출에만 표시한다. 제출 후 지연은 접수부터 프로세스 종료 확인까지의 관측치다. 비용 미상은 0으로 환산하지 않는다. 실제 모델별 비용·지연 수치는 이번 시험으로 얻을 수 없다.
- 읽기 전용 평가에만 최대 120초를 허용한다. 전체 기한의 관리 여유, 취소와 종료 절차가 우선한다. 20초 이후와 120초 경계는 제어된 시각으로 확인했다. 정상 출력, 유실, 제출 전후 이벤트는 별도 모의 CLI로 확인했다. 미완성 출력은 종료 코드나 토큰을 추정하지 않는다.

### 소유자 제어와 체크포인트

인증한 소유자는 `rd-harness run <action> --request <file>`로 요청한다. v2 요청은 schema_version, run_id를 포함한다. version은 새 처분 또는 재개·게시 시 읽은 현재 Run 버전이다.

| action | 처리 |
|---|---|
| cancel | 변경 보관이 기본이다. 과거에 처분 지시가 없던 종료 기록을 일괄 삭제하지 않는다. |
| cancel_discard | 해당 Run의 전용 트리에만 변경·미추적·무시 파일 폐기를 승인한다. 하위 Run은 별도 보관한다. |
| cancel_archive, pause | 실행을 정지하고 작업 공간을 회수한다. 필요한 소스는 승인된 기준 OID를 부모로 한 별도 커밋에 고정한다. 변경 없는 일반 취소에는 새 커밋이 필요 없다. |
| checkpoint | 저장된 처분 결과를 읽는다. 저장 전에는 요청 의도만 보일 수 있다. 정리 결과는 status도 확인한다. |
| publish_checkpoint | sync 필드에 command_id, expected_run_version, remote_id, candidate_oid, reason을 지정한다. candidate_oid는 이 요청에서 보관 OID를 가리킨다. 검증 PASS와 관계없다. |
| resume_checkpoint | 로컬 참조에서 새 detached 트리를 만든다. 로컬 참조가 없으면 게시가 검증된 동일 원격·OID를 sync 필드로 명시 승인해야 한다. 기존 Run은 종료 상태와 과거 이력을 유지한다. |

보관 대상은 `refs/heads/codex/checkpoints/<run_id>`다. 임시 bare에서 별도 fetch와 연결성을 검사한다. 게시 전용 승인 없이 push하지 않는다. 발송 여부가 불명확하면 같은 요청은 관측만 수행한다. 원격 장애 시 로컬 체크포인트를 유지한다. 승인한 경로 밖 소스나 혼합된 스테이징 상태는 보관을 중단한다. 경로 기반 민감 파일 검사는 임의 파일 내용 전체에 대한 비밀 탐지 보증이 아니다.

가이드가 발견한 삭제된 .env의 중간 이력 유출은 기준 커밋에서 직접 파생한 보관 전용 트리로 교정했다. 이전 형식도 게시 직전 부모와 최종 경로를 확인한다. 통합 대기 중인 성공 후보의 보존과 브랜치 제거 정책은 계속 별도로 적용한다.

재개는 소스 복원까지 수행한다. 이전 AI 세션이나 검증 판정을 재사용하거나 새 모델 실행을 자동 승인하지 않는다. 복원된 트리와 재생성한 참조는 소유자가 다음 사용·통합·만료 여부를 정할 때까지 유지한다. 원격 자동 삭제, 공유 Git 객체 회수량, 실제 운영 전환은 이번 결과에 포함하지 않는다.

## 검증 범위와 판정

- 활성 조합의 양방향 변경을 TestEffectiveActivationRollsBackBothDirections로 대조했다. planner 메타데이터의 base를 명시 선택한 뒤 전역 스냅샷에서 base를 빼거나 프로젝트 평가자 B의 예산을 1바이트로 줄이면 두 종류 모두 기존 참조와 세대 1을 유지했다.
- TestPendingHostTiming에서 채팅 호스트가 반환하기 전 예약 행에 합계 이벤트만 관측되고 확정 입력은 비어 있었다. 같은 외부 키로 두 번 요청한 결과는 실제 모의 호출 1회, 확정 입력 17이었다. 호스트의 시각 기록은 승인 버전을 소비하지 않는다.
- 로컬 참조가 사라진 재개는 검증된 게시 기록과 별도 읽기 승인을 모두 요구한다. ae4e356에서 원격 복구 검증과 게시 기록 저장을 마친 최초 요청만 로컬 참조를 정리한다. 복원 뒤 게시 요청을 재전송해도 복원 참조는 유지됐다. 게시 기록 저장 직후 중단되거나 참조가 사용 중이면 로컬 참조가 남을 수 있다. 원격 만료는 수동이다. 회수량은 전용 트리의 파일 크기 기준이며 디스크의 실제 여유 공간 증가는 측정하지 않았다.

### 검사 로그

로그 디렉터리는 작업 호스트의 `~/.dev-automation/stage7/`이다.

| 대상 | 명령과 결과 | 파일 |
|---|---|---|
| e7f9e77 | `bash scripts/verify-go.sh full` 1회, 정적 검사 cyclop 5건으로 종료 1 | full-e7f9e77.log |
| f918cc7 | 중단된 static부터 test(전체 race), build, fuzz, smoke 순으로 이어서 수행. 각각 종료 0 | continue-f918cc7.log |
| 451362c, 7e97dcf | 채팅 호스트와 활성 조합 보강 후 integration, localexec, domain 지정 race 통과 | host-final.log |
| ae4e356 | workspace의 TestGuideCheckpointHistory와 TestPauseCheckpointPublicationAndRecovery 지정 race 통과. 후속 변경 6개 패키지 lint 0건 | publish-final.log, partial-lint.log |

최종 소스 전체에 full을 반복하지 않았다. 빌더의 격리 개발 검사는 여기서 마친다. 가이드의 독립 대조와 소유자가 관찰하는 다음 순환, 검토·통합 후 새 빌드의 실제 사용 확인은 남아 있다.
