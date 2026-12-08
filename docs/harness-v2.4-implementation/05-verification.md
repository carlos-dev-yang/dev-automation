# I05 — 후보·기계 검사·독립 평가·증거

[오버뷰](README.md) · P1 fake / P2 실제 · 선행 [I00](00-contracts.md)~[I03](03-execution-lifecycle.md) · 컨텍스트 [I04](04-skills-and-interfaces.md)

## 1. 책임

예정 위치: `internal/kernel/verification.go`, `internal/workflow/gates.go`, `internal/adapters/evidencefs/`, 검사 실행 어댑터. AI 호출은 기존 AgentExecutor를 사용하고 별도 실행 루프를 만들지 않는다.

작업자의 보고는 검증 위치·재현 절차에 대한 입력이다. 보고의 PASS, 프로세스 exit 0, 파일 존재 하나만으로 Step을 수락하지 않는다. 기계 검사와 AI 평가는 한 후보·계약에 연결한다.

## 2. 후보 확정

입력은 종료·필수 정리가 확인된 worker Attempt와 유지 중인 Workspace reservation이다. 후보 확정은 다음을 수행한다.

1. base/progress OID와 현재 HEAD·index·소스 상태를 읽는다.
2. 원래 사용자 dirty 입력과 작업 결과가 구분됐는지 확인한다. 불명확하면 자동 commit/reset하지 않는다.
3. 변경 작업은 작업자가 커밋한 HEAD를 후보로 받는다. 소스 dirty·untracked 결과·필수 보고 누락은 submission_incomplete로 처리한다. 허용된 산출물은 구분하되 `.gitignore`/훅만으로 안전성을 보장하지 않는다. 하네스가 휴리스틱으로 파일을 골라 자동 커밋하지 않는다.
4. 종료 후 HEAD·index·source 상태를 다시 확인하고 CandidateRef와 base 대비 변경 manifest를 저장한다. 무변경 결과도 인수 계약상 정당해야 한다. exit 0은 후보 수집 계기일 뿐 PASS가 아니다.
5. 검사가 읽을 알려진 입력과 generated output을 구분한다. 정식 게이트 전후 후보 소스가 바뀌면 기존 후보를 수락하지 않는다. 검사 변경을 마무리 Attempt로 자동 커밋하지 않고 §3의 실패 분류로 보낸다. 미완료 결과 때문에 전체 구현을 무한 반복하지 않는다.

P2의 submission_incomplete 기본 정책은 같은 Run/Step의 **자동 마무리 Attempt 최대 1회**다. 이전 writer 종료·필수 정리 완료, dirty 변경의 Run 귀속/승인 범위, 잔여 실행·필수 검증 예산을 확인한 뒤 새 Attempt를 발급한다. 작업은 기존 결과의 커밋·필수 보고 마무리로 제한하고 전체 기능 재구현을 지시하지 않는다. 이 Attempt도 fresh 세션·기존 계약·원래 비용 한도를 따르고 결과는 정상 검증 경로를 거친다.

승인 범위 관측은 보고서의 유효성/dirty 분기보다 먼저 수행한다. base→HEAD의 committed 변경과 index·미커밋·untracked 경로의 합집합을 대조하며 rename 양쪽 경로와 submodule gitlink도 포함한다. 물리적 worktree 소유권만으로 범위 확인을 대신하지 않는다. 범위 밖/경로 관측 불완전이면 자동 마무리 예산을 발급하지 않고 decision으로 보낸다. 조회 중 HEAD·dirty 여부·경로 집합이 바뀌어도 기존 관측을 사용하지 않는다.

횟수는 해당 Step의 `submission_finalize` 목적 Attempt 할당 이력으로 영속 집계하며 claim과 함께 예약한다. 할당 후 재시작·plan revision 변경이 자동 1회를 되살리지 않는다. 다시 incomplete면 Waiting(decision), 소유/범위 불명은 즉시 decision, 예산 부족은 budget, 종료/정리 불명은 I03의 대기다. 사용자 결정 없이 자동 반복하지 않으며 추가 시도는 원인 해소·명시적 추가 허용 범위와 잔여 예산을 확인한다.

inquiry와 Blueprint는 내용 hash로 고정한 artifact를 판정 대상으로 사용한다. 코드 후보만 commit을 요구한다. needs_decision의 진행 참조는 known HEAD와 dirty/보존 상태이며 최종 후보 PASS가 아니다. dirty 질문도 즉시 접수하고 I02의 Decision 경로로 연결한다. 질문 때문에 submission_finalize를 발급하지 않는다.

