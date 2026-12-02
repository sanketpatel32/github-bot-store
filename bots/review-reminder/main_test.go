package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

func TestSweepRemindsOnlyOverdueReviewersOnce(t *testing.T) {
	const base = "/repos/owner/repo"
	now := time.Now()
	var mu sync.Mutex
	var comments []map[string]string
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+base+"/pulls", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"number":1}]`))
	})
	mux.HandleFunc("GET "+base+"/pulls/1/requested_reviewers", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"users":[{"login":"overdue"},{"login":"recent"},{"login":"unknown"}]}`))
	})
	mux.HandleFunc("GET "+base+"/issues/1/timeline", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]any{
			{"event": "review_requested", "created_at": now.Add(-time.Minute), "requested_reviewer": map[string]string{"login": "overdue"}},
			{"event": "review_requested", "created_at": now, "requested_reviewer": map[string]string{"login": "recent"}},
		})
	})
	mux.HandleFunc("GET "+base+"/issues/1/comments", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		json.NewEncoder(w).Encode(comments)
	})
	mux.HandleFunc("POST "+base+"/issues/1/comments", func(w http.ResponseWriter, r *http.Request) {
		var comment map[string]string
		if err := json.NewDecoder(r.Body).Decode(&comment); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		comments = append(comments, comment)
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Setenv("GITHUB_API_URL", server.URL)
	client := ghbot.NewClient("test")

	sweep(client, "owner/repo", 30*time.Second)
	sweep(client, "owner/repo", 30*time.Second)
	mu.Lock()
	defer mu.Unlock()
	if len(comments) != 1 {
		t.Fatalf("got %d comments, want one", len(comments))
	}
	body := comments[0]["body"]
	if !strings.Contains(body, "@overdue") || strings.Contains(body, "@recent") || strings.Contains(body, "@unknown") {
		t.Errorf("expected only the overdue reviewer to be mentioned, got %q", body)
	}
}
