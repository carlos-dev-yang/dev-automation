# I03 — 실행·취소·정리·재시작

[오버뷰](README.md) · P1 fake / P2 실제 · 선행 [I00](00-contracts.md), [I01](01-storage.md), [I02](02-kernel.md) · 연결 [I05](05-verification.md)

## 1. 범위

예정 위치: `internal/kernel/lifecycle.go`, 공유 `internal/adapters/process/`, AI 어댑터 `internal/adapters/localexec/`, `internal/adapters/workspace/`, 자원별 cleanup 구현.

AgentExecutor는 작업 결과를 만드는 어댑터다. 자체 workflow·완료 판정·무제한 재시도를 갖지 않는다. 첫 구현은 fake와 로컬 CLI 하나다. 컨테이너·원격 agent pool·도구별 훅은 보류한다.

## 2. 실행 요청과 핸들

StartRequest에는 operation key, Attempt ID, role, cwd, 계약/실행 입력 manifest 참조, 요청/실효 모델·effort, session_policy(fresh 기본), summary 참조, deadline, 전달할 환경·입출력 경로가 있다. 비밀 값은 로그·원문 계약에 넣지 않는다. 셸 문자열 조립 대신 명령과 argv를 분리하고, 셸이 필요한 프로젝트 검사는 그 사실을 trusted check 정의에 기록한다.

ExecutionHandle에는 adapter/version, session marker, PID/프로세스 그룹, 시작 식별, runtime 경로가 들어간다. PID 숫자만으로 재시작 후 실행을 식별하지 않는다. 필드는 어댑터별 차이를 허용하되 Observe가 `running, exited, absent_confirmed, unknown`을 구분할 수 있어야 한다.

Start는 다음 중 하나를 반환한다.

- `started`: 실행 식별과 핸들이 있음.
- `not_started`: 외부 실행이 없었음을 확인. 안전한 제한 재시도 가능.
- `unknown`: 호출 중 장애로 실행 여부를 확정 못함. 먼저 Observe/운영 확인.

## 3. 정상 생명주기

1. 커널이 claim·budget·start effect를 저장한다.
2. WorkspaceProvider가 관리 경로·브랜치·기준 커밋과 소유권을 확인한다. 부분 생성 결과도 resource로 남긴다.
3. 계약·입출력 파일을 준비하고 CLI를 시작한다. 실행 식별을 저장한다.
4. Observe가 종료·기한·취소를 확인한다. 출력은 제한된 크기로 runtime 파일에 수집하고 잘림 여부를 표시한다.
5. worker가 SubmitAttempt를 호출하면 커널은 receipt를 먼저 반환한다. 그 뒤 추가 변경 권한을 닫고 종료/회수한다.
6. worker가 자발 종료하면 exit 0을 암묵적 제출 계기로 회수한다. 필수 보고·후보 요건은 그대로 검사한다. 변경 작업의 dirty 소스·필수 보고 누락은 submission_incomplete이며 I05 §2의 P2 기본 정책(조건 충족 시 같은 Step의 자동 마무리 Attempt 1회, 재실패/불명확 시 대기)으로 연결한다. exit 0 자체가 PASS는 아니다. needs_decision은 종료·회수 뒤 검증 대신 결정 대기로 연결한다.
7. 로그·사용량·보고·수정 결과를 회수하고 필수 자원을 정리한다.
8. 종료 확인과 기록이 끝나면 Step은 검증으로 이동한다. **Workspace reservation은 유지한다.** 후보 확정·검사·평가가 끝난 뒤 커널이 해제한다.

## 4. Stop·Collect·Cleanup 분리

| 단계 | 입력 | 결과 |
|---|---|---|
| Stop | 핸들, 이유, 협력 종료 기한, 강제 종료 기한 | 종료 확인 또는 unknown |
| Collect | 종료된 핸들, 출력 manifest | exit 정보, 사용량, artifact, 잘림·누락 정보 |
| Cleanup | owner resource 목록, 보존 정책 | 정리 완료/필수 blocked/비필수 warning |

Stop이 성공해도 Collect가 실패할 수 있다. Collect가 성공해도 Cleanup이 실패할 수 있다. 각 결과를 별도로 저장하고, 원래 작업을 재실행하지 않고 실패한 관리 단계만 재시도한다.

