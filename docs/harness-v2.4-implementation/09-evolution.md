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
4. 기계 검증 `bash scripts/validate-skills.sh`와 관련 사례 비교.
5. 인수·발행 승인 후 새 version/commit 기록.
6. 발행 후 I04 ActivateTrustSource로 적용 scope의 활성 참조를 승인 갱신한다. 그 뒤 접수되는 Run부터 적용하며, 대기 중 원래 Run은 명시적 plan revision과 영향 검증 후 재개한다. 발행만으로 모든 프로젝트의 활성 참조를 변경하지 않는다.

여기서 ‘범위 제한’은 첫 로컬 버전의 사후 수락 경계다. 실제 도구 쓰기를 전부 차단한다는 뜻은 아니다. `harness/` 변경이 섞이면 그 결과를 이 workflow로 발행하지 않는다. 별도 control-change가 필요하다.

D-07의 스킬 결함(Type S)이 확정됐다면 승인된 교정 이전에 원래 작업 코드를 먼저 고쳐 재시도하지 않는다. 하위 개선 Run 비용은 원래 목표에 귀속하며 상위 한도를 우회하지 않는다. I02의 명시 `budget_parent`와 아래 승인된 개선 접수 경로를 사용한다. 원래 Run의 다음 변경 발급은 아래 skill_review 경계에서 대기한다. 승인된 발행·새 plan revision을 받아들이는 경로는 아래 R2/R3의 명시 발행·적용·재개 계약을 따른다.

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

## 첫 구현: 제보 기반 검토 원장

`evolution.Service`는 기존 StateStore/StateTx와 evidence port만 사용한다. 새 executor·dispatcher·활성화 경로는 없다. 첫 source adapter는 저장된 `feedback`이며, 자동 event 승격·후속 Git 이력 수집은 후속이다. Case/Replay/발행은 아래 단계의 별도 원장과 승인 경로를 따른다. gate Report 안의 일회성 `domain.Finding`과 구분해 영속 조사 기록은 `domain.EvolutionFinding`으로 명명한다.

030 migration의 `findings`는 `(source_kind, source_id)` unique와 source FK, `finding_reviews`는 command ID 및 결과 version unique를 가진다. `proposals`/`proposal_findings`는 다대다와 각 Finding의 검토 당시 version을 보존한다. Case/Replay/Publication 원장은 해당 기능 도입 migration에서 별도로 추가한다. 원본 feedback을 바꾸어 원인을 꾸미지 않으며, Finding 생성과 inbox의 `triaged` 표시는 같은 tx다. source snapshot은 제보 당시 분류·본문·claimed evidence와 Run/Attempt/input 참조를 보존한다. `triaged`는 조사 대상으로 연결됐다는 뜻이며 결함 확정이 아니다.

관리자 CLI·HTTP는 project owner이면서 등록 operator인 principal에게 다음 명령을 제공한다. worker token은 사용할 수 없다. 공통 `AdminRequest`의 `evolution` payload를 사용하고 다른 command payload를 섞지 않는다.

| 명령 | evolution 필드 | 효과 |
|---|---|---|
| `triage-feedback` | `id` = feedback ID | 없으면 candidate Finding 생성, 있으면 기존 Finding 반환 |
| `review-finding` | `id` = Finding ID, `review` | 기대 version·command ID·사유·가설·증거·심각도·영향 범위로 검토 이력 저장 |
| `read-finding` | `id` | 최신 원인 판단·원문 출처 조회 |
| `finding-history` | `id`, 선택 `after_version` | 과거 검토를 결과 version 순서로 최대 5개 반환; `next_version`으로 다음 조회 |
| `propose-improvement` | `project_id`, `proposal` | Finding ID/version 목록·kind(skill/control)·paths·가설·예상 이득·제안 MaxCalls·사유의 immutable 제안 생성 |
| `read-proposal` | `id` = Proposal ID | 제안과 출처 version 조회 |

