// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/store"
	"github.com/rs/zerolog/log"
)

// JobStatus is the lifecycle state of a scan job. Finished values match the session statuses.
type JobStatus string

// Job statuses.
const (
	JobRunning   JobStatus = "running"
	JobCompleted JobStatus = "completed"
	JobPartial   JobStatus = "partial"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
)

// Job event types.
const (
	EventJobStarted  = "started"
	EventSession     = "session"
	EventStage       = "stage"
	EventJobFinished = "finished"
)

const (
	// maxRetainedJobs bounds the jobs kept in memory for listing.
	maxRetainedJobs = 20
	// eventBuffer is each subscriber's channel size. A subscriber that falls behind loses
	// events instead of slowing the scan; the final job state is always available from GetScan.
	eventBuffer = 128
)

// ScanRequest is a scan started from the UI. It maps to the scan command's flags. File exports
// (Xlsx, Json, Csv) are off unless set, so UI scans do not write files.
type ScanRequest struct {
	ManagementGroups []string `json:"managementGroups,omitempty"`
	Subscriptions    []string `json:"subscriptions,omitempty"`
	ResourceGroups   []string `json:"resourceGroups,omitempty"`
	// Services limits the scan to scanner keys (see `azqr types`); empty scans everything.
	Services []string `json:"services,omitempty"`
	// Stages enables stages by name, or disables them with a '-' prefix.
	Stages []string `json:"stages,omitempty"`
	// StageParams are options in the form stage.key=value.
	StageParams []string `json:"stageParams,omitempty"`
	Plugins     []string `json:"plugins,omitempty"`
	FiltersFile string   `json:"filtersFile,omitempty"`
	// PluginOnly runs only the plugin stages (Plugins must be set).
	PluginOnly bool `json:"pluginOnly,omitempty"`
	// Name is an optional display name for the session; empty generates one.
	Name string `json:"name,omitempty"`
	Mask *bool  `json:"mask,omitempty"`
	Xlsx *bool  `json:"xlsx,omitempty"`
	JSON *bool  `json:"json,omitempty"`
	Csv  *bool  `json:"csv,omitempty"`
}

// StageProgress is the latest known state of one pipeline stage. It contains no resource data.
type StageProgress struct {
	Stage     string     `json:"stage"`
	Position  int        `json:"position"`
	Total     int        `json:"total"`
	Status    string     `json:"status"` // running, executed, skipped, failed
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
	Duration  int64      `json:"durationMs,omitempty"`
	Error     string     `json:"error,omitempty"`
}

// ScanJob is a snapshot of a scan started through Jobs.
type ScanJob struct {
	ID         string          `json:"id"`
	SessionID  string          `json:"sessionId,omitempty"`
	Kind       string          `json:"kind"`
	Status     JobStatus       `json:"status"`
	StartedAt  time.Time       `json:"startedAt"`
	FinishedAt *time.Time      `json:"finishedAt,omitempty"`
	Error      string          `json:"error,omitempty"`
	Stages     []StageProgress `json:"stages"`
}

// JobEvent is one change to a job. Job is the job state right after the change.
type JobEvent struct {
	Seq  int       `json:"seq"`
	Type string    `json:"type"`
	Time time.Time `json:"time"`
	Job  ScanJob   `json:"job"`
}

// Jobs starts, observes and cancels scans, and discovers the scopes a scan form can offer. At
// most one scan runs at a time because the scanner and plugin registries are process-global.
type Jobs interface {
	// StartScan validates req and starts a scan in the background. It returns ErrInvalidArgument
	// for bad parameters, ErrConflict while another scan is active, and ErrUnavailable when the
	// store is missing or Azure credentials are not usable.
	StartScan(req ScanRequest) (*ScanJob, error)
	// ListScans returns jobs newest first.
	ListScans() []ScanJob
	GetScan(id string) (*ScanJob, error)
	// CancelScan asks a running scan to stop; its session ends as cancelled. A finished job
	// yields ErrConflict.
	CancelScan(id string) error
	// SubscribeScan replays the job's events so far and then streams new ones. The channel is
	// closed once the job finishes (after the final event, unless the subscriber lagged) or
	// when cancel is called. Slow subscribers drop events rather than block the scan.
	SubscribeScan(id string) (events <-chan JobEvent, cancel func(), err error)
	// ListScopes lists the subscriptions and management groups the current credential can see.
	// Subscription IDs are masked unless the service is unmasked.
	ListScopes(ctx context.Context) (*ScopeList, error)
	// Close cancels the active scan and waits for it to finish.
	Close()
}

