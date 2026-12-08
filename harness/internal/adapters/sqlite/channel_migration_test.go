package sqlite

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

func TestChannelMessageMigrationPreservesExistingGoalReceipt(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	state, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.Close() })
	now := time.Now().UnixMilli()
	identity := domain.ChannelIdentity{Channel: "local", AccountID: "account", ConversationID: "room", ExternalActorID: "external"}
	binding := domain.ChannelBindingRecord{Owner: "owner", Revision: 1, CreatedAt: now, Command: domain.ChannelBindingCommand{CommandID: "bind", Identity: identity, ProjectID: "p", Enabled: true, Reason: "old enrollment"}}
	request := domain.ChannelGoalRequest{ExpectedBindingRevision: 1, Goal: domain.GoalAnswer, Envelope: domain.InboundEnvelope{Identity: identity, MessageID: "1", Text: "original goal", Payload: "raw", ReceivedAt: now}}
	intake := domain.IntakeRequest{Actor: "owner", Source: request.Envelope.Source(), ExternalKey: "1", ProjectID: "p", RepoID: "r", Text: request.Envelope.Text, Payload: request.Envelope.Payload, Goal: request.Goal}
	receipt := domain.ChannelIntakeReceipt{Request: request, Binding: binding, RequestHash: request.Hash(), RunID: "run", IntakeHash: intake.Hash(), AcceptedAt: now}
	err = state.Transact(ctx, func(tx ports.StateTx) error {
		if err := tx.InsertProject(ctx, domain.Project{ID: "p", Owner: "owner", RepoID: "r", RepoPath: t.TempDir(), CommonDir: t.TempDir(), StableRef: "refs/heads/main", WorkspaceRoot: t.TempDir(), CreatedAt: now}); err != nil {
			return err
		}
		if err := tx.InsertRun(ctx, domain.Run{ID: "run", Request: intake, InputHash: intake.Hash(), Status: domain.RunPlanning, Version: 1, PlanRevision: 1, CreatedAt: now}); err != nil {
			return err
		}
		if err := tx.InsertChannelBinding(ctx, binding); err != nil {
			return err
		}
		return tx.InsertChannelIntake(ctx, receipt)
	})
	if err != nil {
		t.Fatal(err)
	}
	// Restore the exact 041 table, populated with an admitted goal, then let the
	// normal reopen apply 042. This is a real migration, not JSON round-trip only.
	legacy, err := migrations.ReadFile("migrations/041_channels.sql")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(legacy), "CREATE TABLE channel_intakes")
	if start < 0 {
		t.Fatal("missing legacy table")
	}
	if _, err := state.db.ExecContext(ctx, string(legacy[start:])); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.ExecContext(ctx, `INSERT INTO channel_intakes SELECT message_key,binding_key,binding_revision,run_id,record_json FROM channel_messages; DROP TABLE channel_messages; DELETE FROM schema_migrations WHERE version='042_channel_controls.sql';`); err != nil {
		t.Fatal(err)
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	state = reopened
	var actual domain.ChannelIntakeReceipt
	if err := state.Transact(ctx, func(tx ports.StateTx) error {
		var err error
		actual, err = tx.ReadChannelIntake(ctx, request.Envelope.MessageKey())
		return err
	}); err != nil || !reflect.DeepEqual(actual, receipt) {
		t.Fatal(actual, err)
	}
}