검토 disposition은 `hypothesis`, `confirmed`, `dismissed`다. source의 category를 confirmed cause로 복사하지 않는다. 원인 후보는 skill/model/process/harness/environment/requirements와 각각의 이유를 갖고, confirmed에서는 그중 하나를 명시적으로 선택한다. 이후 새로운 근거로 판단을 바꾸려면 최신 version을 대상으로 새 command를 제출한다. 이전 판단과 증거 참조는 지우지 않는다. 같은 command ID/동일 payload는 원래 receipt를 반환하고 최신 판단을 되돌리지 않으며, 변경 payload·stale version은 거부한다. Finding 갱신과 검토 receipt/event는 같은 tx로 저장한다.

confirmed 검토에는 실제 evidence 저장소에서 hash/size를 검증할 수 있는 ArtifactRef가 필요하다. 파일 I/O는 tx 밖에서 수행하고 저장 tx에서 권한·Finding version을 다시 확인한다. 이는 증거 존재/무결성 검사이며 인과관계의 자동 증명이 아니다. 원인 판단은 인증된 owner/operator의 명시 검토 기록이다. 과거 receipt 조회는 당시 판단을 보여줄 뿐, 파일 유실 뒤 현재 발행 게이트가 유효하다고 보증하지 않는다. 후속 발행은 해당 증거와 관련 사례를 다시 검사해야 한다.

제안은 항상 `proposed`이며 실행·발행·활성화 승인과 다르다. Finding 하나를 여러 제안에 연결할 수 있지만 같은 제안의 중복 ID나 다른 프로젝트 Finding은 거부한다. 현재 version을 묶어 저장하고 이후 Finding 교정이 기존 제안의 근거를 몰래 바꾸지 않게 한다. 승인 단계는 이 버전의 유효성을 다시 확인해야 한다. `MaxCalls`는 제안 비용 상한으로, 실행 예산을 충전하지 않는다. skill 제안은 정규화된 `skills/` 경로만 받으며, 이것만으로 실제 worker 쓰기를 차단했다고 주장하지 않는다. 최종 diff 수락·공식 스킬 개정 승인·상위 비용 귀속은 후속 실행 단계의 필수 조건이다.

## 정제 사례 등록과 관련 사례 조회

031 migration의 `cases`는 project/command ID의 멱등 영수증, source Finding ID/version, 정제 입력 artifact, 고정 기대 판정과 환경·출처 참조를 보존한다. case 생성은 원래 Run/Attempt/예산/활성 스킬을 변경하지 않는다. 같은 command의 기대값·입력을 바꿔 재전송하면 conflict이며, 새 사례가 필요하면 새 command를 사용한다. 파일 저장은 tx 밖, 현재 권한/Finding version 재확인과 artifact 메타데이터·Case/event 연결은 같은 tx다. tx 실패는 성공 receipt를 남기지 않으며 이미 확정한 content-addressed artifact를 임의 삭제하지 않는다.

추가 관리자 명령:

| 명령 | evolution 필드 | 계약 |
|---|---|---|
| `create-case` | `project_id`, `case` | command ID, Finding ID/version, 선택 Attempt ID, name, 정제 input, redaction_note, expected 목록, environment, external_mode, fixtures를 받음 |
| `read-case` | `id` | 정제 입력/대체물 ref·기대값·원래 실행의 출처 조회 |
| `related-cases` | `id` = Proposal ID, 선택 `after_id` | Proposal과 같은 Finding **version**의 Case를 ID 순서로 최대 3개 반환, next_id/has_more로 계속 조회 |
| `prepare-replay` | `id` = Case ID | 현재 executor 미조립이므로 명시 unsupported. 실행권·예산·외부 행동을 발급하지 않음 |

`case.expected`는 `{id, verdict, description}` 목록이다. `external_mode`는 `none` 또는 `substituted`이며 후자는 `{name, content}` 대체물 목록이 필요하다. 이는 소유자가 요구한 재생 조건의 선언이고, 파일 저장만으로 외부 API 차단이 구현되었다는 뜻이 아니다. input/대체물은 명시 제공된 정제 내용만 별도 artifact로 저장한다. 원문 요청·로그·credential을 자동 복사하지 않는다. redaction_note는 사람의 정제 근거이며 자동 비밀정보 탐지/완전 익명화 보장이 아니다.

