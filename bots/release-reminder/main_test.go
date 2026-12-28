// Copyright (c) 2026 Sanket Patel. MIT license.

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

func TestReminderLifecycle(t *testing.T) {
	var mu sync.Mutex
	issue := map[string]any{"number": 155, "user": map[string]string{"login": "github-actions[bot]"}}
	var writes []string
	ahead := 37
	blocked := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path := strings.TrimPrefix(r.URL.Path, "/repos/example/store")
		if blocked != "" && path == blocked {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method != "GET" {
			writes = append(writes, r.Method+" "+path)
		}
		switch r.Method + " " + path {
		case "GET /releases/latest":
			fmt.Fprint(w, `{"tag_name":"v1"}`)
		case "GET ":
			fmt.Fprint(w, `{"default_branch":"trunk"}`)
		case "GET /compare/v1...trunk":
			fmt.Fprintf(w, `{"ahead_by":%d}`, ahead)
		case "GET /labels/release":
			w.WriteHeader(http.StatusNotFound)
		case "POST /labels":
			fmt.Fprint(w, `{"name":"release"}`)
		case "GET /issues":
			if q := r.URL.Query(); q.Get("labels") != "release" || q.Get("state") != "open" {
				t.Errorf("wrong filter: %s", r.URL)
			}
			entries := []map[string]any{
				{"number": 1, "body": "mentions " + marker},
				{"number": 2, "body": marker, "pull_request": map[string]any{}},
			}
			if issue["body"] != nil {
				entries = append(entries, issue)
			}
			json.NewEncoder(w).Encode(entries)
		case "POST /issues", "PATCH /issues/155":
			if err := json.NewDecoder(r.Body).Decode(&issue); err != nil {
				t.Error(err)
			}
			fmt.Fprint(w, "{}")
		default:
			t.Errorf("unexpected call: %s %s", r.Method, r.URL)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	t.Setenv("GITHUB_API_URL", server.URL)
	t.Setenv("DRY_RUN", "")
	client := ghbot.NewClient("test")
	for _, step := range []struct {
		ahead   int
		blocked string
	}{
		{37, ""}, {37, ""}, {37, "/issues"}, {38, ""}, {0, "/compare/v1...trunk"}, {0, ""},
	} {
		mu.Lock()
		ahead, blocked = step.ahead, step.blocked
		mu.Unlock()
		if err := sweep(client, "example/store", 20); (err != nil) != (step.blocked != "") {
			t.Fatalf("step %+v: %v", step, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{"POST /labels", "POST /issues", "PATCH /issues/155", "PATCH /issues/155"}
	if !slices.Equal(writes, want) || issue["state"] != "closed" {
		t.Fatalf("expected one create, one update and one close, got %v, issue %v", writes, issue)
	}
}