// ScanFunc runs the scan for the job manager; the default calls the Scanner's context-aware
// entry points. It exists so tests can run without Azure.
type ScanFunc func(ctx context.Context, sc *pipeline.Scanner, params *models.ScanParams, pluginOnly bool) (*findings.Summary, error)

// JobOptions configure Jobs.
type JobOptions struct {
	// Unmask turns subscription ID masking off in the scope list.
	Unmask bool
	// Version is recorded on the sessions the jobs create.
	Version string
	// Trigger is recorded as the trigger of the sessions the jobs create. Defaults to
	// store.SessionTriggerUI.
	Trigger store.SessionTrigger
	// Scan overrides how the scan runs (tests).
	Scan ScanFunc
	// Preflight overrides the credential check that precedes every scan (tests).
	Preflight func(ctx context.Context) error
	// Scopes overrides scope discovery (tests).
	Scopes ScopeSource
}

type scanJob struct {
	mu      sync.Mutex // guards info, events, subs, nextSeq
	info    ScanJob
	events  []JobEvent
	subs    map[chan JobEvent]struct{}
	nextSeq int
	cancel  context.CancelFunc
}

type jobManager struct {
	st   *store.Store
	opts JobOptions
	disc *scopeDiscovery

	mu     sync.Mutex // guards jobs, active and nextID
	jobs   []*scanJob // oldest first
	active *scanJob
	nextID int
	wg     sync.WaitGroup
}

// NewJobs returns the scan job manager over st (which the caller keeps ownership of).
func NewJobs(st *store.Store, opts JobOptions) Jobs {
	if opts.Scan == nil {
		opts.Scan = func(ctx context.Context, sc *pipeline.Scanner, params *models.ScanParams, pluginOnly bool) (*findings.Summary, error) {
			if pluginOnly {
				return sc.ScanPluginsWithContext(ctx, params)
			}
			return sc.ScanWithContext(ctx, params)
		}
	}
	if opts.Trigger == "" {
		opts.Trigger = store.SessionTriggerUI
	}
	if opts.Preflight == nil {
		opts.Preflight = checkCredentials
	}
	return &jobManager{st: st, opts: opts, disc: newScopeDiscovery(masker{on: !opts.Unmask}, opts.Scopes)}
}

