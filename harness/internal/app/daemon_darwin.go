package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/artifactcheck"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/candidate"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/checkrunner"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/daemonlock"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/evidencefs"
	gitadapter "github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/git"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/localexec"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/preservation"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/process"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/sqlite"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/adapters/workspace"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/channels"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/kernel"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/lifecycle"
	harnessmcp "github.com/carlos-dev-yang/dev-automation/harness/internal/mcp"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/planning"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/trust"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/workflow"
)

type daemonRuntime struct {
	notifications       *channels.NotificationDriver
	notificationsJoined <-chan struct{}
	reception           *channels.ReceptionDriver
	receptionJoined     <-chan struct{}
	integration         *kernel.LocalIntegrationDriver
	executor            *localexec.Executor
	httpJoined          <-chan struct{}
	lifetime            context.Context
	endLifetime         context.CancelFunc
	config              RuntimeConfig
	log                 *slog.Logger
	closers             []io.Closer
	store               *sqlite.Store
	checks              *kernel.CheckDriver
	execution           *kernel.ExecutionDriver
	finalization        *kernel.FinalizationDriver
	dispatcher          *kernel.Dispatcher
	handler             http.Handler
	stopEventStreams    func()
}

// A fatal close cannot drop the last reference to a still-held OS lock. The CLI
// exits after returning the error. Embedded tests may finish management and retry
// close; until then this runtime remains quarantined and cannot be reopened.
var quarantinedRuntimes sync.Map

func (r *daemonRuntime) close() error {
	if r.stopEventStreams != nil {
		r.stopEventStreams()
	}
	if r.endLifetime != nil {
		r.endLifetime()
	}
	for _, joined := range []<-chan struct{}{r.receptionJoined, r.notificationsJoined, r.httpJoined} {
		if joined == nil {
			continue
		}
		select {
		case <-joined:
		default:
			quarantinedRuntimes.Store(r, struct{}{})
			return domain.ErrConflict
		}
	}
	for len(r.closers) > 0 {
		last := len(r.closers) - 1
		if err := r.closers[last].Close(); err != nil {
			quarantinedRuntimes.Store(r, struct{}{})
			return err
		}
		r.closers = r.closers[:last]
	}
	quarantinedRuntimes.Delete(r)
	return nil
}

func openRuntime(ctx context.Context, config RuntimeConfig, logs io.Writer) (result *daemonRuntime, outErr error) {
	return openRuntimeWithChannelFactory(ctx, config, logs, newChannelProvider)
}

