> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

# I05 — 후보·기계 검사·독립 평가·증거

[오버뷰](README.md) · P1 fake / P2 실제 · 선행 [I00](00-contracts.md)~[I03](03-execution-lifecycle.md) · 컨텍스트 [I04](04-skills-and-interfaces.md)

## 1. 책임

예정 위치: `internal/kernel/verification.go`, `internal/workflow/gates.go`, `internal/adapters/evidencefs/`, 검사 실행 어댑터. AI 호출은 기존 AgentExecutor를 사용하고 별도 실행 루프를 만들지 않는다.

작업자의 보고는 검증 위치·재현 절차에 대한 입력이다. 보고의 PASS, 프로세스 exit 0, 파일 존재 하나만으로 Step을 수락하지 않는다. 기계 검사와 AI 평가는 한 후보·계약에 연결한다.

## 2. 후보 확정

입력은 종료·필수 정리가 확인된 worker Attempt와 유지 중인 Workspace reservation이다. 후보 확정은 다음을 수행한다.

1. base/progress OID와 현재 HEAD·index·소스 상태를 읽는다.
2. 원래 사용자 dirty 입력과 작업 결과가 구분됐는지 확인한다. 불명확하면 자동 commit/reset하지 않는다.
3. 미커밋 결과를 포함할 경우 대상 파일을 manifest로 확정한다. 새 소스 파일도 검사하고 artifact·시크릿·허용되지 않은 임시 파일은 제외한다. 범위 초과는 보고/재분류 대상이며 무조건 삭제하지 않는다.
4. 커밋을 만들거나 제출 HEAD를 채택하고 CandidateRef와 base 대비 변경 manifest를 저장한다.
5. 검사가 읽을 알려진 입력과 generated output을 구분한다. 체크 전후 후보 소스가 바뀌면 새 후보로 되돌린다.

초기에는 일반 snapshot engine이나 검증 cache를 만들지 않는다. Git OID는 결과물 identity이며 숨은 환경·ignored 입력까지 고정됐다는 뜻은 아니다. known external input은 검사 manifest에 기록하고 재현 불가 여부를 표시한다.

## 3. CheckSpec

```text
CheckSpec:
  id, version, profile(fast|checkpoint|full|integration)
  command + args 또는 명시적 shell command
  project-relative cwd
  timeout, required, expected_exit_codes
  trusted_definition_hash
  known_input_paths, allowed_output_paths
```

정의는 Run 시작 시 trusted 설정에서 고정한다. 실행 중 후보의 설정을 자동으로 재읽어 적용하지 않는다. command가 호출하는 package script/test/config의 변경은 별도 기준 변경 보고에 포함한다. 문자열 고정만으로 실제 기준까지 모두 고정했다고 주장하지 않는다.

required CheckSpec이 누락되면 configuration 오류다. `OPEN_UNVERIFIED`, skipped, timed_out를 AllPassed=true로 취급하지 않는다. 선택 검사의 생략은 이유와 적용 정책을 남기고 required 목록에서 임의로 제거하지 않는다.

검사 결과는 `check_id, candidate, command_hash, exit_code?, started/finished, output_artifacts, truncation, observed_changes, verdict`를 가진다. 임시 서버를 띄운 검사는 종료·cleanup을 I03 driver에 위임한다. 코드 오류 exit와 실행 자체 불능을 FAIL/ERROR로 구분한다.

## 4. 기계 검사와 평가의 배치

quick-code: 필요한 기계 검사 → 후보 일치 확인 → A/B 병렬 → Fan-in.
dev-feature: Slice fast → 정한 영역 checkpoint → 단계 종료 full → 최종 A/B.

평가자는 서로 다른 프로세스·세션으로 실행한다. 같은 벤더는 가능하나 구현자 session 또는 A의 내부 대화 기록을 B에 재사용하지 않는다. 공통 입력은 인수 조건·변경·필요 증거·기준/범위 변경 보고다.

기계 검사가 Workspace에 쓰는 동안 A/B를 동시에 시작하지 않는다. A/B는 후보 읽기와 runtime 보고서 쓰기 역할이다. 실제 수정이 발견되면 affected batch를 무효화한다. 읽기 전용 OS sandbox가 구현됐다고 말하지 않는다.

각 evaluator의 기한과 budget을 따로 두고, 한쪽 FAIL/스키마 오류가 다른 쪽의 결과 수집을 자동 취소하지 않게 한다. 공통 Run 취소·예산 소진·후보 변경은 둘 다 중단한다. 평가 Attempt의 종료·정리도 구현 Attempt와 같은 lifecycle을 쓴다.

