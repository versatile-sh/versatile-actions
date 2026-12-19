package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auditlog"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// Cookie names and the lifetimes the session and repository-read caches rely on.
const (
	SessionCookie  = "mitoshi_session"
	OAuthCookie    = "mitoshi_oauth"
	SessionTTL     = 12 * time.Hour
	oauthTTL       = 10 * time.Minute
	ReadCacheTTL   = 60 * time.Second
	readErrorTTL   = 5 * time.Second
	maxReadCache   = 10000
	maxReaders     = 256
	readerTTL      = 10 * time.Minute
	RotateGrace    = 2 * time.Minute
	deprovisionTTL = 30 * 24 * time.Hour
)

// Auth runs the GitHub OAuth web flow; sessions, pending sign-ins and links live in State, in memory unless a shared store is set.
type Auth struct {
	Key          []byte
	ClientID     string
	ClientSecret string
	PublicURL    string
	WebBase      string
	Scope        string
	HTTP         *http.Client
	Now          func() time.Time
	NewClient    func(token string) core.RepoReader
	Secure       bool
	IDP          IdentityProvider
	IDPs         map[string]IdentityProvider
	Providers    []ProviderInfo
	Bindings     *rbac.BindingStore
	Implicit     func(login string) []rbac.Grant
	Device       *DeviceFlow
	Membership   MembershipSource
	RefreshEvery time.Duration
	StaticLinks  map[string]string
	SessionTTL   time.Duration
	IdleTimeout  time.Duration
	State        *state.Stores
	Log          *slog.Logger

	refreshMu sync.Mutex
	mu        sync.Mutex
	once      sync.Once
	reads     map[string]readEntry
	readers   map[string]readerEntry
}

// Handlers serves the login, callback, link, logout and device endpoints and resolves the live session of a request.
type Handlers struct {
	Auth           *Auth
	Audit          *auditlog.Writer
	Log            *slog.Logger
	Limiter        *httpx.Limiter
	TrustedProxies []netip.Prefix
}

// Session is one signed-in person: the identity, the token and the grants a request is authorized with.
type Session struct {
	sid    string
	login  string
	token  string
	sub    string
	email  string
	groups []string
	claims map[string]string
	linked bool
	cap    time.Time
	exp    time.Time

	provider  string
	grants    []rbac.Grant
	orgs      []string
	teams     []string
	since     time.Time
	refreshed time.Time
	seen      time.Time
	gen       uint64
	retryAt   time.Time
}

// IdentityProvider is the single sign-in port the OAuth flow drives; the root adapts the OpenID Connect client to it.
type IdentityProvider interface {
	AuthorizeURL(ctx context.Context, state, nonce, verifier string) (string, error)
	Exchange(ctx context.Context, code, verifier, nonce string) (Identity, error)
}

// Identity is the verified result of an identity provider sign-in.
type Identity struct {
	Subject  string
	Email    string
	Groups   []string
	Claims   map[string]string
	AuthTime time.Time
}

const (
	maxIDPAge  = 12 * time.Hour
	kindGitHub = "github"
	kindIDP    = "idp"
	kindLink   = "link"
)

type pendingAuth struct {
	kind     string
	verifier string
	nonce    string
	sid      string
	provider string
	exp      time.Time
}

type readerEntry struct {
	r   core.RepoReader
	exp time.Time
}

func (a *Auth) readerFor(token string) core.RepoReader {
	sum := sha256.Sum256([]byte(token))
	id := hex.EncodeToString(sum[:])
	now := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.readers == nil {
		a.readers = map[string]readerEntry{}
	}
	if e, ok := a.readers[id]; ok && now.Before(e.exp) {
		return e.r
	}
	if len(a.readers) >= maxReaders {
		clear(a.readers)
	}
	r := a.NewClient(token)
	a.readers[id] = readerEntry{r: r, exp: now.Add(readerTTL)}
	return r
}

func (p pendingAuth) loginState() state.LoginState {
	return state.LoginState{Kind: p.kind, Verifier: p.verifier, Nonce: p.nonce, SID: p.sid, Provider: p.provider}
}

func pendingOf(l state.LoginState) pendingAuth {
	return pendingAuth{kind: l.Kind, verifier: l.Verifier, nonce: l.Nonce, sid: l.SID, provider: l.Provider}
}

