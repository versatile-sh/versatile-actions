package srvconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// OrgList is the organizations of simple mode; the file may hold one name or a list.
type OrgList []string

// UnmarshalJSON accepts a single string or a list of strings.
func (o *OrgList) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var one string
		if err := json.Unmarshal(b, &one); err != nil {
			return err
		}
		*o = OrgList{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*o = many
	return nil
}

// AccessConfig sets who may do what when no policy or bindings are configured: GitHub read access stays the ceiling.
type AccessConfig struct {
	DefaultRole string   `json:"default_role"`
	Admins      []string `json:"admins"`
}

// Roles that default_role may name; none denies everyone except the admins.
const (
	DefaultRoleViewer     = "viewer"
	DefaultRoleMaintainer = "maintainer"
	DefaultRoleNone       = "none"
)

func (a AccessConfig) validate() error {
	switch a.DefaultRole {
	case "", DefaultRoleViewer, DefaultRoleMaintainer, DefaultRoleNone:
	default:
		return errors.New("config: access.default_role must be viewer, maintainer or none")
	}
	for _, l := range a.Admins {
		if !rbac.TenantPattern.MatchString(l) {
			return fmt.Errorf("config: invalid access.admins entry %q", l)
		}
	}
	return nil
}

// SetupConfig names where first-run setup keeps the secrets it receives from GitHub.
type SetupConfig struct {
	SecretsDir string `json:"secrets_dir"`
}

// SimpleAccess reports whether access.default_role and access.admins decide roles: only without a policy, bindings or an OIDC sign-in.
func (c Config) SimpleAccess() bool {
	if c.Policy != nil || c.PolicyFile != "" || c.Auth.Enforced() || c.Identity.Provider != "github" {
		return false
	}
	for _, p := range c.Auth.Providers {
		if p.IsOIDC() {
			return false
		}
	}
	return true
}

// DefaultRole is the role every signed-in person gets in simple mode; viewer unless access.default_role says otherwise.
func (c Config) DefaultRole() string {
	if c.Access.DefaultRole == "" {
		return DefaultRoleViewer
	}
	return c.Access.DefaultRole
}

// AccessGrants returns the grants simple mode gives the GitHub login.
func (c Config) AccessGrants(login string) []rbac.Grant {
	var out []rbac.Grant
	if role := c.DefaultRole(); role != DefaultRoleNone {
		out = append(out, rbac.Grant{Role: role, Source: "access.default_role"})
	}
	for _, a := range c.Access.Admins {
		if strings.EqualFold(a, login) {
			out = append(out, rbac.Grant{Role: "admin", Source: "access.admins"})
			break
		}
	}
	return out
}

func (c Config) expandOrg() Config {
	if len(c.Org) == 0 {
		return c
	}
	c.Repos = slices.Clone(c.Repos)
	c.Discover.Orgs = slices.Clone(c.Discover.Orgs)
	for _, o := range c.Org {
		if pat := o + "/*"; !containsFold(c.Repos, pat) {
			c.Repos = append(c.Repos, pat)
		}
		if !containsFold(c.Discover.Orgs, o) {
			c.Discover.Orgs = append(c.Discover.Orgs, o)
		}
	}
	return c
}

func containsFold(list []string, v string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, v) })
}

func (c Config) validateSetup() error {
	u, err := url.Parse(c.PublicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("config: public_url must be an http(s) URL")
	}
	for _, o := range c.Org {
		if !rbac.TenantPattern.MatchString(o) {
			return fmt.Errorf("config: invalid org %q", o)
		}
	}
	return nil
}

// NeedsSetup reports whether no GitHub App or OAuth client is configured, so the first-run setup applies.
func (c Config) NeedsSetup() bool { return c.GitHub.AppID == 0 && c.GitHub.ClientID == "" }

func (g GitHubConfig) validateApp(hasOrg bool) error {
	hasID, hasKey := g.AppID != 0, g.PrivateKeyFile != ""
	if (hasID || hasKey || g.InstallationID != 0) && (!hasID || !hasKey) {
		return errors.New("config: github app_id and private_key_file go together")
	}
	if hasID && g.InstallationID == 0 && !hasOrg {
		return errors.New("config: github.installation_id is required unless org is set")
	}
	return nil
}

func checkSecretRef(field, env, file string) error {
	switch {
	case env != "" && file != "":
		return fmt.Errorf("config: set either %s_env or %s_file, not both", field, field)
	case file != "":
		if strings.ContainsAny(file, "\n\r") {
			return fmt.Errorf("config: %s_file must be a path", field)
		}
		return nil
	case core.EnvName.MatchString(env):
		return nil
	}
	return fmt.Errorf("config: %s_env must name an environment variable, never hold the secret (or set %s_file)", field, field)
}

func readSecret(getenv func(string) string, field, env, file string) (string, error) {
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", fmt.Errorf("config: %s_file: %w", field, errors.Unwrap(err))
		}
		v := strings.TrimRight(string(b), "\r\n")
		if v == "" {
			return "", fmt.Errorf("config: %s_file is empty", field)
		}
		return v, nil
	}
	v := getenv(env)
	if v == "" {
		return "", fmt.Errorf("config: environment variable %s is empty", env)
	}
	return v, nil
}
