> **보관 문서 — 현재 구현 기준 아님.** 2026-12-07 V2.4로 대체. [현재 설계](../../../HARNESS_V2_4_DESIGN.md)를 먼저 읽는다. 아래는 당시 논의·제안이며 현재 지시로 적용하지 않는다.

# I08 — 개발 workflow·Slice·체크포인트

[오버뷰](README.md) · P3 · 선행 [I06](06-quick-workflows.md), [I07](07-git-integration.md) · 검증 [I05](05-verification.md)

## 1. 범위

예정 위치: `internal/workflow/development.go`, 계획 schema, checkpoint/복구 조율. 기존 kernel·lifecycle·verifier를 조합한다. 개발 workflow 전용 worker나 별도 락을 만들지 않는다.

## 2. 단계와 산출물

| 단계 | 산출물 | 다음 조건 |
|---|---|---|
| Frame | 목표, 인수 조건, 제한, 미결 사실/결정 | 필수 미결 해소 |
| Blueprint | VR-ID, Slice, 범위, 의존 관계, checkpoint, 검증 계획 | Gate 0 |
| Gate 0 | schema/경계/검증 가능성의 기계 점검 + 필요한 AI 점검 | 유효 PASS + 청사진 승인 |
| Slice 실행 | 후보·fast 증거·범위 변경 보고 | 해당 Slice 인수 조건 충족 |
| 영역 checkpoint | 영역 검증·복구 커밋·완료 범위 | 필요 Sync 후 다음 영역 |
| full | 전체 기계 검사 | required 모두 PASS |
| A/B | 독립 최종 평가·커버리지 | 최종 Fan-in |
| 인수 | validated/Sync/PR/merged | 요청 goal과 승인 충족 |

청사진의 난도가 높으면 planning effort를 높이고 확정된 Slice는 낮출 수 있다. 같은 모델의 effort 지원도 어댑터가 확인한 범위에서만 사용한다.

## 3. Blueprint 최소 schema

```text
Blueprint:
  version, run_id, plan_revision, goals, non_goals
  acceptance_requirements: [{vr_id, expectation, evidence_kind}]
  slices: [{id, one_sentence_goal, paths, depends_on,
            done_conditions, vr_ids, fast_checks, checkpoint_after}]
  checkpoint_groups: [{id, slice_ids, checks, recovery_scope}]
  full_checks, final_review_scope, unresolved_decisions
```

Gate 0는 중복 ID, 누락 VR, 순환 의존, 없는 검사, 권한 밖 경로, 준비되지 않은 외부 Operation, 무한 재시도 예산을 확인한다. 이름만 있는 완료 조건을 통과시키지 않는다. 모든 미래 변경 경로를 완벽히 예측해야 하는 것은 아니다.

## 4. Slice 실행과 진전

초기에는 의존 가능한 Slice를 순서대로 실행한다. DAG 기반 병렬 구현은 기본값이 아니다. 각 Slice는 하나의 변경성 Attempt 주기를 사용하고 같은 Run의 누적 예산을 소비한다.

fast 검사 후 Slice를 수락하면 progress commit을 갱신한다. checkpoint 검증을 통과한 경우에만 checkpoint commit과 완료 범위를 갱신한다. 중간 commit은 worker가 정할 수 있지만 kernel이 인정한 진전과 복구 지점은 별도다.

Slice 사이에 전체 Golden 평가를 반복하지 않는다. 작은 수정마다 full을 실행하도록 기본 설정하지 않는다. 영향 범위가 예상보다 커지면 필요한 검사·checkpoint를 다시 정하고 plan revision을 올린다.

## 5. 실패 후 국소 재작업

실패 입력은 후보, 검증 범위, 실패 VR/check, 원인 후보, affected slices다. 커널 정책은 다음 중 선택한다.

- 현재 Slice 교정: 주변 진전을 유지하고 새 Attempt.
- 영역 복구: checkpoint로 돌아가 해당 이후 Slice와 의존 결과를 invalidated.
- 재계획: Blueprint/계약 수정, 필요한 승인 갱신.
- 스킬 교정 대기: 확정 스킬 결함이면 I09 하위 Run 후 명시적 계약 revision으로 재개.
- 한도 소진/복구 불가: 대기 또는 실패 종료.

복구 실행은 Git 작업과 DB 원자 tx가 아니다. 먼저 복구 effect·invalidation 의도를 기록하고 Git 작업 후 실제 상태를 확인한 뒤 Step 준비를 확정한다. 중간 장애면 새 writer를 시작하지 않고 reconcile한다.

같은 파일을 두 Slice가 순차 수정하는 것은 정상일 수 있다. 경로 겹침만으로 실패시키지 않는다. 영향이 불명확하면 뒤쪽 단계와 최종 통합 검증을 재실행한다. 정교한 자동 dependency inference는 보류한다.

## 6. 커버리지와 A/B

큰 변경은 VR·영역·경계별 검토 manifest를 만든다. A/B 입력이 잘리면 누락 영역을 남기고 INCONCLUSIVE로 처리한다. 입력을 나눌 경우 영역 간 상호작용도 통합 검토에 포함한다. 한 평가가 보지 않은 파일을 다른 평가가 봤다는 사실만으로 역할별 필수 검토를 충족했다고 추정하지 않는다.

최종 A/B는 현재 candidate와 full evidence를 사용한다. checkpoint Verdict는 부분 증거이지 최종 인수 대체가 아니다. final PASS 뒤 Integration은 I07에 위임한다.

## 7. 계획·승인 무효화

정상적인 구현 commit마다 Blueprint 승인을 다시 받지 않는다. 목표·범위·위험·필수 검사·예산이 승인된 경계를 벗어나면 영향 부분에 대해 다시 확인한다. 인수 승인은 현재 후보/통합 대상에 연결한다.

quick-change에서 dev-feature로 전환할 때 Run ID와 원본 증거를 유지한다. 이미 수행한 작업은 Blueprint 입력으로 쓸 수 있지만 Gate 0·승인을 자동 완료했다고 기록하지 않는다.

## 8. 구현 Slice·인수

| Slice | 구현 | 완료 |
|---|---|---|
| I08-S1 | Frame/Blueprint/Gate 0 | 불완전 계획·검증 불가·순환 의존 거부 |
| I08-S2 | Slice/VR/진전 기록 | progress/checkpoint 분리, 다음 Slice가 진전을 잃지 않음 |
| I08-S3 | 복구 effect·invalidation | T11 파일 복구와 DB 재개가 일치, 중간 장애 복구 |
| I08-S4 | full/coverage/final A/B | 필요한 검토 범위 누락·잘림으로 성공하지 않음 |
| I08-S5 | quick 전환·승인·하위 교정 대기 | 같은 Run ID, 비용 유지, 새 gate 우회 없음 |

완료: 실제 여러 Slice의 프로젝트 fixture에서 한 영역을 실패시키고, 전체를 처음부터 반복하지 않으며 같은 Run에서 검증된 결과까지 복구한다. 매 Slice 전체 Golden을 돌리는 구현은 완료 조건과 맞지 않는다.
