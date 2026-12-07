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
