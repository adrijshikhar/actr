package engine

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/action"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/driver"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/adrijshikhar/actr/internal/power"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/adrijshikhar/actr/internal/telemetry"
	"github.com/adrijshikhar/actr/internal/vault"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Coordinator orchestrates job execution across runner drivers,
// managing step lifecycles, environment variables, command files,
// and background lease renewals with the Run Service.
type Coordinator struct {
	hostDriver        driver.Driver
	dockerDriver      driver.Driver
	limits            *config.LimitsConfig
	runClient         *protocol.RunServiceClient
	workDir           string
	runnerName        string
	renewInterval     time.Duration
	stdout            io.Writer
	stderr            io.Writer
	stepLoggerEnabled bool
	colorEnabled      bool
	monServer         *monitor.Server
	sampler           *monitor.TelemetrySampler
	repoURL           string
	defaultRepo       string
	repoAlias         string
	cacheCfg          func() (config.ResolvedCacheConfig, error)
	tracer            *telemetry.Manager
	ownsDefaultTracer bool
	actionResolver    action.Resolver
	nodeDetector      action.NodeDetector
	vault             vault.Provider
	powerMgr          *power.Manager
	mu                sync.RWMutex
}

// PostStepHook represents a queued teardown hook for an action step.
type PostStepHook struct {
	StepID       string
	StepName     string
	ActionDir    string
	PostScript   string
	PostIf       string
	StepFailed   bool
	ContainerJob bool
	Env          map[string]string
	State        map[string]string
	Inputs       map[string]string
	Context      map[string]any
}

// NewCoordinator creates a new Coordinator with the provided driver, RunServiceClient, and base working directory.
func NewCoordinator(d driver.Driver, runClient *protocol.RunServiceClient, workDir string) *Coordinator {
	if workDir == "" {
		workDir = "_work"
	}
	tracer, _ := telemetry.NewManager(context.Background(), "actr")
	return &Coordinator{
		hostDriver:        d,
		runClient:         runClient,
		workDir:           workDir,
		runnerName:        "actr",
		renewInterval:     50 * time.Second,
		stdout:            os.Stdout,
		stderr:            os.Stderr,
		stepLoggerEnabled: true,
		colorEnabled:      os.Getenv("NO_COLOR") == "",
		tracer:            tracer,
		ownsDefaultTracer: tracer != nil,
	}
}

// WithRepoAlias configures the repository alias (e.g. from runner config) for this Coordinator.
func (c *Coordinator) WithRepoAlias(alias string) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.repoAlias = alias
	return c
}

// WithCacheConfig sets where the host-driver cache isolation settings are read at each job start.
func (c *Coordinator) WithCacheConfig(load func() (config.ResolvedCacheConfig, error)) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cacheCfg = load
	return c
}

// WithTracer overrides the OpenTelemetry tracer manager on the Coordinator.
func (c *Coordinator) WithTracer(tm *telemetry.Manager) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ownsDefaultTracer && c.tracer != nil && c.tracer != tm {
		_ = c.tracer.Shutdown(context.Background())
		c.ownsDefaultTracer = false
	}
	c.tracer = tm
	return c
}

// Shutdown flushes and terminates the coordinator's telemetry tracer exporter.
func (c *Coordinator) Shutdown(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tracer != nil {
		return c.tracer.Shutdown(ctx)
	}
	return nil
}

// WithDockerDriver configures the driver used for container-based jobs.
func (c *Coordinator) WithDockerDriver(d driver.Driver) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dockerDriver = d
	return c
}

// WithVault configures the secret vault provider used for resolving secret environment variables.
func (c *Coordinator) WithVault(v vault.Provider) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.vault = v
	return c
}

// WithPowerManager configures the sleep assertion manager used to keep the host awake during job execution.
func (c *Coordinator) WithPowerManager(pm *power.Manager) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.powerMgr = pm
	return c
}

func (c *Coordinator) getVault() vault.Provider {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.vault
}

// WithActionResolver sets a custom action resolver on the Coordinator.
func (c *Coordinator) WithActionResolver(resolver action.Resolver) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.actionResolver = resolver
	return c
}

// WithNodeDetector sets a custom node runtime detector on the Coordinator.
func (c *Coordinator) WithNodeDetector(detector action.NodeDetector) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nodeDetector = detector
	return c
}

func (c *Coordinator) getActionResolver() action.Resolver {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.actionResolver != nil {
		return c.actionResolver
	}
	return action.NewActionResolver(c.workDir, nil)
}

func (c *Coordinator) getNodeDetector() action.NodeDetector {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.nodeDetector != nil {
		return c.nodeDetector
	}
	return action.NewHostNodeDetector("")
}

// WithLimits configures resource governance limits applied to jobs.
func (c *Coordinator) WithLimits(limits *config.LimitsConfig) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limits = limits
	return c
}

// resolveDriver dynamically determines whether to use the host driver or docker driver for the given job.
func (c *Coordinator) resolveDriver(job *protocol.JobSpecification) (driver.Driver, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if job != nil && job.Container != nil {
		if c.dockerDriver == nil {
			return nil, fmt.Errorf("job requires container image %q but Docker driver is not enabled/available", job.Container.Image)
		}
		return c.dockerDriver, nil
	}
	if c.hostDriver == nil {
		return nil, errors.New("nil driver")
	}
	return c.hostDriver, nil
}

// WithRepositoryURL configures the runner's GitHub URL (e.g. from runner config).
func (c *Coordinator) WithRepositoryURL(repoURL string) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.repoURL = repoURL
	c.defaultRepo = extractRepoFromURL(repoURL)
	return c
}

func extractRepoFromURL(rawURL string) string {
	cleaned := strings.TrimSpace(rawURL)
	cleaned = strings.TrimSuffix(cleaned, ".git")
	cleaned = strings.TrimSuffix(cleaned, "/")
	if idx := strings.Index(cleaned, "github.com/"); idx != -1 {
		return cleaned[idx+len("github.com/"):]
	}
	parts := strings.Split(cleaned, "/")
	if len(parts) >= 2 {
		return parts[len(parts)-2] + "/" + parts[len(parts)-1]
	}
	return ""
}

// WithRunnerName overrides the default runner name reported in RUNNER_NAME.
func (c *Coordinator) WithRunnerName(name string) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.runnerName = name
	return c
}

// WithRenewInterval configures the frequency of background job lease renewals.
func (c *Coordinator) WithRenewInterval(interval time.Duration) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.renewInterval = interval
	return c
}

// WithOutput configures custom writers for step standard output and error streams.
func (c *Coordinator) WithOutput(stdout, stderr io.Writer) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stdout = stdout
	c.stderr = stderr
	return c
}

// WithStepLogger configures whether step output is formatted and prefixed.
func (c *Coordinator) WithStepLogger(enabled bool) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stepLoggerEnabled = enabled
	return c
}

// WithColor configures whether ANSI color codes are used in step formatting.
func (c *Coordinator) WithColor(enabled bool) *Coordinator {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.colorEnabled = enabled
	return c
}

// SetMonitorServer configures the IPC monitor server and initializes the telemetry sampler.
func (c *Coordinator) SetMonitorServer(srv *monitor.Server) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.monServer = srv
	if srv != nil {
		c.sampler = monitor.NewTelemetrySampler()
	} else {
		c.sampler = nil
	}
}

// Sampler returns the active TelemetrySampler if monitor server is set.
func (c *Coordinator) Sampler() *monitor.TelemetrySampler {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sampler
}

// NotifyStepStart publishes an EventStepStart to the monitor server if configured.
func (c *Coordinator) NotifyStepStart(jobID, stepID, stepName string) {
	c.mu.RLock()
	srv := c.monServer
	repoAlias := c.repoAlias
	c.mu.RUnlock()

	if srv != nil {
		srv.Publish(monitor.Event{
			Type:      monitor.EventStepStart,
			JobID:     jobID,
			RepoAlias: repoAlias,
			StepID:    stepID,
			Step: &monitor.StepInfo{
				ID:        stepID,
				Name:      stepName,
				Status:    monitor.StatusRunning,
				StartedAt: time.Now(),
			},
		})
	}
}

// NotifyStepLog appends a log line to the monitor server for the given step.
func (c *Coordinator) NotifyStepLog(stepID, line string) {
	c.NotifyJobStepLog("", stepID, line)
}

// NotifyJobStepLog appends a log line to the monitor server for the given job and step.
func (c *Coordinator) NotifyJobStepLog(jobID, stepID, line string) {
	c.mu.RLock()
	srv := c.monServer
	c.mu.RUnlock()

	if srv != nil {
		srv.AppendJobStepLog(jobID, stepID, line)
	}
}

// NotifyStepFinish publishes an EventStepFinish to the monitor server if configured.
func (c *Coordinator) NotifyStepFinish(jobID, stepID, stepName string, status monitor.StepStatus, exitCode ...int) {
	c.mu.RLock()
	srv := c.monServer
	repoAlias := c.repoAlias
	c.mu.RUnlock()

	code := 0
	if len(exitCode) > 0 {
		code = exitCode[0]
	} else if status == monitor.StatusFailed {
		code = 1
	}

	if srv != nil {
		srv.Publish(monitor.Event{
			Type:      monitor.EventStepFinish,
			JobID:     jobID,
			RepoAlias: repoAlias,
			StepID:    stepID,
			Step: &monitor.StepInfo{
				ID:       stepID,
				Name:     stepName,
				Status:   status,
				ExitCode: code,
				EndedAt:  time.Now(),
			},
		})
	}
}

func newFailedCompleteJobRequest(job *protocol.JobSpecification) *protocol.CompleteJobRequest {
	jobID := ""
	planID := ""
	if job != nil {
		jobID = job.JobID
		if jobID == "" {
			jobID = job.ID
		}
		planID = job.PlanID
	}
	if jobID == "" {
		jobID = "job"
	}
	return &protocol.CompleteJobRequest{
		PlanID:      planID,
		JobID:       jobID,
		Conclusion:  "failure",
		Outputs:     make(map[string]string),
		StepResults: make([]protocol.StepResult, 0),
	}
}

type jobExecutionConfig struct {
	limits            *config.LimitsConfig
	tracer            *telemetry.Manager
	repoAlias         string
	repoURL           string
	defaultRepo       string
	monSrv            *monitor.Server
	stdout            io.Writer
	stepLoggerEnabled bool
	colorEnabled      bool
	runnerName        string
	renewInterval     time.Duration
	powerMgr          *power.Manager
}

type jobMetadata struct {
	jobID          string
	jobDisplayName string
	workflowName   string
	repo           string
	owner          string
	driverName     string
}

type preparedJobWorkspace struct {
	baseWorkDir     string
	jobWorkspace    string
	runnerTemp      string
	runnerToolCache string
	cumulativeEnv   map[string]string
	parsedContext   map[string]any
	workflowName    string
}

type jobRunState struct {
	job          *protocol.JobSpecification
	driver       driver.Driver
	jobID        string
	ws           *preparedJobWorkspace
	jobMasker    *SecretMasker
	stepLogger   *StepLogger
	jobSampler   *monitor.TelemetrySampler
	outputs      map[string]string
	stepResults  []protocol.StepResult
	postHooks    []PostStepHook
	jobFailed    bool
	jobCancelled bool
	conclusion   string
}

func (c *Coordinator) snapshotExecutionConfig() jobExecutionConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return jobExecutionConfig{
		limits:            c.limits,
		tracer:            c.tracer,
		repoAlias:         c.repoAlias,
		repoURL:           c.repoURL,
		defaultRepo:       c.defaultRepo,
		monSrv:            c.monServer,
		stdout:            c.stdout,
		stepLoggerEnabled: c.stepLoggerEnabled,
		colorEnabled:      c.colorEnabled,
		runnerName:        c.runnerName,
		renewInterval:     c.renewInterval,
		powerMgr:          c.powerMgr,
	}
}

func (c *Coordinator) resolveJobDriver(job *protocol.JobSpecification) (driver.Driver, error) {
	d, err := c.resolveDriver(job)
	if err != nil {
		return nil, err
	}
	if cloneable, ok := d.(driver.Cloneable); ok {
		d = cloneable.Clone()
	}
	return d, nil
}