취소된 context를 그대로 cleanup에 넘겨 즉시 실패하게 하지 않는다. 커널은 제한된 별도 관리 기한으로 회수·정리한다. 그 기한도 끝나면 미완료 자원을 기록하고 대기한다. 무제한 background 정리는 없다. 외부 Stop/Collect의 timeout이 실패 기록까지 취소하지 않도록 결과·blocker·effect 종료 기록에는 새로 시작하는 짧고 유한한 관리 context를 쓴다. 실패 시 같은 effect의 시도 횟수를 유지하며 한도 내에서만 재시도한다.

## 5. 자원 소유·보존 표

| 자원 | 소유·정리 원칙 | 실패 시 |
|---|---|---|
| worker/child 프로세스 | Attempt 핸들로 확인한 대상만 종료 | 생존/불명은 Workspace 재사용 차단 |
| CLI 임시 세션·입출력 | 작업용 tmp는 소유 확인 후 삭제, 결과는 먼저 보존 | 결과 회수 실패는 evidence 대기 |
| 관리 공간/worktree | Attempt 동안 유지. Run 완료 뒤 I13이 결과 보존·머지/참조 확인 후 Run worktree 제거; stable_view 유지 | 손상/불명·미보존 진행은 해당 공간 보류 |
| 검사용 포트·서버 | 해당 operation이 생성한 resource만 종료 | 충돌 가능 자원은 blocked |
| 사용자 캐시·DB·원본 파일 | cleanup 대상 아님 | 추정 삭제 금지 |
| 로그·증거 | 유효 기록이 참조하면 보존 | 보존 실패는 완료 차단, 비필수 tmp 청소는 warning |
| 원격 브랜치·PR | 일반 cleanup 대상 아님 | 취소로 자동 삭제·닫기 금지; 별도 행동 권한 |

자원 분류는 코드의 자원 정책으로 정한다. AI에게 ‘이 파일은 필요 없어 보이니 삭제’라고 맡기지 않는다. 같은 cleanup 재호출에서 이미 없고 소유 확인이 된 자원은 완료로 처리한다. 경로가 바뀌었거나 소유가 불명확하면 삭제하지 않는다.

## 6. WorkspaceProvider

프로젝트 등록으로 stable_ref와 재사용 stable_view, Run worktree 생성 위치를 지정한다. 변경성 작업은 항상 Run 소유 worktree에서 한다. 조회마다 새 worktree를 만들지 않으며 풀 관리자를 만들지 않는다. identity(project/repo/canonical path/mode), Run worktree의 고정 생성 소유자(created_for_run_id)와 현재 reservation owner/generation, Run의 branch·base/progress/checkpoint/candidate 보존 참조를 구분한다. repo common dir와 허용 경로를 확인한다.

작업 브랜치는 설정 prefix와 Run 연결로 생성한다. 같은 이름이 있다고 소유로 간주하지 않는다. 재사용 시 이전 실행 종료·필수 정리·이전 결과 보존·dirty 상태를 확인하고 준비 의도를 기록한 뒤 branch/base를 설정한다. 사용자 원본 변경은 자동 포함하지 않고 reset/clean하지 않는다. Run별 worktree는 작업 분리 수단이며 보안 격리 기능이 아니다.

bootstrap은 등록된 명령·입력/버전·시간 한도로 실행한다. 준비 중에도 취소·부분 실패 자원·비용을 기록한다. 지정한 캐시는 재사용 가능하되 ignored 파일 전체를 캐시로 취급하지 않는다. 환경 ERROR와 작업 품질 FAIL을 구분한다. 캐시 자동 무효화/풀 관리자는 나중에 추가한다.

결정/quota 대기 시 프로세스 슬롯을 돌려주더라도 공간은 별도다. 진행 commit·필요 입력이 보존돼 재구성 가능한 경우에만 free로 바꾸고, 그렇지 않으면 해당 공간을 blocked로 남긴다. 재개 때 저장한 branch/진행/입력 기준을 검증한다. 종료 불명은 시간 만료만으로 해제하지 않는다.

