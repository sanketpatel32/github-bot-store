// flaky-test-tracker — spots flaky CI: a check run that fails and then
// passes on the same SHA without code changes is a flake, not a fix. After
// enough flakes from the same check, it opens a tracking issue.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

type checkEvent struct {
	Action   string `json:"action"`
	CheckRun struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		HeadSHA    string `json:"head_sha"`
		DetailsURL string `json:"details_url"`
	} `json:"check_run"`
	Repo struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

// state tracks the last conclusion per (check name, SHA) and flake counts
// per check name. Persisted to flaky-state.json like stale-bot's state.
type state struct {
	mu       sync.Mutex
	LastSeen map[string]lastSeen `json:"last_seen"`
	Flakes   map[string]int      `json:"flakes"`
}

type lastSeen struct {
	RunID      int64     `json:"run_id,omitempty"`
	Attempt    int       `json:"attempt,omitempty"`
	SHA        string    `json:"sha"`
	Conclusion string    `json:"conclusion"`
	At         time.Time `json:"at"`
}

func loadState() *state {
	st := &state{LastSeen: map[string]lastSeen{}, Flakes: map[string]int{}}
	data, err := os.ReadFile("flaky-state.json")
	if err == nil {
		json.Unmarshal(data, st)
	}
	if st.LastSeen == nil {
		st.LastSeen = map[string]lastSeen{}
	}
	if st.Flakes == nil {
		st.Flakes = map[string]int{}
	}
	return st
}

func (st *state) save() {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	if err := ghbot.SaveState("flaky-state.json", data); err != nil {
		ghbot.ReportFailure("save flake history: %v", err)
	}
}

func main() {
	cfg := ghbot.LoadConfig("flaky-test-tracker", "8129")
	if ghbot.HandleCLIArgs("flaky-test-tracker", cfg, "webhook") {
		return
	}
	client := ghbot.NewClient(cfg.Token)
	st := loadState()

	threshold := 3
	if v := os.Getenv("FLAKE_THRESHOLD"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1 {
			log.Fatal("FLAKE_THRESHOLD must be a positive integer")
		}
		threshold = parsed
	}
	ghbot.Serve(cfg, "flaky-test-tracker", handler(client, st, threshold))
}

// A rerun can overtake the failure event or start without the previous cache.
// Recover only the preceding attempt of this same PR build and commit.
func previousAttempt(client *ghbot.Client, run *ghbot.WorkflowRun) (lastSeen, error) {
	path := fmt.Sprintf("/repos/%s/actions/runs/%d/attempts/%d", run.Repo, run.ID, run.Attempt-1)
	body, err := client.Do("GET", path, nil)
	if err != nil {
		return lastSeen{}, err
	}
	var prev struct {
		ghbot.WorkflowRun
		UpdatedAt time.Time `json:"updated_at"`
	}
	if json.Unmarshal(body, &prev) != nil || prev.ID != run.ID || prev.WorkflowID != run.WorkflowID ||
		prev.Attempt != run.Attempt-1 || prev.Event != run.Event || prev.HeadSHA != run.HeadSHA ||
		prev.Status != "completed" || prev.Conclusion == "" || prev.UpdatedAt.IsZero() {
		return lastSeen{}, fmt.Errorf("inconsistent history for run %d attempt %d", run.ID, run.Attempt-1)
	}
	return lastSeen{RunID: prev.ID, Attempt: prev.Attempt, SHA: prev.HeadSHA, Conclusion: prev.Conclusion, At: prev.UpdatedAt}, nil
}

func handler(client *ghbot.Client, st *state, threshold int) ghbot.WebhookHandler {
	return func(event string, payload []byte) {
		var ev checkEvent
		var run *ghbot.WorkflowRun
		var runID int64
		var attempt int
		switch event {
		case "workflow_run":
			run = client.CompletedWorkflow(payload)
			if run == nil {
				return
			}
			runID, attempt = run.ID, run.Attempt
			ev.Repo.FullName = run.Repo
			ev.CheckRun.Name = fmt.Sprintf("%s (workflow %d)", run.Name, run.WorkflowID)
			ev.CheckRun.HeadSHA = run.HeadSHA
			ev.CheckRun.Conclusion = run.Conclusion
			ev.CheckRun.DetailsURL = run.URL()
		case "check_run":
			if json.Unmarshal(payload, &ev) != nil || ev.Action != "completed" {
				return
			}
		default:
			return
		}
		if ev.Repo.FullName == "" || ev.CheckRun.Name == "" || ev.CheckRun.HeadSHA == "" || (ev.CheckRun.Conclusion != "failure" && ev.CheckRun.Conclusion != "success") {
			return
		}
		repoKey := ev.Repo.FullName + "|" + ev.CheckRun.Name
		key := repoKey + "|" + ev.CheckRun.HeadSHA
		ghbot.WithResourceLock("flake:"+repoKey, func() {
			st.mu.Lock()
			prev, seen := st.LastSeen[key]
			count := st.Flakes[repoKey]
			st.mu.Unlock()
			if runID != 0 && seen && prev.RunID == runID && prev.Attempt >= attempt {
				return
			}
			if attempt > 1 && run.Conclusion == "success" && (prev.RunID != runID || prev.Attempt != attempt-1) {
				var err error
				prev, err = previousAttempt(client, run)
				if err != nil {
					ghbot.ReportFailure("read previous CI attempt: %v", err)
					return
				}
				seen = true
			}
			isFlake := seen && prev.Conclusion == "failure" && ev.CheckRun.Conclusion == "success" && time.Since(prev.At) <= 7*24*time.Hour
			if isFlake {
				count++
			}
			if isFlake && count >= threshold {
				name := strings.Join(strings.Fields(ev.CheckRun.Name), " ")
				title := fmt.Sprintf("Flaky check: %s (%d flakes)", name, count)
				marker := fmt.Sprintf("<!-- flaky:%s -->", strings.Join(strings.Fields(repoKey), " "))
				body := fmt.Sprintf("%s\n**%s** failed and later passed on the same commit %d times.\n\nLatest example: %s", marker, name, count, ev.CheckRun.DetailsURL)
				// Keep the preceding failure on disk until GitHub accepts the update.
				// A retried delivery can then reconcile without counting another flake.
				if err := client.TrackIssue(ev.Repo.FullName, "flaky-test", title, body, false); err != nil {
					ghbot.ReportFailure("track flaky check: %v", err)
					return
				}
			}
			st.mu.Lock()
			defer st.mu.Unlock()
			st.LastSeen[key] = lastSeen{RunID: runID, Attempt: attempt, SHA: ev.CheckRun.HeadSHA, Conclusion: ev.CheckRun.Conclusion, At: time.Now()}
			for k, v := range st.LastSeen {
				if time.Since(v.At) > 7*24*time.Hour {
					delete(st.LastSeen, k)
				}
			}
			if isFlake {
				st.Flakes[repoKey] = count
			}
			if os.Getenv("DRY_RUN") != "true" {
				st.save()
			}
		})
	}
}
