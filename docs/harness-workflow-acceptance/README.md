# 하네스 전체 워크플로우 인수 테스트

작성: 2026-12-10 · 코드 기준 `52f7ecf` · 기존 검증/문서 기준 `9d51119`

이 묶음은 함수별 테스트 목록이 아니라 **초기 개발 목적을 실제 사용자 여정으로 확인하는 TC**다. 준비 이후 내부 인수를 수행했다. 현재 결과는 [실행 보고](REPORT.md), [실패/교정 로그](EXECUTION_LOG.md), [결과 원장](RESULTS.md)에 있다. TC-02는 중단/사용자 결정 대기이며, 실제 provider/외부 서비스 인수까지 모두 통과한 것은 아니다. 사용량 관련 최신 결론은 [토큰 누락 원인 재측정](TC02_USAGE_ROOT_CAUSE.md)을 본다. provider 무출력과 제출 후 종료에 의한 수집 공백을 확인했으며 아직 제품 교정 전이다.

## 읽는 순서

1. 이 문서: 목적·범위·실행 순서·판정 기준.
2. [SCENARIOS.md](SCENARIOS.md): TC-01~10의 준비/행동/기대 결과/실패 분기/증거.
3. [EVIDENCE_MAP.md](EVIDENCE_MAP.md): 기존 Go 테스트와 연결, 실행 가능한 selector, 아직 없는 연결 검증.

이 문서는 [V2.4 기반](../HARNESS_V2_4_DESIGN.md)과 [I11 T01~T25](../harness-v2.4-implementation/11-validation-and-rollout.md)의 기존 사용자 여정이다. [R1–R6 보고서](../HARNESS_R1_R6_COMPLETION_REPORT.md)는 당시 지원 범위를 기록한다. 새 작업의 인수 기준은 [구현 계획](../HARNESS_FEEDBACK_IMPLEMENTATION.md)에서 확인한다.

## 1. 초기 목적 → 검증할 결과

| 목적 | 사용자가 확인해야 할 결과 | 담당 TC | 설계 추적 |
|---|---|---|---|
| O1 외부 요청을 정해진 흐름으로 실행 | 채팅·CLI·MCP·자동화가 같은 커널을 사용, 원문/첨부/프로젝트/요청자/외부 ID 보존, 끝까지 같은 Run | 01, 02, 09 | §1/4/6, T01/T18 |
| O2 작은 작업은 가볍게, 중요한 부분은 필요한 강도로 | 질문은 코드 A/B 없음, 코드에는 필요한 독립 평가, 계획/구현의 모델·effort를 따로 고정, 스킬 크기/호출 한도 준수 | 01, 02, 03, 10 | §5/12, T17/T21 |
| O3 중앙 스킬을 작업에 실제 적용 | 승인 snapshot/bundle이 실제 실행 입력에 도달, MCP 제출도 현재 Attempt로 결합, 미승인 checkout/평가기 우회 금지 | 02, 08, 10 | §3/4/9, T15/T21 |
| O4 작은 실행·증거·국소 확인 후 최종 판정 | Slice 진전 보존, 실패 영역만 교정, 최종 후보에 full/A-B 결합, 증거 누락/잘못된 PASS 차단 | 02, 03 | §7/8/10, T08~T11/T20 |
| O5 실패를 무한 반복하지 않고 결정/취소로 제어 | 질문 전 강제 commit 없음, 예산/횟수 보존, 같은 Run 재개, 불명 외부 효과 재발송 없음 | 04, 05, 06 | §7/8/11, T03~T06/T16/T17/T19 |
| O6 완료 결과와 작업 잔여물 모두 관리 | 검증·실제 병합·cleanup을 구분, 결과 보존 후 소유 worktree/branch/임시 자원 제거, 사용자 자원 보호 | 06, 07 | §10/16, T07/T23~T25 |
| O7 실패 원인에 맞춰 스킬과 하네스를 강화 | 원인 확정→관련 사례 비교→사람 승인→scope 적용→원래 Run 재개, 비용/원인/이력 유지 | 08 | §13, I09/R1~R3 |
| O8 모델 변경에도 실행 구조 유지 | 새로운 모델은 명시 계약 변경, 기존 Run을 몰래 바꾸지 않음, 관측 불가를 성공으로 꾸미지 않음 | 10 | §4/5/12, T21 |

