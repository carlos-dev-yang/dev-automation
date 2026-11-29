# Go Guardrails Reference Blueprint

`setup-go-guardrails` 적용 시 대상 Go 프로젝트에 배치하는 표준 파일 4종의 최소 기준입니다.

## 1. `.golangci.yml` (golangci-lint v2 기준)

- `version: "2"` 스키마와 `formatters.enable: [gofmt]` 사용.
- `linters.default: none`으로 노이즈를 차단하고 검증된 고속 린터만 명시적으로 활성화:
  - 정확성: `errcheck`, `govet` (`enable-all: true`, `fieldalignment` 제외), `staticcheck`, `unused`, `ineffassign`, `errorlint`, `nilerr`
  - 리소스·컨텍스트: `bodyclose`, `sqlclosecheck`, `rowserrcheck`, `noctx`
  - 보안·복잡도: `gosec`, `gocritic`, `cyclop`, `nestif`, `unparam`
  - 아키텍처 경계 및 금지 우회: **`depguard`**(계층별 금지 import 선언) + **`forbidigo`**(전용 러너 패키지 외 `^exec\.Command(Context)?$` 직접 호출 금지)
- 테스트 파일(`_test.go`)은 `errcheck`, `gosec`, `cyclop`, `nestif`, `unparam`, `bodyclose`, `noctx`를 완화해 테스트 작성 마찰을 줄이되, 프로덕션 코드는 엄격히 유지한다.
- **`//nolint` 정책**: 무근거 `//nolint` 금지. 불가피한 예외는 린터명과 사유(`//nolint:gosec // reason`)를 반드시 명시하고 코드 리뷰/사람 승인을 거친다.

## 2. `scripts/verify-go.sh` 모드 규약

| 모드 | 목적 | 필수 단계 |
| :--- | :--- | :--- |
| `fast [pkg...]` | AI 매 편집 직후 / `pre-commit` | `gofmt -l` → `golangci-lint run --new-from-rev=HEAD` → `go test <pkgs>` |
| `static` | 정적·아키텍처 일괄 점검 | `gofmt -l` → `golangci-lint run ./...` → `go vet ./...` |
| `test` | 동시성·회귀 검증 | `go test -race -count=1 ./...` |
| `smoke` | 컴파일 바이너리 실실행 | 임시 홈/임시 포트에서 빌드 바이너리 기동 → 헬스체크 + 핵심 명령 1바퀴 → 정상 종료 |
| `full` | Stage 2 Exit Gate / `pre-push` | `static` + `test` + 핵심 `Fuzz` 1s 스모크 + `smoke` |
| `audit` | PR 전·주기 감사 | `full` + `govulncheck ./...` + `deadcode ./cmd/<bin>` + 커버리지 요약 |

## 3. Git 훅 규약 (`.githooks/`)

- `scripts/install-hooks.sh`에서 `chmod +x` 및 `git config core.hooksPath .githooks` 실행.
- `pre-commit`: 스테이징된 `.go` 파일만 추출해 `gofmt -l` + 영향 패키지만 `verify-go.sh fast` 실행(수 초 내 피드백).
- `pre-push`: `refs/heads/main` 직접 푸시 차단(`ALLOW_MAIN_PUSH=1` 시 1회 우회 가능) + `verify-go.sh full` 전체 실행.

## 4. `rd-project.yaml` 매핑 규약

```yaml
project_id: <project-name>
repo_lock_key: <repo-lock-key>
commands:
  status: "git status -sb"
  lint_fast: "bash scripts/verify-go.sh fast"
  static_check: "bash scripts/verify-go.sh static"
  test: "bash scripts/verify-go.sh test"
  build_check: "bash scripts/verify-go.sh build"
  e2e: "bash scripts/verify-go.sh smoke"
  full_gate: "bash scripts/verify-go.sh full"
  audit: "bash scripts/verify-go.sh audit"
```
