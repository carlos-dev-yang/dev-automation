# 하네스 V2.4 재구축 기반

2026-12-06 사용자의 전체 제거 요청에 따라 v1 Go 구현과 전용 테스트를 모두 제거했습니다. 현재 실행 가능한 하네스, CLI, MCP, HTTP 서버, Telegram 연결은 없습니다. 조회 서비스나 성공 응답용 stub도 남기지 않았습니다.

## 복구·참조 기준

- 제거 직전 전체 스냅샷: `03e7be3aad9c7b19617c488947050a5571d0e7fb`
- 기존 구현 검토 기준: `e73e542923809ede5ec9fb545e2250670a7ab092`

필요한 구버전 기능은 해당 커밋에서 읽고 새 계약에 맞게 이식합니다. 별도 `legacy/` 소스 복사본은 두지 않습니다. 예:

```bash
git show 03e7be3:harness/internal/runner/runner.go
git show 03e7be3:harness/internal/core/engine_test.go
```

## 제거와 보존

| 구분 | 내용 |
|---|---|
| 제거 | `cmd/`, `internal/`의 모든 Go 소스·테스트, 기존 코어·큐·DB migration·CLI·MCP·프로토콜·채널·실행기·스킬 공급 구현 |
| 제거 | 구버전 시크릿 설정 예제, 의존성 목록과 `go.sum`, 구버전 채팅·큐 전용 smoke |
| 보존 | Go 모듈 경로·언어 버전, 일반 린트·MCP SDK 격리·프로세스 실행 경계 규칙 |
| 보존 | 중앙 스킬·작성 규범·ADR·설계 문서, Git 훅과 저장소 검증 명령 |
| 별도 작업 | 새 커널·실제 실행기·데이터 이전·운영 전환·채널 연결 |

`~/.dev-automation/`의 운영 바이너리·DB·실행 증거·인증 파일은 수정하거나 삭제하지 않았습니다. 진행 중인 구버전 Run을 새 상태로 자동 재개하지 않습니다.

## 새 구현에 가져올 인수 사례

아래 v1 파일 경로는 위 기준 커밋의 경로입니다. 기존 테스트의 구조나 기대값 전체를 복원하라는 뜻은 아닙니다.

| 인수 사례 | v1 참고 파일 | v2에서 확인할 보장 |
|---|---|---|
| A/B 독립 평가와 Fan-in | `internal/core/engine_test.go` | 독립 평가가 모두 끝나고 유효한 판정·증거가 있어야 진행 |
| 스킬 선교정 | `internal/core/engine_test.go` | 스킬 결함 교정·승인 전에 작업 교정을 재개하지 않음 |
| 평가 중 변경 검출 | `internal/core/engine_test.go`, `internal/runner/runner_test.go` | 이미 변경된 파일·새 파일도 평가 범위에 포함하고 대상 스냅샷을 고정 |
| 저장소 동시 쓰기 | `internal/core/engine_test.go`, `internal/core/queue_worker_test.go` | Run·채널·검사 경로가 같은 writer 소유권 사용 |
| 취소와 재시작 | `internal/core/queue_worker_test.go`, `internal/store/store_chat_test.go` | 늦은 결과가 취소를 덮지 않고, 이전 writer 확인 전 새 실행 금지 |
| 쓰기 경계 | `internal/executor/executor_test.go`, `internal/core/engine_test.go` | 스킬 교정은 `skills/`만 변경; 이미 dirty인 보호 파일도 검사 |
| 프로세스 종료·사용량 | `internal/runner/runner_test.go`, `internal/executor/*_test.go` | 시간 초과·취소·자식 프로세스 종료, 관측 가능한 사용량 보존 |
| 스킬 공급 | `internal/skillset/skillset_test.go` | dev/prod·프로젝트·스택 필터, 경로 탈출 차단, 필수 규칙 누락 방지 |
| MCP·HTTP | `internal/mcp/server_test.go`, `internal/protocol/*_test.go` | 공식 SDK 연결과 오류 전달, 공통 커널 권한 경계 |

새 반례도 추가해야 합니다: 필수 검사 미설정, 판정 필드 누락, 증거 저장 실패, 오래된 Attempt/revision 제출, 검사 설정 변조, 같은 멱등 키의 다른 입력. 모두 성공으로 진행하지 못해야 합니다. 기존 `TestRunChecksWithOpenUnverified`의 `AllPassed=true` 기대값과 큐의 fast 검사만으로 완료하는 동작은 계승하지 않습니다.

## 검증 계약

```bash
bash scripts/verify-go.sh full
```

- 소스가 없으면 `fast/static/full/audit`는 스킬 검증, 셸·Node 구문 검사, 모듈 파싱, 린트 설정 검증을 수행하고 `SCAFFOLD ONLY`로 보고합니다.
- 빈 모듈에서 직접 `test/build/smoke/fuzz`를 실행하면 종료 코드 2입니다. 제품 실행·검증을 대신하는 성공 응답을 만들지 않습니다.
- 소스가 생기면 기존 기계 검증이 재개됩니다. fuzz 대상은 패키지에서 탐색하며 삭제된 함수 이름을 고정하지 않습니다.
- 실행 패키지가 생기면 `full`에 runtime smoke가 필요합니다. `scripts/smoke-harness.sh`는 임시 작업공간·런타임만 사용해야 합니다.
- 기존 패키지에 고정된 depguard 규칙은 제거했습니다. 새 커널의 포트·의존 관계가 정해질 때 경계 규칙과 반례를 함께 추가해야 합니다.

현재 구현 기준은 [V2.4 설계](../docs/HARNESS_V2_4_DESIGN.md)와 [상세 구현 오버뷰](../docs/harness-v2.4-implementation/README.md)입니다. 과도기 제안은 [보관 목록](../docs/archive/harness/README.md)으로 이동했습니다. 스냅샷의 테스트는 새 기준에 맞는 인수 사례만 이식하며 구버전 정책을 복원하지 않습니다.