func extractJobMetadata(job *protocol.JobSpecification, defaultRepo, repoAlias string) jobMetadata {
	jobID := job.JobID
	if jobID == "" {
		jobID = job.ID
	}
	if jobID == "" {
		jobID = "job"
	}
	jobDisplayName := job.JobName
	if jobDisplayName == "" {
		jobDisplayName = jobID
	}

	var workflowName, repo, owner string
	if job.Variables != nil {
		workflowName = job.Variables["GITHUB_WORKFLOW"]
		repo = job.Variables["GITHUB_REPOSITORY"]
		owner = job.Variables["GITHUB_REPOSITORY_OWNER"]
	}
	if job.ContextData != nil {
		if m, ok := parseContextData(job.ContextData).(map[string]any); ok {
			if gh, ok := m["github"].(map[string]any); ok {
				if workflowName == "" && gh["workflow"] != nil {
					workflowName = fmt.Sprint(gh["workflow"])
				}
				if repo == "" && gh["repository"] != nil {
					repo = fmt.Sprint(gh["repository"])
				}
				if owner == "" && gh["repository_owner"] != nil {
					owner = fmt.Sprint(gh["repository_owner"])
				}
			}
		}
	}
	if repo == "" {
		repo = defaultRepo
	}
	if repo == "" {
		repo = repoAlias
	}
	driverName := "host"
	if job.Container != nil {
		driverName = "docker"
	}
	return jobMetadata{
		jobID:          jobID,
		jobDisplayName: jobDisplayName,
		workflowName:   workflowName,
		repo:           repo,
		owner:          owner,
		driverName:     driverName,
	}
}

func publishJobStart(monSrv *monitor.Server, job *protocol.JobSpecification, meta jobMetadata, repoAlias, repoURL string) {
	if monSrv == nil {
		return
	}
	jobInfo := &monitor.JobInfo{
		ID:        meta.jobID,
		Name:      meta.jobDisplayName,
		Workflow:  meta.workflowName,
		Repo:      meta.repo,
		RepoAlias: repoAlias,
		RepoURL:   repoURL,
		Owner:     meta.owner,
		Status:    monitor.StatusRunning,
		StartedAt: time.Now(),
		Steps:     make([]*monitor.StepInfo, 0, len(job.Steps)),
	}
	for i, st := range job.Steps {
		jobInfo.Steps = append(jobInfo.Steps, &monitor.StepInfo{
			ID:     st.ID,
			Name:   st.Name,
			Number: i + 1,
			Status: monitor.StatusQueued,
		})
	}
	monSrv.Publish(monitor.Event{
		Type:      monitor.EventJobStart,
		JobID:     meta.jobID,
		RepoAlias: repoAlias,
		Job:       jobInfo,
		Driver:    meta.driverName,
	})
}

func (c *Coordinator) finishJobMonitoring(
	ctx context.Context,
	tracer *telemetry.Manager,
	jobSpan trace.Span,
	meta jobMetadata,
	repoAlias, repoURL string,
	conclusion string,
	startTime time.Time,
) {
	jobDuration := time.Since(startTime)
	if tracer != nil {
		if jobSpan != nil {
			if conclusion != "success" {
				tracer.RecordSpanError(jobSpan, fmt.Errorf("job failed with status %s", conclusion))
			} else {
				jobSpan.SetStatus(codes.Ok, "")
			}
		}
		tracer.RecordJobCompletion(ctx, meta.jobID, meta.workflowName, meta.repo, meta.owner, conclusion, jobDuration.Seconds())
	}

	c.mu.RLock()
	srv := c.monServer
	c.mu.RUnlock()
	if srv == nil {
		return
	}
	var finalStatus monitor.StepStatus
	switch strings.ToLower(strings.TrimSpace(conclusion)) {
	case "success":
		finalStatus = monitor.StatusSuccess
	case "interrupted":
		finalStatus = monitor.StatusInterrupted
	case "cancelled", "canceled":
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			finalStatus = monitor.StatusFailed
		} else {
			finalStatus = monitor.StatusCancelled
		}
	default:
		finalStatus = monitor.StatusFailed
	}
	srv.Publish(monitor.Event{
		Type:      monitor.EventJobFinish,
		JobID:     meta.jobID,
		RepoAlias: repoAlias,
		Driver:    meta.driverName,
		Job: &monitor.JobInfo{
			ID:        meta.jobID,
			Name:      meta.jobDisplayName,
			Workflow:  meta.workflowName,
			Repo:      meta.repo,
			RepoAlias: repoAlias,
			RepoURL:   repoURL,
			Owner:     meta.owner,
			Status:    finalStatus,
			EndedAt:   time.Now(),
		},
	})
}

func (c *Coordinator) prepareJobWorkspace(
	ctx context.Context,
	d driver.Driver,
	job *protocol.JobSpecification,
	meta jobMetadata,
	runServiceURL, defaultRepo, runnerName string,
	limits *config.LimitsConfig,
) (*preparedJobWorkspace, error) {
	baseWorkDir, err := filepath.Abs(c.workDir)
	if err != nil {
		return nil, fmt.Errorf("resolve base work directory: %w", err)
	}
	if err := os.MkdirAll(baseWorkDir, 0o755); err != nil {
		return nil, fmt.Errorf("create base work directory: %w", err)
	}

	runnerTemp := filepath.Join(baseWorkDir, "_temp", sanitizeJobDirComponent(meta.jobID))
	if err := os.MkdirAll(runnerTemp, 0o700); err != nil {
		return nil, fmt.Errorf("create runner temp directory: %w", err)
	}
	if err := os.Chmod(runnerTemp, 0o700); err != nil {
		return nil, fmt.Errorf("chmod runner temp directory: %w", err)
	}

	runnerToolCache := os.Getenv("RUNNER_TOOL_CACHE")
	if runnerToolCache == "" {
		runnerToolCache = filepath.Join(baseWorkDir, "_tool")
	}
	if absToolCache, err := filepath.Abs(runnerToolCache); err == nil {
		runnerToolCache = absToolCache
	}
	if err := os.MkdirAll(runnerToolCache, 0o755); err != nil {
		return nil, fmt.Errorf("create runner tool cache directory: %w", err)
	}

	rawDirName := job.JobName
	if rawDirName == "" {
		rawDirName = job.JobID
	}
	if rawDirName == "" {
		rawDirName = "workspace"
	}
	jobDirName := JobDirName(rawDirName, meta.jobID)

	jobWorkspace := filepath.Join(baseWorkDir, jobDirName)
	if !platform.HasPathPrefix(jobWorkspace, baseWorkDir) || filepath.Clean(jobWorkspace) == filepath.Clean(baseWorkDir) {
		return nil, fmt.Errorf("invalid job workspace %q: must be contained within %q", jobWorkspace, baseWorkDir)
	}
	_ = os.RemoveAll(jobWorkspace)
	if err := os.MkdirAll(jobWorkspace, 0o755); err != nil {
		return nil, fmt.Errorf("create job workspace: %w", err)
	}

	// Hydrate cumulative job environment and expression context without exposing the broker auth token.
	cumulativeEnv, parsedContext, workflowName := hydrateJobEnvironment(
		job,
		baseWorkDir,
		jobWorkspace,
		runnerTemp,
		runnerToolCache,
		runServiceURL,
		defaultRepo,
		runnerName,
		meta.workflowName,
	)

	c.applyIsolatedCaches(d, job, cumulativeEnv)

	jobCtx := &driver.JobContext{
		JobID:          meta.jobID,
		WorkflowName:   workflowName,
		JobDisplayName: meta.jobDisplayName,
		WorkspaceDir:   jobWorkspace,
		TempDir:        runnerTemp,
		Container:      job.Container,
		Environment:    cumulativeEnv,
		Limits:         limits,
	}

	if err := d.PrepareJob(ctx, jobCtx); err != nil {
		return nil, fmt.Errorf("prepare job: %w", err)
	}

	return &preparedJobWorkspace{
		baseWorkDir:     baseWorkDir,
		jobWorkspace:    jobWorkspace,
		runnerTemp:      runnerTemp,
		runnerToolCache: runnerToolCache,
		cumulativeEnv:   cumulativeEnv,
		parsedContext:   parsedContext,
		workflowName:    workflowName,
	}, nil
}

func buildJobMasker(job *protocol.JobSpecification, token string, cumulativeEnv map[string]string, parsedContext map[string]any) *SecretMasker {
	jobMasker := NewSecretMasker()
	if job.JobToken != "" {
		jobMasker.AddMask(job.JobToken)
	}
	if token != "" {
		jobMasker.AddMask(token)
	}
	if rtToken := cumulativeEnv["ACTIONS_RUNTIME_TOKEN"]; rtToken != "" {
		jobMasker.AddMask(rtToken)
	}
	if secrets, ok := parsedContext["secrets"].(map[string]any); ok {
		for _, v := range secrets {
			if s, ok := v.(string); ok && s != "" {
				jobMasker.AddMask(s)
			}
		}
	} else if secrets, ok := parsedContext["secrets"].(map[string]string); ok {
		for _, s := range secrets {
			if s != "" {
				jobMasker.AddMask(s)
			}
		}
	}
	return jobMasker
}

func prepareCheckoutScript(step protocol.JobStep, evaluatedInputs, stepEnv map[string]string, jobWorkspace string) (string, error) {
	checkout := step
	checkout.Inputs = evaluatedInputs
	checkoutRepo := ""
	checkoutRef := ""
	checkoutPath := ""
	if checkout.Inputs != nil {
		checkoutRepo = checkout.Inputs["repository"]
		checkoutRef = checkout.Inputs["ref"]
		checkoutPath = checkout.Inputs["path"]
	}
	if checkoutRepo == "" {
		checkoutRepo = stepEnv["GITHUB_REPOSITORY"]
	}
	if err := validateCheckoutInputs(checkoutRepo, checkoutRef, checkoutPath); err != nil {
		return "", err
	}
	if checkoutPath != "" {
		if err := verifyContainedPath(jobWorkspace, filepath.Join(jobWorkspace, checkoutPath)); err != nil {
			return "", fmt.Errorf("checkout path %q escapes job workspace: %w", checkoutPath, err)
		}
	}
	return generateCheckoutScript(checkout, stepEnv), nil
}

func (c *Coordinator) runJobSteps(ctx context.Context, state *jobRunState) error {
	for i, step := range state.job.Steps {
		if IsDaemonShutdown(ctx) {
			state.conclusion = "cancelled"
			break
		}
		if err := c.executeJobStep(ctx, state, i, step); err != nil {
			return err
		}
	}
	return nil
}

