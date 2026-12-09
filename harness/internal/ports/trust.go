package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type TrustSnapshotValidator interface {
	Validate(context.Context, string, string, domain.ArtifactRef) error
}

type PublicationSourceReader interface {
	ReadPublicationFiles(context.Context, domain.Project, string, string) ([]domain.PublicationFile, error)
}
