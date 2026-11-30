---
name: impl-autonomous-slice
description: >-
  [Stage 2][Implementer] Gate 0에서 확정된 Slice 로드맵과 4축 검증 매트릭스(VR-ID)에 따라
  자율 구현을 수행할 때 따르는 실행 규율이다. AI 호출 없이 동작하는 2단 기계적 검증 관문
  (고속 린트/포맷/경계 → 전체 레이스/퍼즈/스모크), VR-ID 1:1 테스트 작성, 전역 중단 조건,
  결정 표(Show-Me-Your-Work) 기록에 사용. Stage 1 설계나 Stage 3 최종 판정에는 사용하지 않는다.
metadata:
  status: official
  version: "2.1"
  stages: [stage-2]
  scopes: [core]
  roles: [implementer]
---

# Stage 2: Autonomous Slice Implementation & Mechanical Gate Discipline

Gate 0을 통과한 Slice를 자율 완주하되, **AI 리뷰(Stage 3)로 넘기기 전에 작업 라인 내부에서 빠르고 엄밀한 기계적 검증 관문(No-AI)을 강제 통과**시켜 결함을 조기에 차단한다.

## 진입 선행 조건

- Stage 1 `gate-blueprint-check`가 `PASS (READY TO BUILD)`이며 `VR-1..N`과 Blast Radius가 확정되었는지 확인한다.
- 배정된 스택/아키텍처 스킬(예: `setup-go-guardrails`, `rn-foundation-standard`)과 프로젝트 `AGENTS.md`를 **코딩 전에 먼저 로드**한다.

## 작업 라인 2단 기계적 검증 관문 (No-AI — Stage 3 진입 전 필수)

AI에게 리뷰를 맡기기 전에 기계가 잡을 수 있는 결함은 100% 기계로 차단한다.

1. **Inner Loop (매 편집 직후 · `pre-commit` 수준 — 목표 1~2초)**
   - 포맷 검사 + 고속 증분 린트/아키텍처 경계 검사 + 변경 패키지 단위 테스트를 실행한다.
   - 실패 시 다음 파일이나 다음 Slice로 넘어가지 않고 즉시 수정한다.
2. **Full Mechanical Exit Gate (Slice 완료 · Stage 3 인계 직전)**
   - 전체 정적/린트/패키지 경계 검사 + 타입체크/`go vet` + 전체 테스트(`-race`, 캐시 우회) + 해당 시 파생 번들 동기화 검사 + **실제 빌드 및 런타임 스모크 실행**(RN/UI 변경은 Stage 3 진입 전에 `rn-device-runtime-verify`로 iOS → Android 순차 검증 및 발견 결함 수정까지 완료)을 통과한다.
   - 기계적 관문 또는 런타임 스모크 중 1건이라도 실패하면 Stage 3 골든셋으로 넘기지 않는다.

## 실행 및 테스트 규율

1. **Blast Radius 엄수 (Scope Creep 금지)**
   - 승인된 Slice의 허용 경로 밖 파일을 “정리하는 김에” 수정하지 않는다. 인접 리팩터링이 필요하면 별도 Slice/PR로 분리 제안한다.
2. **필수·경량 테스트 & 최소 목(Minimal Mock) 원칙 (`VR-ID` 1:1 매핑)**
   - Gate 0의 `VR-1..N`에 대응하는 핵심 플로우·상태 전이·동작 에러 테스트만 우선 작성(`// Verifies VR-N`)하고, 단순 변형·구현 세부 결합·중복 단위 테스트를 무분별하게 늘리지 않는다.
   - **버그 수정(Regression)**: 코드를 고치기 전에 버그를 재현해 **실패하는 테스트(Red)**를 먼저 확인한 뒤 수정해 통과(Green)시킨다.
   - **최소·계약 충실 Mock**: 테스트 대상 계약에 꼭 필요한 최소 데이터·의존성만 모킹한다. 실제 프레임워크/런타임 계약(예: `useEffect` cleanup 실행, 함수형 `setState`, RN `PanResponder`의 grant 전 `x0/y0=0`, 언마운트 시 애니메이션 중단)을 생략·왜곡하는 거대 Mock이나 파일별 중복 훅 쉼(shim)을 만들지 않는다.
   - **금지 테스트 패턴**: 상수 동어반복(`expect(CONST).toBe(...)`), 목 반환값만 재확인, `err == nil`만 보고 실제 부작용을 미검증, 해피패스만으로 경계·오류 검증을 대체하는 행위.
3. **결정 표(Show-Me-Your-Work) & 스킬 준수 증거**
   - 청사진대로 구현한 happy path는 생략하고, 구현 중 내린 국소 판단과 근거만 표로 남긴다.
   - 로드한 스킬의 비기계적 핵심 제약이 반영된 파일·라인(`path#L10-L25`)을 기록한다.

## 전역 중단 조건 (Global Stop Policy — 즉시 중단 및 보고)

아래 4가지 중 하나라도 발생하면 억지 완성하지 않고 즉시 `ABORTED (STOP POLICY)`로 보고한다:
1. **청사진 전제 불일치**: Gate 0에서 전제한 모듈·API·스키마 계약이 실제 코드와 다를 때.
2. **Blast Radius 이탈**: 승인된 범위를 벗어나 공용 코어·타 도메인·전역 설정을 바꿔야만 할 때.
3. **미승인 의존성·환경 변경**: 합의되지 않은 외부 패키지, 권한, 시크릿 추가가 필요할 때.
4. **동일 실패 2회 반복 (Stuck Loop)**: 같은 원인·테스트 실패가 2회 연속 해결되지 않을 때.

## 핵심 금지사항 (Anti-Hacking & Role Boundary)

- 테스트 통과용 하드코딩, 린트 규칙 무단 비활성화(`//nolint` 무근거 남발 포함 — 예외 시 사유·만료 조건 명시 및 사람 승인), 목 우회, 예외 삼킴을 금지한다.
- 구현 AI(`AI #1`)가 스스로 골든셋 A/B 최종 통과를 선언하지 않는다.

## 완료 보고 형식 (Stage 3 인계용)

```text
Status: READY FOR STAGE 3 PARALLEL GATES | ABORTED (STOP POLICY)

1. Completed Slice & Blast Radius Check:
   - Slice N: [한 문장 요약 / 변경 파일 목록 / Blast Radius 이탈 여부]

2. Mechanical Verification Funnel Output (No-AI):
   - Inner Loop: [명령 및 PASS 요약]
   - Full Exit Gate (lint/arch/race/build/smoke): [명령 및 PASS 요약]

3. Verification Matrix Mapping (VR-1..N):
   - VR-1 -> path/to/test_file#TestName (PASS)

4. Decision Table (Show-Me-Your-Work) & Skill Compliance:
   - [판단 항목 | 선택 및 근거 | 적용 스킬 -> path#L10-L25]
```
