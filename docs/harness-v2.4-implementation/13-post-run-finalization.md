# I13 — 완료 후 결과 보존·작업 자원 정리

[오버뷰](README.md) · P1 계약/fake, P2 로컬 정리, I07 머지 연계 · 선행 [I00](00-contracts.md)~[I03](03-execution-lifecycle.md), [I05](05-verification.md), [I07](07-git-integration.md)

## 1. 목적과 구조 경계

작업 완료 판정 뒤에 **후처리 effect**를 자동 등록한다. 결과·증거를 보존하고 Run 소유 worktree·로컬 작업 브랜치·임시 파일·실행 자원을 제거한다. 성공 경로의 기본값은 최종 머지 확인 후 자동 정리다. 사용자가 매번 청소 명령을 실행해야 하는 구조로 두지 않는다.

새 Run, AI 청소 에이전트, workflow Stage, 별도 큐·락·스케줄러를 추가하지 않는다. `internal/kernel/finalization.go`가 기존 SQLite effects/resources와 관리 effect dispatcher를 사용한다. Git/workspace/evidence 어댑터를 조합하고, 제거 여부는 결정론적 정책으로 판단한다. 모델 호출·골든셋 재실행은 없다.

두 종류의 정리를 구분한다.

| 구분 | 시점·조건 | 실패 영향 |
|---|---|---|
| execution cleanup | Attempt 종료·검증/Run terminal 이전. writer 종료, 필수 회수, 서버/자원 안전화 | 기존처럼 검증·완료 차단. 후처리로 미루지 않음 |
| post_run finalization | terminal 확정 뒤. 보존을 마친 작업 공간·브랜치·임시 자원 폐기 | 작업 결과는 유지, 후처리 blocked/재시도. 같은 Run을 active로 되돌리지 않음 |

Run의 done/failed/cancelled 의미와 A/B·머지 인수 조건은 바꾸지 않는다. 사용자 화면에는 **작업 결과**와 **후처리 상태**를 함께 제공한다. `done + finalization=blocked`를 ‘잔여물까지 모두 정리됨’으로 표시하지 않는다.

## 2. 생성 시 등록, 완료 시 트리거

Run 접수 시 자동 정리 정책 버전을 고정한다. 자원 생성 전 effect/resource에 Run·생성 operation·소유/공유 여부·위치/외부 식별·정리 단계·보존 정책을 기록하고 실제 생성 결과를 연결한다. 생성 후 핸들 기록 전 crash는 I03의 unknown/reconcile 경로로 확인한다. 디렉터리 이름이나 컨테이너 이름만으로 소유를 추정하지 않는다.

트리거는 다음과 같다.

1. Run terminal 전이와 **동일 tx**에서 `post_run_finalize:<run_id>`의 unique effect, 후처리 요약, event를 저장한다. wake-up 전달 실패만으로 정리가 누락되지 않는다.
2. `pr_ready` 등으로 이미 종료된 Run의 실제 merge를 나중에 관측하면 Integration 저장 tx에서 같은 후처리 기록의 재평가를 예약한다. Run을 재실행하거나 goal을 소급 변경하지 않는다.
3. 참조 해제·보존/폐기 결정·정리 재시도 명령도 같은 기록을 깨운다. 중복 알림으로 두 정리 작업을 만들지 않는다.
4. daemon 시작 시 terminal Run의 미완료 후처리와 resources를 조회한다. 정상 경로의 terminal에는 후처리 기록이 반드시 있다. import/구버전 자료에서 누락이 발견되면 소유 근거가 있는 기록만 보충하고 임의 경로를 추정 삭제하지 않는다.

각 tx는 현재 효과 claim과 resource generation을 확인한다. 자동 완료 후 경로에서 terminal Run에 발급하는 효과는 등록된 정리/관측뿐이다. I07의 별도 owner 명령으로 승인한 로컬 반영은 독립된 action 의도이며 청소 trigger에서 발급하지 않고 Run goal/terminal 이력을 변경하지 않는다. 신규 작업 Attempt·push·merge를 청소 이름으로 발급할 수 없다.

## 3. 정리 대상과 보존 대상

