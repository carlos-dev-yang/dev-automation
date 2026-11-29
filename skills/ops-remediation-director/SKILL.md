---
name: ops-remediation-director
description: >-
  [Stage 4][Fan-in Director] 병렬 실행된 골든셋 A와 B가 모두 끝난 뒤 두 리포트와 diff를
  통합 분석해 근본 원인을 분류하고 단일 종합 교정 지시서를 발급한다. 반복 실수를 문서(스킬)로만
  땜질하지 않고 '기계적 가드레일(린트/아키텍처/훅) → 회귀 테스트 → 스킬 → 코드' 순으로
  가장 강한 결정론적 계층에 선교정하도록 강제한다. A 또는 B 중 하나만 끝난 상태에서는 실행하지 않는다.
metadata:
  status: official
  version: "2.0"
  stages: [stage-4]
  scopes: [core]
  roles: [director]
---

# Remediation Director: 통합 근본 원인 진단 & 결정론적 우선 교정 지시

골든셋 실패 시 구현 AI에게 로그만 던져 땜질하게 두지 않고, A·B 결과를 한 번에 묶어 **“이 실수가 다시는 AI 리뷰까지 올라오지 않도록 어느 계층에서 영구 차단할지”**를 결정한다.

## 진입 선행 조건 (Fan-in Barrier)

- **골든셋 A(`eval-release-pr-gate`)와 골든셋 B(`eval-senior-quality-gate`)의 검토가 모두 완료**되었는지 확인한다. 한쪽만 끝난 상태에서는 즉시 중단하고 대기한다.

## 실행 절차

1. **A + B 리포트 및 Diff 통합 분석**
   - 골든셋 A 실패 항목, 골든셋 B `CRITICAL`(및 관련 `MEDIUM`), 실제 diff, Gate 0 `VR-ID` 매트릭스를 한 테이블에 대조해 공통 근본 원인(Root Cause)으로 묶는다.
2. **결정론적 우선 원인 분류 (Mechanical-First Escalation)**
   - 무조건 `SKILL.md`에 주의 문구만 덧붙이지 않는다. 아래 순서로 **가장 강한 차단 계층**을 선택한다:
     - **Type M (기계적 가드레일 누락)**: 린터·아키텍처 경계(`depguard`/Archlint)·Git 훅·CLI 스모크 스크립트로 AI 호출 없이 원천 차단 가능한 결함.
     - **Type T (검증/테스트 명세 누락)**: Gate 0 `VR-ID`가 추상적이었거나 적대적/경합/퍼즈/회귀 테스트가 없어 통과해 버린 결함.
     - **Type S (스킬·청사진 결함)**: 기계로 잡을 수 없는 아키텍처·설계·스택 규율 자체가 스킬에 누락되거나 모호했던 결함.
     - **Type C (순수 코드 실수)**: 기계적 관문·테스트 명세·스킬에 이미 명확했으나 구현 AI가 실수한 경우.
3. **교정 순서 강제 — 가드레일·스킬 선교정 → 작업 후교정**
   - **Type S(또는 공용 스택 셋업 Type M)가 존재하면**:
     - **Step 1 (선교정)**: 코드 수정 전에 먼저 중앙 `rd-skills`(`ops-skill-evolution`) 또는 프로젝트 린트/훅 설정을 보강한다.
     - **Step 2 (후교정)**: 보강된 가드레일과 아래 종합 지시서를 기준으로 **실패하는 회귀 테스트(Red) 먼저 작성 → 코드 근본 수정(Green)** 순으로 진행한다.
   - **Type T / Type C만 존재하면**:
     - 프로젝트 내 기계적 검사(필요 시) 및 **버그 재현 실패 테스트(Red)** 추가를 선행 조건으로 포함한 단일 수정 지시서를 구현 AI(`AI #1`)에 전달한다.
4. **Anti-Hacking 제약 명시**
   - 테스트 우회, 린트 예외 주석 남발, 예외 삼킴, 하드코딩 금지 항목을 지시서에 구체적으로 적는다.

## 출력 형식

```text
Remediation Sequence:
[SKILL/GUARDRAIL CORRECTION FIRST -> THEN CODE CORRECTION] | [CODE CORRECTION ONLY]

1. Unified Root-Cause Analysis (Golden Set A + B):
   - RC-1 [Type M | Type T | Type S | Type C]: 근본 원인 요약
     - Linked Findings: [A-#, B-#]
     - Target Enforcement Layer: [Code Structure | Lint/Arch/Hook | Red->Green Test/Fuzz | Skill Clean Rewrite]
     - Evidence: [파일/diff 경로]

2. Step 1 — Guardrail / Skill Correction Plan (Type S 또는 공용 Type M 시 선행):
   - Target: [rd-skills/<skill> 또는 프로젝트 lint/hook/rd-project.yaml]
   - Action: [린트·경계 규칙 추가 | 신규 status:draft | 기존 스킬 클린 재작성]
   - Gate: 검증 통과 및 필요 시 승인 후 Step 2 진행

3. Step 2 — Unified Code & Regression Test Directive (for AI #1 Implementer):
   - Regression Tests First (Red -> Green): [버그별 실패 테스트 / 퍼즈 / 경합 시나리오]
   - Mandatory Fixes: [대상 모듈/파일 및 근본 수정 방향]
   - Anti-Hacking Constraints: [금지 땜질 항목]
   - Re-Verification: Full Mechanical Gate 통과 후 골든셋 A·B 병렬 재실행
```
