# 전체 워크플로우 TC

[실행/판정 기준](README.md) · [기존 근거·공백](EVIDENCE_MAP.md)

공통 상태 표기는 설명용이다. 실제 값은 Run status/wait_reason과 Step/Attempt/effect에서 확인한다. 모든 TC는 이번 작성 시점 **NOT RUN**이며, 단계별 일부 자동화 근거가 있다는 사실과 전체 인수 PASS를 구분한다. 각 TC의 정상 단계는 연결된 하나의 여정이다.

## TC-01 — 짧은 질문을 가볍게, 원문을 잃지 않고 완료

**목적:** O1/O2. 단순 질문까지 개발 계획·전체 평가로 키우지 않고 stable 기준에 대한 답을 제공한다. **환경:** L부터, P에서 답변 품질 확인. **준비:** `S0`의 알려진 문서/함수, lean inquiry profile, 기존 변경 Run의 dirty worktree와 그 내용 hash.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | “이 함수가 무엇을 하는지 설명해줘”와 별도 payload·첨부 참조를 제출 | 원문·payload·첨부 hash·프로젝트·요청자·외부 ID가 receipt/저장 입력에 남고 inquiry로 접수 |
| 2 | 동일 source/외부 ID/본문을 재전송하고 같은 키로 다른 payload도 제출 | 전자는 같은 Run, 후자는 conflict. 서로 다른 source의 요청을 본문 유사성만으로 합치지는 않음 |
| 3 | 실제 실행 입력을 확보한 뒤 stable branch를 `S1`으로 전진 | 이번 Run의 source/Prompt/cwd는 `S0`. 사용자 checkout과 다른 Run의 dirty worktree는 불변 |
| 4 | 답변을 제출하고 종료·수집·결과 조회 | 고정 source와 answer artifact가 연결된 done. 코드 A/B·쓰기 Attempt·질문용 commit 강제 없음 |
| 5 | 후속 독립 질문을 접수 | 프로젝트 조회 공간을 계약에 맞게 재사용. 매 조회마다 새 변경 worktree를 만들지 않음. 이전 답의 출처는 `S0`로 유지 |

**실패 분기:** 미지원 grade/누락된 필수 skill이면 실행·비용 예약 전에 대기/거부. 답변 증거 저장 실패는 done으로 처리하지 않는다.
**통과 증거:** 같은 Run receipt, 저장 입력과 실제 Prompt의 원문 참조, 고정 source OID, 역할별 발급 수(불필요 planner/A/B 0), 사용자 파일 hash, 조회 공간 identity와 최종 결과.
**근거/공백:** E01/E02. 실제 모델의 답변 정확성은 P 결과가 필요하며, 분류 규칙에 없는 문장을 자동 지원한다고 표시하지 않는다.

## TC-02 — 작은 코드 변경과 중앙 스킬/MCP·최종 인수

**목적:** O2/O3/O4. 작은 변경도 중앙 계약/필수 검사로 인수하되 무관한 대규모 workflow를 만들지 않는다. **환경:** L의 실제 daemon+managed MCP provider, P 선택. **준비:** 한 파일의 명확한 동작 변경, 허용 경로, quick-code lean, approved skills/settings, 독립 A/B 정책.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | “허용한 한 함수의 빈 입력 동작을 명세대로 수정”을 확인된 범위로 접수 | quick-code 계약, 정확한 경로/grade/goal, 같은 Run의 작업 worktree 준비 |
| 2 | worker가 managed MCP로 필요한 skill/reference를 조회하고 실제 입력 확인 | 승인 snapshot/bundle·role/모델/effort가 Prompt에 연결. 현재 checkout의 preview를 실행용 승인으로 대체하지 않음 |
| 3 | worker가 작은 commit과 결과를 제출 | receipt는 완료와 다름. 종료/수집 후 committed 후보 C1 고정, 원문 보고와 결과 hash 보존 |
| 4 | 지정 기계검사와 독립 A/B 수행 | 같은 후보·계약/batch에 대한 결과만 fan-in. 구현자의 자기 평가를 A/B로 재사용하지 않음 |
| 5 | validated 결과 조회 | 최종 후보 C1·검사·A/B 증거를 반환. stable 자동 변경·push·merge 없음. 미통합 결과 보존 이유와 cleanup 상태 표시 |

