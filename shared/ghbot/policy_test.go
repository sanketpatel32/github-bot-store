// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPolicyValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	for _, bad := range []string{
		`{}`, `{"version":2}`, `{"version":1,"version":1}`, `{"version":1}{}`,
		`{"version":1,"defaults":{"reviewer-assigner":null}}`,
		`{"version":1,"defaults":{"reviewer-assigner":{"token":"not-a-setting"}}}`,
		`{"version":1,"defaults":{"pr-size-labeler":{"size_tier_max":[1,2,2,4]}}}`,
		`{"version":1,"repositories":{"invalid":{}}}`,
		`{"version":1,"repositories":{"a/r":{},"A/R":{}}}`,
		`{"version":1,"defaults":{"reviewer-assigner":{"rules":[{"pattern":"*","owners":["@a/b/c"]}]}}}`,
		`{"version":1,"repositories":{"org/lib":{"reviewer-assigner":{"rules":[{"pattern":"*","owners":["@another/team"]}]}}}}`,
		`{"version":1,"defaults":{"reviewer-assigner":{"rules":[{"pattern":" *.go","owners":["@maintainer"]}]}}}`,
		`{"version":1,"defaults":{"reviewer-assigner":{"rules":[{"pattern":"` + "\xff" + `","owners":["@maintainer"]}]}}}`,
	} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadPolicies(path); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestPolicyPrecedence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"defaults":{"pr-size-labeler":{"size_tier_max":[1,2,3,4]}},"repositories":{"org/Go":{"reviewer-assigner":{"rules":[]}},"org/docs":{"pr-size-labeler":{"size_tier_max":[5,6,7,8]}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	policies, err := LoadPolicies(path)
	if err != nil {
		t.Fatal(err)
	}
	if policies.For("Org/go").Size.Bounds[0] != 1 || policies.For("org/go").Review == nil || policies.For("org/docs").Size.Bounds[0] != 5 || policies.For("org/other").Review != nil {
		t.Fatal("unexpected fallback or leaked settings")
	}
}
