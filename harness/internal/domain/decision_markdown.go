package domain

import (
	"fmt"
	"strings"
)

// DecisionHeader selects verbatim sections of the approved
// Markdown. Worker reports, live checkouts and decision answers are never inputs.
type DecisionHeader struct {
	RequireChecks []string `json:"require_checks,omitempty"`
	ID            string   `json:"id"`
	Version       string   `json:"version"`
	Project       string   `json:"project"`
	Workflow      string   `json:"workflow"`
	Topic         string   `json:"topic"`
	State         string   `json:"state"`
	Source        string   `json:"source"`
	Area          string   `json:"area,omitempty"`
	Until         int64    `json:"until,omitempty"`
	ManagedOnly   bool     `json:"managed_only,omitempty"`
}

func ReadDecision(section string) (DecisionHeader, error) {
	var h DecisionHeader
	line, body, _ := strings.Cut(section, "\n")
	raw, ok := strings.CutPrefix(line, "<!-- rd-decision ")
	raw, end := strings.CutSuffix(raw, " -->")
	if !ok || !end || strings.TrimSpace(body) == "" || DecodeStrict([]byte(raw), &h) != nil {
		return h, ErrInvalidRequest
	}
	if h.ID == "" || h.Version == "" || h.Topic == "" || h.Workflow == "" || h.Project == "" || h.State == "" || !ValidSourcePath(h.Source) || !strings.HasSuffix(h.Source, ".md") || h.Until < 0 || h.Area != "" && !ValidSourcePath(h.Area) {
		return h, ErrInvalidRequest
	}
	for _, id := range h.RequireChecks {
		if !scopeName.MatchString(id) || h.Workflow != "quick-code" {
			return h, ErrInvalidRequest
		}
	}
	return h, nil
}
func (h DecisionHeader) applies(run Run, w WorkflowSettings, paths []string) bool {
	if h.State != "approved" || h.Project != run.Request.ProjectID || h.Workflow != w.Name || h.Until != 0 && (run.CreatedAt <= 0 || run.CreatedAt >= h.Until) {
		return false
	}
	if h.ManagedOnly && (w.Name != "inquiry" || len(w.Roles) != 1 || !w.Roles[0].RequireMCP) {
		return false
	}
	if h.Area == "" {
		return true
	}
	for _, p := range paths {
		if p == h.Area || strings.HasPrefix(p, h.Area+"/") || strings.HasPrefix(h.Area, p+"/") {
			return true
		}
	}
	return false
}
func (s SettingsSnapshot) ApplyDecisions(run Run, w WorkflowSettings, paths []string) (WorkflowSettings, error) {
	var requirements []string
	topics := map[string]string{}
	ids := map[string]bool{}
	for _, section := range s.DecisionMarkdown {
		h, err := ReadDecision(section)
		if err != nil {
			return w, err
		}
		if !h.applies(run, w, paths) {
			continue
		}
		if old, ok := topics[h.Topic]; ok {
			return w, fmt.Errorf("%w: decision conflict %s (%s, %s)", ErrUnsupported, h.Topic, old, h.ID)
		}
		if ids[h.ID] {
			return w, fmt.Errorf("%w: ambiguous decision %s", ErrUnsupported, h.ID)
		}
		ids[h.ID] = true
		topics[h.Topic] = h.ID
		requirements = append(requirements, section)
	}
	if len(requirements) == 0 {
		return w, nil
	}
	w.Steps = append([]WorkflowStep(nil), w.Steps...)
	for i, step := range w.Steps {
		w.Steps[i].Requirements = append(append([]string(nil), step.Requirements...), requirements...)
	}
	return w, nil
}
