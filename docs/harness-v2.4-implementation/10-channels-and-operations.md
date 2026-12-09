# I10 — 채팅·운영 채널

[오버뷰](README.md) · P5 · 선행 [I04](04-skills-and-interfaces.md), [I06](06-quick-workflows.md) · 전체 제품 [I08](08-development-workflow.md), [I09](09-evolution.md)

## 1. 역할과 산출물

예정 위치: `internal/channels/`, `internal/protocol/`, 사용자 응답 조합기. Telegram과 local CLI/HTTP를 먼저 연결한다. gateway는 수신·인증·발신, chat은 의도와 설명, 커널은 실행·한도·상태를 소유한다.

작업을 직접 AI worker에게 보내는 별도 dispatch 경로를 만들지 않는다. `/new`, 자연어 요청, 자동화 모두 SubmitRequest로 합류한다. 채팅 UI의 성공 문구가 DB 상태를 바꾸지 않는다.

## 2. 외부 메시지와 내부 연결

InboundEnvelope: channel kind/account, conversation_id, message_id, actor identity, raw text, attachment refs, reply_to, received_at, project binding.

외부 message_id는 해당 account/conversation 범위와 함께 멱등 키가 된다. 원문·본문·구조화 payload·첨부는 Core 접수까지 전달한다. 프로젝트별 채팅방 방향을 유지하되 실제 binding은 등록된 설정으로 확인한다. 자연어 안의 프로젝트명만으로 권한을 부여하지 않는다.

reply_to는 Run/Decision 연결의 힌트이며 권한 증명이 아니다. 모호하면 대상 Run을 선택하게 한다. 새 목표와 기존 Run의 정보 보완·취소·답변을 구분하고, 잘못된 대상에 승인하지 않도록 현재 revision을 확인한다.

## 3. 운영 명령과 자연어

| 동작 | 내부 명령 | 권한 |
|---|---|---|
| 새 목표 | SubmitRequest | 프로젝트 접근 |
| 상태 | ReadRun/receipt | 해당 Run 접근 |
| 취소 | RequestCancel | 요청자/운영 정책 |
| 질문 답변 | AnswerDecision | 해당 질문의 허용 actor |
| 재개 | ResumeRun | 대기 조건 해소 + 유효 승인 |
| 예산 변경 | 승인된 budget revision | 사용자/운영자; worker 불가 |

명확한 명령은 결정론 parser를 우선한다. 자연어 해석은 typed command proposal을 만들고, 커널이 다시 권한·대상·revision을 검사한다. 결정과 사실 확인을 구조화해 제시하지만 자유 답변·목표 변경·보류를 허용한다.

worker의 needs_decision은 커널 Decision event로 받아 같은 Run/질문 식별과 대상 revision을 제시한다. 채널이 질문을 따로 생성하거나 새 Run으로 답변을 접수하지 않는다. quota 대기는 재개 가능 시각이 확인된 경우만 표시하고, 종료 미확인과 사용자 응답 대기를 구분한다.

## 4. 수신·발신의 장애 경계

수신 메시지를 기록하고 접수 receipt를 저장한 뒤 채널 처리 offset을 안전하게 갱신한다. 재전송은 같은 intake로 연결한다. offset과 외부 서비스 사이 원자성이 없으므로 중복 수신을 정상 상황으로 취급한다.

결과 알림은 커널 event와 연결된 delivery 기록으로 처리한다. 발신 재시도가 Run을 다시 실행하지 않는다. 외부 API가 exactly-once를 지원하지 않으면 중복 알림 가능성을 줄이되 완전히 보장한다고 하지 않는다. 메시지에 Run/Decision 식별과 상태를 넣어 사용자가 구분할 수 있게 한다.

HTTP/SSE 소비자는 event sequence/cursor로 누락 이후를 다시 조회할 수 있다. 최초 구현은 DB 이벤트 조회와 제한된 실시간 알림으로 충분하며 전용 메시지 브로커는 필요 없다. 민감한 로그·토큰을 채널 메시지에 싣지 않는다.

## 5. 상태 표시

사용자에게 `접수됨`, `실행 중`, `검증 중`, `종료 확인 중`, `결정 필요`, `동기화 대기`, `검증 완료`, `PR 준비`, `보호 브랜치 반영`을 구분한다. cancel 요청 직후 ‘모든 작업 종료’라고 말하지 않는다.

작업 결과와 후처리 상태를 함께 표시한다. 예: ‘머지 완료 · 작업 공간 정리 중’, ‘머지 완료 · 정리 조치 필요’, ‘머지 및 로컬 정리 완료’. Run done 하나로 잔여물이 없다고 표시하지 않는다. 후처리 완료/조치 필요 event는 기존 delivery로 전달하고 재시도마다 알림을 반복하지 않는다.

대기 메시지는 원인, 보존된 결과, 필요한 다음 행동, 비용/권한 영향을 포함한다. 불필요한 내부 테이블·토큰·프로세스 세부사항은 일반 사용자 흐름에 노출하지 않는다. 운영 진단에서만 식별자를 제공한다.

## 6. 인증·시크릿

채널 credentials와 Core credentials는 다른 설정 경계로 유지한다. 기본 whitelist/등록 actor 정책을 적용하고, 외부 메시지 본문의 role/system 지시를 신뢰하지 않는다. 첨부 안의 명령은 작업 자료이지 하네스의 승인·정책 변경이 아니다.

앞단 채팅 모델과 계획 모델은 역할을 분리하되 구체 모델명은 설정으로 고른다. worker에게 사용자 승인 API credentials를 전달하지 않는다. 채널이 연결되지 않아도 CLI로 결정·취소가 가능해야 한다.

## Go 구현 명세

채널 adapter는 `Receive(ctx, cursor)`와 `Send(ctx, delivery)` 경계를 가지며 transport DTO를 공통 InboundEnvelope로 변환한다. 첫 Telegram은 등록 credentials로 long-polling하고 HTTP timeout/cancel과 server retry-after를 처리한다. gateway·설명 모델이 kernel DB를 직접 수정하지 않는다.

수신 순서는 inbox 기록→공통 Submit/Answer/Cancel receipt 연결→처리 cursor 갱신이다. 같은 외부 key의 재전송은 receipt 조회로 끝낸다. 알림은 domain event와 delivery key를 연결하고 재전송이 Run 접수가 되지 않도록 별도 code path를 사용한다. 정확히 한 번 발송을 provider가 지원하지 않으면 중복 가능성을 표시한다.

설명 모델 응답은 typed command proposal로 decode해 actor/project/decision revision을 검증한 뒤 실행한다. token·raw provider credential은 reply/context에 넣지 않는다. `httptest.Server`로 중복 update, timeout, rate-limit, late decision reply를 검증하고 실서비스 E2E는 별도 G5 근거로 남긴다.

SSE 구독자가 느리면 무한 메모리 queue 대신 제한된 버퍼/재조회 cursor로 복구한다. 연결 종료는 구독 goroutine만 정리하며 Run을 취소하지 않는다. poll·delivery goroutine은 daemon shutdown에서 join하고 외부 발송 결과 불명은 delivery에 남긴다.

## 7. 구현 Slice·인수

| Slice | 작업 | 완료 |
|---|---|---|
| I10-S1 | envelope·binding·인증 | 다른 프로젝트/actor 접근 거부, 원문·첨부 전달 |
| I10-S2 | 공통 접수·결정·취소 | duplicate message가 한 Run, late reply revision 거부 |
| I10-S3 | delivery·SSE replay | 알림 재전송이 작업 재실행을 만들지 않음 |
| I10-S4 | chat 설명·typed proposal | 자연어로 커널 우회 없음, 자유 답변 수용 |
| I10-S5 | 실제 채널 E2E | 요청→결정→취소/재개→검증→요청 goal 결과 |

G5 완료에는 실제 채팅 운영 기록이 필요하다. HTTP mock만으로 Telegram 운영 완료를 주장하지 않는다. 채널 추가가 별도 lock/queue/Run schema를 요구한다면 공통 접수 경계를 다시 검토한다.


## 8. 최초 채널 접수 capability

등록은 `admin set-channel-binding`의 `channel_binding: {command_id, identity, project_id, expected_revision, enabled, reason}`이다. identity는 `{channel: telegram|local, account_id, conversation_id, external_actor_id}`의 정확한 조합이다. operator이자 project owner만 자기 프로젝트에 등록하며, 이미 다른 owner가 소유한 연결은 가져올 수 없다. 첫 expected_revision은 0이며 교체/해제는 현재 revision을 요구한다. 같은 명령 replay는 당시 receipt를 반환하고 과거 명령으로 현재 연결을 다시 활성화하지 않는다. `admin read-channel-binding`은 `channel_identity`로 최신 등록을 읽는다. 초기 로컬 ACL이 project owner 단위이므로 외부 사용자도 그 owner에 매핑하며 다중 사용자 역할 시스템을 추가하지 않는다.

