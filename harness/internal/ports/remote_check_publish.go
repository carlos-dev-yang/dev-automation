package ports

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

type RemoteCheckPublisher interface {
	PublishCheck(context.Context, domain.RemoteCheckPublishRequest) (domain.RemoteCheckPublishResult, error)
}
