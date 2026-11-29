---
name: setup-go-guardrails
description: >-
  [DRAFT][Setup/Stack:Go] Go 프로젝트에 AI 호출 없이 초고속으로 동작하는 결정론적 기계 검증
  가드레일(golangci-lint v2, depguard 패키지 경계, 2단 verify-go 스크립트, Git 훅, -race/Fuzz/CLI
  스모크, govulncheck/deadcode)을 표준 셋업하고, 린터가 못 잡는 Go 핵심 런타임·동시성·인코딩
  함정을 제어할 때 사용. Go 코드가 없는 프로젝트나 단순 오타 수정에는 사용하지 않는다.
metadata:
  status: draft
  version: "1.0"
  stages: [stage-1, stage-2, stage-3-a, stage-3-b]
  scopes: [stack:go]
  roles: [architect, implementer, reviewer-a, reviewer-b]
---

# Go Project Deterministic Guardrails Setup & Architecture Pitfalls

Go 프로젝트에서 AI가 작업할 때마다 **AI 리뷰를 소환하지 않고도 1~2초 내에 기계적 결함을 즉시 차단**하는 검증 하네스를 프로젝트에 표준 셋업한다. 문법·스타일은 기계(`golangci-lint`, `gofmt`)에 전임하고, 이 스킬은 **① 추천 도구/가드레일 셋업 기준**과 **② 기계가 못 잡는 Go 구조·런타임 함정**만 다룬다.

## 1. Go 프로젝트 필수 기계적 가드레일 셋업 (5종 세트)

신규 Go 프로젝트 온보딩 또는 기존 Go 프로젝트 보강 시 아래 5가지를 표준 구성한다(상세 설정 템플릿은 [go-guardrails-blueprint.md](./references/go-guardrails-blueprint.md) 참조):

1. **초고속 정적·아키텍처 린터 (`.golangci.yml`, `golangci-lint` v2)**
   - 단일 타입체킹 캐시 공유로 증분 실행(`--new-from-rev=HEAD`) 1~2초 내 완료.
   - 필수 군: 정확성(`errcheck`, `govet`, `staticcheck`, `errorlint`, `nilerr`, `unused`, `ineffassign`), 리소스/SQL/HTTP(`bodyclose`, `sqlclosecheck`, `rowserrcheck`), 보안·복잡도(`gosec`, `gocritic`, `cyclop`, `nestif`, `unparam`), **아키텍처 계층 경계(`depguard`)**, **금지 우회 호출 차단(`forbidigo`)**.
   - 프로젝트 패키지 계층에 맞춰 `depguard`에 금지 의존 방향(예: `gateway ↛ core/store`, `protocol ↛ core`)을, **`forbidigo`에 직접 호출 금지 패턴(예: 전용 러너 파일 외 `exec.Command` 직접 호출 금지)**을 명시해 컴파일 전 단계에서 차단한다.
2. **2단 속도 검증 스크립트 (`scripts/verify-go.sh`) + `rd-project.yaml`**
   - `fast` (Inner Loop, <2초): `gofmt -l` + `golangci-lint run --new-from-rev=HEAD` + 변경 패키지 `go test`
   - `full` (Stage 2 Exit Gate / `pre-push`): 전체 `golangci-lint` + `go vet` + `go test -race -count=1 ./...` + 빌드 및 **CLI/HTTP 실실행 스모크**
   - `audit` (PR 전/주기): `full` + `govulncheck ./...` + `deadcode ./cmd/<bin>` + 커버리지 가시화(강제 하한선 미적용)
3. **강제 Git 훅 (`.githooks/pre-commit`, `.githooks/pre-push` + `core.hooksPath`)**
   - `pre-commit`: 스테이징된 `.go` 파일 `gofmt` + 영향 패키지 `verify-go.sh fast` 통과 못하면 커밋 차단.
   - `pre-push`: `main` 직접 push 차단(PR 워크플로 강제, 긴급 시 `ALLOW_MAIN_PUSH=1`) + `verify-go.sh full` 통과 못하면 푸시 차단.
4. **Go 내장 퍼즈(`testing.F`) & 동시성 레이스(`-race`) 검증**
   - 문자열 분할기·파서·직렬화 함수(UTF-8/JSON/YAML/dotenv/git output)는 Go 내장 `FuzzXxx(f *testing.F)` 테스트를 필수 동반한다.
   - 락·상태 머신·고루틴 풀은 반드시 다중 고루틴 동시 경합 테스트 + `go test -race -count=1`로 검증한다.
5. **실행 스모크 계약 (No-AI E2E)**
   - “컴파일·단위 테스트 통과 ≠ 실동작”: 임시 격리 디렉터리에서 컴파일된 실제 바이너리를 띄워 헬스체크·핵심 명령 1바퀴를 실행하고 종료하는 스모크를 `verify-go.sh full`에 포함한다.

## 2. 린터가 못 잡는 Go 핵심 아키텍처·런타임 함정 (설계·리뷰 집중 대상)

기계적 린트를 통과해도 아래 5가지는 AI가 반복 실수하므로 설계(Gate 0)·구현(Stage 2)·시니어 리뷰(Stage 3-B)에서 집중 확인한다:

1. **바이트 슬라이싱으로 인한 UTF-8 깨짐**: `len(s)`·`s[:limit]`는 바이트 기준이다. 한글·이모지 텍스트 절단/분할은 반드시 `[]rune` 또는 `utf8.DecodeRune` 기준으로 처리하고 `utf8.ValidString`으로 검증한다.
2. **Check-Then-Act 비원자적 상태 전이(TOCTOU)**: DB/파일에서 락·상태를 `SELECT`한 뒤 별도 트랜잭션으로 `UPDATE`하지 않는다. 경합 지점은 단일 SQLite/DB 트랜잭션(조건부 `UPDATE ... WHERE` 또는 `BEGIN IMMEDIATE`)으로 원자화한다.
3. **상태 루프·재시도 카운터 불일치**: DB 카운터를 증가(`IncrementRetryCount`)시킨 뒤 메모리의 구 구조체를 그대로 후속 아티팩트 경로·프롬프트 생성에 넘기지 않는다. 쓰기·읽기 키를 단일 함수로 공유하고 루프백 핸드오프를 테스트로 고정한다.
4. **외부 프로세스/CLI 안전성**: 대형 프롬프트·diff는 OS `ARG_MAX` 한계 및 `ps` 노출을 피하기 위해 CLI 인자 대신 **stdin 파이프**로 전달하고, `Setpgid: true` + 음수 PID 시그널로 자식 프로세스 트리 전체를 회수한다.
5. **Git 가드 사각지대**: Read-Only 검증 시 `git status --porcelain`만 비교하면 이미 수정(`M`)된 파일의 재변조를 놓친다(`git diff` 해시 대조 필요). Diff 수집 시 `git diff HEAD`만 쓰면 신규 untracked 파일이 누락된다.

## 3. 셋업 완료 검증 체크리스트

- [ ] `go`·`golangci-lint`·`govulncheck`·`deadcode`가 로컬 PATH에서 실행 가능한가?
- [ ] `.golangci.yml`의 `depguard`가 프로젝트 고유 패키지 계층을 반영하는가?
- [ ] `scripts/verify-go.sh fast`가 2초 안팎, `full`이 오류 0건으로 통과하는가?
- [ ] `git config core.hooksPath`가 `.githooks`로 연결되어 커밋·푸시 차단이 동작하는가?
- [ ] `rd-project.yaml`에 `lint_fast`, `static_check`, `test`, `build_check`, `e2e`, `full_gate`가 등록되었는가?
