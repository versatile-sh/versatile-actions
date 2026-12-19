package api

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/report"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/dto"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

// TrendPoint is one completed run of a workflow with the durations of its jobs and steps.
type TrendPoint = model.TrendPoint

// Values of the empty_reason field of GET /api/config, set when the repository list of the caller is empty.
const (
	EmptySignedOut       = "signed_out"
	EmptyNoGitHubAccess  = "no_github_access"
	EmptyNothingFollowed = "nothing_followed"
	EmptyNotLinked       = "not_linked"
)

func emptyReasonOf(visible, candidates int, linked bool) string {
	switch {
	case visible > 0:
		return ""
	case !linked:
		return EmptyNotLinked
	case candidates == 0:
		return EmptyNothingFollowed
	}
	return EmptyNoGitHubAccess
}

// Config serves the dashboard configuration for the caller.
func (s *Handlers) Config(w http.ResponseWriter, r *http.Request) {
	var user any
	linked := true
	repos := s.configRepos()
	roles := []string{}
	var providers []auth.ProviderInfo
	discovery := ""
	emptyReason := ""
	signedIn := s.opt.Auth == nil
	if a := s.opt.Auth; a != nil {
		providers = a.PublicProviders()
		repos = []string{}
		discovery = s.discovery.Mode(nil)
		emptyReason = EmptySignedOut
		if sess, ok := s.live(r); ok {
			signedIn = true
			user, linked = sess.Login(), sess.Linked()
			if !sess.Linked() {
				user = "sso"
			}
			roles = s.G.RolesOf(sess)
			discovery = s.discovery.Mode(sess)
			var candidates int
			repos, candidates = s.visibleReposOf(r, false, "")
			emptyReason = emptyReasonOf(len(repos), candidates, linked)
		}
	} else if s.opt.LocalUser != "" {
		user = s.opt.LocalUser
	}
	ac := s.opt.Actions
	if ac == nil {
		ac = config.Default()
	}
	doc := map[string]any{
		"mode":        s.opt.Mode,
		"repos":       repos,
		"user":        user,
		"linked":      linked,
		"roles":       roles,
		"providers":   providers,
		"sampler":     s.G.IngestToken() != "" || s.opt.OIDCEnabled,
		"preferences": s.settings.PreferencesAvailable(),
	}
	if discovery != "" {
		doc["discovery"] = discovery
	}
	if len(repos) == 0 && emptyReason != "" {
		doc["empty_reason"] = emptyReason
		if s.opt.Org != "" {
			doc["org"] = s.opt.Org
		}
	}
	if signedIn {
		doc["features"] = dto.FeaturesView{Features: ac.Features, AI: s.opt.AI.Assistant()}
		doc["dashboard"] = ac.Dashboard
		if live, ok := s.settings.LiveDashboard(); ok {
			doc["dashboard"] = live
		}
		doc["sinks"] = dto.MaskSinks(ac.Sinks)
		if s.opt.Retention != nil {
			doc["retention"] = s.opt.Retention.View()
		}
		if x := s.exportsView(ac); x != nil {
			doc["exports"] = x
		}
	}
	httpx.WriteJSON(w, http.StatusOK, doc)
}

// ConfigReposIn lists the configured repositories of one owner.
func (s *Handlers) ConfigReposIn(org string) []string {
	all := s.configRepos()
	if org == "" {
		return all
	}
	in := make([]string, 0, len(all))
	for _, r := range all {
		if owner, _, _ := strings.Cut(r, "/"); strings.EqualFold(owner, org) {
			in = append(in, r)
		}
	}
	return in
}

func orgParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	org := r.URL.Query().Get("org")
	if org != "" && !rbac.TenantPattern.MatchString(org) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid org")
		return "", false
	}
	return org, true
}

func (s *Handlers) configRepos() []string {
	repos := make([]string, 0, len(s.opt.Repos))
	seen := map[string]struct{}{}
	add := func(list []string) {
		for _, r := range list {
			if _, dup := seen[r]; !dup {
				seen[r] = struct{}{}
				repos = append(repos, r)
			}
		}
	}
	if s.settings.CanFollow() {
		add(s.settings.Followed())
	} else {
		add(s.opt.Repos)
	}
	if s.deps.ExtraRepos != nil {
		add(s.deps.ExtraRepos())
	}
	return repos
}

