package git

import (
	"context"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

// FastForwardRef applies only an explicit commit to an unoccupied local branch.
// The caller owns candidate verification, action authorization and durable intent.
// Git's expected-old update protects against ref movement after observation;
// arbitrary external checkout/config writers are outside the daemon's lock.
func (c *Client) FastForwardRef(ctx context.Context, key, repo, ref, expected, target string) error {
	if err := c.checkFastForward(ctx, repo, ref, expected, target); err != nil {
		return err
	}
	return c.effect(ctx, key, repo, "update-ref", "--no-deref", ref, target, expected)
}

func (c *Client) checkFastForward(ctx context.Context, repo, ref, expected, target string) error {
	if !ValidOID(expected) || !ValidOID(target) || len(expected) != len(target) {
		return domain.ErrInvalidRequest
	}
	if err := c.directRef(ctx, repo, ref); err != nil {
		return err
	}
	for _, oid := range []string{expected, target} {
		actual, err := c.ResolveCommit(ctx, repo, oid)
		if err != nil {
			return err
		}
		if actual != oid {
			return domain.ErrConflict
		}
	}
	ancestry, err := c.command(ctx, "git-read-ancestor:"+randomKey(), repo, "merge-base", "--is-ancestor", expected, target)
	if err != nil {
		return err
	}
	if ancestry.ExitCode != 0 {
		return domain.ErrConflict
	}
	trees, err := c.Worktrees(ctx, repo)
	if err != nil {
		return err
	}
	for _, tree := range trees {
		if tree.Branch == ref {
			return domain.ErrConflict
		}
	}
	return nil
}

func localIntegrationBinding(r domain.LocalIntegration) error {
	if err := r.Command.Validate(); err != nil {
		return err
	}
	if r.RunID == "" || r.EffectID != domain.EffectID("local_integrate:"+string(r.RunID)) || r.Actor == "" || r.Project.Owner != r.Actor || r.PolicyVersion != "local-ff-v1" || r.Project.StableRef != r.Command.StableRef {
		return domain.ErrConflict
	}
	return nil
}
func (c *Client) integrationProject(ctx context.Context, r domain.LocalIntegration) error {
	if err := localIntegrationBinding(r); err != nil {
		return err
	}
	root, common, err := c.identity(ctx, r.Project.RepoPath)
	if err != nil {
		return err
	}
	if root != r.Project.RepoPath || common != r.Project.CommonDir {
		return domain.ErrConflict
	}
	return c.directRef(ctx, root, r.Command.StableRef)
}
func (c *Client) IntegrateLocal(ctx context.Context, r domain.LocalIntegration) (string, error) {
	if _, ok := c.runner.(commandReconciler); !ok {
		return "", &domain.LocalIntegrationNotSent{Cause: domain.ErrUnsupported}
	}
	if err := c.integrationProject(ctx, r); err != nil {
		return "", &domain.LocalIntegrationNotSent{Cause: err}
	}
	if err := c.checkFastForward(ctx, r.Project.RepoPath, r.Command.StableRef, r.Command.ExpectedStableOID, r.Command.CandidateOID); err != nil {
		return "", &domain.LocalIntegrationNotSent{Cause: err}
	}
	if err := c.effect(ctx, string(r.EffectID), r.Project.RepoPath, "update-ref", "--no-deref", r.Command.StableRef, r.Command.CandidateOID, r.Command.ExpectedStableOID); err != nil {
		return "", err
	}
	return c.ObserveLocalIntegration(ctx, r)
}
func (c *Client) ObserveLocalIntegration(ctx context.Context, r domain.LocalIntegration) (string, error) {
	if err := localIntegrationBinding(r); err != nil {
		return "", err
	}
	reconciler, ok := c.runner.(commandReconciler)
	if !ok {
		return "", domain.ErrUnsupported
	}
	if err := reconciler.ReconcileCommand(ctx, string(r.EffectID)); err != nil {
		return "", err
	}
	if err := c.integrationProject(ctx, r); err != nil {
		return "", err
	}
	return c.ResolveCommit(ctx, r.Project.RepoPath, r.Command.StableRef)
}

func (c *Client) RefContains(ctx context.Context, repo, ref, oid string) (bool, error) {
	if !ValidOID(oid) {
		return false, domain.ErrInvalidRequest
	}
	if err := c.directRef(ctx, repo, ref); err != nil {
		return false, err
	}
	tip, err := c.ResolveCommit(ctx, repo, ref)
	if err != nil {
		return false, err
	}
	out, err := c.command(ctx, "git-read-included:"+randomKey(), repo, "merge-base", "--is-ancestor", oid, tip)
	if err != nil {
		return false, err
	}
	switch out.ExitCode {
	case 0:
		return true, nil
	case 1:
		return false, nil
	default:
		return false, domain.ErrEvidenceUnavailable
	}
}
func (c *Client) RefAbsent(ctx context.Context, repo, ref string) (bool, error) {
	if err := c.directRef(ctx, repo, ref); err != nil {
		return false, err
	}
	out, err := c.command(ctx, "git-read-absent:"+randomKey(), repo, "show-ref", "--verify", "--quiet", ref)
	if err != nil {
		return false, err
	}
	switch out.ExitCode {
	case 0:
		return false, nil
	case 1:
		return true, nil
	default:
		return false, domain.ErrEvidenceUnavailable
	}
}