type readEntry struct {
	ok   bool
	meta RepoMeta
	exp  time.Time
}

// RepoMeta holds the repository attributes GitHub reports to the user's own token.
type RepoMeta struct {
	Owner      string
	Name       string
	Topics     []string
	Visibility string
	Complete   bool
}

func (a *Auth) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Init prepares the shared state stores; it is safe to call more than once.
func (a *Auth) Init() {
	a.once.Do(func() {
		a.mu.Lock()
		a.reads = map[string]readEntry{}
		if a.State == nil {
			a.State = state.NewMemory()
		}
		a.mu.Unlock()
		a.State.Notify.Subscribe(state.TopicPermissions, a.purgeNotified)
	})
}

func (a *Auth) logger() *slog.Logger {
	if a.Log != nil {
		return a.Log
	}
	return slog.New(slog.NewJSONHandler(core.Discard{}, nil))
}

func (a *Auth) stateCtx(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), core.StateTimeout)
}

func (a *Auth) sign(payload string) string {
	m := hmac.New(sha256.New, a.Key)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// Unsign returns the payload of a signed cookie value, or false when the signature does not match.
func (a *Auth) Unsign(value string) (string, bool) {
	p, s, ok := strings.Cut(value, ".")
	if !ok {
		return "", false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(p)
	if err != nil {
		return "", false
	}
	got, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil {
		return "", false
	}
	m := hmac.New(sha256.New, a.Key)
	m.Write(raw)
	if !hmac.Equal(got, m.Sum(nil)) {
		return "", false
	}
	return string(raw), true
}

func (a *Auth) ttl() time.Duration {
	if a.SessionTTL > 0 {
		return a.SessionTTL
	}
	return SessionTTL
}

func (a *Auth) cookie(name, value string, ttl time.Duration) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: a.Secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds()),
	}
}

func sessionValue(r *http.Request) string {
	if c, err := r.Cookie(SessionCookie); err == nil {
		return c.Value
	}
	return httpx.Bearer(r)
}

func (a *Auth) requestSID(r *http.Request) string {
	payload, ok := a.Unsign(sessionValue(r))
	if !ok {
		return ""
	}
	sid, _, _ := strings.Cut(payload, "|")
	return sid
}

func (a *Auth) session(r *http.Request) (*Session, bool) {
	value := sessionValue(r)
	if value == "" {
		return nil, false
	}
	payload, ok := a.Unsign(value)
	if !ok {
		return nil, false
	}
	sid, expStr, ok := strings.Cut(payload, "|")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if !ok || err != nil || !a.now().Before(time.Unix(exp, 0)) {
		return nil, false
	}
	a.Init()
	ctx, cancel := a.stateCtx(r.Context())
	defer cancel()
	now := a.now()
	s, ok := a.load(ctx, sid)
	if !ok {
		return nil, false
	}
	if a.IdleTimeout > 0 && !now.Before(s.seen.Add(a.IdleTimeout)) {
		_, _, _ = a.State.Sessions.Delete(ctx, s.sid)
		return nil, false
	}
	s.seen = now
	if err := a.State.Sessions.Touch(ctx, s.sid, now); err != nil {
		a.logger().Warn("session touch failed", "err", err.Error())
	}
	return s, true
}

func (a *Auth) load(ctx context.Context, sid string) (*Session, bool) {
	rec, ok, err := a.State.Sessions.Get(ctx, sid, a.now())
	if err != nil {
		a.logger().Warn("session read failed", "err", err.Error())
		return nil, false
	}
	if !ok {
		return nil, false
	}
	s, err := sessionOf(rec)
	if err != nil {
		a.logger().Warn("session unreadable", "err", err.Error())
		return nil, false
	}
	return s, true
}

func (a *Auth) putSession(ctx context.Context, s *Session) (string, time.Time, error) {
	a.Init()
	ctx, cancel := a.stateCtx(ctx)
	defer cancel()
	now := a.now()
	s.sid = httpx.RandomToken(24)
	if s.exp.IsZero() {
		s.exp = now.Add(a.ttl())
	}
	s.seen = now
	if s.since.IsZero() {
		s.since = now
	}
	s.refreshed = now
	if a.Bindings != nil {
		s.gen = a.Bindings.Gen()
	}
	rec, err := s.record()
	if err != nil {
		return "", time.Time{}, err
	}
	if err := a.State.Sessions.Put(ctx, rec); err != nil {
		return "", time.Time{}, err
	}
	return s.sid + "|" + strconv.FormatInt(s.exp.Unix(), 10), s.exp, nil
}