진행 보존은 `reconstructible`(commit/필수 입력으로 재구성 가능)과 `retained_in_place`(dirty worktree 자체를 유지)를 구분한다. 전자만 다른 용도로 공간을 반환할 수 있다. 후자는 needs_decision 답변 후 같은 Run/세대·진행 상태·종료/정리 확인을 거쳐 blocked → held로 재개할 수 있다. 답변 전에 commit하도록 강제하지 않으며, dirty가 있다는 이유만으로 같은 소유자의 재개를 영구 차단하지 않는다.

검증까지 같은 reservation generation을 유지한다. worktree 생성/삭제 등 짧은 공통 관리 작업만 직렬화하며 전체 작업의 전역 repo lease는 만들지 않는다. Run terminal 뒤 등록 자원의 자동 폐기는 I13으로 연결한다. 호스트 전체/미등록 자원의 GC는 초기 비활성이다. 자원 폐기는 활성 참조·미보존 변경·소유/보존 정책을 확인하며 remote branch/PR은 삭제하지 않는다.

### 6.1 조회·planning의 cwd

코드가 필요한 inquiry와 초기 planning은 stable_ref를 immutable OID로 해석하고 manifest에 repo/ref/OID/관측 시각을 남긴다. 프로젝트당 하나의 관리되는 detached stable_view를 준비·재사용하며 source checkout을 그대로 쓰지 않는다. 조회 전에 공통 reservation으로 공간을 획득하고 clean 상태/target OID를 확인한다. 조회 사이에만 view를 갱신하며 stable ref의 전진이 실행 중 cwd를 바꾸지 않게 한다. 의존성 bootstrap은 기본 생략한다.

같은 stable_view의 조회는 처음에는 순차 실행한다. 별도 Run worktree의 변경 작업과는 진행할 수 있고, 요청별 worktree·공유 reader lock·범용 병렬 scheduler는 만들지 않는다. 조회 종료 후 source 변경이 있으면 답변의 근거 일관성을 수락하지 않고 view를 blocked로 둔다. 해당 역할은 OS read-only 보장을 갖지 않으므로 소유/진행 확인 없이 변경을 삭제하지 않는다.

`stable_view`는 동일 resources 원장에 `owner_project_id`, `ownership=shared`, `cleanup_phase=project`로 등록한다. Run 소유 자원과 프로젝트 소유 자원은 DB 제약으로 구분하며 Run 후처리의 대상 조회에 프로젝트 view를 포함하지 않는다. 준비 effect가 기존 workspace reservation을 먼저 획득하고 generation을 증가시킨다. 실제 준비 완료를 확인하면 같은 generation을 조회 Run에 넘기며 Attempt claim이 다시 증가시키지 않는다. 준비 중에는 마지막으로 확인한 source spec을 유지하고 원하는 새 spec은 effect payload에 둔다. 미실행 취소가 generation을 소비할 수 있으므로 물리 provider는 이전보다 높은 generation을 수용하되 이전 세대 callback은 거부한다.

준비 전 취소는 pending effect를 cancelled로 확정한 뒤 점유를 해제한다. preparing marker 이전에 확실히 거부된 준비는 미실행 실패(failed effect + blocked resource)로 기록한다. 읽기 전용 복구로 이전 세대의 clean/소유 상태 또는 최초 생성 전 부재를 확인한 뒤 cancelled+planned로 바꿔 취소·점유 반환을 허용한다. marker 쓰기 시작 이후 오류는 결과 불명으로 유지하며 같은 준비를 재실행하지 않는다. 준비 중 취소는 unknown 실행 관측이 끝나기 전 terminal/재사용을 허용하지 않는다. terminal tx는 정상적으로 회수된 조회의 held reservation을 반환한다. dirty 관측이 있으면 blocked를 유지하며 자동 reset/clean으로 해소하지 않는다. 확인된 source OID/ref와 실행 generation은 후속 입력 manifest에 각각 연결한다. `SourceBinding(project_id, repo_id, ref, oid, observed_at)`은 Plan snapshot·ExecutionContract·입력 manifest·답변 candidate manifest에 고정한다. observed_at은 실제 준비가 확인되어 기록된 시각이며 현재 브랜치의 최신성을 뜻하지 않는다. generation은 별도 ExecutionBinding 값으로 재예약 권한을 나타낸다. 계획 활성화/claim/start/candidate에서 현재 프로젝트 자원·성공한 준비 effect·공통 reservation과 고정 출처를 대조한다.

