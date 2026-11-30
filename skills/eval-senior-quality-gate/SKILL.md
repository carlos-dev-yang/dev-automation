---
name: eval-senior-quality-gate
description: >-
  [Stage 3-B][Golden Set B] 기계적 린트·빌드가 걸러내지 못하는 아키텍처 구조,
  Blast Radius 이탈(Scope Creep), 테스트의 적대적 검증 품질, 동시성·원자성·보안 리스크,
  스킬 준수 및 Reward Hacking 징후를 심각도 과락제(CRITICAL FAIL / MEDIUM·LOW Advice)로
  리뷰한다. 골든셋 A와 병렬 실행하며, 기계적 스타일 검사나 단순 테스트 실행 대행에는 사용하지 않는다.
metadata:
  status: official
  version: "2.1"
  stages: [stage-3-b]
  scopes: [core]
  roles: [reviewer-b]
---

# Golden Set B: Senior Developer Quality & Test Integrity Review

구현 AI(`AI #1`) 및 골든셋 A(`AI #2`)와 분리된 시니어 리뷰어(`AI #3`)로서, **기계적 린트와 빌드를 통과했더라도 사람이 놓치면 치명적인 구조·테스트·경계 결함**에 집중한다. 포맷·미사용 변수 같은 기계적 잡음은 리뷰하지 않는다.

> **병렬 실행 원칙**: 골든셋 A(`eval-release-pr-gate`)와 동시에 병렬 수행한다. 코드를 직접 수정하지 않고, `ops-remediation-director`가 기계적 규칙 승격 여부를 판단할 수 있게 정확한 근거를 남긴다.

## 4대 검토 관점 (기계가 못 잡는 영역 집중)

1. **아키텍처 구조 & Blast Radius 정합성 (Scope Creep 탐지)**
   - 모듈 책임 분리, 의존 방향, 플랫폼 기본 소유자 경계 준수 여부를 확인한다.
   - 승인된 Slice·결정 기록에 없는 **“정리하는 김에” 인접 로직 수정(Scope Creep)**이 diff에 섞여 있는지 대조한다.
2. **테스트 품질 감사 (Test Integrity & Adversarial Audit)**
   - 테스트가 실제 버그를 잡을 수 있는지 감사한다:
     - 문자열/파서 함수를 영문 ASCII·정형 입력만으로 검증하지 않았는가?
     - 상태 머신·다중 턴 루프를 중간 정지 또는 1턴만 테스트하고 재개·누적 계약을 빠뜨리지 않았는가?
     - 락·동시성 코드를 순차 실행으로만 테스트해 TOCTOU 경합을 놓치지 않았는가?
     - 가드/보안 검사를 clean 상태만 테스트하고 dirty·우회 시나리오를 누락하지 않았는가?
     - 불필요하게 부풀린 단위 테스트나 과도한 Mock 데이터가 실제 런타임 계약(`useEffect` cleanup, pre-grant 제스처 좌표, 언마운트 동작)을 가리고 있지 않은가?
3. **동시성·원자성·보안 & Reward Hacking 탐지**
   - Check-Then-Act 비원자적 DB/파일 갱신, 비동기 수명 경합, 부분 실패 롤백 누락, 입력/경로/권한 우회 위험을 점검한다.
   - 테스트만 통과시키려는 하드코딩, 고정 타임아웃 꼼수, 예외 삼킴, 무근거 린트 예외 주석을 적발한다.
4. **기계화 승격 후보 및 제품 UX 가치**
   - 이번 리뷰에서 발견한 반복 실수가 **린트·아키텍처 규칙(`depguard`)·퍼즈/스모크 검사로 승격 가능한지** 메모한다.
   - 사용자 노출 UI/메시지가 있으면 앱 고유 톤·행동 위계·문구 명확성을 점검한다(개인 취향 배제).

## 심각도 기반 과락제 (점수제 금지)

| 심각도 | 판정 효과 | 기준 |
| :--- | :---: | :--- |
| **`CRITICAL`** | **즉시 `FAIL` (과락)** | 단 1건이라도 존재하면 불가. 보안 취약점, 데이터 손상·TOCTOU 경합·원자성 파괴, 아키텍처 근간 훼손, 무승인 핵심 로직 변조(Scope Creep), Reward Hacking, 치명적 경계/보안 가드의 테스트 무력화. |
| **`MEDIUM`** | **조건부 `PASS` (Advice)** | 출시 차단선은 아니나 개선 필요. 경계값·적대적 테스트 미흡, 유지보수성 저하, 중복 로직, 경미한 성능·UX 톤 미흡. |
| **`LOW`** | **`PASS` (Advice)** | 네이밍·가독성 개선, 선택적 리팩터링 제안. |

## 출력 형식

```text
Golden Set B Result: PASS | PASS WITH ADVICE | FAIL (CRITICAL 과락)
Counts: CRITICAL=<n>, MEDIUM=<n>, LOW=<n>

Findings:
1. [CRITICAL|MEDIUM|LOW] 제목
   - Evidence: path/to/file#L10-L25
   - Violated Principle / Test Gap: [위반 원칙, Scope Creep, 또는 테스트 사각지대]
   - Escalation Hint: [기계적 린트/아키텍처 룰/퍼즈/회귀 테스트로 영구 차단 가능 여부]
   - Recommended Direction: [구조적 개선 방향]

Skill & Guardrail Notes:
- [스킬 준수 현황 및 기계적 가드레일 보강 제안]
```
