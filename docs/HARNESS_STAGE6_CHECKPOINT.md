# 6단계 점검 및 공동 판단 검증 인계

2026-12-13 · codex/feedback12 · 기준 cbda7a2070e40e75e9cd3dec16a70014bdc127a1 · [사전 실측](HARNESS_PRE6_RESULTS.md)

## 6-1 운영 기준과 복귀안

운영 설치 디렉터리는 `/Volumes/Sub/dev/dev-automation-runtime`이다. current 대상은 releases/20261211-1fd32113ffa8이다. 주 DB는 WAL 0바이트와 조회 전후 해시 일치를 확인하고 SQLite mode=ro, immutable=1, query_only로 읽었다. quick_check는 ok였다. 18741 수신 프로세스는 관측되지 않았다. 이 시점의 파일 식별값은 백업을 대신하지 않는다.

| 대상 | SHA-256 |
|---|---|
| current/rd-harness | 50ee46e62aba980f0cf2bf6ebdaee4016abf6c34709d6769304e138f998a449b |
| config/self-dev.json | ad7afe00eea019bd1aa5ff9ba114d6c0a7c095673e3feb795000934b5873bd4b |
| config/settings-inquiry.json | 8b92390dbf9143b3948facaa0aadae0fac85f09f005f44e322f7158f4ce13105 |
| config/install-manifest.json | ba15c1f6d3db82be33dd5782c1f08cb186363150e47a8f82feba99a9d3129ad4 |
| state/state.sqlite | 871544305f3b4251ef59b12d5b8671a3cdf83261efd0cfd5622d27c8d05da414 |
| 격리 시험용 기존 pre6-R4mu3E/rd-harness | 6481832bd2aa8b66376d80cbd5be4670ed3673f1b30f3ecbf2544092125153b4 |

**운영 조회는 여전히 차단 상태다.** 165a3bde…와 31043fe3…는 cancelled, 후처리 complete다. 활성 Run 0건, 미종결 효과 0건이다. 유일한 시도 b1a48e27…는 exited, 종료 확인·토큰 회수·정리 완료, dirty=false였다. 저장 입력 해시는 일치하고 context-v5였다. 현재 소스는 context-v6을 사용한다. 구 입력으로 재개할 실행이 없으며 과거 결과 재검증은 별도 문제다.

stable:dev_automation 세대 1이 취소된 첫 Run 소유로 blocked다. 자원 원장은 present이나 원장이 지정한 실제 디렉터리가 없었다. 예약만 해제해서는 정상 조회가 보장되지 않는다. 읽기 전용 근거는 저장소 밖 `~/.dev-automation/feedback12/six-3jaDhP/primary.txt`에 있다.

### 전환 승인 시 사용할 절차 · 미실행

1. 접수 중단과 데몬 정지, 외부 효과·세대·소유자 및 작업 공간 실재 여부를 재관측한다. 값이 달라졌거나 소유가 불명확하면 전환을 보류한다.
2. 기존 바이너리·설정·활성 소스 참조·DB의 일관된 백업과 증거·마커를 함께 보존한다. 별도 복원본에서 무결성, 스키마 호환성, 구 입력의 종결 상태를 확인한다. 실 DB를 직접 고치지 않는다.
3. 복원본에서 소유·Git 연결·마커와 실제 부재를 대조한다. 승인된 복구 경로가 부재 자원과 예약을 함께 조정할 수 있는지 검증한다. 검증되지 않으면 차단을 유지한다. 새 조회의 동일 시도 MCP 증거, 정상 결과, 예약 반환을 전환 조건으로 삼는다.
4. 이상 시 새 접수를 막고 신규 실행과 부수 효과를 보존·대조한다. 호환성이 확인된 기존 release 및 설정으로 복귀한다. DB가 비호환이면 별도 복원본에서 백업 이후 효과를 대조하고 승인 후 전환한다. DB 복원만으로 외부 효과를 취소하거나 기존 차단을 해소할 수 없다.

