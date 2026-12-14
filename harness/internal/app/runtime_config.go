package app

import (
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"io"
	"net"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type ProviderConfig struct {
	IsolatedCommitRepo   string   `json:"isolated_commit_repo,omitempty"`
	ApproveGuideSubmit   bool     `json:"approve_guide_submit,omitempty"`
	ObservedConditionsV1 bool     `json:"observed_conditions_v1,omitempty"`
	ManagedMCP           bool     `json:"managed_mcp,omitempty"`
	Executable           string   `json:"executable"`
	Version              string   `json:"version"`
	Models               []string `json:"models"`
	Efforts              []string `json:"efforts"`
	EnvNames             []string `json:"env_names"`
}
type CheckCommandConfig struct {
	Executable string   `json:"executable"`
	EnvNames   []string `json:"env_names,omitempty"`
}
type PRProviderConfig struct {
	Provider string `json:"provider"`
	TokenEnv string `json:"token_env,omitempty"`
}
type RuntimeConfig struct {
	Debug                 bool                          `json:"debug,omitempty"`
	RecordUsageRaw        bool                          `json:"record_usage_raw,omitempty"`
	UsageFolder           string                        `json:"usage_folder,omitempty"`
	ReplayEnvironments    []domain.ReplayEnvironment    `json:"replay_environments,omitempty"`
	ChannelProvider       *ChannelProviderConfig        `json:"channel_provider,omitempty"`
	PRProvider            *PRProviderConfig             `json:"pr_provider,omitempty"`
	CheckCommands         map[string]CheckCommandConfig `json:"check_commands,omitempty"`
	ProtectedPaths        map[string][]string           `json:"protected_paths,omitempty"`
	DefaultGrade          string                        `json:"default_grade,omitempty"`
	SchemaVersion         string                        `json:"schema_version"`
	StateDir              string                        `json:"state_dir"`
	Listen                string                        `json:"listen"`
	Operator              string                        `json:"operator"`
	TokenEnv              string                        `json:"token_env"`
	PollMillis            int64                         `json:"poll_millis"`
	ShutdownMillis        int64                         `json:"shutdown_millis"`
	ManagementConcurrency int                           `json:"management_concurrency"`
	Provider              ProviderConfig                `json:"provider"`
}

var environmentName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func ReadRuntimeConfig(input io.Reader) (RuntimeConfig, error) {
	var config RuntimeConfig
	raw, err := io.ReadAll(io.LimitReader(input, (1<<20)+1))
	if err != nil {
		return config, err
	}
	if err := domain.DecodeStrict(raw, &config); err != nil {
		return config, err
	}
	return config, config.Validate()
}
func (c RuntimeConfig) usagePath() string {
	if !c.Debug || !c.RecordUsageRaw {
		return ""
	}
	folder := c.UsageFolder
	if folder == "" {
		folder = "usage"
	}
	return filepath.Join(c.StateDir, "debug-"+folder)
}

var usageFolderName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func (c RuntimeConfig) validUsageConfig() bool {
	return (!c.RecordUsageRaw || c.Debug) && (c.UsageFolder == "" || usageFolderName.MatchString(c.UsageFolder))
}

func (c RuntimeConfig) Validate() error {
	if !c.validUsageConfig() {
		return domain.ErrInvalidRequest
	}
	if err := c.validateReplayEnvironments(); err != nil {
		return err
	}

	if c.DefaultGrade != "" && !slices.Contains([]string{"lean", "standard", "deep"}, c.DefaultGrade) {
		return domain.ErrInvalidRequest
	}
	if c.SchemaVersion != "v2" || !filepath.IsAbs(c.StateDir) || filepath.Clean(c.StateDir) != c.StateDir || c.StateDir == string(filepath.Separator) || c.Operator == "" || strings.ContainsAny(c.Operator, "\x00\r\n") || !environmentName.MatchString(c.TokenEnv) || c.PollMillis < 1 || c.PollMillis > 60000 || c.ShutdownMillis < 100 || c.ShutdownMillis > 120000 || c.ManagementConcurrency < 1 || c.ManagementConcurrency > 32 {
		return domain.ErrInvalidRequest
	}
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return domain.ErrInvalidRequest
	}
	ip := net.ParseIP(host)
	number, err := strconv.Atoi(port)
	if ip == nil || !ip.IsLoopback() || err != nil || number < 0 || number > 65535 {
		return domain.ErrInvalidRequest
	}
	if err := c.validateCommandsAndPaths(); err != nil {
		return err
	}
	if err := c.validatePRProvider(); err != nil {
		return err
	}
	if err := c.validateChannelProvider(); err != nil {
		return err
	}
	return c.Provider.validate(c.TokenEnv)
}
func (c RuntimeConfig) validateCommandsAndPaths() error {
	for name, command := range c.CheckCommands {
		if name == "" || strings.ContainsAny(name, "\x00\r\n") || !filepath.IsAbs(command.Executable) || filepath.Clean(command.Executable) != command.Executable {
			return domain.ErrInvalidRequest
		}
		if err := validateEnvNames(command.EnvNames, c.TokenEnv); err != nil {
			return err
		}
	}
	for project, paths := range c.ProtectedPaths {
		if project == "" {
			return domain.ErrInvalidRequest
		}
		for _, path := range paths {
			if !domain.ValidSourcePath(strings.TrimSuffix(path, "/")) {
				return domain.ErrInvalidRequest
			}
		}
	}
	return nil
}
func (p ProviderConfig) validate(operatorTokenEnv string) error {
	if p.ApproveGuideSubmit && !p.ManagedMCP {
		return domain.ErrInvalidRequest
	}
	if repo := p.IsolatedCommitRepo; repo != "" && (!filepath.IsAbs(repo) || filepath.Clean(repo) != repo || repo == "/") {
		return domain.ErrInvalidRequest
	}
	if !filepath.IsAbs(p.Executable) || filepath.Clean(p.Executable) != p.Executable || p.Version == "" || !uniqueNames(p.Models) || !uniqueNames(p.Efforts) {
		return domain.ErrInvalidRequest
	}
	return validateEnvNames(p.EnvNames, operatorTokenEnv)
}
func validateEnvNames(names []string, operatorTokenEnv string) error {
	seen := map[string]bool{}
	for _, name := range names {
		if !environmentName.MatchString(name) || seen[name] || name == operatorTokenEnv || strings.HasPrefix(name, "RD_") {
			return domain.ErrInvalidRequest
		}
		seen[name] = true
	}
	return nil
}
func uniqueNames(values []string) bool {
	if len(values) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range values {
		if v == "" || strings.ContainsAny(v, "\x00\r\n") || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}

func (c RuntimeConfig) defaultGrade() string {
	if c.DefaultGrade == "" {
		return "standard"
	}
	return c.DefaultGrade
}

func (c RuntimeConfig) validatePRProvider() error {
	if c.PRProvider == nil {
		return nil
	}
	p := c.PRProvider
	if p.Provider != "github" {
		return domain.ErrUnsupported
	}
	if p.TokenEnv == "" {
		return nil
	}
	if !environmentName.MatchString(p.TokenEnv) || p.TokenEnv == c.TokenEnv || slices.Contains(c.Provider.EnvNames, p.TokenEnv) {
		return domain.ErrInvalidRequest
	}
	for _, command := range c.CheckCommands {
		if slices.Contains(command.EnvNames, p.TokenEnv) {
			return domain.ErrInvalidRequest
		}
	}
	return nil
}

func (c RuntimeConfig) validateReplayEnvironments() error {
	seenReplay := map[string]bool{}
	for _, e := range c.ReplayEnvironments {
		if e.ID == "" || len(e.ID) > 256 || !domain.ValidProjectID(e.ProjectID) || e.Adapter != "local" || e.AdapterVersion != c.Provider.Version || e.ExternalMode != "none" || seenReplay[e.ID] {
			return domain.ErrInvalidRequest
		}
		seenReplay[e.ID] = true
	}

	return nil
}
