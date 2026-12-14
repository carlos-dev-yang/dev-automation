package app_test

import (
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/app"
	"strings"
	"testing"
)

func TestRuntimeConfigRejectsAmbiguousAndUnboundedStartup(t *testing.T) {
	valid := `{"schema_version":"v2","state_dir":"/private/tmp/harness-fixture","listen":"127.0.0.1:0","operator":"owner","token_env":"TEST_OPERATOR_TOKEN","poll_millis":100,"shutdown_millis":5000,"management_concurrency":4,"provider":{"executable":"/registered/codex","version":"test","models":["small"],"efforts":["low"],"env_names":["PATH"]}}`
	config, err := app.ReadRuntimeConfig(strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(config)
	if err != nil || strings.Contains(string(encoded), "secret-value") {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(valid, "{", `{"record_usage_raw":true,`, 1),
		strings.Replace(valid, "{", `{"debug":true,"record_usage_raw":true,"usage_folder":"../outside",`, 1),
		strings.Replace(valid, `"schema_version":"v2"`, `"check_commands":{"test":{"executable":"relative"}},"schema_version":"v2"`, 1),
		strings.Replace(valid, `"schema_version":"v2"`, `"check_commands":{"test":{"executable":"/bin/test","env_names":["TEST_OPERATOR_TOKEN"]}},"schema_version":"v2"`, 1),
		strings.Replace(valid, `"schema_version":"v2"`, `"check_commands":{"test":{"executable":"/bin/test","env_names":["RD_ATTEMPT_TOKEN"]}},"schema_version":"v2"`, 1),
		strings.Replace(valid, `"schema_version":"v2"`, `"protected_paths":{"project":["../escape"]},"schema_version":"v2"`, 1),
		strings.Replace(valid, `"127.0.0.1:0"`, `"0.0.0.0:8080"`, 1),
		strings.Replace(valid, `"shutdown_millis":5000`, `"shutdown_millis":0`, 1),
		strings.Replace(valid, `"management_concurrency":4`, `"management_concurrency":1000`, 1),
		strings.Replace(valid, `"state_dir":"/private/tmp/harness-fixture"`, `"state_dir":"relative"`, 1),
		strings.Replace(valid, `"env_names":["PATH"]`, `"env_names":["RD_ATTEMPT_TOKEN"]`, 1),
		strings.Replace(valid, `"schema_version":"v2"`, `"schema_version":"v2","schema_version":"v2"`, 1),
		strings.Replace(valid, `"schema_version":"v2"`, `"schema_version":"v2","unexpected":true`, 1),
	} {
		if _, err := app.ReadRuntimeConfig(strings.NewReader(bad)); err == nil {
			t.Fatal("unsafe or ambiguous config accepted", bad)
		}
	}
}
