# V2.4 상세 구현 문서 설계 리뷰

> 과거 검토 기록. 현재 작업 범위는 [구현 계획](../../../HARNESS_FEEDBACK_IMPLEMENTATION.md)을 따른다.

- 대상: [HARNESS_V2_4_DESIGN.md](../../../HARNESS_V2_4_DESIGN.md), [harness-v2.4-implementation/](../../../harness-v2.4-implementation/README.md) README·I00~I12
- 작성일: 2026-12-07
- 상태: 리뷰 결과. 대상 문서는 수정하지 않았다.
- 범위: V2.4 문서 묶음만 기준으로 했다. 이전 버전 문서와 이전 리뷰는 참고하지 않았다.

## 0. 리뷰 방법과 읽는 법

1. 문서 14개(설계 본문 + README + I00~I12)를 처음부터 끝까지 모두 읽었다.
2. 의심 지점이 생기면 같은 개념을 다루는 다른 문서를 검색해서, 정말 정의가 없거나 서로 어긋나는지 대조했다. 한 문서의 표현만으로 판단한 항목은 넣지 않았다.
3. 세부 표현, 이름, 기본값 숫자처럼 구현 중에 고쳐도 되는 것은 제외했다. 남긴 것은 아래 두 종류뿐이다.
   - **계약 공백:** 구현자가 반드시 결정해야 하는데 문서가 정하지 않았고, 구현자마다 다르게 만들면 I00/I01부터 재작업이 생기는 것
   - **정책 모순:** 문서끼리, 또는 한 문서 안의 규칙끼리 동시에 만족할 수 없는 것

각 항목은 README §8의 리뷰 형식을 따른다: 근거 → 깨지는 계약 → 재현 시나리오 → 최소 수정 → 영향 문서. 수정안은 **방향**이며 이름과 필드는 구현하면서 정하면 된다.

| 등급 | 의미 | 결정 시점 |
|---|---|---|
| **A** | P0/P1 계약(I00·I01·I02)에 들어가야 하는 것. 늦으면 상태 머신과 스키마를 다시 짜야 함 | G0 전 |
| **B** | 해당 단위 착수 전에 정하면 되는 것. 정하지 않으면 운영에서 반복적으로 멈춤 | 해당 단위 착수 전 |
| **C** | 지금 정하면 비용이 거의 없고, 나중에 정하면 스키마 변경이 필요한 것 | G0 전 권장 |

## 1. 총평

문서 묶음의 골격은 튼튼하다. 다음 내용은 문서 간에 일관되게 정의돼 있어서 그대로 구현하면 된다.

- 실행권(claim)
- 상태 CAS
- Attempt 생명주기(Start → Observe → Stop → Collect → Cleanup)
- 증거의 파일 → DB 순서
- 취소와 늦은 결과 처리
- Sync와 보호 브랜치 인수의 분리
- 결정 요청(needs_decision)
- quota 대기
- 실행 입력 기록

Go 패키지 구조(§5)도 자연스럽다.

문제는 주로 **세 군데의 이음매**에 몰려 있다.

- **실행 주체:** "검증 단계의 일을 누가 발급하느냐"가 정해져 있지 않다(V-01).
- **규칙 충돌:** "작업자 커밋만 후보"라는 규칙과 "검사가 소스를 바꾸면 새 후보"라는 규칙이 충돌한다(V-02).
- **신뢰 출처:** 검사 설정·스킬을 "고정"하는 규칙만 있고 "어떻게 앞으로 옮기느냐"가 없다(V-03). 하네스로 하네스를 개발하는 단계로 넘어가면 바로 부딪히는 문제다.

