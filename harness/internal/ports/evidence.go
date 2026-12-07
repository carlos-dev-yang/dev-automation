package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"io"
)

type EvidenceStore interface {
	Stage(context.Context, io.Reader, int64) (domain.StagedArtifact, error)
	Finalize(context.Context, domain.StagedArtifact) (domain.ArtifactRef, error)
	Read(context.Context, domain.ArtifactRef) ([]byte, error)
	Verify(context.Context, domain.ArtifactRef) error
}