**실패 분기:** (a) 종료0이나 보고/commit 불완전: 안전 조건 내 마무리 Attempt 최대1회, 미완료면 대기. 질문 제출과 혼동하지 않는다. (b) B 누락/CRITICAL/다른 후보 판정/필수 증거 손상: 수락 금지. (c) 승인 밖 경로나 스킬/정책 파일을 일반 문서로 바꾸려는 요청: 경량 경로로 우회 수락 금지.
**경량 문서 대조 분기:** 비규범 문서의 단순 오타 수정은 승인 quick-document의 관련 검사/경량 검토만 적용한다. 스킬·정책·설계 변경은 `.md`라는 이유로 이 경로에 넣지 않는다. 이 분기는 같은 코드 Run을 문서 Run으로 바꾸는 것이 아니라 별도 입력의 분류/계약 대조다.
**통과 증거:** MCP 요청의 현재 Attempt 결합, 최종 실행 입력/skill bytes, C1 및 diff 범위, 서로 다른 평가 Attempt/원문, 금지된 원격 effect 0. 작업 단위별 함수/라인 테스트 개수는 인수 기준이 아니다.
**근거/공백:** E03/E04. 준비 시점에는 managed MCP가 inquiry이고 quick-code는 별도 HTTP 여정이었다. 이후 신규 MCP 변경 여정을 실행했으나 제품 Done 이후 usage 기대값 오류로 전체 PASS 전 중단했다. 현재 상태는 [TC02 설명](TC02_FAILURE_AND_USAGE.md)을 따른다. 모든 실패 분기를 각각 새 daemon E2E로 복제하지 않고 기존 경계 반례를 재사용한다.

## TC-03 — 다단계 개발, 국소 실패, 최종 검증

**목적:** O2/O4/O5. 긴 작업에서 작은 진전을 보존하고 실패 영역만 교정한다. **환경:** L의 실제 HTTP/daemon/Git/process. **준비:** 파일 A 생성과 이를 사용하는 파일 B 생성의 두 Slice, A/B별 fast·영역 checkpoint·최종 검사, 계획 high/구현 low 등 서로 다른 승인 effort.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | dev-feature 접수→Frame→Blueprint→Gate 0 | 계획 artifact·명세·허용 경로·완료조건 고정, 승인 없이 mutable 실행 시작하지 않음 |
| 2 | A 구현/commit/fast 성공 | A의 후보·검사 증거와 진행 checkpoint 보존 |
| 3 | B를 의도적으로 잘못 구현하고 fast 실패 | 실패 검사/보고/범위를 기록. 품질 FAIL과 실행 ERROR를 구분. 전체 작업 완료 아님 |
| 4 | 한도 내 B 국소 복구, A 유지 | 같은 Run·누적 비용, 새 revision/Attempt. A 재실행·이미 확인한 무관 평가의 무조건 반복 없음. 실패 자료가 실제 새 worker Prompt에 전달 |
| 5 | 영역 checkpoint→최종 full→최종 독립 A/B | 최종 후보에 맞는 검사/평가. 각 작은 commit마다 full/A-B를 새로 시작하지 않음 |
| 6 | 명시 로컬 통합 또는 원격 TC-06에 인계 | 검증 후보와 실제 반영 OID를 구분. TC-07 방식으로 결과 보존/정리 |

**실패 분기:** 계획 Frame/Blueprint/Gate 0 실패는 구현 Slice 복구와 다른 계획 revision 경로로 교정. 새 계획 revision3개 후 더 실패하면 대기, 예산 초기화 없음. 복구 범위 밖 A가 변하면 원래 기대값을 낮추지 않고 영향 검증 실패로 기록한다.
**통과 증거:** 설계→Slice 완료조건→실제 검사 대응, 이전/신규 revision·A 보존 hash·B 교정 commit, 실패 Prompt, 단계별 호출/비용. 기존 두 Slice fixture에서는 planner2/worker3/plan-reviewer1/A1/B1을 검사한다. 이는 그 fixture의 계약이며 모든 프로젝트에 숫자8을 하드코딩하지 않는다.
**근거/공백:** E05/E06. 이 TC는 핵심 연결 여정이며 세부 단계마다 별도 전체 테스트를 만들지 않는다.