| 자원 | 기본 처리 |
|---|---|
| Run worktree | 결과 보존·미사용 확인 후 제거. 물리 경로와 Git worktree 등록 모두 부재 확인 |
| Run 로컬 작업 브랜치 | 최종 Integration과 branch tip의 대응 확인 후 제거. stable/default/사용자 브랜치는 제외 |
| Run 임시 cwd·CLI 세션·중간 출력·소켓 | 필요한 결과를 runtime artifact로 확정한 뒤 제거 |
| 검사 서버·컨테이너 | execution cleanup에서 종료. 남은 종료된 객체·전용 네트워크/볼륨은 보존 확인 후 제거 |
| 입력·보고·판정·사용량·필수 로그·Git 재현 자료 | worktree 밖 runtime 저장소에 보존. 별도 명시적 보존 정책으로 관리 |
| stable_view·stable 브랜치·공유 캐시·공유 이미지/볼륨 | 프로젝트/공유 자산. Run 정리 대상 아님 |
| 원격 작업 브랜치·PR | 이번 로컬 정리 범위 밖. 별도 명시된 정책/권한 없이는 변경하지 않음 |

‘잔여물 없음’은 **Run 소유 일회성 자원이 모두 제거되고 필요한 결과는 관리되는 보존 저장소에 있는 상태**다. 결과와 증거까지 지우는 뜻이 아니다. 관리 목록의 모든 항목이 removed 또는 실제 부재 확인 상태여야 후처리 complete다. 보존 대기 중인 작업 브랜치를 목록에서 제외해 complete로 만들지 않는다. 공유/보존 자산의 구분과 근거는 처음부터 명시한다.

## 4. 실행 순서

```text
Run terminal / 늦은 merge 관측
  → durable 후처리 effect 등록·갱신
  → 대상 소유·미사용·현재 generation 확인, 해당 자원 retiring 예약
  → 결과·증거·필요 Git object를 runtime 보존 저장소에 확정
  → 종료된 실행 객체·전용 자원·불필요 임시 데이터 제거
  → worktree 제거 및 Git 등록/경로 부재 확인
  → 머지/폐기 근거가 있는 로컬 작업 브랜치 제거
  → 각 자원 재관측·잔여 목록 대조
  → finalization complete 또는 원인이 있는 blocked
```

독립 항목은 먼저 정리할 수 있다. 예를 들어 PR merge 대기 때문에 종료된 임시 컨테이너를 계속 보관하지 않는다. 다만 의존 순서는 지킨다. 볼륨을 사용하는 컨테이너를 먼저 종료/제거하고, branch를 사용하는 worktree를 먼저 해제한다. 자원별 성공을 저장해 하나의 실패로 이미 끝난 정리를 처음부터 반복하지 않는다.

작업 공간은 DB에서 retiring으로 예약한 뒤 삭제한다. 이 예약은 기존 Workspace 실행권의 관리 효과 소유이며 새로운 락이 아니다. `lifecycle=retiring/removed`인 공간은 새 실행 claim에서 제외한다. 물리 제거 후 기록은 tombstone으로 남겨 Run/증거 FK와 삭제 이력을 유지한다.

## 5. Git 결과를 잃지 않는 폐기

후처리 시작 시 저장소 identity·worktree 등록·canonical 경로·Run branch·expected tip·generation을 다시 확인한다. 소유가 달라졌거나 branch가 추가로 전진했으면 제거하지 않고 blocked다. 다른 Run의 진행·증거/복구 참조가 남아 있으면 먼저 독립 보존을 확보하거나 의존 참조가 해제될 때까지 보류한다.

Git OID 문자열만 DB에 남겨서는 재현 자료가 보존되지 않는다. 브랜치 제거 뒤 GC로 사라질 수 있는 candidate/progress/checkpoint 및 필요한 base object는 worktree 밖 runtime의 검증된 Git bundle 등 복원 가능한 자료로 확정한다. P2 기본은 Git bundle이며 파일 hash·포함 대상·복원 검증을 저장한다. 이미 동등한 보존 자료가 있으면 중복 생성하지 않는다. squash/rebase merge에서는 원래 후보 OID가 stable 이력에 없을 수 있으므로 이 보존이 특히 필요하다. 필수 evidence가 worktree 내부 경로만 가리키면 먼저 이전/확정하며, 실패하면 해당 파괴적 정리를 진행하지 않는다.