func (c *Coordinator) executeJobStep(ctx context.Context, state *jobRunState, stepIdx int, step protocol.JobStep) error {
	switch ctx.Err() {
	case context.Canceled:
		state.jobCancelled = true
		state.conclusion = "cancelled"
	case context.DeadlineExceeded:
		state.jobFailed = true
		state.conclusion = "failure"
	}

	stepID := step.ID
	if stepID == "" {
		stepID = fmt.Sprintf("step_%d", stepIdx+1)
	}
	stepDisplayName := step.Name
	if stepDisplayName == "" {
		stepDisplayName = stepID
	}

	if !shouldExecuteStep(step.Condition, state.ws.parsedContext, state.jobFailed, state.jobCancelled) {
		logMsg := fmt.Sprintf("::debug::Skipping step %s (condition %q evaluated to false)", stepDisplayName, step.Condition)
		if state.jobMasker != nil {
			logMsg = state.jobMasker.Mask(logMsg)
		}
		c.NotifyJobStepLog(state.jobID, stepID, logMsg)
		c.NotifyStepFinish(state.jobID, stepID, stepDisplayName, monitor.StatusSkipped, 0)
		return nil
	}

	cmdFiles, err := createStepCommandFiles(state.ws.runnerTemp, stepID)
	if err != nil {
		state.conclusion = "failure"
		return err
	}

	stepCtx := ctx
	var stepCancel context.CancelFunc
	if state.jobCancelled || ctx.Err() != nil {
		stepCtx, stepCancel = detachedStepContext(ctx, 5*time.Minute)
	}
	defer func() {
		cmdFiles.cleanup()
		if stepCancel != nil {
			stepCancel()
		}
		state.ws.parsedContext["env"] = state.ws.cumulativeEnv
	}()

	// Build step environment: cumulative environment + step-specific overrides + command files
	stepEnv := c.prepareStepEnvironment(stepCtx, state.job, step, state.ws.cumulativeEnv, state.ws.parsedContext, state.jobMasker)
	stepEnv["GITHUB_ENV"] = cmdFiles.envPath
	stepEnv["GITHUB_OUTPUT"] = cmdFiles.outputPath
	stepEnv["GITHUB_PATH"] = cmdFiles.pathFilePath
	stepEnv["GITHUB_STATE"] = cmdFiles.statePath
	stepEnv["GITHUB_WORKSPACE"] = state.ws.jobWorkspace

	// Build step-scoped expression env map combining cumulativeEnv + stepEnv
	stepExprEnv := make(map[string]string, len(state.ws.cumulativeEnv)+len(stepEnv))
	for k, v := range state.ws.cumulativeEnv {
		stepExprEnv[k] = v
	}
	for k, v := range stepEnv {
		stepExprEnv[k] = v
	}
	state.ws.parsedContext["env"] = stepExprEnv

	stepWorkDir := step.WorkingDirectory
	if stepWorkDir == "" {
		stepWorkDir = state.ws.jobWorkspace
	} else if !filepath.IsAbs(stepWorkDir) {
		stepWorkDir = filepath.Join(state.ws.jobWorkspace, stepWorkDir)
	}

	if state.job.Container == nil || !filepath.IsAbs(step.WorkingDirectory) {
		if !platform.HasPathPrefix(stepWorkDir, state.ws.jobWorkspace) {
			state.conclusion = "failure"
			return fmt.Errorf("step working directory %q outside job workspace", stepWorkDir)
		}
		if err := os.MkdirAll(stepWorkDir, 0o755); err != nil {
			state.conclusion = "failure"
			return fmt.Errorf("create step working directory: %w", err)
		}
	}

	var evaluatedInputs map[string]string
	if step.Inputs != nil {
		evaluatedInputs = make(map[string]string, len(step.Inputs))
		for k, v := range step.Inputs {
			evaluatedInputs[k] = evaluateValue(v, state.ws.parsedContext)
		}
	}

	var res *driver.StepResult
	var stepErr error
	if isActionStep(step) {
		res, stepErr = c.runActionStepAndQueuePostHook(stepCtx, state, step, stepID, stepDisplayName, stepWorkDir, stepEnv, evaluatedInputs, cmdFiles)
	} else {
		res, stepErr = c.runScriptOrCheckoutStep(stepCtx, state, step, stepID, stepDisplayName, stepWorkDir, stepEnv, evaluatedInputs)
	}

	if stepCtx.Err() != nil {
		exitCode := 1
		if res != nil && res.ExitCode != 0 {
			exitCode = res.ExitCode
		}
		stepConclusion := "failure"
		if errors.Is(stepCtx.Err(), context.Canceled) {
			stepConclusion = "cancelled"
		}
		state.stepResults = append(state.stepResults, protocol.StepResult{
			ID:         stepID,
			Conclusion: stepConclusion,
			ExitCode:   exitCode,
		})
		if stepConclusion == "cancelled" {
			state.jobCancelled = true
		} else {
			state.jobFailed = true
		}
		state.conclusion = stepConclusion
		return nil
	}

	if (res != nil && res.ExitCode != 0) || stepErr != nil {
		exitCode := 1
		if res != nil && res.ExitCode != 0 {
			exitCode = res.ExitCode
		}
		state.stepResults = append(state.stepResults, protocol.StepResult{
			ID:         stepID,
			Conclusion: "failure",
			ExitCode:   exitCode,
		})
		state.jobFailed = true
		if state.conclusion == "success" {
			state.conclusion = "failure"
		}
		return nil
	}

	// Step succeeded: parse environment, output, and path files
	if err := c.ingestStepCommandFiles(cmdFiles, state.jobID, stepID, step.ContextName, state.ws.cumulativeEnv, state.outputs, state.ws.parsedContext, state.jobMasker); err != nil {
		state.stepResults = append(state.stepResults, protocol.StepResult{
			ID:         stepID,
			Conclusion: "failure",
			ExitCode:   1,
		})
		state.jobFailed = true
		if state.conclusion == "success" {
			state.conclusion = "failure"
		}
		return nil
	}

	state.stepResults = append(state.stepResults, protocol.StepResult{
		ID:         stepID,
		Conclusion: "success",
		ExitCode:   0,
	})
	return nil
}

func (c *Coordinator) runActionStepAndQueuePostHook(
	stepCtx context.Context,
	state *jobRunState,
	step protocol.JobStep,
	stepID, stepDisplayName, stepWorkDir string,
	stepEnv, evaluatedInputs map[string]string,
	cmdFiles stepCommandFiles,
) (*driver.StepResult, error) {
	ref := getStepReference(step)
	actCtx := &action.ActionContext{
		StepID:         stepID,
		Inputs:         evaluatedInputs,
		Env:            stepEnv,
		WorkspaceDir:   stepWorkDir,
		TempDir:        state.ws.runnerTemp,
		ToolCacheDir:   state.ws.runnerToolCache,
		StatePath:      cmdFiles.statePath,
		PathFilePath:   cmdFiles.pathFilePath,
		EnvFilePath:    cmdFiles.envPath,
		OutputFilePath: cmdFiles.outputPath,
		Context:        state.ws.parsedContext,
	}
	res, _, stepErr := c.executeActionStep(stepCtx, state.jobID, stepID, stepDisplayName, ref, actCtx, state.job.Container != nil, state.stepLogger, state.jobMasker, state.jobSampler)

	// Ingest state file and queue post-step hook if manifest defines runs.post
	stepState, stateErr := IngestStateFile(cmdFiles.statePath)
	if stateErr != nil {
		c.NotifyJobStepLog(state.jobID, stepID, fmt.Sprintf("::warning::Failed to ingest state file for step %s: %v", stepID, stateErr))
		stepState = make(map[string]string)
	}
	if state.job.Container == nil && actCtx.Manifest != nil && strings.TrimSpace(actCtx.Manifest.Runs.Post) != "" {
		hookEnv := make(map[string]string, len(stepEnv))
		for k, v := range stepEnv {
			hookEnv[k] = v
		}
		var hookInputs map[string]string
		if evaluatedInputs != nil {
			hookInputs = make(map[string]string, len(evaluatedInputs))
			for k, v := range evaluatedInputs {
				hookInputs[k] = v
			}
		}
		state.postHooks = append(state.postHooks, PostStepHook{
			StepID:       stepID,
			StepName:     stepDisplayName,
			ActionDir:    actCtx.ActionDir,
			PostScript:   actCtx.Manifest.Runs.Post,
			PostIf:       strings.TrimSpace(actCtx.Manifest.Runs.PostIf),
			StepFailed:   stepErr != nil || (res != nil && res.ExitCode != 0),
			ContainerJob: state.job.Container != nil,
			Env:          hookEnv,
			State:        stepState,
			Inputs:       hookInputs,
			Context:      snapshotPostHookContext(state.ws.parsedContext),
		})
	}
	return res, stepErr
}

func (c *Coordinator) runScriptOrCheckoutStep(
	stepCtx context.Context,
	state *jobRunState,
	step protocol.JobStep,
	stepID, stepDisplayName, stepWorkDir string,
	stepEnv, evaluatedInputs map[string]string,
) (*driver.StepResult, error) {
	stepScript := step.Script
	if strings.HasPrefix(strings.TrimSpace(stepScript), "format(") || strings.Contains(stepScript, "${{") {
		stepScript = evaluateExpression(stepScript, state.ws.parsedContext)
	}
	if stepScript == "" && isCheckoutStep(step) {
		var err error
		stepScript, err = prepareCheckoutScript(step, evaluatedInputs, stepEnv, state.ws.jobWorkspace)
		if err != nil {
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}
	}
	spec := &driver.StepSpec{
		ID:               stepID,
		Name:             step.Name,
		WorkingDirectory: stepWorkDir,
		Environment:      stepEnv,
		Script:           stepScript,
	}
	res, _, stepErr := c.executeStep(stepCtx, state.driver, state.jobID, spec, state.stepLogger, stepDisplayName, state.jobMasker, state.jobSampler)
	return res, stepErr
}

// ExecuteJob runs all steps of the given JobSpecification sequentially, maintaining cumulative
// environment updates, aggregating step outputs, managing background lease renewal, and returning
// the CompleteJobRequest summary. The token argument is the control-plane credential used for
// lease renewal and log masking; it is never injected into workflow step environments (which only
// read credentials directly from job).
func (c *Coordinator) ExecuteJob(ctx context.Context, job *protocol.JobSpecification, runServiceURL, token string) (resp *protocol.CompleteJobRequest, err error) {
	if job == nil {
		return nil, errors.New("nil job specification")
	}

	d, err := c.resolveJobDriver(job)
	if err != nil {
		return newFailedCompleteJobRequest(job), err
	}

	if ctx == nil {
		ctx = context.Background()
	}

	cfg := c.snapshotExecutionConfig()
	if cfg.powerMgr != nil {
		releaseSleep := cfg.powerMgr.Acquire()
		defer releaseSleep()
	}

	var cancelExec context.CancelFunc
	ctx, cancelExec = context.WithCancel(ctx)
	defer cancelExec()

	if cfg.limits != nil && cfg.limits.Timeout > 0 {
		var timeoutCancel context.CancelFunc
		ctx, timeoutCancel = context.WithTimeout(ctx, cfg.limits.Timeout)
		defer timeoutCancel()
	}

	meta := extractJobMetadata(job, cfg.defaultRepo, cfg.repoAlias)
	jobStartTime := time.Now()
	var jobSpan trace.Span
	if cfg.tracer != nil {
		ctx, jobSpan = cfg.tracer.StartJobSpan(ctx, meta.jobID, meta.workflowName, meta.repo, meta.owner)
		defer jobSpan.End()
	}

	publishJobStart(cfg.monSrv, job, meta, cfg.repoAlias, cfg.repoURL)

	conclusion := "success"
	defer func() {
		localConclusion := conclusion
		if conclusion == "cancelled" && IsDaemonShutdown(ctx) {
			localConclusion = "interrupted"
			resp.Interrupted = true
		}
		c.finishJobMonitoring(ctx, cfg.tracer, jobSpan, meta, cfg.repoAlias, cfg.repoURL, localConclusion, jobStartTime)
	}()

	defer func() {
		cleanupCtx, cancel := jobCleanupContext(ctx)
		defer cancel()
		_ = d.CleanupJob(cleanupCtx)
	}()

	// Deferred here so it runs after the post hooks, which may still need the programs.
	ctx, background := platform.WithBackground(ctx)
	defer background.Close()

	ws, err := c.prepareJobWorkspace(ctx, d, job, meta, runServiceURL, cfg.defaultRepo, cfg.runnerName, cfg.limits)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			conclusion = "cancelled"
			return &protocol.CompleteJobRequest{
				PlanID:      job.PlanID,
				JobID:       meta.jobID,
				Conclusion:  "cancelled",
				Outputs:     make(map[string]string),
				StepResults: make([]protocol.StepResult, 0),
			}, err
		}
		conclusion = "failure"
		return newFailedCompleteJobRequest(job), err
	}

	// Start background lease renew ticker if RunService is configured
	renewInterval := cfg.renewInterval
	if renewInterval <= 0 {
		renewInterval = 50 * time.Second
	}
	renewalToken := token
	if renewalToken == "" {
		renewalToken = resolveJobEnvToken(job)
	}
	stopRenew := c.startLeaseRenewal(ctx, job, meta.jobID, runServiceURL, renewalToken, renewInterval, cancelExec)
	defer stopRenew()

	jobMasker := buildJobMasker(job, token, ws.cumulativeEnv, ws.parsedContext)

	c.mu.RLock()
	monActive := c.monServer != nil
	c.mu.RUnlock()
	var jobSampler *monitor.TelemetrySampler
	if monActive {
		jobSampler = monitor.NewTelemetrySampler()
		jobSampler.SetWorkspaceDir(ws.jobWorkspace)
		defer jobSampler.Close()
	}

	stdout := cfg.stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	var stepLogger *StepLogger
	if cfg.stepLoggerEnabled {
		stepLogger = NewStepLogger(meta.jobDisplayName, stdout, cfg.colorEnabled).WithMasker(jobMasker)
	}

	state := &jobRunState{
		job:         job,
		driver:      d,
		jobID:       meta.jobID,
		ws:          ws,
		jobMasker:   jobMasker,
		stepLogger:  stepLogger,
		jobSampler:  jobSampler,
		outputs:     make(map[string]string),
		stepResults: make([]protocol.StepResult, 0, len(job.Steps)),
		conclusion:  "success",
	}

	// Defer post-hooks teardown (LIFO) so that action cleanups run even on step setup failure or cancel
	defer func() {
		if len(state.postHooks) > 0 && !IsDaemonShutdown(ctx) {
			jobFailed := conclusion != "success"
			if postErr := c.executePostHooks(ctx, meta.jobID, state.postHooks, stepLogger, jobMasker, jobFailed); postErr != nil && conclusion == "success" {
				conclusion = "failure"
				if IsDaemonShutdown(ctx) {
					conclusion = "cancelled"
				}
			}
		}
		// A cancel during the hooks, or a shutdown that skipped them, must not leave the job green.
		if len(state.postHooks) > 0 && conclusion == "success" && errors.Is(ctx.Err(), context.Canceled) {
			conclusion = "cancelled"
		}
		if resp != nil {
			resp.Conclusion = conclusion
		}
	}()

	stepErr := c.runJobSteps(ctx, state)
	conclusion = state.conclusion
	resp = &protocol.CompleteJobRequest{
		PlanID:      job.PlanID,
		JobID:       meta.jobID,
		Conclusion:  conclusion,
		Outputs:     state.outputs,
		StepResults: state.stepResults,
	}
	if stepErr != nil {
		return resp, stepErr
	}
	return resp, nil
}

