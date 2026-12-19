// Package server serves the dashboard API, SSE stream, static UI, webhooks and sample ingest in local and team mode.
package server

import (
	"context"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/accessapi"
	"github.com/versatile-sh/mitoshi/internal/server/aiapi"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/auditlog"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/governance"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/hookhealth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/integrations"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/platformrt"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/server/stream"
	"github.com/versatile-sh/mitoshi/web"
)

// Deps are the collaborators of a Server; only Hub is required.
type Deps struct {
	Hub           core.Hub
	Store         model.Store
	Source        model.Source
	Samples       model.SampleSource
	UI            fs.FS
	Now           func() time.Time
	Logger        *slog.Logger
	RateRemaining func() int
	Export        *export.Exporter
	Branches      *model.BranchBook
	LocalStore    model.Store
	ExtraRepos    func() []string
	PRs           model.PRSource
	Workflows     model.WorkflowSource
	Follow        func(repo string) bool
	Settings      *settingsapi.Hooks
	GitHub        func(ctx context.Context) github.Status
	Identity      func(ctx context.Context, repo string) fleet.IdentityView
	Platform      *platformrt.Runtime
	Discover      *fleet.TeamDiscovery
	HookClient    func(ctx context.Context) (*github.Client, error)

	PlatformMetrics func(w io.Writer)
}

// Options select the mode and the security posture of a Server.
type Options struct {
	Mode           string
	Repos          []string
	IngestToken    string
	HostPort       string
	AccessToken    string
	WebhookSecret  []byte
	PublicURL      string
	Auth           *auth.Auth
	Authz          auth.Authorizer
	OIDC           *oidc.OIDCVerifier
	Policy         *rbac.Policy
	SCIMToken      string
	TrustedProxies []netip.Prefix
	SecureCookies  bool
	PingEvery      time.Duration
	MaxStreams     int
	LocalRuns      bool
	Actions        *config.Config
	Retention      *retention.Sweeper
	LocalUser      string
	AI             core.AIOptions
	State          *state.Stores
	Org            string
}

// Server is the HTTP surface of mitoshi.
type Server struct {
	deps          Deps
	opt           Options
	repos         httpx.Allowlist
	gate          *httpx.AccessGate
	ui            *httpx.StaticHandler
	metrics       *obs.Metrics
	health        *hookhealth.Tracker
	log           *slog.Logger
	auditW        *auditlog.Writer
	authH         *auth.Handlers
	now           func() time.Time
	cache         *memo.Set
	settings      *settingsapi.Ctl
	settingsH     *settingsapi.Handlers
	intakeH       *intake.Handlers
	guard         *guard.Guard
	accessH       *accessapi.Handlers
	govH          *governance.Handlers
	api           *api.Handlers
	mcpH          *mcpapi.Handlers
	aiH           *aiapi.Handlers
	integrationsH *integrations.Handlers
	draining      atomic.Bool
	streamH       *stream.Handlers
	mcpLimiter    *httpx.Limiter
	mcpStore      state.MCPSessions

	discoverScope httpx.Allowlist
}

