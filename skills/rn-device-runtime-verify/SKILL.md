---
name: rn-device-runtime-verify
description: >-
  [DRAFT][Stage 2/3][RN] Run sequential real-runtime verification on React Native
  and Expo apps BEFORE Stage 3 Golden Set sign-off: iOS Simulator first (boot,
  local debug build, AXe screen-by-screen tap/swipe QA, clean shutdown), then
  Android Emulator second (boot, local Gradle debug build, adb/uiautomator
  screen-by-screen QA, logcat check, clean teardown). Use after automated tests
  pass so runtime bugfixes land before independent Golden Set A/B review. Do NOT
  use for static code review, unit tests only, or metered cloud builds (`eas build`).
metadata:
  status: draft
  version: "1.1"
  stages: [stage-2, stage-3-a]
  scopes: [stack:rn]
  roles: [implementer, reviewer-a, reviewer-b]
---

# RN Device Runtime Verify (Sequential iOS -> Android)

Run this **at the end of Stage 2 (before Stage 3 Golden Set A/B sign-off)** for any RN UI, navigation, gesture, or native-bridge change so runtime defects are fixed and committed before independent review begins.

Execute **strictly sequentially** to avoid CPU/RAM contention and port collisions: finish Phase 1 (iOS) and shut it down cleanly **before** booting Phase 2 (Android). Detailed CLI recipes live in [references/platform-commands.md](references/platform-commands.md); when boot, build, signing, Metro, or UI-driver failures occur, consult the `rn-emulator-recovery` skill for symptom-based recovery hints.

## Hard Rules

1. **Sequential Execution Only**: Complete Phase 1 (iOS) and run `xcrun simctl shutdown` before booting Phase 2 (Android).
2. **Local Builds Only**: Never run `eas build` or any metered cloud build. Use `xcodebuild` (iOS Simulator) and `./gradlew :app:assembleDebug` (Android).
3. **Never Strip iOS Entitlements**: Do NOT use `CODE_SIGNING_ALLOWED=NO` (it strips App Group `.entitlements` and crashes Share Extensions / native inbox modules on launch). Always ad-hoc sign with `CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO`.
4. **Install/Diagnose UI Drivers Instead of Skipping**: If an iOS UI driver (`axe`, `idb`, or `maestro`) is missing or fails, diagnose the exact root cause and install or recover it (e.g., prebuilt `axe` binary when Homebrew CLT rejects beta macOS). Only mark a step blocked when recovery genuinely fails, with exact error evidence.
5. **No Auth/Security Bypass & Honest Evidence Boundary**: Never spoof sign-in tokens or bypass access checks. Separate observed screen-by-screen PASS/FAIL from auth-gated `OPEN / UNVERIFIED` cases.
6. **Clean Teardown**: Shut down simulators, emulators, and Metro daemons before finishing, keep screenshots/dumps in a scratch directory, and verify `git status` is clean.

## Phase 1: iOS Simulator Verification (First)

1. **Driver Readiness**: Verify `axe` (`~/.local/bin/axe` or `PATH`) is installed and `axe doctor --udid <UDID>` reports `ready`.
2. **Boot & Start Metro**: Boot an iPhone simulator (`xcrun simctl boot` + `bootstatus -b`) and start Metro (`expo start --port 8081 --clear`) as a background daemon.
3. **Local Debug Build & Launch**: Build with `xcodebuild -sdk iphonesimulator ... CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO`, install, launch, and confirm Metro bundles JS with zero fatal errors.
4. **Mandatory Screen-by-Screen UI Walk (`axe`)**:
   - Inspect live accessibility tree (`axe describe-ui --udid <UDID>`) to read real element IDs/labels/frames.
   - Dismiss onboarding/gates, navigate through **every accessible top-level tab and changed subscreen**, and test back/dismiss transitions.
   - Exercise changed gestures (e.g., edge-tap no-op vs edge-swipe modal open/close, verifying post-close visual state has no stuck transform/layout drift).
   - Test URL scheme deep links (`xcrun simctl openurl`), inspect screenshots visually, and check `xcrun simctl spawn <UDID> log show` for fatal/JS exceptions.
5. **Clean iOS Shutdown**: Run `xcrun simctl shutdown <UDID>` and verify state is `Shutdown` before Phase 2.

## Phase 2: Android Emulator Verification (Second)

1. **Boot AVD & Reverse Metro**: Boot an AVD headless (`-no-window -no-audio -no-boot-anim -gpu swiftshader_indirect`), wait for `sys.boot_completed == 1`, and run `adb reverse tcp:8081 tcp:8081`.
2. **Local Debug Build & Launch**: Run `./gradlew :app:assembleDebug`, clear `adb logcat -c`, install (`adb install -r`), and launch `.MainActivity`.
3. **Mandatory Screen-by-Screen UI Walk (`adb` + `uiautomator`)**:
   - Capture screenshot + `uiautomator dump` so every `input tap` / `input swipe` uses measured bounds.
   - Dismiss LogBox warnings if overlapping lower controls, walk every accessible tab/changed screen, test taps vs swipes (respecting Android's ~24dp right-edge System Back zone), test native intents (`ACTION_SEND`, deep links), and inspect post-close screenshots/bounds for drift.
   - Check `adb logcat -d -s ReactNativeJS:E AndroidRuntime:E` for zero fatal crashes.
4. **Fix-and-Reverify Before Stage 3**: When any runtime defect appears, reproduce it with a minimal focused test, commit atomically, reload/reinstall, and re-verify on the live runtime before handing off to Stage 3 Golden Set A/B.
5. **Clean Teardown**: Run `adb emu kill`, stop Metro daemon, confirm `adb devices` is empty, and verify `git status` is clean.

## Output Report Format

```text
Result: RUNTIME ACCEPTED | NEEDS CORRECTION | PARTIAL (OPEN CASES REMAIN)
iOS Simulator (<Device>, <iOS Version>, <Driver>):
  - Screen Walk & Gestures PASS: <screens/actions + screenshots/logs>
  - Observed FAIL / Fixed: <defect + commit + re-verification>
  - OPEN / UNVERIFIED: <auth-gated or physical-device-only cases>
Android Emulator (<AVD>, <API>):
  - Screen Walk & Gestures PASS: <screens/actions + screenshots/XML/logcat>
  - Observed FAIL / Fixed: <defect + commit + re-verification>
  - OPEN / UNVERIFIED: <auth-gated or physical-device-only cases>
Cleanup: iOS Shutdown / Android Killed / Metro Stopped / git status clean
```
