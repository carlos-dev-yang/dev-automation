package github

import (
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type repository struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
}
type branch struct {
	Ref  string      `json:"ref"`
	SHA  string      `json:"sha"`
	Repo *repository `json:"repo"`
}
type pullRequest struct {
	Body           *string    `json:"body"`
	ID             int64      `json:"id"`
	Number         int64      `json:"number"`
	State          string     `json:"state"`
	Draft          *bool      `json:"draft"`
	Merged         *bool      `json:"merged"`
	MergedAt       *time.Time `json:"merged_at"`
	Mergeable      *bool      `json:"mergeable"`
	MergeCommitSHA *string    `json:"merge_commit_sha"`
	Head           *branch    `json:"head"`
	Base           *branch    `json:"base"`
}

func (p pullRequest) observation(request domain.PRReadRequest, observedAt int64) (domain.PRObservation, error) {
	invalid := &domain.PRReadFailure{Code: "invalid_response"}
	if p.ID <= 0 || p.Number != request.Number || p.Draft == nil || p.Merged == nil || p.State != "open" && p.State != "closed" || !validBranch(p.Head) || !validBranch(p.Base) || p.Base.Repo == nil {
		return domain.PRObservation{}, invalid
	}
	repo := p.Base.Repo
	if strconv.FormatInt(repo.ID, 10) != request.Repository.ID || !strings.EqualFold(repo.FullName, request.Repository.Owner+"/"+request.Repository.Name) {
		return domain.PRObservation{}, &domain.PRReadFailure{Code: "identity_mismatch"}
	}
	o := domain.PRObservation{Repository: request.Repository, ID: strconv.FormatInt(p.ID, 10), Number: p.Number,
		URL:   "https://github.com/" + request.Repository.Owner + "/" + request.Repository.Name + "/pull/" + strconv.FormatInt(p.Number, 10),
		State: domain.PRState(p.State), Draft: *p.Draft, HeadRef: p.Head.Ref, HeadOID: p.Head.SHA, BaseRef: p.Base.Ref, BaseOID: p.Base.SHA,
		Mergeability: domain.PRMergeUnknown, ObservedAt: observedAt, ProviderVersion: apiVersion}
	if p.Head.Repo != nil {
		if p.Head.Repo.ID <= 0 {
			return domain.PRObservation{}, invalid
		}
		o.HeadRepositoryID = strconv.FormatInt(p.Head.Repo.ID, 10)
	}
	if p.Mergeable != nil {
		o.Mergeability = domain.PRMergeConflict
		if *p.Mergeable {
			o.Mergeability = domain.PRMergePossible
		}
	}
	if *p.Merged {
		if p.State != "closed" || p.MergedAt == nil || p.MergedAt.UnixMilli() <= 0 || p.MergeCommitSHA == nil || !validOID(*p.MergeCommitSHA) {
			return domain.PRObservation{}, invalid
		}
		o.State = domain.PRMerged
		o.MergedAt = p.MergedAt.UnixMilli()
		o.ResultingOID = *p.MergeCommitSHA
	} else {
		if p.MergedAt != nil {
			return domain.PRObservation{}, invalid
		}
		if p.MergeCommitSHA != nil && *p.MergeCommitSHA != "" {
			if !validOID(*p.MergeCommitSHA) {
				return domain.PRObservation{}, invalid
			}
			if p.State == "open" && o.Mergeability == domain.PRMergePossible {
				o.TestMergeOID = *p.MergeCommitSHA
			}
		}
	}
	return o, nil
}
func validBranch(b *branch) bool {
	return b != nil && b.Ref != "" && len(b.Ref) <= 1024 && strings.IndexFunc(b.Ref, func(r rune) bool { return r < 32 || r == 127 }) < 0 && validOID(b.SHA)
}
func validOID(oid string) bool {
	raw, err := hex.DecodeString(oid)
	return err == nil && (len(raw) == 20 || len(raw) == 32) && hex.EncodeToString(raw) == oid && strings.Trim(oid, "0") != ""
}
