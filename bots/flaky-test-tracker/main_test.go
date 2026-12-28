package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

func TestStateRoundtrip(t *testing.T) {
	t.Chdir(t.TempDir())
	st := loadState() // fresh env: no file -> empty maps, must not panic
	if st.LastSeen == nil || st.Flakes == nil {
		t.Error("empty state must initialize maps")
	}
	st.Flakes["check"] = 2
	st.save()
	st2 := loadState()
	if st2.Flakes["check"] != 2 {
		t.Error("state did not roundtrip through disk")
	}
}

// A fast rerun can finish before the failure handler has saved its cache.
// Redelivering the successful run must not count that failure twice.
func TestRecoverMissingAttempt(t *testing.T) {
	t.Setenv("CI_WORKFLOW_NAME", "build")
	t.Setenv("GITHUB_WORKFLOW", "checks")
	t.Setenv("DRY_RUN", "false")
	const run = `{"id":9,"workflow_id":12,"name":"build","run_attempt":2,"event":"pull_request","head_sha":"abc","status":"completed","conclusion":"success"}`
	const event = `{"repository":{"full_name":"o/r"},"action":"completed","workflow_run":` + run + `}`
	now := time.Now().UTC()
	past := func(hours int) string { return now.Add(-time.Duration(hours) * time.Hour).Format(time.RFC3339) }
	failure := fmt.Sprintf(`{"id":9,"workflow_id":12,"name":"build","run_attempt":1,"event":"pull_request","head_sha":"abc","status":"completed","conclusion":"failure","updated_at":"%s"}`, past(1))
	for _, tc := range []struct {
		name, previous string
		want           int
	}{
		{"failure", failure, 1},
		{"also passed", strings.Replace(failure, "failure", "success", 1), 0},
		{"different commit", strings.Replace(failure, "abc", "def", 1), 0},
		{"outside window", strings.Replace(failure, past(1), past(200), 1), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			var lookups atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /repos/o/r/actions/runs/9":
					fmt.Fprint(w, run)
				case "GET /repos/o/r/actions/runs/9/attempts/1":
					lookups.Add(1)
					fmt.Fprint(w, tc.previous)
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			t.Setenv("GITHUB_API_URL", srv.URL)
			client := ghbot.NewClient("fixture")
			for range 2 {
				handler(client, loadState(), 3)("workflow_run", []byte(event))
			}
			if got := loadState().Flakes["o/r|build (workflow 12)"]; got != tc.want {
				t.Fatalf("got %d flakes, want %d", got, tc.want)
			}
			if tc.want > 0 && lookups.Load() != 1 {
				t.Fatalf("looked up the same attempt %d times", lookups.Load())
			}
		})
	}
}