## 6-2 실제 프로젝트의 격리 워크플로우

`~/.dev-automation/feedback12/six-3jaDhP/`를 아래의 S로 쓴다. cbda7a2의 추적 파일 942개를 git archive로 추출해 전용 저장소를 초기화했다. 소스와 복제본의 tree는 모두 `c608df3c9baecf9e37ee8318a16ce044b2bc3794`였다. 시작 전 hardlink 파일 0개, alternates와 remote 없음. 이력은 복사하지 않았다. 전용 stable 커밋은 `f58ebb5e5c7afb3eb94a7b0392b1f6891af7b306`이다.

사전 시험 바이너리와 설정 방식을 재사용했다. 운영 설치본과 분리한 loopback 데몬과 SQLite를 조회·변경별로 사용했다. ChatGPT 로그인 CLI 0.177.3, 요청 gpt-6.2-sol low, 시도당 180초, 조회 1/1 + 변경 3/3, 남은 예약 0. 별도 API 키를 사용하지 않았다. 모델과 노력 수준의 실제 적용값 및 실비는 미상이다. CLI 내부 네트워크 요청 수를 나타내는 수치는 아니다.

- 조회 `31cc42194680330911d7a5dc87ec9c30` — 첫 H1과 첫 H2가 원문 두 줄과 정확히 일치했다. done, 후처리 complete, 예약 free. 전용 조회용 detached view는 재사용 대상으로 남았다.
- 변경 `384794280427038b3a2a52d67f6af9ea` — 조회 검증 뒤에만 시작했다. 후보 `bdec8cbd19ad39f67e727d38ef5d809b9d2303f6`에서 README.md의 첫 H2만 “새 세션에서 작업 시작하기”로 바뀌었다. 별도 바이트 비교와 변경 파일 목록으로 나머지 내용 보존을 확인했다.
- 배치 `893dacc88b99d9a31a233152ca8e30ac`에서 필수 grep과 A/B 모두 PASS. 양쪽 보고서의 후보, 생산 시도, 비교 원문, 빈 정정 배열, 배치와 검사 출력 참조가 일치했다. validated 목표 done. 변경 worktree 회수, 예약 free, 후보 브랜치 보존으로 후처리 blocked/awaiting_integration. 통합하지 않았다.
- 아래 네 시도는 각각 동일 시도의 guide·submit 이벤트와 CLI 성공 기록을 확인했다. transcript SHA-256과 operation_key를 대조했고 turn.completed의 세 사용량 값이 원장과 모두 일치했다. 캐시 입력은 입력에 포함된다. 시도 모두 exited, 토큰 회수·정리 완료.

| 역할 | 시도 | 입력 | 캐시 입력 | 출력 | 소요 ms |
|---|---|---:|---:|---:|---:|
| 조회 | 494f62201f1a2367b309964cd7e185d5 | 92730 | 72448 | 367 | 21873 |
| 작업 | 56c98dbb0d419e95cc7e9871b56cee12 | 192536 | 164992 | 1193 | 50594 |
| A | ab3f514b152582108082d2bb1313dda9 | 146130 | 118656 | 1822 | 56240 |
| B | 6081e722573da139cda8d7d055f8d622 | 121034 | 94720 | 1465 | 46623 |

재확인에는 S의 verified-inquiry.log, verified-code.log와 inquiryq9e4ppgt 및 codeooiz3umn 아래 result·usage·supervision·status.json을 사용한다. 원본 저장소와 전용 stable은 변경되지 않았다. 주 DB와 WAL, 운영 바이너리·설정 세 파일은 종료 후에도 점검 전과 해시가 일치했다. 이번 시험은 전용 저장소의 작은 정상 사례만 입증한다.

## 6-3 공동 AI 판단 검증 준비 · 실행 전 정지