// New builds a Server; it panics only when Hub is nil.
func New(deps Deps, opt Options) *Server {
	if deps.Hub == nil {
		panic("server: nil hub")
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.NewJSONHandler(core.Discard{}, nil))
	}
	if deps.UI == nil {
		deps.UI = web.FS()
	}
	if opt.Mode == "" {
		opt.Mode = core.ModeLocal
	}
	if opt.AI.Store == nil {
		opt.AI.Store = policy.NewMemoryStore()
	}
	if opt.PingEvery <= 0 {
		opt.PingEvery = 15 * time.Second
	}
	if opt.MaxStreams <= 0 {
		opt.MaxStreams = 512
	}
	s := &Server{
		deps:    deps,
		opt:     opt,
		repos:   httpx.NewAllowlist(allowedPatterns(opt)),
		ui:      &httpx.StaticHandler{Fsys: deps.UI},
		metrics: obs.NewMetrics(),
		health:  hookhealth.New(deps.Now),
		log:     deps.Logger,
		now:     deps.Now,
		cache:   memo.NewSet(deps.Now),
	}
	limiter := httpx.NewLimiter(10, 20, deps.Now)
	authLimit := httpx.NewLimiter(guard.AuthRate, guard.AuthBurst, deps.Now)
	denyLimiter := httpx.NewLimiter(guard.DenyAuditRate, guard.DenyAuditBurst, deps.Now)
	s.auditW = &auditlog.Writer{Store: deps.Store, Log: deps.Logger, Now: deps.Now, Metrics: s.metrics, DenyLimiter: denyLimiter, TrustedProxies: opt.TrustedProxies}
	s.authH = &auth.Handlers{Auth: opt.Auth, Audit: s.auditW, Log: s.log, Limiter: limiter, TrustedProxies: opt.TrustedProxies}
	s.guard = guard.New(guard.Config{Auth: opt.Auth, Sessions: s.authH, Authz: opt.Authz, Policy: opt.Policy, Audit: s.auditW, Repos: s.repos, RepoPatterns: opt.Repos, TrustedProxies: opt.TrustedProxies, SecureCookies: opt.SecureCookies, SCIMToken: opt.SCIMToken, IngestToken: opt.IngestToken, Metrics: s.metrics, Limiter: limiter, AuthLimit: authLimit, DenyLimit: denyLimiter, Log: s.log})
	s.accessH = accessapi.New(accessapi.Config{Guard: s.guard, Sessions: s.authH, Auth: opt.Auth, Policy: opt.Policy, Metrics: s.metrics, Log: s.log})
	s.govH = governance.New(governance.Config{Guard: s.guard, Sessions: s.authH, Policy: opt.Policy, Store: deps.Store})
	s.discoverScope = httpx.NewAllowlist(opt.Repos)
	deliveries, mcpStore := s.stateStores()
	s.settingsH = settingsapi.New(settingsapi.Config{G: s.guard, Sessions: s.authH, Auth: opt.Auth, Hooks: deps.Settings, Mode: opt.Mode, Store: deps.Store, LocalStore: deps.LocalStore, Retention: opt.Retention, Repos: s.repos, Cache: s.cache, Metrics: s.metrics, Log: s.log, Now: s.now})
	s.settings = s.settingsH.Ctl
	var runs intake.RunVerifier
	if opt.OIDC != nil {
		runs = opt.OIDC
	}
	s.intakeH = intake.New(intake.Config{G: s.guard, Hub: deps.Hub, Store: deps.Store, LocalStore: deps.LocalStore, Follow: deps.Follow, OIDC: runs, LocalRuns: opt.LocalRuns, WebhookSecret: opt.WebhookSecret, Auth: opt.Auth, TrustedProxies: opt.TrustedProxies, Repos: s.repos, Limiter: limiter, Metrics: s.metrics, Deliveries: deliveries, Health: s.health, Cache: s.cache, Log: s.log, Now: s.now})
	s.api = s.newAPI()
	s.mcpLimiter, s.mcpStore = limiter, mcpStore
	s.mcpH = s.newMCP()
	s.aiH = s.newAI()
	s.integrationsH = integrations.New(integrations.Config{G: s.guard, MCP: s.mcpH, Hub: deps.Hub, Identity: deps.Identity, Actions: opt.Actions, Auth: opt.Auth, WebhookSecret: opt.WebhookSecret, Mode: opt.Mode, App: s.settings.App, Metrics: s.metrics, Health: s.health, HookClient: deps.HookClient, PublicURL: opt.PublicURL, Repos: s.repos})
	s.streamH = s.newStream()
	if deps.Export != nil {
		deps.Export.SetRates(func() map[string]int { return s.api.CiRates(context.Background()) })
		deps.Export.SetInFlight(func() []export.InFlight { return s.api.InFlight() })
	}
	if opt.Retention != nil {
		opt.Retention.SetAudit(s.auditW.Audit)
	}
	if opt.AccessToken != "" {
		s.gate = httpx.NewAccessGate(opt.AccessToken, opt.SecureCookies)
	}
	return s
}