// executeStep executes a single step, publishing step start/finish events, streaming logs,
// and sampling telemetry via a 500ms ticker.
func (c *Coordinator) executeStep(ctx context.Context, d driver.Driver, jobID string, spec *driver.StepSpec, stepLogger *StepLogger, stepDisplayName string, jobMasker *SecretMasker, jobSampler *monitor.TelemetrySampler) (*driver.StepResult, time.Duration, error) {
	if spec == nil {
		return nil, 0, errors.New("nil step spec")
	}
	if spec.OnProcessStart == nil {
		spec.OnProcessStart = func(pid, pgid int) {
			if jobSampler != nil {
				jobSampler.SetTargetPID(int32(pid), int32(pgid))
			}
		}
	} else {
		orig := spec.OnProcessStart
		spec.OnProcessStart = func(pid, pgid int) {
			orig(pid, pgid)
			if jobSampler != nil {
				jobSampler.SetTargetPID(int32(pid), int32(pgid))
			}
		}
	}

	return c.executeWithStreams(ctx, jobID, spec.ID, stepDisplayName, spec.Script, stepLogger, jobMasker, jobSampler, func(stepCtx context.Context, stdout, stderr io.Writer) (*driver.StepResult, error) {
		c.mu.RLock()
		tracer := c.tracer
		c.mu.RUnlock()
		if tracer != nil && spec != nil {
			if spec.Environment == nil {
				spec.Environment = make(map[string]string)
			}
			tracer.InjectStepTraceContext(stepCtx, spec.Environment)
		}
		return d.ExecuteStep(stepCtx, spec, stdout, stderr)
	})
}

// executeActionStep resolves, detects node runtime, and executes a JavaScript action step.
func (c *Coordinator) executeActionStep(ctx context.Context, jobID, stepID, stepDisplayName string, ref *protocol.StepReference, actCtx *action.ActionContext, isContainerJob bool, stepLogger *StepLogger, jobMasker *SecretMasker, jobSampler *monitor.TelemetrySampler) (*driver.StepResult, time.Duration, error) {
	scriptDesc := ""
	if ref != nil {
		scriptDesc = fmt.Sprintf("uses: %s@%s", ref.Name, ref.Version)
	}
	return c.executeWithStreams(ctx, jobID, stepID, stepDisplayName, scriptDesc, stepLogger, jobMasker, jobSampler, func(stepCtx context.Context, stdout, stderr io.Writer) (*driver.StepResult, error) {
		if isContainerJob {
			err := errors.New("host-side Node action execution is not permitted inside container jobs")
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}
		if actCtx == nil {
			err := errors.New("action context is nil")
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}
		if ref == nil || strings.TrimSpace(ref.Name) == "" {
			err := errors.New("action step is missing reference")
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}

		resolver := c.getActionResolver()
		actionDir, err := resolver.Resolve(stepCtx, ref)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error resolving action %s: %v\n", ref.Name, err)
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}

		manifest, err := action.ParseManifestFile(actionDir)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error parsing action manifest in %s: %v\n", actionDir, err)
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}

		if !strings.HasPrefix(manifest.Runs.Using, "node") {
			err := fmt.Errorf("unsupported action runner %q for action %s", manifest.Runs.Using, ref.Name)
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}

		detector := c.getNodeDetector()
		nodePath, err := detector.Detect(stepCtx)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error detecting Node runtime: %v\n", err)
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}

		scriptPath, err := resolveActionScriptPath(actionDir, manifest.Runs.Main)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error resolving action script: %v\n", err)
			return &driver.StepResult{ExitCode: 1, Error: err}, err
		}
		actCtx.ActionDir = actionDir
		if manifest.Inputs != nil && actCtx.Context != nil {
			for name, inputDef := range manifest.Inputs {
				if strings.Contains(inputDef.Default, "${{") {
					inputDef.Default = evaluateExpression(inputDef.Default, actCtx.Context)
					manifest.Inputs[name] = inputDef
				}
			}
		}
		actCtx.Manifest = manifest

		execErr := action.ExecuteNodeAction(stepCtx, nodePath, scriptPath, actCtx, stdout, stderr)
		exitCode := 0
		if execErr != nil {
			exitCode = 1
			var exitErr *exec.ExitError
			if errors.As(execErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			}
			return &driver.StepResult{ExitCode: exitCode, Error: execErr}, execErr
		}
		return &driver.StepResult{ExitCode: 0}, nil
	})
}

// executeWithStreams wraps common stream piping, logging, telemetry, and monitor notifications.
func (c *Coordinator) executeWithStreams(ctx context.Context, jobID, stepID, stepDisplayName, scriptDesc string, stepLogger *StepLogger, jobMasker *SecretMasker, jobSampler *monitor.TelemetrySampler, runFn func(stepCtx context.Context, stdout, stderr io.Writer) (*driver.StepResult, error)) (*driver.StepResult, time.Duration, error) {
	c.NotifyStepStart(jobID, stepID, stepDisplayName)

	c.mu.RLock()
	stdout := c.stdout
	stderr := c.stderr
	monSrv := c.monServer
	tracer := c.tracer
	repoAlias := c.repoAlias
	c.mu.RUnlock()

	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	var stepOut io.Writer
	var stepErrStream io.Writer
	var stepOutWriter *StepWriter
	var stepErrWriter *StepWriter
	sampler := jobSampler

	if jobMasker == nil {
		if stepLogger != nil {
			jobMasker = stepLogger.Masker()
		} else {
			jobMasker = NewSecretMasker()
		}
	}

	if stepLogger != nil {
		stepLogger.LogStepStart(stepDisplayName, scriptDesc)
		stepOutWriter = stepLogger.NewWriter("stdout")
		stepErrWriter = stepLogger.NewWriter("stderr")
		if monSrv != nil {
			stepOutWriter.WithCallback(func(line string) {
				c.NotifyJobStepLog(jobID, stepID, line)
			})
			stepErrWriter.WithCallback(func(line string) {
				c.NotifyJobStepLog(jobID, stepID, line)
			})
		}
		stepOut = stepOutWriter
		stepErrStream = stepErrWriter
	} else {
		var outMu sync.Mutex
		stepOutWriter = NewLineWriter(func(line string) {
			outMu.Lock()
			_, _ = fmt.Fprintln(stdout, line)
			outMu.Unlock()
			if monSrv != nil {
				c.NotifyJobStepLog(jobID, stepID, line)
			}
		}).WithMasker(jobMasker)
		stepErrWriter = NewLineWriter(func(line string) {
			outMu.Lock()
			_, _ = fmt.Fprintln(stderr, line)
			outMu.Unlock()
			if monSrv != nil {
				c.NotifyJobStepLog(jobID, stepID, line)
			}
		}).WithMasker(jobMasker)
		stepOut = stepOutWriter
		stepErrStream = stepErrWriter
	}

	stepStartTime := time.Now()
	var stepSpan trace.Span
	traceID := ""
	spanID := ""
	if tracer != nil {
		ctx, stepSpan = tracer.StartStepSpan(ctx, stepID, stepDisplayName)
		defer stepSpan.End()
		if sc := stepSpan.SpanContext(); sc.IsValid() {
			traceID = sc.TraceID().String()
			spanID = sc.SpanID().String()
		}
	}
	if sampler != nil {
		sampler.SetTraceContext(traceID, spanID, stepDisplayName, stepStartTime)
	}

	// Start 500ms ticker to sample telemetry when process starts
	if monSrv != nil && sampler != nil {
		stopTelemetry := make(chan struct{})
		telemetryDone := make(chan struct{})
		defer func() {
			close(stopTelemetry)
			<-telemetryDone
		}()
		go func() {
			defer close(telemetryDone)
			defer func() { _ = recover() }()
			ticker := time.NewTicker(500 * time.Millisecond)
			defer ticker.Stop()

			if sample := sampler.Sample(); sample != nil {
				monSrv.SetJobTelemetry(jobID, repoAlias, sample)
				if tracer != nil && tracer.Enabled() {
					tracer.RecordTelemetrySample(ctx, jobID, repoAlias, sample)
				}
			}

			for {
				select {
				case <-stopTelemetry:
					return
				case <-ticker.C:
					if sample := sampler.Sample(); sample != nil {
						monSrv.SetJobTelemetry(jobID, repoAlias, sample)
						if tracer != nil && tracer.Enabled() {
							tracer.RecordTelemetrySample(ctx, jobID, repoAlias, sample)
						}
					}
				}
			}
		}()
	}

	defer func() {
		defer func() { _ = recover() }()
		if sampler != nil {
			sampler.SetTargetPID(0, 0)
			sampler.SetTraceContext("", "", "", time.Time{})
		}
	}()

	startTime := time.Now()
	res, stepErr := runFn(ctx, stepOut, stepErrStream)
	if stepOutWriter != nil {
		stepOutWriter.Flush()
	}
	if stepErrWriter != nil {
		stepErrWriter.Flush()
	}
	duration := time.Since(startTime)

	success := (res == nil || res.ExitCode == 0) && stepErr == nil && ctx.Err() == nil
	if stepLogger != nil {
		stepLogger.LogStepEnd(stepDisplayName, success, duration)
	}

	exitCode := 0
	if res != nil {
		exitCode = res.ExitCode
	} else if !success {
		exitCode = 1
	}

	durationSec := duration.Seconds()
	if success {
		if tracer != nil {
			if stepSpan != nil {
				tracer.FinishStepSpan(stepSpan, exitCode, "success")
			}
			tracer.RecordStepCompletion(ctx, stepID, stepDisplayName, "success", exitCode, durationSec)
		}
		c.NotifyStepFinish(jobID, stepID, stepDisplayName, monitor.StatusSuccess, exitCode)
	} else {
		stepStatus := monitor.StatusFailed
		stepOutcome := "failed"
		switch {
		case IsDaemonShutdown(ctx):
			stepStatus = monitor.StatusInterrupted
			stepOutcome = "interrupted"
		case errors.Is(ctx.Err(), context.Canceled):
			stepStatus = monitor.StatusCancelled
			stepOutcome = "cancelled"
		}
		if tracer != nil {
			if stepSpan != nil {
				if stepErr != nil {
					tracer.RecordSpanError(stepSpan, stepErr)
				}
				tracer.FinishStepSpan(stepSpan, exitCode, stepOutcome)
			}
			tracer.RecordStepCompletion(ctx, stepID, stepDisplayName, stepOutcome, exitCode, durationSec)
		}
		c.NotifyStepFinish(jobID, stepID, stepDisplayName, stepStatus, exitCode)
	}

	return res, duration, stepErr
}

