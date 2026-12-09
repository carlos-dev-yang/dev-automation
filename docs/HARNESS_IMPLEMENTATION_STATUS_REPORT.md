# V2.4 하네스 구현 현황 보고서

2026-12-09 갱신 · 제품 기능 기준 `4c921f1` · 스킬/검증 보강 기준 `31946a8` · 브랜치 `codex/scoped-review-test-skills`

이번 교정의 실행·리뷰·실패 카운터는 [작업 로그](HARNESS_SKILL_APPLICATION_LOG_2026_12_09.md), 미진행 이유와 다음 인수 조건은 [상세 회고](HARNESS_IMPLEMENTATION_RETROSPECTIVE_2026_12_09.md)에 기록했다.

**전체 구현은 미완료다.** 공통 커널·로컬 개발 실행과 승인된 원격 PR 완료 경로는 연결했다. 실제 사례 Replay→발행·활성화→원래 작업 재개, 자연어 요청 분류, 일부 유한 복구는 남아 있다. 현재까지 검증은 임시 실제 SQLite·Git/worktree·OS 프로세스·daemon·인증 HTTP·MCP와 원격 provider fixture를 사용했다. 실제 유료 모델·GitHub 보호 저장소·Telegram의 운영 인수는 수행하지 않았다.

현재 설계는 [V2.4](HARNESS_V2_4_DESIGN.md)와 [구현 오버뷰](harness-v2.4-implementation/README.md), 작업 규칙은 [impl-design-driven](../skills/impl-design-driven/SKILL.md)다. 상세 검증 이력은 [진행 기록](HARNESS_IMPLEMENTATION_PROGRESS.md)의 마지막 체크포인트부터 확인한다.

## 1. 전체 진행 상태

| 영역 | 구현된 범위 | 남은 범위 |
|---|---|---|
| 공통 접수·실행 | 같은 Run/원문/출처, 멱등 접수, SQLite claim·취소·복구, 단일 dispatcher | 새 기능도 동일 접수/예산을 사용 |
| 작업 강도·비용 | lean/standard/deep, 단계별 모델·effort, 호출/시간·상하위 예산, 명시 증액 | 자연어에서 등급·위험·역할 설정을 제안하는 앞단 |
| 스킬·입력 | 승인 source snapshot, catalog/선택, 계약·입력 조립, CLI/MCP | 개선 후보의 발행·적용 전체 순환 |
| 로컬 실행 | macOS 프로세스, Run worktree, 질문용 stable OID 조회 공간, stop/collect·소유권 복구 | 실제 모델 운영 인수, macOS 외 daemon 지원은 별도 |
| 개발 workflow | Frame/Blueprint/Gate 0, Slice 실행, 국소 복구·누적 한도, 최종 full/A-B | 실패한 계획의 자동 재계획(현재 보존 대기·취소) |
| 증거·판정 | 저장 무결성·후보/계약 결합, 기계 검사, 독립 A/B, 필수 실패/누락 수락 차단 | Replay의 실제 실행 조건·결과 연결 |
| Git·원격 | local stable FF, exact candidate Sync, PR 연결/승인 draft 생성, HEAD·test-merge acceptance, 보호/필수 검사 관측, 명시 non-bypass merge/squash 요청, 실제 병합 증명 | 실패한 외부 쓰기의 유한 재승인, 실제 GitHub 운영 인수 |
| 완료 목표 | 최초 `pr_ready`/`merged`도 같은 Run으로 검증→원격 대기→승인/실제 결과→완료 | draft 해제는 현재 사용자 수행; 모든 서버 규칙을 로컬에서 완전히 재현하지 않음 |
| 완료 후 정리 | terminal과 후처리 의도 연결, 결과/Git object 보존, worktree·임시 자원·통합된 로컬 Run branch 정리 | Docker는 미도입. 호스트 전체 자원을 일괄 삭제하지 않음 |
| 개선 | report/Finding/Proposal/Case/ReplayPlan, 원인 재판정, 승인 개선 Run, 실제 Go validator/A-B, 부모 비용 귀속, skill_review 대기 | 실제 Replay 수집·비교, 발행/활성화, 새 plan revision으로 원래 Run 재개 |
| 채널 | 명시 `/ask`·`/answer`·`/cancel`, 공통 접수/제어, 알림·질문·거절·발신 원장 | 자연어 변경 요청/typed proposal, 일부 운영 UI, 실서비스 인수 |
| Go 검증 도구 | `rd-harness validate-skills`, 개발용 `bash scripts/validate-skills.sh`, 훅/AGENTS/ADR/개선 계약 연결 | 선택적 과거 `link-project.mjs` 설치 편의 도구는 남아 있으나 필수 검증·런타임에서 호출하지 않음 |

일반 작업은 실패·질문·재작업에서도 같은 Run을 유지한다. 독립 개선 Run은 원래 목표·Finding·부모 비용에 연결한다. 검증 통과, 원격 요청 접수, 실제 병합 확인, 잔여 자원 정리는 각각 다른 사실이다.

## 2. 최신 교정과 실제 진전

| 체크포인트 | 커밋 | 결과 |
|---|---|---|
| C1 반복 제한 | `f1c5956` | 스킬·AGENTS·D-17에 검증/리뷰/실패 상한 고정. 훅을 직접 변경 패키지 린트/컴파일로 축소. 폐기된 server coverage v1 호환 제거 |
| C2 정확한 검사 대상 | `900762e` | 승인 test-merge OID의 실제 부모/tree 확인→단일 acceptance 게시→같은 대상 검사 연결 |
| C3 명시 merge | `8bee87d`, `2c6cafc` | 현재 검사 후 한 번 요청, 결과 불명은 읽기로 확인. 새 행동 승인 version과 과거 게시 version을 분리 |
| C4 최초 원격 목표 | `a9fed0e`, `571abce` | 같은 Run의 PR-ready/merged 완료·후처리. 최초 ready 승인은 새 관측을 사용하고 dev-feature 계획 수집도 해당 목표 허용 |
| C5 Go validator | `4c921f1` | Node validator 제거. 실제 23개 스킬 출력 동등성 확인, 핵심 오류/경고 검사와 실제 개선 Run의 Go 실행 연결 |

