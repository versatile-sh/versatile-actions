package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

const simpleConfigJSON = `{
  "public_url": "https://va.example.com",
  "org": "acme",
  "github": {"client_id": "Iv1.abc", "client_secret_env": "MITOSHI_CLIENT_SECRET", "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET"},
  "session_key_env": "MITOSHI_SESSION_KEY"
  %s
}`

func simpleServer(t *testing.T, f *authFixture, extra string) (*Server, srvconfig.Config) {
	t.Helper()
	cfg, err := srvconfig.ParseConfig(strings.NewReader(strings.Replace(simpleConfigJSON, "%s", extra, 1)))
	if err != nil {
		t.Fatal(err)
	}
	policy := applySimpleAccess(cfg, f.auth, nil)
	if policy == nil {
		t.Fatal("simple access installed no policy")
	}
	opt := Options{Mode: core.ModeServer, Auth: f.auth, Repos: cfg.Repos, SecureCookies: true, Policy: policy, Org: strings.Join(cfg.Org, ",")}
	opt.Authz = &guard.PolicyAuthorizer{Auth: f.auth, Policy: policy}
	return newSimple(t, opt, func() []string { return []string{"acme/web", "acme/secret"} }), cfg
}

func newSimple(t *testing.T, opt Options, extra func() []string) *Server {
	t.Helper()
	return New(Deps{Hub: newFakeHub(), Store: &fakeStore{}, UI: testUI, ExtraRepos: extra, Now: func() time.Time { return time.Unix(1700000000, 0) }}, opt)
}

func configDoc(t *testing.T, s *Server, target string, f func(*http.Request)) map[string]any {
	t.Helper()
	rec := do(s.Handler(), http.MethodGet, target, f)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", target, rec.Code, rec.Body)
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func listed(doc map[string]any) []string {
	var out []string
	for _, r := range doc["repos"].([]any) {
		out = append(out, r.(string))
	}
	return out
}

func TestSimpleModeMemberSeesOnlyReadableRepos(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s, _ := simpleServer(t, f, "")
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|acme/web"] = true
	f.readable["tok-alice|other/tool"] = true
	withCookie := func(r *http.Request) { r.AddCookie(c) }

	doc := configDoc(t, s, "/api/config", withCookie)
	got := listed(doc)
	if len(got) != 1 || got[0] != "acme/web" {
		t.Fatalf("repos = %v, want only acme/web", got)
	}
	if _, has := doc["empty_reason"]; has {
		t.Fatalf("empty_reason set on a non-empty list: %v", doc["empty_reason"])
	}
	if _, has := doc["org"]; has {
		t.Fatalf("org set on a non-empty list: %v", doc["org"])
	}
	if roles, _ := doc["roles"].([]any); len(roles) != 1 || roles[0] != "viewer" {
		t.Fatalf("roles = %v, want [viewer]", doc["roles"])
	}
	if code := do(h, http.MethodGet, "/api/runs?repo=acme/web", withCookie).Code; code != http.StatusOK {
		t.Fatalf("readable repo: %d", code)
	}
	if code := do(h, http.MethodGet, "/api/runs?repo=acme/secret", withCookie).Code; code != http.StatusNotFound {
		t.Fatalf("repo without GitHub access: %d, want 404", code)
	}
	if code := do(h, http.MethodGet, "/api/runs?repo=other/tool", withCookie).Code; code != http.StatusNotFound {
		t.Fatalf("repo outside the org: %d, want 404", code)
	}
}

func TestSimpleModeEmptyReasons(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s, _ := simpleServer(t, f, "")
	signedOut := configDoc(t, s, "/api/config", nil)
	if signedOut["empty_reason"] != "signed_out" || signedOut["org"] != "acme" {
		t.Fatalf("signed out: reason=%v org=%v", signedOut["empty_reason"], signedOut["org"])
	}
	c := login(t, f, s.Handler())
	doc := configDoc(t, s, "/api/config", func(r *http.Request) { r.AddCookie(c) })
	if len(listed(doc)) != 0 || doc["empty_reason"] != "no_github_access" || doc["org"] != "acme" {
		t.Fatalf("no access: repos=%v reason=%v", doc["repos"], doc["empty_reason"])
	}
}

func TestSimpleModeNothingFollowed(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s, _ := simpleServer(t, f, "")
	empty := newSimple(t, s.opt, func() []string { return nil })
	c := login(t, f, empty.Handler())
	doc := configDoc(t, empty, "/api/config", func(r *http.Request) { r.AddCookie(c) })
	if doc["empty_reason"] != "nothing_followed" {
		t.Fatalf("reason = %v", doc["empty_reason"])
	}
}

func TestSimpleModeDefaultRoleNoneDeniesEveryone(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s, _ := simpleServer(t, f, `, "access": {"default_role": "none"}`)
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|acme/web"] = true
	withCookie := func(r *http.Request) { r.AddCookie(c) }
	if got := listed(configDoc(t, s, "/api/config", withCookie)); len(got) != 0 {
		t.Fatalf("default_role none still lists %v", got)
	}
	if code := do(h, http.MethodGet, "/api/runs?repo=acme/web", withCookie).Code; code != http.StatusNotFound {
		t.Fatalf("default_role none, readable repo: %d, want 404", code)
	}
}

func TestSimpleModeAdminsGetAdmin(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s, _ := simpleServer(t, f, `, "access": {"admins": ["Alice"]}`)
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|acme/web"] = true
	doc := configDoc(t, s, "/api/config", func(r *http.Request) { r.AddCookie(c) })
	roles, _ := doc["roles"].([]any)
	if len(roles) == 0 || roles[0] != "admin" {
		t.Fatalf("roles = %v, want admin first", doc["roles"])
	}
	if got := listed(doc); len(got) != 1 {
		t.Fatalf("repos = %v", got)
	}
}
