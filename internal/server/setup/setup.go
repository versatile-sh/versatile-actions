// Package setup is the first-run mode of the team server: it creates the GitHub App from a manifest and stores what GitHub returns.
package setup

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

// States reported by GET /setup.
const (
	StateNeedsApp   = "needs_app"
	StateAppCreated = "app_created"
	StateDone       = "done"
)

const (
	tokenBytes   = 32
	tokenTTL     = time.Hour
	maxBody      = 4 << 10
	secretsMode  = 0o600
	secretsDir   = 0o700
	appPEMFile   = "app.pem"
	webhookFile  = "webhook_secret"
	clientFile   = "client_secret"
	sessionFile  = "session_key"
	callbackPath = "/setup/github/callback"
)

// Error codes carried by the ?error= query of the redirect to /setup after a failed callback.
const (
	ErrGitHubRefused  = "github_refused"
	ErrInvalidState   = "invalid_state"
	ErrExchangeFailed = "exchange_failed"
)

// Conversion is what GitHub returns for a manifest code.
type Conversion struct {
	ID            int64  `json:"id"`
	Slug          string `json:"slug"`
	ClientID      string `json:"client_id"`
	ClientSecret  string `json:"client_secret"`
	WebhookSecret string `json:"webhook_secret"`
	PEM           string `json:"pem"`
}

// Exchanger turns the one-time manifest code into the app credentials.
type Exchanger func(ctx context.Context, code string) (Conversion, error)

// GitHubExchanger converts a manifest code with the GitHub REST API at apiURL.
func GitHubExchanger(apiURL string) Exchanger {
	return func(ctx context.Context, code string) (Conversion, error) {
		var out Conversion
		c := github.NewClient("", apiURL)
		if err := c.Send(ctx, http.MethodPost, "/app-manifests/"+url.PathEscape(code)+"/conversions", nil, &out); err != nil {
			return Conversion{}, err
		}
		return out, nil
	}
}

// Options configure a Flow.
type Options struct {
	Config     srvconfig.Config
	ConfigPath string
	Exchange   Exchanger
	Installed  func(ctx context.Context, appID int64, pem []byte, owner string) (bool, error)
	UI         http.Handler
	Log        *slog.Logger
	Now        func() time.Time
	Token      string
	OnCreated  func(slug string)
}

// Flow is the setup mode: one token, one pending manifest state and the handlers that serve them.
type Flow struct {
	opt     Options
	token   string
	expires time.Time

	mu      sync.Mutex
	state   string
	created *created
}

type created struct {
	appID int64
	slug  string
	pem   []byte
}

// New starts a setup session with a fresh random token that expires after one hour.
func New(o Options) (*Flow, error) {
	if o.Config.Setup.SecretsDir == "" {
		return nil, errors.New("setup: setup.secrets_dir is required")
	}
	if o.ConfigPath == "" {
		return nil, errors.New("setup: the config file path is required")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Installed == nil {
		o.Installed = AppInstalled(o.Config.GitHub.APIURL)
	}
	if o.Exchange == nil {
		o.Exchange = GitHubExchanger(o.Config.GitHub.APIURL)
	}
	token := o.Token
	if token == "" {
		token = httpx.RandomToken(tokenBytes)
	}
	return &Flow{opt: o, token: token, expires: o.Now().Add(tokenTTL)}, nil
}

// SetupURL is the one-time URL the operator opens.
func (f *Flow) SetupURL() string {
	return strings.TrimRight(f.opt.Config.PublicURL, "/") + "/setup?token=" + url.QueryEscape(f.token)
}

// Expires is when the token stops working.
func (f *Flow) Expires() time.Time { return f.expires }

// Handler serves the setup endpoints and the web UI; it exists only while setup mode runs.
func (f *Flow) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /setup", f.status)
	mux.HandleFunc("POST /api/setup/manifest", f.manifest)
	mux.HandleFunc("GET "+callbackPath, f.callback)
	if f.opt.UI != nil {
		mux.Handle("/", f.opt.UI)
	}
	return f.secure(mux)
}

