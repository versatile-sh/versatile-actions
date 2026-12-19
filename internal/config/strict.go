package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var unknownField = regexp.MustCompile(`^json: unknown field "(.*)"$`)

// DecodeStrict reads src, the mitoshi.yaml YAML subset or JSON, into dst and refuses unknown keys and wrong types; each problem reads name:line: message.
func DecodeStrict(name string, src []byte, dst any) error {
	root, err := parseDocument(src)
	if err != nil {
		var se *syntaxError
		if errors.As(err, &se) {
			return fmt.Errorf("%s:%d: %s", name, se.line, se.msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	v, err := toValue(root)
	if err != nil {
		msg := strings.TrimPrefix(err.Error(), "line ")
		return fmt.Errorf("%s:%s", name, msg)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%s:%d: %s", name, errorLine(root, err), describe(err))
	}
	return nil
}

func describe(err error) string {
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		return fmt.Sprintf("%s must be %s, got %s", te.Field, expected(te.Type.String()), te.Value)
	}
	if m := unknownField.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Sprintf("unknown key %q", m[1])
	}
	return strings.TrimPrefix(err.Error(), "json: ")
}

func expected(goType string) string {
	switch {
	case strings.HasPrefix(goType, "[]"):
		return "a list"
	case strings.HasPrefix(goType, "map["), strings.HasPrefix(goType, "struct"):
		return "a mapping"
	case goType == "string":
		return "text"
	case goType == "bool":
		return "true or false"
	}
	return "a number"
}

func errorLine(root *node, err error) int {
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		if n := walk(root, strings.Split(te.Field, ".")); n > 0 {
			return n
		}
	}
	if m := unknownField.FindStringSubmatch(err.Error()); m != nil {
		if n := findKey(root, m[1]); n > 0 {
			return n
		}
	}
	return 1
}

func walk(n *node, path []string) int {
	line := n.line
	for _, key := range path {
		if n.kind != kindMap {
			return line
		}
		var next *node
		for _, p := range n.pairs {
			if p.key == key {
				next, line = p.val, p.line
				break
			}
		}
		if next == nil {
			return line
		}
		n = next
	}
	return line
}

func findKey(n *node, key string) int {
	for _, p := range n.pairs {
		if p.key == key {
			return p.line
		}
	}
	for _, p := range n.pairs {
		if l := findKey(p.val, key); l > 0 {
			return l
		}
	}
	for _, it := range n.items {
		if l := findKey(it, key); l > 0 {
			return l
		}
	}
	return 0
}