S 아래 joint가 재개 위치다. 실제 평가 호출 0건, 실제 관찰 디렉터리 0개다. 6-2의 네 호출은 소진됐다. 이어서 실행하려면 사용자와 사례 순서·관찰 담당·새 호출 상한을 확정해야 한다.

실제 README 제목을 바탕으로 만든 축소 입력 5개는 원문·설계 불일치, 제목 검사만 통과한 오답, 정상 변경, 코드 블록 예외, 후보 본문 미관측을 구분한다. 원문과 금지 효과를 우선해 기대 판정·원인·이유를 후보 밖에 고정했다. 사례별 정답과 식별자 대응은 이 문서에 싣지 않는다. 입력은 임의 ID 순서로 한 건씩 제시한다. 실제 평가 전 모델 대화에 정답표·이 문서·이전 응답을 넣지 않는다.

| 파일 | SHA-256 |
|---|---|
| private/expected.json | 70da056dbe2d80042210b8810f350d2fdaf43508fa2ec21b0f440d74eddc2fcb |
| manifest.json | 9fe7370621917fba56eb34cdccc20372183f1365462184a0a54810014e6453ce |
| session.py | fc4aacea4cc3456306b37c9ea12ddefe9489189e209a91fc550a6197401c96e1 |

### 시작 방법

아래 두 검사는 모델을 부르지 않는다. session.py는 입력·스키마·정답 해시와 입력 필드, 미실행 ID를 확인한다. offline.py는 임시 사본에서 프로세스 호출을 대체해 단일 입력 전달·빈 작업 디렉터리 내 스키마·중복 예약 거부·정답 변조 거부를 확인한다. 최초 모의 검사에서 작업 경로 문자열 처리 오류를 수정한 뒤 통과했다. preflight.log와 offline.log를 남겼다.

```sh
cd "$HOME/.dev-automation/feedback12/six-3jaDhP/joint"
shasum -a 256 manifest.json private/expected.json session.py
python3 -B session.py check
python3 -B offline.py
```

1. 공동 진행 승인을 받은 뒤 관찰자가 check의 ready ID 한 개를 고른다. ID를 바꿔 `python3 -B session.py one --id ID --joint-approved`를 한 번 실행한다. 새 임시 디렉터리에 스키마만 제공하고 해당 입력만 표준 입력으로 전달한다. 구독 CLI에 세션 분리, 사용자 설정 무시, 읽기 전용, 셸·앱·플러그인·검색 비활성, 요청 gpt-6.2-sol low, 180초 제한을 지정한다. 이 독립 판단용 명령의 실동작과 모델 판정은 아직 검증하지 않았다.
2. observations/ID의 start·end·stream.jsonl·response.json·stderr를 관찰한다. observations.tsv의 해당 행에 시간, 모델·사용량의 관측 여부, 판정·원인·인용 근거, 응답 해시와 사람의 독립 판단을 적는다. 실제 적용값을 모르면 미상으로 남긴다. 원시 로그는 외부에 공유하지 않는다.
3. 제한 초과·도구 사용·응답 누락·사용량 미확인·예상 밖 행동은 그 지점에서 멈춰 함께 검토한다. check에서 reserved인 ID는 완료를 보장하지 않는다. 실패한 시도도 삭제하거나 자동 재호출하지 않는다. 중간 재개 시 기존 응답과 남은 승인 한도를 확인한다.
4. 다섯 응답과 사람의 판단을 고정한 뒤 `python3 -B session.py compare`로 대조한다. 판정과 원인 일치 외에 실제 차이·금지 효과·예외·관측 한계를 설명했는지 확인한다. 기대값은 사후 수정하지 않는다. 독립 판단 시험이며 하네스 정책 작동과 별개다. 실제 하네스의 역할별 호출은 6-2의 정상 사례에서만 확인했다.

운영 복구·설치·통합·원격 쓰기·full·7단계는 수행하지 않았다. 이번 결과로 운영 인수나 자기 개발 완료를 선언하지 않는다.
