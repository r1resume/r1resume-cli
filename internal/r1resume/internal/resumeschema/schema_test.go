package resumeschema

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func TestNativeSchema(t *testing.T) {
	data, err := Native()
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	err = json.Unmarshal(data, &schema)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := schema["$id"]; ok {
		t.Fatal("native schema must not include $id alongside $ref")
	}
	if schema["type"] != "object" {
		t.Fatal("native schema must have an explicit root object")
	}
	var check func(any)
	check = func(value any) {
		switch value := value.(type) {
		case map[string]any:
			if value["type"] == "object" {
				if value["additionalProperties"] != false {
					t.Fatal("native objects must reject additional properties")
				}
				props := value["properties"].(map[string]any)
				required := value["required"].([]any)
				if len(required) != len(props) {
					t.Fatal("all native properties must be required")
				}
				for key := range props {
					if !slices.Contains(required, any(key)) {
						t.Fatalf("%s is not required", key)
					}
				}
			}
			for _, child := range value {
				check(child)
			}
		case []any:
			for _, child := range value {
				check(child)
			}
		}
	}
	check(schema)
	defs := schema["$defs"].(map[string]any)
	custom := defs["CustomSections"].(map[string]any)
	if custom["type"] != "array" {
		t.Fatal("custom sections must use an array")
	}
	resume := schema["properties"].(map[string]any)
	if _, ok := resume["title"].(map[string]any)["anyOf"]; !ok {
		t.Fatal("optional title must be nullable")
	}
	if _, ok := resume["name"].(map[string]any)["anyOf"]; ok {
		t.Fatal("required name must not be nullable")
	}
}

func TestResumeRoundTrip(t *testing.T) {
	for _, input := range []string{
		`{"name":"Applicant","socialNetworks":[],"sections":{"experience":[],"education":[],"projects":[],"publications":[]},"customSections":{},"order":["experience","education","projects","publications"]}`,
		`{"name":"Applicant","title":"","email":"alex@example.com","website":"https://example.com","socialNetworks":[{"network":"GitHub","username":"alex"}],"sections":{"experience":[{"company":"Company","position":"Engineer","startDate":{"year":2020,"month":1},"highlights":[]}],"education":[{"institution":"University","area":"CS","degree":"BS","startDate":{"year":2016,"month":9},"endDate":{"year":2020,"month":6},"highlights":["Graduated"]}],"projects":[{"name":"Project","startDate":{"year":2022,"month":1},"highlights":[]}],"publications":[{"title":"Paper","authors":"Applicant","date":{"year":2023,"month":2}}]},"customSections":{"professionalMemberships":{"title":"Memberships","entries":[{"label":"","details":"Example Society","bullet":false},{"bullet":true},{}]},"skills":{"title":"Skills","entries":[]}},"order":["professionalMemberships","experience","skills","education","projects","publications"]}`,
	} {
		native, err := ToNative(json.RawMessage(input))
		if err != nil {
			t.Fatal(err)
		}
		schema, err := Native()
		if err != nil {
			t.Fatal(err)
		}
		err = validateJSON(native, string(schema))
		if err != nil {
			t.Fatal(err)
		}
		canonical, err := ToCanonical(native)
		if err != nil {
			t.Fatal(err)
		}
		var got, want any
		err = json.Unmarshal(canonical, &got)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal([]byte(input), &want)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("round trip changed resume:\ngot %s\nwant %s", canonical, input)
		}
	}
}

func TestToNativeRejectsInvalidCanonicalResume(t *testing.T) {
	for _, input := range []string{`{`, `null`, `{}`, `{"name":"Applicant"}`} {
		_, err := ToNative(json.RawMessage(input))
		if err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}
