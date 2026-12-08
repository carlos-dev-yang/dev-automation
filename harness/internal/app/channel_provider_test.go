package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func channelConfigFixture(t *testing.T) RuntimeConfig {
	t.Helper()
	c, err := ReadRuntimeConfig(strings.NewReader(`{"schema_version":"v2","state_dir":"/private/tmp/channel-fixture","listen":"127.0.0.1:0","operator":"owner","token_env":"TEST_CHANNEL_OPERATOR","poll_millis":100,"shutdown_millis":5000,"management_concurrency":4,"provider":{"executable":"/registered/codex","version":"test","models":["small"],"efforts":["low"],"env_names":["PATH"]},"channel_provider":{"provider":"telegram","account_id":"123","token_env":"TEST_CHANNEL_TOKEN"}}`))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestChannelConfigIsOptionalAndRejectsCredentialSharing(t *testing.T) {
	c := channelConfigFixture(t)
	for _, mutate := range []func(*RuntimeConfig){
		func(c *RuntimeConfig) { c.ChannelProvider.TokenEnv = c.TokenEnv },
		func(c *RuntimeConfig) { c.Provider.EnvNames = append(c.Provider.EnvNames, c.ChannelProvider.TokenEnv) },
		func(c *RuntimeConfig) {
			c.CheckCommands = map[string]CheckCommandConfig{"test": {Executable: "/bin/test", EnvNames: []string{c.ChannelProvider.TokenEnv}}}
		},
		func(c *RuntimeConfig) {
			c.PRProvider = &PRProviderConfig{Provider: "github", TokenEnv: c.ChannelProvider.TokenEnv}
		},
		func(c *RuntimeConfig) { c.ChannelProvider.AccountID = "0123" },
		func(c *RuntimeConfig) { c.ChannelProvider.Provider = "unknown" },
		func(c *RuntimeConfig) { c.ChannelProvider.TokenEnv = "" },
	} {
		bad := channelConfigFixture(t)
		mutate(&bad)
		if err := bad.Validate(); err == nil {
			t.Fatal("unsafe channel configuration accepted")
		}
	}
	c.ChannelProvider = nil
	called := false
	p, err := openChannelProvider(context.Background(), c, func(_, _ string) (channelProvider, error) {
		called = true
		return nil, errors.New("unexpected network construction")
	})
	if err != nil || p != nil || called {
		t.Fatalf("disabled channel constructed provider: %v %v", p, err)
	}
}

type channelProviderFixture struct {
	verified, closed bool
	verifyError      error
	receive          func(context.Context, int64) ([]domain.ChannelUpdate, error)
	send             func(context.Context, domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error)
	reply            func(context.Context, domain.ChannelReply) (domain.ChannelDeliveryObservation, error)
}

func (p *channelProviderFixture) Receive(ctx context.Context, offset int64) ([]domain.ChannelUpdate, error) {
	if p.receive == nil {
		return nil, errors.New("unexpected receive during startup")
	}
	return p.receive(ctx, offset)
}

func (p *channelProviderFixture) Verify(ctx context.Context) error {
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 10*time.Second {
		return errors.New("unbounded verification")
	}
	p.verified = true
	return p.verifyError
}
func (p *channelProviderFixture) Close() error                             { p.closed = true; return nil }
func (*channelProviderFixture) CheckDelivery(domain.ChannelDelivery) error { return nil }
func (p *channelProviderFixture) Send(ctx context.Context, d domain.ChannelDelivery) (domain.ChannelDeliveryObservation, error) {
	if p.send != nil {
		return p.send(ctx, d)
	}
	return domain.ChannelDeliveryObservation{}, errors.New("unexpected send during startup")
}

func (*channelProviderFixture) CheckReply(domain.ChannelReply) error { return nil }
func (p *channelProviderFixture) SendReply(ctx context.Context, r domain.ChannelReply) (domain.ChannelDeliveryObservation, error) {
	if p.reply != nil {
		return p.reply(ctx, r)
	}
	return domain.ChannelDeliveryObservation{}, errors.New("unexpected reply")
}

func TestChannelStartupVerifiesIdentityAndClosesFailedProvider(t *testing.T) {
	c := channelConfigFixture(t)
	t.Setenv(c.ChannelProvider.TokenEnv, "123:fixture_private_token")
	t.Setenv(c.TokenEnv, "operator-distinct")
	for _, fail := range []bool{false, true} {
		p := &channelProviderFixture{}
		if fail {
			p.verifyError = errors.New("identity mismatch")
		}
		opened, err := openChannelProvider(context.Background(), c, func(account, token string) (channelProvider, error) {
			if account != "123" || token != "123:fixture_private_token" {
				t.Fatal("wrong credential source")
			}
			return p, nil
		})
		if !p.verified || p.closed != fail || (err != nil) != fail {
			t.Fatalf("identity/close boundary violated: %+v, %v", p, err)
		}
		if fail && opened != nil {
			t.Fatal("failed identity exposed provider")
		}
		if !fail {
			if opened != p {
				t.Fatal("verified provider not returned")
			}
			if err := opened.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestChannelCredentialAliasesNeverReachWorkerOrChecks(t *testing.T) {
	for _, kind := range []string{"missing", "operator", "worker", "check", "pr"} {
		t.Run(kind, func(t *testing.T) {
			c := channelConfigFixture(t)
			t.Setenv(c.ChannelProvider.TokenEnv, "123:fixture_private_token")
			t.Setenv(c.TokenEnv, "operator-distinct")
			switch kind {
			case "missing":
				t.Setenv(c.ChannelProvider.TokenEnv, "")
			case "operator":
				t.Setenv(c.TokenEnv, "123:fixture_private_token")
			case "worker":
				c.Provider.EnvNames = []string{"TEST_CHANNEL_ALIAS"}
			case "check":
				c.CheckCommands = map[string]CheckCommandConfig{"test": {Executable: "/bin/test", EnvNames: []string{"TEST_CHANNEL_ALIAS"}}}
			case "pr":
				c.PRProvider = &PRProviderConfig{Provider: "github", TokenEnv: "TEST_CHANNEL_ALIAS"}
			}
			t.Setenv("TEST_CHANNEL_ALIAS", "123:fixture_private_token")
			called := false
			p, err := openChannelProvider(context.Background(), c, func(_, _ string) (channelProvider, error) { called = true; return &channelProviderFixture{}, nil })
			if err == nil || p != nil || called {
				t.Fatal("missing/shared credential constructed channel")
			}
			if strings.Contains(err.Error(), "fixture_private_token") {
				t.Fatal("credential in error")
			}
		})
	}
}
