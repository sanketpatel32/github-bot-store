package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sanketpatel32/repo-triage/shared/ghbot"
)

func TestLoadOptions(t *testing.T) {
	for _, key := range []string{"EXEMPT_LABELS", "EXEMPT_ASSIGNED", "EXEMPT_MILESTONE", "EXEMPT_DRAFT_PRS", "DRY_RUN"} {
		t.Setenv(key, "")
	}
	opts := loadOptions()
	if !opts.exemptLabels["pinned"] {
		t.Error("pinned must always be exempt")
	}
	if !opts.exemptDraftPRs {
		t.Error("draft PRs exempt by default")
	}
	if opts.exemptAssigned || opts.exemptMilestone || opts.dryRun {
		t.Error("optional exemptions off by default")
	}

	t.Setenv("EXEMPT_LABELS", "critical, wontfix")
	t.Setenv("EXEMPT_ASSIGNED", "true")
	t.Setenv("DRY_RUN", "true")
	opts = loadOptions()
	for _, l := range []string{"critical", "wontfix", "pinned"} {
		if !opts.exemptLabels[l] {
			t.Errorf("expected %s exempt", l)
		}
	}
	if !opts.exemptAssigned || !opts.dryRun {
		t.Error("env-driven options not applied")
	}
}

func TestPriorityAndUnmarkedItemsNeverClose(t *testing.T) {
	removed := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/example/demo/issues":
			fmt.Fprint(w, `[
				{"number":97,"title":"[p1] Checks never run","labels":[{"name":"stale"}]},
				{"number":98,"title":"Manual label removal","labels":[]},
				{"number":140,"title":"[P1] Work in progress","labels":[]},
				{"number":142,"title":"External label","labels":[{"name":"stale"}]}
			]`)
		case "DELETE /repos/example/demo/issues/97/labels/stale":
			removed <- true
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	t.Setenv("GITHUB_API_URL", server.URL)
	t.Setenv("EXEMPT_TITLE_PREFIXES", "[P0], [P1], [P2],")
	t.Setenv("DRY_RUN", "")
	state := loadState(filepath.Join(t.TempDir(), "state.json"), "example/demo")
	for _, n := range []int{97, 98} {
		state.Marked[state.key(n)] = time.Now().Add(-10 * 24 * time.Hour)
	}
	sweep(ghbot.NewClient("test"), "example/demo", state, 30, 7, loadOptions())
	if len(removed) != 1 || len(state.Marked) != 0 {
		t.Fatal("expected only the old stale label and both timers to be removed")
	}
}