C4에서 발견된 두 결함은 실제 반례만 수정했다. 첫 ready 승인에 과거 검사 성공을 재사용하는 문제와 dev-feature 계획 수집이 원격 목표를 거부하는 문제다. 두 기능의 지정 시나리오가 통과했고 추가 전면 리뷰를 열지 않았다.

## 3. 반복 작업에 대한 교정

가장 큰 문제는 작은 작업마다 큰 패키지 테스트·검토·과거 기록 재독을 반복한 실행 방식이었다. 완료율이나 품질을 높였다는 근거 없이 검증 비용을 늘렸다. README 등 비코드 변경을 넓은 패키지 검사로 보내던 범위 판정도 불필요한 비용이었다. 삭제된 구현/임시 형식의 역사 호환을 추가한 것도 이번 새 구현의 요구가 아니었다.

현재 규칙과 실행 도구를 함께 바꿨다.

1. 체크포인트는 연결된 사용자 기능 한 묶음이다. 먼저 핵심 성공/실패 테스트를 쓰고 **정확한 package/Test 이름**으로 해당 기능만 확인한다.
2. 리뷰는 기본 1회, 셀프·별도·교정 확인을 합쳐 최대 3회다. 작은 커밋마다 새 전면 리뷰를 하지 않는다. 사소한 개선점은 보류하고 다음 기능으로 진행한다.
3. 같은 작업/원인의 교정 후 실패가 3회면 중단·기록한다. 이름·커밋·컨텍스트를 바꾸어 횟수를 초기화하지 않는다.
4. pre-commit은 변경 Go 파일 포맷, 직접 소유 패키지 린트/컴파일을 수행하며 기능 시나리오를 다시 실행하지 않는다. 스킬 수정의 필수 validator는 유지한다.
5. **전체 구현을 끝낸 다음 개발 full을 한 번 실행한다.** 이후 실패는 부분 수정·부분 재검증한다. 완료 후 독립 검증은 별도의 요구/운영 시나리오와 필요 목적/환경에서 full을 수행할 수 있다. 추가 full의 근거와 상한은 [리뷰 스킬](../skills/eval-checkpoint-review/SKILL.md)을 따른다.
6. pre-push 기본은 보호 ref 확인이며 full 자동 반복을 없앴다. checkpoint는 Go parent/subtest 선택과 빈 선택 거부를 지원한다. 이번 작업도 제품 전체 테스트를 실행하지 않았다.

현재 C1~C5 과정에서는 전체 검증을 실행하지 않았다. latest HEAD 전체 검증이 끝났다고 주장하지 않는다. 마지막 전체 검증은 과거 `ed41602` 코드 기준이며 그 뒤 변경은 지정 시나리오와 변경 패키지 훅 결과로 구분해 기록했다.

C5의 실제 개선 Run 검증은 26.573초, validator 핵심 시나리오 0.087초, CLI 0.185초, compiler 계약 0.514초였다. 별도 전체 패키지 반복 시간과 섞지 않는다. 전체 작업의 토큰/시간 비율은 계측하지 않아 추정하지 않는다.

## 4. 남은 작업과 완료 기준

파일/커밋 수로 퍼센트를 계산하지 않는다. 주요 미완료 기능은 다음과 같다.

- **개선 순환:** 고정 Case·baseline/candidate 조건을 실제 실행·증거·비용에 연결하고 비교한다. 모델이 주장한 PASS나 단순 스킬 문법 검사로 행동 Replay를 대체하지 않는다. 발행 승인·범위별 활성화·원래 Run의 새 revision 재개까지 연결해야 한다.
- **자연어 접수:** 업무 방향·위험·등급·단계별 모델/effort를 typed proposal로 만든 뒤 기존 공통 intake로 접수한다. 현재 명시 명령 지원을 자연어 자동화 완료로 표현하지 않는다.
- **유한 복구:** 실패한 계획 재구성, 이미 발송한 불명 요청과 구분되는 명시적 새 쓰기 재승인, 필요한 채널 운영 안내.
- **최종 검증:** 위 구현을 끝낸 뒤 full 1회, 발견된 실패의 국소 교정/검증, 최종 설계 차이·운영 미검증 보고.

실제 모델/보호 저장소/채널의 운영 인수·배포/DB 전환은 별도 환경과 승인 범위가 필요하다. 추가 격리 강제·분산 큐·범용 DSL·Rust helper·호스트 전체 GC를 새 필수 작업으로 끼워 넣지 않는다.

## 5. V1 관련 오해 정리

구 하네스 V1은 제거된 구현이며 복원·운영 DB 이전·호환 테스트 대상이 아니다. 개발 중 폐기한 `server-status-checks-v1`의 읽기 호환/테스트도 `f1c5956`에서 제거했다. 예전 보고서의 “v1 역사 조회를 유지한다”는 내용은 현재 상태가 아니며 폐기한다.

`baseline-structure-v1`, `github-check-target-v1`, `plan-v1`처럼 현재 사용하는 개별 데이터 계약의 이름은 구 하네스 V1 구현을 뜻하지 않는다. 이름만 보고 정상 계약을 삭제하지 않는다. 현재 API 외피의 `v2`도 전체 설계 버전 V2.4와 구분한다.
