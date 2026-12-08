package domain

import (
	"strings"
	"unicode/utf8"
)

// PRDraftRequest is a fixed create intent. Its caller must supply durable action
// approval; the provider adapter cannot grant that authority itself.
type PRDraftRequest struct {
	Lookup  PRLookupRequest `json:"lookup"`
	HeadOID string          `json:"head_oid"`
	Title   string          `json:"title"`
	Body    string          `json:"body"`
}

func (r PRDraftRequest) Valid() bool {
	return r.Lookup.Valid() && validPROID(r.HeadOID) && strings.TrimSpace(r.Title) != "" && len(r.Title) <= 256 && !strings.ContainsAny(r.Title, "\x00\r\n") && utf8.ValidString(r.Title) && utf8.ValidString(r.Body) && len(r.Body) <= 65536 && !strings.Contains(r.Body, "<!-- rd-harness-run:")
}
func (r PRDraftRequest) BodyWithMarker() string { return r.Body + "\n\n" + r.Lookup.Marker() + "\n" }

type PRCreateResult struct {
	Observation   PRObservation `json:"observation"`
	AlreadyExists bool          `json:"already_exists"`
}

// PRCreateNotSent only describes failure before this call's POST. It does not
// prove that a previous uncertain attempt never created a PR.
type PRCreateNotSent struct{ Cause error }

func (e *PRCreateNotSent) Error() string { return "PR create rejected before dispatch" }
func (e *PRCreateNotSent) Unwrap() error { return e.Cause }
