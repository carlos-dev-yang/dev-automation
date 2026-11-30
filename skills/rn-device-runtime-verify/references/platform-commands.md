# Platform CLI Recipes & Real Runtime Pitfalls

## Phase 1: iOS Simulator + AXe UI Driver Commands

```bash
# 0. Install AXe iOS UI driver (if missing)
# Standard Homebrew:
PATH="/opt/homebrew/bin:$PATH" brew tap cameroncooke/axe
PATH="/opt/homebrew/bin:$PATH" brew trust cameroncooke/axe
PATH="/opt/homebrew/bin:$PATH" brew install cameroncooke/axe/axe

# Fallback when Homebrew rejects beta macOS CLT (AXe tarball is already prebuilt):
TARBALL=$(PATH="/opt/homebrew/bin:$PATH" brew --cache cameroncooke/axe/axe)
mkdir -p "$HOME/.local/opt/axe" "$HOME/.local/bin"
tar -xzf "$TARBALL" -C "$HOME/.local/opt/axe"
/usr/bin/codesign --force --sign - --timestamp=none \
  "$HOME/.local/opt/axe/Frameworks/FBControlCore.framework" \
  "$HOME/.local/opt/axe/Frameworks/FBSimulatorControl.framework" \
  "$HOME/.local/opt/axe/axe"
ln -sf "$HOME/.local/opt/axe/axe" "$HOME/.local/bin/axe"

# 1. Discover, boot simulator, and verify AXe readiness
xcrun simctl list devices available
xcrun simctl boot <UDID>
xcrun simctl bootstatus <UDID> -b
axe doctor --udid <UDID>

# 2. Start Metro bundler daemon (keep running across Phase 1 & Phase 2)
PATH="/opt/homebrew/bin:$PATH" pnpm --filter <app> exec expo start --port 8081 --clear
curl -sf http://localhost:8081/status

# 3. Build Simulator .app WITH entitlements preserved (ad-hoc signed)
xcodebuild \
  -workspace <app>/ios/<Scheme>.xcworkspace \
  -scheme <Scheme> \
  -configuration Debug \
  -sdk iphonesimulator \
  -destination "id=<UDID>" \
  -derivedDataPath <app>/ios/build/DerivedData \
  CODE_SIGN_IDENTITY="-" \
  CODE_SIGNING_REQUIRED=NO \
  build

# 4. Install, launch, and drive screen-by-screen UI via AXe
xcrun simctl uninstall <UDID> <BUNDLE_ID> 2>/dev/null || true
xcrun simctl install <UDID> <app>/ios/build/DerivedData/Build/Products/Debug-iphonesimulator/<App>.app
xcrun simctl launch <UDID> <BUNDLE_ID>
sleep 6
axe describe-ui --udid <UDID> > <SCRATCH_DIR>/ios/ui.json
axe screenshot --udid <UDID> --output <SCRATCH_DIR>/ios/01-launch.png
axe tap --id <testID> --udid <UDID>
axe tap --label "<AccessibilityLabel>" --udid <UDID>
axe tap -x <X> -y <Y> --udid <UDID>
axe swipe --start-x 395 --start-y 722 --end-x 260 --end-y 722 --duration 0.3 --delta 10 --udid <UDID>
xcrun simctl openurl <UDID> "<scheme>://"
xcrun simctl spawn <UDID> log show --last 3m --predicate 'process == "<ProcessName>" AND (eventMessage CONTAINS[c] "Fatal" OR eventMessage CONTAINS[c] "Unhandled JS" OR eventMessage CONTAINS[c] "NSException")' --style compact | tail -n 40

# 5. Mandatory clean shutdown BEFORE Android Phase 2
xcrun simctl shutdown <UDID>
```

### iOS Pitfalls Learned in Practice