복구 execution revision이 있으면 현재 revision의 최종/인수 후보만 열거하지 않는다. immutable Recovery의 직접 부모 체인을 따라 부모 snapshot·원래 DevelopmentSource/경계·sequence·실제 실패 candidate와 같은 Run/workspace generation을 대조하고, 각 부모의 accepted mutable Step 후보와 고정 실패 OID도 RequiredObjects에 포함한다. 최초 base와 합쳐 정렬/중복 제거한 목록 전체를 독립 bare 복원에서 확인한 뒤 worktree를 제거한다. 부모 기록/실패 후보가 없거나 일치하지 않으면 보존 범위를 추정하지 않고 삭제 전 중단한다. ExpectedTip은 최종 revision의 실제 결과이며 과거 실패 OID로 바꾸지 않는다. 이 Git bundle은 Git object 재현 자료다. 기존 외부 evidence/SQLite의 입력·판정·이력 보존을 대신하는 전체 runtime export로 표시하지 않는다.

보존 어댑터의 private scratch도 생성 전 effect payload에 operation/path/owner token을 기록한다. worker에게 이 경로를 주지 않는다. bundle을 독립 bare 저장소에 복원하고 지정 OID를 확인한 뒤 bundle과 검증 manifest를 content-addressed evidence로 확정한다. scratch 삭제는 보존 영수증·원래 디렉터리 identity를 확인하며 정확한 bundle 파일과 어댑터가 생성한 restore.git 하위만 대상으로 한다. 임의 runtime cwd/worktree에 이 재귀 제거 권한을 적용하지 않는다. export/restore 중 crash로 자식 프로세스 종료가 불명확하면 scratch를 채택하거나 명령을 재발급하지 않고 보존 작업을 blocked로 남긴다. 이미 보존된 결과는 재사용하되 같은 경로의 새 자원은 제거하지 않는다.

worktree 제거 전 tracked/index/untracked 및 알려진 ignored 산출물을 확인한다. 최종 후보 이후 예상 밖 소스 변경·외부 사용자 데이터가 있으면 임의로 삭제하지 않는다. Run 소유로 등록한 빌드/캐시 산출물은 정리할 수 있지만 ignored라는 이유만으로 사용자 데이터를 같은 종류로 취급하지 않는다. 범위를 확인한 관리 worktree만 제거하며 저장소 전체 clean/prune, 임의 재귀 삭제로 실패를 우회하지 않는다.

브랜치 제거는 다음 조건을 모두 요구한다.

- 정확한 Run 소유 local ref이며 stable/기본/공유/다른 worktree 사용 branch가 아니다.
- 현재 tip이 정리 manifest의 expected tip과 같다. ref 삭제는 expected-old 조건을 적용해 확인 뒤 새 commit을 지우는 경합을 막는다.
- I07에서 확인한 최종 merge head/result의 실제 관계가 이 후보에 대응하거나, 별도 사용자 폐기 결정이 정확한 대상에 연결돼 있다.
- 재현·증거 보존과 다른 활성 참조의 안전성이 확인됐다.

단순 ancestry 검사 하나로 squash/rebase를 미머지라고 확정하거나, PR이 닫혔다는 이유로 머지됐다고 보지 않는다. 반대로 merge 확인 뒤 생성된 추가 commit은 자동 폐기하지 않는다. 무조건 강제 branch 삭제를 하지 않으며 위 조건을 검증한 좁은 ref 삭제만 허용한다. 자동 정리는 stable/원격 ref를 전진시키거나 force push하지 않는다.

### 확인된 통합과 브랜치 폐기 구현

`local-ff-v1`의 succeeded 기록이 후보·repository/common dir·등록 stable ref와 연결되면, 기존 후처리의 부모 관리 기한을 통합 관측 시점부터 최소 5분으로 연장하고 재평가를 예약한다. 통합 기록과 이 갱신은 같은 tx다. 기존 정리 실패 횟수나 완료 자원의 effect는 초기화하지 않는다. 부모가 아직 pending이면 최초 claim 정책을 그대로 쓴다.

`remove_branch:<resource>`는 `preserve_result`와 `remove_worktree` 성공 이후에만 발급한다. 검증된 bundle/복원 manifest, 현재 candidate와 Integration, 제거된 workspace의 generation을 확인하고 기존 resource는 branch까지 폐기될 때까지 retiring으로 남긴다. local FF의 Git adapter는 현재 stable이 그 후보를 포함하는지 재확인한다. 원격 확인은 별도의 `RemoteMergeObservation`을 사용하며 로컬 stable ancestry를 요구하지 않는다. 두 경로 모두 exact Run branch tip, 다른 worktree 사용 여부, 소유 marker를 재확인한다. 이후 expected-old ref 삭제와 실제 부재 관측을 수행하며 자원 removed·effect succeeded를 같은 tx에 기록한다. stable/사용자 checkout/원격 ref는 정리 대상이 아니다.