source에는 Run/repository/revision/workflow, **plan snapshot과 개별 실행 contract를 별도로**, trust refs·선택 Attempt의 execution input/manifest·요청 및 확인 가능한 모델/effort/session·템플릿/bundle/schema/adapter·비용을 보존한다. 제보가 이미 특정 worker Attempt에 연결됐다면 다른 Attempt를 선택할 수 없고, owner 제보에서 선택하는 Attempt도 같은 Run/revision이어야 한다. 저장된 input은 기존 ContextAssembler의 LoadStored로 실제 내용/참조를 복원한 뒤 DB 실행 binding과 대조한다. 현재 Run의 최신 계획으로 과거 실행을 대체하지 않는다.

조회 source의 고정 OID 또는 Run worktree의 최초 base OID를 `base_kind`와 함께 기록한다. **Run 최초 base는 모든 Attempt 진입 시 파일 상태와 같지 않다.** 실제 재생에는 accepted progress·복구 입력과 보존 object를 추가로 해석해야 한다. 완료 후 worktree/branch를 제거해도 영속 resource identity와 실행 artifact로 출처를 복원한다. 실제 daemon의 로컬 FF/정리 완료 뒤 이 경로를 인수했다.

source Run/plan/input/base가 없거나 증거를 복원할 수 없는 사례도 정제 입력과 기대값을 잃지 않도록 등록할 수 있으며 `source.missing`에 부족한 항목을 남긴다. 기록한 source가 완전하다는 사실과 현재 환경이 재생 가능한지는 별개다. `prepare-replay`는 아래 첫 지원 범위의 Case/등록 환경을 확인하며 실행 승인은 아니다. 지원 밖 사례는 unsupported다. 실행은 명시 `start-replay`와 상위 비용 승인으로만 접수한다.

관련 사례 조회는 가벼운 catalog 탐색으로, 전체 골든셋 실행이나 고정된 발행 인수 집합이 아니다. 같은 Finding/version만 자동 관련으로 선택한다. 소유자가 아래 비교 계획에서 추가 영향 회귀 사례를 명시 선택할 수 있다. Proposal이 과거 Finding version을 참조하는 경우 catalog는 그 과거 사례를 표시할 수 있지만, 원인 교정 후에도 그 제안이 여전히 유효하다고 승인하지 않는다.

## 고정 비교 계획과 순수 비교 코드

`admin create-replay-plan`은 `evolution.project_id`와 `evolution.replay_plan`을 받는다. command ID·proposal ID·선택 Case ID/선택 사유·사례별 iterations/minimum_matches/max_regressions·baseline/candidate 조건·max_calls/max_elapsed_millis·선택 금액 한도와 통화·사유를 명시한다. `admin read-replay-plan`은 `evolution.id`로 조회한다. project owner/operator만 생성·조회하며 worker는 사용할 수 없다. 기존 Case 명령과 payload를 섞지 않는다.

032 migration의 `replay_plans`와 `replay_plan_cases`는 immutable 계획 receipt와 Case FK를 저장한다. 기대값을 새 명령으로 받지 않고 저장된 Case의 ID/command hash/expected를 읽어 Spec에 고정한다. 같은 프로젝트에서 최소 하나는 Proposal의 Finding/version과 관련된 Case여야 하며, 그 밖의 회귀 사례는 이유를 붙여 명시 선택할 수 있다. 전체 Case catalog를 자동 실행하지 않는다. 생성 시 Proposal의 Finding version이 현재와 일치해야 한다. 입력/외부 대체물 파일을 실제 검증하고 tx에서 권한·version을 재확인한다. 새 계획의 호출 상한은 제안 상한을 넘을 수 없지만 **계획 저장이나 제안 상한은 실행 예산 승인이 아니다.**

동일 command 재전송은 원래 receipt이며 조건/반복 수 변경은 conflict다. 이후 원인 변경이나 artifact 유실이 과거 receipt를 지우지는 않는다. 실제 실행/발행은 당시 권한·근거·입력을 다시 검사해야 한다. 계획 생성 실패는 Case 연결까지 rollback되고 새 Run/Attempt·예산·dispatcher wake를 만들지 않는다.

