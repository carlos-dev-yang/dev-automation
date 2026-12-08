package app

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/github"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"os"
)

func configuredPRProvider(config RuntimeConfig) (*github.Client, error) {
	if config.PRProvider == nil {
		return nil, nil
	}
	var token string
	if name := config.PRProvider.TokenEnv; name != "" {
		token = os.Getenv(name)
		if token == "" {
			return nil, domain.ErrUnauthorized
		}
		if token == os.Getenv(config.TokenEnv) {
			return nil, domain.ErrInvalidRequest
		}
	}
	return github.New(token)
}
