package server

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

const explainTimeout = 20 * time.Second

// GitHubReadFunc answers whether a login may read a repository; checked is false when GitHub could not be asked.
type GitHubReadFunc func(ctx context.Context, login, repo string) (read, checked bool, detail string)

// Explanation is the verdict of one access question and the rule behind each step.
type Explanation struct {
	Allow bool
	Steps []string
}

// ExplainAccess answers whether login may read repo under cfg and names the deciding rule of every step.
func ExplainAccess(ctx context.Context, cfg srvconfig.Config, login, repo string, gh GitHubReadFunc) (Explanation, error) {
	var e Explanation
	step := func(format string, a ...any) { e.Steps = append(e.Steps, fmt.Sprintf(format, a...)) }
	allow := true
	if !httpx.ValidRepo(repo) {
		return e, fmt.Errorf("invalid repository %q, want owner/name", repo)
	}
	if httpx.NewAllowlist(cfg.Repos).Allows(repo) {
		step("repos allowlist: allow (%s matches repos)", repo)
	} else {
		step("repos allowlist: deny (%s matches no entry of repos); the server never serves it", repo)
		allow = false
	}
	if read, checked, detail := gh(ctx, login, repo); !checked {
		step("github read: not checked (%s); the server asks GitHub with the person's own token at request time", detail)
	} else if read {
		step("github read: allow (%s)", detail)
	} else {
		step("github read: deny (%s); GitHub permission is always the ceiling", detail)
		allow = false
	}
	pol, err := cfg.LoadedPolicy()
	if err != nil {
		return e, err
	}
	var grants []rbac.Grant
	switch {
	case pol != nil:
		step("policy: policy rules decide; groups and claims come from the identity provider at sign-in and are not evaluated here")
	case cfg.Auth.Enforced():
		bindings, err := bindingsOf(cfg)
		if err != nil {
			return e, err
		}
		grants = rbac.ResolveBindings(bindings, rbac.Principal{Provider: "github", Login: login})
		pol = rbac.BindingsPolicy()
		step("bindings: matched %d binding(s) by login only; organization, team and group membership is read at sign-in and is not evaluated here", len(grants))
	case cfg.SimpleAccess():
		grants = cfg.AccessGrants(login)
		pol = rbac.BindingsPolicy()
		step("access: default_role=%s, %d grant(s) for %s%s", cfg.DefaultRole(), len(grants), login, grantSources(grants))
	default:
		step("policy: none configured; any signed-in person who passes the checks above may read")
		e.Allow = allow
		return e, nil
	}
	d := pol.Decide(rbac.Subject{Login: login, Grants: grants}, rbac.Resource{Owner: ownerOf(repo), Name: nameOf(repo)}, rbac.ActionReadRuns)
	verdict := "deny"
	if d.Allow {
		verdict = "allow"
	} else {
		allow = false
	}
	step("%s: %s (rule %s: %s)", rbac.ActionReadRuns, verdict, d.Rule, d.Reason)
	e.Allow = allow
	return e, nil
}

func grantSources(grants []rbac.Grant) string {
	if len(grants) == 0 {
		return ""
	}
	parts := make([]string, len(grants))
	for i, g := range grants {
		parts[i] = g.Role + " from " + g.Source
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func bindingsOf(cfg srvconfig.Config) ([]rbac.Binding, error) {
	if cfg.Auth.BindingsFile == "" {
		return cfg.Auth.Bindings, nil
	}
	store, err := rbac.NewBindingStore(cfg.Auth.Bindings, cfg.Auth.BindingsFile)
	if err != nil {
		return nil, err
	}
	return store.List(), nil
}

func ownerOf(repo string) string { o, _, _ := strings.Cut(repo, "/"); return o }
func nameOf(repo string) string  { _, n, _ := strings.Cut(repo, "/"); return n }

func appReadCheck(cfg srvconfig.Config) GitHubReadFunc {
	return func(ctx context.Context, login, repo string) (bool, bool, string) {
		if cfg.GitHub.AppID == 0 || cfg.GitHub.PrivateKeyFile == "" {
			return false, false, "no GitHub App is configured"
		}
		pem, err := os.ReadFile(cfg.GitHub.PrivateKeyFile)
		if err != nil {
			return false, false, "the app key could not be read"
		}
		install := cfg.GitHub.InstallationID
		if install == 0 {
			if install, err = installationOfOrg(ctx, cfg.GitHub, pem, cfg.Org); err != nil {
				return false, false, "the app installation could not be resolved"
			}
		}
		app := &github.AppTokens{AppID: cfg.GitHub.AppID, PrivateKeyPEM: pem, InstallationID: install, APIURL: cfg.GitHub.APIURL}
		token, err := app.Token(ctx)
		if err != nil {
			return false, false, "the app token could not be minted"
		}
		var out struct {
			Permission string `json:"permission"`
		}
		path := "/repos/" + repo + "/collaborators/" + url.PathEscape(login) + "/permission"
		if err := github.NewClient(token, cfg.GitHub.APIURL).GetJSON(ctx, path, &out); err != nil {
			return false, false, "GitHub did not answer the permission question"
		}
		if out.Permission == "" || out.Permission == "none" {
			return false, true, "GitHub reports no permission on " + repo
		}
		return true, true, "GitHub reports " + out.Permission + " permission"
	}
}

// MainAccess runs `mitoshi access explain`: it prints allow or deny and the rule that decided.
func MainAccess(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "explain" {
		say(stderr, "usage: mitoshi access explain --config file --user login --repo owner/name")
		return 2
	}
	fs := flag.NewFlagSet("access explain", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", "", "path of the team server config file")
	user := fs.String("user", "", "GitHub login of the person")
	repo := fs.String("repo", "", "repository as owner/name")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if *path == "" || *user == "" || *repo == "" {
		say(stderr, "usage: mitoshi access explain --config file --user login --repo owner/name")
		return 2
	}
	cfg, err := srvconfig.LoadConfig(*path)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, explainTimeout)
	defer cancel()
	ex, err := ExplainAccess(ctx, cfg, *user, *repo, appReadCheck(cfg))
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	say(stdout, fmt.Sprintf("user %s, repo %s", *user, *repo))
	for _, s := range ex.Steps {
		say(stdout, " ", s)
	}
	if ex.Allow {
		say(stdout, "result: allow")
		return 0
	}
	say(stdout, "result: deny")
	return 1
}