삭제 발송 전 소유 marker에 operation key를 남긴다. 해당 key가 이미 발송됐으면 같은 이름에 다시 삭제 명령을 보내지 않고 부재만 관측한다. 삭제 뒤 이름이 재사용됐거나 발송/재사용을 구분할 수 없으면 blocked다. 자동 retry나 일반 cleanup retry로 이 표식을 초기화하지 않는다. 별도 폐기 결정 없이 새 이름의 자원을 지우지 않는다. 삭제 성공 후 DB 실패는 같은 영수증·실제 부재·보존 증거로 복구한다. 원격 경로는 I07의 `remote-tree-v1` 실제 PR/result/tree/부모 관계 확인을 요구하며 local FF 기록을 조작해 대체하지 않는다. 후보가 로컬 stable에 없더라도 검증된 보존 자료와 원격 대응 증명이 있으면 해당 Run branch만 정리할 수 있다. 원격 결과를 로컬에 fetch하거나 stable을 이동하지 않는다. 지원 관계 밖의 rebase/새 base는 관측 이력을 남기고 branch를 보존한다. 이를 모든 squash/rebase 전략의 인수 완료라고 표시하지 않는다.

## 6. 완료 종류·실패·취소

| 상황 | 후처리 |
|---|---|
| merged, 실제 반영 확인 | 보존 완료 후 worktree·로컬 Run branch·임시 자원 자동 제거 |
| answer, 변경 작업 없음 | 임시 cwd/세션 제거, 답변·입력 보존; stable_view 유지 |
| validated/synced/pr_ready, 미머지 | 결과/재현 자료 보존 후 불필요 worktree·임시 자원 제거 가능. 작업 branch는 유지하고 awaiting_integration으로 표시 |
| failed/cancelled, 미보존 결과 | 실행 종료는 I03에서 처리. 안전한 임시 자원만 제거하고 결과/branch/worktree는 보존·폐기 결정 대기 |
| 종료 불명·소유 불명·증거 이전 실패 | 영향 자원 blocked. 작업 재실행이나 무조건 강제 삭제로 처리하지 않음 |

worktree 없는 `pr_ready` 결과에 새 수정 요청이 오면 종료된 Run을 다시 열지 않는다. 기존 결과를 참조하는 새 Run의 worktree를 만든다. 이미 진행 중인 Run의 needs_decision/quota 대기는 terminal이 아니므로 이 후처리 트리거 대상이 아니다.

후처리는 별도 유한 관리 기한과 자원별 재시도 한도를 가진다. 일시 오류의 자동 재시도는 자원별 기본 1회이며 backoff와 전체 관리 기한을 정책에 고정한다. 한도는 daemon 재시작으로 초기화하지 않는다. 한도 소진은 blocked와 필요한 행동을 남긴다. 정리 실패로 모델을 호출하거나 Run의 검증 PASS를 FAIL로 바꾸지 않는다. 사용자 재시도는 blocker 해소를 확인하며 대상을 넓히지 않는다. 미머지 결과의 폐기는 retry 권한과 다른 명시적 승인이다.

제거 호출 후 DB 기록 전 crash라면 먼저 실제 부재를 관측한다. 동일 소유 자원의 부재는 멱등 성공이지만 경로/이름이 새 자원으로 재사용됐으면 그 새 자원을 지우지 않는다. 외부 호출이 unknown이면 조회가 먼저이며 무조건 재호출하지 않는다.

## 7. 컨테이너 확장 계약

Docker를 초기 필수 의존성으로 추가하지 않는다. 이후 컨테이너 provider를 도입할 때 실행 기능과 이 정리 계약을 함께 구현해야 한다. 컨테이너 생성 전 Run/operation 소유 표식을 정하고, 생성 후 정확한 container ID·엔진 identity·전용 network/volume·mount와 cleanup policy를 resource에 저장한다. Docker를 사용하는 bootstrap/check provider에도 같은 조건을 적용한다.

종료 → 필요한 로그/산출물 회수 → container 제거 → 미사용 전용 network/volume 제거 → 부재 확인 순서다. bind mount 원본, 공유 volume/image/cache는 삭제하지 않는다. 호스트 전체 system prune/이름 prefix 일괄 삭제는 금지한다. 엔진 연결 실패·공유 여부 불명·다른 container가 사용하는 자원은 blocked다.

