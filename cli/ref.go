package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func expandFileRefs(body []byte, graphPath string) ([]byte, error) {
	value, err := decodeOneJSON(body)
	if err != nil {
		return nil, err
	}
	expanded, err := expandValue(value, filepath.Dir(graphPath), []string{graphPath})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(expanded); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decodeOneJSON(body []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("multiple JSON values")
		}
		return nil, err
	}
	return value, nil
}

func expandValue(value any, dir string, stack []string) (any, error) {
	switch value := value.(type) {
	case map[string]any:
		if graph, ok := value["graph"].(map[string]any); ok {
			if err := expandGraphField(graph, dir, stack); err != nil {
				return nil, err
			}
		}
		if component, ok := value["component"].(map[string]any); ok {
			if err := expandComponentField(component, dir, stack); err != nil {
				return nil, err
			}
		}
		for key, child := range value {
			if key == "graph" || key == "component" {
				continue
			}
			expanded, err := expandValue(child, dir, stack)
			if err != nil {
				return nil, err
			}
			value[key] = expanded
		}
		return value, nil
	case []any:
		for index, child := range value {
			expanded, err := expandValue(child, dir, stack)
			if err != nil {
				return nil, err
			}
			value[index] = expanded
		}
		return value, nil
	default:
		return value, nil
	}
}

func expandGraphField(spec map[string]any, dir string, stack []string) error {
	_, hasRef := spec["ref"]
	_, hasInline := spec["inline"]
	if hasRef {
		if nonBlankID(spec["id"]) || hasInline {
			return fmt.Errorf("graph ref conflicts with id or inline")
		}
		if _, ok := spec["config"]; ok {
			return fmt.Errorf("graph ref does not accept config")
		}
		loaded, err := loadRef(dir, spec["ref"], stack)
		if err != nil {
			return err
		}
		spec["inline"] = loaded
		delete(spec, "ref")
		return nil
	}
	if inline, ok := spec["inline"].(map[string]any); ok {
		if _, err := expandValue(inline, dir, stack); err != nil {
			return err
		}
	}
	return nil
}

func expandComponentField(spec map[string]any, dir string, stack []string) error {
	_, hasRef := spec["ref"]
	_, hasInline := spec["inline"]
	if hasRef {
		if nonBlankID(spec["id"]) || hasInline {
			return fmt.Errorf("component ref conflicts with id or inline")
		}
		if _, ok := spec["config"]; ok {
			return fmt.Errorf("component ref does not accept config")
		}
		loaded, err := loadRef(dir, spec["ref"], stack)
		if err != nil {
			return err
		}
		body, ok := loaded.(map[string]any)
		if !ok {
			return fmt.Errorf("component file is not an object")
		}
		if err := componentFileShape(body); err != nil {
			return err
		}
		spec["inline"] = body
		delete(spec, "ref")
		return nil
	}
	if inline, ok := spec["inline"].(map[string]any); ok {
		if _, err := expandValue(inline, dir, stack); err != nil {
			return err
		}
	}
	return nil
}

func componentFileShape(body map[string]any) error {
	if _, ok := body["root"]; !ok {
		return fmt.Errorf("component file requires root")
	}
	if _, ok := body["nodes"]; !ok {
		return fmt.Errorf("component file requires nodes")
	}
	return nil
}

func loadRef(dir string, value any, stack []string) (any, error) {
	path, err := resolveRef(dir, value)
	if err != nil {
		return nil, err
	}
	for _, seen := range stack {
		if seen == path {
			return nil, fmt.Errorf("ref cycle: %s", path)
		}
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoded, err := decodeOneJSON(body)
	if err != nil {
		return nil, err
	}
	next := append(append([]string{}, stack...), path)
	return expandValue(decoded, filepath.Dir(path), next)
}

func resolveRef(dir string, value any) (string, error) {
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("ref is empty")
	}
	text = strings.TrimSpace(text)
	if !filepath.IsAbs(text) {
		text = filepath.Join(dir, text)
	}
	abs, err := filepath.Abs(text)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func nonBlankID(value any) bool {
	text, ok := value.(string)
	return ok && strings.TrimSpace(text) != ""
}