초기에는 일반 snapshot engine이나 검증 cache를 만들지 않는다. Git OID는 결과물 identity이며 숨은 환경·ignored 입력까지 고정됐다는 뜻은 아니다. known external input은 검사 manifest에 기록하고 재현 불가 여부를 표시한다.

## 3. CheckSpec

Blueprint의 기계 검사는 `harness.blueprint`라는 고정 native check로 구분한다. `artifactcheck.BlueprintSpec()`의 version·definition hash·인자 없음·기한을 그대로 사용하며 설정 문자열을 실행 파일로 해석하지 않는다. `Plan.blueprint_boundary`의 Run/revision·허용 경로·승인 검사 목록·복구 상한을 커널이 artifact body ref와 함께 전달한다. Boundary는 planner JSON에서 가져오지 않는다. artifact target과 commit target은 같은 CheckDriver의 batch/effect/RecordCheck를 사용하되 실행 어댑터를 명시적으로 구분한다. native capability가 없으면 발급 전 거부하며 셸로 fallback하지 않는다.

`ArtifactCheckRunner.Validate`는 실행 의도를 pending→executing으로 바꾸기 전에 실제 고정 정의의 지원 여부까지 검사한다. runner 등록 여부만 확인하는 것은 부족하다. version/hash/args가 미지원이면 pending 상태에서 거부하여 취소·후처리를 막는 유령 실행을 남기지 않는다. 실제 계산 시에도 같은 검사를 반복하며 발급 전 검사만으로 인수하지 않는다.

native 검사는 외부 프로세스·모델 호출·workspace capture를 만들지 않는다. strict schema/graph/scope 검사와 진단 증거 저장만 수행하며 유효 제안은 PASS, 계약 불일치는 FAIL, body 접근 실패는 ERROR다. 출력 증거나 DB 기록이 실패하면 결과를 인수하지 않는다. 이미 발급된 effect의 재시작 복구는 같은 고정 입력의 유한 순수 계산만 재수행할 수 있다. 외부 API나 프로세스 재발송에 이 예외를 적용하지 않는다. artifact 본문 유실은 이후 최종 관측도 차단하며 PASS로 우회하지 않는다.

```text
CheckSpec:
  id, version, profile(fast|checkpoint|full|integration)
  command + args 또는 명시적 shell command
  project-relative cwd
  timeout, required, expected_exit_codes
  trusted_definition_hash
  known_input_paths, allowed_output_paths
  mutates_source: false // 정식 gate는 false만 지원; true 등록은 configuration 오류
```

정의는 프로젝트 등록이 지정한 승인 commit/blob 또는 runtime 설정 snapshot에서 Run 시작 시 고정한다. 실행 권한·CLI/시크릿 공급·위험 하한은 runtime 정책이, 프로젝트 검사 정보는 승인 snapshot이 소유한다. 키별 우선순위/충돌 거절을 명시하고 해석 결과 hash를 저장한다. 작업 base와 신뢰 설정 revision을 구분하며 baseline off에서도 로컬 승인 출처로 시작할 수 있다. 실행 중 후보의 설정을 자동으로 재읽어 적용하지 않는다. command가 호출하는 package script/test/config의 변경은 별도 기준 변경 보고에 포함한다. 문자열 고정만으로 실제 기준까지 모두 고정했다고 주장하지 않는다.

정식 gate는 check/verify 모드다. 포맷·코드 생성은 worker가 제출 전에 수행하며, 자동 수정 도구를 gate로 등록하지 않는다. allowed_output_paths는 소스 변경을 허용하는 예외가 아니고 검사 부산물만 지정한다. 명령이 소스를 바꾸면 `check_mutated_source` ERROR로 batch를 중단하고 원인/변경을 보존한다. 읽기 전용 검사로 미반영 포맷/생성 결과를 확인한 경우는 품질 FAIL이며 한도 내 일반 교정 work Attempt로 처리한다. 두 경우 모두 PASS가 아니며 소스 변경을 무조건 스킬/worker 결함으로 단정하지 않는다. 검증용 rd_check는 같은 check 모드를 사용한다.

