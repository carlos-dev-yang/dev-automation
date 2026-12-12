# 모델 출력 형식 강제와 하네스 수용 계약 검토

> 과거 검토 기록. 현재 작업 범위는 [구현 계획](../../../HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따른다.

> 2026-12-11 갱신: 이 문서는 당시 검토/설치 기록이다. 현재 사용자 결정과 실제 교정·운영 결과는 [최소 출력 계약 구현 기록](../../../HARNESS_MINIMAL_OUTPUT_IMPLEMENTATION.md)을 따른다. Claude CLI 구현은 후속이며, 단일 객체 최소 필드 계약을 적용했다.

2026-12-11 · 사용자 추가 검토 요청 · 설계 제안, 코드/설치/예산 변경 및 모델 재호출 없음

후속 사용자 결정에 따른 현재 권고는 [단순 출력 계약과 Claude CLI 검토](HARNESS_PORTABLE_OUTPUT_AND_CLAUDE_CLI_REVIEW.md)다. 이 문서의 A(중첩 분기) 우선안보다 B(고정 필드·기본 타입 + 내부 의미 검사)를 우선한다. 아래 비교는 검토 근거로 보존하며 구현 완료를 뜻하지 않는다.

## 1. 결론

**출력 형식 강제는 유지한다. 이번 실패는 형식 강제를 모델이 어긴 사례가 아니라, 강제할 schema를 API가 받아들이지 못한 사례다.** “형식을 강제할 수 없으니 자연어를 받아 파싱하자”는 결론을 내릴 근거가 없다.

권고는 provider가 지원하는 표현으로 생성 규칙을 구성하고, 받은 결과를 내부 보고서로 결정론적으로 변환한 뒤 기존 커널 판정을 통과시키는 것이다. 생성 시 강제와 수용 시 검증은 서로 다른 책임이다. 내부 검증은 형식 강제가 있어도 필요하다.

지난 설명의 단일 객체+nullable 필드 방식은 한 가지 대안이지 유일한 해결책이 아니다. 지원되는 중첩 분기를 이용하면 completed/needs_decision의 조합 규칙도 생성 단계에 더 많이 남길 수 있다. 실제 provider 수용 여부를 확인하고 선택해야 한다.

## 2. 이번에는 무엇이 일어났는가

| 단계 | 확인한 사실 |
|---|---|
| 하네스 입력 준비 | 내부 보고서 schema를 실행 디렉터리의 schema.json으로 그대로 저장 |
| CLI 호출 | `codex exec --output-schema .../schema.json -o .../report.json` 사용. 형식 지정 옵션은 빠지지 않았음 |
| API 요청 검사 | HTTP 400 / invalid_json_schema / text.format.schema. 최상위 oneOf를 거부 |
| 결과 | 정상 답변 생성·형식 준수 평가 이전에 종료. “모델이 형식을 무시했다”는 증거 없음 |
| 하네스 후속 | 실패와 사용량 unknown을 보존. Run 호출 한도 소진으로 waiting/budget, 추가 호출 없음 |

근거: [설치 시험 보고](../../../HARNESS_SELF_INSTALLATION_REPORT.md), [CLI 인자](../../../../harness/internal/adapters/localexec/executor.go), [schema 파일 생성](../../../../harness/internal/adapters/localexec/files.go), [worker schema](../../../../harness/internal/domain/schemas/worker-v2.json). 보존된 provider 오류는 `/Volumes/Sub/dev/dev-automation-runtime/supervision/evidence/provider-failure.json`이다.

현재 내부 schema는 “completed면 decision 금지 / needs_decision이면 decision 필수”를 최상위 oneOf와 not으로 표현한다. 일반 JSON Schema 표현 가능성과 provider의 생성 제약 지원 범위가 같다고 가정한 것이 문제다. 첫 에러만 제거하면 나머지 schema가 모두 호환된다는 결론도 아직 낼 수 없다.

## 3. 무엇을 강제할 수 있고 무엇을 따로 검증해야 하는가

OpenAI Structured Outputs는 지원 schema에 맞는 출력을 제약한다. 다만 거절·응답 중단·API 오류 처리가 필요하며, schema 밖 업무 규칙은 애플리케이션이 검증해야 한다. 루트 객체, 필수 필드와 nullable 표현 등 지원 조건을 따라야 한다. [공식 문서](https://developers.openai.com/api/docs/guides/structured-outputs)

| 강제/검증 수준 | 예시 | 이 프로젝트에서의 역할 |
|---|---|---|
| 프롬프트 지시 | JSON으로 답하라는 설명 | 작업 의미 안내. 기계적 형식 보장으로 취급하지 않음 |
| 생성 시 schema 제약 | 타입·필수 필드·허용 상태·지원되는 분기 | 불필요한 형식 오류를 생성 단계에서 줄임 |
| 수신 데이터 검사 | JSON 파싱·크기·필드·보고서 의미 검사 | 손상·미완료·다른 경로에서 들어온 잘못된 결과 거부 |
| 커널 판정 | 현재 Attempt 권한·후보 commit·증거 실재·검사/A-B 결과 | 실제 다음 전이와 최종 완료를 결정 |

예를 들어 `intent: completed`라는 형식이 맞아도 작업이 성공했다는 뜻은 아니다. 존재하지 않는 증거 ID나 다른 commit의 PASS를 문자열 타입 검사만으로 구분할 수 없다. schema는 형식을, 커널은 실제 사실과 실행권을 검증한다.

CLI의 `--json`은 실행 이벤트의 JSONL 출력 옵션이다. 이것만으로 최종 보고서의 업무 schema가 강제됐다고 판단하면 안 된다. 이번 강제 요청의 근거는 `--output-schema`와 실제 API의 schema 검사 오류다. 정확한 강제 동작의 성공 확인은 아직 남아 있다.

## 4. 형식 강제를 유지해 얻는 이득과 한계

- 상태·질문·산출물·위험을 정해진 필드로 받아 후속 처리를 결정론적으로 만들 수 있다.
- 필드 누락·잘못된 타입·임의 상태명·마크다운 포장을 고치려고 모델을 재호출하는 일을 줄일 수 있다. 실제 절감량은 아직 측정하지 않았다.
- 모델이 바뀌어도 내부 보고서 계약을 유지하고 provider별 표현 차이를 adapter에서 처리할 수 있다.
- 실패를 생성 형식, 보고 의미, 증거/권한, 코드 품질 문제로 나눠 국소 교정하기 쉬워진다.

형식 강제로 스킬 준수·코드 품질·주장한 사실의 진실성·증거 실재·정확한 과금 상한이 보장되지는 않는다. 긴 결과의 중단이나 거절도 별도로 처리한다. schema 복잡도와 길이가 늘어나는 비용도 있으므로 자유 서술 내용까지 불필요하게 수백 개 필드로 쪼개지 않는다.

## 5. 현재 구현에는 두 제출 경로가 있다

| 경로 | 현재 강제/수용 위치 | 확인해야 할 점 |
|---|---|---|
| CLI 최종 보고서 | output-schema로 생성 요청 → report.json 수집 → 내부 판정 | 현재 API에 전달한 schema가 거부됨 |
| managed MCP 제출 | rd_submit payload → 공통 API → 현재 Attempt에 맞는 보고서 검증·receipt | 최종 답변 schema가 이 tool 인자까지 강제하는 것은 아님 |

[MCP 서버](../../../../harness/internal/mcp/server.go)의 현재 공통 tool schema는 payload를 object로만 정의한다. worker/evaluation의 세부 필드까지 생성 단계에서 강제하는 typed schema가 아니다. [수신 경로](../../../../harness/internal/kernel/managed_submission.go)는 영속된 권한으로 제출 보고서 종류를 결정하고 내부 검사로 연결한다. 이는 잘못된 제출을 수용하지 않는 장치이며 모델이 처음부터 올바른 인자를 만들도록 강제하는 장치와는 다르다.

MCP 연결 필수 설정도 rd_guide/rd_submit을 실제 호출했다는 증거가 아니다. 최종 출력 강제, tool 인자 강제, 실제 tool 호출 요구, 커널 완료 판정을 각각 확인해야 한다.

MCP receipt 이후 실행이 회수될 수 있으므로 항상 최종 report.json까지 완성된다고 가정하지 않는다. 성공한 receipt와 실제 수집/검증 상태를 기존 계약대로 사용하고, 마지막 메시지와 MCP 제출을 서로 다른 완료 판정기로 만들지 않는다.

## 6. 수정안 비교

### A. 지원되는 분기로 표현을 바꾸고 강제를 유지 — 우선 검토

루트는 object로 두고, 내부 result 필드에서 완료 보고서와 판단 요청 보고서를 구분한다. 공식 문서는 조건을 만족하는 중첩 anyOf를 지원한다. 각 분기에 서로 다른 intent enum을 두면 두 분기가 동시에 맞지 않도록 구성할 수 있다. [지원 schema 예시](https://developers.openai.com/api/docs/guides/structured-outputs#supported-schemas)

개념 예시는 다음과 같다. 실제 전송 schema나 완성된 보고서 예시는 아니다.

```text
root object
  result: anyOf
    - intent=completed + 필요한 결과 필드, decision 필드 없음
    - intent=needs_decision + 필수 decision 객체
```

각 분기의 필수 필드·추가 필드 금지·상태·타입도 provider 제약에 맞춘다. 단순히 최상위 oneOf를 anyOf로 이름만 바꾸면 해결되지 않는다. generation용 wrapper를 벗겨 기존 worker-v2 보고서로 연결하는 변환이 필요하다.

장점은 조건 조합까지 생성 단계에서 상당 부분 유지한다는 것이다. 비용은 분기 중복과 변환 코드다. 처음에는 등록된 보고서 몇 개의 명시적 변환으로 제한하고 범용 schema 번역 프레임워크를 만들지 않는다. 실제 CLI/backend 인수 전에는 이 안이 통과했다고 주장하지 않는다.

### B. 단일 객체의 필드·타입을 강제하고 조합은 내부 검사 — 단순한 대안

intent·artifact·decision을 고정 필드로 두고 해당 없는 값은 null을 허용한다. 필드 구조는 강제하고 “completed인데 decision이 존재” 같은 모순은 내부 validator에서 거부한다.

변환이 단순하지만 생성 단계에서 막는 조합 범위는 A보다 좁다. 사용한다면 그 차이를 명시한다. null을 수용하기 위해 무조건 모든 필드를 제거하거나 비정상 값을 정답으로 보정하지 않는다. 내부 계약이 허용한 표현 변환만 수행하고 원본도 보존한다.

### C. typed tool 제출을 강제 — MCP 경로의 별도 개선 후보

직접 API에서는 strict function schema와 tool_choice가 각각 인자 형식과 호출 선택을 제어한다. [공식 Function calling 문서](https://developers.openai.com/api/docs/guides/function-calling)

현재 Codex CLI가 제공받은 MCP schema를 어떻게 provider 도구로 변환하는지는 별도 확인해야 한다. MCP 서버에 schema가 있다는 이유로 strict 또는 지정 tool 호출이 강제된다고 가정하지 않는다. 기존 5개 도메인 tool 경계 안에서 제출 payload를 구체화할 수 있는지 검토하며 즉시 신규 tool 체계를 도입하지 않는다.

작업 시작부터 submit만 강제하면 탐색·코드 작업 도구를 막을 수 있다. 최종 제출 단계와 실제 실행 단계의 제어를 구분해야 한다. 이번 oneOf 거부를 고치기 위해 MCP 전면 재설계까지 확대하지 않는다.

### D. 구조화 출력을 지원하지 않는 provider의 제한 운영

명시적으로 승인된 workflow에 한해 JSON 출력 지시/지원되는 JSON mode와 엄격한 수신 검사를 조합할 수 있다. 이는 생성 단계의 schema 강제와 동등하지 않다. 고비용·상태 변경 작업에서 필요한 capability가 없으면 실행 전 unsupported로 차단하는 편이 낫다.

일반 문장에서 성공을 추출해 완료 처리하거나, 별도 AI가 증거/상태를 채워 넣는 자동 보정은 기본 대안으로 사용하지 않는다. 부득이한 형식 교정은 원본·오류·횟수·비용을 남기는 유한 경로여야 한다. provider 요청 형식이 결정론적으로 거부된 현재 사례에는 반복 프롬프트 교정이 맞지 않는다.

## 7. 실패 종류별 대응

| 실패 | 대응 |
|---|---|
| schema 요청 자체 400 | adapter/schema 호환성 교정. 같은 요청 자동 재시도/모델 재촉 금지 |
| 거절·중단·timeout | 불완전 상태 보존, 정상 보고서로 처리하지 않음. 승인 정책에 따라 재개/사용자 결정 |
| 유효 schema를 수용했는데 형식 불일치 | 실제 CLI/provider 옵션과 선택한 출력 경로, 파일/stream 수집을 먼저 확인. 현재 사건과 구별 |
| 형식 정상, 잘못된 의미/증거/권한 | 해당 내부 validator/게이트가 거부. 생성 형식을 느슨하게 바꾸지 않음 |
| 최종 답변 정상, MCP 제출 미완료 | workflow의 제출 계약 기준으로 판정. 마지막 자연어를 receipt로 간주하지 않음 |

## 8. 필요한 검증과 재설치 범위

1. 보존된 실패를 기준으로 provider 생성 schema의 지원 조건과 completed/needs_decision 의미를 테스트 계약으로 먼저 고정한다.
2. 등록된 worker schema의 생성·변환과 관련 parser를 좁게 확인한다. 정상 완료/판단 요청, 모순 조합 거부, 원본 보존을 대표 사례로 잡는다.
3. provider schema·변환 버전·hash와 내부 schema 참조를 추적한다. 기존 Run의 고정 입력을 몰래 덮어쓰지 않는다. 이미 발급된 입력과 새 adapter의 호환성도 재개 전에 확인한다.
4. schema만 통과했다고 MCP 도구 인자까지 강제됐다고 보고하지 않는다. 실제 inquiry 한 건에서 guide/제출/수집 경로와 결과를 관측한다.
5. 승인된 새 바이너리와 명시적 추가 예산으로 해당 질문을 재시험한다. 기존 실패 Run의 지원된 재개 경로를 우선하며 호출/리뷰 한도를 유지한다. 전체 TC·코드 변경 여정·다른 모델 조합은 반복하지 않는다.

권고: A의 제한된 provider 표현을 우선 확인하고, 복잡도나 실제 지원 제약이 드러나면 B를 명시적으로 선택한다. 어느 안이든 내부 수용 기준은 동일하게 유지한다. C는 현재 MCP 경로의 별도 관측/개선 항목이며 D로의 자동 강등은 하지 않는다.

이번 검토는 범위 기반 셀프 리뷰 1회이며 모델 재호출·코드/스킬 수정·운영 활성화는 없다. 이전 설치 실패를 해결했다고 표시하지 않는다.
