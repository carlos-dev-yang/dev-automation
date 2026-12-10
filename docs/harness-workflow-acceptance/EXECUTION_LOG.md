# 내부 인수 실행 기록 — 2026-12-10

시작 `f8e53fb`, branch `codex/scoped-review-test-skills`. 사용자 요청에 따른 독립 내부 인수다. 메인 에이전트만 실행한다. 모델/원격 응답은 fixture이며 실제 SQLite/Git/OS/daemon/MCP 경계를 사용한다. P/R 외부 실행은 이번 L 실행과 구분한다.

## 고정 범위와 한도

- TC-01~10 순서로 연결 정상 여정과 지정 실패 경계를 확인한다. 기존 E01~E20 중 해당 selector만 `-count=1`로 실행하며 전체 패키지/full을 반복하지 않는다.
- 연결 공백 TC-02(MCP 변경), TC-08(collector→publication→resume)은 기존 helper를 연결해 시험한다. 독립 경계 PASS를 연결 여정 PASS로 합산하지 않는다.
- 요구는 SCENARIOS.md, 판정/횟수는 eval-checkpoint-review1.0, 테스트는 test-spec-driven1.0, 구현은 impl-design-driven3.0. 교정은 ops-remediation-director3.0, 스킬 제안은 ops-skill-evolution2.1과 작성 가이드.
- checkpoint별 리뷰 최대3, 동일 목표 교정 실패3이면 중단. 최초 재현 Red와 교정 실패를 구분한다. 예산·재시도 제품 한도와 이 개발 작업의 카운터도 구분한다.
- 원본 명령/Go JSON 결과: `/tmp/harness-acceptance-20261210/`. Go t.TempDir 자원은 테스트 종료 시 회수되므로 결과 assertion과 로그만 보존되며, 삭제된 DB를 사후 조회할 수 있다고 주장하지 않는다.

## 이벤트

| 단계 | 행동/관측 | 판정·다음 조치 |
|---|---|---|
| 시작 | clean 상태, 현재 TC·진행 기록·D17·구현/테스트/리뷰/교정/스킬 작성 규칙 확인 | 기존 개발 full은 반복하지 않음 |
| TC-01 | 실제 inquiry daemon 및 원문/멱등 접수 selector 실행 | PASS, source 고정 경계를 추가 확인 |
| TC-02 최초 Red | MCP 코드 여정 계약을 선작성. 기존 SDK fixture가 read-only inquiry만 허용하여 변경 worker를 거부, Run이 decision 대기 | 제품 결함으로 단정하지 않음. fixture의 명시적 work/evaluate 지원을 보강하고 같은 여정만 재실행. 교정 실패0/3 |
| TC-02 보강1 | work/evaluate SDK 제출 지원 후 decision 대기. 평가 보고 증거 참조가 비어 있음 | 보강 후 실패1. 종료0/PASS만으로 통과시키지 않은 커널은 정상 |
| TC-02 진단 | 실패 시 실제 transcript/stderr를 기록하도록 helper 보강. 동일 여정 재현, 모든 역할 종료0 확인 | 교정 없는 진단 실행1. 최초 실패 시 이 정보가 없었던 관측 준비 부족 |
| TC-02 보강2 | 후보/기계검사 증거를 평가 보고에 연결. Run Done 이후 공통 usage assertion에서 FAIL | 보강 후 실패2. MCP fixture가 출력하지 않은 토큰12/4를 기대한 오류. 진단 포함 보수적 목표 한도3에서 중단, 추가 1회 권한 질문 |
| TC-03 최초/재현 | 다른 daemon과 겹친 최초 실행60.17초에 decision 대기. OS 여정을 순차로 격리하고 진단 로그만 추가한 재실행28.75초 PASS | 제품 코드/timeout/기대값 변경 없음. 환경 부하 가설이며 첫 원인 미확정. 확정 교정으로 포장하지 않음 |
| TC-03~05 | 계획 revision 한도·누적 복구 발급, dirty 질문/정리 중 답변 보존·예산, 경쟁 claim/spawn gap/취소 지정 race | 모든 선택 시나리오 PASS. 제품 재시도 한도와 작업자 리뷰 카운터를 구분 |
| TC-06~07 | 정확한 원격 목표·한도/재승인, 로컬 bare sync, 실제 bundle 복원/worktree/branch 보존·삭제, unknown 정리 차단 | L PASS. 실제 보호 GitHub·Docker 인수로 확대하지 않음 |
| TC-08 연결 | 기존 수동 ReplayResult 삽입 제거. 기존 child 실행 helper 추출 후 실제 collector 결과 ID를 publication→activation→resume에 전달 | 두 selector PASS. 자기1+읽기 전용 별도2/3. 리뷰는 이전 개발 전체를 재개방하지 않음 |
| TC-08/09 완결 계약 | TC08 원래 Run 새 revision의 worker/check/A-B→Done 추가. TC09 같은 채널 Run 질문 발신→답변 수신→검증→Done/결과 발신 추가 | 최초 컴파일에서 TC09 Notice.RunID 필드 접근 오류. Event.RunID로 기계적 교정1회. 기대값 변경 없음 |
| TC-08/09 확인 | TC08 1.03초, TC09 0.10초 PASS. 실제 Run/Replay/Decision ID를 로그에 남김 | TC08 자기/별도/최종확인3/3 종료, TC09 자기/별도2/3 종료. fixture 검사/모델/Git 후보 경계 유지 |
| TC-08~10 기존 반례 | 개선 child 실제 daemon/validator, Replay unknown/증거/비용 거부, 채널 stale/unknown/loop 분리, source pinning·단계 effort·미지원 모델 거부 | 지정 범위 PASS. 실제 모델 품질/교체 및 Telegram은 미검증 |
| 추가 사용자 질문 | TC02 의미·실패·usage 계약 설명 요청. 재개 승인하지 않았으며 나머지 TC 계속 지시 | TC02 중단 유지. 별도 [사용량 설명](TC02_FAILURE_AND_USAGE.md) 작성; usage parser 단일 테스트1회 PASS |
| 자기 피드백 | fixture 입출력 차이, 실패 증거 늦은 확보, 병렬 부하·단계 연결 공백을 정리 | skill-creator/작성 가이드 적용, eval-workflow-acceptance draft 생성. 제품 gate/official 스킬 변경 없음 |
| 기계 검사 | 변경 app/integration 대상 lint 0 issues. 필수 skill validator PASS(기존 humanizer 길이 경고 유지) | 전체 테스트/빌드 재실행 없음. 통계 스크립트 CWD 실수1회는 경로만 교정, lint 재실행하지 않음 |

