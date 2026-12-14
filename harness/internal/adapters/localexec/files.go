package localexec

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/contextassembly"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type executionRecord struct {
	Delivery      string                  `json:"delivery,omitempty"`
	PreparedAt    int64                   `json:"prepared_at,omitempty"`
	CLI           string                  `json:"cli,omitempty"`
	Stdin         domain.ArtifactRef      `json:"stdin,omitzero"`
	Runtime       domain.Resource         `json:"runtime"`
	SchemaVersion string                  `json:"schema_version"`
	OperationKey  string                  `json:"operation_key"`
	AttemptID     domain.AttemptID        `json:"attempt_id"`
	Input         domain.ArtifactRef      `json:"input"`
	Binding       domain.ExecutionBinding `json:"binding"`
	Requested     domain.RolePolicy       `json:"requested"`
	CWD           string                  `json:"cwd"`
	Mutable       bool                    `json:"mutable"`
	Resource      *domain.Resource        `json:"resource,omitempty"`
	Before        *gitadapter.Snapshot    `json:"before,omitempty"`
}

func (e *Executor) prepare(ctx context.Context, r domain.StartRequest, input contextassembly.PreparedInput) (executionRecord, error) {
	record := executionRecord{Delivery: input.Manifest.Delivery, Runtime: *r.Runtime, SchemaVersion: "v2", OperationKey: r.OperationKey, AttemptID: r.AttemptID, Input: r.Input, Binding: r.Binding, Requested: input.Manifest.Requested, Mutable: r.Mutable, Resource: r.Resource}
	if r.Resource != nil {
		resource := *r.Resource
		if e.source == nil || !validSourceRequest(r, input.Manifest) {
			return record, domain.ErrUnauthorized
		}
		before, err := e.source.Inspect(ctx, resource)
		if err != nil {
			return record, err
		}
		if !r.Mutable && (before.Dirty || len(before.Ignored) > 0 || (input.Manifest.Source != nil && before.OID != input.Manifest.Source.OID) || (input.Manifest.Target != nil && input.Manifest.Target.Kind == domain.TargetCommit && before.OID != input.Manifest.Target.Commit.OID)) {
			return record, domain.ErrConflict
		}
		if err := verifyRecoveryStart(r, input, before); err != nil {
			return record, err
		}
		record.CWD, record.Before = r.CWD, &before
	} else if r.CWD != "" || r.Binding.WorkspaceID != "" || r.Mutable {
		return record, domain.ErrUnauthorized
	}
	id := operationID(r.OperationKey)
	if err := e.root.Mkdir(id, 0700); err != nil {
		return record, err
	}
	if r.Resource == nil {
		if err := e.root.Mkdir(id+"/cwd", 0700); err != nil {
			return record, err
		}
		record.CWD = filepath.Join(e.path, id, "cwd")
	}
	schema, err := e.evidence.Read(ctx, input.Manifest.ReportSchema)
	if err != nil {
		return record, err
	}
	if input.Manifest.Delivery == "mcp-v1" {
		schema = []byte(`{"type":"object","additionalProperties":false,"required":["status","receipt_id","reason"],"properties":{"status":{"type":"string","enum":["submitted","submission_failed"]},"receipt_id":{"type":["string","null"]},"reason":{"type":["string","null"]}}}`)
	}
	if err := e.writeExclusive(id+"/schema.json", schema); err != nil {
		return record, err
	}
	record.PreparedAt = time.Now().UnixMilli()
	record.CLI = filepath.Base(e.config.Executable) + "@" + e.config.Version
	record.Stdin = input.Manifest.Prompt
	if domain.Digest(input.Prompt) != record.Stdin.Hash {
		return record, domain.ErrEvidenceUnavailable
	}
	raw, err := domain.EncodeStrict(record)
	if err != nil {
		return record, err
	}
	return record, e.writeExclusive(id+"/execution.json", raw)
}
func (e *Executor) writeExclusive(name string, raw []byte) error {
	f, err := e.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	dir, err := e.root.Open(filepath.Dir(name))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
func (e *Executor) readFile(name string) ([]byte, error) {
	const limit int64 = 1 << 20
	f, err := e.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, domain.ErrEvidenceUnavailable
	}
	return raw, nil
}
func (e *Executor) record(id domain.ExecutionIdentity) (executionRecord, error) {
	var r executionRecord
	if !validIdentity(id) {
		return r, domain.ErrInvalidRequest
	}
	raw, err := e.readFile(operationID(id.OperationKey) + "/execution.json")
	if err != nil {
		return r, err
	}
	if err := domain.DecodeStrict(raw, &r); err != nil {
		return r, err
	}
	if r.SchemaVersion != "v2" || r.OperationKey != id.OperationKey || r.AttemptID != id.AttemptID {
		return r, domain.ErrConflict
	}
	return r, nil
}

func validSourceRequest(r domain.StartRequest, m domain.ExecutionInputManifest) bool {
	s := r.Resource
	if s == nil || s.WorkspaceID != r.Binding.WorkspaceID || s.State != "present" {
		return false
	}
	if s.Kind == "worktree" {
		return m.Source == nil && s.OwnerRunID == r.RunID && s.Ownership == "exclusive" && r.CWD == s.Worktree.Path
	}
	if s.Kind != "stable_view" || s.StableView == nil || r.Mutable || s.OwnerRunID != "" || s.Ownership != "shared" || m.Source == nil {
		return false
	}
	v := s.StableView
	return m.Source.Valid() && s.OwnerProjectID == m.Source.ProjectID && v.Spec.ProjectID == m.Source.ProjectID && v.Spec.RepoID == m.Source.RepoID && v.Spec.StableRef == m.Source.Ref && v.Spec.OID == m.Source.OID && v.ObservedAt == m.Source.ObservedAt && v.Generation == r.Binding.Generation && r.CWD == v.Spec.Path
}