임의 shell로 생성돼 등록되지 않은 모든 호스트 자원을 자동 발견·정리한다고 주장하지 않는다. provider가 소유 범위를 관측/등록할 수 없으면 그 범위의 정리 보장은 unavailable로 표시한다. 실제 Docker 정리 지원은 소유 자원·외부/공유 자원 구분과 생성 중 crash를 검증한 후에만 활성화한다.

## 8. Go·저장·API 연결

`kernel/finalization.go`는 기존 `effects`의 `kind=post_run_finalize`와 자원별 cleanup effect를 조율한다. `post_run_finalizations`는 Run당 한 요약 행으로 `run_id PK, effect_id UNIQUE, policy_version, trigger_revision, status, blocker, next_eligible_at, manifest_ref, completed_at`를 저장한다. status는 `pending/running/blocked/complete`다. 실제 호출 상태는 기존 Effect enum을 유지하고 요약과 함께 갱신한다. 새로운 Job ID는 없다.

초기 `local-v1` 정책은 후처리 첫 claim부터 전체 관리 기한 5분, 자원별 첫 호출부터 30초, 자동 재시도 1회와 1초 backoff를 원장에 고정한다. 개별 자원 제거와 effect 성공은 같은 tx에서 저장한다. 삭제 성공 후 DB 기록이 실패하면 `executing`을 유지하고 singleton 시작 복구에서 읽기 전용 부재 관측을 먼저 한다. 정확한 삭제 의도 영수증과 실제 부재가 확인되면 추가 삭제 호출 없이 성공을 기록한다. 미확인은 이미 사용한 횟수를 유지한 failed로 전환하며 한도 밖에서는 blocked다. 이 시간값은 정리 I/O 정책이며 AI 실행 등급·작업 예산을 변경하지 않는다.

resources에는 `owner_run_id/operation`, `ownership=exclusive/shared/borrowed`, `cleanup_phase=execution/post_run`, `disposition=remove/preserve`, 외부 identity/generation, 의존 자원, 제거 결과/시각을 둔다. workspaces에는 `lifecycle=active/retiring/removed`를 추가하고 reservation과 함께 claim 조건으로 사용한다. 장기 I/O는 tx 밖, 준비/claim/완료 기록은 기존 StateTx를 사용한다. 자원별 effect의 멱등 키는 `run + resource identity/generation + action`이다.

어댑터는 현재 필요한 Git/workspace/evidence 제거·보존 메서드만 제공한다. Docker는 provider 도입 시에만 어댑터를 추가한다. 범용 플러그인 registry나 shell cleanup 스크립트 실행기를 만들지 않는다. Context는 terminal Run의 취소된 작업 context가 아니라 daemon 소유의 유한 관리 context를 사용한다.

로컬 CLI의 `RuntimeCleaner`는 원장의 runtime resource와 실제 Attempt의 입력·보고·transcript 참조를 함께 받는다. 이 증거와 프로세스 종료/출력 회수를 확인한 뒤 정확한 operation 디렉터리만 제거한다. 삭제 의도와 완료 영수증은 제거 대상 밖에 두며, 원래 디렉터리의 device/inode·operation·owner token을 보존한다. 재시작 후 경로가 재사용됐으면 새 자원을 삭제하지 않는다. 명시된 파일과 비어 있는 전용 cwd만 제거하며 미등록 파일·심볼릭 링크·비어 있지 않은 cwd는 보류한다. 삭제된 operation의 Start 재호출은 거부한다. 미실행 자원의 부재는 커널에 저장된 not_started 확인이 있을 때만 수용한다. 영수증과 증거는 보존 자산이며 일회성 실행 디렉터리와 구분한다.

ReadRun에 `finalization.status, removed/pending counts, blocker, retained result refs`를 추가한다. 사용자 명령 `run cleanup status|retry`는 같은 API 서비스로 연결하고 worker 토큰에는 허용하지 않는다. CLI부터 제공하며 채팅 구현을 기다리지 않는다. 완료 이벤트, 정리 완료 이벤트, 조치 필요 이벤트는 구분하고 반복 retry 로그마다 사용자에게 알리지 않는다.

### 명시적 재시도 승인

