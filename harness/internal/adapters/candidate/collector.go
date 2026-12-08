package candidate

import (
	"bytes"
	"context"
	"errors"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"reflect"
	"slices"
)

type Source interface {
	Inspect(context.Context, domain.Resource) (gitadapter.Snapshot, error)
}
type Changes interface {
	ChangedPaths(context.Context, string, string, string) ([]string, error)
}
type Collector struct {
	store   ports.EvidenceStore
	source  Source
	changes Changes
}

func New(store ports.EvidenceStore, source Source, changes Changes) *Collector {
	return &Collector{store: store, source: source, changes: changes}
}

func (c *Collector) ObserveTarget(ctx context.Context, resource domain.Resource, repoID string) (domain.TargetObservation, error) {
	if c.source == nil || repoID == "" || resource.Kind != "worktree" || resource.State != "present" {
		return domain.TargetObservation{}, domain.ErrUnsupported
	}
	snapshot, err := c.source.Inspect(ctx, resource)
	if err != nil {
		return domain.TargetObservation{}, err
	}
	return domain.TargetObservation{Target: domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: repoID, OID: snapshot.OID}}, Dirty: snapshot.Dirty}, nil
}
func (c *Collector) Capture(ctx context.Context, r domain.CandidateCapture) (domain.CandidateObservation, error) {
	contract, err := c.inputContract(ctx, r)
	if err != nil {
		return domain.CandidateObservation{}, err
	}
	if r.Step.Spec.Mutable {
		return c.captureCommit(ctx, r, contract)
	}
	if r.Step.Spec.Kind == domain.StepPlan {
		return c.capturePlan(ctx, r, contract)
	}
	if contract.Workflow != "inquiry" || r.Run.Request.Goal != domain.GoalAnswer {
		return domain.CandidateObservation{}, domain.ErrUnsupported
	}
	if r.Attempt.WorkspaceID != "" {
		return c.captureSourceAnswer(ctx, r, contract)
	}
	if contract.Source != nil || r.Plan.Source != nil {
		return domain.CandidateObservation{}, domain.ErrConflict
	}
	return c.captureAnswer(ctx, r)
}
func (c *Collector) inputContract(ctx context.Context, r domain.CandidateCapture) (domain.ExecutionContract, error) {
	var contract domain.ExecutionContract
	a := r.Attempt
	if a.Status != domain.AttemptExited || !a.CleanupComplete || a.BatchID != "" || a.RunID != r.Run.ID || a.StepID != r.Step.ID || a.PlanRevision != r.Run.PlanRevision || a.PlanRevision != r.Step.PlanRevision || a.Role != r.Step.Spec.Role || a.InputRef != r.Input.ID || a.OutputRef != r.Report.ID || a.Mutable != r.Step.Spec.Mutable {
		return contract, domain.ErrConflict
	}
	loaded, err := contextassembly.LoadStored(ctx, c.store, r.Input)
	if err != nil {
		return contract, err
	}
	if !reflect.DeepEqual(r.Progress, loaded.Manifest.Progress) || !r.PlanningContext.Equal(loaded.Manifest.PlanningContext) {
		return contract, domain.ErrConflict
	}
	b := loaded.Manifest.Binding
	if b == nil || b.RunID != a.RunID || b.StepID != a.StepID || b.PlanRevision != a.PlanRevision || b.PlanHash != r.Plan.ContractHash || b.WorkspaceID != a.WorkspaceID || b.Generation != a.Generation || b.Role != a.Role || b.Purpose != a.Purpose {
		return contract, domain.ErrConflict
	}
	if err := domain.DecodeStrict(loaded.Contract, &contract); err != nil {
		return contract, err
	}
	return contract, validateRecoveryCapture(r, contract)
}
func (c *Collector) report(ctx context.Context, r domain.CandidateCapture) (domain.WorkerReport, bool, error) {
	raw, err := c.store.Read(ctx, r.Report)
	if err != nil {
		return domain.WorkerReport{}, false, err
	}
	report, err := domain.ParseWorkerReport(raw)
	if err != nil {
		return report, false, nil //nolint:nilerr // Malformed output is an incomplete submission, handled by the bounded finalizer.
	}
	if report.Intent != "completed" {
		return report, false, domain.ErrConflict
	}
	return report, true, nil
}
func (c *Collector) captureAnswer(ctx context.Context, r domain.CandidateCapture) (domain.CandidateObservation, error) {
	return c.captureArtifact(ctx, r, "", "")
}
func (c *Collector) captureArtifact(ctx context.Context, r domain.CandidateCapture, format, sourceOID string) (domain.CandidateObservation, error) {
	observation := domain.CandidateObservation{OwnershipKnown: true, PlanningContext: r.PlanningContext}
	report, valid, err := c.report(ctx, r)
	if err != nil {
		return observation, err
	}
	if !valid || !deliveryFormat(report.Artifact, format) {
		return observation, nil
	}
	observation.Report = r.Report
	body, err := c.storeBytes(ctx, []byte(report.Artifact.Content))
	if err != nil {
		return observation, err
	}
	observation.Body = body
	observation.Target = domain.Target{Kind: domain.TargetArtifact, Artifact: &domain.ArtifactTarget{ID: body.ID, ContentHash: body.Hash}}
	observation.Manifest, err = c.manifest(ctx, r, observation, []string{}, report.Artifact.Format, sourceOID)
	return observation, err
}