func openRuntimeWithChannelFactory(ctx context.Context, config RuntimeConfig, logs io.Writer, createChannel func(string, string) (channelProvider, error)) (result *daemonRuntime, outErr error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	auth, err := protocol.OperatorAuth(config.Operator, os.Getenv(config.TokenEnv))
	if err != nil {
		return nil, err
	}
	pr, err := configuredPRProvider(config)
	if err != nil {
		return nil, err
	}
	if err := prepareRuntimeDirectory(config.StateDir); err != nil {
		if pr != nil {
			err = errors.Join(err, pr.Close())
		}
		return nil, err
	}
	r := &daemonRuntime{config: config, log: slog.New(slog.NewJSONHandler(logs, nil))}
	if pr != nil {
		r.closers = append(r.closers, pr)
	}
	r.lifetime, r.endLifetime = context.WithCancel(context.Background())
	defer func() {
		if outErr != nil {
			outErr = errors.Join(outErr, r.close())
		}
	}()
	lock, err := daemonlock.Acquire(config.StateDir)
	if err != nil {
		return nil, err
	}
	r.closers = append(r.closers, lock)
	channel, err := openChannelProvider(ctx, config, createChannel)
	if err != nil {
		return nil, err
	}
	if channel != nil {
		r.closers = append(r.closers, channel)
	}
	state, err := sqlite.Open(ctx, filepath.Join(config.StateDir, "state.sqlite"))
	if err != nil {
		return nil, err
	}
	r.closers = append(r.closers, state)
	r.store = state
	evidence, err := evidencefs.Open(filepath.Join(config.StateDir, "artifacts"))
	if err != nil {
		return nil, err
	}
	r.closers = append(r.closers, evidence)
	manager, err := process.Open(filepath.Join(config.StateDir, "processes"))
	if err != nil {
		return nil, err
	}
	r.closers = append(r.closers, manager)
	if err := probeProvider(ctx, manager, config); err != nil {
		return nil, err
	}
	git, err := gitadapter.New("/usr/bin/git", process.NewCommandRunner(manager))
	if err != nil {
		return nil, err
	}
	spaces, err := workspace.Open(filepath.Join(config.StateDir, "workspaces"), git)
	if err != nil {
		return nil, err
	}
	r.closers = append(r.closers, spaces)
	archives, err := preservation.Open(filepath.Join(config.StateDir, "preservation"), git, spaces, evidence)
	if err != nil {
		return nil, err
	}
	r.closers = append(r.closers, archives)
	provider := config.Provider
	env := selectedEnvironment(provider.EnvNames)
	executor, err := localexec.Open(filepath.Join(config.StateDir, "executions"), manager, spaces, evidence, localexec.Config{UsagePath: config.usagePath(), IsolatedCommitRepo: provider.IsolatedCommitRepo, ApproveGuideSubmit: provider.ApproveGuideSubmit, ObservedConditionsV1: provider.ObservedConditionsV1, ManagedMCP: provider.ManagedMCP, Executable: provider.Executable, Version: provider.Version, Models: provider.Models, Efforts: provider.Efforts, Env: env})
	if err != nil {
		return nil, err
	}
	r.closers = append(r.closers, executor)
	r.executor = executor
	commands := map[string]checkrunner.Command{}
	commandNames := []string{domain.FrameCheckSpec().Command, domain.BlueprintCheckSpec().Command}
	for name, command := range config.CheckCommands {
		commands[name] = checkrunner.Command{Executable: command.Executable, Env: selectedEnvironment(command.EnvNames)}
		commandNames = append(commandNames, name)
	}
	checks, err := checkrunner.New(manager, spaces, evidence, commands)
	if err != nil {
		return nil, err
	}
	collector := candidate.New(evidence, spaces, git)
	compiler := planning.New(evidence, []domain.ExecutorCapability{executor.Capability()}, planning.WithCheckCommands(commandNames))
	serviceOptions := []kernel.Option{kernel.WithCheckpoints(spaces), kernel.WithChatHost(localexec.NewChat(process.NewCommandRunner(manager), provider.Executable, env, config.usagePath())), kernel.WithChatCapability(executor.Capability()), kernel.WithPlanningRetries(compiler), kernel.WithPublicationSources(git), kernel.WithReplayEnvironments(config.ReplayEnvironments), kernel.WithEvidence(evidence), kernel.WithExecutionInputs(compiler), kernel.WithDevelopmentPlanner(compiler), kernel.WithDevelopmentRecovery(compiler, collector), kernel.WithOperators([]string{config.Operator}), kernel.WithTrustValidator(trust.New(evidence)), kernel.WithProjectInspector(workspace.NewProjectInspector(git)), kernel.WithSyncRemoteInspector(git)}
	if pr != nil {
		serviceOptions = append(serviceOptions, kernel.WithPRMerger(pr), kernel.WithPRManagement(pr), kernel.WithAcceptancePublisher(pr, git), kernel.WithCheckCoverageReader(pr), kernel.WithProtectionReader(pr), kernel.WithServerCheckTargetReader(pr), kernel.WithRemoteMergeConfirmation(pr, git))
	}
	routerOptions := []planning.RouterOption{planning.WithQuickWorkflows(), planning.WithDevelopmentWorkflows(), planning.WithSyncedGoal(), planning.WithProtectedPaths(config.ProtectedPaths)}
	if pr != nil {
		routerOptions = append(routerOptions, planning.WithRemoteGoals())
	}
	router, err := planning.NewRouter(compiler, config.defaultGrade(), routerOptions...)
	if err != nil {
		return nil, err
	}
	serviceOptions = append(serviceOptions, kernel.WithRevisionPlanner(router))
	service := kernel.New(state, serviceOptions...)
	executor.BindFrames(service.RecordFrame)
	r.integration = kernel.NewLocalIntegrationDriver(service, git)
	r.execution = kernel.NewExecutionDriver(service, executor)
	r.finalization = kernel.NewFinalizationDriver(service, runtimeCleaners{execution: executor, checks: checks}, kernel.WithResultPreservation(archives, spaces), kernel.WithBranchRemoval(spaces))
	r.checks = kernel.NewCheckDriver(service, checks, kernel.WithArtifactChecks(artifactcheck.New(evidence)))
	driver := kernel.NewRunDriver(service, kernel.RunDrivers{PRMerge: kernel.NewPRMergeDriver(service), Acceptance: kernel.NewAcceptanceDriver(service), PRCreation: kernel.NewPRCreationDriver(service), Development: true, Sync: kernel.NewSyncDriver(service, git), Integration: r.integration, Verification: kernel.NewVerificationDriver(service, r.checks, collector), Planning: kernel.NewPlanningDriver(service, router, spaces), Execution: r.execution, Candidate: kernel.NewCandidateDriver(service, collector), Finalization: r.finalization, Workspace: kernel.NewWorkspaceDriver(service, spaces), StableView: kernel.NewStableViewDriver(service, spaces)})
	r.dispatcher, err = kernel.NewDispatcher(state, kernel.DispatchConfig{PollInterval: time.Duration(config.PollMillis) * time.Millisecond, Concurrency: config.ManagementConcurrency, PageSize: 100, OnError: r.report}, driver.Advance)
	if err != nil {
		return nil, err
	}
	if err := r.configureReception(service, channel); err != nil {
		return nil, err
	}
	if err := r.configureHandlers(service, evidence, channel, auth, logs); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *daemonRuntime) configureHandlers(service *kernel.Service, evidence *evidencefs.Store, channel channelProvider, auth protocol.Authenticate, logs io.Writer) error {
	auth, err := protocol.WorkerAuth(auth, service.AuthenticateWorkerToken)
	if err != nil {
		return err
	}
	apiOptions := []api.ManagedOption{api.WithManagedInputs(evidence), api.WithAdministration(evidence, filepath.Join(r.config.StateDir, "workspaces")), api.WithAdvisoryWait()}
	if channel != nil {
		delivery, err := channels.NewDeliveryDriver(service, channel)
		if err != nil {
			return err
		}
		apiOptions = append(apiOptions, api.WithChannelDeliveryDispatcher(delivery))
		replies, err := channels.NewReplyDriver(service, channel)
		if err != nil {
			return err
		}
		apiOptions = append(apiOptions, api.WithChannelReplyDispatcher(replies))
		if r.config.ChannelProvider.NotifyEnabled {
			r.notifications, err = channels.NewNotificationDriver(service, delivery, r.config.Operator, r.config.ChannelProvider.AccountID, channels.WithReplyNotifications(service, replies))
			if err != nil {
				return err
			}
		}
	}
	common := api.NewManaged(service, r.dispatcher.Wake, apiOptions...)
	jsonHandler, err := protocol.NewHandler(common, auth)
	if err != nil {
		return err
	}
	r.stopEventStreams = jsonHandler.CloseEventStreams
	mcpHandler, err := harnessmcp.NewHTTP(common, auth, logs)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpHandler)
	mux.Handle("/", jsonHandler)
	r.handler = mux
	return nil
}
func (r *daemonRuntime) report(id domain.RunID, err error) {
	// Errors may originate in providers; do not log their raw strings or credentials.
	r.log.Warn("run remains pending", "run_id", id, "code", api.ErrorResponse("", err).Error.Code)
}
func prepareRuntimeDirectory(path string) error {
	// Check every existing ancestor before creating anything, including symlink targets.
	ancestor := path
	for {
		if _, err := os.Lstat(ancestor); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return domain.ErrInvalidRequest
		}
		ancestor = parent
	}
	resolved, err := filepath.EvalSymlinks(ancestor)
	if err != nil {
		return err
	}
	for p := resolved; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
			return domain.ErrInvalidRequest
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return domain.ErrInvalidRequest
	}
	return nil
}
func probeProvider(ctx context.Context, manager *process.Manager, config RuntimeConfig) error {
	for index, args := range [][]string{{"--version"}, {"exec", "--help"}} {
		key := fmt.Sprintf("probe:%d:%d", time.Now().UnixNano(), index)
		output, err := manager.Run(ctx, process.Spec{OperationKey: key, Executable: config.Provider.Executable, Args: args, CWD: config.StateDir, Env: []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}, Timeout: 5 * time.Second, MaxOutputBytes: 64 << 10})
		if err != nil {
			return err
		}
		handle, err := manager.Lookup(ctx, key)
		if err != nil {
			return err
		}
		if err := manager.RemoveOperation(ctx, key, handle); err != nil {
			return err
		}
		if !output.ExitKnown || output.ExitCode != 0 || output.Truncated || output.TimedOut {
			return domain.ErrUnsupported
		}
		text := string(output.Stdout)
		if index == 0 {
			if strings.TrimSpace(text) != "codex-cli "+config.Provider.Version {
				return domain.ErrUnsupported
			}
			continue
		}
		for _, flag := range []string{"--ephemeral", "--ignore-user-config", "--json", "--color", "--model", "--config", "--sandbox", "--output-schema", "--output-last-message", "--cd", "--skip-git-repo-check"} {
			if !strings.Contains(text, flag) {
				return domain.ErrUnsupported
			}
		}
	}
	return nil
}
func (r *daemonRuntime) scan(ctx context.Context, visit func(context.Context, domain.RunID) error) error {
	var cursor domain.RunID
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		ids, err := r.store.DispatchRuns(ctx, cursor, 100)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := visit(ctx, id); err != nil {
				r.report(id, err)
			}
			cursor = id
		}
	}
}
func (r *daemonRuntime) drainRun(ctx context.Context, id domain.RunID) error {
	executionErr := r.execution.DrainRun(ctx, id)
	checkErr := r.checks.DrainRun(ctx, id)
	return errors.Join(executionErr, checkErr)
}
func (r *daemonRuntime) recover(ctx context.Context, id domain.RunID) error {
	if err := r.drainRun(ctx, id); err != nil {
		return err
	}
	run, err := r.store.ReadRun(ctx, id)
	if err != nil {
		return err
	}
	if run.Status.Terminal() {
		if err := r.integration.Advance(ctx, id, true); err != nil {
			return err
		}
		return r.finalization.Recover(ctx, id)
	}
	return nil
}
func (r *daemonRuntime) serve(ctx context.Context, ready func(string)) (outErr error) {
	defer func() { outErr = errors.Join(outErr, r.close()) }()
	recovery, cancelRecovery := context.WithTimeout(lifecycle.Bind(ctx, r.lifetime), time.Duration(r.config.ShutdownMillis)*time.Millisecond)
	err := r.scan(recovery, r.recover)
	cancelRecovery()
	if err != nil {
		return err
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", r.config.Listen)
	if err != nil {
		return err
	}
	if r.config.Provider.ManagedMCP {
		if err := r.executor.BindMCP("http://" + listener.Addr().String() + "/mcp"); err != nil {
			return errors.Join(err, listener.Close())
		}
	}
	activity := newHTTPLifetime(r.handler)
	server := &http.Server{BaseContext: func(net.Listener) context.Context { return lifecycle.Bind(r.lifetime, r.lifetime) }, Handler: activity, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	served := make(chan error, 1)
	dispatched := make(chan error, 1)
	work, cancel := context.WithCancel(lifecycle.Bind(ctx, r.lifetime))
	defer cancel()
	go func() { served <- server.Serve(listener) }()
	go func() { dispatched <- r.dispatcher.Run(work) }()
	r.startReception(work)
	r.startNotifications(work)
	if ready != nil {
		ready(listener.Addr().String())
	}
	r.log.Info("daemon ready", "address", listener.Addr().String(), "registered_workflows", workflow.RegisteredIDs(), "automatic_planning", true)
	var serveErr, dispatchErr error
	var serverDone, dispatchDone bool
	select {
	case <-ctx.Done():
	case serveErr = <-served:
		serverDone = true
	case dispatchErr = <-dispatched:
		dispatchDone = true
	}
	drain, cancelDrain := context.WithTimeout(lifecycle.Bind(context.WithoutCancel(ctx), r.lifetime), time.Duration(r.config.ShutdownMillis)*time.Millisecond)
	defer cancelDrain()
	r.httpJoined = activity.drain()
	if r.stopEventStreams != nil {
		r.stopEventStreams()
	}
	stopDeadline := context.AfterFunc(drain, r.endLifetime)
	defer stopDeadline()
	cancel()
	// No driver can issue another claim after this join. Stop/collect keep their own finite recording contexts.
	if !dispatchDone {
		dispatchErr = <-dispatched
	}
	drainErr := r.scan(drain, r.drainRun)
	shutdownErr := server.Shutdown(drain)
	if shutdownErr != nil {
		shutdownErr = errors.Join(shutdownErr, server.Close())
	}
	// Preserve the existing Run/HTTP drain budget before waiting on an optional
	// receiver. close still refuses to release ownership until both have joined.
	receptionErr := r.joinReception(drain)
	notificationsErr := r.joinNotifications(drain)
	cancelDrain()
	if !serverDone {
		serveErr = <-served
	}
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	if errors.Is(dispatchErr, context.Canceled) {
		dispatchErr = nil
	}
	return errors.Join(serveErr, dispatchErr, drainErr, shutdownErr, receptionErr, notificationsErr)
}