func (s *Server) newMCP() *mcpapi.Handlers {
	return mcpapi.New(mcpapi.Config{G: s.guard, Sessions: s.authH, API: s.api, Hub: s.deps.Hub, Auth: s.opt.Auth, AI: s.opt.AI, LocalUser: s.opt.LocalUser, TrustedProxies: s.opt.TrustedProxies, Repos: s.repos, Limiter: s.mcpLimiter, Store: s.mcpStore, Health: s.health, Log: s.log, Now: s.now})
}

func (s *Server) newStream() *stream.Handlers {
	return stream.New(stream.Config{G: s.guard, Authz: s.api, Hub: s.deps.Hub, Metrics: s.metrics, Log: s.log, Now: s.now, AuthOn: s.opt.Auth != nil, MaxStreams: s.opt.MaxStreams, PingEvery: s.opt.PingEvery})
}

func (s *Server) newAI() *aiapi.Handlers {
	return aiapi.New(aiapi.Config{G: s.guard, Sessions: s.authH, MCP: s.mcpH, Auth: s.opt.Auth, Policy: s.opt.Policy, AI: s.opt.AI, PingEvery: s.opt.PingEvery, Metrics: s.metrics, Log: s.log, Now: s.now})
}

func (s *Server) stateStores() (state.Deliveries, state.MCPSessions) {
	st := s.opt.State
	if st == nil && s.opt.Auth != nil {
		s.opt.Auth.Init()
		st = s.opt.Auth.State
	}
	if st == nil {
		st = state.NewMemory()
	}
	return st.Deliveries, st.MCP
}

func (s *Server) admitRepo(repo string) { s.repos.Add(repo) }

func (s *Server) revokeRepo(repo string) { s.repos.Remove(repo) }

func allowedPatterns(opt Options) []string {
	if !opt.LocalRuns {
		return opt.Repos
	}
	return append(append([]string(nil), opt.Repos...), "local/*")
}

// Handler returns the full HTTP handler with security headers, guards and metrics applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	h := httpx.MethodProblems(mux)
	if s.gate != nil {
		h = s.gate.Wrap(h)
	}
	if s.opt.HostPort != "" {
		h = httpx.HostGuard(s.opt.HostPort, h)
	}
	if s.opt.LocalRuns {
		h = sources.NormalizeLocalRepo(h)
	}
	h = s.guard.CSRFGuard(h)
	h = s.guard.LimitAuth(h)
	h = s.instrument(h)
	h = httpx.WithCookieSlot(h)
	return httpx.WithRequestID(s.guard.WithRequestMeta(s.guard.SecureHeaders(h)))
}

