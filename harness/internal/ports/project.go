package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type ProjectInspector interface {
	InspectProject(context.Context, domain.ProjectRegistration) (domain.Project, error)
}