Go의 `domain.CompareReplay`는 I/O 없는 비교 함수다. `ReplaySpec`은 최대 16개 사례, 사례/arm당 1~20회, 총 호출 최대 1000회와 양수 시간 한도를 요구한다. 이는 API 폭주/무한 반복 방지를 위한 구현 상한이며 최소 검증량이 아니다. 한 사례·각 arm 1회도 가능하다. 모델 변경 실험의 실제 반복 수는 해당 계획에서 정한다. `minimum_matches`는 candidate의 전체 기대값 일치 최소 횟수, `max_regressions`는 사례별 baseline 일치 횟수보다 감소할 수 있는 최대 횟수다. 개선 사례의 성적으로 다른 회귀 사례의 손상을 상쇄하지 않는다. 이 수치는 통계적 유의성을 자동 보장하지 않는다.

각 arm은 모델/effort/fresh session, adapter/version, workflow/version, policy/skill/template version, 환경 식별을 고정한다. arm 간 의도한 변경은 계획에 그대로 드러난다. 각 실행에서 실제 확인한 조건이 해당 arm과 같아야 하며, 다른 모델/환경이나 실효 설정 미관측을 같은 조건의 반복으로 합치지 않는다. 기대값은 확정 가능한 PASS/FAIL이며 부정 사례의 기대 FAIL도 그대로 비교한다. 관측 ERROR/INCONCLUSIVE는 불일치 횟수로 세지 않고 비교 상태로 전파해 허용 오차에 흡수되지 않게 한다. Case 원장에 판정 불능 기대값을 기록할 수는 있지만 그 상태로 ReplaySpec을 만들 수 없다. 오류 코드 같은 시험 대상 출력과 평가 자체의 완료 상태를 혼동하지 않는다. 새 평가기의 자기 PASS를 전체 기대 PASS로 해석하지 않는다.

관측은 Case/arm/iteration과 고유 execution ID로 한 번만 계산한다. 누락 반복·누락 coverage·실효 조건 미관측·증거 유실은 INCONCLUSIVE, 중복/미선택 실행·예상 밖 criterion은 ERROR다. 증거 검증 결과는 실제 hash/size 확인을 수행한 수집자가 전달해야 한다. **현재 순수 함수 자체는 execution ID·모델 진술·결과 내용의 진위를 증명하지 않는다.** 공개 worker 제출에서 임의 observation/verified boolean을 받아 통과시키는 API는 없다. 기존 실행 입력·결과·예산 기록에 결합하는 trusted collector는 아래 R1의 지원 범위에서 제공한다.

품질 `quality`와 비용 `budget_status`(within/exceeded/unknown)를 분리한다. 모든 반복의 호출·모델 실행시간 합을 계산하며 정수 overflow로 한도를 우회하지 않는다. 미관측 금액은 0이 아니고 서로 다른 통화를 합산하지 않는다. 금액 한도를 명시했는데 비용을 모르면 unknown이다. 금액 한도가 없으면 유한 호출/시간 기준을 적용하고 금액 미관측은 그대로 표시한다. 허용된 비용 증가로 품질이 좋아지는 결과를 자동 기각하지 않으며, 비교 PASS만으로 발행하지 않는다.

이 단위는 비교 계획/계산이다. 실제 실행은 아래 R1의 `start-replay`에서 별도 승인한다. `prepare-replay`만으로 실행을 발급하지 않는다. 기존 CLI의 sandbox 요청만으로 모든 provider의 도구·MCP·외부 효과가 차단됐다고 간주하지 않는다. 후속 연결은 검증된 외부 효과 대체 capability, 기존 커널과 I02 상위 예산을 통한 실행·취소/정리와 수집자를 제공해야 한다. 일반 개발 workflow에 새 격리 의무를 추가하지 않는다.

## 승인된 개선 후보 Run 접수

