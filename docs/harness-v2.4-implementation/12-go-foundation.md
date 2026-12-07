# I12 — Go 구현 기반·조립·첫 전달 순서

[오버뷰](README.md) · P0~P2 공통 기반 · 정책 원본 [V2.4](../HARNESS_V2_4_DESIGN.md)

이 문서는 새 제품 단계를 추가하지 않는다. I00~I11을 Go로 구현할 때 공유할 패키지·도구·조립 기준이다. 구현은 진행 중이며 현재 capability와 검증 근거는 [진행 기록](../HARNESS_IMPLEMENTATION_PROGRESS.md)이 관리한다. 아래 공개 명령은 각각 실제 연결·인수된 뒤 지원 대상으로 표시한다. 도메인 정책은 각 Ixx가 소유하고 이 문서는 구현 방법만 정한다.

## 1. 언어·의존성·플랫폼

| 항목 | 첫 구현 선택 | 도입 확인 |
|---|---|---|
| 모듈 | 기존 `github.com/carlos-dev-yang/dev-automation/harness` 유지 | 모듈 분할·go.work 없음 |
| Go 기준 | 현재 go.mod의 `go 1.26.3` 유지 | 구현 시작 때 CI/toolchain 버전 고정, 새 API 때문에 무심코 최소 버전을 올리지 않음 |
| 1차 실행 환경 | darwin/arm64 우선, Linux는 OS fixture 통과 후 지원 표시 | Windows는 미지원 명시. cross-build만으로 OS 실행 검증 완료 아님 |
| SQLite | `database/sql` + `modernc.org/sqlite`를 1차 채택 대상으로 사용 | I01-S1에서 Go 최소 버전·지원 OS·tx/PRAGMA 검증 후 정확한 버전과 go.sum 고정 |
| YAML | `go.yaml.in/yaml/v3` 하나로 설정/frontmatter 파싱 | 사용 시 정확한 버전 고정. 스킬 규범과 fixture 동등성 확인 |
| MCP | 공식 `github.com/modelcontextprotocol/go-sdk/mcp` | internal/mcp에만 import, 실제 transport contract test |
| CLI/HTTP/로그 | 우선 `flag`, `net/http`, `log/slog`, `encoding/json` | 별도 CLI/DI/로깅 프레임워크 없이 시작 |
| 프로세스·동기화 | `os/exec`, `context`, `sync`, `time` | 아래 공유 process 어댑터만 생성/종료. Go 외 helper 없음 |