## 2. 실행 환경과 준비물

| 환경 | 실제로 쓰는 것 | 대체하는 것/한계 |
|---|---|---|
| L: 로컬 결정론적 | 임시 SQLite·artifact 저장소·Git repo/worktree·Go daemon/CLI/MCP·OS 프로세스 | 모델은 승인된 fixture provider. 외부 서비스 결과는 adapter fixture. 모델 품질/실제 서버 권한을 증명하지 않음 |
| P: 실제 provider | L의 커널과 고정 대표 사례 + 선택한 실제 모델 CLI/provider | 모델/effort 관측 가능 여부를 먼저 확인. 미관측은 unknown. 임의 provider를 지원한다고 가정하지 않음 |
| R: 테스트 원격/채널 | 승인된 테스트 저장소의 보호 branch·PR·서버 검사, 테스트 채널 | 운영 프로젝트·사용자에게 발송하지 않음. 로컬 bare Git만으로 실제 GitHub 보호를 PASS 처리하지 않음 |

공통 준비는 한 번 한다. 임시 프로젝트의 stable 기준 OID `S0`, 독립 사용자 파일, 승인 skills/settings snapshot ID, lean/standard/deep의 실제 지원 profile, operator/worker 권한, runtime 경로를 기록한다. runtime·토큰·로그·DB는 레포 밖에 둔다. settings에 필요한 workflow/role이 없으면 사전 준비 부족으로 기록하고 다른 등급으로 조용히 대체하지 않는다.

P/R 실행 전 해당 환경·credential·대상·외부 쓰기/유료 호출 한도를 명시한다. 기존 코드 push 승인을 임의의 테스트 PR merge/채널 발송 승인으로 해석하지 않는다. 이번 문서 작성은 P/R 실행 승인이 아니다.

## 3. 여정 실행 원칙

- 하나의 TC 정상 여정은 같은 Run/DB/repo 상태를 단계 사이에 이어 쓴다. 각 step마다 새 DB/daemon을 만드는 고비용 E2E로 쪼개지 않는다.
- 실패 분기는 명시된 한 지점에서 한 번 주입한다. 서로 배타적인 terminal 분기만 독립 fixture를 쓰고 모든 실패 조합을 곱하지 않는다. 예: 성공 완료된 Run을 억지로 다시 취소 상태로 바꾸지 않는다.
- 변경 없는 기존 증거는 재사용한다. TC의 Go selector는 해당 경계의 근거이며 신규 연결 여정 전체 실행을 대신하지 않는다.
- 실제 정책상 필요한 검사 횟수는 실행 전 고정한 계획/복구 계약으로 정한다. Check 이름에 `full`이 있다는 이유만으로 매번 전체 검증했다고 판단하지 않고 대상·scope·발급 원인을 확인한다.
- 전체 테스트를 이 묶음 작성 때문에 재실행하지 않는다. 다음 실행은 먼저 관련 TC/부족한 연결만 선택한다. 독립 full이 필요하면 목적/환경/기존 근거 무효 사유부터 기록한다.
- [test-spec-driven](../../skills/test-spec-driven/SKILL.md), [eval-checkpoint-review](../../skills/eval-checkpoint-review/SKILL.md)를 적용한다. self/별도/교정 리뷰 합계 최대3회, 동일 원인/목표 교정 실패3회면 해당 경로 중단. 제품의 계획 revision 한도/원격 effect 한도와 개발 리뷰 횟수를 섞지 않는다.

