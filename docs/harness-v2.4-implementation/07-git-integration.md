# I07 — Git 동기화와 보호 브랜치 인수

[오버뷰](README.md) · P2/G2-R · 선행 [I00](00-contracts.md)~[I03](03-execution-lifecycle.md), [I05](05-verification.md), [I06](06-quick-workflows.md)

## 1. 책임과 신뢰 범위

예정 위치: `internal/adapters/git/`, `internal/kernel/{sync,integration}.go`, 프로젝트별 baseline 설정. Git 동기화와 PR/서버 검사는 같은 포트 묶음 안에서도 별도 capability로 나눈다. 일반 외부 Operation 엔진은 만들지 않는다.

작업 브랜치는 worker 직접 push를 허용하는 작업 공간이다. 하네스의 검증된 Sync 기록이 존재해도 현재 branch tip 전체가 검증됐다고 추정하지 않는다. 보호 브랜치의 인수 조건이 서버에서 실제 적용된 경우에만 검증된 통합 기준점으로 사용한다.

새 문서를 구현한다는 지시 자체는 remote 추가·push·PR·merge·보호 설정 변경 권한이 아니다. 실제 Run의 actor/action/target 승인 범위를 확인한다.

## 2. 프로젝트 IntegrationPolicy

| 필드 | 의미 |
|---|---|
| remote_identity | URL뿐 아니라 접근 대상 저장소 식별. 로그에서 자격 정보 제거 |
| work_branch_pattern | 허용된 작업 branch prefix/Run 연결 |
| stable_target | 조회 기준 repository/ref와 local/remote 종류, 인수 정책 |
| protected_targets | 원격 기준점으로 사용할 branch 이름/패턴 |
| baseline_mode | `off`, `manual`, `enforced` |
| required_checks | 기계 검사·harness acceptance 검사와 신뢰 출처 |
| approval_policy | 사람의 행동·후보 승인 조건, bypass 처리 |
| merge_strategy | 첫 제공자가 실제 확인할 merge/squash/rebase 중 선택 |
| policy_version / checked_at | 검증한 서버 규칙과 유효 조건 |

off는 원격 보호의 강제 보장이 없는 상태이며 로컬/작업 브랜치 결과만 제공한다. 등록된 local stable 반영 권한은 §2.1에서 별도로 확인한다. manual은 사람 인수 운영이며 자동 강제 보장을 주장하지 않는다. enforced는 실제 규칙과 검사 출처 연결을 확인한 상태다. 인증된 actor가 규칙을 우회할 수 있거나 설정을 확인 못하면 자동 승격하지 않는다.

### 2.1 stable 대상과 반영

stable은 프로젝트가 지정한 조회 기준 branch이며 작업 branch와 분리한다. IntegrationPolicy에 stable target의 repository/ref, local 또는 remote 종류, 인수 정책을 기록한다. Run의 구현·교정·충돌 해결은 모두 worktree에서 하고, worker 종료만으로 stable을 전진시키지 않는다. validated/synced/pr_ready는 각각의 goal까지만 완료하며 stable 반영까지 요청했다면 merged goal로 실제 결과를 확인한다.

원격 stable은 아래 PR 인수 경로를 사용한다. 로컬 stable 반영 capability는 I07에서 별도 인수하며 초기 자동 경로는 검증된 후보로의 fast-forward만 허용한다. final Verdict·정확한 candidate·현재 stable의 expected OID·행동 권한을 effect로 기록하고, 후보가 그 base를 포함하며 필요한 통합 검증이 유효한지 확인한 뒤 ref를 expected-old CAS로 갱신한다. base가 달라졌거나 non-fast-forward면 integration_required로 대기한다. 사용자 checkout에 체크아웃된 branch를 뒤에서 옮기지 않는다. 미지원이면 명시적 대기이며 보호 브랜치 규칙을 피하려고 local 방식으로 바꾸지 않는다.

ref 반영과 stable_view 갱신은 별개다. 실행 중 조회는 기존 detached OID를 유지하고, 다음 조회는 공간 점유를 확보한 뒤 새 OID로 준비한다. 반영 성공/응답 유실/취소 경합은 effect 재관측으로 확인하고 resulting_oid·관측 시각을 Integration에 남긴다. local은 PR 필드가 없으며 서버 보호를 뜻하지 않는다. baseline_mode는 원격 보호의 보장 수준이고 local stable 설정을 자동으로 enforced로 만들지 않는다.

### 2.2 최초 로컬 반영 capability와 명령

첫 수직 구현은 완료된 `validated` quick-code/quick-document Run의 정확한 후보에 대해 소유자가 **별도 로컬 반영 행동**을 승인하는 경로다. `run integrate_local`은 `local_integration: {command_id, expected_run_version, stable_ref, expected_stable_oid, candidate_oid, reason}`을 받는다. 지정 ref는 등록 프로젝트의 `refs/heads/...` stable과 정확히 일치해야 한다. 임의 원격/branch/HEAD 또는 원격 보호 대신 로컬로 자동 전환하는 요청은 받지 않는다. 이는 원래 Run의 goal을 merged로 소급 변경하지 않으며, 최초 접수부터 merged 목표로 자동 진행하는 경로는 통합 goal 원장 연결 시 별도 인수한다.

기존 effects의 `local_integrate:<run>`이 승인·후보·project identity·plan revision·batch/contract·관측 원장이다. 단일 kernel/dispatcher가 pending→executing을 claim한 뒤 실제 Git 동작을 한다. 최종 후보와 gate evidence를 다시 확인하고, Git adapter는 동일 repository/common dir·직접 ref·fast-forward 관계·다른 worktree에서 사용 중인지 검사한 뒤 expected-old CAS를 적용한다. 검증 이후 작업 branch에 추가 commit이 있어도 승인 OID만 반영한다. stable_view와 사용자 checkout은 이동하지 않는다. 같은 호스트에서 외부 프로그램이 동시에 checkout/config를 변경하는 것까지 OS 격리로 막는 보장은 아니다.

`run integration_status`는 원래 승인, 현재 status, failure_code, 실제 resulting_oid, observed_oid/at을 반환한다. 전송 전 거절은 failed이며 원격 전송/쓰기 성공을 주장하지 않는다. 실제 호출 뒤 결과/DB 기록이 불명확하면 unknown/executing을 남기고 singleton 복구에서 읽기 전용 관측으로 확인한다. 정확한 candidate tip이 확인될 때만 succeeded다. 다른 tip·base 유지·관측 실패는 unknown 대기이며 Git 쓰기를 반복하지 않는다. 정리가 먼저 완료돼도 미해결 integration을 dispatcher 스캔에서 잃지 않는다. 관측된 unknown을 오류 재시도 루프로 돌리지 않는다.

`run cancel_integration`은 현재 Run version으로 아직 pending인 별도 행동만 취소한다. 발송된 행동을 취소 성공으로 꾸미지 않는다. worker 토큰에는 세 control 모두 허용하지 않는다. 첫 capability는 Run당 한 승인 동작이며 failed/unknown을 다른 command로 덮어 재발송하지 않는다. 쓰기의 추가 유한 재승인과 처음부터 merged goal 진행은 후속이며 현재 지원으로 표시하지 않는다. 명시적 읽기 재관측은 아래 공통 계약을 따른다. local-ff-v1 통합 성공은 같은 tx에서 기존 I13 후처리 재평가를 예약한다. 소유·보존·현재 stable 포함 관계와 branch tip을 다시 확인한 뒤 로컬 Run branch를 제거한다. 원격 merge/squash/rebase의 폐기는 별도 capability이며 로컬 FF 성공으로 그 지원까지 주장하지 않는다.

### 발송 전 승인 version 변경

부모로 자식을 접수하거나 후속 작업 예산을 증액/취소하면 완료된 원래 Run의 관리 version도 바뀔 수 있다. sync/local integration의 pending claim은 현재 Run version·revision·등록 identity와 원래 승인을 대조한다. 불일치는 같은 tx에서 **failed / approval_stale**로 기록한다. 실행 횟수는 0이며 실제 관측 시각/OID를 만들어 내지 않는다. 기존 승인 payload/version을 최신 값으로 자동 갱신하지 않는다.

이 확정된 발송 전 실패는 dispatcher 오류로 반복 반환하지 않고 기존 후처리로 진행한다. 후처리의 보존/실제 통합 확인 조건은 그대로여서 미통합 결과를 임의 폐기하지 않는다. 이미 executing/unknown인 행동은 이 규칙으로 미발송 처리하지 않으며 기존 소유 process 회수·관측 경로를 따른다. 같은 승인을 재전송해도 새 쓰기 기회는 없고 유한 쓰기 재승인은 여전히 후속 capability다.

### 2.3 정책 선언의 버전과 서버 관측 분리

첫 정책 registry는 등록한 project/SyncRemote/PRRepository에 연결한다. `admin set-integration-policy`의 `integration_policy`는 `command_id, project_id, remote_id, expected_revision, definition, reason`을 받는다. project owner이면서 operator인 주체만 교체할 수 있고 worker 토큰은 사용할 수 없다. 첫 expected_revision은 0이다. 같은 current revision에 대한 두 교체 중 하나만 적용된다.

`IntegrationPolicyDefinition`은 `requested_baseline_mode: off|manual|enforced`, `approval_policy: owner_exact_candidate`, `merge_strategy: merge|squash|rebase`, `required_checks: [{name, app_id}]`, 선택적 `acceptance_check: {name, app_id}`다. 검사 출처는 양의 App ID로 한정하고 같은 이름을 여러 App으로 중복 지정하지 않는다. acceptance를 지정하면 동일 출처를 required_checks에도 포함한다. enforced 요청에는 acceptance 출처가 필수다. off/manual의 경량 선언에는 원격 검사 목록을 강제하지 않는다.

**requested_baseline_mode는 요구사항이며 실제 보호 보장 수준이 아니다.** 등록은 HTTP/provider 호출·규칙 변경·게시·merge effect를 만들지 않는다. merge_strategy를 선택해도 미구현 전략을 실행 가능하게 하지 않는다. checked_at, 서버 규칙·actor bypass 관측, 현재 후보/통합 검사에 대한 qualification은 후속 인수에서 별도로 생성하고, 그 전에는 enforced 달성·PR-ready·merge 권한을 주장하지 않는다.

`integration_policies`는 project/remote/revision별 불변 command receipt와 project/PRRepository snapshot·owner·기록 시각·content hash를 저장한다. 작업 branch는 기존 `refs/heads/codex/{run_id}`, remote stable은 등록 remote의 stable_ref를 따른다. content hash는 실제 정책/대상/프로젝트 snapshot을 묶으며 승인 명령 ID/reason을 정책 내용으로 오인하지 않는다. command ID/payload 재전송은 과거 receipt를 반환하고, 교체 이후 옛 명령을 재전송해도 최신 정책을 되돌리지 않는다. 변경 payload의 동일 ID는 conflict다.

`admin read-integration-policy`의 `integration_policy_query: {project_id, remote_id, revision}`에서 revision 0은 최신 선언, 양수는 당시 선언이다. 정책 쓰기 승인은 Run의 외부 행동 승인이 아니며, 후속 acceptance/effect가 사용할 revision/hash는 해당 후보·행동 승인에 따로 고정하고 발송 전 현재 정책과 대조한다. 서로 다른 설정·과거 policy의 PASS를 현재 인수로 자동 재사용하지 않는다.

## 3. Sync 상태와 멱등성

SyncSpec: `operation_id, run_id, verdict_id, remote_identity, target_ref, target_oid, expected_remote_oid?, authority_ref`.

`target_ref`는 설정된 작업 브랜치 범위 안이어야 한다. `target_oid`는 Verdict가 참조한 정확한 후보다. 현재 HEAD를 다시 읽어 대신 push하지 않는다. 해당 Verdict가 fast/checkpoint/final 중 무엇인지 표시한다.

```text
pending -> executing -> succeeded
                    -> failed -> pending (한도 내)
                    -> unknown -> remote 확인 -> succeeded/failed/waiting
pending -> cancelled (발송 전 취소)
```

발송 의도와 권한·후보 확인을 DB에 저장한 뒤 Git 호출을 수행한다. 정상 push는 force 없이 지정 refspec으로 수행한다. 원격 충돌을 자동 pull/merge로 해결하지 않는다. 그 과정은 후보를 바꾸므로 별도 재계획·재검증이다.

