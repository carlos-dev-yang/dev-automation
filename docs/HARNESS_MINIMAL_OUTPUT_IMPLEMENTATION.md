# 최소 출력 계약 교정 및 실제 호출 기록

2026-12-11 · **출력 계약 교정/실제 수용 PASS, MCP 운영 인수 FAIL·주 DB 복구 미완료**

코드 `1fd32113ffa886b8faf4c57d7caa83452793a67a`

## 결정과 구현

사용자 요청에 따라 Claude CLI 어댑터는 후속으로 둔다. worker-v2/plan-v1 보고서 전체가 여러 형식 중 정확히 하나여야 한다는 생성 제약(oneOf/not)을 제거했다. provider에는 단일 객체의 필드·타입·허용 상태를 전달하고, 실행 의미·권한·게이트는 기존 Go 경로에서 검사한다. 형식 일치가 검증 PASS를 뜻하지 않는다.

| 필드 | 타입/값 | 필요한 이유 |
|---|---|---|
| schema_version | string, v2 | 계약 식별 |
| intent | string, completed / needs_decision | 완료 또는 사용자 결정 경로 선택 |
| summary | 비어 있지 않은 string | 결과/중단 이유 요약 |
| progress_ref | 비어 있지 않은 string | 진행 위치 보존·결정 후 재개 |
| evidence_refs | string 배열, 없으면 [] | 근거 참조 연결 |
| decision | object 또는 null | 사용자 판단 요청 |
| artifact | object 또는 null | 결과 본문 전달 |

생성 API의 지원 형식에 맞춰 위 필드는 모두 required로 나열하고 미사용 decision/artifact는 null로 보낸다. 내부 파서는 이 두 값의 생략도 nil로 처리하며, 실제 필수 데이터와 의미 조건을 검사한다. 전체 보고서의 union 일치 검사는 없다.

- decision: question/impact는 비어 있지 않은 문자열. options는 문자열 배열이며 자유 답변이면 [], recommendation은 추천 없으면 빈 문자열. 기존 사용자 결정 UI/재개 데이터는 유지한다.
- artifact: format은 worker에서 text/markdown, plan에서 json. content는 자유로운 결과 문자열이다. 계획 내용 자체의 JSON·의미 검증은 기존 별도 gate 책임이다. 내부 본문 상한 512 KiB도 유지한다.
- completed이면 decision은 null, needs_decision이면 유효한 질문과 판단 맥락이 있어야 한다. 이 조건은 Go가 강제한다.
- 완료 inquiry의 실제 답변과 완료 plan의 제안 본문은 기존 결과 수집 경계에서 요구한다. 생성 스키마에서 null을 허용한 것을 빈 결과의 완료 승인으로 해석하지 않는다.
- checks/risks 자가 보고 목록은 생성 스키마에서 제외했다. 실제 검사 결과 수집·실패 판정은 그대로다. Go typed 필드는 현재 보존 증거를 읽기 위해 남겨 두고 필수 검사만 해제했다.

스키마 원문은 worker 1,238→1,040 bytes, plan 1,251→1,029 bytes로 줄었다. 반면 제거한 의미 조건을 설명하는 짧은 입력 지침이 추가됐다. 전체 프롬프트 토큰 절감을 측정했다고 주장하지 않는다. 모델별 모든 JSON Schema 기능을 통일한 범용 어댑터도 이번 범위가 아니다. evaluation-v2와 Claude CLI는 변경하지 않았다.

## 요구 기반 확인

1. 최소 필드의 completed/needs_decision과 최상위 oneOf 반례를 먼저 작성했다. 기존 구현은 예상대로 Red였다.
2. 필드 계약/필수 검사를 교정한 뒤 domain 지정 테스트3개 PASS. completed+질문, 질문 없는 판단 요청, 미지원 intent 거부를 유지했다.
3. 기존 candidate 계획 여정1개로 missing_body/wrong_format의 수집 거부를 확인했다. 생성 스키마의 조건부 검사를 없애면서 실질 보호 검사를 삭제하지 않았다.
4. contextassembly 입력 고정/재로딩 시나리오2개 PASS. assembler는 context-v6이며 입력·템플릿·schema hash를 고정한다.
5. pre-commit은 변경된 domain/contextassembly lint 및 compile만 수행했다(0 issues). 전체 테스트·전체 코드 재리뷰0회.
6. 셀프 리뷰1회 + 승인된 별도 읽기 전용 리뷰1회 = 2/3. 독립 리뷰는 지정 diff PASS, 실제 provider/usage/과거 입력 호환성은 별도라고 명시했다. 추가 리뷰 루프는 열지 않았다.

