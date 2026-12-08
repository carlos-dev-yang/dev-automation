package domain

import "strings"

// PRLookupRequest identifies a previously intended Run PR. The marker is a
// correlation hint, never approval, a verdict, or proof of a protected branch.
type PRLookupRequest struct {
	Repository PRRepository `json:"repository"`
	RunID      RunID        `json:"run_id"`
	BaseRef    string       `json:"base_ref"`
}

func (r PRLookupRequest) HeadRef() string { return "codex/" + string(r.RunID) }
func (r PRLookupRequest) Marker() string  { return "<!-- rd-harness-run:" + string(r.RunID) + " -->" }
func (r PRLookupRequest) Valid() bool {
	return r.Repository.Valid() && scopeName.MatchString(string(r.RunID)) && validPRBranchName(r.HeadRef()) && validPRBranchName(r.BaseRef) && r.HeadRef() != r.BaseRef
}
func validPRBranchName(s string) bool {
	if s == "" || len(s) > 1024 || s == "@" || strings.ContainsAny(s, " ~^:?*[\\") || strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) >= 0 || strings.Contains(s, "..") || strings.Contains(s, "@{") {
		return false
	}
	for _, component := range strings.Split(s, "/") {
		if component == "" || strings.HasPrefix(component, ".") || strings.HasSuffix(component, ".") || strings.HasSuffix(component, ".lock") {
			return false
		}
	}
	return true
}
