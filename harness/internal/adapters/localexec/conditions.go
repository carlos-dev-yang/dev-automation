package localexec

import (
	"bytes"
	"encoding/json"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
)

// Only a host-approved provider wrapper may enable this observation contract.
// Plain CLI output, requested flags, and nested agent messages are not facts.
func observeConditions(out process.Output, enabled bool) (domain.KnownString, domain.KnownString) {
	unknown := domain.KnownString{}
	if !enabled || out.Truncated || out.TimedOut || !out.ExitKnown || out.ExitCode != 0 {
		return unknown, unknown
	}
	var model, effort domain.KnownString
	seen := false
	for _, line := range bytes.Split(out.Stdout, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var envelope map[string]json.RawMessage
		if err := domain.DecodeStrict(line, &envelope); err != nil {
			return unknown, unknown
		}
		var kind string
		if err := json.Unmarshal(envelope["type"], &kind); err != nil {
			return unknown, unknown
		}
		if kind != "rd.execution.observed" {
			continue
		}
		if seen {
			return unknown, unknown
		}
		seen = true
		var event struct {
			Type          string `json:"type"`
			SchemaVersion string `json:"schema_version"`
			Model         string `json:"model"`
			Effort        string `json:"effort"`
		}
		if err := domain.DecodeStrict(line, &event); err != nil || event.SchemaVersion != "v1" || strings.TrimSpace(event.Model) == "" || strings.TrimSpace(event.Effort) == "" || len(event.Model) > 256 || len(event.Effort) > 256 {
			return unknown, unknown
		}
		model = domain.KnownString{Known: true, Value: event.Model}
		effort = domain.KnownString{Known: true, Value: event.Effort}
	}
	return model, effort
}