## 카운터 해석

TC02: 최초 Red1 + 실제 보강 후 실패2 + 진단 재실행 실패1. 보수적으로 후속 목표 실패3으로 중단했다. 이를 “동일 제품 결함이 3회 자동 복구 실패”라고 부르지 않는다. 사용자의 설명 요청은 승인으로 간주하지 않는다.

TC03: 최초 실패1, 진단 재실행 PASS1, 제품 교정0. TC08: 최초 연결 PASS, 원래 작업 완료까지 범위 보강 후 PASS, 기능 교정실패0. TC09: 작성 중 컴파일 실수1, 첫 실행 PASS, 기능 교정실패0. 제품/채널의 주입된 실패는 인수 기대 결과이며 에이전트 교정 실패로 세지 않는다.

서브에이전트 사용0. 승인된 기존 리뷰 채팅이 보관 상태여서 요청1회가 전달되지 않았고, 보관 해제 후 같은 채팅에서 읽기 전용 검토했다. 전달 실패는 리뷰1회로 세지 않는다. 별도 리뷰어는 코드/검사 실행 없이 diff와 제공된 근거만 확인했다.


## 마무리 기록

- 기존 근거표42개 전체 실행/최종 PASS. 추가 반례/연결 포함 고유 top-level PASS56개. TC02 신규 코드 여정1개는 FAIL/중단이며 숫자를 TC 전체 통과 수로 쓰지 않는다.
- MCP 조회/보조검사의 직접 영향2개도 PASS. 이는 사용자가 결정 대기 중인 TC02 코드 여정의 재시도가 아니다.
- 사용자가 TC02의 의미·실패와 사용량 계약을 요청하여 별도 설명서를 작성했다. 실제 보강 후 실패2회/진단1회를 구분해 최초 안내를 정정했다. 재개 승인 없음.
- TC08/09 검증된 연결은 `a797d87`로 커밋했다. hook은 직접 패키지 lint/compile만 수행하고 시나리오 재실행하지 않았다. TC02의 미해결 app/MCP fixture diff는 검증 완료 커밋에 포함하지 않았다.
- 새 draft의 필수 Go validator PASS. Host Python 보조 validator는 PyYAML 미설치로 미실행; 이를 성공으로 보고하지 않는다. 필요 없는 의존성 설치/전체 검사는 하지 않았다.

- TC02 설명은 별도 사실 확인 범위로 자기/외부/추가 제출-종료 경계 확인 합계3/3 종료. 차단 없음, `not_started`가 확정되면 호출·시간0 정산/예약 반환한다는 Advice를 문서에 반영. TC02 기능 재실행/교정 승인으로 해석하지 않음.


## 후속 사용자 요청 — 토큰 제공 누락 원인 측정

- 사용자가 토큰 제공이 실행기 의무라고 명시하고 원인만 별도 측정·보고 요청. 기존 중단 카운터 유지. 새 측정 범위는 현재/선출력/제출후지연3조건 , TC02 코드 전체/full 미실행.
- 3조건 1회  총13.88초. current stdout 0 exit 0로 원래 무출력 확정; before13/7  exactknown으로 parser/저장 양성 대조; delayed stderr 표식 후 exit-1, timedout/truncated false, stdout 0으로 제출 뒤 수집 기회 상실 재현.
- 측정 후 교정 실패 0, app 변경 대상 lint 0 issues. 제품policy/assertion/fixture 수정 0. 진단 PASS는 가설 관찰 성공이며 필수 계측/TC02 PASS가 아님.
- 이전 기대값 분리안만으로 종료하는 권고를 철회하고 [원인 보고](TC02_USAGE_ROOT_CAUSE.md)로 대체. 실제 provider의 최종 total 생성/수집 계약을 맞추는 것이 후속 작업이다.

- 새 원인 측정 범위의 자기/별도 읽기 전용 리뷰 2/3에서 종료. 원본 transcript와 보고 일치, 차단 없음. 기존 TC02 교정 실패 이력은 초기화하지 않았다.
