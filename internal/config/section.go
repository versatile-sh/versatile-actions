package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SaveSection merges values into the top-level mapping key of the YAML or JSON file at path, creating the file when missing.
// check sees the whole result before it is written; a file that fails it is never replaced.
func SaveSection(path, key string, values map[string]any, check func(name string, doc []byte) error) error {
	return SaveKeys(path, map[string]any{key: values}, check)
}

// SaveKeys sets top-level keys of the YAML or JSON file at path: a map value is merged into the existing mapping, any other value replaces the key.
// check sees the whole result before it is written; a file that fails it is never replaced.
func SaveKeys(path string, keys map[string]any, check func(name string, doc []byte) error) error {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	src, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("config: %w", err)
	}
	merged, err := mergeKeys(target, src, keys)
	if err != nil {
		return err
	}
	var out []byte
	if strings.EqualFold(filepath.Ext(target), ".json") {
		out, err = editJSONKeys(src, merged)
	} else {
		out, err = editYAMLKeys(src, merged)
	}
	if err != nil {
		return err
	}
	if check != nil {
		if err := check(filepath.Base(target), out); err != nil {
			return err
		}
	}
	return writeAtomic(target, out)
}

func mergeKeys(name string, src []byte, keys map[string]any) (map[string]any, error) {
	var doc map[string]any
	if len(bytes.TrimSpace(src)) > 0 {
		raw, err := ToJSON(src)
		if err != nil {
			return nil, fmt.Errorf("config: %s: %w", filepath.Base(name), err)
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("config: %s: %w", filepath.Base(name), err)
		}
	}
	out := map[string]any{}
	for k, v := range keys {
		set, isMap := v.(map[string]any)
		if !isMap {
			out[k] = v
			continue
		}
		merged := map[string]any{}
		if cur, ok := doc[k].(map[string]any); ok {
			merged = cur
		}
		for sk, sv := range set {
			merged[sk] = sv
		}
		out[k] = merged
	}
	return out, nil
}

func editJSONKeys(src []byte, keys map[string]any) ([]byte, error) {
	doc := map[string]any{}
	if len(bytes.TrimSpace(src)) > 0 {
		if err := json.Unmarshal(src, &doc); err != nil {
			return nil, fmt.Errorf("config: %w", err)
		}
	}
	for k, v := range keys {
		doc[k] = v
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return buf.Bytes(), nil
}

func editYAMLKeys(src []byte, keys map[string]any) ([]byte, error) {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if strings.TrimSpace(text) == "" {
		lines = nil
	}
	for _, l := range lines {
		if isBlankOrComment(l) || l == "---" {
			continue
		}
		if l[0] == '{' || l[0] == '[' {
			return nil, ErrFlowRoot
		}
		break
	}
	order := make([]string, 0, len(keys))
	for k := range keys {
		order = append(order, k)
	}
	slices.Sort(order)
	for _, key := range order {
		body, err := yamlBlock(key, keys[key])
		if err != nil {
			return nil, err
		}
		lines = replaceBlock(lines, key, body)
	}
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func yamlBlock(key string, v any) ([]string, error) {
	section, isMap := v.(map[string]any)
	if !isMap {
		text, err := scalarText(v)
		if err != nil {
			return nil, err
		}
		return []string{key + ": " + text}, nil
	}
	names := make([]string, 0, len(section))
	for k := range section {
		names = append(names, k)
	}
	slices.Sort(names)
	body := []string{key + ":"}
	for _, k := range names {
		text, err := scalarText(section[k])
		if err != nil {
			return nil, err
		}
		body = append(body, "  "+k+": "+text)
	}
	return body, nil
}

func scalarText(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("config: %w", err)
	}
	return strings.TrimSpace(buf.String()), nil
}