같은 operation의 동일 payload 재전송은 기존 결과를 반환한다. response가 유실되면 remote ref를 조회한다. target tip 일치, 목표가 이력에만 존재, 전혀 다른 tip을 구분한다. 목표가 과거에 있었음을 확인했어도 현재 tip을 검증된 후보라고 보고하지 않는다. 자동 재시도 가능 여부를 명시적 상태로 정한다.

### 3.1 첫 승인/effect 수직 단위

첫 Sync capability는 완료된 `validated` Run의 소유자가 별도로 승인한 final 후보를 전송한다. `SyncRemoteRegistration`은 project/id/credential-free endpoint/remote stable ref를 불변 등록한다. 등록은 operator이면서 해당 project owner만 가능하고, 전송 허가 자체가 아니다. Git remote 설정을 수정하지 않는다. `sync-v1`은 작업 branch 전송 정책이며 baseline `off` 수준으로만 취급한다. PR/검사 제공자의 저장소 ID·서버 보호를 확인한 정책으로 승격하지 않는다.

`SyncCommand`는 command ID/current Run version/등록 remote ID/정확한 candidate OID/reason을 가진다. target은 `refs/heads/codex/<run_id>`로 고정하고 등록 remote stable/local stable과 겹치면 거부한다. 임의 endpoint/ref를 실행 요청에서 받지 않는다. existing `effects`의 `git_sync:<run>` payload에 actor·원래 command·등록 project/remote snapshot·plan revision·candidate·final batch/contract·상태·관측 OID/시각을 보존한다. 원래 Run goal/status를 소급 변경하거나 새 worker를 발급하지 않는다.

pending의 발송 전 final 후보/증거를 재확인하고 소유자 승인과 불변 등록값·version을 같은 claim tx에서 대조한다. 증거/검증 유실은 failed로 고정해 polling 반복을 막는다. 취소는 pending에만 가능하다. executing/unknown은 재시작 복구에서 읽기만 수행하고 exact tip 확인 시 succeeded, 부재/다른 tip/관측 실패는 unknown으로 남긴다. 정리가 먼저 완료되어도 dispatcher가 미해결 Sync를 찾는다. 전송 결과의 DB 기록 유실도 같은 effect로 재관측한다.

재관측의 원격 동작은 읽기만 하지만, 그 전에 같은 effect operation key의 로컬 Git 프로세스를 회수해야 한다. `CommandRunner.ReconcileCommand`는 소유 PID/birth/group을 확인한 유한 종료와 기존 capture 제거를 재사용한다. 이미 부재한 capture와 state 파일만 손상된 capture를 구분하고, 종료/flush/소유 증거가 없으면 보존하며 unknown을 유지한다. 원격 tip 일치가 로컬 프로세스 종료를 대신하지 않는다. Git Sync 및 local integration 포트는 이 회수 capability가 조립된 runner를 사용한다. 프로세스를 재시작하거나 원격 쓰기를 다시 보내는 복구가 아니다.

local integration 복구도 영속 승인 record의 Run/effect/owner binding을 순수 검증한 뒤 회수부터 수행한다. 그 다음 현재 repository identity/ref와 완료 증거를 확인해 succeeded 여부를 판정한다. 증거 유실·저장소 이동 때문에 이미 발송한 소유 process를 남겨 두지 않으며, 회수됐다는 이유로 후보/증거 검증을 생략하지 않는다. 성공 확인 불가는 기존 unknown과 읽은 OID/시각으로 남기고 새 쓰기를 만들지 않는다.

같은 daemon의 후처리 오류가 관리 effect 관측까지 반복시키지 않도록 Sync/local integration 각 driver는 수명별 observation session을 가진다. executing/unknown을 관측하기 **전** 같은 effect payload와 event에 해당 session의 관측 기회를 기록한다. 후속 cleanup 오류나 관측 결과 tx 유실이 있어도 그 driver 수명 안에서는 다시 발급하지 않는다. 이는 조회 예산이며 실행권·별도 큐가 아니다. 재시작으로 새 driver가 조립되면 한 번 더 관측할 수 있다. 관측 불명/한도 소진을 성공으로 바꾸지 않는다.

소유자는 `run observe_sync` 또는 `run observe_integration`의 `reobserve: {command_id, expected_run_version, reason}`으로 **unknown 행동에 한 번의 추가 관측**을 승인할 수 있다. 같은 Run/effect에 pending permit을 하나만 두며, 기존 write intent·후보·Run version/goal은 바꾸지 않는다. 영속 event receipt와 permit을 같은 tx로 저장한다. 같은 command ID/동일 payload 재전송은 과거 receipt를 반환하고 읽기 기회를 늘리지 않으며, 같은 ID의 변경 payload는 거부한다. 새 command는 이전 permit이 소비되고 **관측 결과까지 저장된 뒤**에만 받는다. worker 토큰·다른 소유자·stale Run version은 승인할 수 없다.

관측 호출 **전** request ID를 consumed ID로 기록하고 observation_active를 세운다. 결과 저장과 함께 active를 해제하며, 진행 중에는 다음 승인을 거부하여 기존 관측 결과 CAS를 무효화하지 않는다. 결과 tx 유실이면 active를 보존하며 기존 singleton 재시작 복구가 실제 상태를 다시 확인한 뒤 해제한다. 소유자 명령만으로 미종료 관측을 덮어쓰지 않는다. 읽기 응답/결과 tx 유실·후처리 오류·일반 polling은 같은 permit을 재사용하지 않는다. 소유 process 회수와 실제 ref 관측은 기존 제한 시간 안에서 처리하며, 확인되지 않은 결과는 unknown으로 남긴다. 완료·실패·취소된 행동을 다시 열거나 executing에 새 권한을 주지 않는다. executing은 기존 singleton 복구의 관측 대상으로 유지한다. 명시적 관측 승인과 새 daemon 수명의 자동 1회 관측은 쓰기 권한을 추가하지 않는다.

첫 단위의 발송 기회는 Run당 1회이며 failed/unknown에 대한 새 command 덮어쓰기·자동 재전송은 제공하지 않는다. 원격 이력만 포함한 경우의 관계 분석, 유한 쓰기 재승인, 최초 접수부터 pr_ready/merged goal, 제공자 credential·PR 정책은 후속 인수다.

공개 경로는 `admin register-sync-remote`의 `sync_remote`와 `run sync`의 `sync` payload, `run sync_status`, current Run `version`을 받는 `run cancel_sync`다. 공통 API/HTTP 인증을 사용하고 worker token에는 모두 닫는다. CLI는 같은 HTTP control을 사용한다. daemon은 같은 RunDriver/dispatcher에 SyncDriver를 조립한다. 후처리 complete와 Sync unsettled를 따로 계산해 unknown이 매 polling마다 새로운 복구로 취급되지 않게 한다. 실제 daemon/HTTP/SQLite/OS helper→임시 bare Git의 전송 인수는 네트워크 인증이나 서버 보호 인수를 대신하지 않는다.

한도 내 실패 뒤 `Waiting(sync_failed)`로 통일한다. Verdict는 유지하되 새 작업은 멈춘다. 동기화 확인·재시도는 관리 effect로 수행할 수 있다. 오프라인 계속 진행은 첫 구현에서 제공하지 않는다.

### 3.2 최초 synced 목표의 완료 경로

`WithSyncedGoal`은 SyncDriver를 조립한 host만 켠다. 접수부터 `GoalSynced`를 유지하고 같은 Run ID·원문 hash·계획/검증 계약을 사용한다. workflow의 검증 수준을 낮추거나 sync용 모델 Attempt를 만들지 않는다. dev-feature의 Frame/Blueprint 계획 artifact 수집도 동일 목표를 허용하고 기존 source/증거 검사를 유지하며, Gate 0를 최종 전달로 오인하지 않는다. `pr_ready/merged` capability를 함께 열지 않는다.

```text
기존 workflow의 최종 후보 검증
  -> Active → Waiting(sync_approval)
  -> 소유자가 exact candidate/current Run version/등록 remote 승인
  -> 기존 git_sync effect 한 번 발송
  -> 실패·불명: Waiting(sync_failed), 검증 결과 보존
  -> exact remote tip 관측 성공: Waiting → Active
  -> 최종 증거 + sync 원장 재대조 → Done + 후처리 intent
```

승인 대기에는 후처리/새 모델 호출/원격 읽기를 시작하지 않는다. `read result`는 검증된 로컬 후보를 제공하지만 Run 완료나 stable 반영을 뜻하지 않는다. `run sync` 승인 전에는 remote 등록만으로 전송하지 않는다. pending 발송 claim은 당시 Run version·계획·owner·등록값을 확인한다. 승인 replay는 같은 action을 반환하며, 새 승인 payload로 기존 action을 덮어쓰지 않는다.

실패/불명/개별 행동 취소는 `sync_failed`와 action의 구체 failure/status로 구분한다. unknown 재관측은 기존 재시작 또는 명시적인 유한 read permit을 사용한다. 다른 wait나 취소된 Run은 관측 성공으로 다시 활성화하지 않는다. Run 취소 tx에서 미발송 Sync를 함께 cancelled로 저장하고, 이미 발송한 효과의 실제 결과는 보존한다. 불명 실행은 회수/관측이 확인될 때까지 Stopping에 남으며 새 쓰기를 허용하지 않는다.

Done 판정은 final candidate·batch/contract·plan revision·actor·project와 같은 성공 Sync의 정확한 원격 tip/관측 시각을 요구한다. terminal manifest에도 Sync 증거를 기록하고 최종 tx에서 다시 비교한다. 전송 성공 후 증거 저장/검증이 실패해도 성공 효과를 없애거나 재전송하지 않으며, 완료/후처리는 보류한다. 이 증거는 관측 시점의 tip 일치이며 영구적인 원격 tip 유지, 서버 보호, PR/merge 완료를 보장하지 않는다.

완료된 `validated` Run의 사후 Sync는 기존처럼 그 Run의 goal/status를 변경하지 않는다. 최초 `synced` Run만 위 전이를 사용한다. 둘 다 기존 SQLite effects·dispatcher·SyncDriver를 공유하며 별도 큐/worker는 추가하지 않는다. 실제 daemon/HTTP/SQLite/OS 프로세스와 임시 bare Git 인수로 최초 goal 경로를 검증한다. 외부 인증 제공자·실제 원격 보호·유한 쓰기 재승인은 별도 인수다.

## 4. 보호 브랜치 인수 흐름

```text
final Verdict + candidate
  -> 작업 branch Sync
  -> 승인된 PR 생성/갱신 (PR identity 저장)
  -> current head/base 확인
  -> integration 검사와 harness acceptance 판정 연결
  -> 현재 대상에 대한 사람 인수 조건 확인
  -> 서버의 required checks/PR 규칙 확인
  -> 승인 범위 안에서 merge 요청 또는 사용자의 merge 대기
  -> 실제 merge 결과 확인
  -> Integration 기록 + merged goal 평가
```

`pr_ready` goal은 PR과 현재 후보·검사/승인 준비 상태를 제공하는 단계다. `merged` goal은 실제 결과를 확인해야 한다. PR이 생성됐거나 server가 merge 요청을 접수했다고 merged로 기록하지 않는다.

Integration 기록: run_id, repository identity, PR identity/URL, head_oid, base_oid, tested_target_oid/tree, contract_hash, final_verdict_ids, evidence_manifest, decision_ids, required_check observations, resulting_oid, merge_strategy, merged_at, observed_at, policy_version, exception 여부.

P2 원격 연계를 사용하는 시점부터 이 연결을 저장해 P4가 해당 Run 이후 변경을 조회할 출발점으로 사용한다. PR 접수/조회 시 identity와 관측값을 기록하고 실제 병합 확인 때 resulting_oid/merged_at을 채운다. 후보 OID를 결과 OID로 추정하지 않으며 PR 없음·미병합·상태 미확인을 구분한다. 갱신 시 과거 head/base·관측 출처는 이력으로 보존한다. `pr_ready`에서 종료된 Run의 나중 병합은 권한 있는 명시적 조회 또는 P4 조회에서 관측 자료로 추가할 수 있지만 종료된 Run을 재실행하거나 원래 완료 goal을 소급 변경하지 않는다. 상시 감시기는 P2 필수가 아니다.

### 최초 pr_ready / merged 목표

