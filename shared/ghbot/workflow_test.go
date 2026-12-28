// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func localClient(t *testing.T, serve http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(serve)
	t.Cleanup(server.Close)
	t.Setenv("GITHUB_API_URL", server.URL)
	t.Setenv("DRY_RUN", "false")
	return NewClient("fixture")
}

func TestDryRunIsReadOnly(t *testing.T) {
	var calls atomic.Int32
	client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"data":{"ok":true}}`)
	})
	t.Setenv("NOTIFY_WEBHOOK_URL", apiBase()+"/notify")
	t.Setenv("DRY_RUN", "true")
	Notify("fixture", "should never leave this process")
	for _, method := range []string{"POST", "PATCH", "PUT", "DELETE"} {
		if _, err := client.DoOnce(method, "/writes", nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{`mutation { write }`, " # comment\nmutation Test { write }"} {
		if _, err := client.GraphQL(q, nil); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("preview sent %d requests", calls.Load())
	}
	if _, err := client.Do("GET", "/reads", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := client.GraphQL("query { read }", nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DRY_RUN", "false")
	Notify("fixture", "local positive control")
	if calls.Load() != 3 {
		t.Fatalf("got %d calls, want REST and GraphQL reads and the positive control", calls.Load())
	}
}

func TestAPIFailureClassification(t *testing.T) {
	client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/labels":
			http.Error(w, `{"errors":[{"code":"already_exists"}]}`, 422)
		case "/denied":
			http.Error(w, "denied", 403)
		case "/bad":
			fmt.Fprint(w, "null")
		default:
			http.NotFound(w, r)
		}
	})
	before := apiFailureCount()
	client.EnsureLabel("o/r", "bug", "ffffff", "")
	if _, err := client.Do("GET", "/optional", nil); !IsNotFound(err) {
		t.Fatal(err)
	}
	if got := apiFailureCount() - before; got != 0 {
		t.Fatalf("expected lookup counted as failure: %d", got)
	}
	client.Do("POST", "/denied", nil)
	client.Do("PATCH", "/missing", nil)
	if _, err := client.GetAll("/bad"); err == nil {
		t.Fatal("accepted a null list")
	}
	if got := apiFailureCount() - before; got != 3 {
		t.Fatalf("%d failures recorded", got)
	}
}

func TestWorkflowCompletionRejectsOtherEventsAndAttempts(t *testing.T) {
	t.Setenv("CI_WORKFLOW_NAME", "ci")
	t.Setenv("GITHUB_WORKFLOW", "bot checks")
	const run = `{"workflow_id":4,"name":"ci","id":7,"event":"pull_request","head_sha":"abc","run_attempt":2,"status":"completed","conclusion":"success"}`
	payload := `{"repository":{"full_name":"o/r"},"action":"completed","workflow_run":` + run + "}"
	var calls atomic.Int32
	client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/repos/o/r/actions/runs/7" {
			t.Errorf("unexpected %s", r.URL.Path)
		}
		fmt.Fprint(w, run)
	})
	for _, pair := range [][2]string{{"ci", "unrelated"}, {"pull_request", "push"}, {"completed", "requested"}, {`"run_attempt":2`, `"run_attempt":1`}} {
		if client.CompletedWorkflow([]byte(strings.Replace(payload, pair[0], pair[1], 1))) != nil {
			t.Errorf("accepted %v", pair)
		}
	}
	if c := client.CompletedWorkflow([]byte(payload)); c == nil || c.Repo != "o/r" || c.Attempt != 2 {
		t.Fatalf("expected current run, got %v", c)
	}
	t.Setenv("GITHUB_WORKFLOW", "ci")
	if client.CompletedWorkflow([]byte(payload)) != nil {
		t.Fatal("accepted own workflow")
	}
	if calls.Load() != 2 {
		t.Fatalf("got %d API calls instead of 2", calls.Load())
	}
}

func TestCheckRunsRequireEveryPage(t *testing.T) {
	for _, last := range []string{`{"total_count":2,"check_runs":[{"status":"completed","conclusion":"failure"}]}`, `{"total_count":2,"check_runs":[]}`, `{}`} {
		client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" {
				fmt.Fprint(w, `{"total_count":2,"check_runs":[{"status":"completed","conclusion":"success"}]}`)
			} else {
				fmt.Fprint(w, last)
			}
		})
		runs, err := client.CheckRuns("o/r", "abc")
		if strings.Contains(last, "failure") {
			if err != nil || len(runs) != 2 || runs[1].Conclusion != "failure" {
				t.Fatalf("%v %v", runs, err)
			}
		} else if err == nil {
			t.Fatalf("accepted incomplete response %s", last)
		}
	}
}

func TestPullFilesRejectsIncompleteResults(t *testing.T) {
	const one = `[{"filename":"cmd/main.go","additions":12,"deletions":1,"status":"added","patch":"+package main"}]`
	for _, tc := range []struct {
		body     string
		expected int
		ok       bool
	}{
		{one, 1, true},
		{one, 0, true}, // Some deliveries omit the count.
		{one, 2, false},
		{`[null]`, 1, false},
		{`[{"filename":"cmd/main.go","additions":-1}]`, 1, false},
		{"", 1, false},
	} {
		client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RequestURI() != "/repos/o/r/pulls/7/files?per_page=100&page=1" {
				t.Errorf("unexpected URL %s", r.URL)
			}
			if tc.body == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, tc.body)
		})
		before := apiFailureCount()
		files, err := client.PullFiles("o/r", 7, tc.expected)
		if tc.ok {
			if err != nil || len(files) != 1 || files[0].Patch != "+package main" || apiFailureCount() != before {
				t.Fatalf("valid file rejected: %v, %v", files, err)
			}
		} else if err == nil || files != nil || apiFailureCount() == before {
			t.Fatalf("missing failure for %q, count %d", tc.body, tc.expected)
		}
	}
}

func TestForkLookupRejectsMultiplePossibleBases(t *testing.T) {
	var run WorkflowRun
	if err := json.Unmarshal([]byte(`{"head_sha":"abc","head_branch":"branch","head_repository":{"full_name":"fork/repo"}}`), &run); err != nil {
		t.Fatal(err)
	}
	run.Repo = "team/repo"
	const match = `{"state":"open","head":{"sha":"abc","ref":"branch","repo":{"full_name":"fork/repo"}}}`
	for _, second := range []string{match, "", `{}`} {
		client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/team/repo/pulls":
				fmt.Fprint(w, `[{"number":1},{"number":2}]`)
			case "/repos/team/repo/pulls/1":
				fmt.Fprint(w, match)
			default:
				if second == "" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, second)
			}
		})
		if prs := client.CurrentPRs(&run); len(prs) != 0 {
			t.Fatalf("guessed PRs %v for ambiguous fork branch", prs)
		}
	}
}
