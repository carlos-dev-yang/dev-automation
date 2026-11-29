# Case: 머신 이전·복사 후 iOS/Android 숨은 절대 경로 오염

- **Case ID**: `stale-machine-paths-ios-android`
- **Status**: `active`
- **Observed**: `2026-11-28` (발생/재확인: `1회`)
- **Environment**: `macOS 27.2.1 (arm64)`, `Homebrew Node 26.13.1`, `pnpm 11.7.0`, `Gradle 9.3.1`, `Expo 57`, `RN 0.86.2`
- **Linked Rule**: `SKILL.md` §2

## Symptom & Error Signature
- iOS: untracked `apps/*/ios/.xcode.env.local`에 이전 머신의 `export NODE_BINARY=/opt/homebrew/Cellar/node/25.2.1/bin/node`가 남아 Xcode 스크립트 페이즈가 Node를 찾지 못함.
- Android: `expo run:android` 중 Gradle 실패:
  `Configuring project ':react-native-worklets' without an existing directory is not allowed. The configured projectDirectory '/Users/<old-user>/.../node_modules/.pnpm/...' does not exist`

## Root Cause
- `.gitignore`로 제외된 네이티브 생성 파일(`.xcode.env.local`, `android/build/generated/autolinking/autolinking.json`, `android/.gradle`)이 머신 이전/복사 시 함께 넘어와 이전 절대 경로를 유지함.

## Rule & Rationale (Why)
- `ios/.xcode.env.local`은 특정 Cellar 버전 경로 대신 안정 심볼릭 링크(`/opt/homebrew/bin/node`)로 고정.
- Android 경로 불일치 오류 시 추적 파일은 건드리지 않고 gitignored 생성 캐시(`android/{build,app/build,.gradle,.kotlin,app/.cxx}`)만 정리해 autolinking을 재생성.

## Verification Evidence
- 캐시 정리 후 `expo run:android --no-bundler` -> `BUILD SUCCESSFUL` 및 `apps/j-plan` 에뮬레이터 렌더링 확인, `git status` clean 유지.

## Expiry / Revisit Condition
- 모든 개발 환경이 항상 clean `git clone` + `expo prebuild`로만 초기화되어 gitignored 네이티브 캐시가 머신 간 복사되지 않는 워크플로가 정착될 때 재검토.