`run cleanup status`는 공통 Run 상태의 cleanup 요약을 읽고, `run cleanup retry`는 `POST /v1/run/retry_cleanup`으로 연결한다. 요청은 `schema_version`, `run_id`, `cleanup_retry: {command_id, expected_finalization_version, reason}`이다. Run 소유자만 blocked 후처리의 최신 version에 승인할 수 있다. 같은 command/body 재전송은 기존 승인 영수증을 반환하며 다시 증액하지 않는다.

`cleanup_retries` 승인 원장과 effect별 `cleanup_try_limit`을 같은 tx에서 저장한다. 승인 한 번당 아직 끝나지 않은 현재 자원 action에 추가 시도 2회·30초를 부여하고 부모 관리 기한은 승인 시점부터 최소 5분으로 연장한다. 사용한 ExecutionTries, 성공한 effect, 결과 증거와 terminal Run은 그대로 유지한다. 아직 action이 생성되지 않았다면 부모 기한만 복구하고 공통 driver가 최초 action을 만든다. 실패를 지워 새 effect나 AI Attempt로 우회하지 않는다.

미해결 실행/삭제 상태가 executing 또는 unknown이면 재발송을 승인하지 않는다. 단, 과거 start_attempt의 불명 기록은 해당 Attempt가 exited/CleanupComplete이고 입력·원본·출력·transcript 증거를 다시 확인한 경우에만 회수 완료로 인정한다. 시작 당시 unknown 이력을 지우거나 미해결 삭제에 이 예외를 적용하지 않는다. singleton 복구의 부재 관측을 먼저 거쳐야 한다. 미머지 branch의 통합 조건, 취소/실패 결과의 명시적 폐기 결정, 공유/외부 자원은 retry로 해제하지 않는다. 일부 runtime 자원만 재시도할 수 있는 경우 다른 blocker는 유지하고 후처리 상태를 다시 집계한다. 명령 성공은 정리 완료가 아니라 유한 재시도 승인이다.

## 9. 구현 Slice·인수

| Slice | 구현 | 인수 |
|---|---|---|
| I13-S1 / P1 | 정책·자원 manifest·terminal+effect tx·재시작 | T23: 완료 직후 crash/중복 event에도 한 후처리, terminal Run 유지 |
| I13-S2 / P2 | 임시 자원·worktree·Git bundle 보존/제거 | T24: 실제 경로와 worktree 등록 부재, bundle 복원, dirty/소유 불명은 보류 |
| I13-S3 / I07 | final merge/늦은 merge→branch 폐기 | T24: fast-forward/squash/rebase, 추가 commit, 미머지 PR, 다른 worktree 사용 ref |
| I13-S4 / P2 | 상태 조회·유한 재시도·부분 성공 | T23/T24: 삭제 성공 DB 실패, 재시작, 새 자원 재사용, 보존 의존·오류 표시 |
| provider 확장 시 | 컨테이너·전용 자원 수거 | T25: 소유 container만 제거, 공유 mount/volume 보존, 엔진 불명·부분 생성 복구 |

P2에서 실제 임시 Git 저장소와 파일시스템으로 ‘merge 확인 → 결과 보존 → worktree/branch/임시 자원 없음 → 같은 cleanup 재실행 무변화’를 검증한다. fake 결과만으로 실제 삭제 지원을 선언하지 않는다. T25는 Docker 도입 전 capability 비활성/소유 계약만 확인하고, 도입 시 실제 테스트 엔진 검증을 요구한다. 운영 작업 자원을 장애 주입 대상으로 쓰지 않는다.

### 기계 검사 임시 출력의 소유와 정리

기계 검사도 프로세스 capture를 남기므로 concrete runner는 BeginCheck의 실행 의도 tx에 `check_capture` 자원을 함께 등록한다. 식별자는 Run과 batch/check/operation key에 묶이며 다른 Attempt를 위조해 등록하지 않는다. 종료/회수 결과의 raw output과 process identity를 먼저 불변 evidence로 저장한다.

Run terminal 이후 기존 FinalizationDriver의 runtime cleanup 경로가 해당 CheckResult/ready evidence를 확인하고 소유 process capture만 제거한다. AI 실행 디렉터리와 다른 cleaner가 필요해도 정리 상태·기한·재시도·복구 규칙은 같은 경로를 따른다. 삭제 후 기록 장애는 durable removal receipt와 실제 부재로 관측 복구한다. 검사 증거 본문과 DB 참조는 유지한다. 실행하지 않은 검사의 부재는 record 파일 하나가 없다는 사실로 대신하지 않고 capture directory 자체의 부재를 확인한다.
