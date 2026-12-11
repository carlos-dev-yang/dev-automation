# 외부 하네스 설치 및 첫 실제 실행 결과

> 2026-12-11 갱신: 이 문서는 당시 검토/설치 기록이다. 현재 사용자 결정과 실제 교정·운영 결과는 [최소 출력 계약 구현 기록](HARNESS_MINIMAL_OUTPUT_IMPLEMENTATION.md)을 따른다. Claude CLI 구현은 후속이며, 단일 객체 최소 필드 계약을 적용했다.

2026-12-10 · **설치/시작 PASS, 실제 모델 inquiry FAIL — 자기 개발 실행 준비는 아직 미완료**

사용자 요청에 따라 `/Volumes/Sub/dev/` 안에 형제 경로로 설치했다. [운영·외부 감시 안내](HARNESS_SELF_DEVELOPMENT_OPERATIONS.md)의 S0~S2를 수행했다. 전체 TC·full·코드 변경 작업·원격 쓰기·상시 자동 감시는 수행하지 않았다.

## 설치 위치와 실행

| 항목 | 실제 값 |
|---|---|
| 설치 디렉터리 | `/Volumes/Sub/dev/dev-automation-runtime` |
| 운영 진입점 | `bin/serve`, `bin/rd-harness` |
| 바이너리 | `releases/20261210-13544a87c336/rd-harness` |
| 소스 commit | `13544a87c3362e9aa32ea2cd944fb285a6795ce8` |
| 바이너리 SHA256 | `c319dae11c20c5cc9d38b4e2d22696cff6ad60c40f10ac9d02a016c106b12a4e` |
| 설정 / runtime | `config/self-dev.json` / `state/` |
| endpoint | `http://127.0.0.1:18741`、loopback + operator 인증 |
| 첫 대상 | project/repo ID `dev_automation`, `/Volumes/Sub/dev/dev-automation` |
| 시험 기준 ref | `refs/heads/codex/self-host-baseline-13544a87c336` |
| provider | 로컬 Codex CLI `0.174.0-alpha.17`, 기존 ChatGPT 인증 |
| 요청 조건 | `gpt-6.2-sol`, low, inquiry, managed MCP, 1회/180초 |
| 실제 시험 Run | `165a3bde9026fd0ff506cdf3783cd531` |

커밋의 clean archive에서 빌드했고 당시 미커밋 테스트·문서 변경은 포함하지 않았다. 별도 로컬 시험 ref를 만들었으며 이것을 보호 branch나 운영 stable 승인으로 주장하지 않는다. 다른 형제 프로젝트는 등록하지 않았다. 현재 설정은 inquiry만 활성화한다.

daemon은 시험 후 정상 종료·재시작까지 확인했고, 보고 시 실행 중이다. 로그인/재부팅 자동 시작은 등록하지 않았다. 같은 daemon을 중복 시작하지 않는다. 상태는 다음으로 확인한다.

```sh
/Volumes/Sub/dev/dev-automation-runtime/bin/rd-harness run status \
  --request /Volumes/Sub/dev/dev-automation-runtime/config/last-run.json
```

daemon이 종료된 뒤 수동 시작할 때는 `/Volumes/Sub/dev/dev-automation-runtime/bin/serve`를 foreground에서 실행한다. 운영자 wrapper가 토큰 파일을 읽으므로 외부 감시자용 읽기 전용 도구로 전달하지 않는다.

## 수행과 결과

| 단계 | 결과/증거 |
|---|---|
| clean archive 빌드, version | PASS. version 문자열은 v2.4-dev이므로 commit·SHA로 식별 |
| 설치본으로 skills validator | 26개 PASS, 기존 humanizer 길이 경고만 있음 |
| 최초 설정 로드 | FAIL. protected_paths의 `dev-automation` map key가 strict JSON 규칙에 거부됨 |
| 설정 국소 교정 | 프로젝트 내부 ID를 `dev_automation`으로 변경 후 시작 PASS. 폴더명·제품 검증 규칙은 유지 |
| 프로젝트와 skills/settings 등록·활성화 | PASS. project scope만 활성, import 원본은 같은 commit의 skills |
| 실제 모델/MCP inquiry | FAIL. CLI는 시작됐으나 provider API가 출력 스키마를 거부해 답변 생성 전에 종료 |
| 한도/중복/인증 | Attempt 1개 후 waiting/budget. 같은 요청 재접수는 같은 Run. 무인증 status는 401 |
| 정상 종료·재시작 | PASS. 같은 DB/Run/예산 대기를 유지, Attempt 여전히 1개 |
| 답변·실제 MCP skill 조회/제출 | 미확인. MCP 연결 로그만으로 도구 호출/스킬 적용 PASS를 주장하지 않음 |
| 자원 정리 | 종료된 Attempt의 cleanup_complete는 참. Run은 대기 중이므로 post-run 전체 정리는 미완료. 공유 stable view와 실행 증거 보존 |

