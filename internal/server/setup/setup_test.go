package setup

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

const (
	pemMarker    = "PEM-BODY"
	hookValue    = "HOOK-VALUE-1"
	clientValue  = "CLIENT-VALUE-1"
	secretsName  = "secrets"
	manifestPath = "/api/setup/manifest"
)

type fixture struct {
	flow    *Flow
	handler http.Handler
	dir     string
	cfgPath string
	logs    *bytes.Buffer
	now     time.Time
	gh      *httptest.Server
	hits    int
}

func newLog(w io.Writer) *slog.Logger { return slog.New(slog.NewJSONHandler(w, nil)) }

func newFixture(t *testing.T, installed bool) *fixture {
	t.Helper()
	f := &fixture{dir: t.TempDir(), logs: &bytes.Buffer{}, now: time.Unix(1_700_000_000, 0)}
	f.cfgPath = filepath.Join(f.dir, "server.yaml")
	secrets := filepath.Join(f.dir, secretsName)
	body := "public_url: https://m.example.org\norg: acme\nsetup:\n  secrets_dir: " + secrets + "\n"
	if err := os.WriteFile(f.cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	f.gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits++
		if r.Method != http.MethodPost || r.URL.Path != "/app-manifests/good-code/conversions" {
			http.Error(w, "nope", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": 4242, "slug": "mitoshi-abc", "client_id": "Iv1.client", "client_secret": clientValue,
			"webhook_secret": hookValue, "pem": "-----BEGIN RSA PRIVATE KEY-----\n" + pemMarker + "\n-----END RSA PRIVATE KEY-----\n",
		})
	}))
	t.Cleanup(f.gh.Close)
	cfg, err := srvconfig.LoadSetupConfig(f.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg.GitHub.APIURL = f.gh.URL
	flow, err := New(Options{
		Config: cfg, ConfigPath: f.cfgPath, Exchange: GitHubExchanger(f.gh.URL),
		Installed: func(context.Context, int64, []byte, string) (bool, error) { return installed, nil },
		Log:       newLog(f.logs), Now: func() time.Time { return f.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	f.flow, f.handler = flow, flow.Handler()
	return f
}

func (f *fixture) get(target string, accept string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) post(body any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, manifestPath, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) issue(t *testing.T, ownerType, owner string) ManifestReply {
	t.Helper()
	rec := f.post(ManifestRequest{Token: f.flow.token, OwnerType: ownerType, Owner: owner})
	var reply ManifestReply
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("manifest: %d %v", rec.Code, err)
	}
	return reply
}

func stateOf(t *testing.T, postURL string) string {
	t.Helper()
	u, err := url.Parse(postURL)
	if err != nil || u.Query().Get("state") == "" {
		t.Fatalf("no state in %s", postURL)
	}
	return u.Query().Get("state")
}

func callbackURL(state string) string {
	return "/setup/github/callback?code=good-code&state=" + url.QueryEscape(state)
}

func TestTokenIsLongRandomAndExpires(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	raw, err := base64.RawURLEncoding.DecodeString(f.flow.token)
	if err != nil || len(raw) < 32 {
		t.Fatalf("token holds %d bytes (%v), want at least 32", len(raw), err)
	}
	if other := newFixture(t, false); other.flow.token == f.flow.token {
		t.Fatal("two setups share a token")
	}
	if !strings.HasPrefix(f.flow.SetupURL(), "https://m.example.org/setup?token=") {
		t.Fatalf("setup url = %s", f.flow.SetupURL())
	}
	if code := f.get("/setup?token="+f.flow.token, "application/json").Code; code != http.StatusOK {
		t.Fatalf("fresh token: %d", code)
	}
	f.now = f.now.Add(tokenTTL + time.Second)
	if code := f.get("/setup?token="+f.flow.token, "application/json").Code; code != http.StatusNotFound {
		t.Fatalf("expired token: %d, want 404", code)
	}
	if code := f.post(ManifestRequest{Token: f.flow.token, OwnerType: "user"}).Code; code != http.StatusNotFound {
		t.Fatalf("expired token on manifest: %d, want 404", code)
	}
}

func TestStatusNeedsAppAndTokenChecks(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	for _, target := range []string{"/setup", "/setup?token=", "/setup?token=wrong"} {
		if code := f.get(target, "application/json").Code; code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", target, code)
		}
	}
	rec := f.get("/setup?token="+f.flow.token, "application/json")
	var body StatusBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.State != StateNeedsApp || body.PublicURL != "https://m.example.org" || body.Org != "acme" ||
		body.ManifestPostURL != "https://m.example.org"+manifestPath {
		t.Fatalf("status = %+v", body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("setup responses must not be cached")
	}
}

func TestManifestShapeAndOwnerURLs(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	if code := f.post(ManifestRequest{Token: "bad", OwnerType: "org", Owner: "acme"}).Code; code != http.StatusNotFound {
		t.Fatalf("bad token: %d", code)
	}
	if code := f.post(ManifestRequest{Token: f.flow.token, OwnerType: "org", Owner: "a/b"}).Code; code != http.StatusBadRequest {
		t.Fatalf("bad owner: %d", code)
	}
	if code := f.post(ManifestRequest{Token: f.flow.token, OwnerType: "team"}).Code; code != http.StatusBadRequest {
		t.Fatalf("bad owner type: %d", code)
	}
	org := f.issue(t, "org", "acme")
	user := f.issue(t, "user", "")
	if !strings.HasPrefix(org.PostURL, f.gh.URL+"/organizations/acme/settings/apps/new?state=") {
		t.Fatalf("org post url = %s", org.PostURL)
	}
	if !strings.HasPrefix(user.PostURL, f.gh.URL+"/settings/apps/new?state=") {
		t.Fatalf("user post url = %s", user.PostURL)
	}
	m := org.Manifest
	if m.URL != "https://m.example.org" || m.RedirectURL != "https://m.example.org/setup/github/callback" ||
		m.HookAttrs.URL != "https://m.example.org/api/webhook" || !m.HookAttrs.Active || m.Public {
		t.Fatalf("manifest urls = %+v", m)
	}
	if len(m.CallbackURLs) != 2 || m.CallbackURLs[0] != "https://m.example.org/auth/callback" || m.CallbackURLs[1] != "https://m.example.org/auth/link/callback" {
		t.Fatalf("callback urls = %v", m.CallbackURLs)
	}
	for _, p := range []string{"actions", "checks", "contents", "metadata", "pull_requests", "members"} {
		if m.Permissions[p] != "read" {
			t.Fatalf("permission %s = %q, want read", p, m.Permissions[p])
		}
	}
	for _, v := range m.Permissions {
		if v != "read" {
			t.Fatalf("a permission is not read-only: %v", m.Permissions)
		}
	}
	if len(m.Events) != 4 || !strings.HasPrefix(m.Name, "mitoshi-") {
		t.Fatalf("events/name = %v %s", m.Events, m.Name)
	}
}

func TestCallbackRefusesUnboundState(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	state := stateOf(t, f.issue(t, "org", "acme").PostURL)
	for _, bad := range []string{
		"/setup/github/callback?code=good-code",
		"/setup/github/callback?code=good-code&state=forged",
		"/setup/github/callback?code=good-code&state=a.b",
		"/setup/github/callback?code=good-code&state=" + url.QueryEscape(state+"0"),
	} {
		if code := f.get(bad, "").Code; code != http.StatusNotFound {
			t.Fatalf("%s: %d, want 404", bad, code)
		}
	}
	if f.hits != 0 {
		t.Fatal("GitHub was called before the state matched")
	}
}

func TestCallbackStoresSecretsAndUpdatesConfig(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	state := stateOf(t, f.issue(t, "org", "acme").PostURL)
	if rec := f.get(callbackURL(state), ""); rec.Code != http.StatusSeeOther {
		t.Fatalf("callback: %d %s", rec.Code, rec.Body)
	}
	f.wantFailure(t, callbackURL(state), ErrInvalidState)
	secrets := filepath.Join(f.dir, secretsName)
	if st, err := os.Stat(secrets); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("secrets dir: %v %v", st, err)
	}
	for name, want := range map[string]string{"app.pem": pemMarker, "webhook_secret": hookValue, "client_secret": clientValue} {
		p := filepath.Join(secrets, name)
		st, err := os.Stat(p)
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v %v", name, st, err)
		}
		if b, _ := os.ReadFile(p); !strings.Contains(string(b), want) {
			t.Fatalf("%s does not hold the value", name)
		}
	}
	if b, err := os.ReadFile(filepath.Join(secrets, "session_key")); err != nil || len(b) < 32 {
		t.Fatalf("session key: %v", err)
	}
	cfgText, _ := os.ReadFile(f.cfgPath)
	for _, leaked := range []string{pemMarker, hookValue, clientValue} {
		if strings.Contains(string(cfgText), leaked) {
			t.Fatalf("config holds a secret value: %s", leaked)
		}
	}
	cfg, err := srvconfig.LoadConfig(f.cfgPath)
	if err != nil {
		t.Fatalf("updated config does not load: %v", err)
	}
	if cfg.GitHub.AppID != 4242 || cfg.GitHub.ClientID != "Iv1.client" || cfg.GitHub.PrivateKeyFile != filepath.Join(secrets, "app.pem") || cfg.Org[0] != "acme" {
		t.Fatalf("config github = %+v", cfg.GitHub)
	}
	s, err := cfg.Resolve(func(string) string { return "" })
	if err != nil || s.ClientSecret != clientValue || string(s.Webhook) != hookValue {
		t.Fatalf("secrets do not resolve from the files: %v", err)
	}
	logs := f.logs.String()
	for _, leaked := range []string{pemMarker, hookValue, clientValue, f.flow.token} {
		if strings.Contains(logs, leaked) {
			t.Fatalf("a secret reached the log: %s", logs)
		}
	}
	for _, ev := range []string{"setup.manifest.issued", "setup.app.created"} {
		if !strings.Contains(logs, ev) {
			t.Fatalf("audit event %s missing", ev)
		}
	}
	var body StatusBody
	_ = json.Unmarshal(f.get("/setup?token="+f.flow.token, "application/json").Body.Bytes(), &body)
	if body.State != StateDone || !body.RestartRequired || !strings.HasSuffix(body.InstallURL, "/apps/mitoshi-abc/installations/new") {
		t.Fatalf("status after creation = %+v", body)
	}
}