PR provider를 조립한 host만 두 목표를 planning에 연다. 로컬 최종 검증 후 같은 Run을 `Waiting(remote_integration)`으로 보존하며 모델을 더 호출하거나 후처리를 시작하지 않는다. 이 대기에서 기존 명시 Sync/PR 생성·조회/acceptance/merge 승인을 처리한다. 각 행동은 당시 Run version과 후보·정책에 묶이며 대기 자체는 원격 쓰기 승인이 아니다.

`run accept_pr_ready`는 `pr_merge` 형식의 별도 소유자 결정이다. 현재 non-draft PR·필수 검사·보호 구조와 성공 Sync를 확인하고 `pr_ready` 증거를 저장하여 Active로 돌아간다. merged 목표는 실제 ObservePR의 후보/결과 증명으로만 Active로 돌아간다. 이후 공통 FinishRun이 증거·정지 상태·goal 근거를 다시 대조하고 terminal manifest에 Sync/PR-ready/merge 사실을 기록한 뒤 Done과 후처리를 원자 등록한다. 원래 goal/Run ID/입력/비용은 유지된다.

취소는 아직 발송하지 않은 원격 행동도 같은 tx에서 취소한다. 발송 불명은 기존 일회 관측으로 해소할 때까지 보존하며 성공으로 위장하지 않는다. Draft 자동 해제는 아직 지원하지 않으므로 현재 사용자는 서버에서 ready로 전환한 뒤 새 준비 관측/승인을 요청한다. PR-ready는 실제 병합이나 모든 서버 review 통과를 뜻하지 않는다.

### 승인된 직접 병합 요청

`run merge_pr`는 `pr_merge`에 acceptance 게시와 같은 후보/base/test-merge/정책/version 및 별도 command_id·reason을 받아 **별도의 병합 행동**을 승인한다. 현재는 완료된 Run 또는 remote_integration 대기의 성공 acceptance에 대응하는 enforced 정책, merge/squash, non-draft 동일 저장소 PR을 지원한다. rebase·merge queue·자동 draft 해제는 미지원이며 성공으로 우회하지 않는다.

기존 effects의 `merge_pr` 원장과 공통 dispatcher를 사용한다. 발송 전에 현재 후보 증거와 새로운 서버 검사 관측을 확인하고 최소 보호 구조 confirmed·필수 검사 성공·현재 비draft를 요구한다. claim tx는 최신 소유/정책/Run/PRLink를 대조한다. GitHub async merge에 exact head SHA·direct_merge·bypass_rules=false를 고정하여 한 번만 요청한다. 나머지 서버 규칙/사람 review의 실행 시점 판정은 GitHub가 수행하며 클라이언트가 임의 PASS를 만들지 않는다.

HTTP 202는 요청 접수이므로 unknown으로 남길 수 있다. 실제 PR/commit/tree/부모 관계는 기존 ObservePR 경로로 확인하고 승인 base와 결과 첫 부모까지 일치할 때만 행동 succeeded다. 불명은 `observe_merge`의 기존 일회 읽기 permit으로 확인하며 자동 재발송하지 않는다. `merge_status`는 원장 조회, `cancel_merge`는 pending만 취소한다. 실제 병합 증명은 기존 I13 후처리 예약에 연결한다. 최초 pr_ready/merged 목표는 위의 별도 완료 증거 경로로 연결한다.

