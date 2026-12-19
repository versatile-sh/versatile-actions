package config

import (
	"strings"
	"testing"
)

type strictDoc struct {
	Name  string   `json:"name"`
	Count int      `json:"count"`
	Orgs  []string `json:"orgs"`
	Inner struct {
		Flag bool `json:"flag"`
	} `json:"inner"`
}

func TestDecodeStrict(t *testing.T) {
	cases := map[string]struct {
		src  string
		want string
	}{
		"ok":          {"name: a\ncount: 2\norgs: [x, y]\ninner:\n  flag: true\n", ""},
		"unknown top": {"name: a\nbogus: 1\n", "s.yaml:2: unknown key \"bogus\""},
		"unknown in":  {"name: a\ninner:\n  nope: 1\n", "s.yaml:3: unknown key \"nope\""},
		"wrong type":  {"name: a\ncount: lots\n", "s.yaml:2: count must be a number"},
		"nested type": {"inner:\n  flag: 3\n", "s.yaml:2: inner.flag must be true or false"},
		"list type":   {"orgs: acme\n", "s.yaml:1: orgs must be a list"},
		"syntax":      {"name: a\n\tcount: 1\n", "s.yaml:2: tabs are not allowed"},
		"dup":         {"name: a\nname: b\n", "s.yaml:2: duplicate key"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var d strictDoc
			err := DecodeStrict("s.yaml", []byte(c.src), &d)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("unexpected error %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("error %v, want %q", err, c.want)
			}
		})
	}
}