## 5. 판정 schema와 Fan-in

공통 보고서 필수 필드:

```json
{
  "schema_version": "v2",
  "role": "golden_b",
  "candidate_oid": "example-oid",
  "contract_hash": "sha256:example",
  "result": "PASS",
  "coverage": {"reviewed": ["VR-1"], "unreviewed": []},
  "findings": [],
  "evidence_refs": ["artifact-id"]
}
```

빈 문자열·누락·unknown enum·음수 카운트·불일치 후보는 통과하지 않는다. B의 CRITICAL 수는 findings로부터 계산하거나 별도 카운트와 교차 검증한다. 필드 기본값 0을 ‘문제 없음’으로 쓰지 않는다. A의 필수 VR/check 누락도 INCONCLUSIVE다.

batch 결과: 양쪽 스키마·필수 증거 유효 + 같은 후보/계약 + A PASS + B PASS + CRITICAL 0 + 커버리지/지적 일관성일 때만 PASS.

혼합 결과에는 원본 둘을 모두 보존한다. 확정 품질 결함이 있으면 FAIL, 품질 결함 없이 실행 오류면 ERROR, 그 밖의 증거 부족은 INCONCLUSIVE로 요약할 수 있다. 요약이 다른 오류를 지우지 않는다. 게이트를 통과하지 못한 이유 목록은 별도로 유지한다.

JSON 복구 호출도 Attempt/비용 한도 안에서 한다. 파싱 실패를 무제한 repair하지 않는다. 필수 입력이 잘렸으면 평가자가 PASS라고 해도 INCONCLUSIVE다. 큰 결과물의 영역 분할은 P3에서 명시적 coverage manifest로 확장한다.

## 6. EvidenceStore와 수락

EvidenceStore 메서드의 논리 계약은 Stage(bytes/stream), Finalize(hash), Read/Verify(ref), ListOrphans다. 경로는 runtime root 아래에서 생성하고 모델 제공 경로를 그대로 신뢰하지 않는다. 임시·확정 artifact를 구분하고 변경 가능한 파일을 PASS 근거로 사용하지 않는다.

파일 확정 후 커널 tx에서 artifacts ready 참조와 Verdict·Step 상태를 함께 반영한다. 판정 기록 전후 현재 후보·계약·cancel 상태를 다시 확인한다. 파일은 성공하고 DB가 실패하면 orphan이며 Run은 진행하지 않는다.

증거 참조가 없거나 hash가 다르면 수락을 중단한다. 과거 Verdict의 원문은 보존하고 invalidated_at/reason을 기록한다. 이미 인수된 결과에서 증거 손실을 발견하면 상태를 몰래 고쳐 이력을 지우지 않고 경고·재검증 필요를 별도 기록한다.

## 7. 승인과 후보 변경

청사진 승인은 plan revision, 인수 승인은 후보/통합 결과에 묶는다. 한정된 예산 승인은 Run budget에 묶는다. 검사 중 새 후보를 만들면 그 후보에 필요한 결과와 승인을 다시 확인한다. 과거 입력이 그대로인 증거 재사용은 첫 버전에서 하지 않아도 된다.

최종 수락은 `RecordVerdict` 뒤 goal 판단으로 끝난다. 작업 브랜치 Sync나 PR merge는 I07의 별도 단계다. fast PASS가 final acceptance를 대신하지 않는다.

## 8. 구현 Slice와 인수

| Slice | 구현 | 인수 |
|---|---|---|
| I05-S1 | CandidateRef·변경 manifest | T08 dirty/index/새 파일·검사 중 수정 검출 |
| I05-S2 | CheckSpec/CheckRunner | 필수 명령 미설정·timeout·generated output·기준 변경 |
| I05-S3 | evidencefs + DB 수락 | T10 file/DB 중간 장애, 없어진 증거 |
| I05-S4 | evaluator schema·독립 batch | T09 누락·CRITICAL·잘림·A/B 순서/동시성 |
| I05-S5 | goal·권한·취소 연계 | stale 후보·late PASS가 Done/Sync 생성 못함 |

P1에서는 fake CheckRunner/Evaluator로 상태 경계를, P2에서는 fixture 명령·독립 프로세스로 실제 종료·출력을 검증한다. 모든 테스트에 유료 모델 호출이 필요한 구조를 만들지 않는다.
