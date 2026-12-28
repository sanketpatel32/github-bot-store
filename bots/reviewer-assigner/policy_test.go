// Copyright (c) 2026 Sanket Patel. MIT license.

package main

import (
	"fmt"
	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReviewerPolicyPerDelivery(t *testing.T) {
	writes := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST":
			data, _ := io.ReadAll(r.Body)
			writes <- r.URL.Path + " " + string(data)
		case strings.HasSuffix(r.URL.Path, "/files"):
			fmt.Fprint(w, `[{"filename":"tool.go"}]`)
		case strings.HasSuffix(r.URL.Path, "/reviews"):
			fmt.Fprint(w, `[{"user":{"login":"previous"}}]`)
		case strings.HasSuffix(r.URL.Path, "/requested_reviewers"):
			fmt.Fprint(w, `{"users":[],"teams":[{"slug":"pending"}]}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	t.Setenv("GITHUB_API_URL", srv.URL)
	t.Setenv("DRY_RUN", "false")
	ruleFor := func(owner string) ghbot.Policy {
		return ghbot.Policy{Review: &ghbot.ReviewPolicy{Rules: []ghbot.ReviewRule{{Pattern: "**/*.go", Owners: []string{owner, "@author", "@previous", "@team/pending"}}}}}
	}
	handle := handler(ghbot.NewClient("fixture"), ghbot.Policies{Defaults: ruleFor("@dev"), Repositories: map[string]ghbot.Policy{"team/docs": ruleFor("@team/editors")}})
	for _, name := range []string{"core", "docs"} {
		handle("pull_request", []byte(fmt.Sprintf(`{"action":"opened","number":7,"repository":{"full_name":"team/%s"},"pull_request":{"user":{"login":"Author"}}}`, name)))
	}
	if len(writes) != 2 || <-writes != `/repos/team/core/pulls/7/requested_reviewers {"reviewers":["dev"]}` || <-writes != `/repos/team/docs/pulls/7/requested_reviewers {"team_reviewers":["editors"]}` {
		t.Fatal("review requests did not respect local policy or skip pending and completed reviewers")
	}
}