func TestTrialLeavesExistingTimersAndNewAssignmentsAlone(t *testing.T) {
	t.Setenv("GITHUB_REPOSITORY", "example/demo")
	t.Setenv("TRIAL_ITEMS", "example/demo#7,8")
	t.Setenv("DRY_RUN", "false")
	t.Setenv("EXEMPT_ASSIGNED", "true")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/example/demo/issues/7":
			fmt.Fprint(w, `{"number":7,"state":"open","labels":[{"name":"stale"}],"updated_at":"2020-01-01T00:00:00Z"}`)
		case "GET /repos/example/demo/issues/8":
			fmt.Fprint(w, `{"number":8,"state":"open","assignees":[{}],"updated_at":"2020-01-01T00:00:00Z"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("GITHUB_API_URL", server.URL)
	st := loadState(filepath.Join(t.TempDir(), "state.json"), "example/demo")
	st.Marked[st.key(7)] = time.Now().Add(-8 * 24 * time.Hour)
	st.Marked[st.key(99)] = time.Now()
	for _, closeDays := range []int{0, 7} {
		sweep(ghbot.NewClient("fixture"), "example/demo", st, 30, closeDays, loadOptions())
		if len(st.Marked) != 2 || len(st.WarningOnly) != 0 {
			t.Fatal("trial modified scheduled timers")
		}
	}
}

func TestWarnOnlyAndReenableGiveFullGracePeriod(t *testing.T) {
	t.Setenv("MAX_ITEMS_PER_RUN", "1")
	t.Setenv("DRY_RUN", "false")
	var mu sync.Mutex
	var warnings []string
	var labels int
	old := time.Now().Add(-65 * 24 * time.Hour).Format(time.RFC3339)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/demo/test/issues":
			current := "[]"
			if labels > 0 {
				current = `[{"name":"stale"}]`
			}
			fmt.Fprintf(w, `[{"number":1,"labels":%s,"updated_at":%q},{"number":2,"labels":[],"updated_at":%q}]`, current, old, old)
		case "GET /repos/demo/test/labels/stale":
			fmt.Fprint(w, "{}")
		case "POST /repos/demo/test/issues/1/labels":
			labels++
		case "POST /repos/demo/test/issues/1/comments":
			var data struct{ Body string }
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
				t.Error(err)
			}
			warnings = append(warnings, data.Body)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	t.Setenv("GITHUB_API_URL", server.URL)
	client := ghbot.NewClient("fixture")
	path := filepath.Join(t.TempDir(), "state.json")
	st := loadState(path, "demo/test")
	sweep(client, "demo/test", st, 30, 0, loadOptions())
	st.Marked[st.key(1)] = time.Now().Add(-50 * 24 * time.Hour)
	st.save()
	st = loadState(path, "demo/test")
	if !st.WarningOnly[st.key(1)] {
		t.Fatal("lost warning-only policy on disk")
	}
	sweep(client, "demo/test", st, 30, 7, loadOptions())
	if st.WarningOnly[st.key(1)] || time.Since(st.Marked[st.key(1)]) > time.Minute {
		t.Fatal("no new grace period")
	}
	mu.Lock()
	defer mu.Unlock()
	if labels != 1 || len(warnings) != 2 || !strings.Contains(warnings[0], "stay open") || !strings.Contains(warnings[1], "close in 7 days") {
		t.Fatalf("labels=%d warnings=%v", labels, warnings)
	}
}

func TestCloseRequiresFreshUnchangedItem(t *testing.T) {
	t.Setenv("MAX_ITEMS_PER_RUN", "")
	t.Setenv("DRY_RUN", "false")
	t.Setenv("NOTIFY_WEBHOOK_URL", "")
	old := time.Now().Add(-55 * 24 * time.Hour).Format(time.RFC3339)
	for _, tc := range []struct {
		name, updated, labels string
		close                 bool
	}{
		{"new activity", time.Now().Format(time.RFC3339), `[{"name":"stale"}]`, false},
		{"removed", old, "[]", false},
		{"pinned", old, `[{"name":"stale"},{"name":"pinned"}]`, false},
		{"timestamp missing", "", "[]", false},
		{"unchanged", old, `[{"name":"stale"}]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			closed := make(chan bool, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /repos/o/r/issues":
					fmt.Fprintf(w, `[{"number":1,"labels":[{"name":"stale"}],"updated_at":%q}]`, old)
				case "GET /repos/o/r/issues/1":
					fmt.Fprintf(w, `{"number":1,"state":"open","labels":%s,"updated_at":%q}`, tc.labels, tc.updated)
				case "PATCH /repos/o/r/issues/1":
					closed <- true
				case "POST /repos/o/r/issues/1/comments":
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
			}))
			defer server.Close()
			t.Setenv("GITHUB_API_URL", server.URL)
			st := loadState(filepath.Join(t.TempDir(), "state.json"), "o/r")
			st.Marked[st.key(1)] = time.Now().Add(-10 * 24 * time.Hour)
			sweep(ghbot.NewClient("fixture"), "o/r", st, 30, 7, loadOptions())
			if (len(closed) > 0) != tc.close {
				t.Fatalf("closed = %v", len(closed) > 0)
			}
		})
	}
}