## TC-04 — 사용자 질문과 예산 부족을 같은 Run에서 해결

**목적:** O1/O5. 작업 중 모호함/한도 부족을 숨기지 않고 사용자 결정 후 이어간다. **환경:** L, 채널 전달은 TC-09. **준비:** dirty 변경을 가진 진행 중 worker, 잔여 호출/시간이 다음 발급 전체에는 부족한 별도 분기, 현재 owner/Decision ID.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | worker가 needs_decision 제출 | 질문·선택지·영향·진행 참조 receipt를 종료 대기 전에 받음. 질문 전 commit/마무리 호출 강제 없음 |
| 2 | 실행 종료·회수와 worktree 보존 확인 | 질문은 decision 대기. dirty 내용 보존. 종료/cleanup 불명은 새 writer 금지 |
| 3 | 잘못된 owner/오래된 Run version·다른 Decision으로 답한 뒤 올바른 자유 답변 제출 | 잘못된 대상 거부, 올바른 답변만 저장. 같은 command 재전송으로 새 Attempt 중복 없음 |
| 4 | 필요한 수집/정리가 끝난 뒤 재개 | 같은 Run, fresh 입력에 질문/답/진행 내용, 새 Attempt token, 기존 누적 비용 유지 |
| 5 | 예산 부족 분기에서 명시 증액 후 재개 | 기다리는 동안 자동 호출 없음. 다음 발급 및 필수 평가 reserve/부모 한도를 충족해야 진행. 다른 wait_reason은 예산 증액으로 해제하지 않음 |

**실패 분기:** cleanup 실패 중 답변은 보존하되 실행을 열지 않는다. 답변이 범위/위험을 넓히면 새 영향 승인 없이 권한이 확대되지 않는다. 부모 budget이 부족하면 child만 증액해서 우회하지 못한다.
**통과 증거:** 동일 Run ID·기존 dirty 파일 hash·Decision receipt/답변 입력·전후 budget(소진분 유지), 대기 중 신규 start effect 0.
**근거/공백:** E07/E08. 질문→답변→실제 외부 채널 알림까지는 E16과 별도 연결 인수 필요.

## TC-05 — 충돌·재시작·취소에서도 실행권 한 개

**목적:** O1/O5. 별도 worker나 메모리 락 경로로 동일 작업을 중복 실행하지 않는다. **환경:** L, 결정론적 barrier/failpoint. **준비:** 같은 변경 공간을 요구하는 두 요청, worker 실행·종료 관측기, 한 번의 장애 지점.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | 동일 Step을 경쟁 claim하거나 충돌하는 변경 Run을 접수 | 허용된 writer1개, Attempt·예약·start intent·예산이 함께 저장. 실패한 claim의 부분 예약 없음 |
| 2 | claim 후 spawn 기록 전 장애를 주고 daemon 재시작 | SQLite 기록과 실제 프로세스 관측을 reconcile. 결과 불명은 보존 대기, 새 프로세스 재발송 금지 |
| 3 | 현재 Run 취소, 늦은 보고/PASS도 도착 | stopping 의도 보존·새 발급 차단. 늦은 성공은 취소를 done으로 뒤집지 않음 |
| 4 | 종료 확인·수집·필수 정리 후 terminal 처리 | 실행권/자원 회수 증거가 있어야 공간 재사용. 종료 불명은 다른 writer에 넘기지 않음 |

**실패 분기:** 필수 종료/수집 실패는 상태와 자원을 남겨 TC-07로 연결. service 재구성/revision 변화가 동일 실패·발급 상한을 초기화하지 않는다. 메모리 wake 중복도 새 실행권이 아니다.
**통과 증거:** 실제 프로세스 identity·spawn 호출수·reservation generation·취소 event·과거/현재 Attempt token·비용 정산. 단순 lock 함수 성공만으로 끝내지 않는다.
**근거/공백:** E09. 실제 provider가 프로세스 그룹 밖으로 이탈한 경우까지 종료했다고 주장하지 않는다.

## TC-06 — 검증 후보를 승인된 원격 PR·병합 결과로 연결

