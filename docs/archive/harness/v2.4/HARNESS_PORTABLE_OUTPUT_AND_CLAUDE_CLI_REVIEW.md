# 단순 출력 계약과 Claude CLI 구독 연결 검토

> 과거 검토 기록. 현재 작업 범위는 [구현 계획](../../../HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따른다.

> 2026-12-11 갱신: 이 문서는 당시 검토/설치 기록이다. 현재 사용자 결정과 실제 교정·운영 결과는 [최소 출력 계약 구현 기록](../../../HARNESS_MINIMAL_OUTPUT_IMPLEMENTATION.md)을 따른다. Claude CLI 구현은 후속이며, 단일 객체 최소 필드 계약을 적용했다.

2026-12-11 · 사용자 요청에 따른 권고 변경 · 문서/현재 상태 기록만 갱신, 모델 호출·로그인 변경·adapter 구현 없음

## 1. 최상위 oneOf란 무엇인가

oneOf는 데이터 필드 이름이나 설치할 모듈이 아니라 JSON Schema의 조건 연산자다. “여러 규칙 가운데 정확히 하나에 맞아야 한다”는 뜻이다. 최상위는 그 규칙을 JSON 문서 전체에 걸었다는 의미다.

현재 규칙을 말로 쓰면 다음과 같다.

```text
보고서 전체는 다음 둘 중 정확히 하나:
  완료 보고서 → intent=completed, decision은 없어야 함
  판단 요청 → intent=needs_decision, decision이 반드시 있어야 함
```

이번 오류는 질문이나 데이터가 빠졌다는 뜻이 아니다. API의 생성 제약 기능이 이 규칙 표현을 지원하지 않아 답변 생성 전에 요청을 거부했다. 내부 schema의 요구 의미와 API에서 사용할 수 있는 schema 문법은 다른 문제다.

## 2. 정상 JSON Schema를 왜 지원하지 않는가

OpenAI의 Structured Outputs는 JSON Schema 전체가 아니라 일부를 지원한다. 공식 기술 설명은 schema를 생성 제약으로 변환하고 토큰 생성 중 허용 가능한 출력을 제한하는 방식을 설명한다. 일반 사후 JSON 검증기와 같은 기능 목록을 제공하는 서비스는 아니다. [공식 기술 설명](https://openai.com/index/introducing-structured-outputs-in-the-api/), [현재 지원 범위](https://developers.openai.com/api/docs/guides/structured-outputs)

공식 안내는 일부 기능이 성능/기술상의 이유로 제공되지 않는다고 설명한다. 그러나 최상위 oneOf를 제외한 개별 내부 구현 이유까지 확인된 것은 아니다. oneOf가 원리적으로 구현 불가능하다거나 특정 모델의 추론 능력이 부족해서 생겼다고 단정하지 않는다.

현재 실패에서 확정된 것은 HTTP 400 invalid_json_schema와 root oneOf 거부다. 프롬프트 강화·재시도·모델 이름 변경만으로 해결된다고 볼 수 없다. CLI로 호출해도 CLI가 서버에 출력 schema를 전달하면 동일한 지원 제한을 만날 수 있다.

## 3. 권고 변경: 간단한 공통 데이터 형식 우선

사용자는 모델 교체 용이성과 경량 운영을 우선한다. 이에 따라 [이전 검토](HARNESS_OUTPUT_CONTRACT_REVIEW.md)의 복잡한 중첩 분기 우선 권고를 변경한다. **고정 필드·기본 타입·간단한 상태값만 생성 단계에서 제약하고 조건 조합은 Go에서 검사하는 안을 우선한다.**

개념 예시이며 현재 worker-v2에 그대로 제출할 수 있는 완성된 양식은 아니다.

```json
{
  "schema_version": "v2",
  "intent": "completed",
  "summary": "조회 결과 요약",
  "artifact": {"format": "markdown", "content": "답변 본문"},
  "decision": null,
  "evidence_refs": []
}
```

실제 변경에서는 현재 계약의 progress_ref/checks/risks 등도 빠뜨리지 않고 대응한다. 모델이 보고할 데이터와 커널이 소유하는 실행권·Run/Attempt 식별자는 구분한다. 설명 내용은 자유 텍스트로 두되 JSON 타입과 필드 경계는 단순하게 유지한다.

- 생성 schema에는 root oneOf/not 및 복잡한 조건 조합을 요구하지 않는다.
- provider가 요구하면 모든 필드를 required로 두고 해당 없는 항목은 null로 표현한다. 내부 optional 표현으로 바꾸는 것은 결정론적 변환으로 제한한다.
- completed+decision 존재, needs_decision+질문 누락, inquiry 결과 누락은 내부에서 계속 거부한다.
- 증거 실재·권한·검사 대상·최종 판정은 기존 커널 검증을 유지한다.
- 알 수 없는 값은 unknown/null/해당 없음으로 명확히 구별한다. 필수 증거를 임의 생성해 채우지 않는다.

이것은 생성 문법을 단순화하는 변경이며 성공 수용 기준을 완화하는 변경은 아니다. 복잡한 강제 기능이 지원되지 않는다는 이유로 일반 자연어에서 성공 여부를 추측하는 방식으로 내려가지 않는다.

## 4. 모델을 바꿀 때 매번 전체 schema 검사를 해야 하는가

완전히 무검증으로 바꿀 수는 없지만, 전체 하네스를 재검증할 필요도 없다. 호환성 단위는 모델 이름 하나보다 **provider + CLI 버전 + 모델 capability + 출력 계약 버전**에 가깝다.

| 변경 | 필요한 최소 확인 |
|---|---|
| 동일 adapter에서 지원 모델 변경 | 인증/모델 접근, 공통 출력 정상 결과, 필요한 MCP 기능의 작은 대표 실행 |
| CLI/provider 변경 | argv·출력/usage 수집·인증·MCP·취소/회수 차이 확인 |
| 공통 출력 계약 변경 | Go 변환/검증의 대표 정상·거부 테스트와 해당 provider 짧은 실행 |
| 변경 없음 | 기존 같은 계약/버전의 증거 재사용 |

완료/판단 요청의 의미 조합 테스트는 로컬 Go에서 처리한다. 매번 모든 조합을 유료 모델로 재생하지 않는다. provider 차이는 얇은 adapter 안에 두고 커널 상태 머신을 모델별로 복제하지 않는다. JSON 출력만 지원하는 provider는 생성 보장이 낮다는 것을 명시하고 승인된 workflow만 연다.

## 5. 현재 API/CLI 연결 사실

| 확인 항목 | 2026-12-11 관측 |
|---|---|
| 설치 설정의 모델 실행기 | Codex CLI 0.174.0-alpha.17, gpt-6.2-sol/low |
| 하네스에서 OpenAI 추론 API 직접 호출 | 현재 설치 경로는 CLI subprocess. 별도 직접 추론 SDK 호출 경로를 사용하지 않음 |
| Codex 인증 | 이전 설치 시험에서 ChatGPT 로그인 확인. 현재 provider env allowlist에도 OPENAI_API_KEY 없음 |
| Claude/Anthropic adapter | 현재 제품 Go 실행 코드에서 해당 구현을 찾지 못함. runtime에도 Claude 설정 없음 |
| 현재 셸 API 자격증명 | ANTHROPIC_API_KEY/ANTHROPIC_AUTH_TOKEN/OPENAI_API_KEY/CLAUDE_CODE_OAUTH_TOKEN 모두 미설정. 값은 읽거나 출력하지 않음 |
| 로컬 Claude CLI | `/Users/carlos/.local/bin/claude`, 2.1.337 |
| Claude auth status | loggedIn=true, authMethod=claude.ai, subscriptionType=pro, apiProvider=firstParty |
| 설치 daemon | 이번 확인 시 해당 설치본의 serve 프로세스 없음. 이전의 “실행 중” 기록은 당시 관측이며 상시 서비스가 아님 |

“API 오류가 발생했다”와 “하네스가 API 키로 직접 과금 호출했다”는 같은 말이 아니다. 현재 흐름은 하네스→Codex CLI→모델 서비스다. CLI도 내부적으로 서버와 통신한다. 로그의 HTTP/API 오류는 이 통신에서 발생할 수 있다.

이 프로젝트에서 중단할 Claude API 연결은 발견되지 않았으므로 존재하지 않는 연결을 껐다고 보고하지 않는다. 기기 전체의 모든 앱·계정 과금이나 다른 셸 설정을 조사한 것은 아니다. 기존 키 삭제·전역 로그아웃·다른 프로젝트 설정 변경은 하지 않았다. 새 직접 추론 API 연결이나 fallback도 만들지 않는다.

## 6. Claude 구독과 CLI 로그인

현재 공식 도움말은 Claude 구독 계정으로 로그인한 Agent SDK와 `claude -p`가 구독 사용 한도에서 사용량을 차감한다고 설명한다. API 키로 실행하는 경우와는 구분한다. [구독/비대화형 실행 안내](https://support.claude.com/en/articles/15036540-use-the-claude-agent-sdk-with-your-claude-plan)

따라서 개인의 공식 CLI 구독 로그인을 활용하는 방향은 가능하다. 다만 구독 한도는 소모되며, 실제 계정의 추가 사용 설정까지 확인하지 않은 채 별도 비용이 절대 없다고 보장하지 않는다. CLI 실행이라는 사실만으로 인증/과금 방식을 판별하지 않는다. API 키 환경 설정이 구독 인증 대신 사용될 수 있다는 공식 안내도 있다. [Claude Code 구독 안내](https://support.claude.com/en/articles/11145838-use-claude-code-with-your-pro-max-or-ultra-plan)

공식 문서는 사용자가 수정되지 않은 Claude Code에 본인 구독으로 로그인하는 경로와, 제3자 서비스가 사용자의 구독 토큰을 수집·대행하는 경로를 구분한다. 권고는 전자다. 하네스가 OAuth 토큰을 추출해 HTTP 요청에 재사용하는 방식은 만들지 않는다. [인증 경계](https://code.claude.com/docs/en/legal-and-compliance)

이미 Pro 로그인 상태여서 지금 다시 로그인할 필요는 없다. 나중에 로그인 갱신이 필요하면 사용자가 공식 흐름을 이용한다.

```sh
claude auth login --claudeai
claude auth status
```

설치 CLI help에서 `--claudeai`는 구독 로그인, `--console`은 API 사용 과금 로그인으로 확인했다. 사용자 선택·인증은 공식 CLI/브라우저에서 수행하고 토큰을 채팅에 붙여넣지 않는다. [공식 로그인 안내](https://code.claude.com/docs/en/authentication)

## 7. 하네스를 Claude CLI로 연결하려면

현재 실행기는 Codex 버전 문자열과 exec 옵션을 검사하고 Codex argv·JSONL을 사용한다. executable 경로만 claude로 바꾸면 정상 동작하지 않는다. 이미 로그인된 것과 하네스 adapter 준비는 별개다.

최소 구현 범위:

1. 기존 실행 인터페이스 아래 Claude CLI adapter를 추가한다. Go 커널·Run·작업공간·예산·검증 구조는 유지한다.
2. 공식 CLI의 print 실행, fresh 실행, 모델/effort, MCP, 결과/usage 수집, 종료·취소를 현재 계약에 대응한다. `--output-format json`은 업무 보고서 schema 자체와 구별한다.
3. 현재 설치 CLI가 제공하는 `--json-schema`에 단순 공통 schema를 적용할 수 있는지 확인한다. 지원되지 않으면 capability를 사실대로 보고하고 무단 fallback하지 않는다.
4. 실행 직전 인증 방식이 구독인지 확인한다. API 키·다른 provider·helper·profile 등에 의한 과금 경로 변경을 확인하며, 구독 경로가 아니면 자동 API 전환 없이 중단한다. 현재 로그인 상태는 준비 근거이지 미래 모든 실행의 보장은 아니다.
5. 사용자 인증은 공식 CLI가 관리하게 한다. 하네스는 토큰을 복사·저장하지 않고 필요한 환경만 전달한다. 이 프로젝트의 운영 모드를 CLI 구독으로 정하되 공식 CLI 자체의 인증 기능을 변조하지 않는다.
6. 작은 로컬 adapter 계약 테스트 후 읽기 전용 질문 한 건으로 실제 출력/MCP/수집을 확인한다. 기존 실패 Run과 그 증거는 보존한다. adapter 변경은 고정 Run의 실행 계약을 몰래 치환하지 않고 지원된 revision/별도 인수 Run과 계보로 명시한다.

이번 요청은 전환 방식의 검토·정리이며 실제 Claude adapter 구현이나 유료 호출은 하지 않았다. Claude API 중단 의도는 **새 직접 API 경로 미사용, 공식 CLI 구독 경로 우선, 인증 불명/만료 시 자동 API fallback 금지**로 반영한다.

## 8. 다음 작업 권고

먼저 단순 공통 보고서 형식을 확정하고 현재 Codex schema 오류를 그 형식으로 해소한다. 이어 Claude CLI adapter를 같은 계약에 연결한다. 둘 다 같은 커널 판정을 사용하게 하면 모델 교체는 경량 호환성 확인으로 제한할 수 있다. 두 provider의 모든 기능 조합이나 전체 TC를 반복할 필요는 없다.

이전 중첩 분기 우선안은 이 사용자 요청에 따라 우선순위에서 내린다. 문서 변경은 구현/설치 완료가 아니며, 현재 첫 inquiry의 schema 오류가 해소된 것도 아니다.