| ID | 등급 | 제목 | 주 영향 |
|---|---|---|---|
| V-01 | A | 검증 단계의 실행 주체와 Step 단위가 정해지지 않음 | I00, I01, I02, I05, I06, I08 |
| V-02 | A | "작업자 커밋만 후보"와 "소스를 바꾸는 검사"의 충돌 | I05, 설계 §9.1·§9.2 |
| V-03 | B | 신뢰 출처(검사 설정·스킬)를 앞으로 옮기는 절차 없음 — 자기 개발에서 바로 막힘 | I04, I05, I09, I12 |
| V-04 | B | 읽기 역할(inquiry·planning)의 실행 위치 미정 | I02, I03, I06 |
| V-05 | B | 국소 복구의 실제 방법이 "의미 의존성은 추정하지 않는다"와 양립하지 않음 | I08 |
| V-06 | C | needs_decision 제출 시 작업 트리 규칙 없음 — 결정을 기다리는 동안 프로젝트 공간이 멈춤 | I00, I02, I05 |
| V-07 | C | 판정 대상이 commit OID로만 정의됨 | I00, I01, I05, I08 |

## 2. 항목별 상세

### V-01 [A] 검증 단계의 실행 주체와 Step 단위가 정해지지 않음

**근거:** 문서마다 Step을 서로 다른 단위로 쓰고 있다.

- **I00 §3·§8.2:** Step 상태에 `submitting → verifying → accepted/rejected`가 들어 있다. 검증이 **작업 Step 안의 한 단계**라는 모델이다.
- **I01:** `steps.current_evaluation_batch_id`, `evaluation_batches.step_id`도 같은 모델이다.
- **I02 §3:** dispatcher는 `ready` Step만 claim한다. claim tx가 만드는 Attempt는 하나다("allocate attempt"). 그런데 같은 절에 "기존 검증 주기의 허용 역할 확인"이라는 문구가 있어서, 평가 역할도 claim 경로로 들어오는 것처럼 읽힌다.
- **I06 §3:** "Step" 열에 `짧은 계약 → 구현 → 기계 검사 → 독립 A/B`를 나열한다. 검사와 A/B가 **별도 Step**인 것처럼 읽힌다. 반면 I06 Go 명세의 `Definition`은 `Steps`와 `RequiredGates`를 따로 둔다.
- **I08 §2:** `full`, `A/B`가 모든 Slice가 끝난 뒤의 독립 단계다. 이 단계에는 후보를 만든 worker Attempt가 없으므로, "작업 Step 안의 verifying" 모델에 들어갈 자리가 없다.
- **I03 §7 재시작 순서:** 미완료 Attempt, effect, reservation, resource만 조회한다. Step이 `verifying`인데 아직 batch나 검사 effect가 만들어지지 않은 상태(검증 Attempt 발급 직전 crash)를 누가 다시 진행시키는지 정의가 없다.
- **I05 §2·I00 §8.2:** `submission_incomplete`일 때 "같은 Step의 자동 마무리 Attempt"를 발급한다고 했다. 하지만 전이표에는 `submitting → (마무리용 ready)` 경로가 없다. `submitting → blocked`로 가려면 wait reason이 필요한데, 자동 마무리는 사용자 대기가 아니다.

**깨지는 계약:** 다음 세 가지가 정의되지 않았다. 이 셋은 I00의 순수 전이 함수, I01 스키마, I02 dispatcher 모양을 결정하고, G1(fake A/B 포함)의 범위이기도 하다.

- 기계 검사 effect와 A/B·마무리 Attempt를 누가 발급하는가
- 그 발급이 claim과 같은 원자적 규칙(예산 예약, start effect, 실행권 확인)을 따르는가
- 재시작 후 누가 이어서 진행하는가

**재현 시나리오:**
- 구현자 X는 검증을 kernel의 별도 "verification driver"가 Step `verifying` 동안 직접 Attempt를 만드는 방식으로 짠다. 구현자 Y는 checks, A/B, full을 별도 gate Step으로 만들어 dispatcher가 claim하게 짠다. 두 방식은 예산 예약 위치, reservation 유지 규칙, 재시작 경로가 모두 다르다.
- 첫 방식으로 가면 dev-feature의 `full`과 최종 A/B를 어느 Step에 붙일지 P3에서 다시 설계해야 한다.

