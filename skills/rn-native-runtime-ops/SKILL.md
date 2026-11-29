---
name: rn-native-runtime-ops
description: >-
  [DRAFT][Stage 2][RN] Diagnose, prepare, and run React Native / Expo native
  iOS and Android development environments, recover from stale machine-path
  build caches, handle Xcode/SDK signing and UIScene pitfalls, and verify real
  runtime rendering. Use when setting up local RN native toolchains, launching
  Expo/RN apps on simulators or emulators, or troubleshooting native build and
  startup crashes. Do NOT use for product UI design, business logic coding,
  static architecture review, or non-RN web/backend projects.
metadata:
  status: draft
  version: "1.0"
  stages: [stage-2]
  scopes: [stack:rn]
  roles: [implementer]
---

# React Native / Expo Native Runtime & Environment Ops

로컬 macOS 환경에서 React Native / Expo 앱의 네이티브 툴체인을 검증하고, iOS 시뮬레이터·Android 에뮬레이터 구동을 재현 가능하게 수행한다.

## 1. Prerequisites & Pre-flight Doctor (추측 금지)

네이티브 빌드를 실행하기 전에 프로젝트가 실제로 요구하는 버전을 먼저 읽어 로컬 환경과 대조한다.

1. **버전 요구치 실측**:
   - 루트 `package.json`의 `engines.node`, `packageManager` 확인.
   - Android 버전은 추측하지 않고 `node_modules/.pnpm/react-native*/node_modules/react-native/gradle/libs.versions.toml` 또는 앱 Gradle 설정에서 `compileSdk`, `buildTools`, `ndkVersion`을 읽어 `ANDROID_HOME` 설치 패키지와 대조한다.
2. **필수 환경 변수·도구 확인**:
   - `JAVA_HOME` (JDK 17), `ANDROID_HOME` / `ANDROID_SDK_ROOT`, `LANG=en_US.UTF-8` 및 `LC_ALL=en_US.UTF-8` (CocoaPods 필수).
   - `node`, `pnpm`, `watchman`, `pod`, `adb`, `xcodebuild`, `xcrun simctl` 가용성 확인.
3. **레포 정책 우선**:
   - 대상 저장소에 고정 시뮬레이터 런처(예: `scripts/ios-simulator-config.mjs`), 로컬 APK 빌드·배포 가이드, 또는 EAS Cloud Build 승인 정책이 존재하면 임의로 우회하지 않고 우선 준수한다.

## 2. 머신 이전·클론 시 숨은 경로 오염 복구

기존 머신에서 복사·이전된 워크스페이스에서는 gitignored 네이티브 캐시가 이전 경로(`/Users/<old>/...`, 구 Cellar Node 경로)를 품고 있어 빌드가 깨진다.

1. **iOS `NODE_BINARY` 경로 점검**:
   - 각 앱의 `ios/.xcode.env.local`(untracked)이 특정 Cellar 버전 경로를 가리키면 안정 심볼릭 링크(예: `export NODE_BINARY=/opt/homebrew/bin/node`)로 갱신한다.
2. **Android Autolinking / Gradle 캐시 오염 복구**:
   - Gradle이 `Configuring project '...' without an existing directory is not allowed` 또는 이전 사용자 경로를 출력하며 실패하면, **gitignored 생성 디렉터리만** 정리한 뒤 재빌드한다:
     - `android/build`, `android/app/build`, `android/.gradle`, `android/.kotlin`, `android/app/.cxx`
3. **추적 파일 보호**:
   - `git status`로 추적 파일 오염 여부를 확인한다. 환경 복구 목적으로 추적된 소스·설정을 승인 없이 수정하지 않는다.

## 3. iOS · Android 병렬 구동 규율

1. **워크스페이스 의존성 선행 빌드**:
   - 모노레포 앱 실행 전 공유 패키지를 먼저 빌드한다(`pnpm --filter '<app>^...' --workspace-concurrency=1 --if-present build`).
2. **단일 Metro 서버 & 포트 충돌 방지**:
   - iOS와 Android를 함께 띄울 때는 앱당 Metro 서버 1개만 띄우고, 네이티브 런처에는 `--no-bundler`를 사용한다.
   - Expo CLI에서 `--port`와 `--no-bundler`는 상호 배타적이므로 동시에 전달하지 않는다.