서버 API에는 expected-base CAS가 없다. 관측과 발송이 원자적이라고 표현하지 않으며, strict 필수 검사/우회 없는 서버 적용과 실제 결과 증명을 함께 사용한다. 운영 보호 설정의 변경까지 격리하는 보장은 아니다. [GitHub async merge 계약](https://docs.github.com/en/rest/pulls/pulls?apiVersion=2026-03-10#merge-a-pull-request-asynchronously)을 기준으로 한다. 실제 운영 자격/서버 인수는 별도다.

### 4.1 실제 머지 확인 후 로컬 정리

Integration의 실제 resulting_oid/merge 관계를 확인한 뒤 terminal 전이 또는 늦은 merge 관측과 함께 [I13 후처리](13-post-run-finalization.md)를 예약한다. 로컬 Run worktree·작업 branch를 자동 정리하며, 보존 자료 확정·현재 tip·다른 참조/사용 여부를 재확인한다. squash/rebase 후보의 Git object도 독립 보존한 뒤 삭제한다. merge API 요청 성공이나 PR closed만으로 폐기를 시작하지 않는다. 원격 branch/PR 삭제는 이 트리거에 포함하지 않는다.

## 5. 신뢰하는 acceptance 검사

인수 검사는 최소한 다음을 확인한다.

1. 보고된 final Verdict가 현재 Run·계획·후보와 일치하고 취소/무효화되지 않았다.
2. required 기계 검사·A/B·증거가 유효하다. checkpoint PASS는 final로 인정하지 않는다.
3. PR head와 기준 브랜치의 통합 대상이 검사 대상에 대응한다. 후보 갱신 후 과거 상태를 그대로 쓰지 않는다.
4. 필요한 actor 승인과 보호 경로 확인이 해당 행동·대상에 유효하다.
5. 결과 출처가 프로젝트가 신뢰한 검사 제공자다. worker의 PR 설명·임의 상태 업데이트가 아니다.

첫 구현은 daemon의 trusted reporter가 Run/증거를 조회해 지정된 acceptance check를 게시하는 방식이다. 아래 승인 원장과 provider를 연결했지만 전체 required-check coverage·서버 보호 qualification·운영 GitHub 인수는 아직 완료하지 않았다. 이 게시만으로 enforced 모드를 열지 않는다. 로컬 runtime이 원격 CI에 자동 접근 가능하다고 가정하지 않는다. 필요한 증거 전달 범위·민감정보·인증을 명시한다.

검사 제공자의 자격 증명을 worker 요청에 전달하지 않는다. 후보의 workflow 파일이 인수 조건 자체를 변경하면 고정된 정책/검사 원본과 비교하고 control-change 절차를 따른다. 같은 사용자 호스트 변조까지 방어하는 원격 서명 체계를 첫 버전에 추가하지는 않는다. 해당 신뢰 한계는 baseline 운영 전제다.

서버는 PR 경유·필수 검사·출처·우회 정책을 집행하고 커널은 후보/계약 대응을 집행한다. 하나가 다른 하나를 대신하지 않는다. 실제 제공자 설정은 [V2.4 §10](../HARNESS_V2_4_DESIGN.md)의 인수 조건과 구현 시 확인한 제공자 공식 API 문서/선택 버전으로 구현한다.

### 5.1 승인된 후보 acceptance 게시

공통 owner/operator control `run publish_acceptance`는 `acceptance: {command_id, expected_run_version, remote_id, candidate_oid, base_oid, test_merge_oid?, policy_revision, policy_hash, reason}`을 받는다. 완료된 validated/synced Run의 실제 final 후보·검사/A-B·증거, immutable PRLink, 현재 IntegrationPolicy snapshot을 같은 기존 effect에 고정한다. worker가 conclusion·App·검사 이름·외부 표식·게시 문구를 선택하지 않는다. daemon이 정책의 acceptance_check 출처와 고유 external ID를 사용하며, 외부에는 Run/후보/base/계약 hash/정책 revision·hash만 요약한다. 증거 본문·credential을 worker나 원격 check 출력에 복사하지 않는다.

발송 전에 실제 final 증거를 다시 읽고 현재 PR identity/head/base/ref·통합 가능성을 대조한다. Draft PR에도 후보 검사는 게시할 수 있다. 현재 base가 검증한 head의 조상인 경우만 지원하며 실제 Git tree/관계 관측을 함께 저장한다. 객체 누락·base 전진·검증 증거 소실은 failed로 멈추며 새 모델 작업·자동 통합으로 우회하지 않는다. 읽은 유효한 PR/관계 사실은 실패 시에도 보존한다. claim tx에서 현재 Run version·정책 revision/hash·프로젝트·PRLink를 다시 확인해 승인 이후 정책 변경은 POST 전에 차단한다.

선택적 `test_merge_oid`를 명시하면 그 정확한 OID만 게시 대상으로 승인한다. 현재 PR의 test merge와 일치하고, 원격 commit의 부모가 `[base_oid, candidate_oid]`이며 실제 tree가 로컬 검증 후보 tree와 같아야 한다. 해당 commit 사실과 게시 직전 PR 재확인을 저장한다. proof가 없거나 대상이 바뀌면 쓰기 전에 failed다. 필드 생략은 HEAD 게시다. 동일 tree에 전체 AI 검증을 새로 반복하지 않으며 다른 tree의 검증을 재사용하지 않는다.

`pending → executing` 기록 이후 POST는 한 번이다. 저장 실패는 외부 호출을 허용하지 않는다. 응답/결과 저장 유실은 unknown/executing이며 알려진 check ID 또는 고유 external ID의 bounded 조회로만 복구한다. 같은 driver 생애 또는 `run observe_acceptance`의 명시적 reobserve 명령당 조회 한 번을 먼저 영속 소비하므로 결과 저장 실패·polling이 호출을 반복하지 않는다. `run acceptance_status`는 기록 조회, `run cancel_acceptance`는 현재 version으로 pending만 취소한다. 원래 Run/goal/Attempt/모델 비용을 변경하지 않고 별도 queue 없이 기존 dispatcher가 후처리 완료 Run도 발견한다.

**succeeded는 해당 고정 후보 게시가 확인됐다는 역사적 사실이다.** exact repository/head/App/name/external ID와 개별 check의 completed/success, suite의 completed 상태를 대조한다. suite 집계 결론에는 선택적 검사 실패도 포함될 수 있어 전체 success를 추가 필수 조건으로 삼지 않는다. 미완료 suite는 재요청 중일 수 있으므로 미확정으로 유지하고, 완료 뒤 기존 ID/marker의 읽기 관측만으로 게시를 확정할 수 있다. 이것은 현재 required-check 전체 충족·보호 설정 qualification·PR-ready·merge 또는 로컬 branch 폐기 권한이 아니다. 관측과 외부 POST는 원자적이지 않으므로 후속 인수는 현재 PR/base/정책을 다시 확인해야 한다. 새 정책/새 base에도 과거 게시를 현재 PASS로 재사용하지 않는다. 첫 구현의 Run당 쓰기 기회는 한 번이며 failed/unknown을 새 command로 덮어 발송하지 않는다. 유한 쓰기 재승인은 후속이다.

## 6. 기준 브랜치 전진과 SHA 변경

현재 PR head와 base를 읽고 integration 검사 대상을 만든다. base 전진만으로 작업 브랜치를 자동 merge하지 않는다. 새 통합 검증으로 충분한 경우와 충돌 해결이 필요한 경우를 구분한다. base 변경·새 push·충돌 해결이 발생하면 필요한 검증을 재수행하고 오래된 approval/check를 수락하지 않는다. 이미 유효한 evidence 재사용은 추후 별도 입력 일치 계약이 있을 때만 도입한다.

충돌은 integration_required로 대기하고 같은 Run의 승인된 변경성 수정/통합 Step에서 새 Attempt를 발급한다. 사람이 수정했다면 새 후보로 회수해 검증 이력에 넣는다. 자동 base_update와 checkpoint마다 통합은 초기 비활성이며, 미지원이면 대기 이유와 필요한 행동을 명시한다. 수정 이후 과거 PASS/승인을 자동 재사용하지 않는다.

첫 `CandidateIntegrationInspector`는 등록 프로젝트와 exact head/base OID를 받아 로컬에 있는 commit 관계만 읽는다. 두 object를 원래 객체로 해석하고 base가 head의 조상일 때 `target_oid=head`, 실제 tree OID, `head_contains_base`와 관측 시각을 반환한다. base가 더 전진했거나 객체가 없으면 새 통합 작업이 필요하며 기존 후보의 PASS를 integration 성공으로 바꾸지 않는다. fetch·checkout·worktree 생성·commit·merge·ref 갱신을 하지 않는다. 이 observation 자체는 PR/서버 상태·검증 Verdict·merge 권한이 아니며 상위 reporter가 현재 PR과 final 증거를 별도로 묶어야 한다.

원래 OID와 다른 내용을 읽는 replace ref는 `--no-replace-objects`로 배제한다. legacy info/grafts가 있거나 repository/common-dir identity가 달라지면 거부한다. 10초 제한 안에서 앞뒤 identity를 확인하지만 동일 호스트의 동시 metadata 변조까지 격리하는 보장은 아니다. 근거: [Git replace의 기본 해석과 비활성화](https://git-scm.com/docs/git-replace). 실제 임시 Git에서 current HEAD 전진/dirty 파일·replace·legacy graft·base 전진/객체 누락/다른 repository를 검증하며, 검사 이후 ref/작업 파일/worktree 목록을 유지한다.

실제 merge 결과는 squash/rebase로 SHA가 달라질 수 있다. 후보 SHA의 단순 일치가 아니라 검사한 통합 내용·기준·전략과 resulting_oid의 관계를 확인한다. 관계를 확인 못하면 `integration_required` 대기로 남긴다. 보호 브랜치의 도달 가능한 모든 중간 commit을 개별 평가했다고 주장하지 않는다.

branch protection 설정이 바뀌었거나 확인 기록이 유효하지 않으면 새 인수 전에 재확인한다. 기존 결과의 당시 policy_version은 보존한다. 사람이 bypass를 사용한 결과는 exception으로 구분하고 정상 강제 경로의 통계에 섞지 않는다.

## 7. 취소·결과 불명·복구

- 취소 확인과 effect 발송 사이의 경합을 줄이기 위해 발송 직전 현재 상태·행동 권한을 확인한다. DB와 원격 요청의 원자성은 없으므로 in-flight 요청이 취소 후 도착할 수 있음을 기록한다.
- 취소 후 새로운 push/merge 요청은 만들지 않는다. 이미 발송한 요청은 원격 상태를 확인한다. remote merge가 완료됐어도 로컬 취소 이력을 지우지 않는다.
- PR 생성 응답 유실은 저장한 Run marker/제공자 식별로 기존 PR을 조회한다. 조회가 불확실하면 두 번째 PR을 자동 생성하지 않는다.
- 관리 브랜치의 자동 복구는 공개 여부와 무관하게 새 복구 commit으로 쌓는다. 국소 범위를 확인해 다른 진전/통합 내용을 지우지 않으며 새 후보를 검증한다. checkpoint로 reset한 뒤 자동 force push하지 않는다. 이 정책은 서버 PR의 merge/squash/rebase 전략을 제한하지 않는다.
- sync 실패는 게이트 FAIL이 아니다. 모델에게 코드를 고치게 보내지 않는다.

## Go 구현 명세

Git 명령은 `adapters/git.Client`가 등록된 git executable과 process primitive로 실행한다. remote/ref/OID를 검증하고 문자열 shell command를 조립하지 않는다. 등록 remote identity 외 URL을 요청 payload에서 임의로 받지 않는다. 자격 정보가 들어간 remote URL은 로그에서 정제한다.

OID는 `rev-parse --verify` 등으로 object 존재·종류를 확인하고 branch는 Git의 ref 형식 검사를 사용한다. Sync는 검증된 OID를 명시 refspec으로 push한다. `HEAD`나 현재 checkout을 목적 OID 대신 쓰지 않는다. 반환은 성공/실패/unknown이며 명령 exit code와 provider 응답을 함께 보존한다. 출력은 porcelain 형식과 fixture parser로 처리하고 사용자 언어의 에러 문구만으로 인수 상태를 추정하지 않는다.

PR/검사 제공자는 Git 명령과 별도 좁은 Go interface로 둔다: `FindPR`, `CreatePR`, `ReadPR`, `ReadChecks`, `ReadBranchPolicy`, `RequestMerge`. provider DTO는 adapter 내부에서 domain IntegrationObservation으로 변환한다. 첫 제공자 한 개만 구현하고 HTTP client에는 timeout·context·응답 크기·Body.Close를 적용한다. read의 제한 재시도와 create/merge의 unknown 결과 재조회를 구분한다.

```text
Sync 준비 tx: operation key + exact OID/ref + authority + expected remote 기록
외부 호출: 등록된 git/provider client (DB tx 없음)
결과 저장 tx: effect 상태 + remote observation + Run/PR/결과 연결
저장 실패/응답 유실: 기존 operation으로 조회·대조, 재발송 여부 정책 결정
```

remote tip이 exact OID와 같으면 현재 동기화 확인, 그 OID가 이력에만 있으면 현재 tip 검증과 구분, 다른 이력이면 conflict다. PR 생성은 provider ID 또는 저장한 Run marker로 중복 조회하고 ambiguous면 대기한다. PR ready 뒤 나중 merge 관찰은 이력을 추가하되 종료된 goal/Run을 다시 실행하지 않는다.

I07-S1/S4는 임시 bare remote에서 non-fast-forward·head 변경·복구 commit을 재현한다. provider 테스트는 httptest로 응답 유실/재조회·중복 ID·인증 오류를 검사하고 G2-R에서 실제 서버 규칙을 별도 확인한다. 외부 테스트 저장소의 보호 설정을 mock 성공으로 대체하지 않는다.

### 첫 PR 관측 primitive의 경계

첫 PR 제공자는 GitHub.com이며 `ports.PRReader.ReadPR`와 `adapters/github`의 Go 표준 HTTP 구현으로 분리한다. Git transport와 자격 정보를 공유하지 않는다. 요청은 상위 계층에서 등록한 provider/host/숫자 repository ID/owner/name와 알려진 PR 번호이며 임의 endpoint를 받지 않는다. repository ID와 경로 이름·PR 번호를 응답과 대조한다. 저장소 이름 재사용/이동을 자동으로 다른 저장소에 연결하지 않는다.

GitHub의 `merge_commit_sha`는 병합 전 테스트 병합 커밋일 수 있다. `PRObservation`은 test_merge_oid와 resulting_oid를 분리한다. merged=true·closed 상태·실제 merged_at·유효 결과 OID가 함께 있을 때만 merged 관측으로 변환한다. PR closed만으로 병합을 추론하지 않는다. mergeable=null은 unknown이며 true도 충돌 병합 가능성 관측일 뿐 required checks/사람 승인/보호 규칙 충족이 아니다. API만으로 merge/squash/rebase 전략을 추정하지 않는다. 삭제된 head repository의 ID는 미상, fork head의 ID는 별도로 보존한다.

HTTP는 context·총 10초 제한·헤더/본문 크기 제한·응답 close·redirect 거부를 적용하고 한 호출에서 자동 재시도하지 않는다. 401/403/404/429/서버 오류는 안전한 코드와 관측 불가로 반환하며 404를 PR 부재의 증거로 쓰지 않는다. 오류에 token/응답 본문/임의 URL을 포함하지 않는다. 제공자 스키마의 추가 필드는 허용하되 필수 사실 누락·잘못된 값·추가 JSON 문서는 거부한다. API 버전은 2026-03-10으로 고정한다.

이 primitive 자체에는 PR 생성/병합/검사 게시/보호 정책 조회가 없고 Run 완료나 I13 정리 권한을 만들지 않는다. 공통 API의 등록·Run/candidate 연결·관측 이력·credential 조립은 아래 알려진 PR 관측 경로로 연결한다. httptest의 실제 TLS/HTTP 관측 검증과 운영 GitHub 인수는 구분한다.

계약 근거: [GitHub PR 조회와 병합 SHA 의미](https://docs.github.com/en/rest/pulls/pulls), [REST API 버전 지정](https://docs.github.com/en/rest/about-the-rest-api/api-versions).

### 생성 응답 유실에 대비한 읽기 탐색

`ports.PRFinder.FindPR`은 repository identity·Run ID·짧은 base ref로 `codex/<run_id>` head와 `<!-- rd-harness-run:<run_id> -->` 표식을 고정한다. GitHub repository GET으로 현재 ID/이름을 먼저 대조하고, exact head/base·state=all의 PR 목록을 최대 10페이지 × 100개/총 10초 안에서 탐색한다. 한 표식 후보를 찾더라도 마지막 페이지까지 확인하고 상세 PR을 다시 읽어 ID·표식·대상 관계를 대조한다. 닫힌 PR을 병합으로 바꾸지 않는다.

완전히 읽은 빈 목록만 nil/없음이다. 같은 범위에 표식 없는 PR만 있거나 표식이 둘 이상이면 conflict, 중복/잘못된 목록·한도 초과·조회 실패·상세 조회 중 identity/표식 변경은 미확인 오류다. 완전한 목록이라도 그 시점의 관측이며 이후 생성과 원자적이지 않다. 특히 불명인 과거 create가 실제로 발송되지 않았음을 이 결과로 증명하지 않는다. 표식은 상관관계 힌트이며 사용자 승인/게이트/보호 정책의 근거가 아니다.

이 primitive는 GET만 수행하고 공개 create 명령이나 자동 재생성 경로를 열지 않는다. 후속 생성 effect의 승인·중복 방지·unknown 복구에서만 사용한다. 실제 TLS httptest로 다음 페이지의 유일 표식·중복·표식 변경·저장소 교체·조회 한도를 인수하며 운영 GitHub 생성 검증을 대신하지 않는다.

### Draft 생성 transport의 경계

`ports.PRDraftCreator.CreateDraft`는 고정된 lookup/후보 OID/title/body를 받는 하위 transport이며 호출자의 action 승인을 대신하지 않는다. 유효한 credential·입력과 bounded FindPR를 먼저 확인한다. 같은 표식/후보의 PR이 이미 있으면 `already_exists`와 관측을 돌려주고 POST하지 않는다. 이는 현재 호출이 만든 PR이라는 증명이나 기존 설명/ready 상태의 승인이 아니다.

없음이 확인되면 단일 Git ref 조회의 정확한 `refs/heads/codex/<run_id>`·commit 타입/OID를 대조하고 title/body와 자동 Run 표식·head/base·draft=true·maintainer_can_modify=false로 한 번 POST한다. 임의 head/ref/원격 endpoint를 입력에서 추가하지 않는다. 전체 preflight+POST는 30초, 개별 HTTP는 기존 제한을 따른다. API 응답의 필수 PR identity·repository·head/base·draft/open 상태·표식을 재확인한다. GitHub 생성 API에는 expected-head CAS가 없으므로 사전 조회와 쓰기를 원자적으로 주장하지 않는다. 외부 ref/저장소 이름 변경은 반환된 실제 identity/후보 대조에서 불일치로 남기며 보호/통합 성공으로 올리지 않는다.

발송 전 거절만 `PRCreateNotSent`다. POST 후 timeout/응답 손상/불완전 identity는 자동 재전송하지 않는다. 유효한 PR identity는 있으나 head 등이 바뀌었으면 관측과 오류를 함께 반환해 상위가 실제 효과를 잃지 않게 한다. HTTP 응답 유실 fixture는 FindPR의 GET만으로 생성된 PR을 재확인하며 POST 횟수는 1로 유지한다. 불명한 과거 호출에 CreateDraft를 다시 호출하는 권한을 이 primitive가 만들지 않는다.

public create 명령과 effect/dispatcher는 아래 승인 경로로 연결한다. 실제 원격 PR을 생성하거나 해당 알림을 보낸 운영 인수는 수행하지 않았다. 계약 근거: [PR 생성](https://docs.github.com/en/rest/pulls/pulls), [단일 Git ref 조회](https://docs.github.com/en/rest/git/refs).

### 알려진 PR과 Run의 관측 이력 연결

`admin register-pr-repository`는 `pr_repository: {project_id, remote_id, repository: {provider: "github", host: "github.com", id, owner, name}}`를 operator이자 project owner 권한으로 불변 등록한다. `id`는 GitHub 숫자 repository ID의 문자열이다. 기존 등록 SyncRemote의 HTTPS GitHub endpoint와 owner/name이 일치해야 한다. 이는 운영자가 지정한 관측 identity이며 실제 조회 응답의 ID 대조 전 서버가 확인한 identity나 보호 정책으로 주장하지 않는다. 같은 등록의 재전송은 과거 레코드를 반환하고 다른 ID로 덮어쓰지 않는다.

소유자의 `run observe_pr`는 `pr_observe: {command_id, expected_run_version, remote_id, number, reason}`을 받는다. 첫 연결에서 기존 `ReadValidatedResult`의 실제 final 후보/증거를 확인하고, PR head repository ID·`codex/<run_id>` branch·정확한 candidate OID와 등록 stable base branch가 일치해야 한다. 기존 PR을 명시적으로 연결하는 읽기 행동이므로 검증된 push effect를 새로 만들거나 PR을 생성하지 않는다. 원래 Run goal은 그대로 유지한다.

등록 identity/권한/version은 읽기 전 tx와 응답 후 tx에서 다시 확인한다. 네트워크 호출은 DB tx 밖에서 수행한다. 일반 PR은 1회 읽고, 실제 merged 결과의 정리 권한 확인을 지원할 때만 아래의 commit/후보 관계/PR 재확인을 같은 30초 한도에서 추가한다. 성공 시 immutable `pr_links`에 Run/revision/candidate/manifest/final batch/contract·PR ID/번호·등록 원격을 고정하고 `pr_observations`와 `pr.observed` event를 같은 tx에 저장한다. 실패한 저장은 링크까지 롤백한다. 같은 command/payload 성공 receipt 재전송은 HTTP 재조회 없이 과거 결과를 반환하고 다른 payload는 conflict다. 실패한 조회는 성공 receipt/부재 기록을 만들지 않으며 다음 명시 호출만 새 read를 한다. 자동 polling/쓰기 재시도는 없다.

기존 연결의 후속 head/base 변화·늦은 병합은 이전 기록을 덮어쓰지 않고 관측 자료로 추가한다. PR ID/번호/저장소를 다른 것으로 바꾸지 않는다. `head_matches_candidate`는 저장한 head repo/ref/OID 대조, `base_matches_target`는 등록 base branch 이름 대조에 한정한다. base OID와 통합 검사 target의 일치·server acceptance를 대신하지 않는다. actual resulting_oid가 candidate OID와 달라도 독립 보존하며 squash/rebase 전략을 API의 SHA만으로 추론하지 않는다.

`run pr_history`는 선택적 `pr_history: {after_sequence}`로 연결과 최대 100개 관측/next_sequence를 반환한다. 순서는 저장 sequence이며 provider observed_at도 함께 남긴다. 결과 이력 조회에는 provider token이나 재실행이 필요하지 않는다. 소유자 이외와 worker token은 등록/관측/이력 조회를 수행할 수 없다. 읽기 관측은 Run status/goal/version·업무 실행 effect를 바꾸지 않는다. PR 상태만으로 정리 권한을 만들지 않는다. 아래의 실제 후보/병합 관계를 확인한 경우에만 기존 I13 후처리를 재평가한다.

daemon의 선택적 `pr_provider: {provider: "github", token_env?: "HARNESS_GITHUB_TOKEN"}`가 reader를 조립한다. 항목을 생략하면 새 provider read는 unsupported이며 저장 이력은 조회 가능하다. token_env 생략은 공개 저장소 무인증 읽기이며 명시한 환경 값이 없으면 시작을 거부한다. operator token과 이름/값을 공유하지 않고 provider/check EnvNames에 해당 token_env를 넣는 설정을 거부한다. Git 전송의 자격 공급에는 이 토큰을 자동 연결하지 않는다. 실제 worker를 OS로 격리한다는 보장은 아니며 trusted host가 임의로 다른 이름에 같은 비밀을 복사하는 행위까지 차단하는 체계는 아니다.

### 첫 Git 전송 primitive의 경계

`PushCommit`은 정확한 commit OID와 단일 `refs/heads/...` refspec을 사용하며 현재 HEAD·태그·submodule·force/mirror·push option을 암묵적으로 추가하지 않는다. `ObserveRemoteRef`는 object fetch 없이 같은 endpoint의 정확한 ref 하나를 관측한다. 저장한 권한·Run 연결·프로젝트 remote 등록은 상위 커널 책임이다. 이 primitive만으로 공개 Sync API나 완료 goal이 활성화되지 않는다.

첫 transport는 자격 정보 없는 HTTPS endpoint와 절대 로컬 경로를 받는다. 요청에서 remote alias/임의 URL을 받아 직접 전달하지 않으며 프로젝트에 등록한 대상만 상위 계층이 공급해야 한다. URL rewrite(`insteadOf`/`pushInsteadOf`)와 ambient `push.pushOption`, endpoint와 같은 이름의 configured remote는 거부한다. URL/절대 경로도 Git에서 remote 이름으로 해석될 수 있으므로 push와 조회 모두 같은 검사를 적용한다. HTTPS redirect는 비활성화하고 SSH·인증 자격 공급은 별도 capability로 남긴다. 저장소 설정은 신뢰하는 호스트 입력이며 외부 프로세스의 동시 설정 변조를 막는 OS 격리를 주장하지 않는다.

전송 전 검증 거절만 `SyncNotSent`다. 발송 후 오류는 stdout/exit 정보가 있어도 호출자가 재관측해야 하며 자동 재전송하지 않는다. porcelain의 단일 정상 ref 결과와 직후 exact tip 관측이 모두 일치해야 성공이다. 관측 실패와 ref 부재(exit 2)는 구분한다. 원격이 나중 전진하면 이전 동기화 성공이 현재 tip 검증을 뜻하지 않는다. expected_remote_oid를 추가할 때도 보통 push가 원격 expected-old CAS를 보장한다고 표현하지 않으며, force-with-lease를 암묵적으로 도입하지 않는다.

Git CLI 계약 근거: [push porcelain/명시 refspec](https://git-scm.com/docs/git-push), [ls-remote의 부재/출력 구분](https://git-scm.com/docs/git-ls-remote). 임시 bare 저장소 검증과 실제 인증/서버 보호 인수는 구분한다.

## 8. 구현 Slice·테스트

| Slice | 구현 | 인수 |
|---|---|---|
| I07-S1 | local Git Sync + effect 저장 | 임시 bare remote, T12 target SHA·응답 유실·충돌 |
| I07-S2 | PR identity·조회·상태 기록 | 중복 PR 방지, pr_ready/merged 구분 |
| I07-S3 | acceptance reporter·정책 확인 | T13/T15 누락 gate·worker 주장·출처 거부 |
| I07-S4 | head/base/result 대응 | T14 새 push·base 전진·선택 merge strategy, Run→PR→실제 결과 OID/관측 이력 보존 |
| I07-S5 | 취소·unknown reconciliation | T16 in-flight 효과·취소 이력·자동 force 없음 |

local bare remote는 Git 동기화 검증일 뿐 서버 보호 증거가 아니다. G2-R에는 승인된 테스트 저장소에서 실제 보호 규칙·검사 출처·정상/거절 경로를 확인한 기록이 필요하다. 운영 저장소 설정을 테스트 중 임의 변경하지 않는다.


### 검증 후 명시 승인된 draft 생성

`run create_pr`는 `pr_create: {command_id, expected_run_version, remote_id, candidate_oid, title, body, reason}`을 받는다. Run 소유자·프로젝트/등록 remote 소유·현재 version·validated 완료·실제 final 증거와 정확한 후보를 확인한다. 최초 승인에 repository/remote/project snapshot, plan revision, candidate/manifest, final batch/contract, 설명, 파생 Run marker를 고정한다. worker 권한이나 단순 repository 등록으로 생성할 수 없다. 동일 요청은 같은 receipt를 반환하며 내용이 다른 재요청은 conflict다.

새 큐를 만들지 않는다. 기존 effects의 `create_pr:<run_id>`로 pending→executing→succeeded/failed/unknown을 기록하고 공통 dispatcher가 진행한다. 발급 tx 직전 현재 version/등록과 이미 연결된 PR을 재확인한다. stale 승인은 `approval_stale`로 종료하며 외부 호출 0이다. 실행권 저장 실패도 호출 0이다. 승인 접수 뒤 실제 쓰기 전 `run cancel_pr_creation`의 현재 `version`으로 취소할 수 있다. executing/unknown을 단순 취소 성공으로 바꾸지 않는다.

발송 전 확실한 거절은 failed, 불명한 응답은 unknown이다. unknown/executing의 복구는 driver 생애당 한 번 또는 `run observe_pr_creation`의 `reobserve: {command_id, expected_run_version, reason}` 승인당 한 번의 조회만 허용한다. 조회 소비를 외부 호출 전에 영속화하며 결과 저장 실패 뒤 같은 생애의 polling이나 동일 명령 재전송으로 읽기/쓰기를 반복하지 않는다. 재시작은 새 읽기 복구 생애다. 알려진 PR은 repository/ID/number로, 불명 identity는 bounded Run marker 탐색으로 조회한다. 조회 부재는 새 생성 승인이 아니다. 같은 effect로 두 번째 POST를 하지 않는다. 실패한 쓰기의 새 승인은 별도 후속 capability다.

생성 intent가 pending/executing/unknown인 동안 최초 PRLink 자리는 그 intent에 귀속한다. 별도 observe_pr는 조회 전과 결과 저장 tx 모두에서 이를 확인해 다른 PR의 최초 연결을 거부한다. 생성 실패/발송 전 취소 뒤에는 명시 관측으로 처음 연결할 수 있다. 과거 데이터 등에 이미 상충하는 링크가 있더라도 생성 응답/복구로 확인한 실제 PR 관측은 effect/event에 보존하며 unknown / pr_link_conflict로 남긴다. 기존 불변 링크를 덮거나 성공으로 꾸미지 않는다. 자동 링크 교체·새 쓰기·폐기는 하지 않으며 과거 충돌 이력의 명시적 조정 capability는 별도 인수한다.

정확한 승인 후보의 open PR 관측을 얻으면 action 성공·최초 PRLink·PR 관측 receipt·event를 같은 tx에 저장한다. 생성 경로의 관측 receipt는 서버에서 고유 ID를 파생하고 `creation_effect_id`로 원승인을 참조하며 사용자의 별도 읽기 명령으로 위장하지 않는다. `already_exists`는 관측으로 보존한다. 기존 PR 설명/ready 상태를 새로 승인하거나, PR 생성 성공만으로 `pr_ready` goal·보호 정책 통과·merge 수락·I13 폐기 권한을 만들지 않는다. 원래 Run의 goal/status/version/모델 예산도 그대로다.

`run pr_creation_status`는 원장 상태를 조회한다. GitHub provider가 설정된 daemon은 동일 Service/RunDriver에 provider와 생성 driver를 조립한다. provider 없는 환경의 새 생성은 명시 미지원이고 과거 상태 조회는 가능하다. HTTP 승인/취소/재관측과 실제 SQLite rollback·중복·취소/stale·저장 실패를 검증하며 provider 전송은 별도의 실제 TLS fixture로 검증한다. 운영 GitHub 인수와 보호/검사/merge/발행 활성화는 이 단위의 완료 주장에 포함하지 않는다.


### 원격 검사 출처 관측 primitive

`ports.RemoteCheckReader.ReadCheck`는 등록 repository identity와 알려진 check run ID를 받아 개별 검사와 연결된 suite를 제한된 GET 두 번으로 읽는다. check ID/suite ID·App ID·head SHA·suite repository ID/이름을 대조한다. 반환은 검사 이름·external ID·각각의 status/conclusion·완료/관측 시각이며 로컬 Verdict를 만들지 않는다. expected candidate·정책이 신뢰한 App/검사 이름·계약에 대한 판정은 커널 인수 계층의 책임이다. external ID 문자열 자체도 권한 증명이 아니다.

재실행 요청은 suite를 queued로 바꾸면서 이전 check의 success를 유지할 수 있으므로 두 상태를 독립 보존한다. neutral/skipped를 success로 정규화하지 않는다. 누락된 필수 identity/완료 시각·불일치·권한/속도/통신 오류는 미관측이다. 전체 제한 10초·개별 HTTP/본문 제한·redirect 금지·자동 재시도 없음은 기존 provider 경계를 재사용한다. 응답에 들어 있는 URL을 후속 호출 대상으로 따라가지 않는다.

이 개별 ID 관측은 최신 필수 검사 집합을 모두 읽었다는 증명이 아니다. GitHub reference check 목록에는 suite 수 제한이 있으므로 해당 API의 일부 목록을 전체 coverage로 사용하지 않는다. 후속 required-check 선택·동시 갱신/최신성·정책 확인·trusted reporter와 연결하기 전에는 이 primitive로 enforced/pr_ready/merged를 열지 않는다. 두 GET 역시 원자적인 snapshot으로 주장하지 않는다. 실제 GitHub 운영 인수는 별도다.

근거: [check run 조회·재요청](https://docs.github.com/en/rest/checks/runs), [suite 조회](https://docs.github.com/en/rest/checks/suites).


### 보호 설정의 관측 범위

첫 `BranchProtectionReader`는 GitHub classic branch protection만 읽는다. `BranchProtectionObservation.scope=classic`이며 rulesets·현재 실행 actor의 우회 권한·최종 baseline 승격을 대신하지 않는다. repository ID/이름 확인→정확한 branch의 protection GET→repository 재확인의 총 10초/최대 GET 3회다. 제공자 URL은 branch identity 대조에만 사용하고 그 URL을 호출하지 않는다. branch에 `/`가 있어도 path parameter로 인코딩한다. 앞뒤 identity 대조도 원자 snapshot 보장은 아니다.

관리자 enforcement·force push/deletion 허용·필수 검사 context/App·review 수/신규 push 승인·우회 users/teams/apps를 관측한다. 누락/null 필드는 알 수 없음으로 보존하며 false나 빈 배열로 채우지 않는다. `app_id=-1`(모든 App 허용)과 특정 양수 App ID·미지정은 별개다. 필요한 항목이 미상인 관측으로 enforcement 통과를 구성하지 않는다. 403/404/429/서버 오류는 읽기 실패이고 보호 없음 또는 baseline off로 자동 바꾸지 않는다.

이 primitive는 protection 수정·PR 병합·후처리 trigger가 없고, 아직 project IntegrationPolicy/required-check coverage/trusted reporter/행동 승인과 조립하지 않았다. 후속 인수는 classic/ruleset 및 실제 우회 정책의 관측 범위를 명시하고 확인되지 않은 정책을 enforced로 열지 않는다. 근거: [branch protection API](https://docs.github.com/en/rest/branches/branch-protection), [보호 브랜치 동작](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches).


### 검사 게시 transport의 경계

`RemoteCheckPublisher.PublishCheck`는 repository·정확한 head OID·승인된 App ID·검사 이름·external ID·success/failure·최소 요약을 고정한 요청을 받는다. 호출자에게 행동 권한과 실제 target/contract/evidence 판정을 요구하는 하위 write port이며 임의 worker 주장으로 PASS를 게시하는 공개 API가 아니다. GitHub App 자격을 호스트가 공급하며 토큰 자체가 기대한 App을 의미한다고 추정하지 않는다.

등록 repository identity·입력·자격 존재를 확인한 뒤 `status=completed`의 POST 한 번만 보낸다. 결과 check ID와 suite repository/App/head를 재대조하고 이름·external ID·결론이 고정 요청과 맞아야 한다. 실제 source/head가 달라졌다면 관측과 오류를 함께 보존한다. 응답에 ID만 확인되고 suite 조회가 실패하면 ID는 복구용 hint이며 검증된 관측이 아니다.

발송 전 거절만 `RemoteCheckNotSent`이고 POST 뒤 오류/응답 유실에는 붙이지 않는다. 자동 재발송/새 check 생성 복구는 없다. 전체 20초 및 기존 HTTP/크기/redirect 제한을 따른다. 공개 승인 effect·불명 identity 탐색·trusted reporter는 §5.1로 연결한다. 게시 성공 자체로 보호 브랜치·merged goal을 수락하지 않는다. source·검사 성공 및 전체 인수 정책을 함께 확인하기 전에는 enforced를 열지 않는다. 근거: [GitHub App 검사 생성 API](https://docs.github.com/en/rest/checks/runs#create-a-check-run).


### 불명 검사 게시의 탐색 복구

`RemoteCheckFinder.FindCheck`는 고정 repository/head OID/App ID/name/external ID로 GET만 수행한다. reference check 목록은 최근 1000 suite로 제한되므로 먼저 **App/name 필터 없는** suite count와 첫 항목의 repository/head를 확인한다. 한도 초과·미확인은 탐색 실패이며 부재가 아니다. 이후 exact App/name·filter=all 목록을 최대 10페이지×100개로 조회한다. total_count 변경·누락·중복 ID·범위 불일치·불완전 페이지를 거부하고 external ID가 둘 이상이면 충돌이다. 목록 뒤 suite count를 다시 대조한다.

유일한 identity는 상세 check/suite GET으로 재확인하며 external ID·App/name/head가 달라졌으면 실패한다. 최대 GET 15회/총 10초 안에서 수행하고 외부 API를 재시도하지 않는다. 이는 bounded 상관관계 관측이며 최신 필수 검사 전체 coverage나 원자 snapshot·현재 호출의 생성 인과를 증명하지 않는다. provider가 삭제한 과거 이력이나 같은 count 안의 동시 변경까지 검출한다고 주장하지 않는다.

완전히 읽은 범위에서 일치하지 않으면 nil이지만, 그 결과는 과거 요청 미발송의 증명이 아니다. unknown 승인 effect에 새 POST를 허용하지 않는다. 복구에서 실제 check 결론은 그대로 반환하며 원래 게시 의도와의 일치·원장 상태 전이는 상위 dispatcher가 결정해야 한다. 운영 acceptance/보호 인수에는 이 탐색만 사용하지 않는다.

### 현재 named check 선택 관측

`CurrentCheckReader.ReadCurrentCheck`는 repository/exact head OID/정책의 trusted name·App을 받으며 과거 성공 check ID를 호출자가 고르지 않는다. provider의 `filter=latest`가 유일하게 선택한 실행을 사용하되, 같은 scope의 `filter=all` 목록을 함께 확인한다. 선택되지 않은 진행 중 실행이 있으면 과거 completed 성공을 현재 성공으로 반환하지 않고 selection_ambiguous로 거부한다. 최신 재실행이 failure/queued이면 그 사실을, check는 success지만 suite 재요청이 queued이면 두 상태를 그대로 보존한다. neutral/skipped를 여기서 PASS로 바꾸지 않는다.

reference의 1000-suite 제한을 필터 없는 count로 확인하며 각 전체 목록은 최대 10페이지×100개다. 전체 목록·latest 선택·suite count를 앞뒤 비교하고 실제 check/suite 출처를 대조한다. 중복/불완전 페이지·다중 latest·상태/identity 변경·한도 초과·provider 오류는 관측 실패다. 완전한 빈 목록만 nil이며 required 검사 충족이 아니다. 최신 실행 ID나 완료 시각을 자체 정렬로 추정하지 않는다.

외부 App의 이름별 관측은 총 10초/최대 GET 28회(한 페이지인 일반 경로 10회)다. Actions는 아래 출처 검증까지 같은 10초 예산에서 수행하며 최대 70회/일반 16회다. 재시도·쓰기·모델 호출은 없다. 기존 FindCheck와 bounded scope 목록 읽기를 공유하되, 게시 복구는 external ID의 역사적 identity를 찾고 현재 선택은 재실행/현재 상태를 확인하는 별도 계약이다. 이 관측도 원자 snapshot·삭제된 이력·조회 뒤 변경을 보장하지 않는다. 모든 required check의 coverage, 현재 PR/base/정책 대응과 서버 보호 qualification은 상위 인수 경로에서 추가로 확인해야 하며 아직 이 primitive만으로 PR-ready/merged를 열지 않는다. 근거: [GitHub reference 검사 선택·필터·suite 제한](https://docs.github.com/en/rest/checks/runs#list-check-runs-for-a-git-reference).

### GitHub Actions의 workflow·attempt 출처

이름별 latest와 suite 개수만으로 required-check 출처를 확정할 수 없다. 같은 workflow의 새 suite가 아직 해당 이름의 check를 만들지 않았다면 이전 suite의 성공만 목록에 남을 수 있다. current 조회는 check/suite의 동일 App ID·slug를 확인하며 slug가 없으면 출처 미확인으로 남긴다. 과거 개별 check 조회/게시 복구는 이 새 필드를 강제하지 않고 당시 관측을 유지한다.

slug가 `github-actions`이면 suite/head에 연결된 유일 workflow run을 찾고, 같은 workflow/head의 실행 목록에서 run_number가 최신인지 확인한다. run ID를 크기순으로 추정하지 않는다. 현재 run_attempt의 전용 jobs endpoint에서 exact check_run_url·job ID·head·이름·상태/결론을 연결하고 run detail 및 최신 실행을 다시 확인한다. job 응답의 run_attempt는 선택 필드이며 없을 때는 attempt 전용 endpoint가 소속 근거다. 명시된 상충 값은 거부한다. workflow/run/attempt/suite/check/job/event/관측 시각을 함께 반환하며 응답 URL을 따라가지 않는다.

workflow job의 PR 대상 이벤트는 push/pull_request/pull_request_review/pull_request_target/deployment/deployment_status로 한정한다. workflow_dispatch나 직접 GITHUB_TOKEN 게시처럼 현재 attempt의 job 연결을 증명하지 못하면 성공으로 사용하지 않는다. Actions read 권한 부족·최신 실행/attempt 변경·검사 미생성·불완전/한도 초과 목록도 미확인이다. filtered workflow 조회는 1000건 경계에서도 완전성을 추정하지 않는다. fork·merge queue·이전 attempt의 성공 job을 유지하는 부분 재실행의 출처 재사용은 이 첫 capability가 증명하지 않으며, 미지원 상황을 자동 전체 재실행으로 바꾸지 않는다.

이는 로컬 하네스의 final Verdict나 서버의 현재 required-check 전체 만족을 대신하지 않는다. 특히 head와 test-merge 대상 선택, 같은 이름의 commit status, 보호/우회 정책 및 사람 인수 조건은 별도 상위 계약이다. 근거: [required 검사와 최신 workflow suite·대상·이벤트](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks), [run number/attempt 의미](https://docs.github.com/en/actions/reference/workflows-and-actions/variables), [attempt별 jobs 조회](https://docs.github.com/en/rest/actions/workflow-jobs#list-jobs-for-a-workflow-run-attempt).

### 선언한 필수 head 검사 집합의 명시 관측

`run observe_checks`는 `check_coverage: {command_id, expected_run_version, remote_id, candidate_oid, base_oid, policy_revision, policy_hash, reason}`으로 완료된 validated/synced Run의 검사를 읽는다. owner와 현재 version·final 실제 증거·PRLink·정책을 확인하고, 현재 PR head/base를 앞뒤 대조하며 정책에 선언된 name/App만 조회한다. 원래 Run·goal·Attempt·예산·게시/merge 효과를 변경하지 않는다. 매 Slice나 polling에 자동 연결하지 않는다.

결과 `scope=policy_head_checks`의 entries는 success/missing/pending/unsatisfied/mismatch/unavailable을 구분한다. 저장된 acceptance 게시의 정확한 check ID·external ID와 당시 Run/head/base/정책 대응도 요구하므로 같은 이름의 다른 성공으로 대체하지 않는다. 성공 조건은 필수 check 자체의 completed/success다. GitHub가 허용할 수 있는 neutral/skipped를 로컬 하네스 검증 성공으로 자동 대체하지 않는다. 선택적 job의 실패로 인한 suite aggregate failure는 추가 필수 실패가 아니며, Actions의 현재 attempt job 소속이 확인되면 다른 job이 진행 중이어도 해당 완료된 필수 job을 인정한다. 외부 App의 unfinished suite는 재요청 불명 상태로 남긴다.

`requirements_satisfied`는 **그 시점에 선언한 head 검사 집합**에만 적용된다. 서버가 실제로 요구하는 검사 전체, test-merge 대상/같은 이름의 commit status, branch rules/우회/승인·enforced·PR-ready·merge 수락을 뜻하지 않는다. off/manual의 빈 선언은 빈 집합일 뿐 원격 인수 보장이 아니다. 관측 중 Run version·정책·PR 대상이 바뀌면 실제 관측을 보존하고 basis_current/requirements_satisfied를 false로 저장한다. 이를 과거 성공 덮어쓰기나 자동 재조회로 해결하지 않는다.

관측 receipt와 `checks.observed` event는 같은 tx다. `run check_observation`의 `check_observation: {command_id}`로 당시 기록을 읽으며, 저장된 동일 명령 replay는 외부 호출 없이 receipt를 반환한다. 변경 payload의 같은 명령 ID는 충돌이다. 원격 수집은 총 30초이며 각 provider 조회의 한도도 적용한다. 외부 쓰기/모델 호출/자동 재시도는 없다. 읽기 요청 자체에 별도 queue/effect를 추가하지 않으므로 최초 동시 요청이나 저장 실패 후 사용자의 명시 재요청은 읽기를 반복할 수 있다. 저장 실패에는 성공 receipt를 반환하지 않고, 과거 receipt를 다시 읽는 행위는 새 인수 자격을 발급하지 않는다.


### 적용 중인 ruleset 규칙 관측

`BranchRulesReader.ReadBranchRules`는 등록 repository/짧은 branch 이름으로 GitHub의 `/rules/branches/{branch}`를 읽는다. 저장소뿐 아니라 조직 등 상위 수준에서 해당 branch에 적용되는 active 규칙을 서버가 선택한다. evaluate/disabled 규칙은 이 목록에 포함되지 않으며 branch 존재 자체를 증명하지 않는다. 자체 wildcard/상속 해석기를 추가하지 않는다.

관측 scope는 `active_rulesets`다. 규칙 type·ruleset ID·source type/source와 parameters 원문을 보존하며, 처음 보는 규칙이나 parameter를 삭제하거나 충족으로 처리하지 않는다. 숫자 identity를 부동소수점으로 변환하지 않는다. parameter는 생략/null과 빈 object를 구분하고 해석은 후속 판정 계층에서 수행한다. known repository/organization source가 등록 대상과 다르면 거부한다.

한 번의 목록 조회는 page 100개/최대 10페이지와 총 10초로 제한한다. 짧은 마지막 페이지로 종료를 확인하며 10번째 full page는 미확인 오류다. null·중복·identity 누락·손상·권한/404·부분 페이지 오류를 빈 규칙으로 바꾸지 않는다. repository ID/이름은 조회 앞뒤에 대조한다. 전체 GET은 일반 3회/최대 12회이며 재시도·쓰기·모델 호출이 없다. 페이지 사이 동시 변경을 원자적으로 관측했다고 주장하지 않는다.

이는 classic protection, ruleset의 bypass actor/현재 호출자 권한, 현재 후보의 검사·승인 충족을 포함하지 않는다. 빈 active 목록도 무보호/병합 허가가 아니다. 후속 qualification에서 두 보호 체계와 우회 관측을 결합해야 하며 이 primitive만으로 enforced·PR-ready·merged 또는 I13 폐기를 활성화하지 않는다. 근거: [GitHub branch 적용 규칙 조회](https://docs.github.com/en/rest/repos/rules#get-rules-for-a-branch).

### ruleset 상세와 우회 사실

`RulesetReader.ReadRuleset`는 등록 repository와 알려진 ruleset ID로 `includes_parents=true` 상세를 읽고, 실제 ID·source·target·enforcement·규칙·조건·bypass actor/mode를 보존한다. 응답에 주어진 self URL을 따라가지 않으며 같은 repository API로 상위 ruleset을 조회한다. repository ID/이름을 앞뒤 대조하며 총 10초/3GET이고 쓰기·재시도는 없다.

`bypass_actors`는 API 호출자에게 ruleset 쓰기 접근이 없으면 숨겨질 수 있다. 누락/null은 미확인으로 유지하고 명시적인 `[]`와 구분한다. Team/Integration 등 actor ID와 DeployKey의 null ID 의미를 보존한다. 알 수 없는 actor type/mode나 규칙은 관측 사실이며, 자동으로 안전하다고 해석하지 않는다. disabled/evaluate도 실제 값으로 남기고 active로 승격하지 않는다. 필수 identity/규칙 배열 누락·손상·403/404는 미확인 오류다.

한 상세를 읽었다는 이유만으로 branch 적용·현재 호출자의 실효 권한·우회 불가를 판정하지 않는다. 후속 인수 계층은 branch 적용 목록의 source/type/ID/규칙과 상세를 대조하고, 변동·숨겨진 bypass·미지원 조건에서는 enforced 판정을 보류한다. classic 보호도 함께 확인해야 한다. 근거: [ruleset 상세 및 bypass 필드 가시성](https://docs.github.com/en/rest/repos/rules#get-a-repository-ruleset).

### 프로젝트 보호 사실의 명시 관측과 저장

`admin observe-protection`의 `protection_observe`는 `{command_id, project_id, remote_id, policy_revision, policy_hash, reason}`이다. project owner/operator만 현재 승인 정책·repository·stable 등록에 고정해 읽는다. 별도 Run/worker/큐·모델 Attempt·원격 쓰기를 만들지 않으며 일반 workflow나 매 Slice의 자동 필수 조회로 붙이지 않는다. `admin read-protection`의 `protection_observation: {project_id, remote_id, command_id}`는 저장한 당시 기록만 반환한다.

수집은 active 목록 → classic 설정 → 목록의 각 ruleset 상세 → active 목록 재확인 순서다. 출처·규칙/parameter 전체 집합을 순서와 무관하게 대조하고 상세의 target=branch/enforcement=active 대응도 확인한다. 상세는 최대 16개, 전체 수집은 30초/최대 75GET이다. 숨겨진 bypass와 classic 선택 필드는 그대로 미확인 값으로 남긴다. 404도 classic 보호 없음으로 단정하지 않는다. 수집 실패·source 변경 시 유효하게 읽은 부분 관측과 안전한 failure code를 함께 저장한다.

receipt scope는 `server_protection_facts`다. `sources_consistent`는 위 출처/규칙 대조의 결과이며 **우회 불가·검사 충족·보호 qualification이 아니다.** 특히 상세의 bypass=null과 알 수 없는 규칙/actor가 남아 있어도 출처끼리는 일치할 수 있다. `basis_current`는 저장 직전 로컬 정책·project/remote snapshot 일치다. 조회 중 정책이 바뀌면 원래 정책과 실제 관측을 보존하고 false로 남긴다. 둘 다 과거 수집 시점의 사실이며 저장 receipt 재조회로 현재성이나 원자 snapshot을 보장하지 않는다. 상세 bypass가 조회 후 변경되는 것도 상시 감지하지 않는다.

040 원장은 project/remote/command별 불변이며 동일 명령 replay는 네트워크 호출 없이 당시 receipt를 반환한다. 다른 payload의 같은 명령은 conflict다. 원격 오류는 부분 관측이지만 저장 오류에는 receipt를 반환하지 않는다. 첫 동시 요청이나 저장 실패 후 명시적인 새 호출은 읽기를 중복할 수 있으며 자동 재시도하지 않는다. 저장 JSON은 1 MiB로 제한하고 초과 사실을 잘라 성공 저장하지 않는다. protected baseline 인수는 이 사실에 현재 actor 우회·server required set/후보/사람 승인 조건을 추가로 평가해야 한다.

### 실제 원격 commit object 관측

`RemoteCommitReader.ReadCommit`는 등록 repository와 exact OID로 Git commit object의 실제 tree OID와 순서 있는 부모 OID를 읽는다. repository identity를 앞뒤 확인하고 GET 3회/총 10초로 제한한다. 누락/null parents를 root commit으로 만들지 않으며 명시 빈 배열만 root 사실이다. 중복/잘못된 부모·다른 OID·tree 누락·repository 교체·조회 불가는 실패다. 부모가 16개를 넘는 object는 이 capability에서 지원하지 않는다.

이 관측은 서명 검증, PR 병합, 최종 후보 검증이나 정리 권한을 단독으로 증명하지 않는다. 후속 원격 통합 확인은 실제 merged PR identity/result OID와 검증 후보의 tree/부모 관계·보존 증거를 함께 대조해야 한다. 원격 object를 읽는 동안 fetch/ref 변경이나 원격 쓰기를 수행하지 않는다. 근거: [GitHub Git commit object 조회](https://docs.github.com/en/rest/git/commits#get-a-commit-object).


### 병합된 PR의 후보 대응 확인과 후처리 재개

`observe_pr`는 이미 merged인 PR에서 선택적 `RemoteCommitReader`와 `CandidateIntegrationInspector`가 구성돼 있으면 `remote-tree-v1` 확인을 수행한다. 최초 연결도 지원하며 새 명령·워크플로우·실행 큐를 만들지 않는다. 완료 Run의 실제 final 증거·검증 batch/contract와 고정 PRLink 후보를 다시 대조한다. 이어 actual resulting OID의 commit/tree/순서 있는 parents를 읽고, 로컬의 정확한 후보 OID가 실제 첫 부모를 포함하는지와 candidate tree를 확인한 뒤 PR identity/head/base branch/result/병합 시각을 다시 읽는다. 움직이는 PR base OID를 과거 병합 base로 사용하지 않는다.

지원 관계는 부모 1개 또는 2개이며 두 부모이면 둘째가 정확한 candidate OID여야 한다. 실제 결과 tree가 확인한 candidate tree와 같고 첫 부모가 후보에 포함돼야 한다. 부모 한 개라는 사실을 squash 전략의 증명으로 표현하지 않는다. 다중 commit rebase, 후보에 없는 새 base, 추가 결과 변경, 객체 부재 등 이 관계로 증명할 수 없는 병합은 미확인으로 남긴다. 자동 fetch·새 검증·재작업·병합 쓰기로 확대하지 않는다. 이 제한은 병합 실패 판정이 아니라 **로컬 잔여물 자동 폐기에 필요한 대응 증명의 지원 범위**다.

receipt의 `merge`에는 실제 부분 관측과 `failure_code`를 보존한다. 저장 직전 프로젝트·후보·link를 다시 확인하고, 확인 성공일 때만 `remote_merge_confirmed:<run_id>` completed effect와 PR receipt/event·기존 후처리 재평가를 같은 tx로 저장한다. 저장 실패는 모두 rollback하고 성공 receipt를 반환하지 않는다. 이미 확정된 동일 관계나 동일 명령의 replay는 새 정리 예산을 발급하지 않는다. 명령 replay는 네트워크도 사용하지 않는다. 후처리가 아직 pending이면 첫 claim 정책을 그대로 쓰고, blocked/executing이면 기존 관리 기한을 최소 5분으로 연장하면서 이전 blocker를 지운다. 자원별 사용 횟수와 성공 영수증은 유지한다.

이 사실은 과거 병합 결과와 검증 후보의 대응이다. 보호 qualification·현재 stable 포함 상태·원격 병합 요청 승인·최초 merged goal의 수락을 대신하지 않는다. 자동 폐기는 I13의 bundle/증거 보존·현재 exact tip·다른 worktree·소유 marker·expected-old 삭제를 별도로 통과해야 한다. daemon은 기존 PR provider와 Git inspector로 이 capability를 조립하며, provider 미구성 시 단순 PR 기록에 거짓 확인을 추가하지 않는다. 실제 TLS reader, authenticated HTTP/SQLite 확인·rollback, 임시 Git의 보존/삭제/저장 유실 복구를 분리 검증했고 실제 운영 GitHub 변경은 수행하지 않았다.


### 보호 기준점의 구조 판정

`observe-protection`의 새 기록에는 `baseline_assessment`를 같은 불변 receipt에 저장한다. `baseline-structure-v1` / `server_baseline_structure` 범위이며 status는 `confirmed`, `unconfirmed`, `not_requested`다. 구조 판정은 이미 수집한 사실의 순수 Go 평가다. 추가 네트워크·AI·Run·큐·실행권을 만들지 않는다. off/manual은 not_requested로 유지하고 원격 보호를 경량 작업의 필수 조건으로 올리지 않는다.

요청이 enforced이면 최신 로컬 정책 snapshot을 전제로 **PR 경유, force push 차단, 삭제 차단, 정책이 요구한 모든 name/App의 strict 필수 검사**를 증명해야 한다. 삭제/강제 갱신은 기준 branch의 이력을 검증 없이 교체할 수 있는 경로이므로 기준점 판정에 포함한다. unknown/null/any-App(-1)은 신뢰한 출처를 대신하지 않는다. 각 보장의 witness에는 classic 또는 ruleset 출처/ID·rule·check를 기록하고 부족한 보장과 검사를 분리 반환한다. 이 기록을 supplied PASS로 취급하지 않고 저장/읽기 시 원래 사실과 v1 계산을 대조한다.

classic에서는 enforce_admins=true를 요구한다. PR 보장은 실제 review 규칙과 명시적으로 비어 있는 users/teams/apps 우회 목록, ref 보호는 false가 확인된 allow_force_pushes/allow_deletions, 검사 보장은 strict=true와 정확한 App binding에서 얻는다. review 수 0도 PR 경유 규칙일 수 있으므로 사람 review 수를 임의로 추가 요구하지 않는다. 사람의 exact candidate/action 승인은 후속 인수에서 별도로 확인한다.

ruleset에서는 앞뒤 active 목록·상속 출처·상세의 적용/규칙 대응이 확인되고 bypass_actors가 명시적으로 빈 배열인 Repository/Organization 계층만 보장에 사용한다. pull_request 모드의 bypass도 검사 우회가 가능하므로 비어 있는 목록과 같게 취급하지 않는다. actor별 우회 예외 해석은 아직 지원하지 않는다. strict 검사에는 creation 예외가 없어야 한다. 미지 규칙/parameter 원문은 보존하고 그 추가 요구를 충족했다고 선언하지 않는다.

독립된 서버 규칙은 더 강한 조건으로 결합된다. 따라서 PR을 classic이, 검사/ref 보호를 우회 없는 ruleset이 증명하는 조합을 허용한다. classic 조회가 404/권한 오류로 미확인이어도 그것을 ‘보호 없음’으로 바꾸지 않는다. 해당 계층은 증명에서 제외하며, 별도로 확인한 ruleset만으로 모든 보장이 성립하면 구조 판정은 가능하다. 반대로 사용할 계층의 source/bypass가 미확인이면 그 계층은 보장을 공급하지 못한다. 전체 사실의 `sources_consistent=false`와 일부 독립 계층에 근거한 `baseline_assessment.status=confirmed`는 이 때문에 함께 존재할 수 있다.

**confirmed는 수집 당시 서버의 최소 보호 구조다.** 모든 실효 required check·추가 규칙의 충족, 현재 PR의 head/test-merge/동명 status, 현재 후보의 승인/acceptance, merge queue·stack의 처리, 실행 시점의 actor 권한·재확인은 포함하지 않는다. 이 값만으로 baseline_mode를 활성화하거나 PR-ready/merged/원격 쓰기 권한을 발급하지 않는다. 여러 GET의 비원자성·관측 이후 설정 변경·관리자가 설정 자체를 바꾸는 운영 권한도 남는다. 기록 재조회는 최신 판정이 아니다.

과거 assessment 없는 receipt는 그대로 반환하며 읽을 때 새 판정으로 소급 승격하지 않는다. 평가 규칙을 바꾸려면 버전을 올리고 과거 버전의 읽기/검증 의미를 보존한다. 근거: [classic 우회와 관리자 적용](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches), [ruleset의 결합 방식](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets), [ruleset parameter와 우회 계약](https://docs.github.com/en/rest/repos/rules).

### 실제 PR 검사 대상과 동명 commit status 관측

`CommitSignalsReader`는 exact repository/OID의 최신 commit status 전체와 check 존재 여부를 읽는다. combined status의 SHA/repository/total_count와 페이지 길이를 대조하고 최대 1,000개 context/10페이지로 제한한다. null·누락·부분 페이지·중복 ID/context(case-insensitive)·상한 초과·조회 불가는 빈 결과가 아니다. check 조회는 App/name을 제한하지 않는 존재 확인이며 성공 판정이나 전체 check 목록이 아니다. source-bound 검사는 기존 `CurrentCheckReader`의 역할을 유지한다. commit status에는 신뢰 App 출처를 만들어 넣지 않는다.

한 OID의 관측은 앞뒤 repository identity와 두 차례 동일한 status/존재 사실을 확인하며 총 10초, 최대 GET 24회다. 변경을 발견하면 내부 재시도하지 않는다. PR 단위 `PRCheckTargetReader`는 exact head/base를 입력받아 PR→head/test-merge 사실→PR을 최대 30초/GET 50회 안에서 확인한다. 일반적인 단일 페이지 경우 GET 14회이며 모델 호출은 없다. 조회는 원자적 서버 snapshot이나 이후 변경 차단을 뜻하지 않는다.

`github-check-target-v1`은 열린 동일 repository PR의 mergeability와 test-merge OID가 확인되어야 한다. test merge에 check 또는 status가 있으면 그 OID를 검사 대상으로 선택하고, 둘 다 명시적으로 없을 때만 HEAD를 선택한다. test merge 조회 불가·mergeability 불명·head/base/test-merge 변경·fork는 HEAD 성공으로 우회하지 않는다. 동명 status의 실패는 원래 값으로 남겨 후속 필수 검사 평가에서 성공 check와 함께 대조한다. supplied target OID/kind는 원래 사실에서 재계산한 값과 같아야 한다.

이 provider 관측 port와 실제 HTTP adapter는 아래 명시 서버 검사 경로의 공통 커널 receipt에 연결한다. 기존 `policy_head_checks`의 의미는 바꾸지 않는다. 대상 선택만으로 PR-ready·merge·보호 qualification을 주장하거나 머지 쓰기를 수행하지 않는다. 특히 acceptance의 게시 OID와 서버 선택 대상이 다르면 현재 head 게시를 그대로 재사용할 수 없고 별도 지원·승인 계약이 필요하다.

근거: [검사 대상·동명 status의 GitHub 판정](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks), [combined status와 context 계약](https://docs.github.com/en/rest/commits/statuses), [check 존재 조회](https://docs.github.com/en/rest/checks/runs).

### 적용된 필수 status-check 집합의 기록

`observe-protection`의 새 receipt에는 `required_checks`를 함께 저장한다. `required-status-checks-v1` / `server_required_status_checks` 범위이며 status는 `complete`, `incomplete`, `not_requested`다. 기존 수집 사실의 순수 평가이고 네트워크/AI 호출을 추가하지 않는다. off/manual에서는 not_requested다. 과거 nil 기록은 재조회 시 새 집합으로 자동 승격하지 않는다.

complete에는 현재 로컬 정책과 모든 수집 계층의 일치가 필요하다. classic의 context/check 목록과 적용 ruleset의 required_status_checks를 **프로젝트 선언 목록으로 필터링하지 않고** 합친다. 같은 이름이라도 계층별 요구와 source/ruleset ID를 유지한다. classic legacy context, null/any-App은 App binding 없는 요구로 남으며 신뢰한 검사 출처를 만들어 넣지 않는다. ruleset bypass나 loose 검사도 요구를 없애는 근거가 아니다. strict/ref 보호와 actor 허용 여부는 별도 구조/인수 평가의 책임이다.

classic 응답의 required_status_checks가 명시 null이면 `required_status_checks_absent=true`를 기록한다. 필드 누락이나 예전 nil 기록과 구분한다. HTTP 404/권한 불명은 여전히 보호 부재가 아니며 ruleset만 확인했다고 전체 목록을 complete로 만들지 않는다. 필요한 목록 누락·미해석 required_status_checks parameter·출처/정책 변경은 incomplete다. 이 때문에 최소 보호 구조 confirmed와 전체 검사 목록 incomplete는 함께 존재할 수 있다.

required_status_checks 외 ruleset 요구는 `other_rules`에 출처/종류를 남기고 원문은 부모 receipt에서 보존한다. **complete는 이 종류의 status-check 목록만 수집됐다는 뜻**이며 required workflow·review·deployment·merge queue 등 나머지 규칙을 충족했다는 뜻이 아니다. classic의 review 등 다른 사실도 원래 receipt에 남는다. 후속 qualification은 다른 규칙을 명시 지원하거나 unsupported로 남겨야 하고 단순히 무시할 수 없다.

요구/다른 규칙은 각각 최대 1,024개다. 초과하면 incomplete와 원인을 남기고 전체를 확인한 것으로 표시하지 않는다. 저장/읽기에서 v1 결과를 원래 사실과 재계산해 대조하며 공급된 complete 값만 신뢰하지 않는다. 기존 receipt 원장의 같은 tx/크기 제한·명령 replay·owner/operator 경계를 사용한다. 특정 PR의 검사 대상·검사 성공·사람 승인·머지 권한은 여전히 별도로 연결한다.

### 명시 서버 status-check 관측의 커널/API 연결

`run observe_server_checks`는 기존 `check_coverage` 명령 DTO와 `check_observation` 조회를 사용한다. owner이면서 operator인 주체와 설정된 provider, requested mode=enforced가 필요하다. 미구성/다른 mode는 unsupported이며 worker는 사용할 수 없다. `observe_checks`의 가벼운 기존 경로는 head 검사만 수행하고 추가 보호/target 호출을 하지 않는다.

새 receipt scope는 `policy_and_server_status_checks`, 현재 `server.version`은 `server-status-checks-v2`다. 같은 정책에 묶인 보호 사실/전체 required 목록, 검사 전후 target 관측, 정책+서버 요구의 check를 `server`에 보존한다. 이 scope의 최상위 Entries는 빈 배열이며 선택 대상과 무관한 HEAD 성공을 중복 요구하지 않는다. 추가 테이블·큐·실행 Attempt를 만들지 않는다. 명령 ID namespace는 기존 검사 관측과 공유하되 다른 scope로 재사용하면 conflict다. 같은 scope/payload replay는 저장된 사실만 반환한다.

정책과 서버의 name/App 요구를 합쳐 최대 32개의 출처 고정 check로 읽는다. 같은 check는 한 번 읽고 서버 규칙에 없더라도 정책 요구를 빠뜨리지 않는다. any-App/legacy 요구는 동일 이름의 명시 정책 App이 있으면 그 더 좁은 출처로 확인하며, 출처가 없으면 required_source_unsupported다. 이는 commit status만 성공하면 신뢰한 App 검사를 대체한다는 뜻이 아니다. 실제 선택된 OID의 current check/suite/Actions attempt 증명과 동명(case-insensitive) status를 **모든 요구**에 함께 평가한다. 동명 pending/failure/error는 성공 check를 PASS로 만들 수 없다.

target 관측을 검사 전후에 대조한다. head/base/test-merge/선택 대상/관측 status 또는 check 존재가 바뀌면 check_target_changed다. target이 test merge이면 그 OID로 승인·증명·게시한 acceptance의 정확한 ID/marker가 필요하다. HEAD 게시만 있으면 acceptance_target_unsupported다. 관측 명령에 test_merge_oid를 지정하면 선택 대상도 일치해야 한다. HEAD 전용 observe_checks는 이 필드를 거부한다. unknown/누락/비성공은 새 쓰기나 재시도 루프를 만들지 않는다.

`requirements_satisfied`는 선택 대상에서 정책+서버 status-check 목록을 확인한 결과에만 해당한다. 보호 구조 판정, other_rules의 required workflow/review/queue, 사람의 실제 merge 행동 승인, 현재 actor의 규칙 우회 여부는 후속 qualification이다. 이 API는 Run goal/status/version·worker 발급·원격 쓰기 권한을 바꾸지 않는다. 같은 tx에서 최종 로컬 Run/정책/link/project basis를 다시 확인하고 receipt+event를 저장하며, 실패하면 둘 다 rollback한다. 중첩 보호 사실은 수집 snapshot이고 receipt 최상위 basis_current가 저장 직전의 로컬 유효성을 나타낸다. 여러 provider GET을 원자적 서버 판정으로 표현하지 않는다.

현재 구현은 server-status-checks-v2만 지원한다. 개발 중 폐기된 v1 형식의 판정·역사 조회·호환 테스트는 제거한다. 운영 이전은 이번 신규 구현 범위가 아니다.

외부 수집은 전체 60초, 분리된 저장은 최대 5초다. 명시 action에만 HTTP client/header·서버 response deadline 70초를 적용하고 더 짧은 호출자 취소를 따른다. 기존 일반 요청의 10초 header/30초 client·서버 제한은 유지한다. 실제 11초 응답/짧은 서버 write deadline 시나리오에서 기존 연결이 10초에 끊기는 Red를 재현해 교정했다. payload/receipt는 기존 strict JSON 1 MiB 제한을 유지한다. 큰/느린 조합은 확인 불가나 저장 오류로 나타나며 절반의 receipt를 성공 반환하지 않는다.

### R6 실패 확인 뒤 새 원격 행동 승인

`retry_remote` control은 remote_retry에 command_id·kind(git_sync/create_pr/publish_acceptance/merge_pr)·previous_effect_id·expected_run_version·candidate_oid·reason을 받는다. owner/operator의 새 명시 승인으로 동일 후보·대상·정책을 재확인하며, 현재 effect가 failed인 경우에만 새 effect ID를 발급한다. 최초 행동을 포함해 Run/종류별 총 3회 상한이며 SQLite 원장으로 보존한다. 기존 command replay는 새로운 발송을 만들지 않고 새 retry command replay는 원래 receipt다.

unknown/executing/pending/succeeded/cancelled는 이 경로로 재발송할 수 없다. unknown은 기존 명시 관측을 사용한다. 새 effect는 기존 driver의 후보/권한/원격/보호/검사·발송 직전 확인을 다시 거치며 승인 receipt 자체가 성공·병합 증명은 아니다. Sync의 로컬 process operation도 새 effect에 묶인다. 이전 effect와 관측/실패 이력은 덮어쓰지 않으며 `remote_retry_history`에서 승인 연결을 조회한다. 새 정책/다른 후보를 이전 실패의 재시도로 몰래 대체하지 않는다.
