> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

# I03 — 실행·취소·정리·재시작

[오버뷰](README.md) · P1 fake / P2 실제 · 선행 [I00](00-contracts.md), [I01](01-storage.md), [I02](02-kernel.md) · 연결 [I05](05-verification.md)

## 1. 범위

예정 위치: `internal/kernel/lifecycle.go`, `internal/adapters/localexec/`, `internal/adapters/workspace/`, 자원별 cleanup 구현.

AgentExecutor는 작업 결과를 만드는 어댑터다. 자체 workflow·완료 판정·무제한 재시도를 갖지 않는다. 첫 구현은 fake와 로컬 CLI 하나다. 컨테이너·원격 agent pool·도구별 훅은 보류한다.

## 2. 실행 요청과 핸들

StartRequest에는 operation key, Attempt ID, role, cwd, 계약 스냅샷 참조, 모델·effort, deadline, 전달할 환경·입출력 경로가 있다. 비밀 값은 로그·원문 계약에 넣지 않는다. 셸 문자열 조립 대신 명령과 argv를 분리하고, 셸이 필요한 프로젝트 검사는 그 사실을 trusted check 정의에 기록한다.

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
6. worker가 자발 종료해도 결과는 커널이 회수한다. 제출이 필수인 프로필에서 제출이 없으면 완료 주장으로 대체하지 않고 오류/불완전 결과로 처리한다.
7. 로그·사용량·보고·수정 결과를 회수하고 필수 자원을 정리한다.
8. 종료 확인과 기록이 끝나면 Step은 검증으로 이동한다. **Workspace reservation은 유지한다.** 후보 확정·검사·평가가 끝난 뒤 커널이 해제한다.

## 4. Stop·Collect·Cleanup 분리

| 단계 | 입력 | 결과 |
|---|---|---|
| Stop | 핸들, 이유, 협력 종료 기한, 강제 종료 기한 | 종료 확인 또는 unknown |
| Collect | 종료된 핸들, 출력 manifest | exit 정보, 사용량, artifact, 잘림·누락 정보 |
| Cleanup | owner resource 목록, 보존 정책 | 정리 완료/필수 blocked/비필수 warning |

Stop이 성공해도 Collect가 실패할 수 있다. Collect가 성공해도 Cleanup이 실패할 수 있다. 각 결과를 별도로 저장하고, 원래 작업을 재실행하지 않고 실패한 관리 단계만 재시도한다.

취소된 context를 그대로 cleanup에 넘겨 즉시 실패하게 하지 않는다. 커널은 제한된 별도 관리 기한으로 회수·정리한다. 그 기한도 끝나면 미완료 자원을 기록하고 대기한다. 무제한 background 정리는 없다.

## 5. 자원 소유·보존 표

| 자원 | 소유·정리 원칙 | 실패 시 |
|---|---|---|
| worker/child 프로세스 | Attempt 핸들로 확인한 대상만 종료 | 생존/불명은 Workspace 재사용 차단 |
| CLI 임시 세션·입출력 | 작업용 tmp는 소유 확인 후 삭제, 결과는 먼저 보존 | 결과 회수 실패는 evidence 대기 |
| worktree | Run의 결과물이며 Attempt 종료 때 자동 삭제하지 않음 | 손상/불명은 해당 공간 보류 |
| 검사용 포트·서버 | 해당 operation이 생성한 resource만 종료 | 충돌 가능 자원은 blocked |
| 사용자 캐시·DB·원본 파일 | cleanup 대상 아님 | 추정 삭제 금지 |
| 로그·증거 | 유효 기록이 참조하면 보존 | 보존 실패는 완료 차단, 비필수 tmp 청소는 warning |
| 원격 브랜치·PR | 일반 cleanup 대상 아님 | 취소로 자동 삭제·닫기 금지; 별도 행동 권한 |

자원 분류는 코드의 자원 정책으로 정한다. AI에게 ‘이 파일은 필요 없어 보이니 삭제’라고 맡기지 않는다. 같은 cleanup 재호출에서 이미 없고 소유 확인이 된 자원은 완료로 처리한다. 경로가 바뀌었거나 소유가 불명확하면 삭제하지 않는다.

