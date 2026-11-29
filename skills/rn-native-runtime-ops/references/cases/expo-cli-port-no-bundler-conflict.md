# Case: Expo CLI `--port`와 `--no-bundler` 동시 전달 충돌

- **Case ID**: `expo-cli-port-no-bundler-conflict`
- **Status**: `active`
- **Observed**: `2026-11-28` (발생/재확인: `2회` — iOS/Android 양쪽에서 동일 발생)
- **Environment**: `@expo/cli 57.0.14`, `Expo 57.0.12`, `pnpm 11.7.0`
- **Linked Rule**: `SKILL.md` §3

## Symptom & Error Signature
- 단일 Metro 서버(8081)를 먼저 띄운 뒤 `expo run:android --no-bundler --port 8081` 또는 `expo run:ios --no-bundler --port 8081` 실행 시 즉시 종료:
  `CommandError: --port and --no-bundler are mutually exclusive arguments`

## Root Cause
- `@expo/cli` 옵션 파서가 `--no-bundler` 모드에서는 자체 번들러 포트 지정을 허용하지 않도록 상호 배타 검증을 강제함.

## Rule & Rationale (Why)
- iOS·Android 병렬 구동 시 Metro는 `expo start --port <port>`로 단일 프로세스만 별도 실행하고, `expo run:ios` / `expo run:android`에는 `--no-bundler`만 전달(`--port` 병기 금지).
- Android는 `adb reverse tcp:<port> tcp:<port>`로 에뮬레이터 연결을 명시 보장.

## Verification Evidence
- `expo start --port 8081 --clear` + `expo run:android --no-bundler` 조합으로 Metro 번들링(`4261 modules`) 및 정상 렌더링 확인.

## Expiry / Revisit Condition
- `@expo/cli` 메이저 업데이트에서 `--no-bundler`와 `--port` 동시 사용이 공식 지원될 때 삭제.