func isActionStep(step protocol.JobStep) bool {
	if isCheckoutStep(step) {
		return false
	}
	if strings.TrimSpace(step.Script) != "" {
		return false
	}
	if step.Reference != nil {
		if step.Reference.Type == "script" {
			return false
		}
		if step.Reference.Type == "repository" || step.Reference.Name != "" {
			return true
		}
	}
	if step.Type == "uses" {
		ref := getStepReference(step)
		return ref != nil && strings.Contains(ref.Name, "/")
	}
	return false
}

// isTrustedContext evaluates whether the given job is authorized to access secrets from the vault.
// Local runs, push events, and workflow_dispatch events are always trusted.
// Pull request events are trusted only if the pull request originates from an internal branch
// within the same repository (GITHUB_HEAD_REF_REPO == GITHUB_REPOSITORY).
// Fork pull requests are untrusted to prevent secret exfiltration.
func isTrustedContext(job *protocol.JobSpecification) bool {
	if job == nil {
		return false
	}
	if job.IsLocalExecution {
		return true
	}
	eventName := job.EventName
	if eventName == "" && job.Variables != nil {
		eventName = job.Variables["GITHUB_EVENT_NAME"]
	}
	if eventName == "push" || eventName == "workflow_dispatch" {
		return true
	}
	if eventName == "pull_request" {
		if job.Variables != nil {
			headRepo := job.Variables["GITHUB_HEAD_REF_REPO"]
			baseRepo := job.Variables["GITHUB_REPOSITORY"]
			if headRepo != "" && (headRepo == baseRepo || strings.EqualFold(headRepo, baseRepo)) {
				return true
			}
		}
	}
	return false
}

func (c *Coordinator) logSecurityNotice(jobID, stepID, msg string) {
	c.NotifyJobStepLog(jobID, stepID, msg)
	c.mu.RLock()
	out := c.stdout
	c.mu.RUnlock()
	if out != nil {
		_, _ = fmt.Fprintln(out, msg)
	}
}

// prepareStepEnvironment resolves environment variables for a step, inheriting baseEnv
// and evaluating step-specific environment values. If a secret vault provider is configured, empty
// environment variables (v == "") are looked up in the vault. If found in a trusted context (push,
// workflow_dispatch, local run, same-repo PR), the secret is injected and registered with jobMasker.
// If the context is untrusted (fork PR), secret resolution is blocked and a security notice is logged.
func (c *Coordinator) prepareStepEnvironment(
	ctx context.Context,
	job *protocol.JobSpecification,
	step protocol.JobStep,
	baseEnv map[string]string,
	parsedCtx map[string]any,
	jobMasker *SecretMasker,
) map[string]string {
	stepEnv := make(map[string]string, len(baseEnv)+len(step.Environment)+5)
	for k, v := range baseEnv {
		stepEnv[k] = v
	}
	for k, v := range step.Environment {
		if isForbiddenEnvKey(k) {
			continue
		}
		stepEnv[k] = evaluateValue(v, parsedCtx)
	}

	v := c.getVault()
	if v != nil {
		trusted := isTrustedContext(job)
		jobID := ""
		if job != nil {
			jobID = job.JobID
			if jobID == "" {
				jobID = job.ID
			}
		}

		keys := make([]string, 0, len(stepEnv))
		for k := range stepEnv {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			if stepEnv[k] == "" {
				if secretVal, err := v.Get(ctx, k); err == nil && secretVal != "" {
					if trusted {
						stepEnv[k] = secretVal
						if jobMasker != nil {
							jobMasker.AddMask(secretVal)
						}
					} else {
						c.logSecurityNotice(jobID, step.ID, "Vault secret resolution blocked for untrusted fork PR: "+k)
					}
				}
			}
		}
	}

	return stepEnv
}

func getStepReference(step protocol.JobStep) *protocol.StepReference {
	if step.Reference != nil && (step.Reference.Type == "repository" || step.Reference.Name != "") {
		return step.Reference
	}
	target := ""
	if step.Inputs != nil && step.Inputs["uses"] != "" {
		target = step.Inputs["uses"]
	} else if step.Name != "" {
		target = step.Name
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return nil
	}
	parts := strings.SplitN(target, "@", 2)
	ref := &protocol.StepReference{
		Name: parts[0],
		Type: "repository",
	}
	if len(parts) > 1 {
		ref.Version = parts[1]
		ref.Ref = parts[1]
	}
	return ref
}

func isCheckoutStep(step protocol.JobStep) bool {
	if step.Reference != nil {
		name := strings.TrimSpace(step.Reference.Name)
		if name == "" {
			return false
		}
		return strings.EqualFold(name, "actions/checkout")
	}
	if step.Inputs != nil {
		if uses := strings.TrimSpace(step.Inputs["uses"]); uses != "" {
			name, _, _ := strings.Cut(uses, "@")
			return strings.EqualFold(strings.TrimSpace(name), "actions/checkout")
		}
	}
	return false
}

var checkoutRepoPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*/[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

func containsControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func validateCheckoutInputs(repo, ref, subPath string) error {
	if repo != "" {
		if containsControlChars(repo) || strings.HasPrefix(repo, "-") || !checkoutRepoPattern.MatchString(repo) {
			return fmt.Errorf("invalid checkout repository %q", repo)
		}
		owner, name, ok := strings.Cut(repo, "/")
		if !ok || owner == "." || owner == ".." || name == "." || name == ".." {
			return fmt.Errorf("invalid checkout repository %q", repo)
		}
	}
	if ref != "" {
		if containsControlChars(ref) || strings.HasPrefix(ref, "-") {
			return fmt.Errorf("invalid checkout ref %q", ref)
		}
	}
	if subPath != "" {
		if containsControlChars(subPath) || strings.HasPrefix(subPath, "/") || strings.HasPrefix(subPath, "-") || strings.Contains(subPath, `\`) {
			return fmt.Errorf("invalid checkout path %q", subPath)
		}
		for _, seg := range strings.Split(subPath, "/") {
			if seg == "." || seg == ".." {
				return fmt.Errorf("invalid checkout path segment %q in %q", seg, subPath)
			}
		}
	}
	return nil
}

func verifyContainedPath(root, target string) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	evalRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return err
	}
	evalRoot = filepath.Clean(evalRoot)

	// Walk up until we find an existing ancestor so symlinked parents are caught even for new subdirectories.
	cur := filepath.Clean(absTarget)
	var tail []string
	for {
		evalCur, err := filepath.EvalSymlinks(cur)
		if err == nil {
			resolved := filepath.Clean(evalCur)
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			resolved = filepath.Clean(resolved)
			if !platform.HasPathPrefix(resolved, evalRoot) {
				return fmt.Errorf("resolved path %q escapes root %q", resolved, evalRoot)
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return err
		}
		if fi, lerr := os.Lstat(cur); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("dangling symlink %q: %w", cur, err)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return err
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func generateCheckoutScript(step protocol.JobStep, env map[string]string) string {
	repo := ""
	if step.Inputs != nil {
		repo = step.Inputs["repository"]
	}
	if repo == "" && env != nil {
		repo = env["GITHUB_REPOSITORY"]
	}
	ref := ""
	if step.Inputs != nil {
		ref = step.Inputs["ref"]
	}
	subPath := ""
	if step.Inputs != nil {
		subPath = step.Inputs["path"]
	}

	if env != nil {
		env["ACTR_CHECKOUT_REPO"] = repo
		env["ACTR_CHECKOUT_REF"] = ref
		env["ACTR_CHECKOUT_PATH"] = subPath
	}

	return `set -e
TARGET_DIR="${GITHUB_WORKSPACE}"
if [ -n "$ACTR_CHECKOUT_PATH" ]; then
    case "$ACTR_CHECKOUT_PATH" in
        /*|-*|.|..|./*|../*|*/./*|*/../*|*/.|*/..|*\\*)
            echo "Error: invalid checkout path traversal: $ACTR_CHECKOUT_PATH" >&2
            exit 1
            ;;
        *)
            TARGET_DIR="${GITHUB_WORKSPACE}/$ACTR_CHECKOUT_PATH"
            ;;
    esac
fi
mkdir -p "$TARGET_DIR"
cd "$TARGET_DIR"

REPO_NAME="$ACTR_CHECKOUT_REPO"
if [ -z "$REPO_NAME" ]; then
    REPO_NAME="${GITHUB_REPOSITORY}"
fi
if [ -z "$REPO_NAME" ]; then
    echo "Error: repository not specified for checkout" >&2
    exit 1
fi

if ! printf '%s' "$REPO_NAME" | grep -Eq '^[a-zA-Z0-9_][a-zA-Z0-9_.-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*$'; then
    echo "Error: invalid repository name format: $REPO_NAME" >&2
    exit 1
fi
case "$REPO_NAME" in
    */.|*/..)
        echo "Error: invalid repository name format: $REPO_NAME" >&2
        exit 1
        ;;
esac

CLONE_URL="https://github.com/${REPO_NAME}.git"
ASKPASS_FILE=""
if [ -n "${GITHUB_TOKEN}" ]; then
    ASKPASS_FILE="$(mktemp "${RUNNER_TEMP:-/tmp}/git-askpass-XXXXXX")"
    cat <<'EOF' > "$ASKPASS_FILE"
#!/bin/sh
case "$1" in
    *Username*|*username*)
        printf '%s\n' "x-access-token"
        ;;
    *Password*|*password*)
        printf '%s\n' "${ACTR_INTERNAL_TOKEN}"
        ;;
    *)
        printf '%s\n' "${ACTR_INTERNAL_TOKEN}"
        ;;
esac
EOF
    chmod 700 "$ASKPASS_FILE"
    export GIT_ASKPASS="$ASKPASS_FILE"
    export ACTR_INTERNAL_TOKEN="${GITHUB_TOKEN}"
    trap 'rm -f "$ASKPASS_FILE"' EXIT
fi

if [ ! -d ".git" ]; then
    git clone "$CLONE_URL" .
fi
# The folder may have been used for another repository before.
git remote set-url origin "$CLONE_URL" 2>/dev/null || git remote add origin "$CLONE_URL"

TARGET_REF="$ACTR_CHECKOUT_REF"
ON_BRANCH=""
if [ -z "$TARGET_REF" ]; then
    # The job's own commit exists only in the job's own repository.
    if [ "$(echo "$REPO_NAME" | tr '[:upper:]' '[:lower:]')" = "$(echo "$GITHUB_REPOSITORY" | tr '[:upper:]' '[:lower:]')" ]; then
        TARGET_REF="${GITHUB_SHA:-$GITHUB_REF}"
    else
        DEFAULT_BRANCH="$(git ls-remote --symref "$CLONE_URL" HEAD)"
        TARGET_REF="$(echo "$DEFAULT_BRANCH" | sed -n 's/^ref: \([^[:space:]]*\).*/\1/p')"
        ON_BRANCH="${TARGET_REF#refs/heads/}"
        TARGET_REF="${TARGET_REF:-HEAD}"
    fi
fi

