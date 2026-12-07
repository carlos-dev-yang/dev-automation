package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/app"
	"path/filepath"
	"testing"
)

func TestStandaloneCLIUsesCatalogAndRejectsUnavailableExecution(t *testing.T) {
	root, err := filepath.Abs("../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	request := `{"schema_version":"v2","guide":{"role":"implementer","channel":"dev","required_ids":["impl-design-driven"],"context_budget_bytes":16384}}`
	var output, logs bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"guide", "--skills-root", root}, bytes.NewBufferString(request), &output, &logs)
	var response struct {
		SchemaVersion string `json:"schema_version"`
		Result        struct {
			Preview bool `json:"preview"`
			Bundle  struct {
				ID   string `json:"id"`
				Must string `json:"must"`
			} `json:"bundle"`
		} `json:"result"`
	}
	if err := json.Unmarshal(output.Bytes(), &response); err != nil {
		t.Fatalf("invalid response %q: %v", output.String(), err)
	}
	if code != 0 || !response.Result.Preview || response.Result.Bundle.ID == "" || response.Result.Bundle.Must == "" {
		t.Fatalf("guide: %d %s", code, output.String())
	}
	output.Reset()
	code = app.RunCLI(context.Background(), []string{"submit"}, bytes.NewBufferString(`{"schema_version":"v2","command_id":"new","payload":{"text":"change"}}`), &output, &logs)
	var failure struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(output.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if code != 2 || failure.Error.Code != "kernel_unavailable" {
		t.Fatalf("execution stub: %d %s", code, output.String())
	}
	output.Reset()
	code = app.RunCLI(context.Background(), []string{"guide", "--skills-root", root}, bytes.NewBufferString(`{"schema_version":"v2","guide":{},"MODE":"assist"}`), &output, &logs)
	if code != 2 {
		t.Fatal("unknown field bypassed strict request")
	}
	t.Setenv("RD_ATTEMPT_TOKEN", "worker-token")
	output.Reset()
	code = app.RunCLI(context.Background(), []string{"guide", "--skills-root", root}, bytes.NewBufferString(request), &output, &logs)
	if err := json.Unmarshal(output.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if code != 2 || failure.Error.Code != "kernel_unavailable" {
		t.Fatal("worker token downgraded to standalone preview")
	}

}
