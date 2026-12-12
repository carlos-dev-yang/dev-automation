# Case: Xcode 27 / iOS 27 SDK `UIScene` 미적용 즉시 크래시 및 허위 성공 방지

- **Case ID**: `ios-27-uscene-lifecycle-crash`
- **Status**: `active`
- **Observed**: `2026-11-28` (발생/재확인: `1회`)
- **Environment**: `macOS 27.2.1 (arm64)`, `Xcode 27.2 (iphonesimulator27.2)`, `iOS 27.2 Simulator`, `Expo 57.0.12`, `RN 0.86.2`
- **Linked Rule**: `SKILL.md` §4.2, §5

## Symptom & Error Signature
- `xcodebuild` 성공(`** BUILD SUCCEEDED **`) 및 `simctl launch` PID 반환 직후 앱이 홈 화면으로 튕김.
- `~/Library/Logs/DiagnosticReports/<App>-*.ips`:
  `EXC_BREAKPOINT (SIGTRAP)` / triggered frame: `___UIApplicationEvaluateRuntimeIssueForNoSceneLifecycleAdoption_block_invoke`
- 부수 관찰: Xcode 27.2에서 `Simulator.app` 경로가 없고 `/Applications/Xcode.app/Contents/Applications/DeviceHub.app`이 제공됨.

## Root Cause
- iOS 27+ SDK로 링크된 앱은 Apple이 `UIScene` 라이프사이클 채택(`UIApplicationSceneManifest` + `UIWindowSceneDelegate`)을 런타임 강제함. 기존 Expo 57 프리빌드 템플릿(`AppDelegate` 단독 `UIWindow`)은 즉시 트랩으로 종료됨.

## Rule & Rationale (Why)
- **허위 성공 차단**: 빌드 성공/PID 반환만으로 구동 완료를 선언하지 않고, 반드시 Metro 번들링 로그 + 시뮬레이터 실화면 스크린샷(`simctl io screenshot`)을 확인.
- **경계 분리**: `DiagnosticReports/*.ips`로 원인을 확정한 뒤, gitignored `ios/` 임시 검증과 추적 코드 변경(Expo config plugin 또는 SDK 업그레이드)을 명확히 구분해 보고.

## Verification Evidence
- gitignored `ios/`의 `AppDelegate.swift`(`@objc(SceneDelegate)`) 및 `Info.plist`(`UIApplicationSceneManifest`) 적용 후 증분 빌드 -> Metro iOS 번들링(`4158 modules`) + 시뮬레이터 온보딩 화면 스크린샷 확인, `git status` clean 유지.

## Expiry / Revisit Condition
- 관리 대상 앱 전체가 `UIScene` 라이프사이클을 기본 생성하는 Expo SDK(58+)로 마이그레이션되고 iOS 27 미만 프리빌드 템플릿이 더 이상 사용되지 않을 때 `retired` 처리.
