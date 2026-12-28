// Copyright (c) 2026 Sanket Patel. MIT license.

package main

import (
	"fmt"
	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSizePolicyPerDelivery(t *testing.T) {
	writes := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			fmt.Fprint(w, "[]")
			return
		}
		data, _ := io.ReadAll(r.Body)
		writes <- r.URL.Path + " " + string(data)
	}))
	defer srv.Close()
	t.Setenv("GITHUB_API_URL", srv.URL)
	t.Setenv("DRY_RUN", "false")
	t.Setenv("EXCLUDE_GENERATED", "false")
	policies := ghbot.Policies{
		Defaults:     ghbot.Policy{Size: &ghbot.SizePolicy{Bounds: []int{5, 10, 100, 200}}},
		Repositories: map[string]ghbot.Policy{"team/docs": {Size: &ghbot.SizePolicy{Bounds: []int{100, 200, 300, 400}}}},
	}
	handle := handler(ghbot.NewClient("fixture"), policies)
	for _, name := range []string{"core", "docs"} {
		handle("pull_request", []byte(fmt.Sprintf(`{"action":"opened","number":7,"repository":{"full_name":"team/%s"},"pull_request":{"additions":50}}`, name)))
	}
	if len(writes) != 2 || <-writes != `/repos/team/core/issues/7/labels {"labels":["size/M"]}` || <-writes != `/repos/team/docs/issues/7/labels {"labels":["size/XS"]}` {
		t.Fatal("the same change was not classified by each repository's bounds")
	}
}