**최소 수정:** I00에 다음을 고정한다.

1. **Step 종류:** `work`(worker가 후보를 만든다), `gate`(고정 후보에 검사·평가만 한다, worker 없음), `plan`(산출물 artifact를 만든다).
   - quick-code는 `work`의 verifying 안에서 검사와 A/B를 해도 된다.
   - dev-feature의 `full`과 최종 A/B는 `gate` Step이다.
   - 두 모델 중 하나만 고르고 싶다면, **모든 검증을 gate Step으로** 두는 쪽이 재시작과 claim 경로를 하나로 만든다.
2. **발급 경로를 하나로:** Attempt와 검사 effect 발급은 모두 하나의 `AllocateInCycle` tx 규칙(현재 reservation, generation, 예산, 취소 확인, start effect)을 따른다. dispatcher claim과 검증 구동이 이 규칙을 공유한다.
3. **재시작 규칙:** 재시작 reconcile에 "`verifying`/gate Step인데 다음 할 일이 발급되지 않은 경우"를 넣는다. DB 상태만으로 다음 행동을 다시 계산할 수 있어야 한다.
4. **마무리 전이:** `submitting → ready(purpose=submission_finalize)` 전이를 넣는다. 조건은 사용자 대기 없음, reservation `held` 유지, 마무리 할당 이력 0이다.

**영향 문서:** I00 §3·§8.2·§8.3, I01 `steps`·`attempts`, I02 §3·Go 명세, I03 §7, I05 §2·§4, I06 §2·§3, I08 §2.

### V-02 [A] "작업자 커밋만 후보"와 "소스를 바꾸는 검사"의 충돌

**근거:**
- **설계 §9.1, I05 §2-3:** 후보는 작업자가 커밋한 HEAD다. 하네스는 자동 커밋하지 않는다.
- **설계 §9.2:** "포맷터가 소스를 바꾸면 새 후보로 검사한다."
- **I05 §2-5:** "체크 전후 후보 소스가 바뀌면 새 후보로 되돌리고 **필요한 마무리 Attempt에서 커밋**."
- **I05 §2:** 마무리 Attempt는 Step당 **최대 1회**이고, 초과하면 `Waiting(decision)`이다.
- **I05 §3:** CheckSpec에는 `allowed_output_paths`만 있고, 소스를 고쳐도 되는 검사인지 표시하는 항목이 없다.

**깨지는 계약:** 소스를 바꾸는 검사(`gofmt -w`, `prettier --write`, `eslint --fix`, 코드 생성)는 흔한 프로젝트 검사 명령이다. 이런 검사가 하나라도 required에 있으면 다음 일이 생긴다.
- 매 Run마다 검사 뒤 dirty가 생긴다.
- AI 마무리 Attempt를 커밋 하나 하자고 호출한다.
- worker 쪽 미완료로 이미 1회를 썼다면 바로 사용자 결정 대기로 간다.

"하네스는 커밋하지 않는다"와 "검사 결과를 새 후보로 쓴다"를 동시에 만족시킬 방법이 없다.

**재현 시나리오:** quick-code의 required check가 `npm run lint -- --fix`인 프로젝트에서, worker가 정상 커밋하고 종료한다. 검사 뒤 소스 2줄이 바뀐다. 자동 마무리 Attempt가 AI를 다시 띄워 커밋한다. 다음 Run도 똑같다. worker가 한 번 dirty로 끝난 Run은 결정 대기로 멈춘다.