권장 실행 순서는 **TC-01/02 → TC-03 → TC-04/05 → TC-06/07 → TC-08 → TC-09/10**이다. 한 여정이 막히면 상태·증거·원인을 보존하고 독립적인 TC만 계속한다. 유료 호출 전에 L에서 필요한 연결을 확인한다.

## 4. 공통 판정과 증거

판정은 TC/분기/환경마다 기록한다. `PASS`: 해당 기대/금지 효과를 모두 관측. `FAIL`: 요구와 다른 결과를 재현. `BLOCKED`: 환경/승인/미지원 기능 때문에 실행 불가. `NOT RUN`: 미실행. `N/A`: 승인 범위에 해당하지 않으며 사유 명시. 제품의 Replay INCONCLUSIVE는 시험 결과 PASS가 아니라 **TC가 요구한 unknown 처리의 관측**일 수 있다. 긍정 기능의 PASS와 분리한다.

최소 증거 묶음은 다음과 같다. 없거나 관측할 수 없는 값은 빈 성공 대신 unknown/누락으로 기록한다.

- 코드/바이너리·provider 버전, settings/skill snapshot·bundle/계약 hash, 입력/첨부 참조.
- Run ID, plan revision, Step/Attempt/batch/effect/decision ID와 핵심 전이 event sequence.
- 실제 후보/검사 대상/PR head/base/merge OID, 기계검사·독립 평가의 원문 artifact hash.
- 모델 역할별 발급/실행/정산 횟수·누적 호출/시간, 요청값과 관측값, 반복 한도와 실패 사유.
- 시작 전/후 Run 소유 자원 목록, 실제 path/ref/process 유무, 보존 archive의 복원 결과, 남긴 자원의 이유.

`err == nil`, worker의 PASS 진술, fixture가 미리 넣은 결과, 테스트 함수의 존재만으로 전체 여정을 PASS 처리하지 않는다. 원본 증거는 테스트 runtime에 보관하고 저장소에는 비밀 없는 요약/참조만 남긴다.

## 5. 실행 기록 템플릿

```text
TC/분기/환경: TC-__ / normal 또는 주입 지점 / L·P·R
코드·설정·스킬·provider 기준:
입력/기대 결과의 설계 근거:
사전 준비/Run·상위 Run ID:
기존 근거(코드/환경/동일 계약 여부):
실행 step: 시각 | 행동 | 현재 상태 | 핵심 증거 참조
실패/재시도: 원인 | 교정 목표 | 누적 n/3 | 다음 행동
검증한 금지 효과/실제 호출·비용/잔여 자원:
리뷰 누적 n/3:
결과: PASS | FAIL | BLOCKED | NOT RUN | N/A
미검증 구간/다음 필요한 입력 또는 구현:
```

## 6. 준비 이후 실행 현황

원래 준비 시점에는 TC 전체가 NOT RUN이었다. 이후 사용자 요청으로 E01~E20의 42개 기존 테스트와 필요한 추가 반례/연결을 실제 실행했다. TC08은 실제 collector 결과를 발행·활성화·원래 Run 새 revision 완료까지 연결했고, TC09는 질문/답변/검증/최종 발신을 같은 Run으로 확인했다.

TC02 신규 MCP 코드 여정은 제품 Run Done 이후 시험용 사용량 기대값이 맞지 않아 전체 PASS를 얻지 못했다. 이후 사용자의 별도 원인 측정 요청으로 공통 MCP 조회 경로3조건을1회 비교했다. [후속 결론](TC02_USAGE_ROOT_CAUSE.md)에 따라 provider 출력/종료·수집 계약 교정이 필요하며, TC02 기대값 변경이나 전체 여정 재실행은 하지 않았다. TC03은 첫 실패 뒤 순차 실행 PASS이나 첫 원인 미확정이다.

현재 범위와 P/R 미실행·미지원 분기는 [실행 보고](REPORT.md)를 따른다. 기존 코드 검증은 [이전 완료 보고서](../HARNESS_R1_R6_COMPLETION_REPORT.md), 이번 명령 결과는 [결과 원장](RESULTS.md)으로 구분한다.
