# 하네스 V2.4 — 유지하는 실행 기반

> 이번 개발은 [설계 방향](HARNESS_FEEDBACK_FIRST.md)과 [구현 계획](HARNESS_FEEDBACK_IMPLEMENTATION.md)에서 시작한다. [D-18](DECISION_HISTORY.md#d-18)이 변경한 작업 분류·설계 강도·실패 교정·결정 재사용에는 새 계획을 우선한다.

2026-12-07에 통합한 [D-17](DECISION_HISTORY.md#d-17-v24-실행-기반)의 기반 계약이다. 아래 단계와 일정은 당시 구축 순서다. 공통 커널과 권한·증거·비용·복구 등 미변경 계약은 유지한다. [세부 계약](harness-v2.4-implementation/README.md)과 [실제 지원 범위](../harness/README.md)를 구분한다.

## 1. 목표와 최소 구조

외부 채팅·CLI·MCP·자동화 요청을 같은 접수 서비스로 받아 끝까지 하나의 Run으로 관리한다. Run이 종전 Job 의미를 포함하므로 최상위 Job을 추가하지 않는다. 재시도·복구·모델 변경·workflow 전환에도 ID와 비용을 유지한다.

처음부터 고정할 것은 실행권, 상태 전이, 판정 대상, 승인 범위, 비용 귀속과 기록의 의미다. 모델 배정·스킬 조합·환경 제공자·선택 통제는 이 계약 안에서 발전시킨다. 모든 기능의 물리 테이블과 자동화를 먼저 만들지는 않는다.

| 초기 고정 | 초기 선택·보류 |
|---|---|
| 단일 접수·커널·dispatcher, SQLite 상태 원본 | 외부 큐·분산 scheduler·범용 workflow DSL 없음 |
| 동일 관리 공간의 writer 중복 방지 | 변경성 동시성 1, Workspace 풀 필수 아님 |
| 현재 Attempt·계약·후보·증거에 근거한 인수 | 모든 도구 호출 감시·호스트 보안 격리 보류 |
| 실패·결정 대기·취소·회수·정리 | 자동 세션 resume·자동 충돌 해결 보류 |
| 실행 입력·버전·실효 설정·비용 추적 | 모든 사후 수정 자동 탐지·전체 사례 반복 보류 |

## 2. 보장과 신뢰 한계

정상 하네스 경로에서 같은 Workspace의 변경성 실행을 겹치지 않고, 종료 불명 공간을 재사용하지 않는다. 채팅·MCP·worker가 직접 Run을 완료하거나 필수 검사를 낮추지 못한다. 필수 증거가 없는 PASS, 오래된 후보의 판정, 취소 후 늦은 결과는 완료 근거가 아니다.

초기는 개인 로컬 환경의 신뢰하는 프로젝트·작업자를 대상으로 한다. 같은 사용자 권한의 직접 상태 변조, 저장소 밖 쓰기, 모든 네트워크 효과, 분리된 프로세스 전체 탐지는 보장하지 않는다. worktree는 작업 분리 편의이며 보안 격리가 아니다. Git으로 로컬 DB·ignored 파일·외부 API 효과를 모두 되돌릴 수 없다.

운영·배포용 자격 증명을 worker에 의도적으로 전달하지 않는다. 로그·재생 입력에서 credential을 제외하고 관측 한계를 표시한다. 외부 배포·메시지 발송·운영 데이터 수정 목적의 작업은 일반 Operation 계약을 도입하기 전에는 받지 않는다. Git Sync와 PR은 §10의 좁은 계약을 쓴다.

검사 통과는 정의된 기준을 충족했다는 뜻이다. 결함 없음이나 원격 전체의 검증을 뜻하지 않는다. 지정 보호 브랜치도 실제 서버 인수 규칙을 확인한 뒤에만 검증된 통합 기준점으로 표시한다.

## 3. Go 통일과 책임 분리

```mermaid
flowchart TD
  ENTRY["CLI · MCP · 채팅 · 자동화"] --> IN["공통 접수 · Run"]
  IN --> PLAN["workflow · 등급 · 실행 계약"]
  PLAN --> K["Go 커널 · SQLite · dispatcher"]
  K --> INPUT["스킬 snapshot · ContextAssembler"]
  INPUT --> EXEC["Go 실행 어댑터 · AI 작업"]
  EXEC --> END["제출 · 종료 · 회수 · 정리"]
  END --> V["후보 확정 · 검사 · 필요한 평가"]
  V --> RESULT["증거 · 진행 · 최종 판정"]
  END --> WAIT["결정 · 오류 · 취소 · 제한 재작업"]
  V --> WAIT
  WAIT --> K
  RESULT --> GIT["승인된 Sync · PR · 보호 브랜치 인수"]
  RESULT --> LEARN["원인 확인 · 스킬/프로세스/하네스 개선"]
```

하네스 소유의 커널·러너·CLI·MCP·HTTP·스킬 공급·채널은 Go로 통일한다. 하나의 모듈과 `rd-harness` 바이너리, runtime당 활성 daemon/dispatcher 하나를 기본으로 한다. CLI·stdio MCP가 별도 프로세스로 실행돼도 실행 변경은 같은 커널을 거친다. 조회 전용 공급기는 별도 실행 큐를 갖지 않는다.

구조는 domain/ports, kernel/workflow, api/skillset, mcp/protocol, sqlite/localexec/workspace/evidencefs/git 어댑터로 나눈다. 이는 패키지 경계이며 각각 별도 서버가 아니다. 내부 호출을 불필요한 RPC로 만들지 않는다. MCP SDK는 MCP 어댑터에만, SQL·프로세스 호출은 해당 어댑터에만 둔다.

Rust/Python helper, 언어 간 IPC, 범용 에이전트 프레임워크는 도입하지 않는다. Git·외부 에이전트 CLI·대상 프로젝트 빌드 도구는 별도 프로그램이다. 스킬 검증은 Go `rd-harness validate-skills`를 사용하며 개발용 명령은 `bash scripts/validate-skills.sh`다. 기존 23개 스킬의 오류·경고·요약 출력 동등성을 확인하고 AGENTS.md 4항, D-15/D-17, 스크립트·훅·rd-project.yaml·사용 안내를 함께 교체했다. 필수 메타데이터/링크 검사와 경고 기준은 유지한다. 정상 YAML parser를 사용하므로 중복 키 등 잘못된 YAML도 거부하며 런타임 승인 기준과 문서 작성 검증은 분리한다.

채팅은 사용자 의도·결정·결과를 전달하고 AI 조율은 계획을 제안한다. 실행권·예산·상태·완료는 결정론적 커널이 집행한다. 특정 모델·벤더는 고정 아키텍처가 아니다. 상태·증거·인증 정보는 저장소 밖 `~/.dev-automation/`에 저장한다.

## 4. 데이터와 버전 계약

| 기록 | 최소 의미 |
|---|---|
| Intake / Run | 원문·payload·첨부 참조/버전, 요청자·출처·외부 ID, 프로젝트, 목표, 같은 Run ID |
| ExecutionPlan | workflow/정책 버전, grade, 단계별 모델·effort·스킬·예산·session policy, 승인, revision |
| Step / Slice / Attempt | 진행 단계, 선택적인 작은 작업 단위, 실제 실행 시도. 계획·평가도 Attempt로 비용 기록 |
| Workspace / reservation | 경로·프로젝트·방식이라는 identity와 현재 Run/실행 주기의 실행권을 구분 |
| Run 작업 결과 참조 | branch, base/progress/checkpoint/candidate OID와 보존 이유. 현재 공간 점유와 분리 |
| Execution input / observation | 계약·조립기·템플릿·schema·bundle·실효 모델/effort·session·어댑터 버전, 실제 입력·출력·비용 참조 |
| Verdict / Evidence | 후보·계약·검사·평가 범위·원문 결과·증거 hash·유효성 |
| Decision / Effect / Resource | 질문·답·권한, 외부 호출 의도/결과, 소유 자원과 정리 상태 |
| Sync / Integration | 정확한 목표 OID·원격 ref, PR head/base·검사 대상·실제 병합 결과와 승인 |
| Finding / Case | 출처·관찰·원인 판단, 재생 입력·기대값·환경 차이. 상세 개선 기록은 P4 |

`run_version`은 상태 CAS, `plan_revision`은 실행 계약 변경, `workspace_generation`은 점유 세대다. A/B의 현재성은 `evaluation_batch_id`와 역할로 확인한다. A 결과 도착으로 Run version이 바뀌었다고 정상 B 결과를 버리지 않는다. Git OID와 파일 hash의 알고리즘을 혼동하지 않는다.

완료 goal은 `answer / validated / synced / pr_ready / merged`다. 코드 exit 0·제출 receipt·파일 저장·PR 생성은 각각 최종 완료와 다르다. 종료 전 복구는 같은 Run이고 종료 후 새 사용자 목표는 이전 Run을 참조하는 새 Run이다. 별도 개선 Run의 비용은 원래 목표 집계에도 연결하되 중복 집계하지 않는다.

Step은 `work`(답변/변경 산출물), `plan`(계획 artifact), `gate`(고정 대상 검사·평가)로 구분한다. work/plan은 자신의 verifying 주기를 가지며 최종 full/A/B처럼 독립된 검증은 gate Step으로 둔다. 발급은 커널 하나가 현재 상태·예산·실행권을 확인하는 공통 tx 규칙으로 수행한다. 검증 주기와 다음 행동을 영속 기록해 발급 직전 재시작도 회복한다. 판정 대상은 저장소+commit 또는 artifact+내용 hash이며 Blueprint를 Git 커밋하도록 강제하지 않는다.

## 5. Workflow와 실행 강도

| 유형 | 필수 흐름 | 도입 |
|---|---|---|
| inquiry | 필요한 조회/분석 → 답변 artifact·출처·비용. 코드 A/B 없음 | P2 |
| quick-document | 비규범 문서의 짧은 인수 조건 → 관련 검사·경량 검토 | P2 |
| quick-code | 명확한 한 Slice → 관련 기계 검사 → 독립 A/B·Fan-in | P2 |
| dev-feature | Frame → Blueprint → Gate 0/승인 → Slice fast → 영역 checkpoint → full → 최종 A/B | P3 |
| skill-evolution | skills/만 개정 → 작성 검증·관련 사례 → 사람 검토·발행 | P4 |
| control-change | 정책·평가기·하네스 개정 → 독립 인수 기준·승인·운영 전환 | P4 |

스킬·정책·설계 결정은 `.md`여도 quick-document가 아니다. 작은 코드 변경도 위험 하한이 있으면 추가 절차가 필요하다. 미지원 workflow는 명시적으로 대기/거절하고 다른 이름으로 게이트를 우회하지 않는다.

`lean / standard / deep`은 비용 배정 프리셋이다. 설계 deep·구현 lean처럼 Step별 모델·effort를 배정하며 최종 집행 원본은 ExecutionPlan 하나다. deep이 무조건 다중 에이전트·최대 effort를 뜻하지 않는다. 규칙으로 분류 가능한 요청은 AI 분류를 생략한다. 필수 품질 조건을 유지하면서 문맥·선택 검토·호출 수를 줄인다.

AI 계획이 먼저 필요하면 읽기 역할·trusted 기본 스킬·유한 예산을 가진 bootstrap 계획을 고정한다. 분류 후 execution 계획으로 revision을 올린다. 실행 중 범위·위험 확대는 보고·재분류하고 영향 결과를 무효화한다. 정상 커밋마다 청사진 승인을 다시 받지는 않는다.

## 6. 접수·큐·Workspace

### 6.1 공통 접수와 claim

새 사용자 요청과 managed Attempt 결과 제출을 구분한다. 출처 계정/채널·프로젝트·외부 ID의 멱등 범위와 입력 hash를 정한다. 같은 키·같은 입력은 기존 Run, 같은 키·다른 입력은 충돌이다. 본문과 payload를 제목으로 축약하지 않는다. 첨부가 변할 수 있으면 버전/hash 또는 확보한 사본을 연결한다.

접수·Run·초기 준비 상태·receipt는 DB에 저장한 뒤 응답한다. 메모리 채널은 wake-up만 담당한다. dispatcher는 ready 시각·역할·상위 상태·승인·예산·공간을 확인하고 트랜잭션에서 실행권·Attempt·start 의도를 조건부 기록한다. 장기 파일 작업·Git·모델 호출은 DB tx 밖에서 수행한다.

단일 인스턴스 확인과 DB claim을 함께 사용한다. 전역 메모리 세마포어가 별도 완료/락 권한을 갖지 않는다. 역할은 변경성 작업, 고정 후보 평가, 독립 조회/계획, 관리 명령으로 분류한다. 복잡한 공정성·범용 DAG scheduler는 만들지 않는다. 관리 명령은 긴 AI 작업 뒤에 줄 서지 않는다.

### 6.2 공간·점유·보존

변경 작업은 Run 소유 worktree와 작업 브랜치에서 수행한다. 조회는 프로젝트에 등록한 stable 브랜치를 정확한 commit OID로 해석해 대상으로 고정한다. 조회마다 worktree를 생성하지 않고 프로젝트별 stable 조회 공간을 재사용한다. 사용자 원본 checkout이나 다른 Run의 진행 중 트리를 조회 cwd로 주지 않는다. 초기 변경성 동시성은 전체 1개이며 풀 관리자는 필수가 아니다. Workspace identity, 현재 reservation, Run별 branch/진행 결과 참조를 분리한다.

구현·작업 중 포맷/생성·복구는 Run worktree의 같은 실행권을 사용한다. 후보 확정 뒤 기계 검사를 마치고 A/B를 같은 reservation 아래 병렬 실행한다. 두 평가자는 소스를 읽고 runtime에 보고서를 쓰며, 후보 변조가 발견되면 batch를 무효화한다. 독립 조회라도 변경 중인 트리를 일관된 후보라고 취급하지 않는다.

대기 시 프로세스 슬롯과 공간 보존은 별개다. writer 종료·정리·진행 결과 보존·재구성 가능성을 확인한 뒤 공간을 반환한다. dirty 진행이나 종료 불명 상태는 해당 공간만 보류한다. 그 상태가 질문 응답·취소 등 관리 명령을 막지 않는다. worker 종료만으로 검증 중 reservation을 해제하지 않는다.

stable 조회 공간은 읽는 OID와 점유를 기록한다. 조회 중 cwd를 다른 revision으로 갱신하지 않으며, stable 브랜치가 전진해도 기존 조회는 고정된 버전을 끝까지 읽는다. 다음 조회 전에 안전하게 갱신한다. 조회 공간 점유와 Run worktree 점유는 같은 SQLite reservation 계약의 서로 다른 자원이며 두 번째 락/큐를 만들지 않는다. 초기 조회 공간은 프로젝트당 하나·조회 순차로 충분하다. 코드가 필요 없는 질문은 runtime 임시 cwd만 사용한다.

작업 종료·검증 통과·stable 반영은 구분한다. 검증된 결과만 I07 인수 절차를 통해 stable에 반영한다. `validated`/작업 브랜치 push만으로 stable을 옮기지 않으며, 반영까지 요청한 goal은 실제 Integration 결과를 확인한다. stable이라는 이름만으로 서버 보호나 신뢰 설정의 자동 승격을 뜻하지 않는다.

### 6.3 환경 준비와 정리

프로젝트가 bootstrap 명령·입력/버전·기한·허용 캐시를 등록한다. 준비도 실행권·취소·부분 실패·비용 기록을 따른다. ignored 파일 전체를 안전한 캐시로 간주하지 않는다. 사용자 dirty 변경은 자동 포함/reset/clean하지 않는다. assist 검사도 같은 canonical 경로의 실행권에 연결하거나 거절한다.

Run 완료 뒤 후처리 effect를 자동 트리거한다. 최종 머지 결과·자원 소유·미사용·필수 결과 보존을 확인한 뒤 Run worktree와 로컬 작업 브랜치, 임시 자원을 제거하고 실제 부재를 확인한다. 무조건 삭제나 호스트 전체 GC가 아니라 해당 Run의 등록 자원에 한정한 자동 정리다. stable_view·stable 브랜치·공유 캐시·보존 증거·원격 브랜치/PR은 삭제하지 않는다.

### 6.4 완료 후 후처리 트리거

실행 중 Stop/Collect/필수 cleanup은 기존처럼 완료 판정 전 조건이다. 그 뒤 작업 공간을 폐기하는 후처리는 별도 관리 effect다. terminal 전이와 같은 DB tx에 정리 의도를 기록하고 기존 dispatcher가 처리한다. 새 workflow Stage·AI 호출·Job·별도 큐/락을 만들지 않는다. 상세 계약은 [I13](harness-v2.4-implementation/13-post-run-finalization.md)이다.

작업 결과와 `finalization=pending/running/blocked/complete`를 따로 표시한다. 후처리 실패가 검증 결과를 되돌리거나 Run을 재실행하지는 않지만, complete가 아니면 잔여물 정리 완료로 보고하지 않는다. 삭제 전 결과·증거·필요 Git object를 worktree 밖 runtime 보존 자료로 확정한다. OID 기록만으로 object 보존을 대신하지 않는다. squash/rebase도 실제 Integration 대응을 확인하며 추가 commit이나 미보존 dirty를 무조건 폐기하지 않는다.

미머지 validated/pr_ready는 안전한 임시 자원/worktree부터 정리하고 branch는 보존한다. 이후 실제 merge를 확인하면 같은 후처리를 다시 깨운다. failed/cancelled는 실행 종료 후 미보존 결과의 처분을 확인하며, needs_decision 같은 진행 중 대기는 폐기 트리거가 아니다. 삭제 성공 후 기록 전 crash와 중복 이벤트는 자원별 부재 확인으로 회복한다.

컨테이너 provider 도입 시 Run 소유 container/network/volume을 생성 시 등록하고 종료·회수·제거·부재 확인까지 지원해야 한다. Docker는 초기 필수 의존성이 아니며 공유 volume/image/bind mount와 호스트 전체 prune은 정리 범위에 넣지 않는다. 등록되지 않은 임의 자원의 완전 수거는 보장하지 않는다.

## 7. 상태·실패·결정·취소

Run은 intake/planning/active/waiting/stopping/done/failed/cancelled를 구분한다. Step은 논리 작업의 진행·판정, Attempt는 프로세스 생명주기, reservation은 자원 점유를 나타낸다. 세 전이와 금지 조합은 [I00](harness-v2.4-implementation/00-contracts.md)에 고정한다. Run 상태를 저장하면 하위 상태와 같은 tx에서 불변식을 지킨다.

| 사건 | 처리 |
|---|---|
| 품질 FAIL | 증거·실패 지문·영향 범위를 남기고 한도 내 국소 교정/재계획 |
| 실행 ERROR | 환경·평가기·통신 원인 구분. transient 기본 1회 재시도 후 대기/실패 |
| INCONCLUSIVE | 입력 누락/잘림/불일치 복구 가능성을 확인. 통과로 취급하지 않음 |
| 동일 실패·무진전 | 자동 반복 중단. 새 정보·계획·명시적 한도 변경 없이 재개하지 않음 |
| 사용자 결정 필요 | needs_decision을 접수하고 종료·회수 후 Waiting(decision). 답변 뒤 같은 Step의 새 Attempt |
| 공급자 quota | provider_quota로 대기. 알면 retry-after 저장, 유한 재확인 또는 사용자 재개 |
| 시간/예산 초과·취소 | 새 작업 금지, 권한 폐기, Stop→Collect→Cleanup. 취소 확정은 종료·필수 기록 후 |
| 시작/종료/원격 결과 불명 | 먼저 관측·확인. 원래 작업을 무조건 재실행하지 않음 |
| 필수 증거·정리 실패 | 해당 관리 단계만 복구. 새 writer·최종 완료 차단 |

`needs_decision`은 작업자 제출 유형이며 Verdict의 다섯 번째 값이 아니다. 질문·선택지·추천·영향·진행 참조와 대상 revision을 저장한다. worker는 결정에 답하거나 자기 권한을 높일 수 없다. 무응답은 승인 아님, stale 답변은 적용하지 않는다. 단순 추가 사실은 다음 Attempt 입력, 범위 변경은 새 계획 revision에 반영한다.

Waiting은 reason·blocker·resume predicate를 갖는다. 결정·승인·예산·스킬 검토·quota·프로세스/정리/증거·Sync·integration·미지원 기능을 구분한다. 해소 불가능한 오류까지 무조건 대기에 넣지 않는다. 제한된 관측·정리 effect는 대기 중에도 가능하다. 상태만 active로 바꾸는 무조건 resume API는 없다.

실행 예산의 증액과 재개를 분리한다. 소유자 증액은 승인 원장과 상한만 변경하며 기존 사용량·unknown 예약·gate 예비분·계획을 보존한다. 실행 발급 부족 시 다음 worker 또는 A/B 전체에 필요한 호출/시간과 현재 Step을 저장한다. 재개는 그 필요량·회수/정리 완료·취소 여부·현재 revision을 확인하며, 입력 스킬 크기 초과나 다른 대기 사유를 대신 해제하지 않는다.

## 8. 실행 생명주기와 확장 경계

`Start → Observe → Stop → Collect → Cleanup`을 구분한다. 자발 종료도 Collect/Cleanup을 거친다. Start는 started/not_started/unknown, Stop은 종료 확인/unknown을 표현한다. PID 숫자만으로 재시작 후 프로세스를 식별하지 않는다. 실행 marker·세션·시작 식별·소유 자원을 함께 남긴다.

제출은 durable receipt를 먼저 반환하고 뒤에서 권한 회수·종료·수집한다. 이미 취소된 work context를 cleanup에 그대로 전달하지 않고 유한한 관리 기한을 사용한다. Stop 성공이 증거 회수·정리 성공을 뜻하지 않는다. 비필수 tmp 정리는 warning, 살아 있는 writer·필수 회수 실패는 재사용 차단이다.

재시작 시 미완료 Attempt/effect/resource/reservation을 조회하고 이전 실행을 확인한 후 dispatcher를 연다. spawn 후 핸들 저장 전 장애처럼 확인할 수 없는 구간은 대기한다. 프로세스 그룹 밖으로 분리된 실행까지 종료했다고 주장하지 않는다. 취소 뒤 늦은 제출/PASS는 감사 자료일 뿐 완료를 만들지 못한다.

작은 포트는 AgentExecutor, WorkspaceProvider, SkillProvider, CheckRunner/Evaluator, EvidenceStore, GitIntegration이다. 호출 전 의도와 호출 후 결과를 기록하며 포트가 직접 DB 상태·PASS를 발행하지 않는다. 범용 훅 등록기·플러그인/DSL은 만들지 않는다. 추가 통제는 ID/버전/설정·관찰/승인요구/차단·근거를 반환하고 커널이 대기/교정/실패를 정한다. 필수 증거 조건은 승인으로 우회하지 않는다.

## 9. 제출·후보·검증·국소 복구

### 9.1 후보 기본값

코드/문서 변경은 **작업자가 커밋한 HEAD**를 후보로 받는다. 하네스는 임의 휴리스틱으로 파일을 골라 자동 커밋하지 않는다. 제출 때 dirty 여부를 점검하고 종료 후 HEAD·index·tracked/untracked 소스 상태를 다시 확인한다. 허용된 검사 산출물과 소스 dirty를 구분하며 ignored 파일을 전부 안전하다고 보지 않는다.

exit 0은 암묵적 제출의 계기일 뿐이다. 필수 보고·결과·후보가 없으면 불완전 결과로 분류한다. **P2 기본값은 같은 Run/Step에서 자동 마무리 Attempt 최대 1회**다. 이전 writer 종료·필수 정리, 변경의 해당 Run 귀속과 승인 범위, 남은 실행/검증 예산이 확인된 경우에만 새 Attempt로 커밋·필수 보고 마무리를 요청한다. 기능 구현 전체를 다시 수행하거나 하네스가 직접 파일을 골라 커밋하지 않는다. 1회 후에도 미완료면 `Waiting(decision)`으로 전환하며 자동 횟수는 재시작·계획 revision 변경으로 초기화하지 않는다. 소유/범위가 불명확하면 처음부터 decision, 예산 부족이면 budget, 종료/정리 불명이면 해당 lifecycle 사유로 대기한다. 재개는 문제 해소와 필요한 명시적 추가 권한/예산 확인을 거친다. 무변경 결과도 계약상 정당한지 검사한다. inquiry는 답변 artifact를 사용하며 커밋이 필요 없다. 향후 자동 커밋은 명시적 manifest 계약을 추가할 때만 제공한다.

작업 중 `needs_decision`은 dirty 상태에서도 접수한다. 질문을 받기 위한 커밋이나 자동 마무리 호출을 요구하지 않는다. 먼저 질문과 진행 상태를 기록하고 worker를 종료·회수한다. 미보존 dirty가 있으면 해당 Run worktree를 보존/blocked로 두되 결정 조회·답변을 막지 않는다. 답변 후 같은 공간을 확인해 새 Attempt로 계속한다. 안전하게 커밋 가능한 진행은 권장하지만 완료 후보와 질문의 요건은 다르다.

### 9.2 검사와 A/B

Slice에는 fast, 영역 경계에는 적정 검증, Stage 종료에는 full, 최종에는 필요한 독립 A/B를 수행한다. 모든 Slice에서 Golden 전체를 반복하지 않는다. quick-code도 P2부터 A/B를 연결한다. 구현자·A·B의 프로세스/세션은 독립이며 같은 벤더는 가능하다. 한쪽 품질 FAIL 때문에 다른 쪽 수집을 자동 취소하지 않되 Run 취소·한도·후보 변조는 전체 batch 중단 사유다.

Verdict는 PASS/FAIL/ERROR/INCONCLUSIVE다. 같은 후보·계약, 유효한 schema·필수 증거·역할별 coverage, A PASS·B PASS·CRITICAL 0을 모두 만족해야 통과한다. 누락 필드의 기본 0, OPEN_UNVERIFIED, skipped, 입력 잘림은 PASS가 아니다. 혼합 결과는 원문 둘과 모든 차단 이유를 보존한다.

검사 전후 HEAD·소스·알려진 입력 변경을 확인한다. 정식 게이트 검사는 소스를 바꾸지 않는 모드로 등록한다. 포맷/생성은 worker가 제출 전에 수행한다. 게이트 중 소스 변경은 현재 후보 수락을 막고 원인에 따라 품질 FAIL 또는 검사 계약 ERROR로 처리한다. 자동 커밋·마무리 Attempt로 검사 변경을 흡수하지 않는다. 초기 검증 캐시 엔진은 만들지 않는다. 재사용은 동일 후보·입력·검사/환경 계약을 별도로 확인할 때만 확장한다.

### 9.3 신뢰 기준

프로젝트 등록 정책은 승인된 정확한 commit/blob 또는 runtime 등록 설정을 검사 출처로 지정한다. CLI 경로·시크릿 공급·위험 하한은 runtime 정책이 소유하고 프로젝트 검사 설정은 승인된 snapshot에서 읽는다. 키별 우선순위/충돌 거절 규칙을 정하고 최종 해석 결과를 hash한다.

작업 base라는 이유만으로 trusted가 되지 않는다. 보호 브랜치가 없어도 로컬 승인 revision으로 시작할 수 있으며 작업 base와 신뢰 설정 revision이 다르면 각각 기록한다. 후보 설정을 자동 재읽어 기준을 낮추지 않는다. 고정 명령이 호출하는 후보의 테스트 스크립트 변경은 기준 변경 보고에 포함한다.

스킬도 승인된 불변 revision/snapshot에서 공급한다. 같은 저장소의 Git object는 출처로 쓸 수 있지만 변경 중 checkout을 활성 공급 원본으로 읽지 않는다. 설정·스킬의 활성 참조 변경은 사용자/운영 명령으로 이전/신규 참조·승인자·사유를 기록하고 다음 Run부터 적용한다. 발행과 프로젝트별 활성화는 구분하며 진행 중 Run은 명시적 재계획 전까지 기존 계약을 유지한다. 보호 브랜치가 없는 프로젝트에도 이 절차를 제공한다.

### 9.4 증거

runtime 안 임시 파일 → 내용 hash 검증·확정 → DB의 ready artifact/판정 참조 순서다. 파일 성공·DB 실패는 고아이며 완료가 아니다. 필수 파일 소실·hash 불일치도 완료를 차단한다. 승인된 결과의 증거를 나중에 잃으면 이력을 지우지 않고 무결성 사고로 기록한다. 고아 정리는 참조·보존 기간을 확인한 뒤 수행한다.

### 9.5 진행과 복구

base, progress, checkpoint, candidate, integration OID를 구분한다. 별도 Checkpoint 엔진은 필수가 아니다. Step/판정에 복구 범위와 완료 정보를 연결한다. 실패는 현재 Slice 교정, 영역 복구, 재계획, 원인별 개선 대기, 실패 종료로 나눈다.

관리 브랜치의 자동 복구는 **복구 내용을 새 커밋으로 쌓는 방식**을 기본으로 한다. 공개 여부를 추정해 reset 후 자동 force하지 않는다. 국소 복구는 경로 전체 복원으로 다른 진전을 지우지 않는다. 기본은 영향·보존 범위를 지정한 유한한 복구 Attempt이며, Slice별 커밋 구간이 명확하고 충돌/후속 변경 간섭이 없는 경우만 선택적 역순 revert를 허용한다. revert 성공만으로 의미적 보존을 보장하지 않으며 영향 밖 진전과 통합 base를 재검증한다. 복구 의도·무효화 기록 후 Git 작업, 실제 결과 확인 후 재개한다. DB와 Git이 원자적이라고 가정하지 않는다. 원격이 다르게 전진했다면 별도 재조정이 필요하다.

## 10. 작업 브랜치와 보호 브랜치

작업 브랜치의 중간 커밋·push는 에이전트가 활용할 수 있다. 하네스 Sync는 승인된 remote/ref에 판정이 참조한 정확한 OID를 force 없이 전달하며 별도 기록을 갖는다. 현재 HEAD를 대신 push하지 않는다. 응답 유실은 원격 조회로 확인하고 목표가 과거 이력에 있다는 것과 현재 tip 일치를 구분한다. 한도 후 sync_failed로 대기하며 자동 pull/merge하지 않는다.

보호 브랜치의 새 통합 상태를 기준점으로 쓰려면 PR 경유, 필수 기계/하네스 검사, 신뢰 검사 출처, 현재 head/base 대응, 필요한 승인, 우회 정책을 서버와 커널에서 확인해야 한다. baseline_mode는 off/manual/enforced이며 실제 연결 전에는 enforced를 열지 않는다. 모든 원격·모든 중간 커밋이 검증됐다는 뜻은 아니다.

PR head/base·검사한 통합 내용·실제 merge 결과의 관계를 기록한다. 서버의 merge/squash/rebase 전략은 프로젝트 정책이다. base 전진 자체가 항상 작업 브랜치 merge를 요구하지는 않는다. 새 통합 검증으로 충분한지 먼저 판단하고 충돌 해결이 필요하면 integration_required로 대기한다. 승인된 변경성 Step의 새 Attempt 또는 확인된 사람 수정 후 같은 Run의 새 후보를 검증한다. 전용 base_update/자동 병합은 후속 구현이다.

Sync/PR/merge 호출의 의도·권한·대상·결과를 저장한다. 원격 호출과 DB에는 원자성이 없으므로 취소 시 이미 발송된 효과를 확인하고 새 발송만 막는다. 원격 완료 사실과 로컬 취소 이력을 둘 다 보존한다. 로컬 훅은 서버 보호의 대체가 아니며 이 문서로 실제 push·PR·merge 권한이 생기지 않는다.

stable 반영은 등록한 대상 종류에 따른다. 원격 대상은 PR 인수, 로컬 대상은 명시적 권한 아래 검증된 후보의 fast-forward와 expected OID 확인을 사용한다. non-fast-forward/새 base는 통합 대기로 보내고 작업 worktree에서 해결한다. 로컬 반영을 서버 보호로 보고하지 않는다. 반영 중 취소·응답 유실은 I07의 effect 재관측으로 처리한다.

## 11. 스킬 공급·ContextAssembler·세션

스킬 원본은 `skills/<name>/SKILL.md` frontmatter다. 수동 인덱스·물리 drafts 폴더·RAG는 만들지 않는다. 역할·프로젝트/스택·workflow·grade·문맥 예산으로 결정론적으로 선택하고 적용성·중복/충돌·예산을 확인한다. must는 생략하지 않고 should는 예산 안에서, reference는 고정 버전으로 조회한다. 필수 내용이 넘치면 작업을 재구성한다.

선택한 실제 내용·reference manifest를 snapshot한다. dev는 draft를 포함할 수 있고 prod는 official만 사용한다. 실행 중 최신 스킬로 조용히 바꾸지 않는다. 기존 official 스킬의 구조/기준 변경은 작성 규범·PR·사람 검토를 따른다.

I04의 ContextAssembler는 계약·역할·bundle·출력 schema·capability를 입력받아 공통 지시문과 비밀정보 없는 실행 입력 manifest를 만든다. schema 원본은 I00/I05, provider별 인자/입출력 변환은 실행 어댑터가 소유한다. 템플릿·조립기·schema 버전과 입력 hash를 연결한다. 계약 hash와 최종 프롬프트 hash를 순환 정의하지 않고 credential은 별도 주입한다.

세션 기본값은 fresh다. 교정 시 이전 진행·실패·결정의 구조화된 요약을 전달한다. resume은 어댑터가 지원하고 역할·Step·계약 호환성과 세션 출처를 확인할 때만 후속 도입한다. 요청/실효 session policy를 기록하고 이전 Attempt 토큰을 재사용하지 않는다. A/B의 독립성은 유지한다.

5개 출입구는 rd_guide/rd_read/rd_check/rd_submit/rd_report다. managed는 현재 Attempt 권한으로 조회·검사·결과/결정요청 제출, assist는 인증된 프로젝트 범위에서 조회·검사·제보·새 목표 접수를 한다. 사용자 승인·취소·재개는 별도 사용자 API다. 스킬 공급기가 별도 완료 정책이나 큐를 갖지 않는다. 단순 도구 조회마다 새 Run을 만들지 않는다.

## 12. 실행 이력과 개선

첫 실제 Attempt부터 입력 원문/정제 참조, 계약·bundle·템플릿·schema 버전, 요청/실효 모델·effort·session, adapter 버전, 후보·CheckSpec, 결과·사용량·관측 한계를 연결한다. plan/snapshot 참조를 사용할 수 있으며 모든 값을 중복 컬럼으로 만들 필요는 없다. hash만 남기고 입력을 버리지 않되 비밀정보는 제외한다. provider 내부 상태까지 동일하게 재현할 수 있다고 주장하지 않는다.

P2에서 로컬 후보 OID를 Run에 연결하고, 원격 기능(I07/G2-R)을 사용할 때는 저장소 identity·PR identity/URL·head/base OID·관측 시각을 저장한다. 병합을 확인하면 실제 결과 OID·병합 방식·병합/관측 시각을 같은 Run의 Integration 기록에 연결한다. Run 테이블에 중복 저장할 필요는 없다. PR 없음·미병합·미확인은 구분하며 후보 OID를 병합 결과로 대신하지 않는다. P4는 이 연결을 출발점으로 접근 가능한 후속 커밋을 소급 조회할 수 있다. 과거 이력이 소실됐거나 접근 불가하면 관측 한계를 남기며 원인 확인 없이 결함으로 집계하지 않는다. P2에 상시 원격 감시를 추가하거나 로컬 전용 Run에 원격 조회를 강제하지 않는다.

관찰은 이미 확보하는 diff·기준 변경·알려진 자원 상태부터 기록한다. 미수집과 이상 없음을 구분하고 이상 신호·사용자 report를 Finding 후보로 연결한다. 원격 변화 상시 감시·호스트 전체 탐지·같은 파일의 후속 수정 자동 판정은 초기 필수가 아니다.

원인을 확인한 뒤 스킬, 모델/effort·작업 분할, 프로세스, 평가기·하네스, 요구 변경으로 나눈다. 스킬 결함이 확인된 경우 교정·승인을 선행한다. 모든 FAIL을 스킬 문제로 단정하지 않는다. 사후 수정도 바로 결함 통계에 넣지 않는다.

개선은 관련 실패·영향 회귀·총 비용을 비교하고 발행/적용을 분리한다. 모델 행동 변경은 필요한 사례 반복으로 변동성을 확인하되 전체 사례를 매번 돌리지 않는다. 평가기 개정은 자기 평가만으로 채택하지 않는다. 스킬 개정은 skills/에 한정하고 하네스/판정 변경은 control-change로 처리한다. 진행 중 Run의 버전 변경은 명시적 재계획이다.

## 13. 예산과 대기

Run·Step·Attempt의 호출 수·실행 시간·재시도·관측 가능한 토큰/금액을 관리한다. 분류·계획·교정·평가·내부 위임도 관측 범위에 따라 포함한다. unknown은 0이 아니며 종료 후 보고와 실시간 집행을 구분한다. 재분류·복구로 한도를 초기화하지 않는다.

필수 평가 비용과 종료/정리 시간을 남겨 둔다. 구현에 예산을 다 써서 평가를 생략하지 않는다. quota/사용자 대기 시간은 active execution 시간과 구분하지만 실패한 호출의 실제 비용은 남긴다. quota 재확인 횟수·Run 만료/수동 재개 정책은 유한하게 둔다. 자동 provider 전환도 계획·권한·예산 조건을 따른다.

비용 최적화는 불필요한 AI 분류·위임, 과도한 스킬 문맥, 같은 후보 중복 검사를 먼저 줄인다. Go/Rust 교체나 세션 resume의 절감 효과를 측정 없이 가정하지 않는다.

## 14. 구현 단계와 활성화

| 단계 | 구현 범위 | 완료 게이트 |
|---|---|---|
| P0 | 공통 타입·상태 전이·권한·공간/입력 계약 | G0: 모순 없는 계약과 반례 |
| P1 | SQLite·접수·claim·예산·권한·fake lifecycle·판정/증거 | G1: 중복/취소/unknown/증거 장애와 fake A/B 반례 |
| P2 | 첫 CLI·스킬/MCP·inquiry/quick·실제 검사/A/B | G2: 로컬 경량 경로. 원격 Sync/인수는 별도 G2-R |
| P3 | Blueprint·Gate 0·Slice/checkpoint·full·국소 복구 | G3: 일부 실패에서 전체를 다시 돌리지 않고 검증된 결과 도달 |
| P4 | 관련 사례 재생·스킬/하네스 개정·승인 발행 | G4: 출처·원인·버전·인수 연결 |
| P5 | 채팅·추가 어댑터·운영 지표 | G5: 채팅 요청·결정·취소·결과까지 연결 |

P1은 내부 Slice로 나눠 필요한 테이블만 만든다. 계약 확정 시점, 물리 도입 Slice, 인수 게이트를 [I01](harness-v2.4-implementation/01-storage.md)에 구분한다. 작은 중간 마일스톤은 가능하나 G1/G2의 완료 의미를 낮추지 않는다. 채팅과 개선은 후속 제품 범위이며 없애지 않는다.

Go 구현·새 runtime 검증, 기존 DB 이전, 운영 바이너리 전환은 별도 작업이다. 구형 활성 Run을 새 상태로 자동 재개하지 않는다. 현재 소스 scaffold 검증 통과가 제품 동작 검증은 아니다.

## 15. 보류 기능과 확장 조건

| 보류 | 현재 확보할 경계 | 추가할 근거 |
|---|---|---|
| 컨테이너·OS 격리·도구별 강제 훅 | 신뢰 전제·실행/관측/정리 포트 | 신뢰하지 않는 코드·고위험 업무·관측된 큰 손실 |
| Workspace 풀·자동 캐시/GC | identity/reservation/결과 보존 분리 | 준비 비용·디스크·다중 Run 요구 |
| 세션 resume·검증 캐시 | 실효 입력/세션·후보/검사 identity | 측정된 중복 비용과 호환성 검증 |
| 분산 큐·복잡한 공정성·범용 DAG | 영속 claim·역할 분류·단일 dispatcher | 실제 다중 호스트/자원 경합 |
| 자동 base_update·사후 수정 감지 | 명시적 대기/재개·후보 재검증·관찰 기록 | 통합 마찰·사용자 수정 자료 |
| 범용 플러그인·DSL·별도 checkpoint 엔진 | 실제 사용 포트·Step/판정 복구 참조 | 반복되는 구체 확장 요구 |
| 일반 외부 Operation·언어별 helper | 미지원 업무 거절·좁은 Git 계약 | 별도 멱등/관측/보상 계약과 실측 근거 |

큐 claim, 현재 Attempt, 종료 불명 시 공간 보류, 증거 실패 차단, 후보/판정 연결, 유한 재시도, 필수 정리는 보류하지 않는다. 장치를 추가하려고 사고를 반복해서 기다릴 필요도 없다. 위험·손실·복구 비용·마찰·관측 가능성을 함께 판단한다.

## 16. 현재 결정과 남은 구현 선택

확정된 현재 방향은 Go 통일, 커널 단일 권한, 작은 초기 동시성, committed HEAD 후보, 이력 보존형 자동 복구, fresh 기본 세션, 출처가 고정된 검사, 제한된 대기/재시도, 단계적 강화다. 재조정 리뷰의 선택지는 이 문서의 기본값으로 통합했고 과거안과 병렬로 선택하지 않는다.

남은 선택은 첫 CLI/모델·지원 OS, SQLite driver/내구성 설정, 프로젝트별 공간 방식·bootstrap·예산, Git 제공자·보호 브랜치·reporter다. 해당 구현 단위에서 선택하고 테스트 근거를 남긴다. 특정 dependency 버전·실제 인증/제공자 조건은 도입 시 확인한다. 설정 미확정은 무제한·성공 기본값이 아니다.

## 17. 필수 인수 시나리오

| ID | 상황 | 기대 결과 |
|---|---|---|
| T01 | 동일 요청/키가 같은 다른 본문 | 같은 Run/명시 충돌, 원문 보존 |
| T02 | 중복 claim·두 daemon·같은 공간 assist | 한 writer, 공통 실행권 |
| T03 | claim/spawn 직후 crash | 확인 전 중복 실행 없음 |
| T04 | submit 응답 대기 | receipt 먼저, 종료 회수와 상호 대기 없음 |
| T05 | 준비/실행/검증 중 취소·timeout | 새 작업 금지·종료/회수/정리 |
| T06 | 자식 생존·PID 재사용·종료 불명 | 공간 보류·늦은 결과 거부 |
| T07 | 필수/비필수 cleanup 실패 | 차단/warning 구분·사용자 파일 보존 |
| T08 | 검사 중 후보 소스·새 파일 변경 | 과거 후보 PASS로 완료하지 않음 |
| T09 | A/B 누락·오류·잘림·CRITICAL | 유효한 Fan-in 없이 진행 금지 |
| T10 | 파일 성공 DB 실패·증거 소실 | 완료 차단·고아/무결성 처리 |
| T11 | push한 진행 후 영역 복구·복구 중 crash | 새 복구 커밋·영향 밖 진전 보존·상태 재검증 |
| T12 | Sync 응답 유실·다른 원격 tip | 조회 확인·자동 force 없음 |
| T13 | 보호 브랜치 직접 push·필수 검사 누락 | 실제 서버 거절, 연결 전 보장 미활성 |
| T14 | PASS 후 head/base 변경·충돌 | 통합 대상 확인·같은 Run 수정/재검증 |
| T15 | worker PASS 주장·인수 기준 수정 | 고정 출처/계약/증거 없이 인수 금지 |
| T16 | 원격 호출 중 취소·응답 유실 | 기발송 결과 확인·새 발송 금지 |
| T17 | usage unknown·하위 비용·quota | 계측 한계·중복 방지·누적/유한 대기 |
| T18 | 미지원 workflow·어댑터·공간 접근 | 명시 오류/대기, 우회 성공 없음 |
| T19 | 결정 요청·답변/취소 경합 | 종료/보존 후 대기·유효 답만 같은 Run 재개 |
| T20 | dirty/no-op/암묵적 제출 | 자동 마무리 1회·조건 불충족/재실패 대기·재시작 한도 보존, exit 0만으로 PASS 금지 |
| T21 | 템플릿/실효 모델/신뢰 설정 변경 | 실행 입력 출처 추적·조용한 기준 교체 금지 |
| T22 | 보존 중 공간 재사용·bootstrap 실패 | 점유/결과 보존·캐시 범위·부분 정리 확인 |
| T23 | 완료 트리거 유실·중복·정리 중 재시작 | terminal과 후처리 원자 기록·부분 재개·완료 상태 분리 |
| T24 | 머지 후 worktree/branch 폐기·추가 변경·보존 실패 | 결과 보존·소유 확인·실제 부재·미머지/미보존 보호 |
| T25 | 컨테이너 소유/공유·엔진 불명 | provider 도입 시 전용 자원만 수거, 전역 prune 없음 |

실제 SQLite + fake로 제어 경계를, 임시 프로세스/Git/파일로 OS 경계를, 첫 CLI로 실제 출력/취소/계측을 검증한다. 서버 보호는 승인된 테스트 remote에서 따로 확인한다. 구조 테스트를 실제 격리/서버 보호로 보고하지 않는다.

## 18. 문서 운영과 강화 판단

기존 계약을 변경할 때 [구현 계획](HARNESS_FEEDBACK_IMPLEMENTATION.md)과 해당 Ixx·I11의 관련 인수 조건을 대조한다. 과거 문서는 설계 근거를 조사할 때만 읽고 거기서 추가 의무를 가져오지 않는다. 변경 시 정책 의미는 이 문서, 타입은 I00, 저장은 I01, 외부 계약은 I04를 함께 갱신한다.

총 인수 비용, 원인 확인된 재발/사후 수정, ERROR/INCONCLUSIVE, 국소 복구 손실, 정리/결정 대기, 중복 검증, 원격 인수 거절을 본다. 첫 통과율만 높아졌다고 개선으로 보지 않는다. 원하는 결과를 적정 비용으로 만들고 실패 시 어디서 멈추며 무엇을 다시 할지 설명할 수 있어야 한다.
