package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveSectionYAMLKeepsOtherKeysAndMerges(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(p, []byte("public_url: https://m.example.org\n# keep\norg: acme\ngithub:\n  api_url: https://api.github.com\n  client_id: old\nlisten: \":7788\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveSection(p, "github", map[string]any{"app_id": int64(42), "client_id": "Iv1.new"}, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	got := string(b)
	for _, want := range []string{"public_url: https://m.example.org", "# keep", "org: acme", "listen: \":7788\"", "  app_id: 42", "  client_id: \"Iv1.new\"", "  api_url: \"https://api.github.com\""} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	var doc map[string]any
	if err := DecodeStrict("server.yaml", b, &doc); err != nil {
		t.Fatalf("result not readable: %v", err)
	}
}

func TestSaveSectionJSONAndCheck(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.json")
	if err := os.WriteFile(p, []byte(`{"public_url":"https://m.example.org"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveSection(p, "github", map[string]any{"app_id": int64(7)}, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `"app_id": 7`) || !strings.Contains(string(b), "public_url") {
		t.Fatalf("unexpected %s", b)
	}
	before := string(b)
	err := SaveSection(p, "github", map[string]any{"app_id": int64(8)}, func(string, []byte) error { return os.ErrInvalid })
	if err == nil {
		t.Fatal("check error ignored")
	}
	if after, _ := os.ReadFile(p); string(after) != before {
		t.Fatal("file replaced despite failed check")
	}
}

func TestSaveSectionCreatesFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "new.yaml")
	if err := SaveSection(p, "github", map[string]any{"app_id": int64(1)}, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "github:\n  app_id: 1") {
		t.Fatalf("got %s", b)
	}
}

func TestSaveKeysSetsScalarAndSection(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(p, []byte("public_url: https://m.example.org\nsession_key_file: \"/old\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveKeys(p, map[string]any{"session_key_file": "/new", "github": map[string]any{"app_id": int64(3)}}, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	got := string(b)
	if !strings.Contains(got, "session_key_file: \"/new\"") || strings.Contains(got, "/old") || !strings.Contains(got, "github:\n  app_id: 3") {
		t.Fatalf("got\n%s", got)
	}
}