if [ -n "$TARGET_REF" ]; then
    case "$TARGET_REF" in
        -*)
            echo "Error: invalid ref format: $TARGET_REF" >&2
            exit 1
            ;;
    esac
    # Only what the server has now counts: an older copy in this folder may be a branch that is gone.
    git fetch --depth=1 "$CLONE_URL" "$TARGET_REF"
    # Keep refs/remotes/origin/<branch> current in reused folders.
    if [ -n "$ON_BRANCH" ]; then
        git update-ref "refs/remotes/origin/$ON_BRANCH" FETCH_HEAD
        git checkout -f -B "$ON_BRANCH" FETCH_HEAD --
    else
        case "$TARGET_REF" in
            refs/heads/*)
                git update-ref "refs/remotes/origin/${TARGET_REF#refs/heads/}" FETCH_HEAD
                ;;
        esac
        git checkout -f FETCH_HEAD --
    fi
fi
`
}

func parseContextData(v any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case map[string]any:
		if dSlice, ok := val["d"].([]any); ok {
			res := make(map[string]any, len(dSlice))
			for _, item := range dSlice {
				if itemMap, ok := item.(map[string]any); ok {
					if k, ok := itemMap["k"].(string); ok {
						res[k] = parseContextData(itemMap["v"])
					}
				}
			}
			return res
		}
		if aSlice, ok := val["a"].([]any); ok {
			res := make([]any, len(aSlice))
			for i, item := range aSlice {
				res[i] = parseContextData(item)
			}
			return res
		}
		res := make(map[string]any, len(val))
		for k, item := range val {
			res[k] = parseContextData(item)
		}
		return res
	default:
		return val
	}
}

func evaluateValue(val string, ctx map[string]any) string {
	trimmed := strings.TrimSpace(val)
	if strings.Contains(trimmed, "${{") || strings.HasPrefix(trimmed, "format(") {
		return evaluateExpression(trimmed, ctx)
	}
	return val
}

// IngestPathFile reads lines from the file at filePath, cleans each non-empty entry,
// prepends them to currentPath (joined with filepath.ListSeparator), and truncates the file.
func IngestPathFile(filePath string, currentPath string) (string, error) {
	if filePath == "" {
		return currentPath, nil
	}

	f, err := os.Open(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return currentPath, nil
		}
		return currentPath, err
	}
	if info, err := f.Stat(); err == nil && info.Mode().IsRegular() && info.Size() > maxCommandFileBytes {
		_ = f.Close()
		return currentPath, fmt.Errorf("path file exceeds maximum size of %d bytes", maxCommandFileBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxCommandFileBytes+1))
	_ = f.Close()
	if err != nil {
		return currentPath, err
	}
	if int64(len(data)) > maxCommandFileBytes {
		return currentPath, fmt.Errorf("path file exceeds maximum size of %d bytes", maxCommandFileBytes)
	}

	if err := os.Truncate(filePath, 0); err != nil {
		return currentPath, err
	}

	if len(data) == 0 {
		return currentPath, nil
	}

	var newPaths []string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 64*1024), maxCommandFileBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		cleaned := filepath.Clean(line)
		if cleaned != "" {
			if len(newPaths) >= maxCommandFileEntries {
				return currentPath, fmt.Errorf("path file exceeds maximum entry count of %d", maxCommandFileEntries)
			}
			newPaths = append(newPaths, cleaned)
		}
	}
	if err := scanner.Err(); err != nil {
		return currentPath, err
	}

	if len(newPaths) == 0 {
		return currentPath, nil
	}

	prefix := strings.Join(newPaths, string(filepath.ListSeparator))
	if currentPath == "" {
		return prefix, nil
	}
	return prefix + string(filepath.ListSeparator) + currentPath, nil
}

var forbiddenEnvPrefixes = []string{
	"GIT_CONFIG_",
	"ACTR_",
}

var forbiddenEnvKeys = map[string]bool{
	"NODE_OPTIONS":          true,
	"LD_PRELOAD":            true,
	"LD_LIBRARY_PATH":       true,
	"DYLD_INSERT_LIBRARIES": true,
	"DYLD_LIBRARY_PATH":     true,
	"PATH":                  true,
	"RUNNER_TEMP":           true,
	"RUNNER_TOOL_CACHE":     true,
	"RUNNER_WORKSPACE":      true,
	"GITHUB_ENV":            true,
	"GITHUB_OUTPUT":         true,
	"GITHUB_STATE":          true,
	"GITHUB_PATH":           true,
	"GITHUB_WORKSPACE":      true,
	"GITHUB_ACTION_PATH":    true,
	"BASH_ENV":              true,
	"ENV":                   true,
	"IFS":                   true,
	"SHELLOPTS":             true,
	"BASHOPTS":              true,
	"GIT_SSH_COMMAND":       true,
	"GIT_ASKPASS":           true,
	"GIT_EXEC_PATH":         true,
	"GIT_CONFIG_GLOBAL":     true,
	"GIT_CONFIG_COUNT":      true,
	"PYTHONPATH":            true,
	"PYTHONSTARTUP":         true,
	"RUBYOPT":               true,
	"PERL5OPT":              true,
	"JAVA_TOOL_OPTIONS":     true,
}

func isForbiddenEnvKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	for _, prefix := range forbiddenEnvPrefixes {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return forbiddenEnvKeys[upper]
}

// IngestEnvFile reads key=value or multiline delimiter syntax from filePath,
// merges them into currentEnv, and truncates the file. It drops dangerous environment
// variables to prevent arbitrary code injection or hijacking subsequent actions.
func IngestEnvFile(filePath string, currentEnv map[string]string) error {
	if filePath == "" {
		return nil
	}

	newVars, err := ParseCommandFile(filePath)
	if err != nil {
		return err
	}

	if err := os.Truncate(filePath, 0); err != nil && !os.IsNotExist(err) {
		return err
	}

	if currentEnv != nil {
		for k, v := range newVars {
			if isForbiddenEnvKey(k) {
				continue
			}
			currentEnv[k] = v
		}
	}

	return nil
}

// IngestStateFile parses KEY=VAL and delimiter syntax from state file.
func IngestStateFile(filePath string) (map[string]string, error) {
	if filePath == "" {
		return make(map[string]string), nil
	}

	state, err := ParseCommandFile(filePath)
	if err != nil {
		return nil, err
	}

	if err := os.Truncate(filePath, 0); err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	if state == nil {
		state = make(map[string]string)
	}
	return state, nil
}

// ExecutePostHooks executes post-step hooks in reverse order (LIFO) with a decoupled context.
func (c *Coordinator) ExecutePostHooks(ctx context.Context, jobID string, postHooks []PostStepHook) error {
	return c.executePostHooks(ctx, jobID, postHooks, nil, nil, false)
}

// executePostHooks executes all queued post-step hooks in reverse order (LIFO).
// The hooks can run after GitHub cancels a job, up to their own timeout.
func (c *Coordinator) executePostHooks(ctx context.Context, jobID string, postHooks []PostStepHook, stepLogger *StepLogger, jobMasker *SecretMasker, jobFailed bool) error {
	postCtx, postCancel := detachedStepContext(ctx, 5*time.Minute)
	defer postCancel()

	detector := c.getNodeDetector()
	nodePath, err := detector.Detect(postCtx)
	if err != nil {
		errMsg := fmt.Sprintf("Error detecting Node runtime for post hooks: %v", err)
		if jobMasker != nil {
			errMsg = jobMasker.Mask(errMsg)
		}
		c.NotifyJobStepLog(jobID, "", errMsg)
		return err
	}

	var firstErr error
	for i := len(postHooks) - 1; i >= 0; i-- {
		if IsDaemonShutdown(postCtx) {
			return ErrDaemonShutdown
		}
		hook := postHooks[i]
		hookCtx := make(map[string]any, len(hook.Context)+4)
		for k, v := range hook.Context {
			hookCtx[k] = v
		}
		if hook.Inputs != nil {
			hookCtx["inputs"] = hook.Inputs
		}
		if hook.Env != nil {
			hookCtx["env"] = hook.Env
		}
		if hook.State != nil {
			hookCtx["state"] = hook.State
		}

		cond := strings.TrimSpace(hook.PostIf)
		if cond == "" {
			cond = "always()"
		}
		jobCancelled := ctx.Err() != nil
		if !shouldExecuteStep(cond, hookCtx, jobFailed, jobCancelled) {
			continue
		}
		if err := c.executeSinglePostHook(postCtx, jobID, hook, nodePath, stepLogger, jobMasker); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// resolveActionScriptPath safely resolves a relative script path within an action directory,
// verifying that path traversal and symlinks cannot escape the action directory boundary.
func resolveActionScriptPath(actionDir, relPath string) (string, error) {
	if strings.TrimSpace(relPath) == "" {
		return "", errors.New("action script path cannot be empty")
	}
	if filepath.IsAbs(relPath) {
		return "", fmt.Errorf("action script %q must be relative to action directory %s", relPath, actionDir)
	}
	cleanDir := filepath.Clean(actionDir)
	cleanPath := filepath.Clean(filepath.Join(cleanDir, relPath))
	if !strings.HasPrefix(cleanPath, cleanDir+string(filepath.Separator)) && cleanPath != cleanDir {
		return "", fmt.Errorf("action script %q escapes action directory %s", relPath, actionDir)
	}
	if err := verifyContainedPath(cleanDir, cleanPath); err != nil {
		return "", fmt.Errorf("action script %q escapes action directory %s: %w", relPath, actionDir, err)
	}
	return cleanPath, nil
}

func (c *Coordinator) executeSinglePostHook(ctx context.Context, jobID string, hook PostStepHook, nodePath string, stepLogger *StepLogger, jobMasker *SecretMasker) error {
	if hook.ContainerJob {
		return errors.New("host-side Node action post-hook execution is not permitted inside container jobs")
	}
	postEnv := make(map[string]string, len(hook.Env)+len(hook.State)+10)
	for k, v := range hook.Env {
		postEnv[k] = v
	}

	for k, v := range hook.State {
		upperKey := "STATE_" + strings.ToUpper(strings.ReplaceAll(k, " ", "_"))
		postEnv[upperKey] = v
		if _, exists := postEnv["STATE_"+k]; !exists {
			postEnv["STATE_"+k] = v
		}
	}

	scriptPath := hook.PostScript
	if hook.ActionDir != "" {
		resolved, err := resolveActionScriptPath(hook.ActionDir, scriptPath)
		if err != nil {
			return fmt.Errorf("invalid post hook script path: %w", err)
		}
		scriptPath = resolved
	}

	workspaceDir := postEnv["GITHUB_WORKSPACE"]
	if workspaceDir == "" {
		workspaceDir = hook.ActionDir
	}
	tempDir := postEnv["RUNNER_TEMP"]
	toolCacheDir := postEnv["RUNNER_TOOL_CACHE"]

	actCtx := &action.ActionContext{
		StepID:       hook.StepID,
		ActionDir:    hook.ActionDir,
		Inputs:       hook.Inputs,
		Env:          postEnv,
		WorkspaceDir: workspaceDir,
		TempDir:      tempDir,
		ToolCacheDir: toolCacheDir,
	}

	if hook.ActionDir != "" {
		if manifest, err := action.ParseManifestFile(hook.ActionDir); err == nil {
			if manifest.Inputs != nil && hook.Context != nil {
				for name, inputDef := range manifest.Inputs {
					if strings.Contains(inputDef.Default, "${{") {
						inputDef.Default = evaluateExpression(inputDef.Default, hook.Context)
						manifest.Inputs[name] = inputDef
					}
				}
			}
			actCtx.Manifest = manifest
		}
	}

	if tempDir != "" {
		safeStepID := driver.SanitizeFileComponent(hook.StepID, "step")
		if sf, err := os.CreateTemp(tempDir, fmt.Sprintf("post_state_%s_*.txt", safeStepID)); err == nil {
			actCtx.StatePath = sf.Name()
			_ = sf.Close()
			defer func() { _ = os.Remove(actCtx.StatePath) }()
		}
		if of, err := os.CreateTemp(tempDir, fmt.Sprintf("post_out_%s_*.txt", safeStepID)); err == nil {
			actCtx.OutputFilePath = of.Name()
			_ = of.Close()
			defer func() { _ = os.Remove(actCtx.OutputFilePath) }()
		}
		if ef, err := os.CreateTemp(tempDir, fmt.Sprintf("post_env_%s_*.txt", safeStepID)); err == nil {
			actCtx.EnvFilePath = ef.Name()
			_ = ef.Close()
			defer func() { _ = os.Remove(actCtx.EnvFilePath) }()
		}
		if pf, err := os.CreateTemp(tempDir, fmt.Sprintf("post_path_%s_*.txt", safeStepID)); err == nil {
			actCtx.PathFilePath = pf.Name()
			_ = pf.Close()
			defer func() { _ = os.Remove(actCtx.PathFilePath) }()
		}
	}

	c.mu.RLock()
	stdout := c.stdout
	stderr := c.stderr
	c.mu.RUnlock()
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	stepDisplayName := hook.StepName
	if stepDisplayName == "" {
		stepDisplayName = hook.StepID
	}
	stepDisplayName = "Post " + stepDisplayName

	if jobMasker == nil {
		if stepLogger != nil {
			jobMasker = stepLogger.Masker()
		} else {
			jobMasker = NewSecretMasker()
		}
	}

	var stepOutWriter *StepWriter
	var stepErrWriter *StepWriter

	if stepLogger != nil {
		stepLogger.LogStepStart(stepDisplayName, fmt.Sprintf("Post action %s", hook.PostScript))
		stepOutWriter = stepLogger.NewWriter("stdout")
		stepErrWriter = stepLogger.NewWriter("stderr")
		stepOutWriter.WithCallback(func(line string) {
			c.NotifyJobStepLog(jobID, hook.StepID, line)
		})
		stepErrWriter.WithCallback(func(line string) {
			c.NotifyJobStepLog(jobID, hook.StepID, line)
		})
		stdout = stepOutWriter
		stderr = stepErrWriter
	} else {
		rawOut := stdout
		rawErr := stderr
		var outMu sync.Mutex
		lineOutWriter := NewLineWriter(func(line string) {
			outMu.Lock()
			_, _ = fmt.Fprintln(rawOut, line)
			outMu.Unlock()
			c.NotifyJobStepLog(jobID, hook.StepID, line)
		}).WithMasker(jobMasker)
		lineErrWriter := NewLineWriter(func(line string) {
			outMu.Lock()
			_, _ = fmt.Fprintln(rawErr, line)
			outMu.Unlock()
			c.NotifyJobStepLog(jobID, hook.StepID, line)
		}).WithMasker(jobMasker)
		stdout = lineOutWriter
		stderr = lineErrWriter
		stepOutWriter = lineOutWriter
		stepErrWriter = lineErrWriter
	}

	startTime := time.Now()
	execErr := action.ExecuteNodeAction(ctx, nodePath, scriptPath, actCtx, stdout, stderr)
	if stepOutWriter != nil {
		stepOutWriter.Flush()
	}
	if stepErrWriter != nil {
		stepErrWriter.Flush()
	}
	duration := time.Since(startTime)
	success := execErr == nil
	if stepLogger != nil {
		stepLogger.LogStepEnd(stepDisplayName, success, duration)
	}

	if execErr != nil {
		errMsg := fmt.Sprintf("Error executing post step %s: %v", hook.StepID, execErr)
		if jobMasker != nil {
			errMsg = jobMasker.Mask(errMsg)
		}
		c.NotifyJobStepLog(jobID, hook.StepID, errMsg)
		return execErr
	}
	return nil
}

// JobDirName is the name of a job's folder inside the work folder.
func JobDirName(jobName, jobID string) string {
	if jobName == "" {
		jobName = jobID
	}
	if jobName == "" {
		jobName = "workspace"
	}
	name := sanitizeJobDirComponent(jobName)
	id := sanitizeJobDirComponent(jobID)
	suffix := id
	if len(suffix) > 16 {
		sum := sha256.Sum256([]byte(jobID))
		suffix = hex.EncodeToString(sum[:4])
	}
	if suffix != "" && name != id && !strings.HasSuffix(name, suffix) {
		return name + "-" + suffix
	}
	return name
}

// sanitizeJobDirComponent converts an arbitrary job name or ID into a safe single path segment.
func sanitizeJobDirComponent(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	res := strings.Trim(b.String(), "._-")
	for strings.Contains(res, "..") {
		res = strings.ReplaceAll(res, "..", ".")
	}
	res = strings.Trim(res, "._-")
	if len(res) > 64 {
		res = strings.TrimRight(res[:64], "._-")
	}
	if res == "" || res == "." || res == ".." {
		return "job"
	}
	return res
}

type stepCommandFiles struct {
	envPath      string
	outputPath   string
	pathFilePath string
	statePath    string
}

func (f stepCommandFiles) cleanup() {
	if f.envPath != "" {
		_ = os.Remove(f.envPath)
	}
	if f.outputPath != "" {
		_ = os.Remove(f.outputPath)
	}
	if f.pathFilePath != "" {
		_ = os.Remove(f.pathFilePath)
	}
	if f.statePath != "" {
		_ = os.Remove(f.statePath)
	}
}

func createStepCommandFiles(runnerTemp, stepID string) (stepCommandFiles, error) {
	safeStepID := driver.SanitizeFileComponent(stepID, "step")
	var files stepCommandFiles

	create := func(prefix, label string) (string, error) {
		f, err := os.CreateTemp(runnerTemp, fmt.Sprintf("%s_%s_*.txt", prefix, safeStepID))
		if err != nil {
			return "", fmt.Errorf("create %s file: %w", label, err)
		}
		name := f.Name()
		_ = f.Close()
		return name, nil
	}

	var err error
	if files.envPath, err = create("env", "GITHUB_ENV"); err != nil {
		return stepCommandFiles{}, err
	}
	if files.outputPath, err = create("output", "GITHUB_OUTPUT"); err != nil {
		files.cleanup()
		return stepCommandFiles{}, err
	}
	if files.pathFilePath, err = create("path", "GITHUB_PATH"); err != nil {
		files.cleanup()
		return stepCommandFiles{}, err
	}
	if files.statePath, err = create("state", "GITHUB_STATE"); err != nil {
		files.cleanup()
		return stepCommandFiles{}, err
	}
	return files, nil
}

func snapshotPostHookContext(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		switch k {
		case "env", "inputs":
			if m, ok := v.(map[string]string); ok {
				cp := make(map[string]string, len(m))
				for mk, mv := range m {
					cp[mk] = mv
				}
				dst[k] = cp
				continue
			}
			if m, ok := v.(map[string]any); ok {
				cp := make(map[string]any, len(m))
				for mk, mv := range m {
					cp[mk] = mv
				}
				dst[k] = cp
				continue
			}
		case "steps":
			if m, ok := v.(map[string]any); ok {
				cp := make(map[string]any, len(m))
				for mk, mv := range m {
					cp[mk] = mv
				}
				dst[k] = cp
				continue
			}
		}
		dst[k] = v
	}
	return dst
}

// ResolveControlToken returns the job-scoped control-plane token from job if present,
// falling back to brokerToken when the job specification carries no token.
func ResolveControlToken(job *protocol.JobSpecification, brokerToken string) string {
	if tok := resolveJobEnvToken(job); tok != "" {
		return tok
	}
	return brokerToken
}

func resolveJobEnvToken(job *protocol.JobSpecification) string {
	if job == nil {
		return ""
	}
	if strings.TrimSpace(job.JobToken) != "" {
		return job.JobToken
	}
	if job.Variables != nil {
		if jt := job.Variables["system.accessToken"]; strings.TrimSpace(jt) != "" {
			return jt
		}
		if jt := job.Variables["ACTIONS_RUNTIME_TOKEN"]; strings.TrimSpace(jt) != "" {
			return jt
		}
	}
	return ""
}

func hydrateJobEnvironment(
	job *protocol.JobSpecification,
	baseWorkDir, jobWorkspace, runnerTemp, runnerToolCache, runServiceURL, defaultRepo, runnerName, workflowName string,
) (map[string]string, map[string]any, string) {
	cumulativeEnv := make(map[string]string)
	if hostPath := os.Getenv("PATH"); hostPath != "" {
		cumulativeEnv["PATH"] = hostPath
	}
	homeDir := os.Getenv("HOME")
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	standardToolDirs := []string{
		"/opt/homebrew/bin",
		"/opt/homebrew/sbin",
		"/usr/local/bin",
	}
	if homeDir != "" {
		standardToolDirs = append(standardToolDirs,
			filepath.Join(homeDir, ".cargo", "bin"),
			filepath.Join(homeDir, ".bun", "bin"),
			filepath.Join(homeDir, ".local", "bin"),
			filepath.Join(homeDir, ".local", "share", "fnm", "aliases", "default", "bin"),
			filepath.Join(homeDir, ".fnm", "current", "bin"),
		)
	}
	currentPath := cumulativeEnv["PATH"]
	for _, p := range standardToolDirs {
		if _, err := os.Stat(p); err == nil {
			if !strings.Contains(":"+currentPath+":", ":"+p+":") {
				currentPath = p + ":" + currentPath
			}
		}
	}
	cumulativeEnv["PATH"] = currentPath

	if job.Variables != nil {
		for k, v := range job.Variables {
			cumulativeEnv[k] = v
			lowerK := strings.ToLower(k)
			if strings.HasPrefix(lowerK, "system.github.") {
				sub := lowerK[len("system.github."):]
				switch sub {
				case "runid":
					sub = "run_id"
				case "runnumber":
					sub = "run_number"
				case "runattempt":
					sub = "run_attempt"
				}
				upperKey := "GITHUB_" + strings.ToUpper(sub)
				if cumulativeEnv[upperKey] == "" {
					cumulativeEnv[upperKey] = v
				}
			} else if strings.HasPrefix(lowerK, "system.") {
				sub := lowerK[len("system."):]
				switch sub {
				case "runid", "run_id":
					if cumulativeEnv["GITHUB_RUN_ID"] == "" {
						cumulativeEnv["GITHUB_RUN_ID"] = v
					}
				case "runnumber", "run_number":
					if cumulativeEnv["GITHUB_RUN_NUMBER"] == "" {
						cumulativeEnv["GITHUB_RUN_NUMBER"] = v
					}
				case "runattempt", "run_attempt":
					if cumulativeEnv["GITHUB_RUN_ATTEMPT"] == "" {
						cumulativeEnv["GITHUB_RUN_ATTEMPT"] = v
					}
				}
			}
		}
	}

	if cumulativeEnv["GITHUB_REPOSITORY"] == "" && defaultRepo != "" {
		cumulativeEnv["GITHUB_REPOSITORY"] = defaultRepo
	}
	if cumulativeEnv["GITHUB_EVENT_NAME"] == "" {
		cumulativeEnv["GITHUB_EVENT_NAME"] = "workflow_dispatch"
	}

	jobEnvToken := resolveJobEnvToken(job)
	if cumulativeEnv["GITHUB_TOKEN"] == "" && jobEnvToken != "" {
		cumulativeEnv["GITHUB_TOKEN"] = jobEnvToken
	}

	for _, ep := range job.Endpoints {
		if strings.EqualFold(ep.Name, "SystemVssConnection") || strings.EqualFold(ep.Type, "SystemVssConnection") {
			if ep.URL != "" && cumulativeEnv["ACTIONS_RUNTIME_URL"] == "" {
				cumulativeEnv["ACTIONS_RUNTIME_URL"] = strings.TrimRight(ep.URL, "/") + "/"
			}
			if ep.Authorization != nil && ep.Authorization.Parameters != nil {
				for _, paramKey := range []string{"AccessToken", "accesstoken", "Token", "token"} {
					if tok, ok := ep.Authorization.Parameters[paramKey]; ok && tok != "" {
						if cumulativeEnv["ACTIONS_RUNTIME_TOKEN"] == "" {
							cumulativeEnv["ACTIONS_RUNTIME_TOKEN"] = tok
						}
						break
					}
				}
			}
		}
		for k, v := range ep.Data {
			if strings.EqualFold(k, "ResultsServiceUrl") && v != "" {
				cumulativeEnv["ACTIONS_RESULTS_URL"] = v
			} else if strings.EqualFold(k, "CacheServerUrl") && v != "" {
				cumulativeEnv["ACTIONS_CACHE_URL"] = v
			} else if strings.EqualFold(k, "GenerateIdTokenUrl") && v != "" {
				cumulativeEnv["ACTIONS_ID_TOKEN_REQUEST_URL"] = v
			}
		}
	}

	if cumulativeEnv["ACTIONS_RUNTIME_TOKEN"] == "" && jobEnvToken != "" {
		cumulativeEnv["ACTIONS_RUNTIME_TOKEN"] = jobEnvToken
	}
	if cumulativeEnv["ACTIONS_RUNTIME_URL"] == "" && strings.TrimSpace(runServiceURL) != "" {
		cumulativeEnv["ACTIONS_RUNTIME_URL"] = strings.TrimRight(strings.TrimSpace(runServiceURL), "/") + "/"
	}
	if cumulativeEnv["ACTIONS_CACHE_URL"] == "" && cumulativeEnv["ACTIONS_RUNTIME_URL"] != "" {
		cumulativeEnv["ACTIONS_CACHE_URL"] = cumulativeEnv["ACTIONS_RUNTIME_URL"]
	}

	var parsedContext map[string]any
	if job.ContextData != nil {
		if m, ok := parseContextData(job.ContextData).(map[string]any); ok {
			parsedContext = m
		}
	}
	if parsedContext == nil {
		parsedContext = make(map[string]any)
	}
	ghCtx, _ := parsedContext["github"].(map[string]any)
	if ghCtx == nil {
		ghCtx = make(map[string]any)
		parsedContext["github"] = ghCtx
	}
	githubEnvPairs := []struct {
		ctxKey string
		envKey string
	}{
		{"token", "GITHUB_TOKEN"},
		{"sha", "GITHUB_SHA"},
		{"ref", "GITHUB_REF"},
		{"ref_name", "GITHUB_REF_NAME"},
		{"ref_type", "GITHUB_REF_TYPE"},
		{"repository", "GITHUB_REPOSITORY"},
		{"repository_owner", "GITHUB_REPOSITORY_OWNER"},
		{"event_name", "GITHUB_EVENT_NAME"},
		{"server_url", "GITHUB_SERVER_URL"},
		{"api_url", "GITHUB_API_URL"},
		{"graphql_url", "GITHUB_GRAPHQL_URL"},
		{"run_id", "GITHUB_RUN_ID"},
		{"run_number", "GITHUB_RUN_NUMBER"},
		{"run_attempt", "GITHUB_RUN_ATTEMPT"},
		{"actor", "GITHUB_ACTOR"},
		{"workflow", "GITHUB_WORKFLOW"},
		{"workflow_ref", "GITHUB_WORKFLOW_REF"},
		{"job", "GITHUB_JOB"},
	}
	for _, pair := range githubEnvPairs {
		if ghCtx[pair.ctxKey] == nil && cumulativeEnv[pair.envKey] != "" {
			ghCtx[pair.ctxKey] = cumulativeEnv[pair.envKey]
		}
		if cumulativeEnv[pair.envKey] == "" && ghCtx[pair.ctxKey] != nil {
			cumulativeEnv[pair.envKey] = fmt.Sprint(ghCtx[pair.ctxKey])
		}
	}

	if cumulativeEnv["GITHUB_SERVER_URL"] == "" {
		cumulativeEnv["GITHUB_SERVER_URL"] = "https://github.com"
	}
	if cumulativeEnv["GITHUB_API_URL"] == "" {
		cumulativeEnv["GITHUB_API_URL"] = "https://api.github.com"
	}
	if cumulativeEnv["GITHUB_GRAPHQL_URL"] == "" {
		cumulativeEnv["GITHUB_GRAPHQL_URL"] = "https://api.github.com/graphql"
	}
	if ghCtx["server_url"] == nil {
		ghCtx["server_url"] = cumulativeEnv["GITHUB_SERVER_URL"]
	}
	if ghCtx["api_url"] == nil {
		ghCtx["api_url"] = cumulativeEnv["GITHUB_API_URL"]
	}
	if ghCtx["graphql_url"] == nil {
		ghCtx["graphql_url"] = cumulativeEnv["GITHUB_GRAPHQL_URL"]
	}

	if cumulativeEnv["ACTIONS_RESULTS_URL"] == "" {
		serverURL := cumulativeEnv["GITHUB_SERVER_URL"]
		if serverURL == "" || serverURL == "https://github.com" {
			cumulativeEnv["ACTIONS_RESULTS_URL"] = "https://results-receiver.actions.githubusercontent.com/"
		} else if cumulativeEnv["ACTIONS_RUNTIME_URL"] != "" {
			cumulativeEnv["ACTIONS_RESULTS_URL"] = cumulativeEnv["ACTIONS_RUNTIME_URL"]
		}
	}
	if runnerName == "" {
		runnerName = "actr"
	}
	if job.Variables != nil {
		if rn, ok := job.Variables["RUNNER_NAME"]; ok && rn != "" {
			runnerName = rn
		}
	}

	cumulativeEnv["RUNNER_NAME"] = runnerName
	cumulativeEnv["RUNNER_OS"] = platform.RunnerOS()
	cumulativeEnv["RUNNER_ARCH"] = platform.RunnerArch()
	cumulativeEnv["RUNNER_WORKSPACE"] = baseWorkDir
	cumulativeEnv["RUNNER_TEMP"] = runnerTemp
	cumulativeEnv["RUNNER_TOOL_CACHE"] = runnerToolCache
	cumulativeEnv["AGENT_TOOLSDIRECTORY"] = runnerToolCache
	cumulativeEnv["RUNNER_ENVIRONMENT"] = "self-hosted"
	if u := os.Getenv("USER"); u != "" {
		cumulativeEnv["RUNNER_USER"] = u
	}
	cumulativeEnv["GITHUB_WORKSPACE"] = jobWorkspace
	cumulativeEnv["CI"] = "true"
	cumulativeEnv["GITHUB_ACTIONS"] = "true"
	if cumulativeEnv["GIT_TERMINAL_PROMPT"] == "" {
		cumulativeEnv["GIT_TERMINAL_PROMPT"] = "0"
	}
	if cumulativeEnv["GCM_INTERACTIVE"] == "" {
		cumulativeEnv["GCM_INTERACTIVE"] = "never"
	}
	if cumulativeEnv["DEBIAN_FRONTEND"] == "" {
		cumulativeEnv["DEBIAN_FRONTEND"] = "noninteractive"
	}
	if job.JobName != "" {
		cumulativeEnv["GITHUB_JOB"] = job.JobName
	} else if job.JobID != "" {
		cumulativeEnv["GITHUB_JOB"] = job.JobID
	}

	runnerCtx, _ := parsedContext["runner"].(map[string]any)
	if runnerCtx == nil {
		runnerCtx = make(map[string]any)
		parsedContext["runner"] = runnerCtx
	}
	runnerCtx["name"] = runnerName
	runnerCtx["os"] = platform.RunnerOS()
	runnerCtx["arch"] = platform.RunnerArch()
	runnerCtx["temp"] = runnerTemp
	runnerCtx["workspace"] = baseWorkDir
	runnerCtx["tool_cache"] = runnerToolCache
	runnerCtx["environment"] = "self-hosted"

	if ghCtx["workspace"] == nil {
		ghCtx["workspace"] = jobWorkspace
	}
	if ghCtx["run_id"] == nil && cumulativeEnv["GITHUB_RUN_ID"] != "" {
		ghCtx["run_id"] = cumulativeEnv["GITHUB_RUN_ID"]
	}

	if job.Environment != nil {
		for k, v := range job.Environment {
			if isForbiddenEnvKey(k) {
				continue
			}
			cumulativeEnv[k] = evaluateValue(v, parsedContext)
		}
	}
	parsedContext["env"] = cumulativeEnv

	if workflowName == "" && job.Variables != nil {
		workflowName = job.Variables["GITHUB_WORKFLOW"]
	}
	return cumulativeEnv, parsedContext, workflowName
}

// isolatedCacheVars names the variables that point a tool at the folder of one cache kind.
var isolatedCacheVars = []struct {
	kind  string
	names []string
}{
	{config.CacheKindGoBuild, []string{"GOCACHE"}},
	{config.CacheKindGoMod, []string{"GOMODCACHE"}},
	{config.CacheKindNPM, []string{"npm_config_cache"}},
	// shortcut: npm 11 and 12 print one warning about npm_config_store_dir; drop that name when pnpm 10 is no longer used
	{config.CacheKindPNPM, []string{"npm_config_store_dir", "pnpm_config_store_dir"}},
}

func (c *Coordinator) applyIsolatedCaches(d driver.Driver, job *protocol.JobSpecification, env map[string]string) {
	c.mu.RLock()
	load := c.cacheCfg
	c.mu.RUnlock()

	if load == nil || d == nil || !strings.EqualFold(d.Name(), "host") {
		return
	}
	if job != nil && job.Container != nil {
		return
	}
	cacheCfg, err := load()
	if err != nil {
		logger.Warn("cache settings not readable, job runs without own caches", "error", err)
		return
	}
	if !cacheCfg.Isolate {
		return
	}

	for _, entry := range isolatedCacheVars {
		if !cacheCfg.HasKind(entry.kind) || setsAnyVar(env, entry.names) {
			continue
		}
		dir := cacheCfg.KindDir(entry.kind)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			logger.Warn("cache folder not created, job runs without it", "kind", entry.kind, "error", err)
			continue
		}
		for _, name := range entry.names {
			env[name] = dir
		}
	}
}

// setsAnyVar ignores case: npm and pnpm also read the upper case names.
func setsAnyVar(env map[string]string, names []string) bool {
	for key := range env {
		if slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, key) }) {
			return true
		}
	}
	return false
}

func (c *Coordinator) startLeaseRenewal(
	ctx context.Context,
	job *protocol.JobSpecification,
	jobID, runServiceURL, token string,
	renewInterval time.Duration,
	cancelExec context.CancelFunc,
) func() {
	if c.runClient == nil || strings.TrimSpace(runServiceURL) == "" || strings.TrimSpace(job.PlanID) == "" || strings.TrimSpace(job.JobID) == "" {
		return func() {}
	}
	// Cleanup steps and post hooks run after a cancel, and GitHub must keep the job open for them.
	renewCtx, cancelRenew := context.WithCancel(context.WithoutCancel(ctx))
	var renewWg sync.WaitGroup
	renewWg.Add(1)
	go func() {
		defer renewWg.Done()
		ticker := time.NewTicker(renewInterval)
		defer ticker.Stop()
		consecutiveUnauthorized := 0
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ticker.C:
				reqCtx, reqCancel := context.WithTimeout(renewCtx, 30*time.Second)
				_, renewErr := c.runClient.RenewJob(reqCtx, runServiceURL, job.PlanID, job.JobID, token)
				reqCancel()
				if renewErr == nil {
					consecutiveUnauthorized = 0
					continue
				}
				if protocol.IsJobCancelledOrGoneError(renewErr) {
					c.NotifyJobStepLog(jobID, "", fmt.Sprintf("::warning::Job lease lost or cancelled on server (%v); cancelling execution", renewErr))
					cancelExec()
					return
				}
				if protocol.IsUnauthorizedError(renewErr) {
					consecutiveUnauthorized++
					if consecutiveUnauthorized >= 3 {
						c.NotifyJobStepLog(jobID, "", fmt.Sprintf("::warning::Job lease authorization rejected repeatedly (%v); cancelling execution", renewErr))
						cancelExec()
						return
					}
				} else {
					consecutiveUnauthorized = 0
				}
			}
		}
	}()
	return func() {
		cancelRenew()
		renewWg.Wait()
	}
}

func (c *Coordinator) ingestStepCommandFiles(
	files stepCommandFiles,
	jobID, stepID, contextName string,
	cumulativeEnv, outputs map[string]string,
	parsedContext map[string]any,
	jobMasker *SecretMasker,
) error {
	if err := IngestEnvFile(files.envPath, cumulativeEnv); err != nil {
		return err
	}

	newOutputs, err := ParseEnvAndOutputFile(files.outputPath)
	if err != nil {
		return err
	}
	stepOutputsMap := make(map[string]any, len(newOutputs))
	for k, v := range newOutputs {
		stepOutputsMap[k] = v
		// Outputs are sent to GitHub. Its own runner leaves out what contains a secret, too.
		if jobMasker != nil && jobMasker.Mask(v) != v {
			c.logSecurityNotice(jobID, stepID, "Skip output '"+k+"' since it may contain a secret.")
			continue
		}
		outputs[k] = v
	}
	stepsMap, ok := parsedContext["steps"].(map[string]any)
	if !ok {
		stepsMap = make(map[string]any)
		parsedContext["steps"] = stepsMap
	}
	stepsMap[stepID] = map[string]any{"outputs": stepOutputsMap}
	if contextName != "" {
		stepsMap[contextName] = map[string]any{"outputs": stepOutputsMap}
	}

	pathKey := "PATH"
	for k := range cumulativeEnv {
		if strings.EqualFold(k, "PATH") {
			pathKey = k
			break
		}
	}
	updatedPath, err := IngestPathFile(files.pathFilePath, cumulativeEnv[pathKey])
	if err != nil {
		return err
	}
	cumulativeEnv[pathKey] = updatedPath
	return nil
}
