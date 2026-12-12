# V2.4 하네스 구현 현황 보고서

> 과거 검토 기록. 현재 작업 범위는 [구현 계획](../../../HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따른다.

2026-12-10 갱신 · R1–R6 코드 기준 `52f7ecf` · 브랜치 `codex/scoped-review-test-skills`

**R1–R6의 첫 지원 제품 경로를 구현하고 최종 검사에서 발견한 실패를 국소 교정했다.** 전체 race는1회 실행했으며 daemon 상태 조회 실패1건은 결정론적 반례와 원래 시나리오 재검증으로 해소했다. 완료 리뷰도 셀프·별도·교정 합계3회 안에서 종료했다. 원격 반영은 동일 개발 브랜치로 수행하며 최종 커밋은 Git 이력을 따른다. 범용 코드 Replay·외부 효과 대체 adapter·제어 바이너리 배포와 실제 유료 모델/GitHub/Telegram 운영 인수까지 완료한 것은 아니다.

- [초기 목적 기반 전체 워크플로우 TC](../../../harness-workflow-acceptance/README.md) — 실행 준비안이며 신규 전체 인수는 미실행.
- [R1–R6 결과·제한·테스트·자기 피드백](../../../HARNESS_R1_R6_COMPLETION_REPORT.md)
- [단계/실패/재시도/리뷰 횟수 로그](../../../HARNESS_R1_R6_IMPLEMENTATION_LOG.md)
- [누적 진행 기록](../../../HARNESS_IMPLEMENTATION_PROGRESS.md)
- [과거 미진행 원인과 반복 작업 회고](HARNESS_IMPLEMENTATION_RETROSPECTIVE_2026_12_09.md) — 당시 책임 기록이며 현재 기능 목록과 구분한다.

## 1. 현재 기능

| 영역 | 구현된 범위 | 남은 운영/확장 경계 |
|---|---|---|
| 공통 접수·실행 | 동일 Run/원문/출처, SQLite 실행권·취소·복구, 단일 dispatcher | 새 큐/Job 계층 없음 |
| 강도·비용 | lean/standard/deep, 단계별 모델·effort, 누적 호출/시간·상하위 예산, 명시 증액, R4 경량 분류 proposal | 규칙 기반 분류이며 범용 자연어 모델 아님 |
| 스킬·입력 | 승인 snapshot, 선택·입력 조립, CLI/MCP, R2 발행/R3 scope 활성화 | 공식 스킬 PR/사람 승인과 실제 운영 source 적용은 별도 |
| 로컬 실행 | macOS 프로세스, Run worktree, stable OID 읽기 공간, 종료/소유 복구 | 실제 모델·추가 OS 인수 |
| 개발 workflow | Frame/Blueprint/Gate 0·Slice·국소 복구·최종 full/A-B, R5 실패 계획의 유한 재구성 | 재계획 새 revision 3개 한도, 초과는 대기 |
| 증거·판정 | 후보/계약 결합·필수 증거 무결성·독립 A/B, R1 실제 재생 증거 수집/비교 | unknown을 PASS로 만들지 않음 |
| Git·원격 | 정확한 후보 sync·PR·HEAD/test-merge acceptance·보호/검사 관측·명시 merge·실제 결과 증명, R6 확정 실패 재승인 | 행동별 최초 포함 총3회. unknown 재발송 금지. 실제 보호 저장소 운영 인수 별도 |
| 완료·정리 | 최초 pr_ready/merged/synced 목표, 결과/Git object 보존, Run worktree/임시 자원·통합된 로컬 branch 후처리 | 미병합 변경은 보존 규칙 적용. Docker 미도입, 호스트 전체 GC 없음 |
| 개선 | Finding/Proposal/Case/ReplayPlan·개선 child 비용·validator/A-B·skill_review, R1–R3 발행/적용/원래 Run 새 revision 재개 | 첫 Replay는 read-only inquiry/output-equals. settings/skills 발행, 제어 바이너리 배포 미지원 |
| 채널 | 공통 접수/제어·원문/첨부·외부 ID 보존·알림/발신 원장, 자연어 질문·확인된 `/work` | 자유 채팅 승인 대화 전체와 실서비스 인수는 별도 |
| Go 도구 | Go runtime 및 `rd-harness validate-skills`·개발용 shell 래퍼 | 선택적 과거 link-project.mjs는 필수 실행/검증 밖 |

## 2. 검증 방식과 현재 근거

개발 중에는 지정 기능/checkpoint 테스트만 수행했다. 작은 커밋 훅은 직접 변경 패키지 lint/compile-only이며 행동 시나리오를 반복하지 않는다. 전체 구현 후 개발 full 한 종료 주기를 시작했다. static에서 발견한 13건은 해당 함수 분리/조건 정리로 교정했고 이미 통과한 검사를 재시작하지 않았다. 전체 race는 app 시나리오1건 외 패키지 통과, 해당 상태 조회 교정 후 결정론적 반례·직접 영향3개·원래 daemon 시나리오 모두 race 통과다. build·두 fuzz target·실제 바이너리 smoke도 통과했다. 전체 재실행0회이며 최초 full 명령의 exit0으로 표현하지 않는다.

R1/R2/R3/R5는 실제 차단 결함을 수용해 최대3회 안에서 리뷰를 종료했다. R4는2회로 종료했다. R6도 최초 synced 목표의 실패 대기 재승인 누락을 교정하고 리뷰3회로 종료했다. 같은 Run 완료·정리까지 지정 race9.713초로 확인했다. 테스트 기대값·예산/권한 가드를 약화하지 않았다.

실제 SQLite/Git/프로세스/Compiler와 provider fixture를 구분한다. 운영 DB 이전·운영 바이너리 교체·공식 스킬 merge·실제 유료 provider 작업은 하지 않았다. 사용자가 승인한 개발 브랜치 push만 수행한다.

## 3. V1 의미

구 하네스 V1은 제거됐으며 복원·호환·운영 DB 이전 대상이 아니다. 폐기된 `server-status-checks-v1` 호환도 C1에서 제거했다. 과거 기록은 당시 의사결정/실패의 역사이며 현재 검증 의무가 아니다.

`plan-v1`, `github-check-target-v1` 등 현재 개별 데이터 계약의 이름은 구 하네스 V1 구현과 다르다. 이름만 보고 현재 계약을 삭제하지 않는다. API 외피의 v2와 설계 V2.4도 구분한다.