## 설치 및 운영 중 확인된 경계

- 새 바이너리는 커밋의 clean archive에서 빌드했다. 별도 TC02 dirty 테스트 파일과 미커밋 운영 문서는 포함하지 않았다. 원격 push 없음.
- 설치: `/Volumes/Sub/dev/dev-automation-runtime/releases/20261211-1fd32113ffa8/rd-harness`.
- binary SHA256: `50ee46e62aba980f0cf2bf6ebdaee4016abf6c34709d6769304e138f998a449b`.
- 이전 바이너리·DB backup·실패 원문은 보존한다. skills/settings는 기존 승인 snapshot과 같은 해시를 사용한다. 소스 질문 대상도 기존 고정 commit이다.
- 로컬 Codex CLI가 0.174.0-alpha.17→0.177.0-alpha.2.1로 업데이트돼 있었다. 첫 시작은 버전 핀으로 차단됐고 실제 버전/필요 옵션 확인 뒤 runtime 설정을 교정했다. 모델 호출 전 실패다. 전후 결과를 동일 provider 버전의 A/B 실험으로 취급하지 않는다.
- 기존 Run의 고정 입력은 context-v5다. 새 바이너리에서 취소 완료 시 입력 검증이 unsupported로 막혔고, 원래 바이너리로 두 Run의 취소·후처리를 완료했다. 따라서 운영 교체는 기존 버전에서 진행/대기 Run을 먼저 마무리하거나 해당 버전으로 계속 관리해야 한다. DB의 입력 해시를 덮어쓰지 않는다.
- 원래 DB의 stable view는 취소/후처리 complete 이후에도 blocked 예약이 남았다. 교체 전 DB backup에도 이미 같은 blocked 상태와 Attempt dirty=0이 있었음을 확인했다. 원인 전체는 이번에 확정하지 않았다. SQL 수정이나 무조건 잠금 해제는 하지 않는다. 이 문제를 스키마 실패의 해결로 포장하지 않는다.
- 실제 스키마 수용 여부는 별도 acceptance DB·포트 18742에서 같은 등록 프로젝트, 같은 소스 ref와 동일 skills/settings 해시로 확인한다. 주 운영 DB·격리된 stable view는 그대로 둔다. 이 독립 시험의 성공을 원래 DB 복구나 자기 개발 전체 준비 완료로 확대하지 않는다.

## 실행·실패 이벤트

| 순서 | 사건 | 호출/조치 |
|---|---|---|
| 1 | 기존 설치 Run 165a3bde9026fd0ff506cdf3783cd531 | provider oneOf 거부, 1회/4,987ms; 원문 보존 |
| 2 | 요구 반례 Red→구현 Green | 국소 검증, 모델 호출0 |
| 3 | 새 binary 설치 시 provider 버전 핀 불일치 | 실제 버전 확인 후 설정 교정, 호출0 |
| 4 | 주 DB 시험 Run 31043fe3f06cabe67d0952cadd476a63 접수 | 기존 shared-view 예약 때문에 planning 대기, Attempt0 |
| 5 | 두 Run 취소 요청, 새 binary의 과거 입력 검증 unsupported | daemon의 자동 backoff 경고 관측 후 종료. 원래 binary에서 취소/후처리 완료; 잠금 상태는 보존 |
| 6 | 별도 acceptance 환경 구성 | project/skills 먼저 등록. settings envelope를 중복 감싼 요청1회 거부→그 요청만 교정 성공. 앞 단계 반복 안 함 |
| 7 | 별도 Run 01f01e1d7b1f2f2a39e7aa534b23dbbe | 실행1회/52,365ms, Run done·후처리 complete·예약 free. MCP 호출은 승인 부재로 실패 |

개발 리뷰 상한은2/3, 스키마 교정 후 동일 원인 실패0/3으로 종료한다. 첫 Red는 요구 반례 확인으로 교정 실패와 구분한다. 도구 편집 형식 오류1회는 파일 변동 없이 해소했다. 운영 설정 실패는 위에 별도로 기록했다. 커널 dispatcher의 자동 backoff는 개발 에이전트 교정 횟수와 별개이며 횟수 상한을 자동 집행한다고 주장하지 않는다. TC02의 기존 중단/사용량 계측 문제는 이 카운터에 숨기거나 초기화하지 않는다.

## 최종 인수 결과