공통 `submit`의 `improvement: {proposal_id, reason}`는 후보 작업의 명시 승인이다. 같은 요청에 `budget_parent`와 정확한 파일명 목록을 가진 `routing`을 제공한다. 공개 요청은 제안 본문·확정 원인·승인 snapshot을 직접 주입할 수 없다. 인증된 operator이면서 대상 프로젝트와 제안 출처 프로젝트의 owner여야 한다. 중앙 스킬 저장소와 원래 개발 프로젝트가 달라도 같은 owner이면 지원한다.

접수 tx에서 저장된 Proposal과 연결된 Finding의 현재 version을 확인한다. 이번 개정 경로는 모든 Finding이 `confirmed`여야 하며 skill 제안은 원인이 `skill`로 확정된 경우에만 지원한다. 아직 가설인 제안의 조사 자체를 금지하지는 않지만 이 보호 경로 개정 권한으로 사용하지 않는다. 최소 하나의 Finding source Run이 `budget_parent.run_id` 자체이거나 그 root의 직접 child여야 한다. 교정 child에서 다시 발견된 결함도 원래 root 아래의 새 sibling으로 접수해 같은 총량을 쓴다. 새로운 예산 tree를 만들지 않으며 unrelated Run의 예산을 빌리는 요청은 거부한다. 원인 원장의 검토 여부를 확인하는 단계이며 증거 파일의 현재 완전성이나 인과관계를 자동 증명하는 단계는 아니다.

Proposal의 경로는 허용 범위 prefix이고 `routing.assessment.paths`는 실제 변경할 정확한 파일명이다. `skills/example` 승인이 `skills/example-other`로 확장되지 않는다. skill은 `skills/` 내부만, control은 명시 범위의 하네스/정책 후보 작업이다. runtime-owned protected path는 개선 승인으로 해제되지 않는다. 권한 JSON은 접수 데이터와 별도인 `runs.improvement_json`에 고정하며 `improvement_proposal_id` FK와 대조한다(034 migration). 부모 승인 version/event·개선 승인 event·자식 intake를 같은 tx로 저장한다. 실패하면 모두 rollback한다. 동일 접수의 재전송은 당시 Run을 반환하고 근거의 이후 변경이 과거 receipt를 다시 승인하거나 수정하지 않는다. 새 접수에는 최신 근거가 필요하다.

실행 엔진은 추가하지 않는다. 작은 skill 후보는 `quick-code`, 여러 Slice가 필요한 skill 후보와 control 후보는 `dev-feature`를 사용한다. 이는 개선 유형과 실행 규모를 분리하는 구현 결정이다. 규범 스킬을 비규범 `quick-document`로 낮추지 않는다. compiler와 저장 계획 복원 모두 승인된 assessment·Proposal snapshot·실효 예산을 대조하며, 실제 worker/평가 입력에도 같은 Proposal을 전달한다. dev-feature의 계획·복구 revision은 기존 고정 계약과 비용 원장을 재사용한다.

skill 후보의 변경 역할은 `ops-skill-evolution`을 필수 bundle에 포함해야 한다. 현재 공식 스킬 metadata는 `roles: [director]`이므로 개정 역할도 `director`로 설정한다. 일반 writer 이름으로 스킬의 role 필터를 우회하지 않는다. 독립 평가자는 평가에 맞는 별도 스킬을 받는다. quick의 최종 Step 또는 dev-feature의 final Step에는 required `skill-validation` check가 필요하다. 등록 command `skills.validate`와 args `["validate-skills", "--skills-root", "skills"]`를 승인 settings에 기록하고 승인된 Go `rd-harness` 바이너리을 호스트 check command에 등록한다. command 이름 자체가 validator의 진위를 보증하는 것은 아니며 호스트 등록은 기존 신뢰 경계다. 누락·optional·다른 인자는 지원하지 않는다. CheckRunner의 실제 결과와 후보 OID가 기존 검증 주기에 연결되며 실행하지 않은 검사를 PASS로 대체하지 않는다. 저장소 스크립트는 같은 Go 명령의 개발용 래퍼다. 호스트 CheckCommand는 후보가 수정할 수 없는 절대 경로의 빌드된 바이너리를 사용한다. 기계 검증은 행동 Replay나 발행 승인을 대신하지 않는다.

