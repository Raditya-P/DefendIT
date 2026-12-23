package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const (
	maxSchemaDepth      = 6
	maxSchemaProperties = 100
)

// SimplifySchema turns the input schema of a tool into the subset every model provider accepts.
// One construct a provider does not know, such as a list of types, fails the whole request with
// all the other tools in it. What is lost is a hint to the model: the server checks the arguments.
func SimplifySchema(raw json.RawMessage) map[string]any {
	var root map[string]any
	_ = json.Unmarshal(raw, &root)
	simplified := (&simplifier{root: root}).object(root, 0)
	delete(simplified, "description")
	return simplified
}

type simplifier struct {
	root map[string]any
}

func (s *simplifier) schema(node map[string]any, depth int) map[string]any {
	node, notes := s.flatten(node)
	kind := typeOf(node)

	var out map[string]any
	switch {
	case kind == "object" && depth < maxSchemaDepth:
		out = s.object(node, depth)
	case kind == "array":
		items, _ := node["items"].(map[string]any)
		if items == nil || depth >= maxSchemaDepth {
			items = map[string]any{"type": "string"}
		}
		out = map[string]any{"type": "array", "items": s.schema(items, depth+1)}
	default:
		out = map[string]any{"type": kind}
	}

	if enum, ok := node["enum"].([]any); ok && len(enum) > 0 {
		if kind == "string" && !slices.ContainsFunc(enum, notString) {
			out["enum"] = enum
		} else {
			notes = append(notes, "one of "+encode(enum))
		}
	}
	for _, key := range []string{"const", "default", "format", "pattern", "minimum", "maximum"} {
		if value, ok := node[key]; ok && value != nil {
			notes = append(notes, key+": "+encode(value))
		}
	}

	description, _ := node["description"].(string)
	if len(notes) > 0 {
		description = strings.TrimSpace(description + " (" + strings.Join(notes, "; ") + ")")
	}
	if description != "" {
		out["description"] = clip(description, maxToolDescription)
	}
	return out
}

func (s *simplifier) object(node map[string]any, depth int) map[string]any {
	properties := map[string]any{}
	declared, _ := node["properties"].(map[string]any)
	for name, value := range declared {
		if len(properties) == maxSchemaProperties {
			break
		}
		child, _ := value.(map[string]any)
		properties[name] = s.schema(child, depth+1)
	}
	out := map[string]any{"type": "object", "properties": properties}

	var required []string
	listed, _ := node["required"].([]any)
	for _, item := range listed {
		if name, ok := item.(string); ok && properties[name] != nil {
			required = append(required, name)
		}
	}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

// flatten follows a reference and picks one form out of several: the first that is not null.
func (s *simplifier) flatten(node map[string]any) (map[string]any, []string) {
	var notes []string
	for range maxSchemaDepth {
		var next map[string]any
		if ref, ok := node["$ref"].(string); ok {
			next = s.resolve(ref)
		} else {
			for _, key := range []string{"anyOf", "oneOf", "allOf"} {
				forms, _ := node[key].([]any)
				forms = slices.DeleteFunc(slices.Clone(forms), func(form any) bool {
					m, ok := form.(map[string]any)
					return !ok || m["type"] == "null"
				})
				if len(forms) == 0 {
					continue
				}
				next = forms[0].(map[string]any)
				if len(forms) > 1 && key != "allOf" {
					notes = append(notes, "other forms are accepted too")
				}
				break
			}
		}
		if next == nil {
			return node, notes
		}
		merged := map[string]any{}
		for key, value := range next {
			merged[key] = value
		}
		for key, value := range node {
			if key != "$ref" && key != "anyOf" && key != "oneOf" && key != "allOf" {
				merged[key] = value
			}
		}
		node = merged
	}
	return map[string]any{"type": "object"}, notes
}

func (s *simplifier) resolve(ref string) map[string]any {
	path, local := strings.CutPrefix(ref, "#/")
	if !local {
		return map[string]any{}
	}
	node := s.root
	for part := range strings.SplitSeq(path, "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		node, _ = node[part].(map[string]any)
	}
	if node == nil {
		return map[string]any{}
	}
	return node
}

func typeOf(node map[string]any) string {
	kinds := []any{node["type"]}
	if list, ok := node["type"].([]any); ok {
		kinds = list
	}
	for _, kind := range kinds {
		if name, ok := kind.(string); ok && slices.Contains([]string{"string", "number", "integer", "boolean", "object", "array"}, name) {
			return name
		}
	}
	switch {
	case node["properties"] != nil:
		return "object"
	case node["items"] != nil:
		return "array"
	}
	return "string"
}

func notString(value any) bool {
	_, ok := value.(string)
	return !ok
}

func encode(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return clip(string(encoded), 200)
}