| 확인 항목 | 결과 |
|---|---|
| 실제 provider의 단일 객체 schema 수용 | PASS. HTTP 400 없이 답변 생성 |
| 최소 필드 JSON 및 결과 본문 저장 | PASS. completed, decision=null, checks/risks 미포함 |
| 실행/후처리 | Attempt exited/exit0/cleanup_complete, Run done, finalization complete, 시험 stable view 예약 free |
| MCP skill 조회와 제출 | FAIL. 두 도구 모두 `MCP tool call cancelled: interactive approval is unavailable in exec mode` |
| 토큰 계측 | 제품 usage는 unknown. 이번에는 provider transcript에 실제 usage가 존재하므로 무출력으로 설명하면 안 됨 |
| 주 DB 복구 | 미완료. 원래 두 Run 취소/후처리는 완료했지만 stable view 예약 blocked 보존 |
| 최종 daemon 상태 | 주/시험 daemon 모두 정상 종료. 새 바이너리 current 유지, 상시 자동 시작 없음 |

요청 모델/effort는 gpt-6.2-sol/low이며 실효 모델/effort는 제품 기록에서 unknown이다.

실제 보고서는 worktree 정리 흐름을 네 문장과 소스 참조3개로 제공했고, summary에 MCP 조회/제출 실패도 명시했다. 하지만 `require_mcp=true`가 실제 도구 성공을 완료 조건으로 강제하지 않아 파일 보고서 수집으로 `done`이 됐다. **done은 이번 운영 인수 PASS가 아니다.** 출력 스키마 문제의 해결과 MCP 사용 의무의 제품/호스트 계약 문제를 분리한다. 현재 요구사항이 MCP 성공을 반드시 요구하므로 이 결과로 작은 코드 변경이나 자율 개발 단계에 진입하지 않는다.

비대화형 CLI 승인 문제는 sandbox 해제·승인 우회 플래그로 덮지 않았다. 후속은 정확한 MCP 서버/도구에 대한 승인 설정과 성공 증거 요건을 정의하는 것이며, Claude CLI 구현과는 별개다. worker의 `needs_decision`은 실행 중 사용자 판단 요청이지, 도구 승인 장치의 대체 수단이 아니다.

provider의 `turn.completed.usage` 원문은 input_tokens=178886, cached_input_tokens=148736, cache_write_input_tokens=0, output_tokens=1401, reasoning_output_tokens=0이다. 이는 provider가 보고한 해당 CLI turn 누적값이며 단일 프롬프트 크기나 유료 금액으로 환산하지 않는다. 제품의 input/output/비용 필드는 여전히 unknown이다. 새 이벤트 필드/형식과 현재 parser의 호환성은 TC02 후속 범위에서 확인해야 하며, 이번에는 usage 코드나 기대값을 바꾸지 않았다.

이번 교정의 하네스 실행은 Attempt1회, 앞선 oneOf 실패까지 합하면2회다. 중간 주 DB 대기 Run은 Attempt0회다. CLI 내부의 개별 모델 API 요청 수는 계측하지 않았으므로 “API 요청 총2회”라고 주장하지 않는다. elapsed 합계는 57,352ms지만 이전 실행의 토큰이 unknown이므로 두 실행의 토큰 합계는 알 수 없다.

실제 증거는 runtime의 `acceptance/flat-schema/evidence/result.json`, `answer.json`, `final-status.json`, 해당 state의 immutable artifact 원문에 있다. 원래 DB와 최초 거부 증거는 기존 위치에 보존한다. 주/시험 환경의 마지막 상태와 실행 경로는 `supervision/CURRENT.md`가 안내한다.

## 다음 순서

1. 이번 최소 출력 계약을 유지한다. 추가 필드는 실제 소비 필요가 생길 때만 도입한다.
2. 자기 개발 시험 재개 전, 주 DB의 shared-view 예약 복구와 구 입력 버전의 종료/교체 절차를 해결한다. 승인된 상태 전이를 사용하고 SQL로 잠금/입력 해시를 덮어쓰지 않는다.
3. 현재 Codex CLI의 비대화형 MCP 승인 설정과 `require_mcp` 완료 기준을 확인한다. 실제 guide/submit 성공까지 운영 PASS를 보류한다.
4. 이번 실제 provider usage 이벤트를 TC02 계측 교정의 반례로 연결한다. 기존 중단 이력은 유지하고 무조건 unknown 기대값으로 약화하지 않는다.
5. Claude CLI 어댑터는 사용자 요청대로 후속 구현한다. 이번에 API 인증/로그인/구독 경로를 변경하지 않았다.