func (a *Auth) setSessionCookie(w http.ResponseWriter, value string, exp time.Time) {
	http.SetCookie(w, a.cookie(SessionCookie, a.sign(value), exp.Sub(a.now())))
}

func (a *Auth) dropSession(r *http.Request) (actor, login string) {
	sid := a.requestSID(r)
	if sid == "" {
		return "", ""
	}
	a.Init()
	ctx, cancel := a.stateCtx(r.Context())
	defer cancel()
	gone, ok, err := a.State.Sessions.Delete(ctx, sid)
	if err != nil {
		a.logger().Warn("session delete failed", "err", err.Error())
		return "", ""
	}
	if !ok {
		return "", ""
	}
	return ActorOf(User{Login: gone.Login, Sub: gone.Sub}), gone.Login
}

// User identifies a logged-in person and carries the token of their own session.
type User struct {
	Login  string
	Sub    string
	Email  string
	Groups []string
	Claims map[string]string
	Grants []rbac.Grant
	token  string
}

// Authorizer decides whether a user may read a repository; OIDC, RBAC or ABAC plug in here.
type Authorizer interface {
	CanRead(ctx context.Context, user User, repo string) (bool, error)
}

// CanRead checks the repository with the user's own token and caches the answer for 60 s.
func (a *Auth) CanRead(ctx context.Context, u User, repo string) (bool, error) {
	_, ok := a.RepoInfo(ctx, u, repo)
	return ok, nil
}

// RepoInfo reads the repository with the user's own token; ok is false when GitHub refuses it. Cached for 60 s.
func (a *Auth) RepoInfo(ctx context.Context, u User, repo string) (RepoMeta, bool) {
	key := u.Login + "\x00" + strings.ToLower(repo)
	a.Init()
	a.mu.Lock()
	now := a.now()
	if e, ok := a.reads[key]; ok && now.Before(e.exp) {
		a.mu.Unlock()
		return e.meta, e.ok
	}
	a.mu.Unlock()
	var out struct {
		Private    *bool     `json:"private"`
		Visibility string    `json:"visibility"`
		Topics     *[]string `json:"topics"`
	}
	err := a.readerFor(u.token).GetJSON(ctx, "/repos/"+repo, &out)
	ok := err == nil
	owner, name, _ := strings.Cut(repo, "/")
	meta := RepoMeta{Owner: strings.ToLower(owner), Name: name}
	if ok {
		meta.Visibility = strings.ToLower(out.Visibility)
		if meta.Visibility == "" && out.Private != nil {
			meta.Visibility = map[bool]string{true: "private", false: "public"}[*out.Private]
		}
		if out.Topics != nil {
			meta.Topics = *out.Topics
		}
		meta.Complete = meta.Visibility != "" && out.Topics != nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.reads) >= maxReadCache {
		clear(a.reads)
	}
	ttl := ReadCacheTTL
	if transientReadError(err) {
		ttl = readErrorTTL
	}
	a.reads[key] = readEntry{ok: ok, meta: meta, exp: now.Add(ttl)}
	return meta, ok
}

func transientReadError(err error) bool {
	if err == nil {
		return false
	}
	var api *github.APIError
	if errors.As(err, &api) {
		return api.Status >= http.StatusInternalServerError || api.Status == http.StatusTooManyRequests
	}
	return true
}

// PurgeUser forgets the cached repository permissions of one user on every replica.
func (a *Auth) PurgeUser(login string) {
	a.Init()
	a.purgeNotified(login)
	a.State.Notify.Publish(state.TopicPermissions, login)
}

// PurgeAll forgets every cached repository permission on every replica.
func (a *Auth) PurgeAll() {
	a.Init()
	a.purgeNotified(state.AllIDs)
	a.State.Notify.Publish(state.TopicPermissions, state.AllIDs)
}