func (f *Flow) policy() string {
	web := strings.TrimRight(srvconfig.WebBase(f.opt.Config.GitHub.APIURL), "/")
	return strings.Replace(guard.ContentSecurityPolicy, "form-action 'self'", "form-action 'self' "+web, 1)
}

func (f *Flow) secure(next http.Handler) http.Handler {
	csp := f.policy()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (f *Flow) tokenOK(presented string) bool {
	if !f.opt.Now().Before(f.expires) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(presented), []byte(f.token)) == 1
}

func (f *Flow) deny(w http.ResponseWriter, r *http.Request, event string) {
	f.opt.Log.Warn("audit", "event", event, "outcome", "deny")
	httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
}

func wantsPage(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	return strings.Contains(accept, "text/html") && !strings.Contains(accept, "application/json")
}

// StatusBody is the JSON of GET /setup.
type StatusBody struct {
	State           string            `json:"state"`
	PublicURL       string            `json:"public_url"`
	Org             string            `json:"org"`
	ManifestPostURL string            `json:"manifest_post_url"`
	Permissions     map[string]string `json:"permissions"`
	InstallURL      string            `json:"install_url,omitempty"`
	RestartRequired bool              `json:"restart_required,omitempty"`
	ExpiresAt       string            `json:"expires_at"`
}

func (f *Flow) status(w http.ResponseWriter, r *http.Request) {
	if !f.tokenOK(r.URL.Query().Get("token")) {
		f.deny(w, r, "setup.denied")
		return
	}
	if wantsPage(r) && f.opt.UI != nil {
		f.opt.UI.ServeHTTP(w, r)
		return
	}
	body := StatusBody{
		State:           StateNeedsApp,
		PublicURL:       f.opt.Config.PublicURL,
		Org:             strings.Join(f.opt.Config.Org, ","),
		ManifestPostURL: strings.TrimRight(f.opt.Config.PublicURL, "/") + "/api/setup/manifest",
		Permissions:     f.newManifest("").Permissions,
		ExpiresAt:       f.expires.UTC().Format(time.RFC3339),
	}
	f.mu.Lock()
	c := f.created
	f.mu.Unlock()
	if c != nil {
		body.State, body.RestartRequired = StateAppCreated, true
		body.InstallURL = f.installURL(c.slug)
		if f.installed(r.Context(), c) {
			body.State = StateDone
		}
	}
	httpx.WriteJSON(w, http.StatusOK, body)
}

func (f *Flow) installed(ctx context.Context, c *created) bool {
	if f.opt.Installed == nil || len(f.opt.Config.Org) == 0 {
		return false
	}
	ok, err := f.opt.Installed(ctx, c.appID, c.pem, strings.ToLower(f.opt.Config.Org[0]))
	return err == nil && ok
}

func (f *Flow) installURL(slug string) string {
	return strings.TrimRight(srvconfig.WebBase(f.opt.Config.GitHub.APIURL), "/") + "/apps/" + url.PathEscape(slug) + "/installations/new"
}

// Manifest is the GitHub App manifest posted to github.com.
type Manifest struct {
	Name         string            `json:"name"`
	URL          string            `json:"url"`
	RedirectURL  string            `json:"redirect_url"`
	CallbackURLs []string          `json:"callback_urls"`
	HookAttrs    HookAttributes    `json:"hook_attributes"`
	Public       bool              `json:"public"`
	Permissions  map[string]string `json:"default_permissions"`
	Events       []string          `json:"default_events"`
}

// HookAttributes is the webhook of the manifest.
type HookAttributes struct {
	URL    string `json:"url"`
	Active bool   `json:"active"`
}

// ManifestRequest is the body of POST /api/setup/manifest.
type ManifestRequest struct {
	Token     string `json:"token"`
	OwnerType string `json:"owner_type"`
	Owner     string `json:"owner"`
}

// ManifestReply is the answer of POST /api/setup/manifest: post the manifest to post_url as the form field manifest.
type ManifestReply struct {
	PostURL  string   `json:"post_url"`
	Manifest Manifest `json:"manifest"`
}