**최소 수정:** CheckSpec에 `mutates_source: false`를 기본값으로 두고 규칙을 하나로 고정한다.
- required 검사는 **소스를 바꾸지 않는 모드**(`--check`, `--verify` 등)로 등록한다.
- 검사 중 소스가 바뀌면 그 검사는 FAIL이다(사유: "포맷·생성 결과 미반영"). worker 교정 경로로 보내며, 마무리 Attempt 한도와는 별개다.
- 소스를 고치는 도구는 worker가 작업 중에 `rd_check`나 자체 실행으로 돌리게 한다. 지시문(ContextAssembler)에 "제출 전 포맷·생성 실행"을 넣는다.
- 설계 §9.2와 I05 §2-5에서 "새 후보로 검사", "마무리 Attempt에서 커밋" 문구를 이 규칙으로 바꾼다.

**영향 문서:** 설계 §9.2, I05 §2·§3, I06 §4(지시문), I11 T08.

### V-03 [B] 신뢰 출처(검사 설정·스킬)를 앞으로 옮기는 절차 없음

**근거:**
- **설계 §9.3, I05 §3, I02 §2:** 검사 설정은 "프로젝트 등록이 지정한 승인 commit/blob 또는 runtime snapshot"에서 Run 시작 시 고정한다. 후보 설정을 다시 읽지 않는다.
- **I04 §2·Go 명세:** 스킬은 "승인된 root의 파일 reader"에서 읽어 snapshot한다. 이 root가 어떤 checkout의 어떤 revision인지는 정의가 없다.
- **I09 §5:** 스킬은 "발행 승인 후 새 version/commit 기록 → 다음 Run부터 적용"한다.
- **I12 §5:** `<state-dir>/projects/`에 "승인된 등록 설정·신뢰 snapshot"이 있다.

문서 묶음 전체를 검색해 보면 다음 절차가 없다.
- 승인 revision을 언제, 누가, 어떤 명령으로 전진시키는가
- 스킬 root가 작업 디렉터리인가 고정 revision인가

**깨지는 계약:**
- **전진 절차가 없으면:** 신뢰 설정이 등록 시점에 영원히 머문다. 프로젝트가 테스트 스크립트를 바꾸면 고정 명령과 실제 저장소가 어긋나 검사가 계속 ERROR가 난다. 아니면 구현자가 "최신 base에서 읽기"로 우회한다. 후자는 §9.3의 의도를 무너뜨린다.
- **스킬 root가 살아 있는 작업 디렉터리면:** "발행"이라는 사건이 없다. 승인 전 draft 편집이 다음 Run에 바로 섞인다.
- **자기 개발에서는 더 직접적이다.** dev-automation 저장소는 하네스 소스이자 스킬 원본이고, 동시에 관리 작업 공간이 된다. 관리 공간과 스킬 root가 같은 디렉터리를 가리키면, skill-evolution이나 control-change Run이 작업 중인 미승인 내용을 다른 Run이 스킬로 읽는다.

**재현 시나리오:**
1. 하네스로 하네스를 개발하는 첫 주에 skill-evolution Run이 `skills/x/SKILL.md`를 고친다.
2. 같은 저장소를 관리 공간(managed_directory)이자 스킬 root로 등록해 뒀다.
3. 결정 대기 중에 다른 Run이 시작되면, 승인되지 않은 x를 스킬 bundle로 snapshot한다.
4. 반대로 control-change로 검사 설정을 바꿔 merge해도, 신뢰 revision을 옮길 방법이 없다. 다음 Run은 계속 옛 검사를 돌린다.

**최소 수정:**
1. 신뢰 출처(검사 설정, 스킬 root)는 항상 **고정 revision에서 읽는다**(git object 또는 runtime snapshot). 작업 디렉터리를 직접 읽지 않는다. 관리 작업 공간을 신뢰 출처로 등록하는 것은 거절한다.
2. **전진 명령**을 사용자/운영 API로 둔다(예: `rd-harness project trust-advance <project> --to <oid>`). 권장 기본값은 "보호 브랜치나 지정 브랜치에 병합된 commit으로만 전진, 사람 확인"이다. 전진 이력(이전→이후 revision, 승인자, 사유)을 기록한다.
3. skill-evolution과 control-change의 "발행"을 이 전진과 같은 사건으로 정의한다. "다음 Run부터 적용"의 의미가 여기서 확정된다.
4. 진행 중 Run은 기존 snapshot을 유지한다(현재 규칙 그대로).

