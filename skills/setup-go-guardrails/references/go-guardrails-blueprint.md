# Go 검사 명령과 훅의 최소 구성

이 참조는 명령의 역할을 정한다. 실제 구현의 해당 모드를 확인해 사용하며 새 범용 검증 프레임워크를 요구하지 않는다.

## 린트와 경계

프로젝트의 golangci-lint v2 설정에 오류 처리·자원 수명·필요한 보안/복잡도 규칙을 둔다. `depguard`로 실제 패키지 의존 경계를, `forbidigo`로 전용 process 경계 밖 직접 exec 등을 검사한다. 무근거 `nolint`를 추가하지 않는다. 테스트와 production의 규칙 차이는 실제 목적에 맞춰 명시한다.

## 명령 선택

| 모드 | 시점 | 범위 |
|---|---|---|
| `staged` | 작은 커밋 | 변경 파일 포맷·직접 패키지 lint/compile. 기능 테스트 재실행 없음 |
| `checkpoint <package> <Test-expression> [race]` | 관련 변경이 모였을 때 | 지정 기능/직접 영향 시나리오. 빈 선택은 성공이 아님 |
| `fast <packages...>` | 패키지 전체가 실제 영향 범위일 때만 | 명시 패키지 lint/tests. 큰 integration package에 관성적으로 사용하지 않음 |
| `static`, `test`, `build`, `smoke`, `fuzz` | 명시한 검사 목적 | 해당 검사가 전체 범위인지 먼저 확인. 개발 중 full의 우회 호출로 쓰지 않음 |
| `full` | 전체 개발 종료 또는 종료 후 명시 독립 검증 | 전체 정적 검사·필수 race/test·build·관련 fuzz·실제 binary smoke |
| `audit` | 별도 감사 목적 | 가용한 취약점/죽은 코드·coverage 등. full을 포함하면 기존 실행과 중복 여부 확인 |

검증은 단계별로 명명한다. 개발 완료 후 full 1회, 이후 독립 검증의 운영 시나리오/full 필요성 판단, 교정 후 국소 확인을 섞지 않는다. 작은 Slice 종료를 전체 개발 완료라고 재명명하지 않는다.

## 훅

- pre-commit: staged 검사와 변경 자산의 필수 validator. 이미 수행한 checkpoint 테스트를 다시 호출하지 않는다.
- pre-push: 보호 ref 정책을 확인하며 기본적으로 full을 실행하지 않는다. 기본 push 성공이 release 승인이라는 뜻은 아니다.
- 이 저장소의 선택적 독립 full: 전체 구현 완료 후 필요성이 있는 검증자가 `RD_PUSH_VERIFY=independent-full`, `RD_PUSH_VERIFY_REASON`을 지정한다. 직접 `bash scripts/verify-go.sh full`로 수행하고 결과를 인계해도 된다. 둘을 같은 근거로 중복 실행하지 않는다.
- 로컬 훅은 서버 보호 브랜치/필수 PR 검사/사람의 인수 승인을 대체하지 않는다. 기존 보호 ref 예외의 권한도 확대하지 않는다.

## rd-project 매핑

```yaml
commands:
  lint_fast: "bash scripts/verify-go.sh staged"
  static_check: "bash scripts/verify-go.sh static"
  test: "bash scripts/verify-go.sh test"
  build_check: "bash scripts/verify-go.sh build"
  e2e: "bash scripts/verify-go.sh smoke"
  full_gate: "bash scripts/verify-go.sh full"
  audit: "bash scripts/verify-go.sh audit"
```

명령 등록은 자동 실행 시점을 뜻하지 않는다. 실제 E2E는 핵심 사용자 여정을 하나의 테스트 안 여러 단계로 수행한다. race/fuzz/실기 검증은 요구와 변경된 경계에 맞춰 선택하고 미관측 범위는 명시한다.