func TestStatusAppCreatedUntilInstalled(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	f.get(callbackURL(stateOf(t, f.issue(t, "user", "").PostURL)), "")
	var body StatusBody
	_ = json.Unmarshal(f.get("/setup?token="+f.flow.token, "application/json").Body.Bytes(), &body)
	if body.State != StateAppCreated {
		t.Fatalf("state = %s, want app_created", body.State)
	}
}

func TestCallbackFailureStoresNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	state := stateOf(t, f.issue(t, "user", "").PostURL)
	f.wantFailure(t, "/setup/github/callback?code=expired&state="+url.QueryEscape(state), ErrExchangeFailed)
	if _, err := os.Stat(filepath.Join(f.dir, secretsName, "app.pem")); err == nil {
		t.Fatal("a key was written for a failed conversion")
	}
}

func TestBrowserNavigationGetsTheUI(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	f.flow.opt.UI = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>ui</html>")) })
	h := f.flow.Handler()
	for target, want := range map[string]int{"/setup?token=" + f.flow.token: http.StatusOK, "/setup?token=wrong": http.StatusNotFound} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Accept", "text/html,application/xhtml+xml")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want || (want == http.StatusOK && !strings.Contains(rec.Body.String(), "ui")) {
			t.Fatalf("%s: %d %s", target, rec.Code, rec.Body)
		}
	}
}

