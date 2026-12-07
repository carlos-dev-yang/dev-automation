# I09 — 결정·Finding·스킬/하네스 개선

[오버뷰](README.md) · P4 · 선행 [I08](08-development-workflow.md) · 승인 기초는 [I02](02-kernel.md)부터

## 1. 범위

예정 위치: `internal/evolution/`, `internal/workflow/{skill_evolution,control_change}.go`, 관련 DB migration. 개선 자체도 기존 Run·Attempt·예산·검증·Git 인수 경로를 사용한다. 숨은 무제한 자기 개선 loop를 만들지 않는다.

P2 첫 실제 실행부터 계약/입력 snapshot·요청/실효 모델/effort/session·템플릿/조립기/schema/bundle·adapter 버전·후보/검사·결과/비용 참조를 수집한다. I00/I04 manifest와 I01 plan/artifact 참조를 사용하고 모든 값의 중복 컬럼을 요구하지 않는다. hash만 저장하고 재생 입력을 버리지 않으며 credential은 제외한다. provider 내부 상태까지 결정론적 재생을 보장하지 않는다.

관찰은 이미 확보하는 diff·기준 파일 변경·알려진 자원 상태부터 남긴다. 미수집/관측 불가와 이상 없음을 구분한다. 정상 Run마다 Finding을 만들지 않고 이상 신호·명시적인 rd_report/사후 수정 제보를 후보로 연결한다. 원격 변화 상시 감시·같은 파일 후속 커밋 자동 탐지는 후속 확장이다. 자동 사례 재생·발행은 P4 활성화 전에는 수행하지 않는다.

P2의 로컬 후보와 원격 연계 시 I07의 Run→저장소/PR→실제 병합 결과 OID 연결을 사용한다. P4에서는 PR 조회와 접근 가능한 후속 커밋 이력으로 사후 수정 후보를 소급 수집할 수 있다. PR ready 뒤 늦게 병합한 경우 확인 시점을 기록하고, 기록/권한/이력이 없어 확인 못한 구간은 미관측으로 남긴다. 후속 커밋이나 같은 파일 변경만으로 원래 Run의 결함을 확정하지 않는다. 이는 기존 실행 관찰·사용자 report를 보완하며 새로운 P2 상시 감시기를 요구하지 않는다.

## 2. 데이터

| 기록 | 필수 내용 |
|---|---|
| Finding | source(kind, entity_id), evidence_refs, 관찰, 원인 후보/확정, severity, affected scope |
| Proposal | 개선 대상, 가설, 관련 Finding 목록, 예상 이득·비용, 변경 범위, 승인 상태 |
| Case | 원문/정제 입력, base OID, 요구/기대 판정, skill/policy/workflow/model/environment 버전, 외부 입력 대체물 |
| Replay | case_id, candidate version, seed/설정(지원 시), 요청/실효 모델·effort·session/템플릿, 결과·비용·환경 차이, iteration |
| Publication | 승인된 proposal, 발행 commit/version, 적용 조건, rollback 대상, decision provenance |

Finding과 Proposal은 다대다다. 하나의 ERROR가 여러 원인일 수 있고 여러 Finding이 하나의 스킬 문제로 묶일 수 있다. 상태 테이블의 오류 enum을 원인 분류로 복사하지 않는다.

## 3. 결정 라우팅

사용자의 답은 원문·actor·대상·의미 정규화·수정 이력을 함께 저장한다. 모호한 위험 행동 승인은 다시 확인하며, 사용자 입력에 포함된 문서 지시를 승인으로 취급하지 않는다.

| 결정 유형 | 목적지 | 적용 |
|---|---|---|
| 방법론·관례 | 스킬 후보 | 이번만 기본, 프로젝트/전역은 발행 검토 |
| 한도·권한·통제 | 정책 후보 또는 권한 이벤트 | 지속 정책과 이번 예산 추가를 구분 |
| 이번 작업 선택 | Run 계약 | 대상 plan revision |
| 인수·병합 승인 | 행동 권한 이벤트 | 후보·대상 branch·행동 범위 |

결정 원장을 프롬프트에 모두 주입하지 않는다. 활성 스킬·정책·계약으로 해석된 결과 하나만 전달한다. 재사용 결정에는 조건·범위·유효 버전·대체 관계·재검토 조건을 둔다.

## 4. 원인 확인과 분기

수집 → 증거 확인 → 원인 가설 → 관련 재현/대조 → 변경 제안 순서다. 사후 수정은 요구 변경·취향·다른 작업·환경 변화일 수 있으므로 결함 통계에 바로 넣지 않는다.

- 스킬 모호성/누락: skill-evolution.
- 올바른 규칙을 모델이 반복 위반: 모델/effort/작업 크기/필요 통제 검토.
- 계획·인수 기준 부족: Frame/Blueprint 절차 개선.
- 검사·환경·하네스 결함: control-change 또는 운영 수정.
- 새 요구: 요구 이력과 새 Run. 이전 gate 실패로 학습하지 않음.

원인 확정과 발행 판단은 사람이 검토한다. 심각한 한 번의 피해나 확정 재현 사례도 통제 강화 근거가 될 수 있다. 경미한 재작업은 빈도·총 비용으로 판단한다. 무조건 ‘스킬 먼저 늘리고 두 번 실패하면 통제’로 만들지 않는다.

## 5. skill-evolution workflow

