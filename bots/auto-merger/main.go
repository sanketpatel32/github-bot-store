// auto-merger — merges PRs labeled "automerge" once all checks pass.
// Evaluates both modern check runs and legacy commit statuses, and only
// merges the exact validated head SHA.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

type genericEvent struct {
	Action   string `json:"action"`
	SHA      string `json:"sha"`
	CheckRun struct {
		SHA string `json:"head_sha"`
	} `json:"check_run"`
	CheckSuite struct {
		SHA string `json:"head_sha"`
	} `json:"check_suite"`
	Repo struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	PR *struct {
		Number int `json:"number"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
	} `json:"pull_request"`
}

type prInfo struct {
	State     string `json:"state"`
	Draft     bool   `json:"draft"`
	Mergeable *bool  `json:"mergeable"`
	Head      struct {
		SHA string `json:"sha"`
	} `json:"head"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

// mergeMethod reads MERGE_METHOD (squash|merge|rebase, default squash) —
// validated at use so a typo can't silently pick the wrong strategy (#28).
func mergeMethod() string {
	m := os.Getenv("MERGE_METHOD")
	switch m {
	case "", "squash":
		return "squash"
	case "merge", "rebase":
		return m
	default:
		log.Printf("MERGE_METHOD %q invalid — using squash", m)
		return "squash"
	}
}

func fetchPR(client *ghbot.Client, repo string, number int) (*prInfo, error) {
	body, err := client.Do("GET", fmt.Sprintf("/repos/%s/pulls/%d", repo, number), nil)
	if err != nil {
		return nil, err
	}
	var pr prInfo
	if err := json.Unmarshal(body, &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

func (p *prInfo) automergeable() bool {
	if p.State != "open" || p.Draft {
		return false
	}
	for _, l := range p.Labels {
		if l.Name == "automerge" {
			return true
		}
	}
	return false
}

// A missing page, pending job or unknown verdict blocks merging. A selected
// workflow is also checked separately, even on a label or legacy status event.
func checksGreen(client *ghbot.Client, repo, sha string) bool {
	runs, err := client.CheckRuns(repo, sha)
	if err != nil {
		log.Printf("check runs: %v", err)
		return false
	}
	for _, r := range runs {
		if r.Status != "completed" {
			return false
		}
		switch r.Conclusion {
		case "success", "skipped", "neutral":
		default:
			return false
		}
	}
	body, err := client.Do("GET", fmt.Sprintf("/repos/%s/commits/%s/status", repo, sha), nil)
	if err != nil {
		return false
	}
	var status struct {
		State      string `json:"state"`
		TotalCount *int   `json:"total_count"`
	}
	if json.Unmarshal(body, &status) != nil || status.TotalCount == nil || *status.TotalCount < 0 {
		return false
	}
	return *status.TotalCount == 0 || status.State == "success"
}

// A label can arrive before the first check is posted. In Actions, require a
// successful run of the configured workflow on this head, including for forks.
func selectedCIPassed(client *ghbot.Client, repo, sha string, number int) bool {
	selected := os.Getenv("CI_WORKFLOW_NAME")
	if selected == "" {
		return os.Getenv("GITHUB_ACTIONS") != "true"
	}
	path := fmt.Sprintf("/repos/%s/actions/runs?event=pull_request&head_sha=%s&per_page=100", repo, url.QueryEscape(sha))
	data, err := client.Do("GET", path, nil)
	if err != nil {
		return false
	}
	var runs struct {
		Runs []ghbot.WorkflowRun `json:"workflow_runs"`
	}
	if json.Unmarshal(data, &runs) != nil {
		return false
	}
	for _, run := range runs.Runs {
		if run.Name != selected || run.Event != "pull_request" || run.HeadSHA != sha {
			continue
		}
		if run.Status != "completed" || run.Conclusion != "success" {
			return false
		}
		run.Repo = repo
		for _, n := range client.CurrentPRs(&run) {
			if n == number {
				return true
			}
		}
		return false
	}
	return false
}

func tryMerge(client *ghbot.Client, repo string, number int, expectedSHA string) {
	if expectedSHA == "" || number <= 0 {
		return
	}
	pr, err := fetchPR(client, repo, number)
	if err != nil || !pr.automergeable() || pr.Head.SHA != expectedSHA {
		return
	}
	if pr.Mergeable == nil || !*pr.Mergeable {
		log.Printf("PR #%d: waiting for mergeability", number)
		return
	}
	if !selectedCIPassed(client, repo, expectedSHA, number) || !checksGreen(client, repo, expectedSHA) {
		log.Printf("PR #%d: waiting for successful checks", number)
		return
	}
	// Labels, draft state and the head may change during the check lookups.
	pr, err = fetchPR(client, repo, number)
	if err != nil || !pr.automergeable() || pr.Head.SHA != expectedSHA || pr.Mergeable == nil || !*pr.Mergeable {
		return
	}
	if os.Getenv("DRY_RUN") == "true" {
		log.Printf("dry-run: eligible to merge PR #%d at %.10s", number, expectedSHA)
		return
	}
	data, err := client.DoOnce("PUT", fmt.Sprintf("/repos/%s/pulls/%d/merge", repo, number),
		map[string]string{"merge_method": mergeMethod(), "sha": expectedSHA})
	if err != nil {
		log.Printf("merge PR #%d: %v", number, err)
		return
	}
	var result struct {
		Merged bool `json:"merged"`
	}
	if json.Unmarshal(data, &result) != nil || !result.Merged {
		ghbot.ReportFailure("GitHub did not confirm a merge for PR #%d", number)
		return
	}
	log.Printf("merged PR #%d at %.10s", number, expectedSHA)
	ghbot.Notify("auto-merger", fmt.Sprintf("merged PR #%d in %s", number, repo))
}

func main() {
	cfg := ghbot.LoadConfig("auto-merger", "8110")
	if ghbot.HandleCLIArgs("auto-merger", cfg, "webhook") {
		return
	}
	ghbot.Serve(cfg, "auto-merger", handler(ghbot.NewClient(cfg.Token)))
}

func handler(client *ghbot.Client) ghbot.WebhookHandler {
	return func(event string, payload []byte) {
		if event == "workflow_run" {
			run := client.CompletedWorkflow(payload)
			if run != nil && run.Conclusion == "success" {
				for _, number := range client.CurrentPRs(run) {
					tryMerge(client, run.Repo, number, run.HeadSHA)
				}
			}
			return
		}
		var ev genericEvent
		if json.Unmarshal(payload, &ev) != nil || ev.Repo.FullName == "" {
			return
		}
		repo := ev.Repo.FullName
		var sha string
		switch event {
		case "pull_request":
			if ev.PR != nil && (ev.Action == "labeled" || ev.Action == "opened" || ev.Action == "synchronize" || ev.Action == "ready_for_review" || ev.Action == "reopened") {
				tryMerge(client, repo, ev.PR.Number, ev.PR.Head.SHA)
			}
			return
		case "check_suite":
			if ev.Action == "completed" {
				sha = ev.CheckSuite.SHA
			}
		case "check_run":
			if ev.Action == "completed" {
				sha = ev.CheckRun.SHA
			}
		case "status":
			sha = ev.SHA
		}
		if sha == "" {
			return
		}
		// A status on another branch must never release an unrelated PR.
		items, err := client.GetAll(fmt.Sprintf("/repos/%s/commits/%s/pulls", repo, url.PathEscape(sha)))
		if err != nil {
			return
		}
		for _, raw := range items {
			var pr struct {
				Number int `json:"number"`
				Head   struct {
					SHA string `json:"sha"`
				} `json:"head"`
				State string `json:"state"`
			}
			if json.Unmarshal(raw, &pr) == nil && pr.State == "open" && pr.Head.SHA == sha {
				tryMerge(client, repo, pr.Number, sha)
			}
		}
	}
}