func (m *jobManager) StartScan(req ScanRequest) (*ScanJob, error) {
	// The store is mandatory for MCP and UI jobs: scans are started here, waited on and then read
	// back from the store, so there is no useful unpersisted mode. Rejecting a nil store is
	// intentional; do not add an unpersisted fallback (issue #986 covers the CLI scan only).
	if m.st == nil {
		return nil, newError(ErrUnavailable, "session store unavailable")
	}

	subs, err := m.disc.resolveSubscriptions(req.Subscriptions)
	if err != nil {
		return nil, err
	}
	params, err := models.BuildScanParams(models.ScanArgs{
		ManagementGroups: req.ManagementGroups,
		Subscriptions:    subs,
		ResourceGroups:   req.ResourceGroups,
		Services:         req.Services,
		Stages:           req.Stages,
		StageParams:      req.StageParams,
		Plugins:          req.Plugins,
		FiltersFile:      req.FiltersFile,
		PluginOnly:       req.PluginOnly,
		SessionName:      req.Name,
		Mask:             req.Mask,
		Xlsx:             req.Xlsx,
		JSON:             req.JSON,
		Csv:              req.Csv,
	})
	if err != nil {
		return nil, &typedError{kind: ErrInvalidArgument, err: err}
	}
	kind := store.SessionKindScan
	if req.PluginOnly {
		kind = store.SessionKindPlugin
		if len(params.EnabledInternalPlugins) == 0 {
			return nil, newError(ErrInvalidArgument, "a plugin-only scan needs at least one plugin")
		}
	} else if err := params.Stages.ValidateGraphStageEnabled(); err != nil {
		return nil, &typedError{kind: ErrInvalidArgument, err: err}
	}

	m.mu.Lock()
	if m.active != nil {
		m.mu.Unlock()
		return nil, newError(ErrConflict, "a scan is already running")
	}
	m.nextID++
	ctx, cancel := context.WithCancel(context.Background())
	job := &scanJob{
		info: ScanJob{
			ID: fmt.Sprintf("scan-%d-%d", time.Now().Unix(), m.nextID), Kind: string(kind),
			Status: JobRunning, StartedAt: time.Now().UTC(), Stages: []StageProgress{},
		},
		subs:   map[chan JobEvent]struct{}{},
		cancel: cancel,
	}
	m.active = job
	m.mu.Unlock()

	// The slot stays reserved during the credential check so two starts cannot both pass it.
	pctx, pcancel := context.WithTimeout(ctx, preflightTimeout)
	err = m.opts.Preflight(pctx)
	pcancel()
	if err != nil {
		cancel()
		m.release(job)
		return nil, newError(ErrUnavailable, "Azure credentials are not available or have expired (sign in, for example with 'az login', and try again): %v", err)
	}

	if n, err := m.st.ReapStaleSessions(ctx, store.StaleSessionThreshold); err != nil {
		log.Warn().Err(err).Msg("service: reconciling stale sessions failed")
	} else if n > 0 {
		log.Info().Int("sessions", n).Msg("service: marked abandoned sessions as failed")
	}

	m.mu.Lock()
	m.jobs = append(m.jobs, job)
	m.trimLocked()
	m.mu.Unlock()
	job.publish(EventJobStarted)
	snapshot := job.snapshot()

	m.wg.Add(1)
	go m.run(ctx, job, kind, params)
	return &snapshot, nil
}

// release frees the active slot if job holds it.
func (m *jobManager) release(job *scanJob) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == job {
		m.active = nil
	}
}

// trimLocked drops the oldest jobs beyond maxRetainedJobs, never the active one.
func (m *jobManager) trimLocked() {
	for len(m.jobs) > maxRetainedJobs {
		if m.jobs[0] == m.active {
			return
		}
		m.jobs = m.jobs[1:]
	}
}

func (m *jobManager) run(ctx context.Context, job *scanJob, kind store.SessionKind, params *models.ScanParams) {
	defer m.wg.Done()
	defer job.cancel()

	var scanErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				scanErr = fmt.Errorf("scan panicked: %v", r)
			}
		}()
		_, scanErr = m.st.RunPersistedScanContext(ctx, kind, m.opts.Trigger, params, m.opts.Version,
			func(sc *pipeline.Scanner) (*findings.Summary, error) {
				sc.ProgressObservers = append(sc.ProgressObservers, &jobObserver{job: job})
				return m.opts.Scan(ctx, sc, params, kind == store.SessionKindPlugin)
			},
			func(s *store.Session) {
				job.mu.Lock()
				job.info.SessionID = s.ID
				job.mu.Unlock()
				job.publish(EventSession)
			},
		)
	}()

	// Free the slot before announcing the end so a client reacting to it can start again.
	status := m.finalStatus(ctx, job, scanErr)
	m.release(job)
	job.finish(status, scanErr)
}

// finalStatus mirrors the session's terminal status so the job and the stored session agree.
func (m *jobManager) finalStatus(ctx context.Context, job *scanJob, scanErr error) JobStatus {
	if scanErr == nil {
		return JobCompleted
	}
	if ctx.Err() != nil || errors.Is(scanErr, context.Canceled) {
		return JobCancelled
	}
	job.mu.Lock()
	sessionID := job.info.SessionID
	job.mu.Unlock()
	if sessionID != "" {
		if sess, err := m.st.GetSession(ctx, sessionID); err == nil && sess.Status != store.SessionStatusRunning {
			return JobStatus(sess.Status)
		}
	}
	return JobFailed
}

func (m *jobManager) find(id string) (*scanJob, error) {
	m.mu.Lock()
	jobs := append([]*scanJob(nil), m.jobs...)
	m.mu.Unlock()
	for _, j := range jobs {
		if j.snapshot().ID == id {
			return j, nil
		}
	}
	return nil, newError(ErrNotFound, "scan %q not found", id)
}