호출 한도는 승인 settings와 Proposal.MaxCalls 중 작은 값이며 최종 게이트 reserve를 없애서 맞추지 않는다. SetPlan과 추가 grant도 해당 제안 상한을 넘을 수 없다. 원래 목표의 공통 비용 상한이 추가로 적용된다. 제안 상한은 이 후보 Run의 한도이며 여러 후보·재생의 총량은 상위 Run 원장이 제한한다. 더 큰 개정 계약은 새 제안과 명시 승인으로 만든다.

이 Run의 `validated`는 후보 검증이며 발행 완료가 아니다. 일반 `integrate_local`은 모든 개선 Run에서 unsupported로 막아 official 개정의 PR·사람 검토 또는 control publication을 우회하지 못하게 한다. 명시 `sync`는 기존 `codex/<run_id>` 작업 branch만 전송하며 stable 반영/발행/활성화로 취급하지 않는다. 미병합 worktree/branch는 기존 후처리의 보존 규칙을 따른다. 관련 Case 재생 수집·publication·발행 후 활성화·D-07 새 revision 재개는 아래 R1–R3의 별도 승인 경로다. 첫 지원은 read-only inquiry 재생과 skills/settings 발행이며 범용 코드 재생·바이너리 배포까지 P4 전체 완료로 표시하지 않는다.

## 확정 스킬 결함의 실행 대기

Finding을 `confirmed/skill`로 바꾸는 검토는 원래 Run이 실행을 회수한 경계에서 적용한다. 원래 Run이 terminal이면 과거 원인 검토를 허용한다. 아직 실행 중이면 모든 Attempt가 종료/회수되고 불명·진행 중 관리 effect가 없어야 한다. 할당됐지만 아직 시작하지 않은 Attempt도 실행권이므로 이 조건에 포함한다. 해당 조건과 Finding 검토를 같은 tx에서 확인한다. 비종료 Run의 skill 확정은 같은 tx에서 Run version을 증가시켜 이전 승인도 무효화한다. 실행 상태나 계획을 임의 변경하지 않는다. 진행 중 가설 기록은 허용하며 원인 확정만 conflict로 남긴다. 이미 진행 중인 작업을 소급해 미실행으로 기록하거나 임의로 강제 종료하지 않는다.

공통 mutable Claim은 입력 준비와 실제 발급 tx 모두에서 현재 `confirmed/skill` Finding과 **마지막 명시 재개 이후 확정 skill 검토 이력**을 확인한다. 후자는 immutable FindingReview와 기존 evolution.finding_reviewed/skill_review.resumed event sequence로 판정하며 원인 재판정으로 사라지지 않는다. 원인 확정이 먼저면 새 실행권·예약·start effect를 만들지 않는다. 발급이 먼저면 위 원인 확정 경계가 거부한다. coordinator는 기존 `skill_review` 대기 상태와 allocation event를 사용하며 반복 polling으로 비용을 쓰지 않는다. read-only 조회/평가·이미 발생한 실행의 회수·별도 승인된 교정 child는 막지 않는다. 교정에 필요한 모델 호출은 여전히 상위 예산을 쓴다.

035는 Finding JSON의 현재 원인 index, 036은 기존 검토/재개 event 조회 index다. 별도 hold 상태 테이블은 만들지 않고 기존 검토 이력도 같은 기준으로 확인한다. 두 번째 mutable 원인 상태나 실행 큐를 만들지 않는다. 현재의 모든 확정 skill Finding 중 하나라도 남아 있으면 대기한다. status의 `skill_review`는 현재 원인 레코드 하나를 보여주고 나머지는 기존 Finding 조회로 확인한다.

원인 재검토로 skill 확정이 해제돼도 자동 재개하지 않는다. dispatcher가 skill_review 상태를 저장하기 전에 원인을 교정한 경우도 동일하다. immutable 검토 이력과 재개 event는 실행 제어의 근거이므로 후처리로 삭제하지 않는다. owner는 최신 Run version으로 `run resume_skill_review`를 명시한다. 모든 확정 skill 원인이 사라졌는지, 회수 완료·현재 revision의 다음 mutable ready Step·보존 workspace를 같은 tx에서 확인하고 기존 Run/계획/예산을 유지한 채 재개한다. worker/타 owner·오래된 version은 거부하며, 원인이 남아 있으면 `skill_review_required`(HTTP 409)다. budget grant, 후보 PASS 또는 활성 source 변경만으로 이 대기를 해제하지 않는다.

