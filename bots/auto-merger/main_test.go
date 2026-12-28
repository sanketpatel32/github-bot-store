package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

// testClient points a ghbot.Client at a local test server by overriding
// the API base — ghbot hardcodes api.github.com, so we rewrite via transport.
type rewriteTransport struct{ target string }

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.URL.Scheme = "http"
	req.URL.Host = t.target
	req.Host = t.target
	return http.DefaultTransport.RoundTrip(req)
}

func newTestClient(t *testing.T, handler http.HandlerFunc) (*ghbot.Client, func()) {
	t.Helper()
	srv := httptest.NewServer(handler)
	host := srv.URL[len("http://"):]
	c := ghbot.NewClient("test-token")
	c.SetHTTPClient(&http.Client{Transport: rewriteTransport{host}})
	return c, srv.Close
}

func checkRunsPayload(total int, statuses [][2]string) string {
	type run struct {
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	}
	runs := []run{}
	for _, s := range statuses {
		runs = append(runs, run{Status: s[0], Conclusion: s[1]})
	}
	out, _ := json.Marshal(map[string]any{"total_count": total, "check_runs": runs})
	return string(out)
}

func TestChecksGreen(t *testing.T) {
	cases := []struct {
		name      string
		runs      string
		legacy    string
		wantGreen bool
	}{
		{"all success", checkRunsPayload(2, [][2]string{{"completed", "success"}, {"completed", "success"}}),
			`{"state":"success","total_count":1}`, true},
		{"one failure", checkRunsPayload(2, [][2]string{{"completed", "success"}, {"completed", "failure"}}),
			`{"state":"success","total_count":0}`, false},
		{"in progress", checkRunsPayload(1, [][2]string{{"in_progress", ""}}),
			`{"state":"success","total_count":1}`, false},
		{"skipped counts green", checkRunsPayload(2, [][2]string{{"completed", "success"}, {"completed", "skipped"}}),
			`{"state":"success","total_count":0}`, true},
		{"neutral counts green", checkRunsPayload(1, [][2]string{{"completed", "neutral"}}),
			`{"state":"success","total_count":0}`, true},
		{"invalid combined status", checkRunsPayload(0, nil), `{"invalid":true}`, false},
		{"truncated checks", checkRunsPayload(4, nil), `{"state":"success","total_count":1}`, false},
		{"invalid runs", `{}`, `{"state":"success","total_count":1}`, false},
		{"no checks at all", checkRunsPayload(0, nil),
			`{"state":"pending","total_count":0}`, true},
		{"legacy failure blocks", checkRunsPayload(0, nil),
			`{"state":"failure","total_count":2}`, false},
		{"legacy pending blocks", checkRunsPayload(0, nil),
			`{"state":"pending","total_count":1}`, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, closeSrv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/o/r/commits/sha1/check-runs" {
					fmt.Fprint(w, tc.runs)
					return
				}
				if r.URL.Path == "/repos/o/r/commits/sha1/status" {
					fmt.Fprint(w, tc.legacy)
					return
				}
				http.Error(w, "unexpected: "+r.URL.Path, 500)
			})
			defer closeSrv()
			if got := checksGreen(client, "o/r", "sha1"); got != tc.wantGreen {
				t.Errorf("checksGreen = %v, want %v", got, tc.wantGreen)
			}
		})
	}
}

func TestAutomergeable(t *testing.T) {
	mk := func(state string, labels ...string) *prInfo {
		p := &prInfo{State: state}
		for _, l := range labels {
			p.Labels = append(p.Labels, struct {
				Name string `json:"name"`
			}{Name: l})
		}
		return p
	}
	if !mk("open", "automerge").automergeable() {
		t.Error("open+automerge should be automergeable")
	}
	if mk("closed", "automerge").automergeable() {
		t.Error("closed PR must not be automergeable")
	}
	if mk("open", "bug").automergeable() {
		t.Error("open without label must not be automergeable")
	}
}

// The merge decision must be based on current metadata. Every case uses the
// real handler and a local API. No GitHub token, network or merge is involved.
func TestMergeRechecksLabelHeadDraftAndWorkflow(t *testing.T) {
	const pr = `{"number":7,"state":"open","draft":false,"mergeable":true,"head":{"sha":"abc","ref":"branch","repo":{"full_name":"o/r"}},"labels":[{"name":"automerge"}]}`
	const event = `{"action":"labeled","repository":{"full_name":"o/r"},"pull_request":{"number":7,"head":{"sha":"abc"}}}`
	const good = `{"workflow_runs":[{"event":"pull_request","name":"ci","head_sha":"abc","status":"completed","conclusion":"success","pull_requests":[{"number":7}]}]}`
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("CI_WORKFLOW_NAME", "ci")
	t.Setenv("NOTIFY_WEBHOOK_URL", "")
	t.Setenv("MERGE_METHOD", "squash")
	for _, tc := range []struct {
		name, initial, latest, workflow string
		dry, merge                      bool
	}{
		{"current approved label", pr, pr, good, false, true},
		{"dry run", pr, pr, good, true, false},
		{"no result for chosen workflow", pr, pr, `{"workflow_runs":[]}`, false, false},
		{"pending run", pr, pr, strings.Replace(good, "completed", "waiting", 1), false, false},
		{"different workflow", pr, pr, strings.Replace(good, `"ci"`, `"other"`, 1), false, false},
		{"draft", strings.Replace(pr, "false", "true", 1), pr, good, false, false},
		{"unknown mergeability", strings.Replace(pr, "true", "null", 1), pr, good, false, false},
		{"head moved", pr, strings.Replace(pr, "abc", "new", 1), good, false, false},
		{"label removed", pr, strings.Replace(pr, "automerge", "hold", 1), good, false, false},
		{"draft after checks", pr, strings.Replace(pr, "false", "true", 1), good, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DRY_RUN", fmt.Sprint(tc.dry))
			var merged, reads atomic.Int32
			client, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /repos/o/r/pulls/7":
					if reads.Add(1) < 3 {
						fmt.Fprint(w, tc.initial)
					} else {
						fmt.Fprint(w, tc.latest)
					}
				case "GET /repos/o/r/actions/runs":
					fmt.Fprint(w, tc.workflow)
				case "GET /repos/o/r/commits/abc/check-runs":
					fmt.Fprint(w, checkRunsPayload(1, [][2]string{{"completed", "success"}}))
				case "GET /repos/o/r/commits/abc/status":
					fmt.Fprint(w, `{"state":"pending","total_count":0}`)
				case "PUT /repos/o/r/pulls/7/merge":
					var opts map[string]string
					if json.NewDecoder(r.Body).Decode(&opts) != nil || opts["sha"] != "abc" || opts["merge_method"] != "squash" {
						t.Error("missing commit or method")
					}
					merged.Add(1)
					fmt.Fprint(w, `{"merged":true}`)
				default:
					t.Errorf("unexpected %s", r.URL)
					w.WriteHeader(404)
				}
			})
			defer closeServer()
			handler(client)("pull_request", []byte(event))
			if (merged.Load() == 1) != tc.merge {
				t.Fatalf("attempted %d merges, expected merge %v", merged.Load(), tc.merge)
			}
		})
	}
}
