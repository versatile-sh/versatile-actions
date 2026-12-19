package server

import (
	"context"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

func explainCfg(t *testing.T, extra string) srvconfig.Config {
	t.Helper()
	cfg, err := srvconfig.ParseConfig(strings.NewReader(strings.Replace(simpleConfigJSON, "%s", extra, 1)))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func ghAnswer(read, checked bool) GitHubReadFunc {
	return func(context.Context, string, string) (bool, bool, string) {
		return read, checked, "test answer"
	}
}

func TestExplainAccessSimpleMode(t *testing.T) {
	t.Parallel()
	cfg := explainCfg(t, `, "access": {"admins": ["alice"]}`)
	cases := []struct {
		name  string
		user  string
		repo  string
		gh    GitHubReadFunc
		allow bool
		want  string
	}{
		{"member with github access", "bob", "acme/web", ghAnswer(true, true), true, "read_runs: allow (rule binding-viewer"},
		{"no github access", "bob", "acme/web", ghAnswer(false, true), false, "github read: deny"},
		{"github not checked", "bob", "acme/web", ghAnswer(false, false), true, "github read: not checked"},
		{"repo outside the org", "bob", "other/tool", ghAnswer(true, true), false, "repos allowlist: deny"},
		{"admin", "Alice", "acme/web", ghAnswer(true, true), true, "access.admins"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ex, err := ExplainAccess(context.Background(), cfg, c.user, c.repo, c.gh)
			if err != nil {
				t.Fatal(err)
			}
			if ex.Allow != c.allow || !strings.Contains(strings.Join(ex.Steps, "\n"), c.want) {
				t.Fatalf("allow=%v steps:\n%s", ex.Allow, strings.Join(ex.Steps, "\n"))
			}
		})
	}
}

func TestExplainAccessDefaultRoleNoneDenies(t *testing.T) {
	t.Parallel()
	cfg := explainCfg(t, `, "access": {"default_role": "none"}`)
	ex, err := ExplainAccess(context.Background(), cfg, "bob", "acme/web", ghAnswer(true, true))
	if err != nil || ex.Allow || !strings.Contains(strings.Join(ex.Steps, "\n"), "default-deny") {
		t.Fatalf("%v allow=%v\n%s", err, ex.Allow, strings.Join(ex.Steps, "\n"))
	}
}

func TestExplainAccessRejectsBadRepo(t *testing.T) {
	t.Parallel()
	if _, err := ExplainAccess(context.Background(), explainCfg(t, ""), "bob", "nope", ghAnswer(true, true)); err == nil {
		t.Fatal("bad repo accepted")
	}
}