이 재개는 **원인 판단 교정**을 처리한다. 원인이 실제 skill 결함인 경우에는 이를 지워 우회하지 말고 후속 Publication/검증된 새 revision 수락 경로를 사용해야 한다. 발행 수락은 아래 R3의 `resume-publication`을 사용하며 일반 `resume_skill_review`로 실제 결함 원인을 지워 우회하지 않는다. 교정 완료를 자동 추정하거나 새 스킬을 진행 중 Run에 몰래 주입하지 않는다.

## 8. 구현 Slice·인수

| Slice | 작업 | 완료 |
|---|---|---|
| I09-S1 | Finding/Proposal/Decision 기록 | 출처·다대다 관계·후보/확정 구분 |
| I09-S2 | Case 정제·관련 사례 선택 | 버전·외부 입력·민감정보·unsupported replay |
| I09-S3 | skill-evolution | skills-only 수락, 공식 개정 승인, 원래 Run 재개 |
| I09-S4 | control-change·독립 기준 | 자기 판정기 교체 차단, 기준 완화 provenance |
| I09-S5 | 반복 비교·발행/적용 | 비용 증가 개선 허용, 회귀·무제한 child loop 방지 |

완료: 스킬 하나의 실제 결함과 하네스/환경 결함 하나를 서로 다른 경로로 고치고, 발행 버전·원인·사례·적용 Run을 추적할 수 있다. 승인 없이 official 스킬 또는 활성 gate를 자동 변경하지 않는다.


## R1: 기존 Run을 사용하는 첫 재생 실행

`CaseCommand.assertions`에 `{id, kind: "output-equals", value}`를 선택적으로 고정한다. 값은 worker에 주지 않는 독립 기대 출력이다. 기존 expected verdict와 함께 Case hash에 포함한다. assertion 없는 자연어 사례는 계속 보존하지만 자동 PASS로 해석하지 않는다. 첫 지원은 read-only inquiry와 byte 단위 answer 비교다. 변경 workspace 재현·임의 명령/외부 쓰기·substituted 환경은 아직 이 재생 경로에서 지원하지 않는다.

운영자는 runtime config `replay_environments`에 `{id, project_id, adapter: "local", adapter_version, external_mode: "none"}`를 등록한다. 이는 호스트가 별도로 마련한 외부 효과 없는 provider/fixture 환경의 신뢰 계약이다. 일반 모델 실행기에 OS/network sandbox를 자동 부여하지 않는다. 환경 등록만으로 임의 provider가 안전해지는 것은 아니며 실행 프로젝트/adapter version을 접수와 발급 때 대조한다.

`admin start-replay`의 `evolution.replay_start`는 command_id, plan_id, parent(run_id/expected_version/reason), grade, baseline_sources, candidate_sources, reason을 받는다. 각 source는 기존 TrustSourceRef 형식이며 실제 snapshot 검증과 owner/operator 승인을 거친다. 비교 조건의 policy_version/skill_version은 해당 snapshot ID, template_version은 실제 assembler ID(`context-v5`)다. 한 tx에서 immutable 실행 receipt와 case×arm×iteration의 일반 child Run을 만든다. 원래 Run의 예산·취소·dispatcher·정리 경로를 재사용하며 별도 큐는 없다. 같은 명령은 같은 receipt, 변경한 명령은 conflict다. 공개 일반 Submit은 내부 replay binding을 거부한다.

호출·모델 실행 시간은 슬롯 수로 분할한 고정 상한이다. 컴파일된 inquiry 계획에 하향 적용하고 SetPlan/Claim에서 다시 제한한다. replay child의 임의 예산 증액은 허용하지 않는다. 원래 목표의 한도도 동시에 적용한다. 금액/실효 조건 unknown은 비교에 그대로 남기며 강제 금액 제한을 지원한다고 주장하지 않는다. `admin cancel-replay`는 기존 child Run 취소·회수·후처리를 호출한다.

