package domain

import (
	"encoding/hex"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var providerPathName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

func (r PRRepository) Valid() bool {
	id, err := strconv.ParseInt(r.ID, 10, 64)
	return r.Provider == "github" && r.Host == "github.com" && err == nil && id > 0 && strconv.FormatInt(id, 10) == r.ID && providerPathName.MatchString(r.Owner) && providerPathName.MatchString(r.Name) && r.Owner != "." && r.Owner != ".." && r.Name != "." && r.Name != ".."
}
func (r PRRepository) MatchesEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	return r.Valid() && err == nil && u.Scheme == "https" && u.Host == r.Host && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.RawPath == "" && strings.EqualFold(strings.TrimSuffix(u.Path, ".git"), "/"+r.Owner+"/"+r.Name)
}

type PRRepositoryRegistration struct {
	ProjectID  string       `json:"project_id"`
	RemoteID   string       `json:"remote_id"`
	Repository PRRepository `json:"repository"`
}

func (r PRRepositoryRegistration) Valid() bool {
	return ValidProjectID(r.ProjectID) && scopeName.MatchString(r.RemoteID) && r.Repository.Valid()
}

type PRRepositoryRecord struct {
	Registration PRRepositoryRegistration `json:"registration"`
	Remote       SyncRemote               `json:"remote"`
	Owner        string                   `json:"owner"`
	CreatedAt    int64                    `json:"created_at"`
}
type PRObserveCommand struct {
	CommandID          string `json:"command_id"`
	ExpectedRunVersion int64  `json:"expected_run_version"`
	RemoteID           string `json:"remote_id"`
	Number             int64  `json:"number"`
	Reason             string `json:"reason"`
}

func (c PRObserveCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" || len(c.CommandID) > 256 || c.ExpectedRunVersion <= 0 || !scopeName.MatchString(c.RemoteID) || c.Number <= 0 || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 4096 {
		return ErrInvalidRequest
	}
	return nil
}

// PRLink freezes the candidate and final verification that a known PR was linked
// to. Subsequent provider observations never replace this validated source.
type PRLink struct {
	RunID        RunID              `json:"run_id"`
	Actor        string             `json:"actor"`
	Repository   PRRepositoryRecord `json:"repository"`
	PRID         string             `json:"pr_id"`
	PRNumber     int64              `json:"pr_number"`
	PlanRevision int64              `json:"plan_revision"`
	Candidate    Candidate          `json:"candidate"`
	BatchID      string             `json:"batch_id"`
	ContractHash string             `json:"contract_hash"`
	CreatedAt    int64              `json:"created_at"`
}
type PRObservationReceipt struct {
	Merge                *RemoteMergeObservation `json:"merge,omitempty"`
	CreationEffectID     EffectID                `json:"creation_effect_id,omitempty"`
	Sequence             int64                   `json:"sequence"`
	RunID                RunID                   `json:"run_id"`
	Actor                string                  `json:"actor"`
	Command              PRObserveCommand        `json:"command"`
	Observation          PRObservation           `json:"observation"`
	HeadMatchesCandidate bool                    `json:"head_matches_candidate"`
	BaseMatchesTarget    bool                    `json:"base_matches_target"`
}
type PRHistoryQuery struct {
	AfterSequence int64 `json:"after_sequence"`
}

type PRHistory struct {
	Link         PRLink                 `json:"link"`
	Observations []PRObservationReceipt `json:"observations"`
	NextSequence int64                  `json:"next_sequence"`
}

// Valid checks observation structure, not authenticity or branch acceptance.
func (o PRObservation) Valid() bool {
	id, err := strconv.ParseInt(o.ID, 10, 64)
	if !o.Repository.Valid() || err != nil || id <= 0 || strconv.FormatInt(id, 10) != o.ID || o.Number <= 0 || o.ObservedAt <= 0 || o.ProviderVersion == "" || o.HeadRef == "" || o.BaseRef == "" || !validPROID(o.HeadOID) || !validPROID(o.BaseOID) {
		return false
	}
	if len(o.HeadRef) > 1024 || len(o.BaseRef) > 1024 || strings.ContainsAny(o.HeadRef+o.BaseRef, "\x00\r\n\t") {
		return false
	}
	if o.HeadRepositoryID != "" {
		id, err := strconv.ParseInt(o.HeadRepositoryID, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != o.HeadRepositoryID {
			return false
		}
	}
	expectedURL := "https://github.com/" + o.Repository.Owner + "/" + o.Repository.Name + "/pull/" + strconv.FormatInt(o.Number, 10)
	if o.URL != expectedURL || o.Mergeability != PRMergeUnknown && o.Mergeability != PRMergePossible && o.Mergeability != PRMergeConflict {
		return false
	}
	return o.validMergeState()
}

func (o PRObservation) validMergeState() bool {
	if o.State == PRMerged {
		return o.MergedAt > 0 && validPROID(o.ResultingOID) && o.TestMergeOID == ""
	}
	if o.State != PROpen && o.State != PRClosed || o.ResultingOID != "" || o.MergedAt != 0 {
		return false
	}
	return o.TestMergeOID == "" || o.State == PROpen && o.Mergeability == PRMergePossible && validPROID(o.TestMergeOID)
}
func validPROID(s string) bool {
	raw, err := hex.DecodeString(s)
	return err == nil && (len(raw) == 20 || len(raw) == 32) && hex.EncodeToString(raw) == s && strings.Trim(s, "0") != ""
}
