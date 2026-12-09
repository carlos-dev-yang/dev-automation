# 동기화된 스킬 적용·보강 작업 기록

2026-12-09 · 시작 코드 `2e29670` · `codex/scoped-review-test-skills`

## 범위와 판정 기준

사용자가 요청한 회고 보강을 현재 스킬로 적용한다. [상세 회고](HARNESS_IMPLEMENTATION_RETROSPECTIVE_2026_12_09.md)의 재현된 검증 도구 결함, 테스트 관측 오류, 현재 상태/후속 책임 혼선을 우선 교정한다. 과거 코드 전체 재감사·전체 테스트·테스트 일괄 삭제는 하지 않는다. R1~R6 제품 기능의 미완료를 문서 교정으로 완료 처리하지 않는다.

적용 스킬: [구현](../skills/impl-design-driven/SKILL.md) 3.0, [테스트](../skills/test-spec-driven/SKILL.md) 1.0, [리뷰](../skills/eval-checkpoint-review/SKILL.md) 1.0. draft의 이 작업 적용은 사용자 지시이며 전역 official 승격과 다르다.

| checkpoint | 요구 → 핵심 시나리오 | 허용 수정/검증 | 종료 후 |
|---|---|---|---|
| S1 검증 범위 선택 | 지정 parent/subtest만 실행; 없는 하위 선택은 성공 금지; 무관 테스트는 실행 금지 | `verify-go.sh`, 기존 scope fixture와 사용 안내; 해당 fixture만 실행 | S2 |
| S2 테스트 관측 | Replay 계획 전후 원장 조회 오류를 성공으로 해석하지 않고 계획만으로 실행/예산이 생기지 않음 | `replay_plan_test.go`; 기존 named 시나리오 1개 | S3 |
| S3 회고 보강 정산 | 완료/미완료, 스킬·제품 정책, 재시도·리뷰 한도 구분; 현재 문서 연결 | 현황/회고/진행 기록의 현재 안내와 이 로그; 변경 문서 링크/정합성 | 실제 후속 구현 인계 |

작은 커밋은 checkpoint와 별개다. 각 checkpoint 리뷰는 셀프/별도/교정 확인 합계 최대 3회. 동일 원인·목표의 **교정 후 실패** 3회면 해당 작업 중단, 커밋/컨텍스트로 초기화하지 않는다. 최초 Red는 교정 실패와 분리한다. full은 전체 구현 종료 전 실행하지 않는다. 로그의 실패 횟수는 실제 관측이며 한도 작동을 주장하려고 인위적인 제품 실패를 만들지 않는다.

## 이벤트 로그

| 순서 | 대상/이벤트 | 결과·근거·다음 행동 | 리뷰 / 교정 실패 |
|---|---|---|---|
| 01 | 착수 | 기존 untracked 회고 보존. 세 스킬과 현재 checkpoint/git 확인. 전체 재검증 없이 회고의 구체 결함으로 범위 고정 | 모두 0/3 · 0/3 |
| 02 | 조사 | 하위 테스트를 `go test -list`로 검사하는 결함, ReplayPlan의 3개 조회 오류 무시, C5/오버뷰의 오래된 상태 안내 확인 | 변경 없음 |
| 03 | 조사 소모 기록 | 묶음 읽기 출력이 잘리고 현황 파일명 한 번 오조회. 코드/검증 실패가 아니나 과다 탐색의 재발로 기록. 이후 필요한 구간만 조회 | 카운터 변경 없음 |
| 04 | S1 테스트 선작성 / Red | 기존 scope fixture에 실제 parent/subtest 선택과 sibling 미실행 계약 추가. `bash scripts/test-go-test-scope.sh`에서 `checkpoint selected no tests`, exit 2로 기존 결함 재현 | 0/3 · 0/3, 최초 Red 1 |
| 05 | S1 교정 / Green | `-list` 선검사를 제거하고 Go 실제 실행 요약으로 빈 선택 판정. 같은 fixture 1회 재실행 통과: parent, 지정 child, 없는 child/parent 거부, 실패 전파, sibling 미실행, staged 시나리오 미실행 | 0/3 · 0/3 |
| 06 | S1 셀프 리뷰 | 변경된 실행/빈 선택/pipefail과 직접 fixture만 검토. 임시 출력은 EXIT 정리, 실제 테스트 실패 전파, Go의 subtest 정규식 해석 재사용. 관련 없는 코드 검토 없음 | 1/3 · 0/3 |
| 07 | S1 작은 커밋 | `0520241`. staged 훅은 shell 문법/문서 범위를 검사하고 시나리오 재실행 없음. 별도 리뷰는 S2와 함께 요청하되 checkpoint별 카운터 유지 | 1/3 · 0/3 |
| 08 | S2 교정 착수 | 기존 ReplayPlan 시나리오의 before/after budget, attempts 조회 오류를 명시 처리. 테스트 기대값/제품 코드 변경 없음. 관측 코드 보강이므로 새 테스트나 인위적인 Red 생성 없음 | 0/3 · 0/3 |
| 09 | S2 범위 검증 / Green | 아래 exact selector 1회, integration 결과 1.483초. Replay 계획 불변과 복구 잔여 1회/현재·이전 revision 소진/미시작 발급 이력 한도 확인 | 0/3 · 0/3 |
| 10 | S2 셀프 리뷰 | 관측 오류를 비교 전에 종료하며 기존 예산/Attempt 불변 기대값 유지. recovery 테스트는 기존 영속 카운터 근거 확인용이며 생산 코드/인수 기준 변경 없음 | 1/3 · 0/3 |
| 11 | S1·S2 별도 리뷰 요청 | 기존 승인된 읽기 전용 리뷰 채팅에 정확한 두 diff만 전달. 테스트/빌드·수정·과거 전체 감사·서브에이전트 금지 명시. 두 checkpoint 각각 2차 리뷰, 결과 대기 | 각각 2/3 진행 · 0/3 |
| 12 | S3 스킬 연결 대조 | 구현/가드레일/교정/인수·구조 리뷰 스킬의 관련 규칙만 확인. 이전 `2e29670`에서 공통 3/3·범위 리뷰 연결됨. 재편집·승격·전체 validator 반복 불필요 | 0/3 · 0/3 |

S2 실행 명령(해당 package 전체 실행이 아님):

```bash
bash scripts/verify-go.sh checkpoint ./internal/integration '^TestEvolutionReplayPlanFreezesSelectedCaseExpectationsWithoutExecution$|^TestRecoveryClaimsCountIssuedWorkAcrossRevisionsAndRestarts$/^(one_remaining|same_revision|previous_revision|not_started)$'
```

## 한도 검증의 추가 범위

사용자의 별도 확인 요청인 런타임 실패 상한은 S2에서 기존 `TestRecoveryClaimsCountIssuedWorkAcrossRevisionsAndRestarts`의 `one_remaining`, `same_revision`, `previous_revision`, `not_started`만 선택한다. 기존 테스트는 실제 SQLite에 복구 이력을 심고 Service를 재구성해 Claim/대기 전이를 확인한다. 실제 AI를 반복 실패시키는 E2E가 아니며, Blueprint의 복구 발급 한도(해당 fixture는 2)와 개발 리뷰/실패 3/3 정책은 별개다. 새로운 전면 테스트를 추가하지 않는다.

## 현재 판정

작업 진행 중. 실제 실행 결과·리뷰 횟수·남은 제품 기능을 종료 때 정산한다. 이 로그는 스킬 준수 증거이며 하네스 런타임에 리뷰 3회 정책이 자동 강제됐다는 증거는 아니다.
