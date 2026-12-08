package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestChildBudgetPublicIntakeCannotBorrowWorkerOrForeignAuthority(t *testing.T) {
	ctx := context.Background()
	state, svc, parent := plannedRun(t)
	common := api.NewManaged(svc, nil)
	body := api.UserGoal{Source: "cli", ExternalKey: "child-api", RepoID: "r", Text: "bounded investigation", Goal: domain.GoalAnswer, BudgetParent: &domain.BudgetParent{RunID: parent.ID, ExpectedVersion: parent.Version, Reason: "include follow-up in original limit"}}
	raw, err := domain.EncodeStrict(body)
	if err != nil {
		t.Fatal(err)
	}
	req := api.Request{SchemaVersion: "v2", ProjectID: "p", CommandID: "child-api", Payload: raw}
	for _, principal := range []api.Principal{{Actor: "owner", AttemptToken: "worker"}, {Actor: "foreign"}} {
		if _, err := common.Invoke(ctx, "submit", req, principal); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal(err)
		}
	}
	response, err := common.Invoke(ctx, "submit", req, api.Principal{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	receipt := response.(api.RunReceipt)
	r, err := state.ReadRun(ctx, receipt.RunID)
	if err != nil || r.ParentRunID != parent.ID || r.Request.BudgetParent == nil || *r.Request.BudgetParent != *body.BudgetParent {
		t.Fatal(r, err)
	}
	if _, err := common.Control(ctx, "cancel", api.ControlRequest{SchemaVersion: "v2", RunID: parent.ID}, api.Principal{Actor: "owner"}); err != nil {
		t.Fatal(err)
	}
	r, err = state.ReadRun(ctx, receipt.RunID)
	if err != nil || !r.CancelRequested {
		t.Fatal("public cancel missed child", r, err)
	}
}

func TestCompletedParentCanFundExplicitFollowupWithoutReopeningOutcome(t *testing.T) {
	ctx := context.Background()
	state, _, svc, parent, _ := validatedIntegrationRun(t)
	command := domain.BudgetGrantCommand{CommandID: "followup-funds", ExpectedVersion: parent.Version, AdditionalCalls: 2, Reason: "bounded post-completion diagnosis"}
	if _, err := svc.GrantRunBudget(ctx, parent.ID, "owner", command); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("terminal budget granted without pending follow-up", err)
	}
	child, step := budgetChild(t, state, svc, parent.ID, "completed-parent-child")
	current, _ := state.ReadRun(ctx, parent.ID)
	command.ExpectedVersion = current.Version
	if _, err := svc.GrantRunBudget(ctx, parent.ID, "owner", command); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Claim(ctx, step); err != nil {
		t.Fatal(err)
	}
	current, _ = state.ReadRun(ctx, parent.ID)
	if current.Status != domain.RunDone || current.Request.Goal != parent.Request.Goal || current.PlanRevision != parent.PlanRevision {
		t.Fatal("follow-up reopened original outcome", current)
	}
	approvalBeforeCancel := current.Version
	if err := svc.Cancel(ctx, parent.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	current, _ = state.ReadRun(ctx, parent.ID)
	stopped, _ := state.ReadRun(ctx, child.ID)
	if current.Status != domain.RunDone || current.CancelRequested || !stopped.CancelRequested {
		t.Fatal("terminal parent cancel changed original outcome or missed child", current, stopped)
	}
	if _, err := svc.Submit(ctx, domain.IntakeRequest{Actor: "owner", ProjectID: "p", RepoID: "r", Source: "cli", ExternalKey: "stale-after-family-cancel", Text: "stale follow-up", Goal: domain.GoalAnswer, BudgetParent: &domain.BudgetParent{RunID: parent.ID, ExpectedVersion: approvalBeforeCancel, Reason: "approval obtained before cancellation"}}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("family cancellation retained stale child authorization", err)
	}
}