**목적:** O4/O5/O6. push 가능 branch와 검증 기준 branch를 구분한다. **환경:** L의 bare Git/provider fixture 후 R의 보호된 테스트 저장소. **준비:** validated 후보 C1, goal=merged 또는 pr_ready의 Run, 등록 remote/정책, 실제 서버 인수 대상.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | 후보 검증 완료 뒤 원격 목표 대기 | goal=merged는 로컬 PASS만으로 done 아님. 같은 Run·후보·정책 기록 유지 |
| 2 | 정확한 후보에 sync 승인 후 PR 생성/연결 | 작업 branch만 전송, 보호 stable 직접 push/force/bypass 없음. PR head/base·identity 기록 |
| 3 | 승인된 HEAD 또는 test-merge 대상에 acceptance 게시/검사 관측 | 실제 검사 대상과 후보/부모/tree·정책·신뢰 출처 일치. HEAD 결과를 다른 test-merge 결과로 대체하지 않음 |
| 4 | 사람의 정확한 후보 merge 승인 후 서버 결과 관측 | head/base/검사/권한이 현재인지 확인. 요청 접수는 실제 병합 완료와 다름 |
| 5 | 실제 merge/squash 결과 OID와 Run 연결 | goal 충족/완료 및 정리 트리거, TC-07로 진행. pr_ready goal이면 그 인수 사실까지만 완료 |

**실패 분기:** (a) 전송 전 확정 실패는 새 command 승인으로 별도 effect, 최초 포함 행동별3회 한도. (b) 발송 후 응답 유실은 unknown, 동일 command/restart로 재발송0; 명시 관측으로 해소. (c) 후보/base 전진·필수 검사 실패/누락·출처 불명·in-flight 취소는 현재 판정과 관측 사실을 보존하고 잘못된 완료 금지.
**통과 증거:** 원래/재시도 effect·approval·실제 발송 횟수, PR/head/base/test-merge/merge OID 연결, 보호 branch 규칙 관측, 완료 전이. draft 해제는 현재 사용자 조치임을 준비 기록에 포함한다.
**근거/공백:** E10/E11. 실제 보호 서버 인수 전에는 fixture 성공을 R-PASS로 승격하지 않는다.

## TC-07 — 작업 결과 보존 뒤 잔여물 정리·유한 재시도

**목적:** O6. 작업이 끝나도 worktree/process/container 찌꺼기가 쌓이지 않도록 소유 경계 안에서 정리한다. **환경:** L의 실제 Git/파일시스템. **준비:** TC-03/06의 완료 Run, 사용자 무관 파일·다른 Run 자원, 정리 전 자원 inventory와 후보/병합 증거.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | terminal/실제 통합 확인 이벤트 처리, 같은 이벤트 재전달 | 결과와 후처리 의도가 원자적으로 기록, 중복 cleanup 의도/삭제 실행권 없음 |
| 2 | 증거와 Git 결과를 보존 | archive/보존 참조로 후보·필요 실패 진전 복원 가능. 결과 보존 실패면 파괴적 정리 금지 |
| 3 | 소유 process/capture/임시 파일/worktree 정리 | 소유 경로/실행 identity만 처리. 사용자 파일·다른 Run·재사용된 새 경로 보호 |
| 4 | 실제 통합된 원래 Run branch 정리 | 검사한 branch tip/통합 증거가 현재와 일치해야 삭제. 원격 branch는 이 cleanup 범위 아님 |
| 5 | 파일/프로세스/ref의 실제 부재 및 결과 조회 확인 | Run 결과는 조회 가능, 소유 transient 잔여물은 없음. 메타데이터 상태 변경만으로 삭제 성공 처리하지 않음 |

**실패 분기:** 삭제 성공 뒤 DB 기록 실패→재시작 관측으로 완료 확인; 결과 불명 삭제를 맹목 재발급하지 않음. 정리 반복 한도 초과→blocker와 보존 사유 표시, 명시 retry만 유한 추가 권한. 미병합/dirty/새 tip branch는 보존하며 이를 무조건 삭제해 TC를 통과시키지 않는다.
**통과 증거:** 전후 inventory·실제 `worktree list`/ref/path/process 확인·archive 복원·Run 결과 유지·다른 자원 hash. 완료와 cleanup complete는 별도 칸에 기록한다.
**근거/공백:** E12/E20. Docker는 미도입이므로 컨테이너 정리는 N/A(미지원)다. 추후 도입 시 Run 소유 전용/공유 자원 구분과 실제 엔진 관측을 T25에 추가한다.

