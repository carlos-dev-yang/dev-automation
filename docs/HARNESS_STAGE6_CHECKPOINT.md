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
