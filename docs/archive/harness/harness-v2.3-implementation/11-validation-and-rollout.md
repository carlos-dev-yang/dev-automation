> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

# I11 — 검증·단계 게이트·운영 전환

[오버뷰](README.md) · 전 단계 공통 · 기준 [V2.3 §17](../HARNESS_V2_3_DESIGN.md)

## 1. 사용 방법

이 문서는 마지막에만 읽는 테스트 목록이 아니다. 각 단위의 Slice를 만들 때 해당 인수 사례를 먼저 골라 정상/실패 경로를 함께 구현한다. 문서 작성·컴파일·기존 테스트 통과만으로 실제 제공 기능을 완료했다고 보고하지 않는다.

검증 수준을 구분한다.

| 수준 | 확인 대상 | 확인하지 못하는 것 |
|---|---|---|
| 순수 타입·정책 | 전이·goal·schema·예산 규칙 | 실제 DB·OS·remote 동작 |
| 실제 SQLite + fake ports | 경쟁 claim·중간 장애·기록 원자성 | 실제 CLI 종료·네트워크 효과 |
| 임시 프로세스·Git·파일시스템 | 자식 종료·dirty 변경·Sync·cleanup | 실제 provider/서버 보호 |
| 첫 CLI smoke | 설치 버전·출력·usage·종료 관측 범위 | 모든 모델·모든 CLI 지원 |
| 테스트 remote 인수 | 보호 규칙·신뢰 검사·PR·인수 경합 | 운영 환경 자동 적용 |
| 운영 시범 | 실제 프로젝트·사용자 채널·전환 | 모든 미래 위험의 제거 |

## 2. V2.3 T01~T18 추적표

| ID | 주 담당 | 필수 반례 | 검증 수준 |
|---|---|---|---|
| T01 | I01/I02/I04 | 동시 동일 입력, 동일 키 다른 payload, 본문·첨부 손실 | SQLite/API |
| T02 | I01/I02/I03 | 두 claim·두 daemon·assist 동일 공간 | SQLite/프로세스 |
| T03 | I02/I03 | claim 후 crash, spawn 후 handle 저장 전 crash | fake + 실제 fixture |
| T04 | I02/I03/I04 | submit 응답 대기·worker 종료 상호 대기 | API/프로세스 |
| T05 | I02/I03 | 준비 실패, 실행·검증 중 취소, timeout | fake/프로세스 |
| T06 | I03 | child 생존, PID 식별 불명, 늦은 제출 | 프로세스 |
| T07 | I03 | 필수 cleanup 실패, 비필수 tmp 실패, 사용자 파일 보존 | 파일시스템 |
| T08 | I05 | 검사 중 tracked/new 파일 변경, HEAD 같지만 dirty | 임시 Git |
| T09 | I05/I06 | B 누락·CRITICAL·schema 오류·입력 잘림·A/B 경합 | fake evaluator |
| T10 | I01/I05 | 파일 성공 DB 실패, evidence 소실·변조 | SQLite/파일시스템 |
| T11 | I08 | 중간 Slice progress와 checkpoint, 복구 중 crash | Git/SQLite |
| T12 | I07 | push 반영 뒤 응답 유실, 다른 원격 tip | 임시 bare remote |
| T13 | I07 | 직접 보호 branch push, required check 누락 | 실제 테스트 remote |
| T14 | I07 | PASS 후 새 head, base 전진, merge 방식별 결과 | provider integration |
| T15 | I04/I05/I07 | worker의 PASS 주장·정책 변경·임의 check 출처 | API/remote |
| T16 | I03/I07 | push/merge in-flight 취소·응답 유실 | fake + 테스트 remote |
| T17 | I02/I06/I09 | usage unknown, child 중복 집계, 재분류 budget reset | policy/usage fixture |
| T18 | I04/I06 | assist 관리 공간, 미지원 workflow·검사·kernel 없음 | API/E2E |

각 test fixture에는 expected state, 허용/거부한 effect, 남은 resource, budget 변화, evidence 상태를 확인한다. ‘오류가 반환됨’만 확인하고 중복 프로세스·누수·부분 상태를 놓치지 않는다.

## 3. 단계별 완료 게이트

### G0 — 계약

I00 타입·명령·revision·권한·goal 정의가 있고 I01 스키마와 모순이 없다. 범위 변경이나 ADR 변경은 항목별로 기록한다. 구체 driver/model 같은 선택은 구현 단위 시작 시 확정하며 unknown 값을 지원했다고 표시하지 않는다.

### G1 — 커널

I01~I03과 I05 fake 경로가 T01~T10/T17/T18의 해당 반례를 통과한다. 중간 장애와 취소가 Workspace 실행권·비용·증거를 잃지 않는다. fake evaluator로 A/B Fan-in도 확인한다.

