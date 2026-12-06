# rd-skills

여러 개발 프로젝트가 공유하는 중앙 AI 스킬 저장소이며, Go 기반 개발 하네스 v2를 준비하고 있습니다.

**현재 상태(2026-12-06): 구버전 하네스 구현을 전체 제거했습니다.** CLI, MCP, HTTP 서버, Telegram, 스킬 조회 서비스도 제공하지 않습니다. 임시 실행기나 호환 서버는 두지 않으며, 새 커널 계약부터 구현합니다.

스킬은 계속 `skills/<name>/SKILL.md` 단일 플랫 구조로 관리합니다. Frontmatter가 탐색 메타데이터와 상태의 단일 원본입니다.

## 설계와 보존 기준

- [v2 설계안](docs/HARNESS_V2_DESIGN.md)과 [통합 반영안](docs/HARNESS_V2_ADOPTION_PLAN.md): 구현 전 검토할 합의 후보. 모든 제안이 승인된 것은 아닙니다.
- [의사결정 이력](docs/DECISION_HISTORY.md): 기존 결정과 기각된 대안. 구현 제거가 원칙 폐기를 뜻하지 않습니다.
- [하네스 재구축 기준](harness/README.md): 제거 범위, 보존 자산, 이식할 인수 사례와 검증 상태.
- [스킬 작성 가이드](SKILL_AUTHORING_GUIDE.md), [에이전트 지침](AGENTS.md): 스킬 작성·개정·승인 규칙.
- [기존 아키텍처](ARCHITECTURE.md), [작업 이력](docs/WORK_HISTORY.md): 구버전의 설계·운영 기록.
- [프로젝트 연결 안내](docs/PROJECT_SETUP_GUIDE.md), [라우팅 템플릿 상태](templates/PROJECT_AGENTS_ROUTING.md): 재구축 기간의 연결 제한.

제거 직전 전체 스냅샷은 `03e7be3aad9c7b19617c488947050a5571d0e7fb`입니다. 구버전 코드와 전용 테스트는 이 커밋에서 확인할 수 있습니다.

## 남아 있는 개발 기반

```text
skills/                  중앙 스킬과 참조 자료
harness/go.mod           Go 모듈 정체성·언어 버전 (의존성 없음)
harness/.golangci.yml     정적 검사·MCP SDK 경계·프로세스 실행 규칙
harness/README.md         재구축 기준과 인수 사례
scripts/                 스킬 검증·개발 검증·훅 설치·스킬 링크 도구
.githooks/               커밋 검증과 main 직접 push 차단
rd-project.yaml          저장소의 검증 명령 계약
docs/                    의사결정·설계·검토·작업 이력
```

## 현재 가능한 검증

```bash
node scripts/validate-skills.mjs
bash scripts/verify-go.sh full
```

Go 소스가 없는 동안 `full`은 스킬·스크립트·Go 모듈·린트 설정을 검증하고 `SCAFFOLD ONLY`를 표시합니다. Go 빌드·테스트·race·fuzz·런타임 스모크가 통과했다는 의미가 아닙니다. `build`, `test`, `smoke`, `fuzz`를 직접 요청하면 미구현 오류로 종료합니다.

Go 소스가 추가되면 린트·vet·race 테스트·빌드가 자동으로 다시 적용됩니다. 실행 패키지가 추가되면 `scripts/smoke-harness.sh`도 작성해야 `full`을 통과할 수 있습니다.

기존 `~/.dev-automation/`의 바이너리·DB·증거·인증 정보는 이번 소스 정리의 대상이 아닙니다. 데이터 이전과 운영 전환은 별도 작업입니다.
