package main

import (
	"fmt"
	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtectedByPattern(t *testing.T) {
	patterns := []string{"main", "master", "release/*", ""}
	cases := map[string]bool{
		"main":           true,
		"master":         true,
		"release/1.0":    true,
		"release/hotfix": true,
		"feat/login":     false,
		"fix-typo":       false,
		"mainline":       false, // prefix must not match exact-name pattern
		"releases/1.0":   false, // plural doesn't match release/*
	}
	for branch, want := range cases {
		if got := protectedByPattern(branch, patterns); got != want {
			t.Errorf("protectedByPattern(%q) = %v, want %v", branch, got, want)
		}
	}
}

func TestKeepBranchesUsedAsBase(t *testing.T) {
	for _, base := range []string{"[]", `[{"number":5}]`, "null"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			switch {
			case q.Get("head") == "owner:fix/a&b":
				fmt.Fprint(w, "[]")
			case q.Get("base") == "fix/a&b":
				fmt.Fprint(w, base)
			default:
				t.Errorf("unexpected query %s", r.URL.RawQuery)
			}
		}))
		t.Setenv("GITHUB_API_URL", srv.URL)
		inUse := branchInUseByOtherPR(ghbot.NewClient("fixture"), "owner/repo", "fix/a&b", 2)
		srv.Close()
		if inUse != (base != "[]") {
			t.Fatalf("base %s: in use = %v", base, inUse)
		}
	}
}