**영향 문서:** 설계 §9.3·§11·§12, I04 §2·§3, I05 §3, I09 §5·§6, I12 §4·§5. 자기 개발을 시작하기 전(P2 말)에 필요하다.

### V-04 [B] 읽기 역할(inquiry·planning)의 실행 위치 미정

**근거:**
- **I03 §2:** StartRequest에는 `cwd`가 필요하다.
- **I06 §7 Go 명세:** inquiry는 "Workspace/코드 gate를 강제하지 않는다."
- **I02 §2, 설계 §5:** bootstrap planning은 "읽기 역할".
- **I02 §3, 설계 §6.2:** "독립 조회도 변경 중인 workspace를 고정 후보로 간주하지 않는다."
- **I00 §8.4:** "독립 조회/계획은 별도 역할 … 처음부터 N개 병렬을 구현할 필요는 없다."

정리하면, 이 Attempt들이 **어느 디렉터리에서 어떤 revision을 보고 실행되는지**, 그리고 변경성 동시성 1의 슬롯을 쓰는지가 어디에도 없다.

**깨지는 계약:** 코드에 대한 질문이나 계획은 저장소를 읽어야 한다. 위치가 정해지지 않으면 구현자는 둘 중 하나를 택한다.
- 관리 공간을 cwd로 준다. 다른 Run의 작업 중 트리를 읽게 되어, 금지한 일을 하게 된다.
- 사용자 원본 checkout을 cwd로 준다. 사용자 dirty 상태를 읽고, 느슨한 통제 전제에서 에이전트가 사용자 작업 디렉터리에 쓸 수도 있다.

**재현 시나리오:** quick-code Run이 관리 공간에서 구현 중일 때 같은 프로젝트에 inquiry가 들어온다. inquiry 답변이 반쯤 수정된 코드를 근거로 나오거나, 변경성 슬롯이 비기를 기다리느라 채팅 질문이 수십 분 밀린다.

**최소 수정:** WorkspaceProvider에 **읽기 전용 view** 모드를 하나 추가한다.
- 지정한 revision(기본은 프로젝트 기준 브랜치 tip)의 임시 `git worktree add --detach`나 그에 준하는 사본에서 실행한다.
- 의존성 bootstrap 없이 쓰고, 끝나면 정리한다.
- 이 모드는 변경성 슬롯과 reservation을 쓰지 않는다. 읽는 revision은 실행 입력 manifest에 기록한다.
- 쓰기를 OS로 막지는 않는다(통제 전제 유지). 다만 view에서 생긴 변경은 결과로 쓰지 않는다.

**영향 문서:** I00 §8.4, I02 §3, I03 §2·§6, I06 §3.

### V-05 [B] 국소 복구의 실제 방법이 "의미 의존성은 추정하지 않는다"와 양립하지 않음

**근거:**
- **I08 §5:** 영역 복구는 "checkpoint의 필요한 범위를 현재 이력 위 새 복구 commit으로 적용 … 영향 밖 진전·통합 base 변경을 보존"한다.
- **I08 Go 명세:** effect spec에 "source checkpoint OID, 경로/영향 Slice"를 기록하고 **하네스가** 복구 commit을 만든다.
- **I08 §5:** 같은 문서에 "같은 파일을 두 Slice가 순차 수정하는 것은 정상"이라는 문장이 있다. Go 명세에는 "파일명만으로 완전한 의미 의존성을 추정하지 않는다"가 있다.

**깨지는 계약:** 경로 단위로 checkpoint 내용을 되살리면, 같은 파일을 고친 영향 밖 Slice의 변경도 함께 지워진다. "영향 밖 진전 보존"을 결정론적 커널이 기계적으로 보장할 방법이 없다. 그러다 보니 구현자는 path restore와 revert 중 아무거나 고르게 되고, 충돌이 났을 때 갈 경로도 없다.

