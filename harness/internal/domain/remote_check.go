package domain

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// RemoteCheckRequest addresses one known provider check. Its identity is not a
// proof of latest required-check coverage or permission to merge.
type RemoteCheckRequest struct {
	Repository PRRepository `json:"repository"`
	ID         int64        `json:"id"`
}

func (r RemoteCheckRequest) Valid() bool { return r.Repository.Valid() && r.ID > 0 }

type RemoteCheckObservation struct {
	Repository      PRRepository         `json:"repository"`
	ID              int64                `json:"id"`
	SuiteID         int64                `json:"suite_id"`
	AppID           int64                `json:"app_id"`
	AppSlug         string               `json:"app_slug,omitempty"`
	Workflow        *CheckWorkflowOrigin `json:"workflow,omitempty"`
	Name            string               `json:"name"`
	HeadOID         string               `json:"head_oid"`
	ExternalID      string               `json:"external_id"`
	Status          string               `json:"status"`
	Conclusion      string               `json:"conclusion"`
	CompletedAt     int64                `json:"completed_at"`
	SuiteStatus     string               `json:"suite_status"`
	SuiteConclusion string               `json:"suite_conclusion"`
	SuiteUpdatedAt  int64                `json:"suite_updated_at"`
	ObservedAt      int64                `json:"observed_at"`
	ProviderVersion string               `json:"provider_version"`
}

func (o RemoteCheckObservation) Valid() bool {
	if len(o.AppSlug) > 256 || strings.ContainsAny(o.AppSlug, " /\t\r\n\x00") || o.Workflow != nil && (o.AppSlug != "github-actions" || !o.Workflow.Valid() || o.Workflow.SuiteID != o.SuiteID || o.Workflow.CheckID != o.ID) {
		return false
	}
	if !o.Repository.Valid() || o.ID <= 0 || o.SuiteID <= 0 || o.AppID <= 0 || !validPROID(o.HeadOID) || strings.TrimSpace(o.Name) == "" || len(o.Name) > 256 || !utf8.ValidString(o.Name) || strings.ContainsAny(o.Name, "\x00\r\n") || len(o.ExternalID) > 4096 || !utf8.ValidString(o.ExternalID) || o.ObservedAt <= 0 || o.SuiteUpdatedAt <= 0 || o.ProviderVersion == "" {
		return false
	}
	if !validRemoteCheckState(o.Status, o.Conclusion) || !validRemoteCheckState(o.SuiteStatus, o.SuiteConclusion) {
		return false
	}
	if o.Status == "completed" {
		return o.CompletedAt > 0
	}
	return o.CompletedAt == 0
}
func validRemoteCheckState(status, conclusion string) bool {
	if status == "completed" {
		return slices.Contains([]string{"action_required", "cancelled", "failure", "neutral", "success", "skipped", "stale", "timed_out"}, conclusion)
	}
	return conclusion == "" && slices.Contains([]string{"queued", "in_progress", "waiting", "requested", "pending"}, status)
}