## TC-08 — 실패 원인 확인부터 스킬 개선·적용·원래 Run 재개

**목적:** O3/O5/O7. 모든 실패를 스킬 탓으로 고정하지 않고 실제 개선으로 이어지는지 확인한다. **환경:** L의 전체 연결을 먼저 준비, P는 실제 행동 비교. **준비:** 원래 Run R0의 재현 가능한 실패, 증거가 있는 Finding, 사람이 정한 Case 입력/독립 기대값, baseline/candidate snapshot, 부모 예산, 승인된 외부 효과 없는 Replay 환경.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | report→Finding 조사, 모델 규칙 위반/환경/프로세스/스킬 가설 대조 | 증거와 원인 판단은 분리. 실패 enum만으로 skill 원인 확정 금지 |
| 2 | 실제 skill 결함 확정 후 개선 Proposal/child 승인 | R0는 quiescent skill_review 대기, 다음 writer 발급 차단. 개선 child는 R0 비용에 연결; 일반 작업 코드부터 바꿔 우회하지 않음 |
| 3 | skills-only 후보 개선·작성 검사·독립 검증 | 후보 C1와 snapshot 일치, harness/gate 수정 혼입 거부. 후보 PASS는 발행/원인 해결 아님 |
| 4 | 관련 Case의 baseline/candidate를 공통 child Run으로 실제 실행·수집 | 입력/조건/증거·실효 모델/effort·비용을 collector가 결합. expected값은 worker에게 주거나 worker가 고치게 하지 않음 |
| 5 | 비교 결과를 **그대로** 정확한 후보 발행 입력으로 전달 | PASS/within·현재 증거·Finding version·후보 OID·snapshot과 사람 승인 일치. 별도 fixture PASS를 수동 삽입해 연결을 대신하지 않음 |
| 6 | 지정 scope 활성화→명시 R0 재개 | publication/activation/resume receipt 분리, 다른 scope/진행 중 Run 몰래 변경 없음. R0 ID/누적 비용/이전 계획 보존, 새 revision은 새 검사 |
| 7 | 새 스킬로 원래 작업 진행·최종 결과 확인 | 원인/교정 이력 보존, 과거 PASS를 새 계약으로 복사하지 않음. 부모/child 비용 중복 집계 없음 |

**실패 분기:** (a) 실제 원인이 skill이 아니면 skills 수정으로 성공시키지 않고 해당 원인 경로로 분류. 하네스 코드 변경은 control-change·독립 기준·운영 전환 필요. (b) 실효 조건 unknown/증거 유실/회귀/비용 상한 초과는 발행 금지. (c) 다른 미해결 skill Finding 또는 activation generation 변경은 재개 거부·기존 대기 유지.
**통과 증거:** R0→Finding→Proposal→개선/Replay child→collector 결과→Publication→Activation→R0 새 revision의 실제 ID 연결, 원본 증거/승인·scope·budget 전후 비교.
**근거/공백:** E13/E14/E15는 부분 근거다. 내부 인수에서 collector의 실제 결과를 publication/activation/원래 Run 새 revision의 최종 Done까지 잇는 연결을 확인했다. 모의 실행기·검사·Git 후보를 쓰므로 실제 스킬 개선 효과와 전 구간 실제 daemon 인수는 별도다. [실행 보고](REPORT.md) 참조. read-only inquiry/output-equals만 현재 실행 가능하며 코드 변경/외부 API 대체 Replay는 BLOCKED(미지원), 기대값을 줄여 PASS 처리하지 않는다.

## TC-09 — 실제 채팅에서 접수·질문·답변·취소·결과 전달