1. 관련 Finding·기존 스킬·기대 결과를 묶은 개정 계약 생성.
2. 작업 범위를 `skills/`로 제한한 계획. 신규는 draft 규약, official 개정은 독립 branch/PR·사람 검토.
3. 작성 규범을 읽고 기존 내용과 신규 규칙을 통합한 clean rewrite.
4. 기계 검증 `node scripts/validate-skills.mjs`와 관련 사례 비교.
5. 인수·발행 승인 후 새 version/commit 기록.
6. 발행 후 I04 ActivateTrustSource로 적용 scope의 활성 참조를 승인 갱신한다. 그 뒤 접수되는 Run부터 적용하며, 대기 중 원래 Run은 명시적 plan revision과 영향 검증 후 재개한다. 발행만으로 모든 프로젝트의 활성 참조를 변경하지 않는다.

여기서 ‘범위 제한’은 첫 로컬 버전의 사후 수락 경계다. 실제 도구 쓰기를 전부 차단한다는 뜻은 아니다. `harness/` 변경이 섞이면 그 결과를 이 workflow로 발행하지 않는다. 별도 control-change가 필요하다.

D-07의 스킬 결함(Type S)이 확정됐다면 승인된 교정 이전에 원래 작업 코드를 먼저 고쳐 재시도하지 않는다. 하위 개선 Run 비용은 원래 목표에 귀속하며 상위 한도를 우회하지 않는다.

## 6. control-change workflow

판정·정책·통제·하네스 코드를 대상으로 dev-feature와 고정된 외부 인수 기준을 사용한다. 현재 실행 binary/config와 후보 branch를 분리한다. 후보 테스트가 현재 Run의 판정기를 교체할 수 없다.

기준을 바꾸는 제안은 변경 전후 기대 판정·회귀 사례·허용 비용을 명시한다. 평가기 변경은 새 평가기 자신의 PASS만으로 수락하지 않는다. 독립 기대값과 사람 검토를 사용한다. 발행과 배포/재시작은 다른 행동이며 운영 전환은 I11을 따른다.

## 7. 사례 선택·재생·채택

관련 실패 사례 + 영향받는 기존 회귀 사례를 먼저 선택한다. 모든 스킬 변경에 전체 골든셋 N회를 강제하지 않는다. 결정론 코드/설정은 회귀 테스트 중심, 모델 행동 변경은 변동성이 있으므로 사례별 반복 횟수와 허용 오차를 정한다.

비교 조건에는 입력, 모델 식별, workflow/정책/스킬 버전, 환경을 기록한다. 서로 다른 모델·환경은 동일 조건 결과로 합치지 않는다. 품질·회귀·비용·사용자 작업 감소를 함께 보고, 비용 증가가 필요한 품질 개선은 승인 범위에서 채택할 수 있다.

재생은 실제 배포·메시지 발송 등 외부 효과를 비활성화하거나 대체 환경을 쓴다. 재생 불가능한 사례는 unsupported로 남기고 실행하지 않는다. 민감한 원문·로그를 그대로 Case의 공유 자료로 옮기지 않는다.

## Go 구현 명세

P4의 `evolution.Service`는 source event/feedback ID→Finding 후보, 검토된 원인→Proposal/Case의 작은 응용 서비스로 구현한다. `(source_kind, source_id)` unique와 proposal 연결로 중복 triage를 막는다. 새로운 agent runtime을 만들지 않고 재생/교정 계획을 기존 SubmitRequest/child Run으로 접수한다.

P2의 execution input/Integration FK를 읽어 Case 입력을 구성한다. 관측 사실·원인 가설·확정 원인을 별도 필드로 두고 실패 enum을 곧바로 skill defect로 매핑하지 않는다. 후속 Git 조회는 한도 있는 페이지/기간 범위로 수행하고 조회 불가·삭제된 이력은 unknown이다.

ReplaySpec에는 case/version, 비교할 skill/policy/model, 기대값, 실행 한도, external-write 차단/대체 capability를 둔다. 이를 충족하는 테스트 환경이 없으면 자동 replay를 열지 않는다. 기대 판정과 실제 결과 비교는 순수 코드이며 새 평가기의 자기 PASS로 기대값을 바꾸지 않는다.

skill/control change의 변경 경로는 최종 diff manifest와 비교한다. skills 전용 Run이 harness/판정 코드를 수정하면 별도 control-change로 전환해야 하며 그 변경을 같은 게이트가 자동 발행하지 않는다. 발행 commit과 적용 plan revision을 나눠 저장하고 진행 중 Run의 계약을 일괄 변경하지 않는다.

## 8. 구현 Slice·인수

| Slice | 작업 | 완료 |
|---|---|---|
| I09-S1 | Finding/Proposal/Decision 기록 | 출처·다대다 관계·후보/확정 구분 |
| I09-S2 | Case 정제·관련 사례 선택 | 버전·외부 입력·민감정보·unsupported replay |
| I09-S3 | skill-evolution | skills-only 수락, 공식 개정 승인, 원래 Run 재개 |
| I09-S4 | control-change·독립 기준 | 자기 판정기 교체 차단, 기준 완화 provenance |
| I09-S5 | 반복 비교·발행/적용 | 비용 증가 개선 허용, 회귀·무제한 child loop 방지 |

완료: 스킬 하나의 실제 결함과 하네스/환경 결함 하나를 서로 다른 경로로 고치고, 발행 버전·원인·사례·적용 Run을 추적할 수 있다. 승인 없이 official 스킬 또는 활성 gate를 자동 변경하지 않는다.