### G2 — 로컬 경량

I04~I06으로 inquiry·문서·코드 요청이 실제 첫 CLI에서 끝까지 수행된다. code A/B가 이미 연결되어 있다. usage/effort/종료 지원 범위를 기록한다. 미지원 adapter나 workflow는 명시 오류다.

### G2-R — 원격 인수

I07의 Sync는 임시 bare remote에서, 보호 브랜치 인수는 승인된 테스트 저장소에서 검증한다. PR 경유만이 아니라 필수 검사·신뢰 출처·후보 일치·bypass 정책을 확인한다. 실제 서버 검증 전에는 baseline_mode를 enforced로 설정하지 않는다.

### G3/G4/G5

G3는 여러 Slice의 국소 실패와 복구 후 최종 통합 검증을 재현한다. G4는 실제 Finding→원인→관련 사례→승인 발행→적용 Run 연결을 보여 준다. G5는 채팅에서 요청·결정·취소·결과 전달을 끝까지 확인한다. 모든 결과에는 사용한 버전·검사 범위·남은 제한을 남긴다.

## 4. 저장소 검사와 smoke

현재 명령은 [harness 기반 안내](../../../../harness/README.md)를 따른다. 새 소스가 생기면 다음 검사를 필요한 범위에서 수행한다.

```bash
bash scripts/verify-go.sh fast
bash scripts/verify-go.sh full
```

full이 호출할 `scripts/smoke-harness.sh`는 실제 CLI 경로가 생기는 단위에서 만든다. 임시 repo/runtime을 사용하고 종료 trap으로 소유 프로세스만 정리한다. 모델 없는 deterministic smoke를 기본으로 두고 유료 provider smoke는 별도 명시 실행으로 구분한다.

기존 lint·depguard·MCP SDK 격리·main 직접 push 차단을 유지한다. 새 패키지 경계에 맞게 규칙과 반례를 함께 추가한다. 테스트 실패를 우회하려고 hooks나 required checks를 끄지 않는다.

`SCAFFOLD ONLY`는 기반 검사 결과이며 제품 검증이 아니다. 빈 Go 모듈의 build/test 성공과 같은 의미로 보고하지 않는다. 스킬을 실제 수정한 경우에만 해당 작성 규범과 `node scripts/validate-skills.mjs`를 함께 적용한다.

## 5. 구현 완료 보고 형식

```text
단위/Slice:
변경한 계약·파일:
달성한 게이트:
인수 사례/실행 명령/증거 위치:
미지원·실측하지 않은 것:
남은 자원/운영 영향:
다음 단위와 필요한 입력:
```

테스트를 실행하지 않았다면 이유와 미검증 상태를 남긴다. 설계 문서의 현재 상태를 자동으로 완료로 바꾸지 않는다. 운영 DB·시크릿·증거를 Git에 커밋하지 않는다.

## 6. 운영 전환은 별도 작업

1. 현재 운영 바이너리·DB·프로세스·진행 Run을 목록화한다. 소스 삭제가 데몬 중지를 의미하지 않는다.
2. 기존 실행의 종료/정리 여부를 확인하고 새 writer가 같은 작업 공간에서 겹치지 않게 한다.
3. 새 runtime 경로·DB schema·config를 준비하고 테스트/시범 프로젝트로 검증한다. 구 DB를 새 schema로 자동 open하지 않는다.
4. 이관할 자료는 완료 기록·프로젝트·명시적 결정 등으로 구분한다. 진행 중 V1 상태를 새 Step 상태로 추정 재개하지 않는다.
5. 새 바이너리·설정·baseline_mode·어댑터 버전과 운영 시작 시점을 기록한다.
6. 문제가 생기면 새 실행을 멈추고 확인·정리한 뒤 복귀한다. DB downgrade를 자동 수행하지 않는다. 기존 바이너리로 돌아가도 신규 코드 결과의 Git 복구는 별도 판단이다.

DB 백업은 evidence와 참조 일관성을 확인한다. 복원 후 pending effects·살아 있는 프로세스·remote 결과를 reconcile하기 전 dispatcher를 열지 않는다. 복원은 이미 일어난 push/merge를 취소하지 않는다.

## 7. 문서 검증과 변경 규칙

문서 수정 시 상대 링크, 문서 간 타입·enum·단계 명칭, T-ID의 담당 단위, 코드 fence를 검사한다. README의 단위 목차와 의존도는 새 문서를 추가할 때 함께 갱신한다.

공통 개념의 원본은 I00, 물리 스키마는 I01, 외부 DTO는 I04, 인수 추적표는 이 문서다. 서로 다른 파일에 같은 규칙을 복제해 독립 수정하지 않는다. 큰 방향은 V2.3을 기준으로 하며 변경이 필요하면 근거·영향 범위를 명시한다.
