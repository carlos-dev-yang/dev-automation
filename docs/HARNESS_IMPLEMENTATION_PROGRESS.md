# V2.4 구현 진행 기록

기준: [V2.4](HARNESS_V2_4_DESIGN.md), [I00~I13](harness-v2.4-implementation/README.md), [구현 스킬](../skills/impl-design-driven/SKILL.md).

## 실행 지침과 현재 상태

- 메인 에이전트가 구현. 서브에이전트 없음. 주요 phase별 읽기 전용 리뷰는 별도 채팅.
- 테스트 선작성→실패 확인→구현→영향 검사→커밋. 주요 phase에서 전체 검증·설계 대조.
- 현재: V1 제거 후 Go 구현 없음. 설계/추가 리뷰/후처리 문서를 구현 기준으로 먼저 커밋한다.
- 기존 Go 1.26.3 최소 버전, 로컬 Go 1.27.4 / golangci-lint 2.15.0. Node 스킬 검증기는 유지.
- 외부 runtime·임시 테스트 자원만 사용. 운영 DB/원격 설정/실제 작업 브랜치를 변경하지 않는다.

## 단계와 완료 근거

| 단계 | 상태 | 핵심 검증 |
|---|---|---|
| 준비 | 완료 | 스킬 영속화, guardrail, 설계 기준 커밋 |
| P0 / I00 | 기본 계약·리뷰 교정 완료, DTO/포트는 소비 단위에서 확장 | 전이·후보/증거·취소 우선·goal·검증 fan-in 순수 계약 |
| P1 / I01~I05·I13 fake | 진행 | 실제 SQLite 접수/claim/CAS·예산·재시작·결정·증거·후처리 |
| P2 / I03~I07·I13 | 미착수 | 프로세스/워크트리/스킬/CLI·HTTP·MCP·실제 provider/머지 capability별 검증 |
| P3 / I08 | 미착수 | Blueprint/Slice/국소 복구/최종 인수 |
| P4 / I09 | 미착수 | 원인·사례·승인 발행/활성화 |
| P5 / I10 | 미착수 | 동일 접수·질문·결과의 채널 연결 |

## 검증·설계 교정·리뷰 이력

아직 제품 검증 없음. 문서 링크/Go 예제 문법 검사는 구현 인수 근거가 아니다.

## 다음 작업

기계적 import/exec 경계를 V2.4 패키지 구조로 보강하고 P0 시나리오 테스트를 먼저 작성한다. 각 phase 결과와 리뷰 대상 커밋을 여기에 갱신한다.

### 준비 완료

- 설계·스킬 기준 커밋: `8a23a32`.
- `impl-design-driven`: 저장소 23개 스킬 검증 및 skill-creator quick_validate 통과. quick_validate의 PyYAML은 `/tmp` 전용 venv에만 설치했다.
- 경계 반례 Red: domain의 database/sql import가 기존 lint를 통과함을 확인.
- Green: domain SQL, 직접 exec 우회는 거부하고 process/spawn 경계만 허용하는 실제 lint fixture 통과.
- 기존 lint에 nilerr/nolintlint·domain/core/workflow depguard를 보강. G204 전역 제외를 spawn 한 파일로 축소. 전체 static 때만 boundary fixture 실행.
- 기존 공식 구현 스킬의 매 Slice full/중단 규칙보다 이번 사용자 지침(phase 검증·설계 결함 교정)을 우선한다. 공식 스킬 원문은 변경하지 않음.

### P0 공통 계약 첫 구현

- Red: domain 테스트만 작성한 상태에서 구현 부재로 실패. Attempt/goal 추가도 테스트 선작성 후 undefined API 실패 확인.
- Green: 취소 우선/terminal 재활성 금지, work 마무리 1회/gate 무worker, unknown 실행 관측 선행, PR/merge 목표 구분, commit/artifact A/B·증거·coverage·CRITICAL, 예산/unknown 정산 시나리오 통과.
- `bash scripts/verify-go.sh full`: lint/실제 경계 반례/vet/race/build/JSON fuzz 통과. executable 없음으로 smoke 미대상.
- 설계 대조: 도메인은 순수 계약만 소유. SQL/실제 증거 검증/실행 권한의 진실값은 후속 커널/어댑터가 구성한다. 순수 테스트 통과를 실제 실행 보장으로 표시하지 않음.
- 다음: 확정 커밋 독립 리뷰, I01/I02 실제 SQLite 접수·claim·결정·취소·검증 주기. 세부 DTO/포트는 호출자가 생기는 Slice에 추가.

- P0 커밋: `db2a2ff`. 독립 리뷰 채팅: `01a250f8-6514-7733-8247-ce46ae2331d9` (host `local`), 읽기 전용·확정 커밋 기준. 이후 phase도 이 채팅에 인계. 리뷰 결과는 wait_threads로 수집한다.

### P0 독립 리뷰 교정

- 리뷰 지적 3건 모두 수용: JSON case alias 덮어쓰기, waiting→planning 미해소 우회, gate ready→verifying 실행권 누락.
- `TestReviewRegressionsCannotBypassAcceptanceOrWait` Red에서 세 반례 모두 재현, 교정 뒤 domain 테스트 Green.
- wire key는 소문자 snake_case로 고정해 encoding/json의 case-insensitive alias를 거부하도록 I00도 명확화했다. 기존 판정/상태 기준을 낮추지 않음.

### P1-A 접수 저장

- modernc.org/sqlite v1.64.0 고정(최소 Go 1.26.0, 현재 module 1.26.3 유지). SQL/driver는 adapter 밖에 노출하지 않음.
- Red: 실제 SQLite+kernel 접수 테스트 선작성 후 미구현 import 실패. Green: 8개 동시 재전송→한 Run/한 event, 변경 본문 conflict, DB 재오픈 후 원문/payload/첨부 유지, 중간 오류 rollback.
- 파일 DB WAL/FULL/foreign_keys, 연결 수 1, tx 기한/제한 busy 재시도. tx는 짧은 쓰기 예약을 위해 driver의 immediate 방식을 사용하며 외부 I/O는 없음.
- 실제 app singleton·인증·워크플로우/실행은 아직 미연결. P1 전체 완료 아님.


### P1-B 실행권/취소

- 테스트 선작성 Red 후 claim 구현. 두 요청 중 한 요청만 reservation/예산/Attempt/start effect를 함께 저장한다. claim은 SQLite 조건 확인으로 결정하며 메모리 락을 원본으로 쓰지 않음.
- 취소 actor 확인·멱등 intent·token 폐기와 stop effect, 취소 후 ready 조회 및 직접 claim 차단.
- 실제 SQLite/race 집중 검증. schema 확장으로 migration fixture가 여러 행을 한 키로 바꾸던 테스트 오류를 교정하고 unknown migration을 사전 거부하도록 명시화.
- 아직 gate 발급/실제 실행/제출은 미연결. 미지원 gate를 worker로 실행하지 않고 명시 오류로 남김; 다음 Slice에서 같은 커널의 검증 행동으로 구현.
