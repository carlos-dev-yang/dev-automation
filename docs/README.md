# 문서 안내


- [최소 출력 계약 교정 및 실제 호출 결과](HARNESS_MINIMAL_OUTPUT_IMPLEMENTATION.md): 단일 객체/필수 필드 교정, 실제 schema PASS와 MCP 운영 인수 실패의 구분.
현재 하네스 설계는 **V2.4** 한 버전으로 관리합니다. 설계 문서가 존재한다는 것은 기능이 구현됐다는 뜻이 아닙니다.

| 읽는 목적 | 문서 |
|---|---|
| 전체 설계·현재 기본값 | [HARNESS_V2_4_DESIGN.md](HARNESS_V2_4_DESIGN.md) |
| 리뷰·구현 시작, 단위별 목차 | [상세 구현 오버뷰](harness-v2.4-implementation/README.md) |
| 완료 후 worktree·브랜치·임시 자원 정리 | [I13 후처리 설계](harness-v2.4-implementation/13-post-run-finalization.md) |
| 추가 구현 리뷰의 수용·수정·보류 판단 | [리뷰 반영 보고서](HARNESS_V2_4_IMPL_REVIEW_RESPONSE.md) |
| Go 패키지·조립·설정·첫 구현 순서 | [Go 구현 기반](harness-v2.4-implementation/12-go-foundation.md) |
| 기존 결정과 달라진 범위 | [DECISION_HISTORY.md — D-17](DECISION_HISTORY.md#d-17-v24-현재-구현-기준) |
| 실제 코드·검증·운영 전환 상태 | [하네스 기반](../harness/README.md) |
| 프로젝트 연결 가능 여부 | [PROJECT_SETUP_GUIDE.md](PROJECT_SETUP_GUIDE.md) |
| 외부 설치·자기 개발 운영·별도 AI 감시 | [자기 개발 운영 안내](HARNESS_SELF_DEVELOPMENT_OPERATIONS.md), [실제 설치 결과](HARNESS_SELF_INSTALLATION_REPORT.md) — 설치 완료, 첫 inquiry 차단 |
| 스킬 작성·개정 | [작성 가이드](../SKILL_AUTHORING_GUIDE.md), [저장소 지침](../AGENTS.md) |
| 과거 논의 조사 | [하네스 보관 문서](archive/harness/README.md), [작업 이력](WORK_HISTORY.md) |

구현자는 V2.4 → 상세 오버뷰 → 담당 Ixx → I11 검증 기준 순서로 읽습니다. 보관 문서는 기본 읽기 경로에서 제외합니다. 수정 시 상위 정책은 V2.4, 타입은 I00, 저장은 I01, 외부 계약은 I04를 함께 갱신합니다.