required CheckSpec이 누락되면 configuration 오류다. `OPEN_UNVERIFIED`, skipped, timed_out를 AllPassed=true로 취급하지 않는다. 선택 검사의 생략은 이유와 적용 정책을 남기고 required 목록에서 임의로 제거하지 않는다.

검사 결과는 `check_id, candidate, command_hash, exit_code?, started/finished, output_artifacts, truncation, observed_changes, verdict`를 가진다. 임시 서버를 띄운 검사는 종료·cleanup을 I03 driver에 위임한다. 코드 오류 exit와 실행 자체 불능을 FAIL/ERROR로 구분한다.

## 4. 기계 검사와 평가의 배치

quick-code: 필요한 기계 검사 → 후보 일치 확인 → A/B 병렬 → Fan-in.
dev-feature: Slice fast → 정한 영역 checkpoint → 단계 종료 full → 최종 A/B.

검증 시작 tx에서 대상·필수 검사·역할과 round를 evaluation batch로 고정한다. 커널 I02의 NextAction/AllocateNextAction이 check effect와 evaluator Attempt를 발급한다. quick work의 verifying과 독립 gate Step은 같은 코드를 사용한다. AI 평가가 없는 답변/계획의 구조·증거 점검도 같은 대상 계약을 쓰되 A/B를 자동 추가하지 않는다.

평가자는 서로 다른 프로세스·세션으로 실행한다. 같은 벤더는 가능하나 구현자 session 또는 A의 내부 대화 기록을 B에 재사용하지 않는다. 공통 입력은 인수 조건·변경·필요 증거·기준/범위 변경 보고다.

기계 검사가 Workspace에 쓰는 동안 A/B를 동시에 시작하지 않는다. A/B는 후보 읽기와 runtime 보고서 쓰기 역할이다. 실제 수정이 발견되면 affected batch를 무효화한다. 읽기 전용 OS sandbox가 구현됐다고 말하지 않는다.

각 evaluator의 기한과 budget을 따로 두고, 한쪽 FAIL/스키마 오류가 다른 쪽의 결과 수집을 자동 취소하지 않게 한다. 공통 Run 취소·예산 소진·후보 변경은 둘 다 중단한다. 평가 Attempt의 종료·정리도 구현 Attempt와 같은 lifecycle을 쓴다.

review 전용 개발 Slice에는 compiler가 `review_deferred`를 파생한다. 필수 fast 증거가 없는 이 단계는 worktree/후보 소유·committed HEAD·허용 범위·검증 시점의 source 재관측을 거친 중간 진전만 인수한다. 가짜 성공 검사나 추가 AI 평가를 만들지 않는다. 동일 batch의 PASS에는 `quality_deferred_to_final` 사유를 남기며 VR 품질 통과로 해석하지 않는다. 임의 호출자가 Target만 선언한 FinishVerification으로 이 인수를 대체할 수 없다.

이 표시는 승인 설정의 수동 opt-out이 아니고 Blueprint에서 파생되어 Step/입력 계약/batch에 고정된다. dev-feature execution의 변경성 work에만 허용하며 뒤에 필수 full 검사와 독립 A/B final gate가 있어야 한다. quick workflow·계획 단계·마지막 Step에서 검사를 생략하는 용도로 사용할 수 없다. dirty/변경된 source는 기존 ERROR를 유지하며 Run terminal 기준은 바뀌지 않는다.

## 5. 판정 schema와 Fan-in

공통 보고서 필수 필드:

```json
{
  "schema_version": "v2",
  "role": "golden_b",
  "target": {"kind": "commit", "commit": {"repo_id": "example-repo", "oid": "example-oid"}},
  "contract_hash": "sha256:example",
  "result": "PASS",
  "coverage": {"reviewed": ["VR-1"], "unreviewed": []},
  "findings": [],
  "evidence_refs": ["artifact-id"]
}
```

artifact 대상은 `target.kind=artifact`와 `artifact: {artifact_id, content_hash}`를 사용한다. 서로 다른 kind/내용 hash/저장소, 둘 다 채운 payload는 거부한다. 빈 문자열·누락·unknown enum·음수 카운트·불일치 후보는 통과하지 않는다. B의 CRITICAL 수는 findings로부터 계산하거나 별도 카운트와 교차 검증한다. 필드 기본값 0을 ‘문제 없음’으로 쓰지 않는다. A의 필수 VR/check 누락도 INCONCLUSIVE다.