// Authorize writes the problem response and reports false when the caller may not perform every action on repo.
func (s *Handlers) Authorize(w http.ResponseWriter, r *http.Request, repo string, actions ...rbac.Action) bool {
	return s.authorizeWith(w, r, httpx.PlainFail, repo, actions...)
}

func (s *Handlers) authorizeWith(w http.ResponseWriter, r *http.Request, fail httpx.FailFunc, repo string, actions ...rbac.Action) bool {
	if !httpx.ValidRepo(repo) {
		fail(w, r, http.StatusBadRequest, "invalid repo")
		return false
	}
	if s.opt.Auth != nil {
		if code, msg := s.G.Check(r, repo, actions...); code != 0 {
			if msg == guard.MsgLinkRequired {
				httpx.WriteProblemCode(w, r, code, model.CodeNotLinked, msg)
			} else {
				fail(w, r, code, msg)
			}
			return false
		}
		return true
	}
	if !s.repos.Allows(repo) {
		fail(w, r, http.StatusNotFound, "not found")
		return false
	}
	return true
}

// RunParams reads and validates repo, id and attempt from the query, writing the problem through fail.
func RunParams(w http.ResponseWriter, r *http.Request, fail httpx.FailFunc) (repo string, id int64, attempt int, ok bool) {
	q := r.URL.Query()
	repo = q.Get("repo")
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, r, http.StatusBadRequest, "invalid id")
		return "", 0, 0, false
	}
	if a := q.Get("attempt"); a != "" {
		attempt, err = strconv.Atoi(a)
		if err != nil || attempt < 0 {
			fail(w, r, http.StatusBadRequest, "invalid attempt")
			return "", 0, 0, false
		}
	}
	return repo, id, attempt, true
}

// Runs serves the run list of a repository.
func (s *Handlers) Runs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo := q.Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return
	}
	limit, ok := httpx.IntParam(r, "limit", 50, 1, 200)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	workflow, branch, ref := q.Get("workflow"), q.Get("branch"), q.Get("ref")
	if ref != "" && !model.ValidRefClass(ref) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return
	}
	out := make([]model.RunSummary, 0, limit)
	for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
		if workflow != "" && !strings.EqualFold(rs.Workflow, workflow) {
			continue
		}
		if branch != "" && rs.Branch != branch {
			continue
		}
		if ref != "" && s.RefOf(repo, rs) != ref {
			continue
		}
		out = append(out, rs)
		if len(out) == limit {
			break
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) view(w http.ResponseWriter, r *http.Request, actions ...rbac.Action) (model.RunView, bool) {
	return s.viewWith(w, r, httpx.PlainFail, actions...)
}

func (s *Handlers) viewWith(w http.ResponseWriter, r *http.Request, fail httpx.FailFunc, actions ...rbac.Action) (model.RunView, bool) {
	repo, id, attempt, ok := RunParams(w, r, fail)
	if !ok || !s.authorizeWith(w, r, fail, repo, actions...) {
		return model.RunView{}, false
	}
	v, err := s.deps.Hub.View(r.Context(), repo, id, attempt)
	if err != nil {
		s.log.Warn("view failed", "repo", repo, "run", id, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "run unavailable")
		return model.RunView{}, false
	}
	return v, true
}

