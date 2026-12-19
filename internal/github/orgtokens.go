package github

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	missingInstallTTL = 5 * time.Minute
	quotaTTL          = 30 * time.Second
	maxOwners         = 512
)

var ownerName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,99}$`)

func validOwner(owner string) bool { return ownerName.MatchString(owner) }

// ErrNoInstallation reports that the GitHub App is not installed on an owner.
var ErrNoInstallation = errors.New("github: app is not installed on this owner")

// Quota is the rate limit an identity has left.
type Quota struct {
	Remaining int       `json:"remaining"`
	Limit     int       `json:"limit"`
	ResetAt   time.Time `json:"reset_at"`
}

type ownerEntry struct {
	tokens  *AppTokens
	missing time.Time
	quota   Quota
	quotaAt time.Time

	resolving chan struct{}
}

// OrgTokens mints installation tokens per owner (organisation or user) for one GitHub App.
type OrgTokens struct {
	creds  AppCredentials
	apiURL string

	mu     sync.Mutex
	owners map[string]*ownerEntry
	now    func() time.Time
	hc     *http.Client
}

// NewOrgTokens validates the key and returns a token source for the app installed on any number of owners.
func NewOrgTokens(c AppCredentials, apiURL string) (*OrgTokens, error) {
	if c.AppID <= 0 {
		return nil, errors.New("github: app id is required")
	}
	if _, err := parseKey(c.PrivateKeyPEM); err != nil {
		return nil, err
	}
	return &OrgTokens{creds: c, apiURL: apiURL, owners: map[string]*ownerEntry{}, now: time.Now}, nil
}

// Slug returns the app slug, or "" when unknown.
func (o *OrgTokens) Slug() string { return o.creds.Slug }

// AppID returns the numeric app id.
func (o *OrgTokens) AppID() int64 { return o.creds.AppID }

func (o *OrgTokens) newClient(token string) *Client {
	c := NewClient(token, o.apiURL)
	if o.hc != nil {
		c.hc = o.hc
	}
	return c
}

func (o *OrgTokens) makeRoomLocked() {
	if len(o.owners) < maxOwners {
		return
	}
	for k, e := range o.owners {
		if e.tokens == nil && e.resolving == nil {
			delete(o.owners, k)
		}
	}
	for k, e := range o.owners {
		if len(o.owners) < maxOwners {
			return
		}
		if e.resolving == nil {
			delete(o.owners, k)
		}
	}
}

func (o *OrgTokens) drop(owner string, e *ownerEntry) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.owners[owner] == e {
		delete(o.owners, owner)
	}
}

func (o *OrgTokens) entry(ctx context.Context, owner string) (*ownerEntry, error) {
	if !validOwner(owner) {
		return nil, ErrNoInstallation
	}
	for {
		o.mu.Lock()
		e := o.owners[owner]
		switch {
		case e != nil && e.tokens != nil:
			o.mu.Unlock()
			return e, nil
		case e != nil && e.resolving != nil:
			wait := e.resolving
			o.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		case e != nil && o.now().Sub(e.missing) < missingInstallTTL:
			o.mu.Unlock()
			return nil, ErrNoInstallation
		}
		o.makeRoomLocked()
		ne := &ownerEntry{resolving: make(chan struct{})}
		o.owners[owner] = ne
		o.mu.Unlock()
		id, err := o.installationID(ctx, owner)
		o.mu.Lock()
		close(ne.resolving)
		ne.resolving = nil
		switch {
		case errors.Is(err, ErrNoInstallation):
			ne.missing = o.now()
		case err != nil:
			if o.owners[owner] == ne {
				delete(o.owners, owner)
			}
		default:
			ne.tokens = &AppTokens{AppID: o.creds.AppID, PrivateKeyPEM: o.creds.PrivateKeyPEM, InstallationID: id, APIURL: o.apiURL, now: o.now, hc: o.hc}
		}
		o.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return ne, nil
	}
}

func gone(err error) bool {
	var api *APIError
	return errors.As(err, &api) && (api.Status == http.StatusNotFound || api.Status == http.StatusUnauthorized)
}

func (o *OrgTokens) token(ctx context.Context, owner string) (*ownerEntry, string, error) {
	for attempt := 0; ; attempt++ {
		e, err := o.entry(ctx, owner)
		if err != nil {
			return nil, "", err
		}
		tok, err := e.tokens.Token(ctx)
		if err == nil {
			return e, tok, nil
		}
		if attempt > 0 || !gone(err) {
			return nil, "", err
		}
		o.drop(owner, e)
	}
}

// InstallationOf returns the installation id of the app on owner, or ErrNoInstallation.
func (o *OrgTokens) InstallationOf(ctx context.Context, owner string) (int64, error) {
	if !validOwner(owner) {
		return 0, ErrNoInstallation
	}
	return o.installationID(ctx, owner)
}

func (o *OrgTokens) installationID(ctx context.Context, owner string) (int64, error) {
	key, err := parseKey(o.creds.PrivateKeyPEM)
	if err != nil {
		return 0, err
	}
	jwt, err := signJWT(key, o.creds.AppID, o.now())
	if err != nil {
		return 0, err
	}
	c := o.newClient(jwt)
	esc := url.PathEscape(owner)
	for _, kind := range []string{"orgs", "users"} {
		var out struct {
			ID int64 `json:"id"`
		}
		err := c.Send(ctx, http.MethodGet, "/"+kind+"/"+esc+"/installation", nil, &out)
		var api *APIError
		if errors.As(err, &api) && api.Status == http.StatusNotFound {
			continue
		}
		if err != nil {
			return 0, err
		}
		if out.ID == 0 {
			return 0, errors.New("github: installation id missing in reply")
		}
		return out.ID, nil
	}
	return 0, ErrNoInstallation
}

// TokenFor returns the installation token of owner, or "" when the app is not installed there so the caller falls back.
func (o *OrgTokens) TokenFor(ctx context.Context, owner string) (string, error) {
	_, tok, err := o.token(ctx, strings.ToLower(owner))
	if errors.Is(err, ErrNoInstallation) {
		return "", nil
	}
	return tok, err
}

// QuotaFor returns the core rate limit of the installation on owner, cached for 30 seconds; ok is false when the app is not installed.
func (o *OrgTokens) QuotaFor(ctx context.Context, owner string) (q Quota, ok bool, err error) {
	owner = strings.ToLower(owner)
	e, err := o.entry(ctx, owner)
	if errors.Is(err, ErrNoInstallation) {
		return Quota{}, false, nil
	}
	if err != nil {
		return Quota{}, false, err
	}
	o.mu.Lock()
	if !e.quotaAt.IsZero() && o.now().Sub(e.quotaAt) < quotaTTL {
		q = e.quota
		o.mu.Unlock()
		return q, true, nil
	}
	o.mu.Unlock()
	e, tok, err := o.token(ctx, owner)
	if errors.Is(err, ErrNoInstallation) {
		return Quota{}, false, nil
	}
	if err != nil {
		return Quota{}, false, err
	}
	var out struct {
		Resources struct {
			Core struct {
				Limit     int   `json:"limit"`
				Remaining int   `json:"remaining"`
				Reset     int64 `json:"reset"`
			} `json:"core"`
		} `json:"resources"`
	}
	if err := o.newClient(tok).GetJSON(ctx, "/rate_limit", &out); err != nil {
		return Quota{}, false, err
	}
	core := out.Resources.Core
	q = Quota{Remaining: core.Remaining, Limit: core.Limit, ResetAt: time.Unix(core.Reset, 0).UTC()}
	o.mu.Lock()
	e.quota, e.quotaAt = q, o.now()
	o.mu.Unlock()
	return q, true, nil
}

// OwnerOf returns the owner part of "owner/name", or "".
func OwnerOf(repo string) string {
	owner, _, ok := strings.Cut(repo, "/")
	if !ok {
		return ""
	}
	return owner
}

type ownerKey struct{}

func withOwner(ctx context.Context, owner string) context.Context {
	return context.WithValue(ctx, ownerKey{}, strings.ToLower(owner))
}

// UseApp makes the client authenticate requests about an owner with that owner's installation token, falling back to its own token.
func (c *Client) UseApp(o *OrgTokens) {
	c.tokenFor = o.TokenFor
}

func (c *Client) tokenForURL(ctx context.Context, rawURL string) (string, error) {
	if c.tokenFor == nil {
		return c.token, nil
	}
	owner := c.ownerOfURL(rawURL)
	if owner == "" {
		owner, _ = ctx.Value(ownerKey{}).(string)
	}
	if owner == "" {
		return c.token, nil
	}
	t, err := c.tokenFor(ctx, owner)
	if err != nil {
		return "", err
	}
	if t == "" {
		return c.token, nil
	}
	return t, nil
}

func (c *Client) ownerOfURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	b, err := url.Parse(c.base)
	if err != nil {
		return ""
	}
	path := strings.TrimPrefix(u.Path, strings.TrimRight(b.Path, "/"))
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		return ""
	}
	switch parts[0] {
	case "repos", "orgs", "users":
		return parts[1]
	}
	return ""
}