batch 결과: 양쪽 스키마·필수 증거 유효 + 같은 후보/계약 + A PASS + B PASS + CRITICAL 0 + 커버리지/지적 일관성일 때만 PASS.

혼합 결과에는 원본 둘을 모두 보존한다. 확정 품질 결함이 있으면 FAIL, 품질 결함 없이 실행 오류면 ERROR, 그 밖의 증거 부족은 INCONCLUSIVE로 요약할 수 있다. 요약이 다른 오류를 지우지 않는다. 게이트를 통과하지 못한 이유 목록은 별도로 유지한다. 통제 관찰은 ID/버전·대상·조치·reason/evidence를 같은 진단에 연결하되 Verdict와 혼동하지 않는다. block은 원인에 따라 대기/교정/실패이며 필수 증거 누락을 승인으로 면제하지 않는다.

JSON 복구 호출도 Attempt/비용 한도 안에서 한다. 파싱 실패를 무제한 repair하지 않는다. 필수 입력이 잘렸으면 평가자가 PASS라고 해도 INCONCLUSIVE다. 큰 결과물의 영역 분할은 P3에서 명시적 coverage manifest로 확장한다.

## 6. EvidenceStore와 수락

EvidenceStore 메서드의 논리 계약은 Stage(bytes/stream), Finalize(hash), Read/Verify(ref), ListOrphans다. 경로는 runtime root 아래에서 생성하고 모델 제공 경로를 그대로 신뢰하지 않는다. 임시·확정 artifact를 구분하고 변경 가능한 파일을 PASS 근거로 사용하지 않는다.

파일 확정 후 커널 tx에서 artifacts ready 참조와 Verdict·Step 상태를 함께 반영한다. 판정 기록 전후 현재 후보·계약·cancel 상태를 다시 확인한다. 파일은 성공하고 DB가 실패하면 orphan이며 Run은 진행하지 않는다.

증거 참조가 없거나 hash가 다르면 수락을 중단한다. 과거 Verdict의 원문은 보존하고 invalidated_at/reason을 기록한다. 이미 인수된 결과에서 증거 손실을 발견하면 상태를 몰래 고쳐 이력을 지우지 않고 경고·재검증 필요를 별도 기록한다.

## 7. 승인과 후보 변경

청사진 승인은 plan revision, 인수 승인은 후보/통합 결과에 묶는다. 한정된 예산 승인은 Run budget에 묶는다. 검사 중 새 후보를 만들면 그 후보에 필요한 결과와 승인을 다시 확인한다. 과거 입력이 그대로인 증거 재사용은 첫 버전에서 하지 않아도 된다.

최종 수락은 `RecordVerdict` 뒤 goal 판단으로 끝난다. 작업 브랜치 Sync나 PR merge는 I07의 별도 단계다. fast PASS가 final acceptance를 대신하지 않는다.

## Go 구현 명세

후보 캡처는 `git status --porcelain=v1 -z --untracked-files=all`, HEAD 조회와 index/변경 manifest를 구조적으로 파싱한다. 파일 이름을 공백/줄바꿈으로 Split하지 않는다. source/allowed output 규칙은 고정 CheckSpec에서 읽고 변경 내용을 휴리스틱으로 버리지 않는다. checker는 `adapters/checks`에서 process primitive를 호출하며 종료 후 후보 상태를 다시 확인한다.

평가 출력 parser는 domain DTO로 decode하되 필수 필드 presence·unknown enum·candidate/contract 일치·역할별 coverage를 검증한다. 파싱/스키마 오류는 품질 PASS가 아니다. 사용량은 파싱 실패한 평가도 기록한다. JSON 재수집/수정도 purpose와 비용 한도 안에서만 한다.

Fan-in 함수는 `(expected roles, candidate, contract, reports, evidence availability)`의 순수 함수로 둔다. A/B 각각의 raw/parsed 결과를 보존하고 누락·오류·품질 결함을 별도 reason으로 만든다. evaluator goroutine의 err로 다른 쪽을 자동 취소하지 않는다. 최종 RecordVerdict tx에서 current batch/plan/generation/cancel을 다시 확인한다.

EvidenceStore의 구현 순서는 다음과 같다.

