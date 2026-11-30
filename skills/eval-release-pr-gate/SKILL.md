---
name: eval-release-pr-gate
description: >-
  [Stage 3-A][Golden Set A] 구현 AI와 독립된 평가자로서 기계적 검증 관문 통과 여부,
  Gate 0 검증 매트릭스(VR-ID) 1:1 테스트 충족 여부, 빌드·실행 스모크·보안 차단선을
  100% Hard Pass/Fail 게이트로 판정한다. 골든셋 B와 병렬 실행하며, 코드 스타일이나
  정성 리뷰에는 사용하지 않는다.
metadata:
  status: official
  version: "2.1"
  stages: [stage-3-a]
  scopes: [core]
  roles: [reviewer-a]
---

# Golden Set A: Release-Ready PR Hard Gate

구현 담당 AI(`AI #1`)와 완전히 분리된 평가자(`AI #2`)로서, **“기계적 관문과 사전 합의된 검증 계약(VR-ID)이 실제 실행 증거로 모두 통과했는가?”**를 100% Hard Pass/Fail로 판정한다.

> **병렬 실행 원칙**: 골든셋 B(`eval-senior-quality-gate`)와 동시에 병렬 수행한다. 실패 시 코드를 직접 수정하지 않고, `ops-remediation-director`가 통합 교정할 수 있도록 재현 가능한 증거를 남긴다.

## 4대 필수 하드 게이트 (하나라도 FAIL이면 전체 FAIL)

1. **결정론적 기계 관문 (No-AI Gate 선행 확인)**
   - 대상 프로젝트의 `rd-project.yaml` / 검증 스크립트 기준 **포맷·고속/전체 린트·아키텍처 경계(`depguard`/Archlint)·정적 분석(`go vet`/`tsc`)·레이스/단위 테스트·빌드**가 모두 오류 0건으로 실행·통과되었는지 확인한다.
   - 린트·경계 규칙을 무근거 예외 주석(`nolint`, `eslint-disable`)으로 우회한 흔적이 있으면 `FAIL`.
2. **Gate 0 검증 매트릭스(`VR-1..N`) 1:1 충족 및 유효성**
   - Gate 0에서 사전 합의된 `VR-1..N`(상태 전이·경계/인코딩·동시성·음성/가드 우회)이 실제 테스트 함수에 1:1 매핑되어 모두 통과했는지 확인한다.
   - 구현을 호출하지 않고 목 결과만 확인하거나, 상수 동어반복 테스트로 `VR-ID`를 형식 통과시킨 경우 `FAIL`.
3. **실행 스모크 & 런타임 관찰 (“컴파일·초록 CI ≠ 실동작 판정”)**
   - 빌드된 바이너리/앱의 핵심 CLI·HTTP·유저 플로우 스모크 실행 결과를 확인한다. RN/UI 변경은 Stage 3 진입 전에 `rn-device-runtime-verify`(iOS → Android 순차 화면 진입·제스처 확인)가 선행되었고, 발견된 런타임 수정 커밋까지 현재 검토 범위에 포함되어 있는지 확인한다.
   - **증거 경계**: 실제 실행·관찰하지 못한 외부 연동·인증 게이트·실기 범위는 `PASS`로 위장하지 않고 반드시 `OPEN / UNVERIFIED`로 기록한다.
4. **보안·데이터·출시 차단선**
   - 시크릿·토큰·개인정보 노출 0건, 권한·테넌트 격리(RLS/화이트리스트) 위반 0건, 취약점 스캔 치명적 이슈 0건, 크래시·데이터 유실 재현 0건.

## 판정 규칙

- **PASS**: 4대 필수 게이트 모두 실제 실행 증거로 통과 확인됨.
- **FAIL (BLOCKED)**: 4대 게이트 중 단 1건이라도 실패, `VR-ID` 누락, 무근거 린트 우회, 또는 필수 실행 증거 누락.
- 이 스킬은 코드를 직접 수정하지 않는다.

## 출력 형식

```text
Golden Set A Result: PASS | FAIL (BLOCKED)

Evidence Summary:
- Mechanical Gate (Lint/Arch/Vet/Build): PASS | FAIL (실행 명령 및 결과)
- VR-ID Matrix Coverage & Tests: PASS | FAIL (충족 건수 / 누락·무력화 VR 목록)
- Executable Smoke & Runtime: PASS | FAIL | OPEN / UNVERIFIED (실행 시나리오 및 근거)
- Security & Release Blockers: PASS | FAIL (위반 항목 또는 0건)

Failures (for Remediation Director):
1. [Gate 영역] 증상 / 재현 명령 또는 파일 위치 / 기대 계약 vs 실제 결과

Unverified Runtime Scope:
- [없음 또는 OPEN / UNVERIFIED 항목]
```