func (f *fixture) wantFailure(t *testing.T, target, code string) {
	t.Helper()
	rec := f.get(target, "")
	want := "https://m.example.org/setup?token=" + url.QueryEscape(f.flow.token) + "&error=" + code
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
		t.Fatalf("%s: %d location %q, want 303 %q", target, rec.Code, rec.Header().Get("Location"), want)
	}
	if strings.Contains(f.logs.String(), clientValue) || strings.Contains(rec.Body.String(), pemMarker) {
		t.Fatal("a failure leaked a secret")
	}
}

func TestCallbackGitHubRefusalRedirectsWithCode(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	state := stateOf(t, f.issue(t, "org", "acme").PostURL)
	f.wantFailure(t, "/setup/github/callback?error=access_denied&state="+url.QueryEscape(state), ErrGitHubRefused)
	if f.hits != 0 {
		t.Fatal("GitHub was called for a refused manifest")
	}
}

func TestStatusReportsManifestPermissions(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	var body StatusBody
	if err := json.Unmarshal(f.get("/setup?token="+f.flow.token, "application/json").Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := f.issue(t, "user", "").Manifest.Permissions
	if len(body.Permissions) != len(want) || len(want) == 0 {
		t.Fatalf("permissions = %v, want %v", body.Permissions, want)
	}
	for k, v := range want {
		if body.Permissions[k] != v {
			t.Fatalf("permission %s = %q, want %q", k, body.Permissions[k], v)
		}
	}
}

func TestSetupResponsesAllowTheManifestPost(t *testing.T) {
	t.Parallel()
	f := newFixture(t, false)
	for _, target := range []string{"/setup?token=" + f.flow.token, "/setup?token=wrong", "/setup/github/callback"} {
		csp := f.get(target, "application/json").Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "form-action 'self' "+srvconfig.WebBase(f.flow.opt.Config.GitHub.APIURL)+";") {
			t.Fatalf("%s: csp = %q", target, csp)
		}
		if !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("%s: csp lost its base directives: %q", target, csp)
		}
	}
}
