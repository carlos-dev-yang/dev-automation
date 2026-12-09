package domain

import "strings"

// PublicationCommand approves an exact validated candidate. ApprovalRef is a
// human review record, not an assertion that a remote branch was integrated.
type PublicationCommand struct {
	CommandID          string      `json:"command_id"`
	ImprovementRunID   RunID       `json:"improvement_run_id"`
	ExpectedRunVersion int64       `json:"expected_run_version"`
	ReplayExecutionID  string      `json:"replay_execution_id"`
	CommitOID          string      `json:"commit_oid"`
	Version            string      `json:"version"`
	Kind               string      `json:"kind"`
	Scope              string      `json:"scope"`
	Snapshot           ArtifactRef `json:"snapshot"`
	SourcePath         string      `json:"source_path"`
	ApprovalRef        string      `json:"approval_ref"`
	Reason             string      `json:"reason"`
}
type Publication struct {
	ID         string             `json:"id"`
	Actor      string             `json:"actor"`
	Command    PublicationCommand `json:"command"`
	ProposalID string             `json:"proposal_id"`
	Rollback   *Activation        `json:"rollback,omitempty"`
	CreatedAt  int64              `json:"created_at"`
}

func (c PublicationCommand) Valid() bool {
	a := ActivationRequest{Kind: c.Kind, Scope: c.Scope, Snapshot: c.Snapshot, ApprovalRef: c.ApprovalRef, Reason: c.Reason}
	return a.Valid() && validEvolutionText(c.CommandID, 256) && c.ImprovementRunID != "" && c.ExpectedRunVersion > 0 && validEvolutionText(c.ReplayExecutionID, 256) && validEvolutionText(c.Version, 128) && ValidSourcePath(c.SourcePath) && strings.TrimSpace(c.ApprovalRef) != "" && strings.TrimSpace(c.Reason) != ""
}

// ValidatePublicationBasis does not replace evidence, source or owner checks.
func ValidatePublicationBasis(c PublicationCommand, r Run, p ReplayPlan, out ReplayResult, candidate Candidate) error {
	if !c.Valid() {
		return ErrInvalidRequest
	}
	if r.ID != c.ImprovementRunID || r.Version != c.ExpectedRunVersion || r.Status != RunDone || r.CancelRequested || r.Improvement == nil || r.Request.Goal != GoalValidated {
		return ErrConflict
	}
	if p.Command.ProposalID != r.Improvement.Proposal.ID || out.ExecutionID != c.ReplayExecutionID || out.Comparison.Quality != Pass || out.Comparison.BudgetStatus != "within" {
		return ErrConflict
	}
	if !candidate.Target.Valid() || candidate.Target.Kind != TargetCommit || candidate.Target.Commit.RepoID != r.Request.RepoID || candidate.Target.Commit.OID != c.CommitOID {
		return ErrConflict
	}
	if c.Kind == "skills" {
		if r.Improvement.Proposal.Command.Kind != "skill" || c.SourcePath != "skills" || p.Spec.Candidate.SkillVersion != c.Snapshot.ID {
			return ErrConflict
		}
	} else if r.Improvement.Proposal.Command.Kind != "control" || p.Spec.Candidate.PolicyVersion != c.Snapshot.ID {
		return ErrConflict
	}
	return nil
}

type PublicationFile struct {
	Path string
	Data []byte
}
