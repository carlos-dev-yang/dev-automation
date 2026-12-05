# 프로젝트 AGENTS.md용 R&D 하네스(MCP / CLI 5개 좁은 출입구) 라우팅 템플릿

아래 섹션을 개별 프로젝트의 루트 `AGENTS.md`(및 필요 시 `CLAUDE.md`)에 복사해 사용하면, Gemini(Antigravity)·Codex·Claude Code 등 모든 AI가 심볼릭 링크 없이 중앙 하네스(`dev-automation` / `rd-harness`)의 **고정된 5개 좁은 출입구(MCP / CLI)**로 접근하며, 단계·스택·오토메이션 분기는 하네스 내부가 판단합니다.

---

## R&D Harness Governance & Narrow Door Routing (MCP / CLI)

이 프로젝트는 중앙 R&D 하네스(`dev-automation`, 로컬 서버 `http://127.0.0.1:8787`)의 **5개 좁은 출입구**만 호출합니다. (`.agents/skills`·`.claude/skills` 심볼릭 링크 불필요; `rd-project.yaml` 프로필 기준으로 내부 라우터가 자동 분기)

| 출입구 (성격) | 사용 시점 | MCP 툴 (권장) | CLI 대안 (`rd-harness`) |
| :--- | :--- | :--- | :--- |
| **1. `guide`** *(읽기·내부 분기)* | 설계·Gate 0·구현·리뷰 착수 전 작업 지침이 필요할 때 (내부가 단계·스택 자동 판단) | `rd_guide` (`project_path: "."`, `intent`, 필요 시 `stage`/`mode`) | `rd-harness guide --project-path . "<작업 의도>"` |
| **2. `check`** *(검증)* | 기계적 린트/테스트(`rd-project.yaml`) 실행 및 Stage 3 검증 번들 확인 시 | `rd_check` (`project_path: "."`, `mode: "fast"\|"full"\|"golden-a"\|"golden-b"`) | `rd-harness check --project-path . --mode fast\|full` |
| **3. `submit`** *(투입·자동화)* | 후속 작업 요청, 실행 결과, 교정 요청을 하네스 내부 오토메이션 큐에 넘길 때 | `rd_submit` (`source_project`, `title`, `body`, `kind: "auto"`) | `rd-harness submit --project <id> --title "<요약>" "<내용>"` |
| **4. `read`** *(조회)* | 번들의 `available_references` 상세 문서, 카탈로그, 제출·제보 상태 조회 시 | `rd_read` (`kind: "reference"\|"catalog"\|"intake"\|"report"`, ...) | `rd-harness read --kind reference --skill <name> --file <references/...>` |
| **5. `report`** *(버그·불편 제보)* | CLI/MCP/스킬 사용 중 버그·불편·규칙 누락·개선 아이디어 발견 시 (초간편 단방향 제보) | `rd_report` (`message`, 선택 `command_or_tool`, `target: "auto"`, `proposal`) | `rd-harness report --project <id> --cmd "<명령>" "<버그/불편 내용>"` |

### 핵심 금지 원칙
* 중앙 `dev-automation/skills/` 또는 `harness/` 코드를 대상 프로젝트 작업 중에 직접 수정하지 않는다 — 개선·버그가 필요하면 반드시 `rd_report` / `rd-harness report`로 제보한다. (중앙에서 주기적으로 검토해 수용 또는 드랍)
* 구현 AI가 스스로 골든셋 A 또는 B를 최종 통과 판정하지 않는다.
* Stage 2 구현 중 전역 중단 조건(청사진 전제 불일치, 허용 범위 이탈, 미승인 의존성, 동일 실패 2회 반복) 발생 시 임의로 우회 완성하지 않고 즉시 중단·보고한다.
* 검증 실패 시 테스트만 통과시키기 위한 하드코딩·예외 무시·목(mock) 우회(Reward Hacking)를 금지한다.
