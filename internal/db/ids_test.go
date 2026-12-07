package db

import (
	"regexp"
	"testing"
)

func TestGenerateBase36ID(t *testing.T) {
	pattern := regexp.MustCompile(`^[0-9a-z]{7}$`)

	for range 100 {
		id, err := GenerateBase36ID()
		if err != nil {
			t.Fatal(err)
		}
		if !pattern.MatchString(id) {
			t.Fatalf("generated invalid ID %q", id)
		}
	}
}