준비/재사용 검사는 clean·고정 OID를 요구하지만 실행 후 관측은 dirty/변경 OID도 회수할 수 있어야 한다. 소유가 유지된 변경은 수집 실패로 숨기지 않고 dirty로 보존한다. 조회 source가 변하면 자동 마무리 Attempt를 발급하지 않고 결정 대기/blocked로 둔다. 소유 자체가 불명확하면 해당 공간을 채택하지 않는다. 초기 구현은 inquiry에 이 경로를 연결하며 초기 planning 적용은 I08의 승인·계획 계약과 함께 확장한다.

코드가 필요 없는 inquiry는 소유권이 기록된 runtime 임시 cwd를 사용한다. 기존 Run 재계획은 정지·회수된 자기 worktree의 명시적 진행 자료도 입력받을 수 있으며 stable 조회로 위장하지 않는다. needs_decision의 질문/답변은 해당 Run 상태 조회이므로 stable_view를 기다리지 않는다.

## 7. 재시작 시 확인 순서

```text
daemon start
  acquire singleton ownership
  load nonterminal attempts/effects/reservations/resources
  for each record:
    allocated + spawn가 없다는 증거 있음 -> 취소/재예약 가능
    starting/running/unknown -> adapter Observe
    alive -> 복구 정책으로 Stop, 확인 전 새 writer 금지
    exited -> Collect/Cleanup 이어 실행
    unknown -> Waiting(process_unknown), reservation 유지
  reconcile missing evidence and pending remote effects
  load nonterminal steps/cycles; NextAction으로 미발급 검증/마무리/후보 수집 계산
  open dispatcher for unblocked workspaces
```

‘start effect 저장 후 spawn 여부 기록 전’ 장애는 존재한다. 이 구간을 안전하게 판별할 실행 marker가 없다면 자동 재실행하지 않는 것이 첫 구현의 fallback이다. false negative로 중복 실행하는 것보다 한 번의 운영 확인을 선택한다.

프로세스 그룹 종료는 알려진 실행 범위의 보장이다. 새 세션으로 분리된 외부 프로세스·원격 작업까지 모두 끝났다고 주장하지 않는다. 첫 어댑터는 자식 종료·분리 프로세스의 관측 한계를 테스트하고 지원 범위에 기록한다. 확인할 수 없는 managed writer가 의심되면 대기한다.

세션 기본값은 fresh이며 재작업 요약을 입력으로 받는다. resume은 후속 capability다. 추가 시 역할/Step/계약 호환성·세션 출처와 요청/실효 정책을 기록하고 새 Attempt 토큰을 주입한다. 평가자 간 세션 재사용은 허용하지 않는다. 지원하지 않는 resume을 적용했다고 보고하지 않는다.

## 8. 검증과 취소 경합

- 제출 접수가 먼저면 새 변경성 요청은 닫히고 제출 이후 로그 수집은 가능하다.
- 취소가 먼저면 늦은 제출은 상태를 진행시키지 못한다. 동일 receipt 재조회는 허용할 수 있다.
- 검증 중 취소는 checker/evaluator에도 Stop을 전달한다. workspace를 즉시 release하지 않는다.
- A/B 중 하나의 품질 FAIL은 다른 평가의 취소 사유가 아니다. Run 취소·상위 한도·후보 변조는 전체 batch 중단 사유다.
- 자원 정리 완료와 Run cancelled 확정 사이 장애는 재시작 때 멱등적으로 마무리한다.

## Go 구현 명세

### 공유 process primitive와 AI 어댑터

