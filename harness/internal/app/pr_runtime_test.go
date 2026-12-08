//go:build darwin

package app

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestPRCredentialsStayOutOfWorkerAndCheckEnvironments(t *testing.T) {
	config := daemonFixture(t)
	config.PRProvider = &PRProviderConfig{Provider: "github", TokenEnv: "HARNESS_GH_FIXTURE_SECRET"}
	if err := config.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"worker", "check", "operator", "provider"} {
		t.Run(mode, func(t *testing.T) {
			bad := config
			p := *config.PRProvider
			bad.PRProvider = &p
			switch mode {
			case "worker":
				bad.Provider.EnvNames = []string{p.TokenEnv}
			case "check":
				bad.CheckCommands = map[string]CheckCommandConfig{"probe": {Executable: "/bin/test", EnvNames: []string{p.TokenEnv}}}
			case "operator":
				p.TokenEnv = config.TokenEnv
			case "provider":
				p.Provider = "unknown"
			}
			if err := bad.Validate(); err == nil {
				t.Fatal("invalid credential boundary accepted")
			}
		})
	}
	t.Setenv(config.PRProvider.TokenEnv, "")
	if _, err := openRuntime(t.Context(), config, io.Discard); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("missing configured credential fell back", err)
	}
	if _, err := os.Stat(config.StateDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing credential started runtime", err)
	}
	t.Setenv(config.PRProvider.TokenEnv, "fixture-provider-secret")
	script, err := os.ReadFile(config.Provider.Executable)
	if err != nil {
		t.Fatal(err)
	}
	script = []byte(strings.Replace(string(script), "#!/bin/sh\n", "#!/bin/sh\nif [ -n \"$HARNESS_GH_FIXTURE_SECRET\" ]; then exit 81; fi\n", 1))
	if err := os.WriteFile(config.Provider.Executable, script, 0700); err != nil {
		t.Fatal(err)
	}
	runtime, err := openRuntime(t.Context(), config, io.Discard)
	if err != nil {
		t.Fatal("actual provider probe received management secret or setup failed", err)
	}
	if err := runtime.close(); err != nil {
		t.Fatal(err)
	}
}