```text
Stage(reader, maxBytes):
  runtime tmp에 exclusive 파일 생성(0600)
  제한 크기 streaming copy + sha256 + size; write/flush/close 오류 확인
Finalize(staged):
  hash/size 확인; 같은 filesystem의 content-addressed 경로로 확정
  파일 Sync와 상위 디렉터리 내구성 처리를 지원 OS에서 검증
  초기 로컬 FS 구현은 exclusive hard link→대상 디렉터리 Sync→tmp 제거로 기존 객체 덮어쓰기 방지
  이미 같은 hash 경로가 있으면 bytes/hash를 확인하고 재사용
RecordVerdict:
  파일 확정 확인 후 DB tx에서 artifact ready + verdict + Step/event
```

artifact 한도 초과는 실패이며 로그처럼 잘라서 필수 증거로 사용하지 않는다. rename 성공만으로 모든 OS의 전원 장애 내구성을 보장하지 않는다. 공유 filesystem은 초기 지원하지 않는다. DB 실패 뒤 확정 파일은 orphan으로 남고, runtime 파일 정리는 기록 참조와 보존 정책을 따른다. 임시 파일 지우기 실패를 원래 write/DB 오류 대신 반환해 원인을 잃지 않는다.

테스트는 fake 파일 저장 성공/DB 실패뿐 아니라 임시 filesystem에서 실제 write·Finalize·ReadVerify를 수행한다. 같은 hash 중복, 잘린 보고, 후보 변경, 정상 A 도착 직후 B/cancel 경합을 각각 재현한다. T20은 자동 마무리 할당 후 crash까지 포함해 1회 한도가 유지되는지 확인한다.

## 8. 구현 Slice와 인수

| Slice | 구현 | 인수 |
|---|---|---|
| I05-S1 | CandidateRef·변경 manifest | T08/T20 dirty/index/새 파일·암묵적 제출·no-op·검사 중 수정 검출 |
| I05-S2 | CheckSpec/CheckRunner·검증 batch·행동 발급 | T03 미발급 검사 재시작, T21 신뢰 출처, 비변경 계약·필수 명령·timeout |
| I05-S3 | evidencefs + DB 수락 | T10 file/DB 중간 장애, 없어진 증거 |
| I05-S4 | evaluator schema·기존 검증 batch에 독립 A/B 연결 | T09 누락·CRITICAL·잘림·A/B 순서/동시성 |
| I05-S5 | goal·권한·취소 연계 | stale 후보·late PASS가 Done/Sync 생성 못함 |

P1에서는 fake CheckRunner/Evaluator로 상태 경계를, P2에서는 fixture 명령·독립 프로세스로 실제 종료·출력을 검증한다. 모든 테스트에 유료 모델 호출이 필요한 구조를 만들지 않는다.

### 후보 본체와 명시적 후속 작업

artifact 후보는 manifest/보고서 외에 대상 본체의 ready ID·내용 hash·크기를 대조하고 실제 파일을 Verify한다. 후보 채택·검증 시작·최종 판정에서 본체를 재확인한다. 자동 마무리 1회 후의 Decision 답변은 answer 범위와 `decision_resume` 목적을 기록한 별도 후속 Attempt로 연결하며 자동 마무리 횟수를 초기화하지 않는다.

회수 완료와 평가 보고 연결은 같은 tx로 기록한다. Run이 다른 역할의 정리/질문을 기다리거나 취소 중이더라도 기존 역할의 종료·출력은 보존한다. 과거 기록에서 exited 후 연결이 누락됐으면 확정 OutputRef로 복구하고 AI를 다시 호출하지 않는다. checker도 취소 이후 기존 effect의 종료/필수 회수 증거를 기록할 수 있으며, 이 사실이 late PASS의 수락 권한을 부여하지 않는다. 평가자의 소스 변경 관측은 HEAD 일치와 독립된 batch 오류 사유로 보존한다.

### 실제 검사 provider의 소유/회수 계약

검사 요청에는 고정 target뿐 아니라 등록 project에서 확인한 Run workspace resource identity를 함께 전달한다. 실행 전후 WorkspaceProvider의 marker·owner token·canonical path/common-dir·branch·Git 등록 관측을 사용하며 동일 OID의 다른 clone은 후보 증거로 인정하지 않는다.

검사 spawn 이후 오류에서도 확보한 PID/birth/group identity를 버리지 않는다. 즉시 유한 회수를 시도하고, 미해결이면 동일 effect의 recovery payload에 부분 handle을 남긴다. 복구는 기존 operation marker와 저장된 handle을 대조하며 Start를 재호출하지 않는다. 종료/증거가 불명확하면 검사 effect를 성공 처리하지 않는다.