읽기 전용 질문은 “worktree 정리 흐름을 관련 파일 최대 3개를 근거로 설명”이었다. 파일 수정·테스트·위임·전체 감사를 하지 않도록 요청과 승인 requirements를 고정했다. CLI 실행 시간 4,987ms는 관측됐다. 토큰·금액과 실효 모델/effort는 unknown이며 0으로 취급하지 않는다.

## 실제 provider에서 발견한 차단

provider 응답은 HTTP 400 `invalid_json_schema`이며, 최상위 `oneOf`를 허용하지 않는다고 명시했다. 현재 [worker 출력 schema](../harness/internal/domain/schemas/worker-v2.json)에 해당 조건이 있고 [실행기](../harness/internal/adapters/localexec/files.go)는 이를 CLI schema 파일로 그대로 전달한다. fixture 통과와 실제 provider 수용 사이에 확인되지 않았던 계약 차이다.

이번에는 runtime 바이너리를 임의 수정하거나 schema 조건을 삭제하지 않았다. 다음 교정은 **provider가 허용하는 생성용 schema와 내부 보고서의 의미 검증을 분리/대응**하는 범위로 잡는다. completed/needs_decision의 조건, 필수 증거·artifact 검증은 유지해야 한다. 관련 plan schema에도 같은 최상위 패턴이 있지만 실제 plan 실행 실패까지 검증한 것은 아니다.

교정 전에 실제 거부를 재현하는 최소 schema 계약 테스트를 정하고, 해당 adapter/schema와 직접 영향만 확인한다. 새 바이너리 전환 후 기존 Run의 지원된 재개 및 추가 호출 예산을 명시적으로 다룬다. 예산을 자동 증액하거나 새 Run으로 이전 실패를 숨기지 않는다. 현재 1회 한도를 넘긴 추가 모델 호출은 없다.

설정 ID 문제는 strict decoder가 동적 map key까지 lowercase snake_case로 제한하는 데서 발생했다. underscore ID로 설치를 진행했으며, 임의 프로젝트 ID를 온전히 지원하는지의 API 교정은 별도 사항으로 남긴다.

## 외부 AI가 볼 기록

설치 경로 아래 다음 파일을 생성했다.

- `README.md`: 시작/상태 조회와 권한 경계.
- `config/install-manifest.json`: source commit·binary hash·실행 조건·최신 상태.
- `supervision/CURRENT.md`: Run, 활성 snapshot IDs, 실패/대기와 다음 작업.
- `supervision/OPERATIONS.md`: 시작·실패·교정·재시작 로그.
- `supervision/REVIEWS.md`: 셀프 검토 판정. 외부 AI 검토는 아직 수행하지 않음.
- `supervision/evidence/`: 접수·활성화·상태·provider 실패와 hash 목록. runtime 원본도 보존.

적용 스킬은 impl-design-driven/test-spec-driven/eval-checkpoint-review/eval-workflow-acceptance다. 설치 checkpoint 셀프 리뷰 1/3, 설정 교정 1회 성공(교정 후 실패 0), provider 최초 실패 1건·교정 시도 0이다. 기존 TC-02 실패와 다른 원인이며 과거 카운터를 초기화한 것이 아니다. 제품 코드·스킬·인수 기대값은 이번 작업에서 변경하지 않았다.

다음 단계는 작은 코드 개발 시험이 아니라 **실제 provider 출력 계약 차단 해소 후 읽기 전용 질문의 완료 확인**이다. 이 설치 시험의 부분 성공을 자기 개발 루프 전체 완료로 보고하지 않는다.