// Run serves one run with its jobs.
func (s *Handlers) Run(w http.ResponseWriter, r *http.Request) {
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	if s.opt.Auth != nil {
		if code, _ := s.G.Check(r, r.URL.Query().Get("repo"), rbac.ActionReadAnalysis); code != 0 {
			v.Analysis = model.Analysis{}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

// Samples serves the resource samples of a run.
func (s *Handlers) Samples(w http.ResponseWriter, r *http.Request) {
	job, err := strconv.ParseInt(r.URL.Query().Get("job"), 10, 64)
	if err != nil || job <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid job")
		return
	}
	v, ok := s.view(w, r, rbac.ActionReadSamples)
	if !ok {
		return
	}
	out := s.loadSamples(r.Context(), v.Run)[job]
	if out == nil {
		out = []model.Sample{}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) loadSamples(ctx context.Context, run model.Run) map[int64][]model.Sample {
	if s.deps.Store != nil {
		if m, err := s.deps.Store.Samples(ctx, run.RunRef); err == nil && len(m) > 0 {
			return m
		}
	}
	if s.deps.Samples != nil {
		if m, err := s.deps.Samples.Samples(ctx, run); err == nil {
			return m
		}
	}
	return nil
}

// Analysis serves the analysis of a run.
func (s *Handlers) Analysis(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "md" && format != "prompt" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid format")
		return
	}
	action := rbac.ActionReadAnalysis
	if format == "md" || format == "prompt" {
		action = rbac.ActionExport
	}
	v, ok := s.view(w, r, action)
	if !ok {
		return
	}
	if format == "md" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte(report.Markdown(v)))
		return
	}
	if format == "prompt" {
		in := report.PromptInput{View: v}
		if v.Diagnosis != nil {
			in.Failures = v.Diagnosis.Failures
		}
		if wt, ok := s.deps.Workflows.(model.WorkflowTextSource); ok && !(s.opt.LocalRuns && sources.IsLocalRepo(v.Run.Repo)) {
			text, err := wt.WorkflowText(r.Context(), v.Run)
			if err != nil {
				s.log.Warn("workflow text unavailable", "repo", v.Run.Repo, "run", v.Run.ID, "err", err.Error())
			}
			in.WorkflowYAML = text
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte(report.Prompt(in)))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, v.Analysis)
}

// Trends serves the duration trend of a workflow.
func (s *Handlers) Trends(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo, workflow := q.Get("repo"), q.Get("workflow")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return
	}
	limit, ok := httpx.IntParam(r, "limit", 30, 1, 100)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	opt := model.ListOptions{Workflow: workflow, Limit: limit}
	seen := map[model.RunRef]struct{}{}
	var runs []model.Run
	add := func(list []model.Run) {
		for _, run := range list {
			if _, dup := seen[run.RunRef]; dup || run.Status != model.StatusCompleted || !within(run.CreatedAt, since, until) {
				continue
			}
			seen[run.RunRef] = struct{}{}
			runs = append(runs, run)
		}
	}
	if s.deps.Store != nil {
		if list, err := s.deps.Store.ListRuns(r.Context(), repo, opt); err == nil {
			add(list)
		}
	}
	if s.deps.Source != nil {
		if list, err := s.deps.Source.ListRuns(r.Context(), repo, opt); err == nil {
			add(list)
		}
	}
	points := make([]TrendPoint, 0, len(runs))
	have := map[int64]struct{}{}
	for _, run := range runs {
		have[run.ID] = struct{}{}
		points = append(points, trendPoint(run))
	}
	for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
		if _, dup := have[rs.ID]; dup || rs.Status != model.StatusCompleted || (workflow != "" && !strings.EqualFold(rs.Workflow, workflow)) {
			continue
		}
		have[rs.ID] = struct{}{}
		points = append(points, summaryPoint(rs))
	}
	sort.Slice(points, func(i, j int) bool { return points[i].CreatedAt.Before(points[j].CreatedAt) })
	if len(points) > limit {
		points = points[len(points)-limit:]
	}
	httpx.WriteJSON(w, http.StatusOK, points)
}

func summaryPoint(rs model.RunSummary) TrendPoint {
	return TrendPoint{
		RunID: rs.ID, CreatedAt: rs.CreatedAt, DurationS: rs.DurationS, Conclusion: rs.Conclusion,
		Jobs: map[string]float64{}, Steps: map[string]float64{},
	}
}

func spanS(start *time.Time, end *time.Time) float64 {
	if start == nil || end == nil || end.Before(*start) {
		return 0
	}
	return end.Sub(*start).Seconds()
}

func trendPoint(run model.Run) TrendPoint {
	p := TrendPoint{
		RunID: run.ID, CreatedAt: run.CreatedAt, Conclusion: run.Conclusion,
		Jobs: map[string]float64{}, Steps: map[string]float64{},
	}
	start := run.StartedAt
	if start == nil {
		start = &run.CreatedAt
	}
	p.DurationS = spanS(start, run.CompletedAt)
	for _, j := range run.Jobs {
		p.Jobs[j.Name] = spanS(j.StartedAt, j.CompletedAt)
		for _, st := range j.Steps {
			p.Steps[j.Name+"/"+st.Name] = spanS(st.StartedAt, st.CompletedAt)
		}
	}
	return p
}