OS 동작은 `internal/adapters/process/{spawn,child,output,signal_darwin,signal_linux}.go`에 모은다. AI 전용 `localexec/{executor,provider,result}.go`는 계약→argv/입력 파일과 provider 출력→실행 결과 변환만 추가한다. Git/checker도 같은 process primitive를 사용한다. 이 공통 코드에는 DB·Run 완료·자동 재시도 기능이 없다. 파일명·lint 예외는 [I12 §7](12-go-foundation.md#7-기존-guardrail과-맞춰야-할-부분)과 함께 구현한다.

```go
// process 패키지의 OS 수명 객체 모양. ports에는 exec.Cmd를 노출하지 않는다.
type Spec struct {
    Executable string
    Args []string
    Dir string
    Env []string
    Deadline time.Time
    StdoutLimit, StderrLimit int64
}
type Exit struct {
    Code *int
    WaitErr error
    StdoutTruncated, StderrTruncated bool
}
```

Spec은 검증한 절대 executable/cwd와 argv다. default shell 실행은 하지 않는다. trusted CheckSpec이 shell을 요구할 때만 등록된 shell과 args로 실행한다. child environment는 부모 전체 환경을 무조건 복사하지 않고 adapter가 요구하는 값과 명시적으로 허용한 값으로 구성한다.

### Start·Wait·Stop 구현 순서

1. effect/operation identity와 입력 snapshot·로그 경로를 확보한다. 아직 spawn하지 않은 marker는 프로세스 부재 증거가 아니다.
2. process 경계에서 Cmd를 만들고 Unix process group 설정·출력 writer·기한·cancel 동작을 구성한 뒤 Start한다. 성공하면 PID/PGID·시작 식별을 반환하고 즉시 저장한다. Start 이전 실패의 부분 파일도 소유 자원으로 반환한다.
3. Cmd.Wait를 호출하는 goroutine은 정확히 하나다. 완료 결과를 불변 값으로 저장하고 done channel을 닫는다. Observe/Stop/Collect는 이 값을 읽으며 Wait를 재호출하지 않는다.
4. Stop은 식별한 group에 협력 종료를 요청하고 grace 동안 done/관측을 기다린다. 기한 초과면 같은 소유 group을 강제 종료하고 force 확인 기한까지 기다린다. PID/PGID 재사용·식별 불명은 다른 프로세스를 kill하지 않고 unknown으로 돌린다.
5. leader 종료와 그룹/알려진 writer 종료를 구분한다. 분리 세션·외부 원격 작업까지 종료했다고 선언하지 않는다. runtime 지문과 실제 시작 식별을 확인할 OS 기능이 없는 경우 재시작 자동 회수 지원 범위를 낮추고 process_unknown으로 남긴다.

Go의 CommandContext 기본 cancel은 해당 Process.Kill이고 자식 전체 종료 계약이 아니다. Cancel은 중단 신호만 보내며 Wait/DB 처리로 block하지 않는다. WaitDelay는 exit 후 열린 pipe 등에 대한 대기를 제한하지만 process group 회수를 대신하지 않는다. group 강제 종료는 관리 driver가 별도로 수행한다. [os/exec 계약](https://pkg.go.dev/os/exec)

출력 writer는 한도까지만 저장하고 이후 bytes도 계속 소비하면서 truncation을 표시한다. cap 도달 후 reader를 멈춰 child가 pipe에서 막히게 하지 않는다. 로그 저장 실패는 I/O 오류로 기록하고 유한 Stop/회수로 연결한다. 실시간 출력에 필요한 최소 parser와 최종 결과 parser를 구분하며 잘린 필수 JSON을 복구 없이 PASS로 읽지 않는다.

### 재시작·실효 설정·fixture

메모리 Child가 없는 재시작은 저장된 핸들/OS 관측으로만 판단한다. 커널 프로세스가 죽었다고 이전 worker가 죽었다고 보지 않는다. 첫 버전은 임의 CLI 세션 재접속을 구현하지 않으며, 소유가 확인된 생존 실행을 중단·회수하거나 unknown으로 대기한다. session resume과 OS 생존 관측은 다른 기능이다.

provider는 실행한 model/effort/session과 usage를 확인한 범위만 보고한다. 요청값·관측값을 분리하고 일반 stderr 문장 하나를 무조건 quota로 해석하지 않는다. 구조화 코드 우선, 검증된 parser fixture, 인식 실패는 일반 ERROR/unknown을 사용한다.

테스트 child는 Go 테스트 바이너리의 helper 모드로 생성해 exit, stdin 대기, TERM 무시, 자식 생성, 출력 초과, pipe 유지 상황을 재현한다. 테스트마다 임시 경로·소유 group만 정리하고 t.Cleanup에서 join한다. Linux 지원은 Linux에서 같은 fixture를 실행한 뒤 표시한다.

자원 생성부터 I13의 owner/ownership/cleanup_phase/disposition을 함께 기록한다. 이 문서의 필수 종료·회수는 execution 단계로, Run 종료 후 worktree/로컬 branch 폐기는 post_run 단계로 구분한다. 후처리 기능이 있어도 살아 있는 프로세스 종료를 Run terminal 뒤로 미루지 않는다. 재시작은 미완료 post_run effect도 관리 대상으로 복구한다.

## 9. 구현 Slice·테스트

| Slice | 작업 | 인수 |
|---|---|---|
| I03-S1 | fake start/observe/stop/collect | started/not_started/unknown을 분리, T03 |
| I03-S2 | 자원 목록·cleanup driver | T05/T07 부분 준비 실패·반복 cleanup·사용자 파일 보존 |
| I03-S3 | 로컬 subprocess·기한·로그 수집 | T06 자식 프로세스·취소·출력 잘림, 사용량 unknown 표시 |
| I03-S4 | 관리 공간/worktree 준비·예약·복구 연결 | T22 재사용·bootstrap 실패, 다른 Run 경로·기존 branch 충돌·dirty 원본 보존 |
| I03-S5 | restart reconciliation | spawn 중간 장애·PID 재사용/불명·stale 결과, 실제 임시 프로세스 검증 |

테스트는 임시 저장소·짧은 fixture 프로세스로 한다. 실제 AI 호출 없이도 대부분 검증 가능하다. 첫 provider의 live smoke는 I06에서 소량 수행한다. 사용자의 실제 실행 중 프로세스·원본 저장소를 장애 주입 대상으로 삼지 않는다.

### 회수 복구와 비용 확정

Start의 started/not_started/unknown을 Attempt에 영속화한다. handle 부재나 Stop 성공을 미실행·무과금 근거로 해석하지 않는다. not_started만 호출 0회, started는 실제 호출 예약 정산, unknown은 명시적인 사용량 관측 전까지 예약을 보존한다. process_unknown/cleanup_required 해소 시 현재 Attempt를 다시 실행하지 않고 회수 후 제출/검증으로 돌아간다. 평가 Attempt도 같은 복구를 쓰며 다른 미해소 실행이 남으면 workspace 차단을 유지한다.

### 첫 OS provider의 지원 경계

첫 실제 provider는 darwin의 프로세스 그룹과 OS 시작 시각을 확인한다. Linux/Windows의 동등한 실행 식별/종료 구현은 활성화 전 별도 인수가 필요하다. 실행 marker는 operation별로 남기며 unknown spawn을 다시 시작하지 않는다. 종료한 프로세스의 stdout/stderr flush 완료와 물리 종료는 구분한다. 출력 잘림·WaitDelay·기한 초과를 기록해 후속 판정이 이를 정상 보고로 오인하지 않게 한다. leader가 사라진 후 소유 확인할 수 없는 자식은 blocked이며 호스트 전체 프로세스 청소를 시도하지 않는다.

spawn 뒤 marker 저장 실패로 disk에 PID 없는 `starting`이 남았더라도 kernel effect에 부분 identity가 보존됐다면 제한된 복구가 가능하다. 동일 operation marker·저장된 hint·실제 OS birth/group을 함께 대조하고, 그 identity만 복원한 뒤 기존 Stop/Collect를 사용한다. marker 부재, 다른 birth/group, 이미 다른 handle이 있는 경우는 채택하지 않는다. 이 과정은 실행을 다시 시작하거나 출력 flush/exit 정보를 만들어내지 않는다. 관리자 재생성 테스트는 이전 메모리 없이 검증하며 회수 증거가 없으면 계속 blocked다.

### 첫 로컬 CLI 연결

`localexec`는 immutable input artifact와 execution binding, 현재 소유 Resource를 StartRequest로 받는다. 동일 operation의 runtime marker가 있으면 입력 오류가 있더라도 이미 실행됐을 가능성을 없애지 않고 unknown으로 반환한다. `exec --ephemeral`, 명시 model/effort, schema 파일과 stdin을 사용하며 조회/평가는 read-only, 변경 작업은 workspace-write 정책을 요청한다. 기존 execpolicy 규칙을 끄거나 sandbox 우회 플래그를 사용하지 않는다. CLI 버전/기능 인수 없이 설정 문자열만으로 실효 정책 지원을 주장하지 않는다.

보고서 파일과 bounded stdout/stderr를 별도 artifact로 회수한다. 필수 출력 미완료·비정상 exit·시간 초과·잘림이 있으면 출력 JSON이 문법적으로 맞아도 정상 completed/PASS 보고로 전달하지 않는다. 저장 실패는 evidence 대기다. allocated 취소처럼 커널이 start effect 미발급을 확인한 경우에만 NotStartedConfirmed를 전달하여 프로세스 없는 회수를 완료한다. 파일/marker 부재는 그 증거가 아니다.

Go helper 프로세스는 provider의 argv/stdin/환경·출력을 검증하는 인수 경계다. 유료 모델의 실제 능력/인증·MCP 연결 인수와 구분한다. 공식 참고: [CLI reference](https://developers.openai.com/codex/cli/reference/).

실행 임시 경로는 `AgentExecutor.DescribeRuntime`으로 부작용 없이 해석하고, 실제 Start 이전에 같은 resources 원장에 `kind=local_execution`, Run/Attempt/operation/경로/별도 owner token을 등록한다. 이 자원은 Workspace 실행권이 아니므로 workspace FK를 만들지 않는다. start effect가 저장됐어도 runtime 원장 저장에 실패하면 spawn하지 않는다. Start의 started/unknown 관측을 자원 상태에 반영하고, I13은 이 목록과 실제 marker를 대조해 회수한다.

### 관측 usage의 첫 구현 범위

로컬 CLI의 최상위 `turn.completed.usage`에서 input/output/cached input 토큰을 구분한다. 단일 완결 보고만 지원하며 중복 총계, 잘림, 누락, 음수, 범위 초과와 미지원 형식은 unknown이다. item/subagent의 usage를 총계에 더하지 않는다. 원본 stdout/stderr를 transcript 증거로 보존하고 parser 버전을 source_key에 기록한다. 실제 설치 provider에서 이 형식을 확인하는 G2와 fixture parser 통과는 구분한다.

프로세스 경과 시간은 spawn 직전부터 Wait/출력 회수까지 단조 시계로 측정해 종료 record에 저장한다. 재시작으로 과거 시간이 확인되지 않으면 unknown이며 추정하지 않는다. 이 값은 provider의 청구 시간이 아니다. 금액·통화는 provider 관측/별도 승인 가격 계약 전까지 unknown이고 요청 모델 이름으로 가격을 만들어내지 않는다.

현재 `attempts.usage_json`은 해당 Attempt의 단일 provider 총계 원장이다. 완료 회수·호출 예산 정산과 같은 tx에서 고정하며 `(attempt_id, source_key)`에 대응하는 같은 재전송은 재집계하지 않는다. 다른 usage/transcript로 완료 자료를 덮지 않는다. 과거 행은 `{}`(미관측)로 이전한다. 모델 실행 시간은 I02의 별도 예약·정산 counter로 연결한다. 토큰·금액의 상위 예산 예약/차단 정책은 이 관측 원장과 별도 구현 단위다. 호출 수·시간 한도를 금액 상한 보장이라고 대신 표현하지 않는다.

### 제출 보고서와 원본 회수 출력의 보존

`Attempt.OutputRef`는 후보 입력 보고서이고 `RawOutputRef`는 executor가 회수한 원본 출력이다. MCP receipt가 먼저 접수되면 둘이 달라질 수 있다. `TranscriptRef`는 종료·usage·stdout/stderr 및 원본 출력 참조를 담는다. migration022는 원본 참조를 별도 컬럼으로 추가하며 회수 tx에 함께 고정한다. terminal manifest 검증과 runtime 삭제는 원본 출력 객체도 hash/크기로 검증한다. 원본이 손실되면 완료·삭제를 차단하고 원래 capture를 남긴다.

과거 행의 미관측 원본 참조를 후보 보고서로 추정해 채우지 않는다. local Attempt에서 원본 참조가 없는 경우 긍정적으로 확인된 not_started만 면제한다. unknown·빈 시작 관측은 미실행 증명이 아니므로 자동 완료/삭제를 막고 별도 데이터 복구/이전 대상으로 남긴다. 운영 DB 이전은 이 신규 구현과 별도 인수가 필요하다.