// CachedReads counts the cached repository reads whose key starts with prefix.
func (a *Auth) CachedReads(prefix string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for k := range a.reads {
		if strings.HasPrefix(k, prefix) {
			n++
		}
	}
	return n
}

func (a *Auth) purgeNotified(login string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if login == state.AllIDs {
		clear(a.reads)
		return
	}
	for k := range a.reads {
		if strings.HasPrefix(k, login+"\x00") {
			delete(a.reads, k)
		}
	}
}

func (a *Auth) startFlow(ctx context.Context, w http.ResponseWriter, p pendingAuth) (st string, out pendingAuth, err error) {
	a.Init()
	st = httpx.RandomToken(24)
	now := a.now()
	p.verifier = httpx.RandomToken(48)
	p.exp = now.Add(oauthTTL)
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	if err := a.State.Logins.Put(sctx, st, p.loginState(), p.exp); err != nil {
		return "", pendingAuth{}, err
	}
	http.SetCookie(w, a.cookie(OAuthCookie, a.sign(st+"|"+strconv.FormatInt(p.exp.Unix(), 10)), oauthTTL))
	return st, p, nil
}

func (a *Auth) githubURL(state, verifier, callback string) string {
	q := url.Values{}
	q.Set("client_id", a.ClientID)
	q.Set("redirect_uri", strings.TrimRight(a.PublicURL, "/")+callback)
	q.Set("state", state)
	q.Set("code_challenge", PKCEChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	if a.Scope != "" {
		q.Set("scope", a.Scope)
	}
	return strings.TrimRight(a.WebBase, "/") + "/login/oauth/authorize?" + q.Encode()
}

func (a *Auth) begin(ctx context.Context, w http.ResponseWriter) (string, error) {
	state, p, err := a.startFlow(ctx, w, pendingAuth{kind: kindGitHub})
	if err != nil {
		return "", err
	}
	return a.githubURL(state, p.verifier, "/auth/callback"), nil
}

func (a *Auth) beginIDP(ctx context.Context, w http.ResponseWriter, idp IdentityProvider, id string) (string, error) {
	state, p, err := a.startFlow(ctx, w, pendingAuth{kind: kindIDP, nonce: httpx.RandomToken(24), provider: id})
	if err != nil {
		return "", err
	}
	return idp.AuthorizeURL(ctx, state, p.nonce, p.verifier)
}

var (
	errNoAccess   = errors.New("no access binding matches")
	errOAuth      = errors.New("oauth failed")
	errLinkNeeded = errors.New("account link required")
	errLinkDenied = errors.New("account link refused")
)

func (a *Auth) takePending(w http.ResponseWriter, r *http.Request, kind string) (pendingAuth, url.Values, error) {
	c, err := r.Cookie(OAuthCookie)
	if err != nil {
		return pendingAuth{}, nil, errOAuth
	}
	payload, ok := a.Unsign(c.Value)
	if !ok {
		return pendingAuth{}, nil, errOAuth
	}
	state, expStr, _ := strings.Cut(payload, "|")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || !a.now().Before(time.Unix(exp, 0)) {
		return pendingAuth{}, nil, errOAuth
	}
	q := r.URL.Query()
	if q.Get("state") == "" || !hmac.Equal([]byte(q.Get("state")), []byte(state)) || q.Get("code") == "" {
		return pendingAuth{}, nil, errOAuth
	}
	a.Init()
	sctx, cancel := a.stateCtx(r.Context())
	defer cancel()
	ls, ok, err := a.State.Logins.Take(sctx, state, a.now())
	if err != nil {
		a.logger().Warn("login state read failed", "err", err.Error())
		return pendingAuth{}, nil, errOAuth
	}
	p := pendingOf(ls)
	if !ok || p.kind != kind {
		return pendingAuth{}, nil, errOAuth
	}
	http.SetCookie(w, &http.Cookie{Name: OAuthCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.Secure})
	return p, q, nil
}

func (a *Auth) githubLogin(ctx context.Context, code, verifier, callback string) (login, token string, err error) {
	token, err = a.exchange(ctx, code, verifier, callback)
	if err != nil {
		return "", "", errOAuth
	}
	var u struct {
		Login string `json:"login"`
	}
	if err := a.NewClient(token).GetJSON(ctx, "/user", &u); err != nil || u.Login == "" {
		return "", "", errOAuth
	}
	return u.Login, token, nil
}

func (a *Auth) finish(ctx context.Context, w http.ResponseWriter, r *http.Request) (string, error) {
	p, q, err := a.takePending(w, r, kindGitHub)
	if err != nil {
		return "", err
	}
	login, token, err := a.githubLogin(ctx, q.Get("code"), p.verifier, "/auth/callback")
	if err != nil {
		return "", err
	}
	s := &Session{login: login, token: token, linked: true, provider: GitHubProvider}
	if err := a.admit(ctx, s); err != nil {
		return login, err
	}
	value, exp, err := a.putSession(ctx, s)
	if err != nil {
		a.logger().Warn("session not stored", "err", err.Error())
		return login, errOAuth
	}
	a.setSessionCookie(w, value, exp)
	return login, nil
}

func (a *Auth) admit(ctx context.Context, s *Session) error {
	if a.Bindings == nil {
		if a.Implicit != nil {
			s.grants = a.Implicit(s.login)
		}
		return nil
	}
	if err := a.loadMembership(ctx, s); err != nil {
		return errOAuth
	}
	s.grants = a.resolveGrants(s)
	if len(s.grants) == 0 {
		return errNoAccess
	}
	return nil
}

func (a *Auth) finishIDP(ctx context.Context, w http.ResponseWriter, r *http.Request, idp IdentityProvider, id string) (string, error) {
	p, q, err := a.takePending(w, r, kindIDP)
	if err != nil {
		return "", err
	}
	if p.provider != id {
		return "", errOAuth
	}
	ident, err := idp.Exchange(ctx, q.Get("code"), p.verifier, p.nonce)
	if err != nil {
		return "", errOAuth
	}
	if a.isRevoked(ctx, ident.Subject, ident.Email) {
		return "", errLinkDenied
	}
	now := a.now()
	s := &Session{
		sub: ident.Subject, email: ident.Email, groups: ident.Groups, claims: ident.Claims, provider: id,
		cap: minTime(now.Add(a.ttl()), ident.AuthTime.Add(maxIDPAge)), exp: now.Add(oauthTTL),
	}
	if a.Bindings != nil {
		if s.grants = a.resolveGrants(s); len(s.grants) == 0 && !a.Bindings.NeedsGitHub(id) {
			return ident.Subject, errNoAccess
		}
	}
	value, exp, err := a.putSession(ctx, s)
	if err != nil {
		a.logger().Warn("session not stored", "err", err.Error())
		return ident.Subject, errOAuth
	}
	a.setSessionCookie(w, value, exp)
	return ident.Subject, nil
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func (a *Auth) isRevoked(ctx context.Context, subjects ...string) bool {
	a.Init()
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	hit, err := a.State.Revocations.Revoked(sctx, subjects, a.now())
	if err != nil {
		a.logger().Warn("revocation check failed", "err", err.Error())
		return true
	}
	return hit
}

func (a *Auth) beginLink(ctx context.Context, w http.ResponseWriter, r *http.Request) (string, error) {
	sess, ok := a.session(r)
	if !ok || sess.sub == "" || sess.linked {
		return "", errLinkNeeded
	}
	st, p, err := a.startFlow(ctx, w, pendingAuth{kind: kindLink, sid: sess.sid})
	if err != nil {
		return "", err
	}
	return a.githubURL(st, p.verifier, "/auth/link/callback"), nil
}

func (a *Auth) finishLink(ctx context.Context, w http.ResponseWriter, r *http.Request) (sub, login string, err error) {
	sess, ok := a.session(r)
	if !ok || sess.sub == "" || sess.linked {
		return "", "", errOAuth
	}
	p, q, err := a.takePending(w, r, kindLink)
	if err != nil || p.sid != sess.sid {
		return "", "", errOAuth
	}
	login, token, err := a.githubLogin(ctx, q.Get("code"), p.verifier, "/auth/link/callback")
	if err != nil {
		return "", "", err
	}
	if err := a.bindLink(ctx, sess, login); err != nil {
		return sess.sub, login, err
	}
	linked := &Session{
		login: login, token: token, sub: sess.sub, email: sess.email, groups: sess.groups,
		claims: sess.claims, linked: true, cap: sess.cap, exp: sess.cap, provider: sess.provider,
	}
	if err := a.admit(ctx, linked); err != nil {
		return sess.sub, login, err
	}
	value, exp, err := a.putSession(ctx, linked)
	if err != nil {
		a.logger().Warn("session not stored", "err", err.Error())
		return sess.sub, login, errOAuth
	}
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	_, _, _ = a.State.Sessions.Delete(sctx, sess.sid)
	a.setSessionCookie(w, value, exp)
	return sess.sub, login, nil
}

func (a *Auth) bindLink(ctx context.Context, sess *Session, login string) error {
	lower := strings.ToLower(login)
	if a.isRevoked(ctx, sess.sub, sess.email) {
		return errLinkDenied
	}
	for _, key := range []string{strings.ToLower(sess.sub), sess.email} {
		if want, ok := a.StaticLinks[key]; ok && key != "" && want != lower {
			return errLinkDenied
		}
	}
	sctx, cancel := a.stateCtx(ctx)
	defer cancel()
	if err := a.State.Links.Bind(sctx, sess.sub, lower); err != nil {
		if !errors.Is(err, state.ErrLinkConflict) {
			a.logger().Warn("identity link not stored", "err", err.Error())
		}
		return errLinkDenied
	}
	return nil
}

// RevokeSubject drops every session of an IDP user (by subject or email), blocks their sign-in for ten minutes and forgets their cached permissions.
func (a *Auth) RevokeSubject(id string) int { return a.revokeSubject(id, oauthTTL) }

// DeprovisionSubject is RevokeSubject for an identity provider deprovision call: the sign-in stays blocked for 30 days, even when the person had no live session.
func (a *Auth) DeprovisionSubject(id string) int { return a.revokeSubject(id, deprovisionTTL) }

func (a *Auth) revokeSubject(id string, block time.Duration) int {
	a.Init()
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return 0
	}
	ctx, cancel := a.stateCtx(context.Background())
	defer cancel()
	until := a.now().Add(block)
	if err := a.State.Revocations.Revoke(ctx, id, until); err != nil {
		a.logger().Warn("revocation not stored", "err", err.Error())
	}
	gone, err := a.State.Sessions.DeleteBy(ctx, state.Selector{Subject: id})
	if err != nil {
		a.logger().Warn("sessions not revoked", "err", err.Error())
	}
	for _, s := range gone {
		if s.Sub != "" {
			_ = a.State.Revocations.Revoke(ctx, s.Sub, until)
		}
		if s.Login != "" {
			a.PurgeUser(s.Login)
		}
	}
	return len(gone)
}

func (a *Auth) exchange(ctx context.Context, code, verifier, callback string) (string, error) {
	form := url.Values{}
	form.Set("client_id", a.ClientID)
	form.Set("client_secret", a.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", strings.TrimRight(a.PublicURL, "/")+callback)
	form.Set("code_verifier", verifier)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.WebBase, "/")+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	hc := a.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK || out.Error != "" || out.AccessToken == "" {
		return "", fmt.Errorf("token exchange refused")
	}
	return out.AccessToken, nil
}

// HasIDP reports whether any identity provider is configured.
func (a *Auth) HasIDP() bool { return a.IDP != nil || len(a.IDPs) > 0 }

func (a *Auth) idpOf(id string) (IdentityProvider, bool) {
	if id == LegacyIDPID && a.IDP != nil {
		return a.IDP, true
	}
	idp, ok := a.IDPs[id]
	return idp, ok
}

// GitHubLoginAllowed reports whether GitHub sign-in is on offer.
func (a *Auth) GitHubLoginAllowed() bool {
	if a.IDP != nil {
		return false
	}
	if len(a.Providers) == 0 {
		return true
	}
	return slices.ContainsFunc(a.Providers, func(p ProviderInfo) bool { return p.ID == GitHubProvider })
}

func (a *Auth) defaultProvider() string {
	switch {
	case a.IDP != nil:
		return LegacyIDPID
	case len(a.Providers) == 1:
		return a.Providers[0].ID
	case len(a.Providers) == 0:
		return GitHubProvider
	}
	return ""
}

func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// Login starts the sign-in of the requested provider.
func (h *Handlers) Login(w http.ResponseWriter, r *http.Request) {
	a := h.Auth
	id := r.PathValue("provider")
	if id == "" {
		id = a.defaultProvider()
	}
	if id == "" {
		http.Redirect(w, r, "/#/login", http.StatusFound)
		return
	}
	if idp, ok := a.idpOf(id); ok {
		target, err := a.beginIDP(r.Context(), w, idp, id)
		if err != nil {
			h.Log.Warn("idp sign-in not started", "provider", id, "err", err.Error())
			httpx.WriteProblem(w, r, http.StatusBadGateway, "identity provider unavailable")
			return
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	if id == GitHubProvider && a.GitHubLoginAllowed() {
		target, err := a.begin(r.Context(), w)
		if err != nil {
			h.Log.Warn("login state not stored", "err", err.Error())
			httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "sign-in unavailable")
			return
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	httpx.WriteProblem(w, r, http.StatusNotFound, "unknown provider")
}

func (h *Handlers) loginFailed(w http.ResponseWriter, r *http.Request, who string, err error) {
	code, status, detail, action := "login_failed", http.StatusBadRequest, "login failed", "login.failed"
	if errors.Is(err, errNoAccess) {
		code, status, detail, action = "no_access", http.StatusForbidden, "no access binding matches this account", "login.denied"
	}
	if who == "" || action == "login.failed" {
		who = "anonymous"
	}
	h.Audit.Audit(r.Context(), who, action, "", "")
	if wantsHTML(r) {
		http.Redirect(w, r, "/#/login?error="+code, http.StatusSeeOther)
		return
	}
	httpx.WriteProblem(w, r, status, detail)
}

// Callback finishes a sign-in and stores the session.
func (h *Handlers) Callback(w http.ResponseWriter, r *http.Request) {
	a := h.Auth
	var who string
	var err error
	viaIDP := true
	if id := r.PathValue("provider"); id != "" {
		idp, ok := a.idpOf(id)
		if !ok {
			httpx.WriteProblem(w, r, http.StatusNotFound, "unknown provider")
			return
		}
		who, err = a.finishIDP(r.Context(), w, r, idp, id)
	} else if a.IDP != nil {
		who, err = a.finishIDP(r.Context(), w, r, a.IDP, LegacyIDPID)
	} else {
		viaIDP = false
		who, err = a.finish(r.Context(), w, r)
	}
	if err != nil {
		h.loginFailed(w, r, who, err)
		return
	}
	h.Auth.dropSession(r)
	h.Audit.Audit(r.Context(), who, "login", "", "")
	if viaIDP {
		http.Redirect(w, r, "/auth/link", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// Link starts linking a GitHub account to an identity provider session.
func (h *Handlers) Link(w http.ResponseWriter, r *http.Request) {
	target, err := h.Auth.beginLink(r.Context(), w, r)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "sign in with the identity provider first")
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// LinkCallback finishes linking a GitHub account.
func (h *Handlers) LinkCallback(w http.ResponseWriter, r *http.Request) {
	sub, login, err := h.Auth.finishLink(r.Context(), w, r)
	if err != nil {
		h.Audit.Audit(r.Context(), sub, "link.refused", login, "")
		if wantsHTML(r) {
			http.Redirect(w, r, "/#/login?error=link_refused", http.StatusSeeOther)
			return
		}
		httpx.WriteProblem(w, r, http.StatusForbidden, "account link refused")
		return
	}
	h.Audit.Audit(r.Context(), sub, "link", login, "")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// CSRFOK accepts a bearer request or a request whose Origin is the public URL.
func (h *Handlers) CSRFOK(r *http.Request) bool {
	return httpx.Bearer(r) != "" || h.OriginOK(r)
}

// OriginOK reports whether the Origin header is the public URL of the server.
func (h *Handlers) OriginOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	want, err := url.Parse(h.Auth.PublicURL)
	if err != nil {
		return false
	}
	return origin == want.Scheme+"://"+want.Host
}

// Logout drops the session and clears its cookie.
func (h *Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	if !h.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	if actor, login := h.Auth.dropSession(r); actor != "" {
		if login != "" {
			h.Auth.PurgeUser(login)
		}
		h.Audit.Audit(r.Context(), actor, "logout", "", "")
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: h.Auth.Secure})
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