- **`expo run:ios --device <UDID>` signing failure**: Can misclassify a simulator UDID as a physical device and fail with `No code signing certificates are available`. Prefer direct `xcodebuild -sdk iphonesimulator ...`.
- **`CODE_SIGNING_ALLOWED=NO` entitlement crash**: Strips `.entitlements` (such as App Group `group.<bundle-id>`), causing immediate runtime crashes in Share Extensions / `ExpoSharing.getSharedPayloadBatch()` (`The file doesn't exist`). Always use `CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO` and uninstall any previously unsigned bundle before reinstalling.
- **Manual `codesign` without extensions**: Re-signing only the outer `.app` without embedded `.appex` plugins causes `launch` to fail with `No such process`. Let `xcodebuild` sign the entire bundle with `CODE_SIGN_IDENTITY="-"`.
- **Homebrew CLT rejection on beta macOS**: `brew install cameroncooke/axe/axe` may fail its CLT precheck even though the archive is prebuilt; fetch the cached tarball and ad-hoc sign `FBControlCore.framework`, `FBSimulatorControl.framework`, and `axe`.

---

## Phase 2: Android Emulator Commands

```bash
# 1. Boot AVD (only AFTER iOS Simulator is shut down)
emulator -list-avds
emulator -avd <AVD_NAME> -no-window -no-audio -no-boot-anim -gpu swiftshader_indirect &
adb wait-for-device
until [ "$(adb shell getprop sys.boot_completed | tr -d '\r')" = "1" ]; do sleep 2; done
adb reverse tcp:8081 tcp:8081

# 2. Build local Debug APK (never EAS cloud build)
PATH="/opt/homebrew/bin:$PATH" bash -lc 'cd <app>/android && ./gradlew :app:assembleDebug'

# 3. Clear logcat, install, launch, and capture screenshot + UI hierarchy
adb logcat -c
adb install -r <app>/android/app/build/outputs/apk/debug/app-debug.apk
adb shell am start -n <PACKAGE_ID>/.MainActivity
sleep 8
adb exec-out screencap -p > <SCRATCH_DIR>/android/01-launch.png
adb shell uiautomator dump /sdcard/ui-01.xml
adb exec-out cat /sdcard/ui-01.xml > <SCRATCH_DIR>/android/01-launch.xml

# 4. Interact using measured XML bounds (never guess coordinates)
adb shell input tap <X> <Y>
adb shell input swipe <X1> <Y1> <X2> <Y2> 300
adb shell input keyevent 4   # Android Back

# 5. Test Android Share Intent (ACTION_SEND)
adb shell am start \
  -a android.intent.action.SEND \
  -t text/plain \
  -n <PACKAGE_ID>/.MainActivity \
  --es android.intent.extra.TEXT "<SHARED_URL_OR_TEXT>"

# 6. Check for fatal JS / native crashes
adb logcat -d -s ReactNativeJS:E AndroidRuntime:E

# 7. Clean shutdown
adb emu kill
adb devices
```

### Android Pitfalls Learned in Practice

- **Android System Back Edge Zone**: With Gesture Navigation enabled (API 29+), swipes starting within ~24dp of the right/left screen bevel trigger OS System Back and exit the app. Always test in-app edge gestures inside the intended capture band and record both bezel-edge and inner-band behavior.
- **LogBox Banner Overlap in Debug Builds**: React Native's bottom warning toast (`Open debugger to view warnings.`) can intercept touches/swipes near the bottom of the screen. Dismiss it via its close button bounds from `uiautomator dump` before testing lower-screen gestures.
- **Mock vs Real `PanResponder` Gap**: Unit test mocks often inject `{ x0, y0 }` into `onMoveShouldSetPanResponderCapture`, whereas real React Native `PanResponder` leaves `gestureState.x0 === 0` and `y0 === 0` until `onResponderGrant`. Live emulator swipes catch this immediately.
- **Native-Driver Animation Unmount Drift**: Starting an `Animated.spring(..., { useNativeDriver: true })` right before unmounting the animated component (e.g., opening a modal on the same tick) cancels the spring mid-flight and leaves the `Animated.Value` stuck on remount. Always inspect post-close screenshots and `uiautomator` bounds.
