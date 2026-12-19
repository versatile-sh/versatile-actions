package srvconfig

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const simpleYAML = `public_url: https://m.example.org
org: acme
github:
  client_id: Iv1.abc
  client_secret_file: %[1]s/client
  webhook_secret_file: %[1]s/hook
session_key_file: %[1]s/session
`

func writeSecrets(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, v := range map[string]string{"client": "cs\n", "hook": "wh\n", "session": strings.Repeat("k", 40) + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeFile(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadConfigYAMLOrgShorthand(t *testing.T) {
	dir := writeSecrets(t)
	for name, org := range map[string]string{"string": "org: acme", "list": "org: [acme, beta]"} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(strings.ReplaceAll(simpleYAML, "%[1]s", dir), "org: acme", org, 1)
			c, err := LoadConfig(writeFile(t, "server.yaml", body))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(c.Repos, "acme/*") || !slices.Contains(c.Discover.Orgs, "acme") || !c.Discover.On() {
				t.Fatalf("org not expanded: repos=%v discover=%v", c.Repos, c.Discover.Orgs)
			}
			s, err := c.Resolve(func(string) string { return "" })
			if err != nil || string(s.Webhook) != "wh" || s.ClientSecret != "cs" || len(s.Session) != 40 {
				t.Fatalf("secrets from files: %v", err)
			}
		})
	}
}

func TestLoadConfigYAMLReportsFileLine(t *testing.T) {
	_, err := LoadConfig(writeFile(t, "server.yaml", "public_url: https://m.example.org\norg: acme\nbogus: 1\n"))
	if err == nil || !strings.Contains(err.Error(), "server.yaml:3: unknown key \"bogus\"") {
		t.Fatalf("error = %v", err)
	}
	_, err = LoadConfig(writeFile(t, "server.yaml", "public_url: ftp://x\norg: acme\n"))
	if err == nil || !strings.Contains(err.Error(), "server.yaml") || !strings.Contains(err.Error(), "public_url") {
		t.Fatalf("validation error = %v", err)
	}
}

func TestLoadConfigJSONUnchanged(t *testing.T) {
	p := writeFile(t, "server.json", validConfig)
	if _, err := LoadConfig(p); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(writeFile(t, "bad.json", `{"public_url":"https://x.org","nope":1}`)); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("json strictness lost: %v", err)
	}
}

func TestAccessConfig(t *testing.T) {
	c := Config{Access: AccessConfig{Admins: []string{"Alice"}}, Identity: IdentityConfig{Provider: "github"}}
	if !c.SimpleAccess() || c.DefaultRole() != "viewer" {
		t.Fatal("simple mode must default to viewer")
	}
	if g := c.AccessGrants("alice"); len(g) != 2 || g[1].Role != "admin" {
		t.Fatalf("grants = %+v", g)
	}
	if g := c.AccessGrants("bob"); len(g) != 1 || g[0].Role != "viewer" {
		t.Fatalf("grants = %+v", g)
	}
	c.Access.DefaultRole = "none"
	if g := c.AccessGrants("bob"); len(g) != 0 {
		t.Fatalf("none must grant nothing: %+v", g)
	}
	c.PolicyFile = "/p.json"
	if c.SimpleAccess() {
		t.Fatal("a policy file turns simple access off")
	}
	if err := (AccessConfig{DefaultRole: "owner"}).validate(); err == nil {
		t.Fatal("unknown default_role accepted")
	}
	if err := (AccessConfig{Admins: []string{"a b"}}).validate(); err == nil {
		t.Fatal("bad admin login accepted")
	}
}

func TestInstallationIDOptionalOnlyWithOrg(t *testing.T) {
	g := GitHubConfig{AppID: 1, PrivateKeyFile: "/k.pem"}
	if err := g.validateApp(true); err != nil {
		t.Fatal(err)
	}
	if err := g.validateApp(false); err == nil {
		t.Fatal("installation_id required without org")
	}
}

func TestSecretRefRefusesBoth(t *testing.T) {
	if err := checkSecretRef("session_key", "SESSION_KEY", "/f"); err == nil {
		t.Fatal("env and file together accepted")
	}
}

func TestLoadSetupConfigNeedsOnlySetupFields(t *testing.T) {
	c, err := LoadSetupConfig(writeFile(t, "server.yaml", "public_url: https://m.example.org\norg: acme\nsetup:\n  secrets_dir: /var/lib/mitoshi/secrets\n"))
	if err != nil || c.Setup.SecretsDir == "" || !c.NeedsSetup() {
		t.Fatalf("%v %+v", err, c.Setup)
	}
	if _, err := LoadSetupConfig(writeFile(t, "server.yaml", "public_url: ftp://x\norg: acme\n")); err == nil {
		t.Fatal("setup with a bad public_url accepted")
	}
	c, err = LoadSetupConfig(writeFile(t, "server.yaml", "public_url: https://m.example.org\norg: acme\ngithub:\n  client_id: Iv1.abc\n"))
	if err != nil || c.NeedsSetup() {
		t.Fatalf("a configured client still needs setup: %v", err)
	}
}

func TestExampleYAMLLoads(t *testing.T) {
	c, err := LoadConfig("../../../deploy/config/server.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !c.SimpleAccess() || c.Access.Admins[0] != "example-admin" || c.GitHub.InstallationID != 0 {
		t.Fatalf("example = %+v", c)
	}
}