### 공통 검증 진행과 실제 후보 재관측

VerificationDriver는 발급된 check effect를 순서대로 실행/회수하고 공통 AllocateEvaluators로 평가 Attempt를 할당한다. 평가 시작 전과 모든 평가 종료·회수 후에 TargetInspector가 소유 workspace의 실제 HEAD/dirty를 읽는다. 기대 target을 관측값으로 대체하지 않는다. 마지막 관측은 batch ID/version에 묶인 불변 evidence로 저장한 뒤 동일 tx에서 event와 판정을 기록한다.

기계 검사가 소스를 변경하면 RecordCheck tx에서 같은 batch의 미시작 check effect를 cancelled로 기록한다. 실행된 검사 결과·변경 이유는 유지하고, 아직 수행하지 않은 필수 검사를 PASS로 간주하지 않으며 batch ERROR로 종료한다. 이미 실행 중인 작업의 종료/회수는 생략하지 않는다. 취소된 Run의 기존 검사 회수는 가능하지만 새 평가 발급/수락은 불가능하다.

### 실패 대기와 제한된 재작업

초기 자동 교정의 기본은 추가 AI 반복보다 명시적 Decision이다. FAIL/ERROR로 종료한 batch는 원래 Step rejected/errored를 유지하고, 모든 실행·검사 회수를 확인한 뒤 Run을 Waiting(decision)으로 둔다. 사용자 답변은 기존 계약/잔여 예산의 새 decision_resume Attempt에만 적용하며 실패 판정을 PASS로 바꾸지 않는다. 중단은 기존 Run cancel 경로를 사용한다.

새 worker 입력에는 PreviousBatch의 ID/version/target과 실패 검사·평가 증거를 포함한다. 현재 실행 binding의 BatchID와 과거 실패 문맥을 분리한다. 후속 입력 bytes 또는 호출 한도가 부족하면 같은 불변 입력을 반복 조립하지 않고 Waiting(budget)으로 남기며 이미 생성된 작업 공간/증거를 보존한다. 예산 변경/재계획 권한은 별도 명시적 명령의 책임이다.

검사 복구는 CheckSpec 배열 순서보다 우선한다. 아직 pending인 앞 검사 때문에 뒤의 executing 검사를 회수하지 못해서는 안 된다. Run 취소/미지원 workflow에서도 이미 발급된 검사 회수는 수행하며, 새 pending 실행은 원래 활성 batch 권한을 요구한다.

실패 재개 식별은 커널 전용 Decision.VerificationBatchID에 저장한다. worker가 제공한 progress_ref는 자유 형식 진행 자료이며 접두사/내용으로 내부 분기나 권한을 선택하지 않는다. 과거 결정의 스키마 보강도 커널 이벤트의 명시적 결정→batch 연결로만 수행한다.


### 계획 artifact의 공통 검증 연결

`VerificationDriver`는 commit 대상이면 소유 worktree의 실제 HEAD/dirty를 관측하고, artifact 대상이면 DB의 artifact ref가 대상 ID/hash와 일치하는지 확인한 후 EvidenceStore에서 실제 bytes를 검증한다. artifact를 현재 Git HEAD로 바꾸거나 Blueprint를 커밋하도록 강제하지 않는다. 이 관측은 평가자 발급 전과 최종 fan-in에서 모두 수행하며 유실·변조 시 판정을 기록하지 않는다.

plan Step과 뒤따르는 독립 gate는 같은 EvaluationBatch/평가자 발급·회수·판정 경로를 사용한다. gate는 직전 인수 후보를 이어받고 새 producer Attempt를 만들지 않는다. 평가자 입력은 gate의 비어 있는 CurrentAttemptID와 후보를 비교하지 않고, 선행 Step 인수와 직전 후보의 전체 binding·원래 producer의 종료/회수·같은 Run/revision/workspace generation을 확인한다. artifact가 존재한다는 관측만으로 품질 PASS를 만들지는 않으며, 역할별 평가와 필요한 기계 검사의 결과는 별도다. 초기 추가 구현은 artifact 관측과 기존 평가자 fan-in까지다. Blueprint의 기계 검사 연결·청사진 승인·dev-feature 활성화는 후속 단위이고, 기존 프로세스 CheckRunner를 artifact에 적용하는 fallback은 없다.