**재현 시나리오:**
1. Slice 2와 Slice 4가 `service.go`를 각각 수정했다.
2. Slice 3 실패로 Slice 3~4를 영역 복구한다.
3. 경로 복원 방식이면 Slice 2의 `service.go` 변경까지 사라진다.

**최소 수정:**
- 복구 방법을 **영향 Slice들의 progress 구간(`progress_{i-1}..progress_i`)을 역순으로 revert하는 새 commit**으로 고정한다. Slice별 progress commit은 I08-S2에서 이미 기록한다.
- revert 충돌이 나면 하네스가 해결하지 않는다. 같은 Run의 복구용 변경성 Attempt(에이전트)로 보내거나 결정 대기로 둔다.
- 전체 범위 복구만 checkpoint 트리를 통째로 복원한다.

P3 범위이므로 I08 착수 전에 정하면 된다.

**영향 문서:** 설계 §9.5, I08 §5·Go 명세, I11 T11.

### V-06 [C] needs_decision 제출 시 작업 트리 규칙 없음

**근거:**
- **I00 §6:** needs_decision에는 "진행 참조"가 있지만, 그것이 commit이어야 하는지 정의가 없다. completed에는 "committed HEAD" 규칙이 있고 dirty면 `submission_incomplete` + 마무리 Attempt 경로가 있는데, needs_decision에는 대응 규칙이 없다.
- **I03 §6, I00 §8.4:** 진행이 보존돼 재구성 가능할 때만 공간을 반환하고, 그렇지 않으면 공간을 blocked로 둔다.

**깨지는 계약:** 에이전트가 미커밋 상태로 질문하고 종료하면 공간이 blocked가 된다. 결정은 사람 응답이라 수 시간이 걸릴 수 있다. 관리 공간 1개 모드에서는 그동안 그 프로젝트의 다른 Run이 모두 멈춘다.

**최소 수정:** needs_decision도 제출 시 작업 트리가 clean이어야 한다(진행 참조 = commit OID). dirty면 completed와 같은 `submission_incomplete` 경로를 쓴다. 지시문에 "질문 전에 진행을 커밋"을 넣는다. 그러면 결정 대기가 항상 공간을 반환할 수 있다.

**영향 문서:** I00 §6, I02 §4·§7, I04 §3.1, I05 §2.

### V-07 [C] 판정 대상이 commit OID로만 정의됨

**근거:**
- **I00 §4:** `CandidateRef.CommitOID`
- **I01:** `verdicts.candidate_oid`, `evaluation_batches.candidate_oid`
- **I05 §5:** 보고서 필수 필드 `candidate_oid`
- **I08 §2:** Gate 0은 Blueprint(artifact)에 대해 "기계 점검 + 필요한 AI 점검 → 유효 PASS"를 낸다. 대상은 commit이 아니라 artifact다.

**깨지는 계약:** P3 Gate 0의 Verdict를 넣을 자리가 스키마에 없다. 결국 Blueprint를 저장소에 커밋하도록 강제하거나, 판정 테이블을 바꿔야 한다.

**최소 수정:** 판정 대상을 `{kind: commit|artifact, id}`로 정의한다. 지금 I00과 I01에 넣으면 비용이 거의 없다.

**영향 문서:** I00 §4, I01 `verdicts`·`evaluation_batches`, I05 §5, I08 §2.

## 3. 재검증 결과 — 후보였다가 뺀 항목

한 문서만 보고 문제라고 생각했다가, 다른 문서에서 이미 정의를 찾았거나 구현 중에 다뤄도 되는 것으로 판단해 뺀 항목이다.