모듈 의존은 첫 사용 시 추가한다. 최신 버전 사용 자체를 목표로 하지 않고 호환성·재현 가능한 빌드를 확인한다. CGO 없는 SQLite 드라이버를 사용하는 방향은 [driver 문서](https://pkg.go.dev/modernc.org/sqlite)에 근거하며, 전체 의존 그래프의 CGO 비사용은 실제 build로 확인한다. YAML과 MCP API는 선택한 버전의 [YAML 문서](https://pkg.go.dev/go.yaml.in/yaml/v3), [공식 MCP SDK](https://github.com/modelcontextprotocol/go-sdk)를 확인한다.

## 2. 파일과 import 방향

| 패키지·예정 파일 | 책임 | 금지 의존 |
|---|---|---|
| `cmd/rd-harness/main.go` | argv·종료 코드만, app 호출 | 도메인 판단·직접 SQL |
| `internal/app/{app,config,daemon}.go` | concrete 구현 조립·설정·시작/종료 | workflow별 판정 하드코딩 |
| `internal/domain/{ids,state,commands,errors,contract}.go` | 값·검증·순수 전이 조건 | ports/kernel/SQL/exec/SDK |
| `internal/ports/{state,execution,evidence,skills,git}.go` | 소비자가 필요로 하는 좁은 인터페이스 | 구체 adapter·sql.Tx·exec.Cmd |
| `internal/kernel/` | 명령·claim·정책·lifecycle 조율 | SQL/exec/SDK 직접 사용 |
| `internal/workflow/` | Go 정의·다음 단계/게이트 계산 | kernel 구현 import·직접 실행 |
| `internal/skillset/`, `internal/contextassembly/` | 선택·snapshot 조합·입력 생성 | DB 전이·worker 시작 |
| `internal/api/`, `internal/protocol/`, `internal/mcp/` | 공통 응용 서비스와 전송 변환 | 각자 큐·상태 머신 생성 |
| `internal/adapters/sqlite/` | SQL·migration·DB 오류 변환 | provider 실행 |
| `internal/adapters/process/` | 공유 OS subprocess primitive | Run 완료·재시도·DB 접근 |
| `internal/adapters/localexec/` | AI CLI 요청/출력 변환, AgentExecutor | 독자적 workflow/상태 저장 |
| `internal/adapters/git/`, `workspace/`, `checks/` | Git·작업공간·기계 검사 | 자체 writer 락/별도 큐 |
| `internal/adapters/evidencefs/` | 파일 확정·검증·참조 | PASS 발행 |

`process`는 AI CLI·Git·기계 검사가 같은 종료/로그 primitive를 쓰기 위한 작은 코드 공유다. 두 번째 러너 서비스나 supervisor 바이너리가 아니다. 호출자는 이미 커널에서 부여한 operation/owner 범위를 전달한다. kernel은 ports에 의존하고 app이 concrete 어댑터를 주입한다. workflow가 kernel을 역으로 import하지 않게 계획/진전 자료형은 domain에 둔다.

interface는 구현을 추측해 모두 만들지 않는다. I00에 공통 의미, ports에 현재 호출자가 쓰는 메서드, 담당 adapter에 구현을 추가한다. mock 생성 프레임워크보다 작은 hand-written fake로 시작한다. 테스트 전용 fixture 도구를 운영 capability로 노출하지 않는다.

## 3. 바이너리의 실행 모드

```text
rd-harness serve --config <registered-runtime-config>
rd-harness guide|read|check|submit|report --json <request-file>
rd-harness run status|cancel|answer|resume ...
rd-harness run cleanup status|retry <run-id>
rd-harness trust activate --kind settings|skills --scope ... --source ... --expected-generation ...
rd-harness mcp --stdio
rd-harness version
```

이 명령은 구현할 계약이며 현재 실행할 수 있다는 뜻이 아니다. 첫 CLI 구현은 serve/version/read/submit과 필요한 사용자 명령부터 제공한다. 미구현 명령은 명시 오류다. run 하위 명령은 사용자 제어 API이고 worker의 5개 도구에 사용자 권한으로 추가하지 않는다.

serve만 DB 쓰기·dispatcher를 소유한다. 외부 CLI와 stdio MCP는 인증된 daemon API client다. 로컬 guide/read만 공급기 직접 사용이 가능하며 managed 상태/실행을 우회하지 않는다. stdout에는 결과 JSON/MCP만, 진단은 stderr에 쓴다. state-dir은 운영 기본값 또는 명시 설정이며 테스트는 반드시 별도 임시 경로를 쓴다.

## 4. 설정과 기본값

Go 설정 구조체는 `RuntimeConfig`, `ProjectRegistration`, `AdapterConfig`, `BudgetPolicy`, `IntegrationPolicy`로 나눈다. 설정을 읽는 app에서 unknown key·잘못된 enum·음수·경로를 검증하고 해석된 immutable 값만 전달한다. 후보 저장소의 YAML이 runtime executable·시크릿·위험 하한을 덮을 수 없다. 시크릿은 값 대신 공급 참조를 기록한다.

| 설정 | 초기 값/규칙 |
|---|---|
| mutable_concurrency | 1 |
| Workspace | 변경은 Run worktree, 조회는 stable OID와 프로젝트별 재사용 stable_view; 조회마다 생성하지 않음 |
| DB 최대 연결 | 1, idle 1. 동시성을 높이기 전 계측·경합 검증 |
| DB busy 대기 / tx 전체 기한 | 100ms / 2s를 시작값으로 검증. busy만 최대 2회 재시도, 상위 기한 우선 |
| HTTP 요청 본문 | 1 MiB 기본. 첨부는 본문 base64 대신 참조, 초과는 명시 오류 |
| HTTP 응답 wrapper | 최대 4 MiB. 보존된 원문+상태 메타데이터 때문에 요청보다 커질 수 있음. 요청/계약의 기본 1 MiB 제한은 유지 |
| 실행 stdout/stderr 저장 | 각각 16 MiB 기본. 초과 뒤도 읽기는 계속하고 truncation 표시 |
| provider·checker timeout / 총 budget | 프로젝트 등록에서 유한값 필수. 누락은 실행 불가 |
| grace / force 확인 / cleanup 기한 | adapter/프로젝트에 유한값 명시. 0을 무제한으로 해석하지 않음 |
| session / 제출 마무리 | fresh / 같은 Step 자동 마무리 최대 1회 |
| remote baseline | off, 실제 인수 경로 검증 뒤 manual/enforced |

위 크기·DB 시간은 시작 설정이며 성능 보장값이 아니다. 동일 설정을 여러 파일의 상수로 복제하지 않고 config default와 fixture에서 검증한다. 오류 원문에 DSN·토큰·전체 환경을 출력하지 않는다.

## 5. runtime 파일 배치와 시작 순서

```text
<state-dir>/
  daemon.lock               프로세스 수명 동안 소유한 OS lock
  state.sqlite              SQLite + journal/WAL 관련 파일
  projects/                 승인된 등록 설정·신뢰 snapshot
  inputs/<content-hash>/    계약·bundle·실행 입력 snapshot
  runs/<run-id>/<attempt>/  로그·실행 marker·회수 자료
  artifacts/<hash>/        확정 증거
  tmp/                      소유/보존 기준이 있는 임시 자료
```

경로는 하네스가 만든 ID/hash로 생성하고 사용자 입력 경로를 연결하지 않는다. 생성 디렉터리 기본 0700, 시크릿·런타임 파일 0600을 사용하며 프로젝트 소스 권한을 일괄 변경하지 않는다. hash가 같아도 파일 검증 없이 증거를 신뢰하지 않는다.

시작 순서는 설정 검증 → runtime 경로/권한 확인 → OS singleton lock → DB open/PRAGMA/migration → 서비스 조립 → 미완료 실행 reconcile → 관리 API ready → dispatcher ready다. reconcile 결과가 unknown인 공간은 blocked로 남기고 다른 허용 작업만 연다. lock 파일 존재나 PID 숫자만으로 singleton을 판단하지 않는다. OS lock 구현은 플랫폼 파일과 T02로 검증한다.

HTTP 기본은 loopback bind와 등록된 인증을 사용한다. 관리 API ready와 작업 배정 ready를 구분해 시작 실패·복구 대기를 상태 조회로 설명한다. 첫 버전에서 인증 없는 외부 bind를 기본으로 열지 않는다.

## 6. context·goroutine 소유

- 요청 context는 접수/조회 트랜잭션 기한이다. receipt 후 client 연결이 끊겨도 이미 접수한 Run을 취소하지 않는다.
- daemon context는 scheduler 수명이다. Attempt는 커널이 관리하는 cancel cause·deadline을 가진다. 살아 있는 goroutine과 cancel func registry는 mutex로 보호하며 DB 권한을 대신하지 않는다.
- Stop/Collect/Cleanup은 취소된 work context와 분리된 유한한 관리 context를 사용한다. `context.WithoutCancel`을 쓰더라도 바로 관리 timeout을 붙이고 필요한 tracing 값만 유지한다. [Go context 계약](https://pkg.go.dev/context#WithoutCancel)
- 모든 goroutine에는 owner, 종료 신호, join 지점이 있다. 로그 reader/Wait·scheduler·HTTP·관측 루프를 shutdown에서 회수한다. DB tx나 registry mutex를 잡은 채 프로세스 종료를 기다리지 않는다.
- A/B 수집은 품질 FAIL/error 반환으로 상대를 자동 취소하는 fail-fast 병렬 함수에 맡기지 않는다. 두 결과를 수집하고 공통 취소·후보 변조·상위 한도만 batch 전체 중단으로 전달한다.

daemon 종료는 새 claim 중단 → 작업 중지 의도 저장 → 제한된 Stop/Collect/Cleanup → DB 최종 기록 → HTTP 종료/DB close/lock 해제 순이다. 종료 기한 안에 확인 못한 실행은 unknown/blocked로 남겨 재시작 때 확인한다. graceful shutdown 자체를 모든 Run의 사용자 취소로 기록하지 않는다. signal은 종료 요청일 뿐, 미확인 프로세스를 성공 처리할 근거가 아니다.

## 7. 기존 guardrail과 맞춰야 할 부분

`.golangci.yml`의 exec 예외는 `internal/adapters/process/spawn.go`로 제한한다. 삭제된 `internal/runner/runner.go`의 예외를 복원하지 않는다. OS별 signal 파일은 해당 syscall만 맡고 다른 패키지의 exec 생성은 금지한다. Git·checker도 이 경계를 사용한다. 기존 테스트 전체 예외를 운영 코드 허용 근거로 쓰지 않는다.

depguard에는 domain/ports의 구체 adapter import 금지, kernel의 SQL/exec/SDK 금지, MCP SDK의 mcp 전용 import를 추가한다. G204 전역 제외는 실행 경계의 필요한 예외로 좁힐 수 있는지 확인한다. 필요한 한 경로를 허용하려고 correctness/resource 검사 전체를 끄지 않는다. 이러한 설정은 문서만으로 적용된 것이 아니며 I03 첫 실행기 인수에 포함한다.

첫 main package를 추가하면 `scripts/verify-go.sh full`은 `scripts/smoke-harness.sh`를 요구한다. 같은 변경에서 임시 runtime/repo·fixture provider·종료 trap을 갖춘 smoke를 제공한다. 유료 AI나 운영 DB를 full의 기본 테스트 대상으로 삼지 않는다. 훅은 설치 여부를 확인해야 실제 적용을 주장할 수 있다.

## 8. 첫 전달 순서

| 전달 | 만들 파일·동작 | 확인 | 아직 열지 않는 것 |
|---|---|---|---|
| G0 구현 계약 | I00 타입/순수 전이·I12 설정 규격 | 누락/unknown/전이 반례 | 실제 worker |
| P1-A 접수 | domain·ports 최소·sqlite migration/intake·kernel submit | 실제 DB에서 같은 키 같은 Run/다른 payload 충돌 | 실행/remote |
| P1-B 실행권 | claim·budget·권한·fake lifecycle·취소/결정 | 동시 claim·중간 장애·늦은 결과·마무리 1회 | 실제 CLI |
| P1-C G1 | evidencefs·후보/판정·fake A/B | 파일/DB 장애·누락/CRITICAL·두 결과 경합 | 제품 동작 완료 주장 |
| P2-A | app/serve·CLI·process/localexec·등록 공간·첫 fixture | runtime smoke·OS 자식 종료·bootstrap 실패 | provider 다중 지원 |
| P2-B G2 | skill/context/MCP·첫 실제 provider·quick | 실제 inquiry/document/code와 독립 A/B | 보호 브랜치 기준점 |
| P2-R G2-R | Git Sync·PR·실제 인수 reporter | 정확한 OID·unknown remote·서버 규칙 | 일반 외부 Operation |

P2-A까지 fake/fixture는 테스트 또는 명시적 개발 설정에서만 선택한다. production 기본 provider로 fake를 연결하지 않는다. 소스가 존재한 이후 저장소 fast/full/audit의 의미는 I11을 따른다.

## 9. 구현자가 남길 확인 자료

각 Slice는 변경한 패키지/계약, 선택 dependency와 Go/OS 버전, 실행한 테스트, 실패 주입 결과, 아직 지원하지 않는 capability를 남긴다. SQL/Go 예시는 인터페이스 설명과 알고리즘 골격이며 파일 전체를 그대로 복사해 완료했다고 보지 않는다. 구현에서는 실제 import·오류 경로·migration FK/제약·fixture를 완성한다.

초기 성능 계측은 접수/claim/DB lock 대기, 실행 시작/종료 지연, 증거 쓰기, 모델/검사 시간과 입력 크기로 나눈다. LLM·검사 시간이 대부분인지 측정하기 전에 다른 언어·캐시·병렬성으로 구조를 늘리지 않는다.


### 현재 조립의 구체화

macOS `serve --config`은 위 순서로 OS 잠금·DB·evidencefs·process·workspace·localexec·공통 드라이버를 조립한다. 현재 물리 배치는 `state.sqlite`, `artifacts/`, `processes/`, `executions/`, `workspaces/`, `preservation/`이며 논리 소유권은 resource/effect가 유지한다. 경로 예시를 별도 저장소나 두 번째 상태 원본으로 구현하지 않는다.

`ExecutionDriver.DrainRun`은 dispatcher가 join된 뒤 호출한다. 이미 발급된 실행을 Observe/Stop/Collect하고 allocation을 새로 실행하지 않는다. Run 사용자 취소는 생성하지 않는다. 종료 기한이 소진되면 미확인 실행과 관리 의도를 남겨 복구하며, detached 기록 context도 이 바깥 기한을 넘기지 않는다. startup 실패 시 열린 자원은 역순으로 닫고 OS 잠금은 마지막에 해제한다.

종료의 전체 기한은 dispatcher join **이전**에 확정한다. 개별 요청 취소에서 분리하는 관리 context도 이 daemon lifetime을 유지한다. 관리 작업/기록/HTTP handler의 join을 확인하지 못한 경우 DB/OS singleton부터 닫는 것을 금지한다. close 실패 시 남은 소유 자원을 보존한 fatal 상태로 반환하고 CLI 프로세스가 종료되어 OS가 잠금을 회수한다. 같은 프로세스 안에서 새 daemon을 띄우는 fallback은 하지 않는다. HTTP 연결 종료와 handler 반환은 별도 관측이다.

### 현재 daemon의 검사 등록과 종료 회수

`RuntimeConfig.check_commands`는 검사 이름별 `{executable, env_names}`를 등록한다. executable은 절대 경로이고 환경 변수는 공급 이름만 명시한다. operator 토큰 변수와 `RD_*`는 검사/provider로 전달하지 않는다. 승인된 CheckSpec은 이 이름과 인자·기한·기준 hash를 고정하며, 등록되지 않은 검사가 있으면 계획 컴파일에서 대기하고 worker 비용을 쓰지 않는다. `protected_paths`는 프로젝트 ID별 상대 경로 목록이며 quick 경로의 위험 하한에 추가된다.

daemon은 inquiry와 명시 분류된 quick-document/quick-code에 같은 PlanningDriver/RunDriver를 사용한다. 기계 검사와 평가 입력·판정, runtime capture 후처리는 공통 서비스에 연결한다. 시작 복구와 종료 drain은 이미 발급된 Attempt뿐 아니라 run_check effect도 회수하고 새 검사를 발급하지 않는다. 회수 중 detached context도 전체 관리 기한을 보존한다. managed worker MCP는 명시적 provider.managed_mcp 설정과 역할별 require_mcp로 연결하며 실제 SDK/OS helper 경로를 검증한다. 실제 유료 provider 및 I07 운영 인수는 별도 검증이다.


### 커밋 훅의 실행 검사 범위

커밋 훅은 `verify-go.sh staged`를 사용한다. 전체 저장소 gofmt·lint/import 경계와 `go test -run='^$' ./...`의 전체 코드/테스트 컴파일은 유지하되 실제 테스트 실행은 staged 파일을 소유한 Go package에 한정한다. rename은 삭제+추가로 보고 양쪽 package를 선택하며 testdata는 가장 가까운 상위 package를 선택한다. 삭제 후 소유 package를 찾을 수 없거나 go.mod/go.sum·lint 설정·검증 스크립트/훅 등 기반이 바뀌면 전체 기본 테스트로 확장한다.

이 선택은 의미적 영향 분석을 대신하지 않는다. 구현자는 변경한 실행/상태 전이의 영향 시나리오를 별도로 실행하고 진행 기록에 명령/근거를 남긴다. 주요 phase의 `full`은 기존처럼 전체 race/build/fuzz/smoke를 실행한다. 수동 `fast [pkg...]`도 유지한다. 새 검사 모드가 모듈 전체 컴파일·직접 exec/SQL 경계를 우회하도록 하지 않는다. 선택기 시나리오는 임시 Git/Go 프로젝트에서 변경·nested fixture·rename·패키지 삭제·의존 메타데이터·미변경 package의 컴파일 오류를 검증하며 static/full에 포함한다.