3. **기기 부팅 및 포트 포워딩**:
   - Android 에뮬레이터는 `adb wait-for-device` 후 `sys.boot_completed=1`이 될 때까지 대기하고 `adb reverse tcp:<port> tcp:<port>`를 설정한다.
   - iOS는 `xcrun simctl boot`로 대상 기기를 부팅한다. Xcode 27+에서 `Simulator.app`이 없으면 `/Applications/Xcode.app/Contents/Applications/DeviceHub.app`을 확인한다.

## 4. Xcode / iOS 최신 SDK 장애 진단 분기

1. **시뮬레이터 코드 서명 요구 (`No code signing certificates are available to use`)**:
   - `com.apple.developer.applesignin` 또는 `com.apple.developer.associated-domains` entitlement가 있는 앱은 `expo run:ios`가 시뮬레이터 빌드에서도 개발 서명을 요구한다.
   - 영구 해결: `Xcode -> Settings -> Accounts`에 Apple 계정 로그인을 안내한다.
   - 즉시 시뮬레이터 검증이 필요할 때: `xcodebuild -workspace <App>.xcworkspace -scheme <App> -configuration Debug -sdk iphonesimulator -destination "id=<UDID>" CODE_SIGNING_ALLOWED=YES CODE_SIGN_IDENTITY="-" DEVELOPMENT_TEAM="" PROVISIONING_PROFILE_SPECIFIER="" build` 후 `xcrun simctl install` / `launch`로 구동한다.
2. **iOS 27+ SDK 실행 즉시 종료 (`EXC_BREAKPOINT` / `SIGTRAP`)**:
   - 앱 설치 후 홈 화면으로 즉시 튕기면 `~/Library/Logs/DiagnosticReports/<App>-*.ips`를 확인한다.
   - 트리거 프레임에 `_UIApplicationEvaluateRuntimeIssueForNoSceneLifecycleAdoption`이 있으면 iOS 27+ SDK의 `UIScene` 라이프사이클 미적용이 원인이다.
   - 근본 원인(`UIApplicationSceneManifest` + `SceneDelegate` 누락 또는 Expo SDK 업그레이드 필요)을 명시하고, gitignored `ios/` 임시 검증과 추적 코드 변경(Expo config plugin)을 명확히 구분해 보고한다.

## 5. 런타임 검증 완료 계약 (Hard Rule)

- **금지**: `BUILD SUCCEEDED`, `BUILD SUCCESSFUL`, 또는 앱 설치 완료만으로 "구동 완료"라고 보고하지 않는다.
- **필수 증거**:
  1. 각 플랫폼(iOS / Android)의 **Metro 번들링 완료 로그** 확인.
  2. `xcrun simctl io <UDID> screenshot` 및 `adb exec-out screencap -p`으로 캡처한 **실제 화면 이미지**를 직접 확인해 홈 화면 복귀(크래시)가 아닌 앱 UI 렌더링을 검증.
  3. 작업 종료 시 `git status` 상태와 추적 파일 변경 없음을 보고.

## 6. 보고 출력 형식

```text
RN Native Runtime Check: [PASS | PARTIAL | BLOCKED]
- Toolchain & Versions: [node / pnpm / java / android sdk+ndk / xcode / cocoapods / watchman]
- Cache / Path Fixes Applied (gitignored only): [목록 또는 없음]
- iOS Runtime Evidence: [디바이스·런타임 / Metro 번들 로그 / 스크린샷 확인 결과]
- Android Runtime Evidence: [AVD·API / Metro 번들 로그 / 스크린샷 확인 결과]
- Follow-up / Known Constraints: [서명 계정, UIScene 영구 플러그인, 런타임 불일치 등]
```

## 7. Failure Cases & Evidence Index (필요 시에만 로드)

평소 실행 시에는 본문 규칙만 따른다. 아래 상황에서만 [사례 인덱스](references/cases/README.md)를 열어 해당 유형의 단일 사례 파일을 조회하거나 갱신한다:
- 에러 시그니처 대조가 필요한 네이티브 빌드·구동 장애 진단 시
- `draft -> official` 승격/폐기 또는 SDK 업그레이드에 따른 규칙 만료 검토 시