`admin read-replay-execution`, `admin collect-replay`는 `evolution.id`를 받는다. collector는 terminal child Run의 실제 Attempt, 저장된 입력/contract, 실행기 transcript, answer artifact를 결합한다. worker가 주장한 PASS를 관측 결과로 받지 않는다. 서로 다른 source commit은 비교 불능이다. 증거 유실/저장 실패는 수집 성공이 아니며 같은 완료 수집은 immutable receipt다. 발행 때는 이력 receipt뿐 아니라 증거의 현재 유효성도 확인해야 한다.

기본 localexec의 미관측 모델/effort는 unknown이다. 호스트가 검토한 provider wrapper만 `provider.observed_conditions_v1: true`를 켤 수 있다. 그 wrapper가 실제 provider 응답에서 관측한 top-level JSONL 이벤트 `{"type":"rd.execution.observed","schema_version":"v1","model":"실제 모델","effort":"실제 effort"}`를 한 번 출력해야 한다. 요청 플래그를 복사하거나 worker report에 필드를 넣는 것은 이 계약이 아니다. 이벤트 누락·중복·잘린 실행·중첩 agent 메시지는 unknown으로 남고 비교를 통과시키지 않는다. 표준 Codex 출력의 보장으로 간주하지 않는다.

로컬 인수는 실제 SQLite·compiler·증거 저장과 simulated executor의 연결 시나리오다. 실제 유료 모델/네트워크 격리 환경 인수는 별도이며 이를 수행했다고 표시하지 않는다.

### R2 발행 승인 기록

`publish-improvement`는 operator이면서 개선 Run owner인 사람이 정확한 Run/version·후보 OID·version·scope·snapshot·비교 실행 ID·사람 검토 참조를 지정한다. 후보의 독립 검증과 현재 비교 증거를 다시 확인하고, Git adapter가 해당 커밋에서 읽은 파일을 snapshot과 대조한다. working tree나 caller의 PASS는 발행 근거가 아니다. `read-publication`은 immutable receipt를 조회한다. 동일 command의 의미 변경은 conflict다.

Publication의 approval_ref는 사람 검토 출처이며 PR 병합 증명이 아니다. 공식 스킬의 별도 PR/사람 검토 규칙은 유지한다. 발행 기록만으로 원격 병합·배포·활성화·Finding 해소가 일어나지 않는다. 이전 활성 참조를 rollback 대상으로 보존한다. skills snapshot은 커밋의 전체 skills 디렉터리와 일치해야 하며, settings는 지정된 단일 JSON 파일과 일치해야 한다. 제어 바이너리 배포는 별도 운영 전환이다.

### R3 적용과 원래 작업 재개

`activate-publication`은 발행 ID·command ID·예상 활성 generation·이유를 받으며 발행된 scope/snapshot만 CAS 활성화한다. 같은 command는 immutable receipt다. 발행 시의 rollback 참조는 보존되며 자동 rollback/전역 전파는 없다.

`resume-publication`은 원래 Run/version·발행 ID·현재 활성 generation·영향 검토 이유에 대한 명시 승인이다. quiescent `skill_review` 대기, 관련 확정 Finding, 실제 프로젝트에 적용된 동일 snapshot을 확인한다. Finding은 원인/검토 이력을 지우지 않고 resolved로 바꾼다. 다른 미해결 skill Finding이 있으면 전체 transaction이 거부된다.

원래 Run ID·누적 예산·이전 계획/Attempt/증거를 유지하고 compiler가 새 source로 만든 plan revision을 활성화한다. 과거 PASS를 새 계약의 PASS로 복사하지 않으며 재개 계획은 다시 검사한다. dev-feature는 실행 계획을 그대로 승인하지 않고 planning부터 새 영향 검토를 수행한다. 새 계획이 기존 총 한도를 확대할 수 없고 필요 증액은 기존 별도 승인 경로다. 활성화와 재개 receipt가 분리되어 활성화 뒤 재개 실패도 명시적으로 복구할 수 있다.