## 6. WorkspaceProvider

초기 권고는 Run별 local worktree다. repo root와 common dir, canonical workspace path를 저장하고 프로젝트 바깥 경로를 임의로 수락하지 않는다. 원본 dirty 파일을 새 Run에 자동 포함하지 않는다. 명시적으로 원본 변경을 입력으로 삼을 경우 별도의 base manifest로 기록한다.

작업 브랜치는 설정된 prefix와 Run ID로 만든다. 이미 같은 이름의 브랜치가 있다고 새 실행의 소유로 가정하지 않는다. 기존 provenance·기준 커밋을 확인하거나 충돌 처리한다. 환경 준비도 effect key로 멱등 처리한다.

worktree를 쓸 수 없는 경우 명시적으로 등록한 관리 디렉터리를 제공할 수 있다. 사용자 편집 내용이 섞인 디렉터리에는 무조건 reset/clean을 실행하지 않는다. 준비 단계에서 전제 불충족을 반환한다.

작업공간 확보, 실행, 검사, 복구, 해제는 같은 reservation generation을 따른다. 전역 저장소 lease는 만들지 않지만 worktree 생성/삭제 같은 커널 관리 작업은 짧은 공통 관리 잠금을 쓸 수 있다. 실제 에이전트의 다른 경로 접근까지 차단하는 장치는 아니다.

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
  open dispatcher for unblocked workspaces
```

‘start effect 저장 후 spawn 여부 기록 전’ 장애는 존재한다. 이 구간을 안전하게 판별할 실행 marker가 없다면 자동 재실행하지 않는 것이 첫 구현의 fallback이다. false negative로 중복 실행하는 것보다 한 번의 운영 확인을 선택한다.

프로세스 그룹 종료는 알려진 실행 범위의 보장이다. 새 세션으로 분리된 외부 프로세스·원격 작업까지 모두 끝났다고 주장하지 않는다. 첫 어댑터는 자식 종료·분리 프로세스의 관측 한계를 테스트하고 지원 범위에 기록한다. 확인할 수 없는 managed writer가 의심되면 대기한다.

## 8. 검증과 취소 경합

- 제출 접수가 먼저면 새 변경성 요청은 닫히고 제출 이후 로그 수집은 가능하다.
- 취소가 먼저면 늦은 제출은 상태를 진행시키지 못한다. 동일 receipt 재조회는 허용할 수 있다.
- 검증 중 취소는 checker/evaluator에도 Stop을 전달한다. workspace를 즉시 release하지 않는다.
- A/B 중 하나의 품질 FAIL은 다른 평가의 취소 사유가 아니다. Run 취소·상위 한도·후보 변조는 전체 batch 중단 사유다.
- 자원 정리 완료와 Run cancelled 확정 사이 장애는 재시작 때 멱등적으로 마무리한다.

## 9. 구현 Slice·테스트

| Slice | 작업 | 인수 |
|---|---|---|
| I03-S1 | fake start/observe/stop/collect | started/not_started/unknown을 분리, T03 |
| I03-S2 | 자원 목록·cleanup driver | T05/T07 부분 준비 실패·반복 cleanup·사용자 파일 보존 |
| I03-S3 | 로컬 subprocess·기한·로그 수집 | T06 자식 프로세스·취소·출력 잘림, 사용량 unknown 표시 |
| I03-S4 | worktree 준비·예약·복구 연결 | 다른 Run 경로·기존 branch 충돌·dirty 원본 보존 |
| I03-S5 | restart reconciliation | spawn 중간 장애·PID 재사용/불명·stale 결과, 실제 임시 프로세스 검증 |

테스트는 임시 저장소·짧은 fixture 프로세스로 한다. 실제 AI 호출 없이도 대부분 검증 가능하다. 첫 provider의 live smoke는 I06에서 소량 수행한다. 사용자의 실제 실행 중 프로세스·원본 저장소를 장애 주입 대상으로 삼지 않는다.
