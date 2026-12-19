// Package api serves the dashboard API: config, runs, samples, analysis, trends, overview, logs, findings, stats, tests, flaky tests and their quarantine, pull requests, graph, setup and alerting.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

// Discovery reports how repositories are discovered for a session and adds the discovered ones to a repository list.
type Discovery interface {
	Mode(sess *auth.Session) string
	WithDiscovered(r *http.Request, all []string, org string) []string
}

// Settings is the slice of the settings controller the dashboard API reads.
type Settings interface {
	CanFollow() bool
	Followed() []string
	LiveDashboard() (config.Dashboard, bool)
	PreferencesAvailable() bool
}

type deps struct {
	Hub           core.Hub
	Store         model.Store
	Source        model.Source
	Samples       model.SampleSource
	Branches      *model.BranchBook
	ExtraRepos    func() []string
	PRs           model.PRSource
	Workflows     model.WorkflowSource
	RateRemaining func() int
	Export        *export.Exporter
	GitHub        func(ctx context.Context) github.Status
	Identity      func(ctx context.Context, repo string) (name string, remaining *int)
	Logs          *logs.Service
	StoreLater    func(run model.Run, job model.Job, jl model.JobLog)
	Prices        func(ctx context.Context) (cost.Prices, int, error)
}

type opt struct {
	Mode        string
	Repos       []string
	Actions     *config.Config
	Auth        *auth.Auth
	Retention   *retention.Sweeper
	LocalUser   string
	LocalRuns   bool
	OIDCEnabled bool
	IngestToken string
	AI          core.AIOptions
	Org         string
}

// Config carries the collaborators of Handlers; Hub is required.
type Config struct {
	G             *guard.Guard
	Live          func(r *http.Request) (*auth.Session, bool)
	Discovery     Discovery
	Settings      Settings
	Repos         httpx.Allowlist
	Cache         *memo.Set
	Log           *slog.Logger
	Now           func() time.Time
	Hub           core.Hub
	Store         model.Store
	Source        model.Source
	Samples       model.SampleSource
	Branches      *model.BranchBook
	ExtraRepos    func() []string
	PRs           model.PRSource
	Workflows     model.WorkflowSource
	RateRemaining func() int
	Export        *export.Exporter
	GitHub        func(ctx context.Context) github.Status
	Identity      func(ctx context.Context, repo string) (name string, remaining *int)
	Logs          *logs.Service
	StoreLater    func(run model.Run, job model.Job, jl model.JobLog)
	Prices        func(ctx context.Context) (cost.Prices, int, error)
	Mode          string
	OptRepos      []string
	Actions       *config.Config
	Auth          *auth.Auth
	Retention     *retention.Sweeper
	LocalUser     string
	LocalRuns     bool
	OIDCEnabled   bool
	OIDC          RunVerifier
	IngestToken   string
	AI            core.AIOptions
	Org           string
}

// Handlers are the dashboard endpoints: reads, and the audited quarantine of flaky tests.
type Handlers struct {
	G         *guard.Guard
	deps      deps
	opt       opt
	repos     httpx.Allowlist
	cache     *memo.Set
	log       *slog.Logger
	now       func() time.Time
	live      func(r *http.Request) (*auth.Session, bool)
	discovery Discovery
	settings  Settings
	oidc      RunVerifier
	timings   *httpx.Limiter
}

// New builds Handlers from cfg.
func New(cfg Config) *Handlers {
	return &Handlers{
		G: cfg.G,
		deps: deps{
			Hub: cfg.Hub, Store: cfg.Store, Source: cfg.Source, Samples: cfg.Samples, Branches: cfg.Branches,
			ExtraRepos: cfg.ExtraRepos, PRs: cfg.PRs, Workflows: cfg.Workflows, RateRemaining: cfg.RateRemaining,
			Export: cfg.Export, GitHub: cfg.GitHub, Identity: cfg.Identity, Logs: cfg.Logs, StoreLater: cfg.StoreLater,
			Prices: cfg.Prices,
		},
		opt: opt{
			Mode: cfg.Mode, Repos: cfg.OptRepos, Actions: cfg.Actions, Auth: cfg.Auth, Retention: cfg.Retention,
			LocalUser: cfg.LocalUser, LocalRuns: cfg.LocalRuns, OIDCEnabled: cfg.OIDCEnabled, IngestToken: cfg.IngestToken, AI: cfg.AI, Org: cfg.Org,
		},
		repos:     cfg.Repos,
		cache:     cfg.Cache,
		log:       cfg.Log,
		now:       cfg.Now,
		live:      cfg.Live,
		discovery: cfg.Discovery,
		settings:  cfg.Settings,
		oidc:      cfg.OIDC,
		timings:   httpx.NewLimiter(1, 10, cfg.Now),
	}
}

// Mount registers the dashboard read routes in their fixed order.
func (s *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("GET /api/config", s.Config)
	mux.HandleFunc("GET /api/alerting", s.Alerting)
	mux.HandleFunc("GET /api/runs", s.Runs)
	mux.HandleFunc("GET /api/run", s.Run)
	mux.HandleFunc("GET /api/run/samples", s.Samples)
	mux.HandleFunc("GET /api/run/analysis", s.Analysis)
	mux.HandleFunc("GET /api/run/logs", s.Logs)
	mux.HandleFunc("GET /api/run/diagnosis", s.Diagnosis)
	mux.HandleFunc("GET /api/trends", s.Trends)
	mux.HandleFunc("GET /api/overview", s.Overview)
	mux.HandleFunc("GET /api/setup", s.Setup)
	mux.HandleFunc("GET /api/logs", s.LogSearch)
	mux.HandleFunc("GET /api/findings", s.Findings)
	mux.HandleFunc("GET /api/stats", s.Stats)
	mux.HandleFunc("GET /api/queue", s.Queue)
	mux.HandleFunc("GET /api/cost", s.Cost)
	mux.HandleFunc("GET /api/tests", s.Tests)
	mux.HandleFunc("GET /api/tests/timings", s.TestTimings)
	mux.HandleFunc("GET /api/flaky", s.Flaky)
	mux.HandleFunc("GET /api/flaky/history", s.FlakyHistory)
	mux.HandleFunc("GET /api/flaky/quarantine", s.QuarantineList)
	mux.HandleFunc("PUT /api/flaky/quarantine", s.QuarantinePut)
	mux.HandleFunc("DELETE /api/flaky/quarantine", s.QuarantineDelete)
	mux.HandleFunc("GET /api/prs", s.PRs)
	mux.HandleFunc("GET /api/pr", s.PR)
	mux.HandleFunc("GET /api/run/graph", s.Graph)
}

type diagSource = sources.DiagSource

func (s *Handlers) diagSource(repo string) (diagSource, bool) {
	return sources.DiagFor(s.deps.Source, repo)
}
