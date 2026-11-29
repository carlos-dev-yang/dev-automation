# Failure Cases & Evidence Index (`rn-native-runtime-ops`)

진단·개정·`draft -> official` 승격 판단 시 필요한 사례만 선택적으로 읽는다.
모든 사례는 **근본 원인(root cause) 유형당 1개 파일**로 관리하며, 동일 유형 재발 시 새 파일을 만들지 않고 기존 파일의 `Observed`와 `Environment`만 갱신한다.

| Case File | Error Signature / Trigger | Linked Rule | Status | Revisit / Expiry Trigger |
| :--- | :--- | :--- | :--- | :--- |
| [stale-machine-paths-ios-android.md](./stale-machine-paths-ios-android.md) | `projectDirectory '/Users/<old>/...' does not exist` / `.xcode.env.local` 구 Cellar 경로 | `SKILL.md` §2 | `active` | 로컬 네이티브 폴더를 워크스페이스 간 복사하지 않게 될 때 |
| [expo-cli-port-no-bundler-conflict.md](./expo-cli-port-no-bundler-conflict.md) | `--port and --no-bundler are mutually exclusive arguments` | `SKILL.md` §3 | `active` | `@expo/cli`가 `--no-bundler`와 `--port` 동시 지정을 허용할 때 |
| [ios-entitlement-simulator-signing.md](./ios-entitlement-simulator-signing.md) | `No code signing certificates are available to use` (시뮬레이터 빌드) | `SKILL.md` §4.1 | `active` | `@expo/cli`가 시뮬레이터 entitlement 빌드에서 개발 서명 강제를 해제할 때 |
| [ios-27-uscene-lifecycle-crash.md](./ios-27-uscene-lifecycle-crash.md) | `EXC_BREAKPOINT` / `_UIApplicationEvaluateRuntimeIssueForNoSceneLifecycleAdoption` | `SKILL.md` §4.2, §5 | `active` | 모든 대상 앱이 `UIScene` 기본 지원 Expo SDK(58+)로 업그레이드될 때 |