func (s *Server) routes(mux httpx.Router) {
	s.api.Mount(mux)
	mux.HandleFunc("GET /api/retention", s.settingsH.Retention)
	s.streamH.Mount(mux)
	s.intakeH.Mount(mux)
	s.settingsH.Mount(mux)
	mux.HandleFunc("GET /api/integrations", s.integrationsH.Handle)
	mux.HandleFunc("GET /api/integrations/webhooks", s.integrationsH.Health)
	mux.HandleFunc("POST /api/integrations/webhooks/setup", s.integrationsH.Setup)
	mux.HandleFunc("POST /api/integrations/webhooks/verify", s.integrationsH.Verify)
	mux.HandleFunc("POST /api/mcp/report", s.mcpH.Report)
	s.settingsH.MountPreferences(mux)
	s.mcpH.Mount(mux)
	s.aiH.MountAssistant(mux)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	if s.opt.Auth != nil {
		mux.HandleFunc("GET /auth/login", s.authH.Login)
		mux.HandleFunc("GET /auth/login/{provider}", s.authH.Login)
		mux.HandleFunc("GET /auth/callback", s.authH.Callback)
		mux.HandleFunc("GET /auth/callback/{provider}", s.authH.Callback)
		mux.HandleFunc("POST /auth/logout", s.authH.Logout)
		s.govH.Mount(mux)
		s.aiH.MountAI(mux)
		s.accessH.Mount(mux)
		if s.opt.Auth.HasIDP() {
			mux.HandleFunc("GET /auth/link", s.authH.Link)
			mux.HandleFunc("GET /auth/link/callback", s.authH.LinkCallback)
		}
	}
	if s.opt.SCIMToken != "" && s.opt.Auth != nil {
		mux.HandleFunc("DELETE /scim/v2/Users/{id}", s.guard.SCIMDelete)
	}
	mux.Handle("GET /", s.ui)
}

type apiSettings struct{ s *Server }

func (a apiSettings) CanFollow() bool { return a.s.settings.CanFollow() }

func (a apiSettings) Followed() []string { return a.s.settings.Followed() }

func (a apiSettings) LiveDashboard() (config.Dashboard, bool) { return a.s.settings.LiveDashboard() }

func (a apiSettings) PreferencesAvailable() bool { return a.s.settingsH.PreferencesAvailable() }

func (s *Server) newAPI() *api.Handlers {
	cfg := api.Config{
		G:             s.guard,
		Live:          s.authH.LiveSession,
		Discovery:     &fleet.Resolver{Discover: s.deps.Discover, Live: s.authH.LiveSession, Scope: s.discoverScope, Log: s.log},
		Settings:      apiSettings{s},
		Repos:         s.repos,
		Cache:         s.cache,
		Log:           s.log,
		Now:           s.now,
		Hub:           s.deps.Hub,
		Store:         s.deps.Store,
		Source:        s.deps.Source,
		Samples:       s.deps.Samples,
		Branches:      s.deps.Branches,
		ExtraRepos:    s.deps.ExtraRepos,
		PRs:           s.deps.PRs,
		Workflows:     s.deps.Workflows,
		RateRemaining: s.deps.RateRemaining,
		Export:        s.deps.Export,
		GitHub:        s.deps.GitHub,
		StoreLater:    s.deps.Platform.StoreLater,
		Mode:          s.opt.Mode,
		OptRepos:      s.opt.Repos,
		Actions:       s.opt.Actions,
		Auth:          s.opt.Auth,
		Retention:     s.opt.Retention,
		LocalUser:     s.opt.LocalUser,
		LocalRuns:     s.opt.LocalRuns,
		OIDCEnabled:   s.opt.OIDC != nil,
		OIDC:          runVerifier(s.opt),
		IngestToken:   s.opt.IngestToken,
		AI:            s.opt.AI,
		Org:           s.opt.Org,
		Prices:        s.settingsH.CostPrices,
	}
	if id := s.deps.Identity; id != nil {
		cfg.Identity = func(ctx context.Context, repo string) (string, *int) {
			v := id(ctx, repo)
			return v.Name, v.Remaining
		}
	}
	if p := s.deps.Platform; p != nil {
		cfg.Logs = p.Logs
	}
	return api.New(cfg)
}

// LearnDefaultBranches reads the default branch of every followed repository now and periodically until ctx ends.
func (s *Server) LearnDefaultBranches(ctx context.Context) { s.api.LearnDefaultBranches(ctx) }

// StartAssistantSweeper runs the conversation retention sweep until ctx ends; it does nothing while the assistant is off.
func (s *Server) StartAssistantSweeper(ctx context.Context) { s.aiH.StartAssistantSweeper(ctx) }

func runVerifier(opt Options) intake.RunVerifier {
	if opt.OIDC == nil {
		return nil
	}
	return opt.OIDC
}