func deliveryFormat(a *domain.ArtifactDelivery, format string) bool {
	if a == nil {
		return false
	}
	if format == "" {
		return slices.Contains([]string{"text", "markdown"}, a.Format)
	}
	return a.Format == format
}
func (c *Collector) captureCommit(ctx context.Context, r domain.CandidateCapture, contract domain.ExecutionContract) (domain.CandidateObservation, error) {
	observation := domain.CandidateObservation{Progress: r.Progress}
	if c.source == nil || c.changes == nil {
		return observation, domain.ErrUnsupported
	}
	resource := r.Resource
	if resource == nil || resource.OwnerRunID != r.Run.ID || resource.WorkspaceID != r.Attempt.WorkspaceID || resource.State != "present" || resource.Kind != "worktree" || resource.Ownership != "exclusive" {
		return observation, domain.ErrConflict
	}
	before, err := c.source.Inspect(ctx, *resource)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrUnauthorized) {
			return observation, nil
		}
		return observation, err
	}
	if !validProgressRepo(r) {
		return observation, domain.ErrConflict
	}
	base := changeBase(r)
	paths, err := c.changes.ChangedPaths(ctx, resource.Worktree.Path, base, before.OID)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrUnauthorized) {
			return observation, nil
		}
		return observation, err
	}
	if (before.Dirty && len(before.ChangedPaths) == 0) || !domain.ChangesWithinScope(paths, contract.DeclaredPaths) || !domain.ChangesWithinScope(before.ChangedPaths, contract.DeclaredPaths) {
		return observation, nil
	}
	// Automatic finalization needs both physical ownership and complete approved
	// scope, including dirty/index/untracked paths, even when the report is bad.
	observation.OwnershipKnown = true
	observation.Dirty = before.Dirty
	_, valid, err := c.report(ctx, r)
	if err != nil {
		return observation, err
	}
	if valid {
		observation.Report = r.Report
	}
	if valid && !before.Dirty {
		observation.Target = domain.Target{Kind: domain.TargetCommit, Commit: &domain.CommitTarget{RepoID: r.Run.Request.RepoID, OID: before.OID}}
		observation.Manifest, err = c.manifest(ctx, r, observation, paths, "", before.OID)
		if err != nil {
			return observation, err
		}
	}
	after, err := c.source.Inspect(ctx, *resource)
	if err != nil {
		return domain.CandidateObservation{}, err
	}
	if !sameSource(before, after) {
		return domain.CandidateObservation{}, domain.ErrConflict
	}
	return observation, nil
}
func sameSource(a, b gitadapter.Snapshot) bool {
	return a.OID == b.OID && a.Dirty == b.Dirty && a.Path == b.Path && a.CommonDir == b.CommonDir && a.Branch == b.Branch && slices.Equal(a.ChangedPaths, b.ChangedPaths)
}
func (c *Collector) storeBytes(ctx context.Context, raw []byte) (domain.ArtifactRef, error) {
	stage, err := c.store.Stage(ctx, bytes.NewReader(raw), 1<<20)
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return c.store.Finalize(ctx, stage)
}
func (c *Collector) manifest(ctx context.Context, r domain.CandidateCapture, o domain.CandidateObservation, paths []string, format, sourceOID string) (domain.ArtifactRef, error) {
	raw, err := domain.EncodeStrict(struct {
		Recovery          *domain.DevelopmentRecoverySource `json:"recovery,omitempty"`
		PlanningContext   *domain.PlanningContext           `json:"planning_context,omitempty"`
		ObservedSourceOID string                            `json:"observed_source_oid,omitempty"`
		Progress          *domain.Candidate                 `json:"progress,omitempty"`
		ChangeBaseOID     string                            `json:"change_base_oid,omitempty"`
		Source            *domain.SourceBinding             `json:"source,omitempty"`
		SchemaVersion     string                            `json:"schema_version"`
		RunID             domain.RunID                      `json:"run_id"`
		StepID            domain.StepID                     `json:"step_id"`
		AttemptID         domain.AttemptID                  `json:"attempt_id"`
		PlanHash          string                            `json:"plan_hash"`
		Generation        int64                             `json:"generation"`
		Target            domain.Target                     `json:"target"`
		Input             domain.ArtifactRef                `json:"input"`
		Report            domain.ArtifactRef                `json:"report"`
		Body              domain.ArtifactRef                `json:"body"`
		TranscriptRef     string                            `json:"transcript_ref"`
		ChangedPaths      []string                          `json:"changed_paths"`
		Format            string                            `json:"format"`
	}{r.Plan.Recovery, r.PlanningContext, sourceOID, r.Progress, changeBase(r), r.Plan.Source.Clone(), "v2", r.Run.ID, r.Step.ID, r.Attempt.ID, r.Plan.ContractHash, r.Attempt.Generation, o.Target, r.Input, r.Report, o.Body, r.Attempt.TranscriptRef, paths, format})
	if err != nil {
		return domain.ArtifactRef{}, err
	}
	return c.storeBytes(ctx, raw)
}