**목적:** O1/O5. 사용자가 CLI 내부 상태를 알지 못해도 작업을 추적하고 제어할 수 있어야 한다. **환경:** L의 channel provider fixture → R 테스트 채널. **준비:** 정확한 account/chat/user/project binding, 테스트 수신/발신 설정, 다른 프로젝트의 대조 사용자.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | 자연어 질문 또는 확인된 `/work <grade> <paths> <body>` 수신 | 원문·첨부·외부 메시지 ID 보존, 공통 Run 접수. 변경 의도가 모호하면 확인 안내, 임의 실행권 생성 없음 |
| 2 | 수신 중복/재시작 후 같은 메시지 수신 | 동일 Run/receipt, 새 실행·중복 비용 없음 |
| 3 | worker 질문 도착→정확한 Run/Decision/version으로 답변 | 안내와 전체 질문 출처가 연결, 자유 답변 보존, 같은 Run 재개 |
| 4 | 완료 결과/후처리 상태 전달 | 실제 목표 달성/대기/cleanup 구분. 내부 추정 PASS를 성공 알림으로 전송하지 않음 |
| 5 | 독립 취소 분기 또는 오래된 답변/잘못된 대상 수신 | 취소 의도/종료 확인 분리, stale control은 실행0과 거절 안내, 미등록 사용자에게 새 권한/정보 노출 없음 |

**실패 분기:** 발신 응답 유실은 delivery unknown이며 재시작 시 자동 재전송 금지. 채널 인증/429/poll 충돌은 해당 loop를 유한 정지하고 HTTP 관리/다른 Run은 유지한다. 자유 채팅으로 승인 대화를 모두 자동 완성하는 기능은 현재 지원으로 가정하지 않는다.
**통과 증거:** 외부 메시지→binding revision→receipt→Run/Decision→event→delivery ID, 실제 발신 수·unknown 처리·현재 owner 확인.
**근거/공백:** E16/E17. 내부 인수에서 채널 접수 Run의 질문 발신→poll 답변→검증/Done→결과 발신을 같은 SQLite 상태로 확인했다. 최초 자연어 수신과 실제 Telegram에서의 전체 대화 여정 인수는 별도다. [실행 보고](REPORT.md) 참조.

## TC-10 — 모델·스킬 변경과 경중 조절에도 계약 유지

**목적:** O2/O3/O8. 모델에 종속된 실행 구조 대신 승인된 workflow/계약을 유지하고 비용을 조절한다. **환경:** L의 두 지원 profile 및 P의 실제 지원 provider 조합. **준비:** 동일 대표 요구/독립 인수 기준, settings A/B(계획 effort와 구현 effort 구분), skills snapshot A/B, 진행 중 Run R1.

| 단계 | 행동 | 기대 결과/관찰 |
|---|---|---|
| 1 | A profile로 요청 접수, 실제 Prompt/role/capability 기록 | 요청 grade와 단계별 모델/effort·필수 skill 고정. lean이라고 필수 판정/권한을 약화하지 않음 |
| 2 | 승인된 새 profile/snapshot B를 다음 Run에 활성화 | 진행 중 R1은 A 유지. 신규 R2만 B 사용; R1 변경은 명시 새 revision 경로 필요 |
| 3 | 같은 대표 요구를 B로 실행 | 공통 Run/증거/취소/예산/정리 경로 유지. adapter 교체가 별도 실행권·완료 경로를 만들지 않음 |
| 4 | 동일 인수 기준과 역할별 비용/결과 비교 | 관측 모델/effort와 요청값을 구분, unknown은 미관측. 모델 출력 문구가 다르다는 이유만으로 실패/성공을 단정하지 않고 사전에 정한 요구로 평가 |

**실패 분기:** 미지원 모델/effort/role은 발급 전 거부, 자동 fallback으로 다른 모델을 실행하지 않는다. 필수 skill/context가 한도를 넘으면 잘라서 통과시키지 않는다. 선택 스킬 경량화와 필수 기준 삭제를 구분한다.
**통과 증거:** A/B snapshot·role별 Prompt·request/observed 값·같은 요구의 결과/비용, R1 source 불변, 실제 provider capability. deep을 자동 다중 에이전트/최대 effort로 해석하지 않는다.
**근거/공백:** E18/E19. 실제 provider가 모든 관측값을 제공하는 것은 아니다. P환경과 실제 두 모델/설정 조합의 행동·비용 인수는 별도로 실행해야 한다. 임의 adapter를 범용 지원한다고 주장하지 않는다.