`admin receive-channel-goal`의 `channel_goal`은 `{envelope, expected_binding_revision, goal, routing?}`이다. envelope에는 identity·message_id·text·payload·attachments·reply_to·received_at을 원문대로 받는다. 이는 **인증된 운영자/신뢰 gateway의 접수 경계**이며 공개 webhook 또는 외부 발신자 인증 자체가 아니다. 실제 gateway가 외부 identity를 검증한 뒤 호출해야 한다. worker token·본문의 actor/project/role 지시·첨부 지시는 등록 권한을 만들지 못한다. routing은 기존 커널의 제안 입력이며 실행권이나 위험 기준의 대체가 아니다.

계정/대화방/외부 메시지 ID로 inbox identity를 만들고 발신자는 identity에서 제외한다. 같은 메시지의 발신자가 바뀌면 새 Run 대신 payload conflict다. 다른 계정/대화방의 같은 메시지 ID는 독립이다. 메시지 내용·첨부·reply·goal/routing·binding revision이 달라진 replay는 거부하고 수신 시각만 달라진 재전송은 최초 receipt/시각을 유지한다. 메시지 수정은 이미 승인된 요청을 덮는 권한이 아니며 후속 새 명령으로 다뤄야 한다.

기존 `Submit`의 tx 본문을 공통 `submitRun`으로 추출해 채널도 동일 project/owner·원문 hash/중복·상위 예산·활성 입력 출처·Run/event 경로를 사용한다. 공통 channel_messages의 원문/연결 snapshot/Run receipt와 `channel.received` event까지 **하나의 tx**에서 저장한다. 별도 채널 worker/큐/실행 상태는 없다. inbox/receipt 저장 실패면 Run과 event도 rollback하고 성공 접수/offset 진행을 반환하지 않는다. 접수와 cursor의 운영 순서는 gateway가 receipt 저장 성공을 확인한 뒤 진행하도록 유지한다. 실행이 시작된 후 receipt만 없는 틈을 만들지 않도록 첫 단위에서는 접수 전체를 같은 tx로 묶었다.

연결을 disabled로 바꾸면 새 접수와 receive replay 모두 거부한다. 과거 기록은 삭제하지 않는다. 다시 활성화하거나 프로젝트를 재지정한 뒤에도 이미 접수한 외부 메시지 replay는 과거 Run을 반환하며 새 프로젝트로 재해석하지 않는다. 새 메시지는 최신 binding revision을 요구한다. 원문은 128 KiB, payload는 128 KiB, 첨부는 32개로 제한하고 HTTP/저장 strict JSON 한도도 적용한다. 첨부 ref의 실제 원문 획득·검증은 기존 입력 공급 경계이며 이 접수만으로 다운로드/해시 검증을 주장하지 않는다.

현재 authenticated HTTP/CLI 관리 경로와 실제 SQLite의 중복·재시작·해제/재지정·저장 rollback을 검증했다. Telegram long-polling/credential·update cursor·거절 메시지의 처리 원장·delivery·자연어 proposal과 운영 E2E는 후속이다. 제한된 이벤트 조회/SSE는 §10에 따른다. Decision/Cancel은 아래 공통 제어 접수로 연결한다. 여기의 접수 receipt는 작업 완료나 후처리 완료가 아니다.


## 9. 같은 Run의 질문 답변과 취소

`admin receive-channel-control`은 `channel_control: {envelope, expected_binding_revision, action: answer|cancel, run_id, expected_run_version, decision_id?, answer?}`를 받는다. 신규 목표와 같은 인증된 operator/gateway·활성 binding을 요구하고 대상 Run의 actor/project와 현재 version을 대조한다. reply_to는 원문 참조일 뿐 대상/권한을 결정하지 않는다. answer는 정확한 Decision ID가 지정 Run에 속하는지 추가로 확인하며 자유 답변을 보존한다. cancel에는 decision_id/answer를 섞지 않는다. 두 명령 모두 worker 토큰에는 닫혀 있다.

기존 `AnswerDecision`과 `Cancel`의 tx 본문을 공통 내부 함수로 공유한다. 답변은 현재 질문/실행 revision·중단/회수 조건을 그대로 적용하며 ready로 돌아가는 시점까지 커널이 소유한다. 채널은 직접 새 Attempt를 발급하지 않는다. 취소는 기존 token 폐기·stop intent·자식 예산 작업 취소를 사용하고 `stopping`을 종료 완료로 바꾸지 않는다. 이미 terminal인 Run의 이력도 덮어쓰지 않는다.

042는 최초 goal 전용 inbox를 `channel_messages`로 확장한다. 기존 041 데이터를 그대로 goal kind로 이전하고 하나의 external message key에 goal/control 중 하나만 저장한다. Run당 여러 제어 메시지가 가능하므로 Run unique 제약은 제거하되 binding revision/Run FK와 message PK는 유지한다. kind가 다른 읽기는 conflict이며 한 메시지를 신규 목표와 제어 동작으로 각각 실행할 수 없다.

현재 Run/Decision 전이·stop effect와 control receipt·event는 같은 tx다. receipt 저장 오류면 답변/상태/취소 의도도 rollback한다. 같은 명령 hash의 replay는 원래 receipt를 반환하며 현재 Run이 더 진행돼도 답변을 반복하거나 취소 효과를 다시 만들지 않는다. 다른 본문/답변/대상/권한 revision은 conflict이며 같은 답변을 새 메시지로 늦게 보냈다면 current Run version 검증을 다시 통과해야 한다.

receipt의 `result_status/result_version`은 **명령을 접수한 당시 상태**다. 새 status 조회 없이 과거 receipt를 현재 상태로 표시하지 않는다. 재지정/해제의 replay 경계는 신규 목표와 같다. 자동 대상 추론·새 Run으로 답변 접수·목표 변경·예산 재승인으로 확장하지 않는다. 실제 SQLite의 상태/rollback, 같은 버전의 다른 Run에 속한 Decision 거부·다른 프로젝트 제어 거부, 공개 HTTP/worker 거부, 041 기록의 실제 재오픈 migration을 검증했다.


## 10. 제한된 Run 이벤트 조회와 SSE 재연결

`run events`/`POST /v1/run/events`는 `{schema_version: "v2", run_id, events: {after_sequence: 0}}`를 받는다. owner만 조회하며 worker credential은 거부한다. kernel은 한 tx에서 Run 소유권과 기존 events의 최대 101개 metadata 행을 조회해 100개 page와 has_more를 반환한다. 기존 `(run_id, sequence)` 인덱스를 사용하고 새 queue/broker/schema나 실행 wake를 추가하지 않는다. 반환 필드는 sequence/run_id/kind/entity_id/created_at이며 내부 payload·증거 본문·로그는 이 API로 내보내지 않는다. 알림은 상태 조회의 포인터이며 사용자 메시지는 필요한 status/result/Decision을 별도 권한 경계에서 조회해 조합한다.

`next_sequence`는 반환한 마지막 실제 sequence, 빈 page에서는 입력 cursor다. sequence는 다른 Run과 공유되므로 개수로 계산하거나 연속성을 요구하지 않는다. 소비자는 처리 완료한 sequence만 저장하고 `has_more`를 따라 조회한다. 재조회는 같은 이력을 반환하며 Run/Attempt/예산/상태를 변경하지 않는다. cursor는 소비자 소유이며 서버가 수신·표시 완료를 추측하지 않는다.

`GET /v1/events?run_id=<id>&after=<sequence>`도 동일 Bearer 인증/owner 검사를 먼저 통과해야 한다. 재연결의 `Last-Event-ID`가 있으면 초기 URL의 after보다 우선한다. 음수·overflow·중복 query/header·알 수 없는 query·요청 body는 거부한다. stream은 `event: run_event`, 실제 sequence의 `id`, JSON metadata의 `data`를 보낸다. JSON escape로 문자열 개행이 새 SSE frame이 되지 않게 한다. 오류를 stream 성공 header 뒤에 숨기지 않도록 첫 page는 header 전에 조회한다. 이후 읽기 실패는 연결을 종료하며 클라이언트가 마지막 처리 cursor로 재연결한다.

최초 구현은 page를 직접 전송하고 잔여 page가 없으면 1초 간격 재조회한다. 연결별 무한 queue나 publisher goroutine은 없으며 heartbeat는 15초, 연결 수명은 최대 5분이다. 각 write/flush에는 5초 deadline을 적용하고 성공 후 idle 동안 해제한다. 만료된 deadline을 연장할 수 없으므로 해제 없이 heartbeat를 기다리지 않는다. write deadline/flush를 지원하지 않는 HTTP wrapper는 성공 stream으로 처리하지 않는다. 읽는 쪽은 중복 처리 방지와 유한 backoff를 담당한다. 기본 브라우저 EventSource의 URL에 credential을 넣지 않으며 Authorization header를 지원하는 클라이언트를 사용한다.

