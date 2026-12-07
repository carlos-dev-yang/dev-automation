package trust

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

type Validator struct{ evidence ports.EvidenceStore }

func New(evidence ports.EvidenceStore) *Validator { return &Validator{evidence: evidence} }
func (v *Validator) Validate(ctx context.Context, kind, scope string, ref domain.ArtifactRef) error {
	if kind == "skills" {
		_, err := skillset.LoadSnapshot(ctx, v.evidence, ref)
		return err
	}
	if kind != "settings" {
		return domain.ErrUnsupported
	}
	raw, err := v.evidence.Read(ctx, ref)
	if err != nil {
		return err
	}
	var settings domain.SettingsSnapshot
	if err := domain.DecodeStrict(raw, &settings); err != nil {
		return err
	}
	if settings.Scope != scope {
		return domain.ErrInvalidRequest
	}
	return settings.Validate()
}
