---
name: rn-device-runtime-verify
description: >-
  [DRAFT][Stage 3][RN] Run sequential real-runtime verification on React Native
  and Expo apps: iOS Simulator first (boot, local debug build, launch, runtime
  checks, clean shutdown), then Android Emulator second (boot, local Gradle
  debug build, adb/uiautomator interaction, screenshot & logcat checks, clean
  teardown). Use when verifying actual native/JS runtime behavior after
  automated tests pass. Do NOT use for static code review, unit tests only,
  visual preference critique, or metered cloud builds (`eas build`).
metadata:
  status: draft
  version: "1.0"
  stages: [stage-3-a, stage-3-b]
  scopes: [stack:rn]
  roles: [implementer, reviewer-a, reviewer-b]
---

# RN Device Runtime Verify (Sequential iOS -> Android)

Verify React Native / Expo apps on real local runtimes **strictly sequentially** to avoid CPU/RAM contention and port collisions: complete all iOS Simulator checks and shut it down cleanly **before** booting the Android Emulator.

Read `docs/rn-foundation-ui/README.md` (if present) and the target change's verification checklist before starting. Detailed CLI recipes and platform pitfalls live in [references/platform-commands.md](references/platform-commands.md).

## Hard Rules

1. **Sequential Execution Only**: Never run iOS Simulator and Android Emulator simultaneously. Complete Phase 1 (iOS) and run `xcrun simctl shutdown` before starting Phase 2 (Android).
2. **Local Builds Only**: Never invoke `eas build` or any metered cloud build. Use `xcodebuild` (iOS Simulator) and `./gradlew :app:assembleDebug` (Android).
3. **Never Strip iOS Entitlements**: Do NOT build iOS Simulator apps with `CODE_SIGNING_ALLOWED=NO` (it strips `.entitlements` such as App Groups and crashes Share Extension / native inbox modules on launch). Always ad-hoc sign with `CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO`.
4. **No Auth/Security Bypass**: Never spoof sign-in tokens, inject fake credentials, or bypass access checks on simulators/emulators. Mark auth-gated flows `OPEN / UNVERIFIED` when no user session exists.
5. **Honest Evidence Boundary**: Never count unit tests, typecheck, or launch-only screenshots as runtime PASS for interactive gestures, auth flows, or screen transitions. Separate observed PASS/FAIL from `OPEN / UNVERIFIED`.
6. **Clean Teardown**: Shut down simulators, emulators, and Metro daemons before finishing, and verify `git status` remains clean (store screenshots/XML dumps in a scratch/artifact directory, never in tracked repo paths).

## Prerequisites

- macOS host with Xcode CLI (`xcrun simctl`, `xcodebuild`) and Android SDK (`emulator`, `adb`, `uiautomator`).
- Verify `node`/`pnpm` PATH if running in a non-login shell (`PATH="/opt/homebrew/bin:$PATH"` on Apple Silicon Homebrew).
- Confirm target app bundle/package ID, URL scheme, and Metro port (`8081`).

## Phase 1: iOS Simulator Verification (First)

1. **Discover & Boot**: Pick an available iPhone simulator via `xcrun simctl list devices available`, boot with `xcrun simctl boot <UDID>`, and wait via `xcrun simctl bootstatus <UDID> -b`.
2. **Start Metro Daemon**: Launch `expo start --port 8081 --clear` as a background daemon and confirm `http://localhost:8081/status` returns `packager-status:running`.
3. **Build Local Simulator `.app`**: Run `xcodebuild` targeting `-sdk iphonesimulator` with `CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO` (avoid `expo run:ios --device <UDID>` when it misclassifies simulator UDIDs as physical devices).
4. **Install, Launch & Observe**:
   - Uninstall stale bundle if entitlements changed, then `xcrun simctl install` and `xcrun simctl launch`.
   - Confirm Metro bundled JS with zero fatal errors and inspect `http://localhost:8081/json` for active Hermes runtime.
   - Capture screenshots (`xcrun simctl io <UDID> screenshot`), inspect visually, test URL schemes (`xcrun simctl openurl`), and check unified logs (`xcrun simctl spawn <UDID> log show`) for crashes/exceptions.
   - If no iOS UI automation driver (`idb`/`maestro`) is installed, record interactive iOS gestures as `OPEN / UNVERIFIED` instead of guessing.
5. **Shutdown iOS Simulator**: Run `xcrun simctl shutdown <UDID>` and confirm state is `Shutdown` before Phase 2.

## Phase 2: Android Emulator Verification (Second)

1. **Boot AVD & Reverse Metro**: List AVDs (`emulator -list-avds`), start one headless (`-no-window -no-audio -no-boot-anim -gpu swiftshader_indirect` when GUI is unnecessary), wait until `adb shell getprop sys.boot_completed` prints `1`, and run `adb reverse tcp:8081 tcp:8081`.
2. **Build Local Debug APK**: Run `./gradlew :app:assembleDebug` in `<app>/android`.
3. **Install, Launch & Exercise Live UI**:
   - Clear logs (`adb logcat -c`), install APK (`adb install -r`), and launch `.MainActivity`.
   - Capture both screenshots (`adb exec-out screencap -p`) and accessibility hierarchy (`adb shell uiautomator dump`) so every tap/swipe uses real measured bounds, not guessed coordinates.
   - Actively exercise changed screens and flows: dismiss onboarding, navigate tabs, test taps vs swipes (avoid Android's outer ~24dp right-edge System Back zone unless testing exclusion), trigger native intents (`ACTION_SEND`, deep links), and inspect post-interaction screenshots for layout/animation drift (e.g., stuck `Animated.Value` transforms after modal close).
   - Scan `adb logcat -d -s ReactNativeJS:E AndroidRuntime:E` for uncaught JS or native exceptions.
4. **Fix-and-Reverify Loop**: When a real runtime defect is observed, reproduce it in a focused unit/component test, fix it in an atomic commit, reload Metro / reinstall, and re-verify on the live emulator until both screenshot and UI hierarchy confirm the fix.
5. **Shutdown Android & Metro**: Run `adb emu kill`, stop the Metro daemon, confirm `adb devices` is empty, and check `git status` is clean.

## Output Report Format

Return a concise, evidence-backed runtime report (compatible with `rn-foundation-quality-review`):

```text
Result: RUNTIME ACCEPTED | NEEDS CORRECTION | PARTIAL (OPEN CASES REMAIN)
iOS Simulator (<Device>, <iOS Version>, <Build>):
  - Observed PASS: <scenario + screenshot/log evidence>
  - Observed FAIL / Fixed: <defect + commit + re-verification evidence>
  - OPEN / UNVERIFIED: <untested interactive or auth-gated scenarios>
Android Emulator (<AVD>, <API>, <Build>):
  - Observed PASS: <scenario + screenshot/XML/logcat evidence>
  - Observed FAIL / Fixed: <defect + commit + re-verification evidence>
  - OPEN / UNVERIFIED: <auth-gated or device-only scenarios>
Cleanup: iOS Shutdown / Android Killed / Metro Stopped / git status clean
```