func (f *Flow) newManifest(name string) Manifest {
	base := strings.TrimRight(f.opt.Config.PublicURL, "/")
	return Manifest{
		Name:         name,
		URL:          base,
		RedirectURL:  base + callbackPath,
		CallbackURLs: []string{base + "/auth/callback", base + "/auth/link/callback"},
		HookAttrs:    HookAttributes{URL: base + "/api/webhook", Active: true},
		Permissions: map[string]string{
			"actions": "read", "checks": "read", "contents": "read",
			"metadata": "read", "pull_requests": "read", "members": "read",
		},
		Events: []string{"workflow_run", "workflow_job", "check_run", "pull_request"},
	}
}

func (f *Flow) manifest(w http.ResponseWriter, r *http.Request) {
	var req ManifestRequest
	if !httpx.DecodeJSON(w, r, maxBody, true, &req, "invalid request") {
		return
	}
	if !f.tokenOK(req.Token) {
		f.deny(w, r, "setup.denied")
		return
	}
	web := strings.TrimRight(srvconfig.WebBase(f.opt.Config.GitHub.APIURL), "/")
	var post string
	switch req.OwnerType {
	case "org":
		if !rbac.TenantPattern.MatchString(req.Owner) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid owner")
			return
		}
		post = web + "/organizations/" + url.PathEscape(req.Owner) + "/settings/apps/new"
	case "user":
		post = web + "/settings/apps/new"
	default:
		httpx.WriteProblem(w, r, http.StatusBadRequest, "owner_type must be org or user")
		return
	}
	state := f.newState()
	f.mu.Lock()
	f.state = state
	f.mu.Unlock()
	f.opt.Log.Info("audit", "event", "setup.manifest.issued", "outcome", "allow", "owner_type", req.OwnerType)
	httpx.WriteJSON(w, http.StatusOK, ManifestReply{
		PostURL:  post + "?state=" + url.QueryEscape(state),
		Manifest: f.newManifest("mitoshi-" + strings.ToLower(strings.Map(alnum, httpx.RandomToken(8)))),
	})
}

func (f *Flow) sign(nonce string) string {
	mac := hmac.New(sha256.New, []byte(f.token))
	mac.Write([]byte("mitoshi-setup-state\x00" + nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

func (f *Flow) newState() string {
	nonce := httpx.RandomToken(tokenBytes)
	return nonce + "." + f.sign(nonce)
}

func (f *Flow) stateSigned(presented string) bool {
	nonce, sig, ok := strings.Cut(presented, ".")
	return ok && subtle.ConstantTimeCompare([]byte(sig), []byte(f.sign(nonce))) == 1
}

func (f *Flow) takeState(presented string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state == "" || subtle.ConstantTimeCompare([]byte(presented), []byte(f.state)) != 1 {
		return false
	}
	f.state = ""
	return true
}

func alnum(r rune) rune {
	if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
		return r
	}
	return -1
}

func (f *Flow) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if !f.opt.Now().Before(f.expires) {
		f.deny(w, r, "setup.callback.denied")
		return
	}
	if !f.stateSigned(q.Get("state")) {
		f.deny(w, r, "setup.callback.denied")
		return
	}
	if !f.takeState(q.Get("state")) {
		f.opt.Log.Warn("audit", "event", "setup.callback.denied", "outcome", "deny", "reason", "state")
		f.fail(w, r, ErrInvalidState)
		return
	}
	if q.Get("code") == "" {
		f.opt.Log.Warn("audit", "event", "setup.callback.denied", "outcome", "deny", "reason", "github_refused", "github_error", q.Get("error"))
		f.fail(w, r, ErrGitHubRefused)
		return
	}
	conv, err := f.opt.Exchange(r.Context(), q.Get("code"))
	if err == nil && (conv.ID <= 0 || conv.PEM == "" || conv.ClientID == "" || conv.ClientSecret == "" || conv.WebhookSecret == "") {
		err = errors.New("GitHub reply is missing credentials")
	}
	if err == nil {
		err = f.store(conv)
	}
	if err != nil {
		f.opt.Log.Error("audit", "event", "setup.app.failed", "outcome", "error", "err", redactErr(err))
		f.fail(w, r, ErrExchangeFailed)
		return
	}
	f.mu.Lock()
	f.created = &created{appID: conv.ID, slug: conv.Slug, pem: []byte(conv.PEM)}
	f.mu.Unlock()
	if f.opt.OnCreated != nil {
		f.opt.OnCreated(conv.Slug)
	}
	f.opt.Log.Info("audit", "event", "setup.app.created", "outcome", "allow", "app_id", conv.ID, "slug", conv.Slug)
	http.Redirect(w, r, f.setupPath(), http.StatusSeeOther)
}

func (f *Flow) fail(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, f.setupPath()+"&error="+url.QueryEscape(code), http.StatusSeeOther)
}

