# Case: Apple Sign In Entitlement로 인한 iOS 시뮬레이터 코드 서명 차단

- **Case ID**: `ios-entitlement-simulator-signing`
- **Status**: `active`
- **Observed**: `2026-11-28` (발생/재확인: `1회`)
- **Environment**: `macOS 27.2.1 (arm64)`, `Xcode 27.2`, `@expo/cli 57.0.14`, `expo-apple-authentication ~57.0.2`
- **Linked Rule**: `SKILL.md` §4.1

## Symptom & Error Signature
- 부팅된 iOS 시뮬레이터를 지정해 `expo run:ios --device "iPhone 17" --no-bundler` 실행 시 빌드 전 단계에서 즉시 실패:
  `Your computer requires some additional setup before you can build onto physical iOS devices.`
  `CommandError: No code signing certificates are available to use.`

## Root Cause
- `@expo/cli`의 `simulatorCodeSigning.js`가 `entitlements`에 `com.apple.developer.applesignin` 또는 `com.apple.developer.associated-domains`가 있으면 시뮬레이터 빌드라도 로컬 개발 서명 인증서를 필수 요구함.

## Rule & Rationale (Why)
- 신규 Mac처럼 Xcode에 Apple 계정이 미등록된 상태에서 `expo run:ios`가 실패하면 원인을 "실기기 오인"이 아닌 entitlement 서명 요구로 정확히 진단.
- 영구 조치(`Xcode -> Settings -> Accounts` 로그인)를 안내하고, 즉시 시뮬레이터 검증이 필요하면 `xcodebuild -sdk iphonesimulator CODE_SIGN_IDENTITY="-" DEVELOPMENT_TEAM=""` + `xcrun simctl install/launch`로 우회 검증.

## Verification Evidence
- `xcodebuild` ad-hoc 시뮬레이터 빌드 `** BUILD SUCCEEDED **`, `xcrun simctl install` 및 `launch` 정상 수행.

## Expiry / Revisit Condition
- `@expo/cli`가 시뮬레이터 빌드에서 `com.apple.developer.applesignin`에 대해 ad-hoc 서명 폴백을 기본 지원할 때 재검토.