| 후보 | 뺀 이유 |
|---|---|
| 에이전트 직접 push와 하네스 Sync 충돌 | 후보는 종료 시점 HEAD라서 에이전트 push는 그 조상이다. 원격이 앞서 있는 경우도 I07 §3이 "이력에만 존재 / 다른 tip"으로 구분한다 |
| 결정 대기 중 공간 반환 시 다른 Run이 진행을 덮어씀 | I01 `run_workspaces`가 Run별 branch·OID를 공간 점유와 분리해 보존하고, 재사용 조건(I03 §6)이 정의돼 있다. 남는 문제는 dirty 질문뿐이라 V-06으로 좁혔다 |
| 전역 변경성 동시성 1이 다른 프로젝트까지 막음 | 초기 선택으로 명시했고 설정값이다(README §9). 구조 문제가 아니다 |
| 평가자 보고 전달 방식(rd_submit인지 출력 파싱인지) | I05 Go 명세의 parser로 충분하다. 어댑터 구현 세부다 |
| `SetMaxOpenConns(1)`에서 읽기와 쓰기 경합 | 로컬 단일 사용자 규모에서 자연스럽고, 시작값으로 명시했다 |
| Run waiting 사유는 하나인데 Step blocked는 여러 개일 수 있음 | P1~P2는 Step을 순차 실행한다. P3 병렬은 비목표다 |
| 관리 공간을 사용자 본인의 작업 checkout으로 등록하는 실수 | 등록 시 검증할 구현 세부다. 단, 신뢰 출처와 겹치는 경우는 V-03에 포함했다 |
| Node 스킬 검증기 유지와 Go 통일의 모순 | 설계 §3과 I11 §4가 "동등성 확인 후 교체, 그 전엔 node 의무 유지"로 일관되게 정리했다 |

## 4. Go 구조의 자연스러움

요청대로 특정 언어나 프레임워크를 강요하지 않고, 현재 구조가 Go에서 자연스러운지만 봤다.

- **`domain / ports / kernel / workflow / adapters / app`:** Go에서 흔한 포트-어댑터 구성이다. `workflow`가 kernel을 import하지 않게 계획 자료형을 domain에 두는 것(I12 §2)이 맞는 방향이다.
- **`ports` 단일 패키지:** Go 관례는 "인터페이스는 쓰는 쪽에서 정의"지만, 커널이 유일한 소비자인 구조에서는 단일 `ports`도 자연스럽다. 주의할 점은 `StateTx` 하나가 모든 테이블 메서드를 떠안는 것이다. I01이 "Slice별로 필요한 메서드만 추가"를 이미 적어 두었으니, 리뷰 때 그 규칙만 지키면 된다.
- **공유 `process` primitive:** AI CLI, Git, 검사가 하나의 종료·로그 코드를 쓰는 것은 중복을 줄이는 자연스러운 선택이다. 별도 러너 서비스가 아니라고 명시한 것도 맞다.
- **`api` / `protocol` / `mcp` 분리와 serve 단일 writer:** CLI와 stdio MCP가 daemon의 클라이언트가 되는 구조는 SQLite 단일 writer와 잘 맞는다.
- **dispatcher의 wake channel, timer, 주기 조회 select (I02):** Go의 표준적인 패턴이다.

구조적으로 애매한 곳은 V-01 하나뿐이다. "Step이 작업 단위냐, 게이트를 포함한 진행 단위냐"는 Go 문제가 아니라 도메인 모델 문제다. 그래서 언어 선택과 무관하게 I00에서 정해야 한다.

## 5. 반영 순서 제안

1. **G0 전:** V-01(Step 종류·발급 경로·재시작·마무리 전이) → V-02(소스를 바꾸지 않는 required 검사) → V-06, V-07(작은 계약 추가).
2. **P2 첫 실제 provider 전:** V-04(읽기 전용 view).
3. **자기 개발 시작 전(P2 말):** V-03(신뢰 출처 고정 revision + 전진 명령, 관리 공간과의 분리).
4. **I08 착수 전:** V-05(slice 구간 revert + 충돌 시 에이전트/결정).
