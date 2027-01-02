package main

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/adrijshikhar/actr/internal/power"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/adrijshikhar/actr/internal/runnerlog"
	"github.com/adrijshikhar/actr/internal/supervisor"
)

type runLoopDeps struct {
	cfg        *config.RunnerConfig
	cfgDir     string
	token      string
	once       bool
	broker     BrokerClient
	runService RunServiceClient
	coord      JobCoordinator
	powerMgr   *power.Manager
	events     *runnerlog.Recorder
	gate       *supervisor.Gate
}

type jobResult struct {
	id       string
	executed bool
	err      error
}

// runJobLoop polls for jobs, also while one runs, until ctx ends or, with once, after one job.
// It returns only when no job runs.
func runJobLoop(ctx context.Context, deps runLoopDeps) error {
	cfg, brokerClient, gate, runnerEvents := deps.cfg, deps.broker, deps.gate, deps.events

	// One job at a time.
	slots, err := supervisor.NewResourceManager(1)
	if err != nil {
		return err
	}
	cancels := engine.NewJobCancels()

	jobCtx, interruptJob := engine.WithDaemonJobContext(ctx)
	stopInterrupt := context.AfterFunc(ctx, func() { interruptJob(engine.ErrDaemonShutdown) })
	defer stopInterrupt()
	defer interruptJob(nil)

	sessionActive := true
	var (
		running  bool
		queue    []protocol.JobRequestReference // received while a job ran
		received = map[string]bool{}            // runner request IDs of jobs that have not ended
		done     = make(chan jobResult, 1)
	)
	defer func() {
		if running {
			<-done
		}
	}()

	// GitHub Actions broker requires runner protocol compatibility version (3.0.0),
	// not the internal application semver.
	runnerVersion := "3.0.0"
	osName := platform.RunnerOS()
	archName := platform.RunnerArch()

	token := deps.token
	refreshToken := func() {
		if bt, ok := brokerClient.(interface{ Token() string }); ok {
			if t := bt.Token(); t != "" {
				token = t
			}
		}
	}
	refreshToken()

	hasRunningJob := func() bool { return slots.ActiveCount() > 0 }
	status := func() (protocol.RunnerStatus, <-chan struct{}) {
		changed := slots.Changed()
		switch {
		case len(done) > 0: // take the result first
			return "", changed
		case gate.Held():
			if !hasRunningJob() {
				return "", changed
			}
			return protocol.StatusBusy, changed
		case !slots.HasCapacity():
			return protocol.StatusBusy, changed
		default:
			return protocol.StatusOnline, changed
		}
	}

	start := func(reqRef protocol.JobRequestReference) {
		if err := brokerClient.AcknowledgeMessage(ctx, reqRef.RunnerRequestID); err != nil {
			logger.Error("failed to acknowledge message", "error", err)
			runnerEvents.JobError(cfg.AgentName, err)
		}

		runServiceURL := reqRef.RunServiceURL
		if runServiceURL == "" {
			runServiceURL = cfg.ServerURL
		}
		refreshToken()

		// The last job sends its result just before it frees the slot, so this does not wait for long.
		permit, err := slots.Acquire(ctx)
		if err != nil {
			gate.Finish()
			return
		}
		running = true
		go func(token string) {
			executed, err := executeSingleTenantJob(jobCtx, deps.powerMgr, deps.runService, deps.coord, cancels,
				runServiceURL, reqRef, token, deps.once, runnerEvents, cfg.AgentName)
			done <- jobResult{reqRef.RunnerRequestID, executed, err}
			permit.Release() // before Finish, see Gate.TryEnterWhile
			gate.Finish()
		}(token)
	}

	var maintenance maintenanceSchedule
	for {
		select {
		case result := <-done:
			running = false
			delete(received, result.id)
			maintenance.jobDone()
			if ctx.Err() != nil {
				break
			}
			if deps.once {
				if result.err != nil {
					return result.err
				}
				if result.executed {
					logger.Info("once flag set; exiting after single job execution")
					return nil
				}
			}
		default:
		}

		if ctx.Err() != nil {
			logger.Info("shutting down runner daemon")
			return nil
		}

		if !running && len(queue) > 0 {
			start(queue[0])
			queue = queue[1:]
			continue
		}

		// No job runs and no poll waits here, so the clean-up needs no hold.
		if !running && maintenance.due(time.Now()) {
			// RunMaintenance logs its errors; none of them ends the daemon.
			_ = supervisor.RunMaintenance(ctx, deps.cfgDir, nil)
		}

		// Read before the gate, so that no change is missed while it refuses.
		changed := slots.Changed()
		if len(done) > 0 { // take the result first, also under a hold
			continue
		}
		if !gate.TryEnterWhile(hasRunningJob) {
			if err := gate.WaitOr(ctx, changed); err != nil {
				logger.Info("shutting down runner daemon")
				return nil
			}
			continue
		}
		msg, err := protocol.PollMessage(ctx, brokerClient, status, runnerVersion, osName, archName)

		var reqRef protocol.JobRequestReference
		isNewJob := false
		if err == nil && msg != nil && msg.IsJobRequest() {
			if msg.Body != "" {
				if err := json.Unmarshal([]byte(msg.Body), &reqRef); err != nil {
					logger.Warn("failed to parse job request reference from body", "error", err)
				}
			}
			if reqRef.RunnerRequestID == "" {
				reqRef.RunnerRequestID = strconv.FormatInt(msg.MessageID, 10)
			}
			// A repeated message is still one job; with once there is no second one.
			isNewJob = !received[reqRef.RunnerRequestID] && (!deps.once || len(received) == 0)
		}
		gate.Leave(isNewJob)

		if err != nil {
			if ctx.Err() != nil {
				logger.Info("shutting down runner daemon")
				return nil
			}
			if protocol.IsSessionInvalidError(err) {
				if sessionActive {
					logger.Warn("broker session invalidated; recreating broker session", "agentName", cfg.AgentName)
					runnerEvents.SessionClosed(cfg.AgentName)
					sessionActive = false
				}
				if sessErr := brokerClient.CreateSession(ctx, cfg.AgentName, cfg.AgentID, cfg.PoolID); sessErr != nil {
					logger.Error("failed to recreate broker session", "error", sessErr)
					runnerEvents.ConnectionError(cfg.AgentName, sessErr)
					select {
					case <-ctx.Done():
						return nil
					case <-time.After(2 * time.Second):
					}
				} else {
					runnerEvents.Connected(cfg.AgentName)
					sessionActive = true
					refreshToken()
				}
				continue
			}
			logger.Error("failed to get message", "error", err)
			runnerEvents.ConnectionError(cfg.AgentName, err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(1 * time.Second):
			}
			continue
		}

		if msg == nil {
			continue
		}

		if !msg.IsJobRequest() {
			if id, ok := msg.CancelledJobID(); ok && cancels.Cancel(id) {
				logger.Info("job cancelled by GitHub", "jobId", id)
			} else {
				logger.Debug("ignoring non-job message", "type", msg.MessageType, "id", msg.MessageID)
			}
			continue
		}

		if isNewJob {
			logger.Info("received job request message", "type", msg.MessageType, "id", msg.MessageID)
			received[reqRef.RunnerRequestID] = true
			queue = append(queue, reqRef)
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(protocol.RepeatedMessagePause):
		}
	}
}
