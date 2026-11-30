---
name: rn-emulator-recovery
description: >-
  [DRAFT][Stage 2/3][RN] Concise symptom-to-recovery hint guide when iOS
  Simulator or Android Emulator boot, local build, signing, install, Metro
  connection, or UI-driver automation fails. Use immediately on simulator or
  emulator failures to diagnose root cause and recover without wasting tokens.
  Do NOT use for normal happy-path verification (use `rn-device-runtime-verify`)
  or metered cloud builds (`eas build`).
metadata:
  status: draft
  version: "1.0"
  stages: [stage-2, stage-3-a]
  scopes: [stack:rn]
  roles: [implementer, reviewer-a, reviewer-b]
---

# RN Emulator & Simulator Failure Recovery Hints

When iOS Simulator or Android Emulator fails during local runtime verification, match the **symptom → check → recovery** below before inventing ad-hoc workarounds. Keep attempts tight: if 2 distinct recovery tries fail on the same blocker, stop and report the exact check output.

## Common / Metro / Host

| Symptom | Check First | Recovery Hint |
| :--- | :--- | :--- |
| `node`/`pnpm` command not found in subshell | `echo "$PATH"` / `which node` | Prefix `PATH="/opt/homebrew/bin:$PATH"` (or active Node shim path). |
| Blank white screen or `Unable to load script` | `curl -sf http://localhost:8081/status`, Metro log, Android `adb reverse --list` | Start `expo start --port 8081 --clear`, wait until Metro finishes bundling before screenshot, and run `adb reverse tcp:8081 tcp:8081` on Android. |
| Severe lag, OOM, or port conflict | `xcrun simctl list devices booted` & `adb devices` | Never run iOS & Android simultaneously; shut down one completely before booting the other. |

## iOS Simulator

| Symptom | Check First | Recovery Hint |
| :--- | :--- | :--- |
| `expo run:ios --device <UDID>` fails with `No code signing certificates` | Expo misclassified Simulator UDID as physical device | Build directly with `xcodebuild -sdk iphonesimulator -destination "id=<UDID>" CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO`. |
| Launch crash in Share Extension / App Group (`The file doesn't exist`) or Keychain error | Was app built with `CODE_SIGNING_ALLOWED=NO`? (strips `.entitlements`) | Rebuild with `CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO`, `simctl uninstall` stale bundle, reinstall, relaunch. |
| `simctl launch` fails with `No such process` after manual `codesign` | Embedded `.appex` plugins inside `<App>.app/PlugIns` left unsigned | Avoid manual outer-only `codesign`; let `xcodebuild` sign the full bundle via `CODE_SIGN_IDENTITY="-"`. |
| `Simulator.app` GUI missing / cannot open window | `xcrun simctl list devices available` | Run headless: `xcrun simctl boot` + `bootstatus -b` + `simctl io screenshot` + `axe` (no GUI needed). |
| `axe` missing or `brew install` blocked by beta macOS CLT check | Inspect formula `.rb` — `AXe` release archive is prebuilt | `brew fetch` cached tarball → unpack to `~/.local/opt/axe` → ad-hoc `codesign` `FBControlCore.framework`, `FBSimulatorControl.framework`, `axe` → verify `axe doctor --udid <UDID>`. |
| Unclear JS or native crash on iOS | `xcrun simctl spawn <UDID> log show --last 2m --predicate 'process == "<App>"'` & `localhost:8081/json` | Inspect exact exception line; `simctl terminate` or `uninstall`+`install` if stale state persists. |

## Android Emulator

| Symptom | Check First | Recovery Hint |
| :--- | :--- | :--- |
| AVD fails to boot / Vulkan or snapshot hang | Emulator stdout log for GPU or `default_boot` snapshot error | Boot headless with `-no-window -no-audio -no-boot-anim -gpu swiftshader_indirect` (add `-no-snapshot-load` if snapshot is corrupted); wait for `getprop sys.boot_completed == 1`. |
| `adb devices` shows `offline` / `unauthorized` | `adb devices` | Run `adb kill-server && adb start-server`; if still stuck, `adb emu kill` and reboot AVD. |
| `INSTALL_FAILED_UPDATE_INCOMPATIBLE` or stale native code | Existing debug/release signature mismatch | `adb uninstall <package>` then `adb install -r ...`. Never fall back to `eas build`. |
| Tap/swipe misses button or hits wrong control | `adb shell uiautomator dump` XML bounds & bottom LogBox banner | Always tap/swipe using measured XML bounds; dismiss debug LogBox warning toast before interacting near the bottom edge. |
| Left/right edge swipe exits app to Home (`NexusLauncherActivity`) | `dumpsys window \| grep mCurrentFocus` & start X (~24dp OS Back zone) | Start swipe inside app's non-system band. If swipe still does nothing, verify whether code relies on `PanResponder` `gesture.x0/y0` (always `0` before `onResponderGrant`). |
| Unclear JS or native crash on Android | `adb logcat -d -s ReactNativeJS:E AndroidRuntime:E` | Clear via `adb logcat -c` before repro, capture exact stack trace, and check post-modal screenshot bounds for `useNativeDriver` unmount drift. |

## Boundaries & Escalation

- **No Cloud / No Auth Bypass**: Never use `eas build` as a workaround and never spoof OAuth/credentials to bypass login screens (mark auth-gated flows `OPEN / UNVERIFIED`).
- **2-Strike Stop**: If the same blocker remains unresolved after 2 distinct recovery attempts (e.g., missing Xcode Simulator runtime or host permissions), stop immediately and report: `(1) symptom`, `(2) diagnostic check output`, `(3) attempted recoveries`, `(4) minimal host fix needed`.