func (c *Collector) captureSourceAnswer(ctx context.Context, r domain.CandidateCapture, contract domain.ExecutionContract) (domain.CandidateObservation, error) {
	var empty domain.CandidateObservation
	resource := r.Resource
	if c.source == nil {
		return empty, domain.ErrUnsupported
	}
	if resource == nil || resource.Kind != "stable_view" || resource.StableView == nil || resource.OwnerProjectID != r.Run.Request.ProjectID || resource.OwnerRunID != "" || resource.Ownership != "shared" || resource.State != "present" || resource.WorkspaceID != r.Attempt.WorkspaceID {
		return empty, domain.ErrConflict
	}
	v := resource.StableView
	source := domain.SourceBinding{ProjectID: v.Spec.ProjectID, RepoID: v.Spec.RepoID, Ref: v.Spec.StableRef, OID: v.Spec.OID, ObservedAt: v.ObservedAt}
	if !source.Valid() || !contract.Source.Equal(&source) || !r.Plan.Source.Equal(&source) || v.Generation != r.Attempt.Generation {
		return empty, domain.ErrConflict
	}
	before, err := c.source.Inspect(ctx, *resource)
	if err != nil {
		return empty, err
	}
	if before.Dirty || len(before.Ignored) > 0 || before.OID != source.OID || r.Attempt.Dirty {
		return domain.CandidateObservation{Dirty: true}, nil
	}
	answer, err := c.captureAnswer(ctx, r)
	if err != nil {
		return empty, err
	}
	after, err := c.source.Inspect(ctx, *resource)
	if err != nil {
		return empty, err
	}
	if !sameSource(before, after) || len(after.Ignored) > 0 {
		return domain.CandidateObservation{Dirty: true}, nil
	}
	return answer, nil
}

func changeBase(r domain.CandidateCapture) string {
	if r.Progress != nil && r.Progress.Target.Commit != nil {
		return r.Progress.Target.Commit.OID
	}
	if recovery := r.Plan.Recovery; recovery != nil && r.Step.Ordinal == 0 && recovery.Failure.Candidate.Target.Commit != nil {
		return recovery.Failure.Candidate.Target.Commit.OID
	}
	if r.Resource != nil && r.Resource.Kind == "worktree" {
		return r.Resource.Worktree.BaseOID
	}
	return ""
}

func validProgressRepo(r domain.CandidateCapture) bool {
	return r.Progress == nil || (r.Progress.Target.Valid() && r.Progress.Target.Kind == domain.TargetCommit && r.Progress.Target.Commit.RepoID == r.Run.Request.RepoID)
}
