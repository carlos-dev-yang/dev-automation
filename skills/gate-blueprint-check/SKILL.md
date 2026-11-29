---
name: gate-blueprint-check
description: >-
  [Stage 1][Gate 0] 개발 착수 직전 청사진 충돌·미결 의사결정(Open Decisions)을 닫고,
  한 문장 단위 Slice 로드맵(Blast Radius 포함), 구현 전 4축 검증 매트릭스(VR-ID),
  프로젝트 기계적 검증 게이트(린트·테스트·CLI 스모크) 경로를 확정한다. 코드 구현 시작 전
  최종 청사진 검증 시 사용. 단순 오타 수정이나 이미 승인된 로드맵 중간 구현에는 사용하지 않는다.
metadata:
  status: official
  version: "2.0"
  stages: [stage-1]
  scopes: [core]
  roles: [architect]
---

# Gate 0: Blueprint Check, Slice Boundary & Verification Matrix

Stage 2 구현 착수 전에 청사진 빈틈과 테스트 편향을 차단한다. 구현 AI가 코드를 다 짠 뒤 자기 구현에 맞춘 해피패스 테스트만 붙이는 악순환을 막기 위해, **“무엇을 어떻게 검증할지(VR-ID)”와 “기계적 검증 관문”을 코딩 전에 고정**한다.

## 점검 절차

1. **요구사항·경계 교차 검증**
   - 아키텍처(패키지 의존 방향), 피처(상태 전이·예외·복구), UI/UX(빈/로딩/오류 상태), 데이터(스키마·트랜잭션 원자성·마이그레이션·테넌트 격리) 간 충돌·누락을 점검한다.
   - 대상 프로젝트의 `AGENTS.md`, 의사결정 히스토리, 기존 경계 문서와 모순이 없는지 확인한다.
2. **미결 의사결정(Open Decisions) 0건 닫기**
   - 구현 중 AI가 임의 추측하면 위험한 항목(데이터 보존·삭제, 실패 복구, 권한·인증·외부 API, 핵심 UX 흐름)만 추려 사용자 결정을 확정한다.
3. **원자적 Slice 로드맵 및 Blast Radius 고정**
   - 각 Slice는 **“한 문장으로 설명 가능”**해야 하며, 한 문장으로 설명되지 않으면 더 작게 쪼갠다.
   - Slice별로 **허용 변경 경로(Blast Radius)**, 적용 스킬, 완료 조건(DoD)을 명시해 “정리하는 김에” 타 영역을 건드리는 변경을 차단한다.
4. **4축 검증 매트릭스(`VR-1..N`) 사전 확정 (단순 TC 제목 나열 금지)**
   - [verification-matrix-template.md](./references/verification-matrix-template.md) 기준에 따라, 구현 전에 아래 4축 중 해당 항목을 구체 입력·기대 결과와 함께 고정한다:
     1. **State & Round-trip Invariants**: 상태 전이, 중단→재개 핸드오프, N회차 쓰기→읽기 일관성
     2. **Boundary & Encoding Adversaries**: UTF-8 멀티바이트(한글·이모지), 빈 입력, 무개행 장문, 깨진 JSON/파일
     3. **Concurrency & Crash Recovery**: 동시 락 경합(`-race`), 부분 실패 롤백, 재시작 복구
     4. **Negative & Guard-Bypass Cases**: 권한 거부, 이미 dirty한 파일 재변조, 허용 경로 외 쓰기
5. **기계적 검증 경로(No-AI Gate) 확인**
   - 대상 프로젝트의 `rd-project.yaml` 또는 검증 스크립트에 **고속 린트(Inner Loop)**, **전체 정적·아키텍처 검사**, **테스트(레이스/퍼즈 포함)**, **빌드·CLI 스모크** 명령이 준비되었는지 확인한다. 미구축 시 첫 Slice에 스택별 가드레일 셋업(예: `setup-go-guardrails`)을 포함한다.

## 통과 기준 (Gate 0)

- **PASS (READY TO BUILD)**: 미결 의사결정 0건, 모든 Slice가 한 문장+Blast Radius로 정의됨, `VR-1..N` 검증 매트릭스와 기계적 검증 명령이 확정됨.
- **BLOCKED (NEEDS ALIGNMENT)**: 미결 의사결정, 청사진 충돌, 모호한 TC(예: `"TC-1 통과"`), 또는 누락된 기계적 검증 경로가 1건 이상 존재. 이 상태에서는 Stage 2에 진입하지 않는다.

## 출력 형식

```text
Result: PASS (READY TO BUILD) | BLOCKED (NEEDS ALIGNMENT)

1. Blueprint Conflicts & Gaps:
   - [없음 또는 항목별 충돌 및 해소 방안]

2. Open Decisions Requiring User Input:
   - [0건 또는 사용자 결정 필요 선택지]

3. Autonomous Implementation Roadmap (Stage 2):
   - Slice 1: [한 문장 목표 | Blast Radius(허용 경로) | 주력 스킬 | DoD]

4. Pre-Agreed Verification Matrix (VR-1..N):
   - VR-1 [축]: [입력/조건] -> [기대 계약(상태/출력/부작용)] | 검증 수단(unit/race/fuzz/smoke)

5. Mechanical Verification Commands (No-AI):
   - Fast Inner Loop: [명령]
   - Full Exit Gate: [명령]
```
