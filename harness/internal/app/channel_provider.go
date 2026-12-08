package app

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/telegram"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/ports"
)

type ChannelProviderConfig struct {
	NotifyEnabled  bool   `json:"notify_enabled,omitempty"`
	ReceiveEnabled bool   `json:"receive_enabled,omitempty"`
	Provider       string `json:"provider"`
	AccountID      string `json:"account_id"`
	TokenEnv       string `json:"token_env"`
}

func (c RuntimeConfig) validateChannelProvider() error {
	p := c.ChannelProvider
	if p == nil {
		return nil
	}
	if p.Provider != "telegram" {
		return domain.ErrUnsupported
	}
	id, err := strconv.ParseInt(p.AccountID, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != p.AccountID || !environmentName.MatchString(p.TokenEnv) || slices.Contains(c.channelExcludedEnvNames(), p.TokenEnv) {
		return domain.ErrInvalidRequest
	}
	return nil
}

func (c RuntimeConfig) channelExcludedEnvNames() []string {
	names := []string{c.TokenEnv}
	names = append(names, c.Provider.EnvNames...)
	if c.PRProvider != nil {
		names = append(names, c.PRProvider.TokenEnv)
	}
	for _, command := range c.CheckCommands {
		names = append(names, command.EnvNames...)
	}
	return names
}

type channelProvider interface {
	ports.ChannelSender
	ports.ChannelReplySender
	ports.ChannelReceiver
	io.Closer
	Verify(context.Context) error
}

func newChannelProvider(account, token string) (channelProvider, error) {
	return telegram.New(account, token)
}

func openChannelProvider(ctx context.Context, config RuntimeConfig, create func(string, string) (channelProvider, error)) (channelProvider, error) {
	if err := config.validateChannelProvider(); err != nil {
		return nil, err
	}
	if config.ChannelProvider == nil {
		return nil, nil
	}
	token := os.Getenv(config.ChannelProvider.TokenEnv)
	if token == "" {
		return nil, domain.ErrUnauthorized
	}
	for _, name := range config.channelExcludedEnvNames() {
		if os.Getenv(name) == token {
			return nil, domain.ErrInvalidRequest
		}
	}
	provider, err := create(config.ChannelProvider.AccountID, token)
	if err != nil {
		return nil, err
	}
	verify, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := provider.Verify(verify); err != nil {
		return nil, errors.Join(err, provider.Close())
	}
	return provider, nil
}