func (m *jobManager) ListScans() []ScanJob {
	m.mu.Lock()
	jobs := append([]*scanJob(nil), m.jobs...)
	m.mu.Unlock()
	out := make([]ScanJob, 0, len(jobs))
	for i := len(jobs) - 1; i >= 0; i-- {
		out = append(out, jobs[i].snapshot())
	}
	return out
}

func (m *jobManager) GetScan(id string) (*ScanJob, error) {
	j, err := m.find(id)
	if err != nil {
		return nil, err
	}
	s := j.snapshot()
	return &s, nil
}

func (m *jobManager) CancelScan(id string) error {
	j, err := m.find(id)
	if err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.info.Status != JobRunning {
		return newError(ErrConflict, "scan %q already finished", id)
	}
	j.cancel()
	return nil
}

func (m *jobManager) SubscribeScan(id string) (<-chan JobEvent, func(), error) {
	j, err := m.find(id)
	if err != nil {
		return nil, nil, err
	}
	ch := j.subscribe()
	return ch, func() { j.unsubscribe(ch) }, nil
}

func (m *jobManager) Close() {
	m.mu.Lock()
	active := m.active
	m.mu.Unlock()
	if active != nil {
		active.cancel()
	}
	m.wg.Wait()
}

func (j *scanJob) snapshot() ScanJob {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.snapshotLocked()
}

func (j *scanJob) snapshotLocked() ScanJob {
	s := j.info
	// A non-nil slice keeps the JSON "stages": [] (the API contract) instead of null.
	s.Stages = make([]StageProgress, len(j.info.Stages))
	copy(s.Stages, j.info.Stages)
	return s
}

// publish records an event and delivers it to subscribers without blocking.
func (j *scanJob) publish(eventType string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.publishLocked(eventType)
}

func (j *scanJob) publishLocked(eventType string) {
	j.nextSeq++
	ev := JobEvent{Seq: j.nextSeq, Type: eventType, Time: time.Now().UTC(), Job: j.snapshotLocked()}
	j.events = append(j.events, ev)
	for ch := range j.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// finish records the terminal state, sends the final event and closes every subscription.
func (j *scanJob) finish(status JobStatus, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := time.Now().UTC()
	j.info.Status = status
	j.info.FinishedAt = &now
	if err != nil {
		j.info.Error = err.Error()
	}
	j.publishLocked(EventJobFinished)
	for ch := range j.subs {
		close(ch)
	}
	j.subs = map[chan JobEvent]struct{}{}
}

func (j *scanJob) subscribe() chan JobEvent {
	j.mu.Lock()
	defer j.mu.Unlock()
	ch := make(chan JobEvent, eventBuffer)
	backlog := j.events
	if len(backlog) > eventBuffer {
		backlog = backlog[len(backlog)-eventBuffer:]
	}
	for _, ev := range backlog {
		ch <- ev
	}
	if j.info.Status != JobRunning {
		close(ch)
		return ch
	}
	j.subs[ch] = struct{}{}
	return ch
}

func (j *scanJob) unsubscribe(ch chan JobEvent) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, ok := j.subs[ch]; ok {
		delete(j.subs, ch)
		close(ch)
	}
}

// jobObserver turns pipeline stage events into job events. It is a StageProgressObserver only:
// the Recorder persists results, so no completion callback is needed here.
type jobObserver struct{ job *scanJob }

func (o *jobObserver) StageProgress(ev pipeline.StageEvent) {
	p := StageProgress{
		Stage: ev.Stage, Position: ev.Position, Total: ev.Total, Status: string(ev.Status),
		StartedAt: ev.StartedAt.UTC(), Duration: ev.Duration.Milliseconds(),
	}
	if !ev.EndedAt.IsZero() {
		end := ev.EndedAt.UTC()
		p.EndedAt = &end
	}
	if ev.Err != nil {
		p.Error = ev.Err.Error()
	}

	o.job.mu.Lock()
	defer o.job.mu.Unlock()
	stages := o.job.info.Stages
	if i := slices.IndexFunc(stages, func(s StageProgress) bool { return s.Position == p.Position }); i >= 0 {
		stages[i] = p
	} else {
		o.job.info.Stages = append(stages, p)
	}
	o.job.publishLocked(EventStage)
}
