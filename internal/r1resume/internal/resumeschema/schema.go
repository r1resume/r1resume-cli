// Package resumeschema adapts resumes between R1Resume and native strict AI output.
package resumeschema

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// canonicalSchema is vendored from R1Resume's apps/rna/lib/api/schemas/resume.schema.json.
//
//go:embed resume.schema.json
var canonicalSchema string

// Native returns a provider-compatible strict output schema without changing the canonical schema.
func Native() ([]byte, error) {
	var schema map[string]any
	err := json.Unmarshal([]byte(canonicalSchema), &schema)
	if err != nil {
		return nil, err
	}
	delete(schema, "$id")
	delete(schema, "$schema")

	defs := schema["$defs"].(map[string]any)
	maps.Copy(schema, defs["Resume"].(map[string]any))
	delete(schema, "$ref")
	delete(defs, "Resume")
	section := defs["CustomSection"].(map[string]any)
	properties := maps.Clone(section["properties"].(map[string]any))
	properties["key"] = map[string]any{"type": "string", "minLength": 1}
	defs["CustomSections"] = map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "object", "properties": properties,
			"required": []any{"key", "title", "entries"},
		},
	}

	makeNativeStrict(schema)
	return json.Marshal(schema)
}

func makeNativeStrict(schema map[string]any) {
	// Providers accept different format keywords; retain them only in the canonical schema.
	delete(schema, "format")
	if properties, ok := schema["properties"].(map[string]any); ok {
		required, _ := schema["required"].([]any)
		keys := make([]string, 0, len(properties))
		for key, value := range properties {
			child := value.(map[string]any)
			makeNativeStrict(child)
			if !slices.Contains(required, any(key)) {
				properties[key] = map[string]any{"anyOf": []any{child, map[string]any{"type": "null"}}}
			}
			keys = append(keys, key)
		}
		slices.Sort(keys)
		schema["required"] = keys
		schema["additionalProperties"] = false
	}

	if items, ok := schema["items"].(map[string]any); ok {
		makeNativeStrict(items)
	}
	if defs, ok := schema["$defs"].(map[string]any); ok {
		for _, def := range defs {
			makeNativeStrict(def.(map[string]any))
		}
	}
}

// ToNative converts a canonical resume to the nullable, array-based AI format.
func ToNative(raw json.RawMessage) (json.RawMessage, error) {
	err := Validate(raw)
	if err != nil {
		return nil, err
	}
	var resume map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	err = decoder.Decode(&resume)
	if err != nil {
		return nil, err
	}

	sections := resume["customSections"].(map[string]any)
	entries := make([]any, 0, len(sections))
	for _, key := range slices.Sorted(maps.Keys(sections)) {
		section := sections[key].(map[string]any)
		section["key"] = key
		entries = append(entries, section)
	}
	resume["customSections"] = entries

	data, err := Native()
	if err != nil {
		return nil, err
	}
	var schema map[string]any
	err = json.Unmarshal(data, &schema)
	if err != nil {
		return nil, err
	}
	defs := schema["$defs"].(map[string]any)
	var fill func(any, map[string]any)
	fill = func(value any, node map[string]any) {
		if ref, ok := node["$ref"].(string); ok {
			node = defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
		}
		if variants, ok := node["anyOf"].([]any); ok {
			fill(value, variants[0].(map[string]any))
			return
		}
		switch value := value.(type) {
		case map[string]any:
			for key, child := range node["properties"].(map[string]any) {
				if _, exists := value[key]; !exists {
					value[key] = nil
				} else {
					fill(value[key], child.(map[string]any))
				}
			}
		case []any:
			for _, child := range value {
				fill(child, node["items"].(map[string]any))
			}
		}
	}
	fill(resume, schema)
	return json.Marshal(resume)
}

// ToCanonical converts native strict output to a validated R1Resume resume.
func ToCanonical(raw json.RawMessage) (json.RawMessage, error) {
	schema, err := Native()
	if err != nil {
		return nil, err
	}
	err = validateJSON(raw, string(schema))
	if err != nil {
		return nil, fmt.Errorf("invalid native resume: %w", err)
	}

	var resume map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	err = decoder.Decode(&resume)
	if err != nil {
		return nil, err
	}

	sections := make(map[string]any)
	for _, value := range resume["customSections"].([]any) {
		section := value.(map[string]any)
		key := section["key"].(string)
		if strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("custom section key must not be empty")
		}
		if _, exists := sections[key]; exists {
			return nil, fmt.Errorf("duplicate custom section key %q", key)
		}
		delete(section, "key")
		sections[key] = section
	}
	resume["customSections"] = sections
	omitNulls(resume)
	result, err := json.Marshal(resume)
	if err != nil {
		return nil, err
	}
	err = Validate(result)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func omitNulls(value any) {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			if child == nil {
				delete(value, key)
			} else {
				omitNulls(child)
			}
		}
	case []any:
		for _, child := range value {
			omitNulls(child)
		}
	}
}

// Validate checks a resume against the unchanged R1Resume canonical schema.
func Validate(raw json.RawMessage) error {
	return validateJSON(raw, canonicalSchema)
}

func validateJSON(raw json.RawMessage, schemaJSON string) error {
	var schema jsonschema.Schema
	err := json.Unmarshal([]byte(schemaJSON), &schema)
	if err != nil {
		return err
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return err
	}
	var value any
	err = json.Unmarshal(raw, &value)
	if err != nil {
		return fmt.Errorf("invalid resume JSON: %w", err)
	}
	err = resolved.Validate(value)
	if err != nil {
		return fmt.Errorf("resume does not match schema: %w", err)
	}
	return nil
}
