package agentbridge

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const validResume = `{"name":"Applicant","socialNetworks":[],"sections":{"experience":[],"education":[],"projects":[],"publications":[]},"customSections":{},"order":["experience","education","projects","publications"]}`

const validNativeResume = `{"name":"Applicant","title":null,"location":null,"email":null,"phone":null,"website":null,"summary":null,"photo":null,"socialNetworks":[],"sections":{"experience":[],"education":[],"projects":[],"publications":[]},"customSections":[],"order":["experience","education","projects","publications"]}`

func TestDecodeResume(t *testing.T) {
	for _, tc := range []struct {
		name, output string
		valid        bool
	}{
		{"valid", `{"result":` + validNativeResume + `}`, true},
		{"direct structured output", validNativeResume, true},
		{"malformed", `{`, false},
		{"missing arrays", `{"result":{"name":"Applicant"}}`, false},
		{"null", `{"result":null}`, false},
		{"trailing", `{"result":` + validNativeResume + `} {}`, false},
		{"unknown envelope field", `{"result":` + validNativeResume + `,"extra":true}`, false},
		{"invalid date", strings.Replace(validNativeResume, `"experience":[]`, `"experience":[{"company":"Company","position":"Engineer","startDate":{"year":2020,"month":13},"endDate":null,"location":null,"url":null,"summary":null,"highlights":[]}]`, 1), false},
		{"unknown property", strings.Replace(validNativeResume, `"name":`, `"invented":true,"name":`, 1), false},
		{"unknown null property", strings.Replace(validNativeResume, `"name":`, `"invented":null,"name":`, 1), false},
		{"null required name", strings.Replace(validNativeResume, `"Applicant"`, `null`, 1), false},
		{"missing native field", strings.Replace(validNativeResume, `"title":null,`, ``, 1), false},
		{"invalid optional value", strings.Replace(validNativeResume, `"website":null`, `"website":123`, 1), false},
		{"duplicate section keys", strings.Replace(validNativeResume, `"customSections":[]`, `"customSections":[{"key":"skills","title":"One","entries":[]},{"key":"skills","title":"Two","entries":[]}]`, 1), false},
		{"empty section key", strings.Replace(validNativeResume, `"customSections":[]`, `"customSections":[{"key":"","title":"One","entries":[]}]`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeResume([]byte(tc.output))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
		})
	}
}

func TestDecodeResumePreservesCustomSections(t *testing.T) {
	input := strings.Replace(validNativeResume, `"customSections":[]`, `"customSections":[{"key":"professionalMemberships","title":"Memberships","entries":[{"label":null,"details":"Example Society","bullet":false}]},{"key":"skills","title":"Skills","entries":[]}]`, 1)
	input = strings.Replace(input, `"order":[`, `"order":["professionalMemberships","skills",`, 1)
	input = strings.Replace(input, `"experience":[]`, `"experience":[{"company":"Company","position":"Engineer","startDate":{"year":2020,"month":1},"endDate":null,"location":null,"url":null,"summary":null,"highlights":[]}]`, 1)

	resume, err := decodeResume([]byte(input))
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	err = json.Unmarshal(resume, &got)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"professionalMemberships": map[string]any{"title": "Memberships", "entries": []any{map[string]any{"details": "Example Society", "bullet": false}}},
		"skills":                  map[string]any{"title": "Skills", "entries": []any{}},
	}
	if !reflect.DeepEqual(got["customSections"], want) {
		t.Fatalf("customSections=%v", got["customSections"])
	}
	if !reflect.DeepEqual(got["order"], []any{"professionalMemberships", "skills", "experience", "education", "projects", "publications"}) {
		t.Fatalf("order=%v", got["order"])
	}
	if strings.Contains(string(resume), "null") {
		t.Fatalf("optional null fields were not omitted: %s", resume)
	}
}