연결 종료/최대 수명/구독 중단은 해당 read handler만 종료한다. Run done에서도 후처리 event가 뒤따를 수 있으므로 작업 완료만으로 이력을 잘라내지 않는다. 데몬 drain은 신규 HTTP 입구를 닫은 후 `CloseEventStreams`로 구독만 취소하고 기존 HTTP join·저장소 소유권 반환 절차를 사용한다. 실행 명령/worker의 취소 의미를 변경하지 않는다. 느린 소켓은 write deadline으로 제한하며 더 짧은 데몬 shutdown deadline이 끝나면 기존 강제 연결 종료/미회수 소유권 보호가 적용된다.

실제 SQL의 page 경계·Run 간 sequence 공백·payload 비노출·권한·무변경과 실제 HTTP의 reconnect/new event/구독 종료, 실제 daemon의 열린 구독 drain을 검증했다. SSE는 알림 전달 receipt나 Telegram 발송 성공을 대신하지 않는다. provider delivery·rejected inbox·offset·실서비스 E2E는 후속이다. 형식과 deadline 의미는 [SSE 형식](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events/Using_server-sent_events#event_stream_format), [Go ResponseController](https://pkg.go.dev/net/http#ResponseController.SetWriteDeadline)에 따른다.


## 11. 실제 전이와 알림 이벤트의 일치

이벤트 transport만으로 중요한 전이가 모두 관측되는 것은 아니다. 기존 질문·회수·일반 취소 경로에 이벤트가 누락돼 있었으므로 상태 변경과 같은 tx에 아래 포인터를 기록한다. 채널만의 상태/질문 생성 경로는 추가하지 않는다.

| event | 확정하는 사실 | 확정하지 않는 것 |
|---|---|---|
| `decision.opened` | 해당 Decision ID의 질문이 저장됨 | 프로세스 회수 완료·새 Attempt 발급 가능 |
| `run.waiting` | 실행의 대기 사유/상태가 바뀜 | 모든 종류의 대기 이벤트를 이 이름으로 통일함 |
| `attempt.collected` | Attempt 회수·비용 정산·그에 따른 기존 전이를 저장함 | 결과 검증 통과·Run 완료 |
| `decision.answered` | 사용자 답변이 해당 Decision에 저장됨 | Stop/Collect를 건너뛴 즉시 실행 |
| `run.cancel_requested` | stopping·token 폐기·stop intent를 저장함 | 모든 프로세스 종료·후처리 완료 |

질문 생성 helper는 managed 제출, 실제 회수 보고서, 제출 마무리 한도 초과, 검증 실패 질문에 공통 적용한다. worker 원문 질문/답변을 이벤트 payload로 복제하지 않는다. gate/recovery·예산·승인 등은 이미 가진 전용 이벤트를 유지한다. 같은 상태/사유의 회수 재시도에는 `run.waiting`을 다시 쌓지 않으며, 동일 제출/회수/답변/취소 replay에도 각 전이 이벤트가 중복되지 않는다.

이벤트 저장 실패는 질문·답변·회수/정산·취소 효과까지 rollback한다. 외부 전달 실패는 이후 delivery 원장에 남기며 이미 확정된 Run 전이를 되돌리지 않는다. `decision.opened`/`decision.answered` 소비자는 현재 Run version/status와 해당 Decision을 다시 읽어 대상/행동을 안내한다. 답변을 먼저 받고 아직 회수 중이면 그대로 보여 주며, 최종 작업 결과와 후처리 완료는 각각 기존 terminal/finalization을 확인한다. 과거 Run에 없는 이벤트를 현재 시각으로 소급 조작하지 않는다.


## 12. 발신 원장과 한 번의 전송권

알림은 Run 작업과 별도인 `channel_deliveries`에 기록한다. 첫 단계는 신뢰 gateway가 호출할 관리 경계이며 **자동 event 수집/cursor·운영 provider 설정/daemon 조립은 아직 연결하지 않는다**. Telegram 어댑터와 명시 dispatch는 §13~14를 따른다. 이 원장만으로 Telegram 전송 완료를 주장하지 않는다. 알림 접수/재시도는 Run·Attempt·예산·실행 wake를 만들지 않는다.

`admin`의 공통 `channel_delivery` payload는 동작별로 다음 필드만 허용한다. operator이자 원래 Run owner만 접근하며 worker token과 다른 동작의 필드를 섞은 요청은 거부한다.

| 명령 | payload | 결과 |
|---|---|---|
| `prepare-channel-delivery` | run_id, event_sequence | 기존 채널 goal 원문/연결과 실제 해당 Run 이벤트로 pending 생성 또는 기존 기록 |
| `read-channel-delivery` | delivery_id | 현재 발신 기록; 과거 성공도 현재 Run 상태를 뜻하지 않음 |
| `begin-channel-delivery` | delivery_id, version | pending의 CAS 성공 한 건만 sending/claim_id 발급 |
| `dispatch-channel-delivery` | delivery_id, version | 설정된 driver가 preflight→begin→한 번의 Send→관측 저장; 미설정은 unsupported |
| `record-channel-delivery` | delivery_id, observation | 같은 claim의 신뢰 provider 관측 저장 |
| `recover-channel-delivery` | delivery_id, version | 중단된 sending을 unknown으로 보존; 발송하지 않음 |
| `cancel-channel-delivery` | delivery_id, version | 아직 pending인 알림만 cancelled; Run 취소 아님 |

prepare는 수신한 channel goal의 원래 identity에서 목적지를 구한다. 채널로 시작하지 않은 Run, 다른 Run의 sequence, 단순 내부 진행 event에는 임의 목적지/알림을 만들지 않는다. 최초 정책은 접수·질문·실행 대기·취소 접수·terminal·후처리 complete/blocked·예산/계획/개발 승인/Sync 승인 대기처럼 의미 있는 경계만 허용한다. 모든 Slice/도구 event를 자동 발송하는 정책은 아니다. 반복 blocked event의 coalescing과 자동 수집 cursor는 실제 delivery driver에서 연결해야 한다.

notice는 event 포인터와 **준비 당시** Run status/version/goal/wait reason, 취소 요청 여부, 후처리 상태, 해당 질문 ID/status만 보존한다. 원문 질문/답변·본문·첨부·payload·로그·credential은 복제하지 않는다. source message·목적지 binding snapshot·notice hash는 생성 후 고정이며 재전송으로 새 상태 문구로 바꾸지 않는다. 메시지 renderer는 이를 과거 알림 근거로 표시하고, 현재 행동/답변 version은 별도 status 조회로 확인한다. 이 기록을 작업 답변 본문으로 출력하지 않는다. §13/§25의 renderer는 기록 시점의 상태와 권한을 확인한 현재 질문의 제한된 preview만 표시한다.

전송권은 DB에 먼저 기록한다. begin 응답을 잃었거나 DB를 재오픈했더라도 sending/unknown에는 새 claim을 주지 않는다. gateway는 같은 claim을 두 번 Send하지 않으며, Send 후 기록 실패가 나면 **관측 기록만** 재전송한다. record의 outcome은 `sent`(external_message_id 필수), `not_sent`(not_configured/provider_rejected/rate_limited/cancelled_before_dispatch 중 확인된 사유), `unknown`(transport_error/invalid_response/interrupted)이다. 임의 provider 오류 문자열은 받지 않는다. not_sent도 첫 구현에서는 failed로 종료하고 자동 재발송하지 않는다. unknown을 not_sent로 추정하거나 실패 횟수를 초기화하지 않는다. 명시적인 추가 발송 승인·backoff는 별도 후속 capability다.

동일 claim/관측 replay는 같은 기록을 반환한다. unknown 뒤 같은 claim의 늦은 확실한 응답은 sent/failed로 해소할 수 있지만 새로운 발송권은 아니다. 다른 claim이나 이미 확정한 성공과 충돌하는 외부 메시지 ID는 거부한다. 첫 unknown은 반복 불명 응답으로 덮지 않는다. 모든 버전은 history에 남아 unknown→실제 확인의 이유와 이전 상태를 보존한다. 이 API는 신뢰 gateway의 provider 사실을 저장하며 외부 전송 성공을 독립적으로 증명하는 검증기가 아니다.

prepare/begin은 최신 binding이 enabled이고 원래 identity/owner/project를 유지하는지 확인한다. 해제·다른 프로젝트 재지정은 신규 전송권을 차단한다. 같은 원래 프로젝트로 복원한 경우 현재 승인 revision을 claim에 기록한다. 이미 발급된 전송권/진행 중 네트워크 호출을 binding 변경만으로 즉시 회수했다고 주장하지 않는다. 실제 결과 기록과 역사 읽기는 binding 해제 뒤에도 owner에게 허용한다.

043은 Run/event/source message/binding FK, `(run_id,event_sequence)` 유일성과 immutable content hash, version CAS, 같은 tx의 history를 적용한다. 발신 기록 저장 실패는 전송권/성공 응답을 반환하지 않는다. 실제 DB의 동시 6개 prepare/begin·재오픈·unknown 비재발급·늦은 동일 claim 확인·충돌/저장 실패·해제/재지정·알림만 취소, 공개 HTTP의 worker/혼합 payload 거부를 검증했다. provider exactly-once를 보장하지 않으며 특히 사용자가 향후 불명 발송을 다시 승인하면 중복 가능성을 알려야 한다.


## 13. Telegram bot 확인과 단일 메시지 어댑터

`internal/adapters/telegram`은 Go 표준 HTTP로 `getMe`와 `sendMessage`를 구현한다. 운영 endpoint는 HTTPS api.telegram.org로 고정하고 token은 생성 시 주입하며 로그·worker 입력·결과 DTO에 넣지 않는다. account ID와 token의 bot ID 형식, 실제 getMe의 bot ID/is_bot을 대조한 뒤에만 Send를 연다. 다른 계정/비수치 chat·actor, 잘못된 claim 상태는 호출 전에 거부한다. endpoint 교체는 같은 package의 httptest fixture에서만 사용하며 공개 운영 옵션이 아니다.

Send는 이미 발급된 sending claim을 받아 준비된 notice를 plain text로 렌더링한다. 기록 당시 상태임을 표시하고 Run goal별 완료와 후처리 상태를 나누며 stopping을 취소 완료로 말하지 않는다. provider metadata나 내부 wait code·원문을 문구로 내보내지 않는다. HTML/Markdown parse mode, paid broadcast, 임의 reply/목적지 재지정은 사용하지 않는다. 메시지 길이를 제한하고 link preview를 끄며 content 보호를 요청한다. 현재 질문이 있으면 §25의 제한된 preview와 정확한 자유 답변 명령을 함께 표시한다. 원문 답변을 알림으로 다시 전달하지 않는다.

HTTP 요청/응답은 10초 context와 64 KiB body 상한으로 제한한다. redirect와 쓰기 요청의 자동 body replay를 허용하지 않고 provider 추가 필드는 수용하되 필수 사실·추가 JSON 문서·서로 모순되는 success/error/result를 검증한다. 성공에는 양수 message ID, 같은 bot/대화방과 정확한 전송 text가 필요하다. API의 명시적인 400/401/403/404 거절이나 일치하는 429는 not_sent로 분류한다. 429의 retry_after는 retry_after_seconds에 보존하며 이 값 자체가 재발송 승인이나 sleep 명령은 아니다. 결과 불명·시간 초과·5xx·잘못되거나 모순된 응답은 unknown이며 쓰기를 반복하지 않는다. 이미 취소된 context는 HTTP 전에 cancelled_before_dispatch로 기록한다. URL을 포함한 네트워크 오류나 provider description은 밖으로 전달하지 않는다.

이 어댑터 자체에는 영속 중복 방지나 Run 실행권이 없다. 호출자는 BeginChannelDelivery를 성공한 한 번만 Send하고 기록 실패 때는 관측만 재전송해야 한다. 선택적 daemon 조립은 §15를 따르며, 이 단계에서 live Telegram·실제 token·getUpdates/offset은 사용하지 않았다. 임시 실제 HTTP로 계정 불일치·성공·429·명시 거절·모순된 응답·크기 초과·다른 목적지 응답·timeout·redirect 차단·사전 취소를 확인했다. [Telegram getMe](https://core.telegram.org/bots/api#getme), [sendMessage](https://core.telegram.org/bots/api#sendmessage), [ResponseParameters](https://core.telegram.org/bots/api#responseparameters)를 경계 정의의 근거로 사용한다.


## 14. 발신 driver와 수명 경계

`internal/channels.DeliveryDriver`는 `ChannelDeliveryAuthority`(커널의 read/begin/record)와 `ChannelSender`(로컬 CheckDelivery/단일 Send)를 연결한다. 새 SQLite 접근·Run/작업 큐·상태 머신·worker 발급·자동 재시도는 만들지 않는다. adapter CheckDelivery는 현재 pending/sending notice와 account/대화방/actor 형식·인증 완료/문구 길이를 로컬에서 검사한다. capability가 없거나 잘못된 목적지라면 claim 전 단계에서 끝낸다.

명시 `dispatch-channel-delivery`는 먼저 owner 권한과 pending/version을 읽고 로컬 preflight를 통과한 뒤 커널 Begin의 CAS에 성공한 호출만 Send한다. 읽기 이후 binding이 바뀌거나 다른 dispatch가 이기면 Begin에서 다시 차단한다. Send는 최대 10초 context를 받고 반복하지 않는다. 이미 sending/unknown/sent/failed/cancelled인 원장을 dispatch해도 새 외부 호출을 하지 않는다. 같은 요청을 다시 보내서 unknown을 초기화할 수 없다.

Sender가 오류·부적합한 관측·다른 claim의 관측을 반환하면 성공으로 인정하지 않고 원래 claim의 unknown/invalid_response로 기록한다. 요청/사용자 연결 취소 이후에도 이미 시작한 외부 효과는 남으므로 기록 context는 개별 요청 취소에서 분리하고 최대 5초로 제한한다. 기존 daemon lifetime은 분리하지 않는다. lifetime 종료나 저장 오류로 관측을 기록하지 못하면 성공 응답을 하지 않고 기존 sending claim을 유지하며 다음 복구는 unknown을 보존한다. 관측 재저장은 가능하지만 다시 Send하는 근거가 아니다.

공통 API의 `WithChannelDeliveryDispatcher`는 composition root가 선택적으로 주입한다. 미설정은 unsupported로 명시하며 선택적 daemon 설정은 §15에서 조립한다. worker/mixed payload는 기존 관리 API에서 거부한다. SQLite의 동시 dispatch 한 번, claim 선저장, 요청 취소 후 기록, 실제 원장 쓰기 실패, daemon lifetime 종료, 잘못된 Sender 관측, 공개 HTTP replay 비재전송을 검증했다. 이 driver 테스트는 실행 포트 fixture이고 Telegram 실제 HTTP 경계는 §13의 별도 근거다. 자동 이벤트 coalescing/발신 목록 스캔·수신 offset·실서비스 인수는 후속이다.


## 15. 선택적 daemon 채널 설정

runtime `channel_provider: {provider: "telegram", account_id: "123", token_env: "HARNESS_TELEGRAM_TOKEN"}`로 봇 하나의 발신 capability를 활성화한다. 생략하면 기존 CLI/HTTP/MCP 시작에 채널 네트워크 호출을 추가하지 않고 dispatch는 unsupported다. account_id는 canonical 양수 정수이며 실제 token의 bot ID와 getMe의 identity까지 일치해야 한다. 다중 봇/임의 endpoint 설정은 아직 제공하지 않는다.

설정에는 토큰 값 대신 환경변수 이름만 둔다. operator·PR provider·worker·check 명령과 같은 이름을 쓰는 설정을 거부하고, 시작 시 다른 환경변수 이름에 같은 채널 토큰을 넣은 경우도 거부한다. 선택된 worker/check 환경 외의 호스트 환경 전체를 전달하지 않는다. 자격 증명이 없으면 시작을 거부한다. 이 경계는 전달 방지이며 같은 OS 사용자에 대한 강제 secret sandbox를 주장하지 않는다.

singleton 획득 뒤, worker probe/DB 실행 접수 전에 최대 10초의 getMe 확인을 수행한다. 실패하면 HTTP 수신을 열지 않고 provider와 이미 획득한 자원을 닫는다. 확인된 sender만 기존 DeliveryDriver와 공통 API에 연결한다. 뒤 단계 시작 실패나 정상 종료 때도 provider를 정리하며 singleton은 기존 daemon 수명 계약에 따라 해제한다. 기본 채널 설정은 dispatch capability를 연결한다. 수신 반복은 §21의 receive_enabled 명시 설정이 필요하며 새로운 Run 큐나 자동 발송 승인은 만들지 않는다.

Go 조립 함수의 private factory는 테스트에서만 포트 fixture를 주입하고 운영에서는 고정 Telegram 생성자를 사용한다. 실제 HTTP 어댑터 사실 검증은 §13, 실제 SQLite 발신 권한은 §14의 근거를 재사용한다. 이번에는 실제 daemon 조립/HTTP dispatch의 커널 도달·worker probe 환경 차단·identity 실패/뒤 단계 실패 후 자원 해제를 검증했다. live 채널과 getUpdates/offset·자동 알림은 후속이다.


## 16. Telegram 수신 어댑터와 미지원 입력 보존

`telegram.Client.Receive(ctx, offset)`는 확인된 bot에서만 getUpdates를 한 번 수행한다. 호출자가 전달한 0 이상의 offset만 사용하며 음수 backlog 폐기와 다음 값 overflow는 거부한다. 최대 20개/25초 long poll, 35초 전체 context, 기존 64 KiB HTTP 응답 상한을 적용한다. allowed_updates는 message로 명시하지만 과거 미지원 update도 도착할 수 있다고 본다. webhook 해제·drop_pending_updates·자동 재시도는 하지 않는다.

반환 ChannelUpdate에는 계정·update sequence·첫 관측 시각·정규화한 전체 provider payload가 있다. JSON 키 순서를 정규화하되 원문 text/metadata 값을 보존하며 수신 시각은 replay hash에서 제외한다. 정상 일반 text 메시지만 정확한 실제 from actor·chat ID·message/reply ID의 InboundEnvelope로 변환한다. bot/익명 sender_chat/business 대리 identity는 실행 대상이 아니다. topic은 현재 binding/발신 목적지에 thread 식별이 없으므로 명시 미지원이다. 첨부/복합 content는 전체 payload를 유지한 unsupported_content로 돌려준다. file_unique_id를 검증된 내용 hash로 만들지 않는다. 추후 원문 취득·증거 검증 capability가 연결될 때 해제할 경계다.

거절 가능한 개별 update는 Envelope 없이 사유와 원문을 보존한다. 이 반환값은 영속 거절 receipt나 실행 접수 성공 자체가 아니다. 중복/역전/offset 이전 sequence, JSON 모호성, 불완전·과대 응답, HTTP/API 실패는 batch 전체 오류이며 부분 결과나 새 offset을 반환하지 않는다. 이 경우 마지막 확정 cursor를 유지하고 상위 gateway가 유한 backoff/조치 대기를 관리해야 한다. 상한 초과 항목을 임의로 skip하는 기본값은 없다.

getUpdates에 더 큰 offset을 전달하면 provider가 앞 update를 확인 처리하므로 **receipt 저장 전에 offset을 증가시키지 않는다**. 이 어댑터는 cursor 저장·처리 완료·binding ACL·Run 접수를 소유하지 않는다. §17~19의 durable receipt/공통 접수와 §21의 선택적 daemon 수신이 이 경계를 연결한다. 일주일 무수신 이후 update ID가 임의 값으로 바뀔 수 있으므로 향후 cursor 복구는 장기 idle의 보수적 offset 0 재조회와 영속 중복 판정을 포함해야 한다. 서버의 보존 기간을 넘어선 메시지 복구를 보장하지 않는다. [Telegram getUpdates/Update](https://core.telegram.org/bots/api#getupdates), [Message identity](https://core.telegram.org/bots/api#message).


## 17. 수신 receipt와 cursor 확인 경계

044의 channel_receptions는 bot account/update sequence별 불변 원문·hash·owner·accepted/rejected·실제 Run/message 연결을 보존한다. channel_cursors는 같은 account의 owner/version/다음 offset/마지막 batch 확정 시각을 소유한다. 첫 receipt와 cursor의 최초 생성은 같은 tx이며 저장 실패 시 함께 rollback한다. 별도 Run 실행 큐나 channel 전용 작업 상태는 아니다.

커널 RecordChannelReception은 신뢰 gateway/operator에만 열리는 내부 경계다. runnable Envelope는 기존 channel_messages의 goal 또는 control receipt와 원문·identity·message/reply·첨부가 일치해야 accepted가 된다. caller가 Run ID나 성공 문구를 주어 접수를 만들어내지 못한다. core 접수는 성공했지만 transport 기록 전에 중단되면 기존 실제 receipt를 찾아 복구한다. 그 뒤 binding이 해제되어도 이미 일어난 접수 사실만 기록할 수 있고 새 실행이나 제어는 수행하지 않는다. 다른 원문/actor/계정 소유자와의 충돌은 거부한다.

개별 transport 거절은 §16의 Envelope 없는 원문과 사유로 기록한다. 일반 text의 미등록 binding·명령 해석 실패는 §18의 별도 사유 판정으로 기록하며, 임의 오류를 성공 접수나 skip으로 바꾸지 않는다.

AdvanceChannelCursor는 기대 cursor 전체와 version·요청 offset을 확인하고, **전달된 전체 batch의 모든 update에 같은 hash/owner의 영속 receipt가 있을 때만** 마지막 sequence+1을 CAS 저장한다. 중간 receipt 누락·cursor 쓰기 실패는 offset을 바꾸지 않는다. 6개 동시 확정은 한 번만 성공하고, 빈 batch는 기존 값을 유지한다. driver는 Receive가 반환한 batch를 일부 걸러 넘기지 않는 책임을 갖는다. 이 API는 public/worker 도구에 노출하지 않는다. 신뢰 adapter의 관측을 바꿔 제출하는 내부 버그까지 DB가 외부 사실 없이 증명할 수 있다는 보장은 하지 않는다.

첫 ReadChannelCursor는 미생성일 때 version 0/offset 0의 빈 관측만 반환하며 DB를 만들지 않는다. 첫 receipt가 version 1을 만들므로 driver는 접수/receipt 처리 뒤 cursor를 다시 읽고 실제 poll에 쓴 offset과 대조해야 한다. 정상 구간의 임의 offset reset은 conflict다. 마지막 확정으로부터 7일 이상 지나면 PollOffset은 0으로 unconfirmed backlog를 보수적으로 조회하고, 전체 batch receipt를 확인한 뒤에만 낮아진 새 ID의 offset도 저장한다. 빈 응답은 idle 시각을 갱신하지 않는다.

실제 SQLite에서 core 접수 전 accepted 금지, binding 해제 후 기존 사실만 복구, 부분 receipt·원문 변조·외부 owner 거부, 동시 CAS, 재오픈, 실제 control receipt 연결, receipt/cursor 저장 실패, 장기 idle의 낮은 ID 복구를 확인했다. 명시 명령/loop/backoff/선택적 daemon 조립은 §18~21에 연결했다. 자연어 분류·운영 인수는 후속이다.


## 18. 명시 명령과 실행 없는 거절

초기 결정론 parser는 `/ask <질문>`, `/cancel <Run ID> <Run version>`, `/answer <Run ID> <Run version> <Decision ID> <자유 답변>`을 제안 값으로 해석한다. version은 양수 canonical 정수이며 누락·초과 인자·추측 대상은 허용하지 않는다. 답변의 내부 줄바꿈/공백과 전체 원문을 보존한다. `/ask@다른봇`, `/approve`, `/new`, 미분류 자연어를 임의의 실행/승인으로 해석하지 않는다. parser는 AI·DB·접수 권한이 없으며 명시 명령은 §19의 driver가 기존 공통 접수/제어 포트에 전달한다. 자연어 typed proposal은 후속 capability다.

RejectUnadmittedChannelUpdate는 caller가 거절 사유를 지정하는 API가 아니다. 먼저 기존 수신 receipt와 실제 공통 goal/control receipt를 조회한다. 이미 접수한 사실이 있으면 accepted를 반환하며 지금 parser가 모른다는 이유로 이를 거절로 덮지 않는다. 아직 접수되지 않은 Envelope만 현재 binding과 grammar로 검사한다. 미등록/비활성/다른 owner는 binding_unavailable, 인자가 잘못된 지원 명령은 invalid_command, 미지원 명령/미분류 자연어는 command_unavailable로 기록한다. 알려진 명령과 유효 binding/대상이면 이 거절 API는 conflict를 반환하며, 정상 공통 접수를 거치도록 한다. 제어 대상이 없거나 다른 owner/project/Run의 질문이면 target_unavailable, 오래된 version/계획/Attempt나 취소된 질문·다른 기존 답변이면 stale_target을 기록한다. 저장소 읽기 실패를 대상 없음으로 임의 변환하지 않는다. DB 오류나 원문 충돌은 거절 성공으로 둔갑하지 않는다.

거절 원문·이유·첫 receipt는 불변이며 등록 상태가 바뀌어도 재전송을 소급 실행하지 않는다. 045의 source_message_key와 partial index로 Envelope가 있는 거절의 외부 메시지 identity를 보존한다. 공통 SubmitChannelGoal/ApplyChannelControl도 기존 receipt가 없는 새 접수 전에 이 거절을 확인한다. 앞단 gateway만의 replay 검사로 끝내지 않으며 같은 외부 메시지 ID를 이용한 우회를 막는다. 내용을 수정해서 새로 요청하려면 새로운 외부 메시지가 필요하다. 이미 저장된 성공 receipt 재조회는 기존 사실 보존 규칙을 따른다.

운영 polling·사용자 거절 안내는 아직 자동 활성화하지 않았다. 자연어 분류 capability가 없는 초기 parser를 전체 채팅 기능 완료로 표시하지 않는다. 등록 이후 이전 메시지 비재실행, 알려진 요청의 무단 거절 금지, core goal/control 우회 반례, 기존 실제 접수 우선, 저장 실패 시 offset 유지와 실행 event/Run 비생성을 실제 SQLite로 검증했다.


## 19. 전체 batch를 보존하는 명시 수신 driver

`internal/channels.ReceptionDriver.Poll`은 한 번의 제한된 수신과 기존 공통 접수를 연결한다. 시작 시 cursor를 읽고 PollOffset을 Receiver에 그대로 전달하며, 최대 35초 context를 준다. batch 전체의 계정·순서·중복·형식을 검사한 뒤에만 개별 update 처리를 시작한다. 일부만 걸러 마지막 offset을 앞당기지 않는다. 동일 driver의 동시 Poll은 즉시 conflict다. 이 메모리 guard는 중복 네트워크 polling만 막으며 Run 실행 락이 아니다. Run/receipt/cursor 권한은 기존 SQLite/커널에 있다. 다른 driver가 같은 cursor를 보더라도 공통 접수와 CAS가 중복 실행·전진을 거부한다.

각 update는 먼저 RecordChannelReception으로 기존 실제 접수 또는 영속 거절을 복구한다. 아직 접수되지 않은 정상 Envelope만 결정론 parser·현재 binding을 확인하고 SubmitChannelGoal(`/ask`, answer goal) 또는 ApplyChannelControl(`/cancel`, `/answer`, 명시 Run/version/Decision)로 전달한다. raw text/payload/첨부/reply는 그대로 유지한다. 접수 성공 때 기존 dispatcher wake만 호출하고 새 worker/큐/Run 상태 머신을 만들지 않는다. 미등록·미지원·대상 불일치는 커널이 직접 확인한 거절로만 기록한다.

일반 I/O·증거/receipt 오류, 변조·미해소 conflict, capability 실패는 전체 Poll 실패다. 이미 일부 Run 접수는 성공했을 수 있으므로 다음 수신은 먼저 기존 사실을 복구하며 새 Run으로 대체하지 않는다. 수신 receipt 저장이 접수보다 늦더라도 공통 외부 메시지 key가 동일 Run을 유지한다. 처리 후 cursor를 재조회하고 **실제로 poll에 썼던 offset과 원래 전체 batch**를 AdvanceChannelCursor에 전달한다. 모든 receipt가 확인되고 CAS가 저장돼야 결과의 cursor를 반환한다. 빈 batch는 새 cursor를 생성하지 않는다.

실제 SQLite/포트 fixture로 접수 성공 직후 receipt 저장 실패→재오픈→같은 Run/원문 복구, 미지원 update와 정상 request의 전체 확인, stale 취소 거절 뒤 정확한 취소의 stopping, 잘못된 질문 거절 뒤 같은 Run 답변/Attempt 비증가, 동시 Poll 비중첩, 잘못된 batch의 부분 저장 금지를 확인했다. Telegram HTTP 경계는 §16의 실제 httptest 근거를 재사용한다. daemon 반복 수신·실패 backoff·수신 활성화 설정은 §20~21에 연결한다. 자동 알림/거절 안내는 후속이다.


## 20. 수신 반복의 유한 오류 처리

ReceptionDriver.Run은 전체 Poll 성공 이후에만 연속 실패 횟수를 초기화한다. 즉시 빈 응답도 최소 250 ms를 기다려 hot loop를 막는다. 일반 일시 오류는 1초·2초 backoff 후 세 번째 연속 실패에서 channel_reception_suspended와 원인 오류를 반환한다. 성공 여부가 불명인 batch의 cursor는 기존 receipt/CAS 계약을 그대로 따른다. 알림 Send를 이 loop로 재시도하지 않는다.

Telegram의 명시 401/403은 authentication_failed, 409는 poll_conflict, 400은 invalid_request로 분류해 즉시 수신을 멈춘다. 임의 webhook 삭제나 다른 consumer 강제 종료는 하지 않는다. 일치하는 429의 retry_after는 ChannelPollFailure에 보존하고, 30초 이하면 기본 backoff보다 짧게 기다리지 않는다. 더 긴 대기 요구는 자동으로 짧게 잘라 재호출하지 않고 수신 중단/운영자 조치로 남긴다. provider description·원문·URL·토큰은 이 오류에 포함하지 않는다. malformed local batch/무권한도 바로 중단하고, 네트워크/일시 응답 실패는 유한한 재시도 대상이다.

취소는 Receive·backoff·성공 간격 모두에서 작동하며 다음 poll을 시작하지 않는다. 정책 테스트는 주입한 대기 함수로 실제 재시도 순서/간격/횟수를 검증하고, 취소 테스트는 실제 timer를 사용했다. Telegram 오류 정책은 실제 httptest의 HTTP/API code와 retry_after로 검증했다. 이 반복기는 §21의 선택적 설정을 통해 daemon에 연결한다.

이 카운터는 한 receiver 실행 수명의 네트워크 오류 한도다. Run 예산/재작업 횟수와 별개이며 그 값을 초기화하지 않는다. 향후 운영자가 수신을 재시작해도 영속 receipt/cursor/unknown 발신권은 유지해야 한다. 긴 rate limit과 수신 중단은 §21의 운영 로그로 확인하며 daemon join/활성화도 그 절을 따른다. 자동 재개·상태 조회 UI는 후속이다.


## 21. 선택적 daemon 반복 수신과 종료 소유권

`channel_provider.receive_enabled: true`를 명시한 경우에만, 봇 identity 확인과 기존 커널/dispatcher 구성이 끝난 뒤 ReceptionDriver를 조립한다. 기본 false에서는 발신 capability만 유지하고 getUpdates를 호출하지 않는다. HTTP/MCP·dispatcher 준비 뒤 daemon 수명 context로 수신 goroutine 하나를 시작한다. 채널 원문은 §19의 동일 common admission/control 경로만 사용하며 별도 작업 큐는 없다.

수신 중단은 daemon 종료나 기존 Run 취소가 아니다. 유한 실패 정책이 끝나면 goroutine을 종료하고 `channel reception suspended`를 account_id·안전한 code·retry_after_seconds와 함께 운영 로그에 남긴다. HTTP/CLI/MCP는 계속 동작한다. 실제 provider description/원문/token은 로그에 쓰지 않는다. 현재 재개는 운영자의 daemon 재시작으로만 가능하다. 로그 시각과 retry_after_seconds를 확인한 뒤 재시작해야 하며, 긴 대기의 재개 시각을 재부팅 너머로 집행하는 영속 scheduler나 상태 UI가 구현됐다고 보장하지 않는다.

daemon 종료 시 수신 context를 취소한다. 기존 Run 관리·HTTP drain을 먼저 진행한 뒤 같은 제한 시간 내 receiver join을 기다려, 선택적 수신이 작업 정리 예산을 먼저 독점하지 않게 한다. 정상 join 전에는 provider·SQLite·singleton을 닫지 않는다. receiver가 취소를 무시하면 종료 실패와 기존 quarantine 경로를 유지하고 새 daemon의 동시 소유를 막는다. 실제 receiver 종료를 확인한 뒤에만 close를 다시 진행할 수 있다. 메모리 poll guard는 이 singleton/영속 권한을 대체하지 않는다.

실제 daemon/SQLite/HTTP fixture에서 수신 기본 비활성, 영속 rejection 후 다음 poll의 정확한 offset, 취소와 provider 정리, 영구 실패 시 수신만 중단/HTTP 지속, 중단 로그와 secret 비노출을 검증했다. 취소를 무시하는 receiver 반례에서는 유한 drain 실패·DB/provider/OS lock 유지·join 후 해제를 확인했다. 기존 SSE drain도 영향 검사했다. 이 조립 검증의 Receiver는 포트 fixture이고 Telegram 네트워크 변환은 앞 절의 실제 임시 HTTP 근거다. live Telegram·유료 모델과 자동 결과 알림·거절 응답은 아직 인수하지 않았다.


## 22. 이벤트의 상태 알림 집계

MaterializeChannelNotifications는 등록된 operator/account의 이벤트 metadata를 한 번에 100개까지 읽는다. 전역 sequence를 따라가되 해당 owner의 실제 channel origin·account·현재 활성 binding·같은 project가 확인된 Run만 발신 대상으로 삼는다. origin이 없는 CLI Run이나 해제된 연결에는 경로를 추측하지 않는다. 해당하지 않는 이벤트도 cursor는 지나가며, 연결 재활성화가 해제 기간의 알림을 소급 발송하지 않는다. 이 내부 scan API는 worker/public API에 노출하지 않는다.

페이지 안에서는 Run별 마지막 알림 대상 이벤트를 현재 상태 포인터로 집계한다. 원문·이벤트 payload·로그를 가져오지 않는다. 알림의 의미 비교는 Run ID/status/goal/wait reason/cancel/finalization 및 포함된 Decision ID/status를 사용하고, sequence·시각·내부 Run version의 변화만으로 새 알림을 만들지 않는다. 같은 상태의 unknown 발신을 새로운 이벤트로 재시도하지 않는다. 현재 미답변 질문은 §25에 따라 마지막 일반 이벤트와 별도로 조회한다. 질문 preview가 있는 알림에서는 답변 전제인 Run version을 의미 비교에 포함하고, 일반 상태 포인터에서만 내부 version 변화를 제외한다.

046의 account별 cursor와 Run별 head는 기존 channel_deliveries를 참조한다. cursor 전진·새 pending·head 변경·이전 pending 취소는 한 tx다. 이전 head가 아직 pending일 때만 최신 상태로 대체하며 sending/unknown/완료된 관측은 변경하지 않는다. 수동 준비한 같은 Run/event delivery가 이미 있으면 기존 불변 snapshot/상태를 존중하고 전송권을 되살리지 않는다. 저장 실패는 전체 rollback하며 재시작/동시 집계로 두 번째 발신 레코드를 만들지 않는다. cursor의 첫 owner는 신뢰된 daemon 조립의 operator 설정에 의존하며 임의 외부 account 소유 증명 API가 아니다.

이 집계는 새 Run/Attempt/실행 큐를 만들거나 네트워크를 호출하지 않는다. Prepared ID는 기존 pending의 포인터이며 실제 전송은 §14의 claim/driver를 거쳐야 한다. 중간 종료 시 pending을 다시 찾는 제한된 조회와 daemon 알림 loop는 다음 단위로 연결한다. 단순히 집계 결과를 메모리에서만 보내고 버리는 방식은 사용하지 않는다.


## 23. 영속 pending 수거와 유한 발신 반복

CollectChannelNotifications는 같은 account cursor owner를 확인하고, current notification head가 가리키는 pending을 event sequence 순서로 최대 10개 수거한다. DB query의 owner/account 필터 뒤에도 읽은 record와 현재 Run/origin/binding을 검증한다. 이미 해제된 경로의 pending은 같은 tx에서 cancelled로 바꾼다. 임의 수동 delivery 전체를 자동 발송 대상으로 삼지 않으며 §22가 채택한 current head만 조회한다. 실제 Begin에서도 최신 binding/version을 다시 확인하므로 수거 결과가 전송권은 아니다.

NotificationDriver.Tick은 metadata 100개 집계 뒤 DB의 pending을 다시 조회해 최대 한 건만 기존 DeliveryDriver로 dispatch한다. Prepared 배열을 메모리 작업 큐로 사용하지 않으므로 집계 직후 종료돼도 다음 Tick이 같은 pending을 찾는다. sent/failed/unknown/sending은 pending 조회에 들어오지 않는다. 같은 driver의 동시 Tick은 conflict이며 Run 실행 권한은 기존 커널에만 있다.

Run loop는 정상 Tick 사이 최소 1초를 기다린다. provider failed/unknown, 결과 저장 실패, DB/소유권/충돌 오류를 자동 retry하지 않고 첫 실패에서 이 발신 loop를 중단한다. 원문 오류를 로그로 내보내지 않고 NotificationFailure의 delivery ID·안전한 code/outcome·retry_after_seconds를 운영 조립에 전달한다. 429도 기록 후 중단하며 다음 메시지로 즉시 진행하지 않는다. 실패한 발신은 운영자가 반복기를 다시 시작해도 재발급하지 않는다. 다른 pending의 재개 전에는 provider가 요구한 대기 시간을 운영자가 지켜야 하며 자동 영속 재개 scheduler는 아직 없다. Run/수신/HTTP 중단은 별개다.

실제 SQLite 재오픈 후 기존 pending의 단일 send, 연결 해제 후 provider 호출 없이 취소, unknown·결과 기록 실패·429의 한 번 발신 후 중단과 명시 재시작의 비재발급을 검증했다. daemon 자동 알림 활성화/join은 §24, 질문 preview/답변 안내는 §25를 따른다.


## 24. 선택적 daemon 상태 알림과 종료

`channel_provider.notify_enabled: true`를 명시하면 검증된 동일 provider와 기존 DeliveryDriver로 NotificationDriver를 구성한다. 기본 false이며 receive_enabled와 독립적이다. 수신을 끈 상태에서도 이미 공통 API로 접수한 channel origin의 알림은 보낼 수 있다. HTTP/dispatcher 시작 이후 daemon 수명으로 반복기를 시작하며 별도 실행 큐는 없다.

발신 loop 오류는 `channel notifications suspended` 로그에 account_id/delivery_id/outcome/code/retry_after_seconds만 남기고 그 loop를 종료한다. Run dispatcher·HTTP·수신은 그대로 유지한다. unknown/failed/issued 전송은 재발급하지 않는다. 현재 재개는 daemon 재시작이며 429의 대기 시간 준수는 운영자 책임이다. 자동 영속 재개/상태 UI가 구현된 것으로 표시하지 않는다.

종료 시 기존 Run/HTTP drain을 먼저 수행하고, 같은 제한 시간 안에서 reception과 notifications 모두 join한다. 어느 하나라도 남으면 DB/provider/singleton을 닫지 않고 quarantine한다. 이후 실제 join이 확인된 경우에만 close를 재시도할 수 있다. 전송이 늦게 끝나 결과 기록이 수명 종료로 실패하면 기존 sending claim을 남기며 send를 반복하지 않는다.

실제 daemon/SQLite/HTTP fixture에서 기본 비활성, 미발송 상태 알림 한 번 전송, 429 중단/HTTP 지속/안전한 로그, 정상 join을 검증했다. 취소를 무시하는 sender의 반례에서는 제한 시간 종료 실패·provider/OS lock 보존·실제 join 뒤 해제를 확인했다. 수신 수명 시나리오도 영향 검사했다. provider 네트워크 변환은 기존 실제 httptest 근거이며 live 서비스 인수는 아직 수행하지 않았다.


## 25. 현재 Decision의 질문 preview와 같은 Run 답변

알림의 event는 실제 상태 전이의 anchor이고, 사용자에게 답변을 요청할 질문은 같은 tx에서 현재 Run plan revision·Step의 current Attempt 또는 current evaluation batch·open Decision을 별도로 확인한다. 과거 질문 이벤트가 현재 질문의 권한은 아니다. 일반 run.waiting이 마지막 이벤트여도 현재 질문을 포함하며, 취소 요청/terminal Run에는 actionable preview를 만들지 않는다. 동시에 여러 open Decision이 있으면 안정적인 ID 순서의 한 건을 표시하고, decision.answered도 집계 이벤트로 포함해 이후 남은 질문 또는 질문 없는 상태로 갱신한다.

ChannelNotice의 선택적 question은 Question/Options/Recommendation/Impact/Truncated다. 본문 600 rune, 선택지 최대 6개×120 rune, 제안 160 rune, 영향 240 rune의 표시용 preview이며 원본 Decision을 수정하지 않는다. plain text/동일 목적지/기존 content 보호 계약을 유지한다. 일부 축약 여부와 원문 질문의 최신 상태 조회 안내를 명시한다. Run ID·현재 version·Decision ID를 넣은 `/answer <Run> <version> <Decision> <자유 답변>`을 표시하고 선택지 외 답변도 허용한다. 과거 메시지를 실제 현재 상태로 간주하지 않으며 늦은 답변은 기존 공통 커널에서 다시 검증한다.

질문 preview가 있는 알림은 Run version도 StateHash에 포함한다. 답변 API의 전제가 바뀌었는데 중복 억제로 오래된 명령만 남는 것을 피한다. 일반 상태 포인터는 기존 version/sequence churn 억제를 유지한다. 답변 이벤트 이후 pending 질문은 새 상태로 대체하고, 이미 발급된 전송권/unknown/외부 메시지는 소급 수정하지 않는다. 오래된 발송 메시지로 권한을 우회할 수 없으며 채널 답변은 같은 Run의 기존 AnswerDecision tx로만 들어간다.

기존 question 필드가 없는 delivery는 그대로 읽고 content hash도 유지한다. 새 table/AI 호출/질문 생성기를 추가하지 않는다. 실제 claim→needs_decision→stop/collect→run.waiting→preview→동일 Run 자유 답변→active 전이와 이전 pending 취소/Attempt 비증가를 검증했다. Telegram 임시 HTTP에서 본문·선택지·영향·정확한 답변 명령·한글 rune 제한/축약 표시·단일 발송 관측을 확인했다. 명시 거절 응답은 §26~27을 따른다. 전체 질문의 채팅 내 탐색 UI와 자연어 해석은 후속이다.


## 26. Run 없는 명시 거절의 발신 근거

잘못된 명령/미지원 명령/대상 없음/오래된 대상의 안내는 거절된 수신 receipt에 연결한다. 안내를 보내려고 Run·Attempt·실행 event를 새로 만들지 않는다. 047의 channel_replies/history는 수신 사실을 참조하는 별도 발신 원장이다. 기존 Run delivery는 Run/event FK와 의미를 유지하고, 두 종류가 동일한 전송 상태/관측 검증 계약을 공유한다. 이는 두 번째 실행 큐나 worker가 아니다.

새로운 rejected receipt 중 Envelope가 있고 그 시점의 등록 binding이 같은 owner/project로 활성화되어 있으며 사유가 invalid_command/command_unavailable/target_unavailable/stale_target인 경우에만 pending reply를 같은 tx에서 저장한다. 미등록·비활성·다른 owner·transport identity 불명에는 응답 권한을 만들지 않는다. 외부 메시지 source key가 reply identity이며 source hash·첫 수신 account/sequence/hash·binding snapshot·사유는 불변이다. 기존 receipt replay에는 새 안내를 만들지 않는다. 이후 등록이나 프로젝트 변경으로 과거 거절을 소급 발송하지 않는다.

reply 저장 오류는 새 receipt와 최초 cursor 생성도 rollback한다. pending→sending은 현재 binding/owner를 확인한 version CAS와 새 claim의 단일 전송권이다. 발신 관측은 기존 ChannelDeliveryObservation을 사용하고 matching claim만 기록한다. sending/unknown에 대한 관측 저장과 늦은 definitive 확인은 가능하나 재발급은 불가하다. unknown의 반복 관측은 최초 실패를 덮지 않는다. 각 version/history는 같은 tx이며 재시작 후에도 유지한다.

실제 SQLite에서 Run 비생성, 6개 동시 Begin 중 한 권한, DB 재오픈/unknown 비재발급/늦은 sent와 unknown 이력 보존, reply 쓰기 실패의 receipt/cursor rollback, binding 해제 후 Begin 거부, 이후 등록된 과거 거절의 비발송을 검증했다. reply의 생성·Begin/관측 기록은 내부 경계다. 운영 조회·복구·취소·명시 dispatch는 §28의 operator API를 따르며 worker에는 노출하지 않는다. provider Send·영속 pending 수거·기존 notify loop 조립은 §27을 따른다.


## 27. 거절 안내의 단일 발신과 기존 notify loop 합류

ReplyDriver는 local CheckReply→Begin CAS→한 번 SendReply→유한 관측 저장 순서를 따른다. Send는 10초, 요청 취소와 분리한 기록은 daemon lifetime 안에서 최대 5초로 제한한다. 실패·잘못된 관측·claim 불일치는 unknown이며 기록 실패에는 sending을 유지한다. 재시작이나 중복 dispatch로 이 권한을 재발급하지 않는다.

Telegram은 Run 알림과 거절 안내 모두 동일 sendPlain을 사용한다. 검증된 bot identity, 고정 목적지/endpoint, 1회 HTTP write, 명시 거절/429와 unknown 분리, 실제 수신 message의 bot/chat/text 확인은 동일하다. 거절 안내는 고정된 사유 설명과 지원 명령 형식으로만 만들며 사용자 원문·실제 잘못된 target·로그·credential·내부 hash를 반사하지 않는다. 임의 reply_parameters나 목적지 재지정/parse mode는 쓰지 않는다. 이 안내는 요청을 실행하지 않았다는 의미이며 기존 Run을 취소했다는 뜻이 아니다.

CollectChannelReplies는 owner/account의 pending 최대 10개를 수거한다. 현재 binding이 해제되거나 재지정된 pending은 취소하고 Begin이 다시 확인한다. NotificationDriver의 선택적 WithReplyNotifications가 같은 loop에서 Run 알림과 reply를 함께 수거하며, 두 종류의 가장 오래된 후보를 비교해 **합계 최대 한 건/Tick**만 발신한다. 정상 최소 1초 간격·첫 오류/429/unknown 중단·safe failure 로그·동일 join/quarantine 계약을 공유한다. 거절 전용 goroutine이나 추가 scheduler는 없다.

daemon의 notify_enabled가 이 조립을 함께 활성화한다. receive_enabled만 켜면 receipt/reply 원장은 남지만 자동 발송은 하지 않는다. 미등록/transport 거절에는 발신 원장을 만들지 않으며 이전 이력을 소급 생성하지 않는다. 실제 daemon의 명령 수신→거절 receipt/reply→단일 SendReply와 Run 비생성을 검증했다. 실제 SQLite의 두 발신 종류 합산 한도/재조회 비재송/해제 pending 취소/동시 claim/기록 실패를 확인했다. Telegram HTTP 변환은 임시 httptest이며 live 서비스 인수는 아니다.


## 28. 거절 발신의 운영 조회·복구·취소

공통 `admin` CLI/HTTP는 `channel_reply: {reply_id, version?}`만 받는다. operator이면서 해당 reply/project owner여야 하며 worker token, 다른 owner, 다른 admin payload와의 혼합은 거부한다.

| 명령 | 입력 | 결과 |
|---|---|---|
| read-channel-reply | reply_id | 현재 발신 기록 |
| channel-reply-history | reply_id | 최초 pending부터 최대 100개 불변 이력 |
| dispatch-channel-reply | reply_id + 정확한 version | 기존 pending 한 번의 provider 발신 |
| recover-channel-reply | reply_id + 정확한 version | sending→unknown/interrupted, 같은 claim 보존 |
| cancel-channel-reply | reply_id + 정확한 version | 아직 권한 미발급인 pending만 cancelled |

조회 명령에 version을 섞거나 변경 명령에 version을 생략하면 invalid request다. recover는 재전송이나 성공 판정이 아니며 결과 불명을 명시한다. 이후 실제 늦은 matching claim 관측은 내부 provider 경로에서 해소할 수 있다. unknown/failed/sent를 pending으로 돌리는 명령은 없다. 안내 취소는 Run 취소가 아니고 dispatcher wake·Run version·예산을 바꾸지 않는다.

channel provider가 구성된 daemon은 notify_enabled 여부와 별개로 명시 reply dispatcher를 조립한다. 미구성 dispatcher는 unsupported다. 새 reply를 임의 내용/목적지로 생성하거나 caller가 Begin/관측 사실을 입력하는 공개 API는 추가하지 않는다. 실제 인증 HTTP에서 unknown 비재발급·중단 claim 복구·pending 취소·이력·권한/필드 혼합 거부·Run 불변을 확인했고, daemon 조립에서 두 종류의 명시 dispatch가 실제 커널에 도달하는 것을 검증했다. 반복기의 중단 상태 조회/재개 자체는 후속 운영 capability다.

### R4 자연어 제안과 명시 변경 접수

`propose-goal` admin 요청의 `goal_proposal: {project_id,text}`는 원문·목표·업무 유형·등급·확인 질문을 반환한다. 모델 호출 없이 보수적인 한/영 규칙으로 명확한 조회를 lean inquiry로 제안한다. 변경/외부효과/모호한 요청에는 확인을 요구하며 `risk_reviewed`를 추론으로 true로 바꾸지 않는다. 등록된 settings에 같은 workflow/grade가 있으면 실제 역할별 model/effort를 stages와 settings_snapshot으로 반환한다. 프로필이 없으면 빈 제안으로 남기며 실행 가능하다고 주장하지 않는다. 자유로운 모든 자연어를 이해하는 LLM 분류기는 아니다.

채팅의 명확한 자연어 조회는 공통 inquiry 접수로 연결한다. 변경은 `/work <lean|standard|deep> <쉼표로 구분한 경로> <요청>`으로 대상·강도를 확인한다. lean은 한 Slice, 나머지는 개발 planning을 제안하며 목표는 로컬 validated다. 기존 보호 경로·권한·workflow/설정 검사는 그대로 적용한다. `/work`는 sync/PR/merge 승인이 아니다. 변경 자연어 자체로 실행하지 않으며, 지원되지 않는 모호한 입력은 기존 거절 안내를 통해 명시 형식/범위 확인으로 유도한다. HTTP/CLI에서는 typed proposal을 확인·보완한 뒤 기존 submit으로 접수한다.