func (f *Flow) setupPath() string {
	return strings.TrimRight(f.opt.Config.PublicURL, "/") + "/setup?token=" + url.QueryEscape(f.token)
}

func redactErr(err error) string {
	var api *github.APIError
	if errors.As(err, &api) {
		return fmt.Sprintf("github status %d", api.Status)
	}
	return "storing or converting the app failed"
}

func (f *Flow) store(c Conversion) error {
	dir := f.opt.Config.Setup.SecretsDir
	if err := os.MkdirAll(dir, secretsDir); err != nil {
		return fmt.Errorf("creating the secrets directory: %w", errors.Unwrap(err))
	}
	if err := os.Chmod(dir, secretsDir); err != nil {
		return errors.New("securing the secrets directory failed")
	}
	session := httpx.RandomToken(tokenBytes)
	files := map[string]string{appPEMFile: c.PEM, webhookFile: c.WebhookSecret, clientFile: c.ClientSecret}
	if _, err := os.Stat(filepath.Join(dir, sessionFile)); err != nil {
		files[sessionFile] = session
	}
	for name, v := range files {
		if err := writePrivate(filepath.Join(dir, name), []byte(v)); err != nil {
			return err
		}
	}
	update := map[string]any{
		"github": map[string]any{
			"app_id":              c.ID,
			"private_key_file":    filepath.Join(dir, appPEMFile),
			"client_id":           c.ClientID,
			"client_secret_file":  filepath.Join(dir, clientFile),
			"webhook_secret_file": filepath.Join(dir, webhookFile),
		},
		"session_key_file": filepath.Join(dir, sessionFile),
	}
	return config.SaveKeys(f.opt.ConfigPath, update, f.checkConfig)
}

func (f *Flow) checkConfig(name string, doc []byte) error {
	if _, err := srvconfig.ParseNamed(name, doc); err != nil {
		return fmt.Errorf("the updated config would not load: %w", err)
	}
	return nil
}

// AppInstalled reports whether the app of the credentials is installed on owner, asking the GitHub API at apiURL.
func AppInstalled(apiURL string) func(ctx context.Context, appID int64, pem []byte, owner string) (bool, error) {
	return func(ctx context.Context, appID int64, pem []byte, owner string) (bool, error) {
		tokens, err := github.NewOrgTokens(github.AppCredentials{AppID: appID, PrivateKeyPEM: pem}, apiURL)
		if err != nil {
			return false, err
		}
		if _, err := tokens.InstallationOf(ctx, owner); err != nil {
			if errors.Is(err, github.ErrNoInstallation) {
				return false, nil
			}
			return false, err
		}
		return true, nil
	}
}

func writePrivate(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".secret-*")
	if err != nil {
		return errors.New("writing a secret file failed")
	}
	name := tmp.Name()
	fail := func() error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return errors.New("writing a secret file failed")
	}
	if err := tmp.Chmod(secretsMode); err != nil {
		return fail()
	}
	if _, err := tmp.Write(data); err != nil {
		return fail()
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return errors.New("writing a secret file failed")
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return errors.New("writing a secret file failed")
	}
	return nil
}
