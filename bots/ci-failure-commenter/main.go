// ci-failure-commenter — when a check fails on a commit that belongs to a PR,
// comments which checks failed with links to the logs. Collapses repeat
// failures into one updated comment instead of spamming.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

const marker = "<!-- ci-failure-commenter -->"

type CheckEvent struct {
	Action   string `json:"action"`
	CheckRun *struct {
		HeadSHA      string `json:"head_sha"`
		Conclusion   string `json:"conclusion"`
		Name         string `json:"name"`
		HTMLURL      string `json:"html_url"`
		PullRequests []struct {
			Number int `json:"number"`
		} `json:"pull_requests"`
	} `json:"check_run"`
	CheckSuite *struct {
		HeadSHA      string `json:"head_sha"`
		Conclusion   string `json:"conclusion"`
		PullRequests []struct {
			Number int `json:"number"`
		} `json:"pull_requests"`
	} `json:"check_suite"`
	Repo struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func main() {
	cfg := ghbot.LoadConfig("ci-failure-commenter", "8115")
	if ghbot.HandleCLIArgs("ci-failure-commenter", cfg, "webhook") {
		return
	}
	client := ghbot.NewClient(cfg.Token)

	ghbot.Serve(cfg, "ci-failure-commenter", handler(client))
}

func handler(client *ghbot.Client) ghbot.WebhookHandler {
	return func(event string, payload []byte) {
		if event == "workflow_run" {
			run := client.CompletedWorkflow(payload)
			if run == nil {
				return
			}
			failed := run.Conclusion != "success"
			switch run.Conclusion {
			case "failure", "timed_out", "action_required", "startup_failure", "success":
			default:
				return
			}
			marker := fmt.Sprintf("<!-- ci-failure-commenter:workflow:%d -->", run.WorkflowID)
			result := "passed"
			if failed {
				result = strings.ReplaceAll(run.Conclusion, "_", " ")
			}
			body := fmt.Sprintf("%s\n**%s** — %s on the current PR head. [Run #%d, attempt %d](%s)", marker, run.Name, result, run.Number, run.Attempt, run.URL())
			for _, number := range client.CurrentPRs(run) {
				client.ManageComment(run.Repo, number, marker, body, failed)
			}
			return
		}
		var ev CheckEvent
		if err := json.Unmarshal(payload, &ev); err != nil {
			return
		}

		var sha string
		var prNumbers []int
		switch {
		case event == "check_run" && ev.CheckRun != nil:
			if ev.Action != "completed" {
				return
			}
			sha = ev.CheckRun.HeadSHA
			for _, pr := range ev.CheckRun.PullRequests {
				prNumbers = append(prNumbers, pr.Number)
			}
		case event == "check_suite" && ev.CheckSuite != nil:
			if ev.Action != "completed" {
				return
			}
			sha = ev.CheckSuite.HeadSHA
			for _, pr := range ev.CheckSuite.PullRequests {
				prNumbers = append(prNumbers, pr.Number)
			}
		default:
			return
		}
		if len(prNumbers) == 0 {
			return
		}

		runs, err := client.CheckRuns(ev.Repo.FullName, sha)
		if err != nil {
			log.Printf("check-runs: %v", err)
			return
		}
		var failed []string
		pending := len(runs) == 0
		for _, r := range runs {
			if r.Status != "completed" {
				pending = true
				continue
			}
			switch r.Conclusion {
			case "failure", "timed_out", "action_required", "startup_failure":
				failed = append(failed, fmt.Sprintf("- [%s](%s) — %s", r.Name, r.URL, r.Conclusion))
			case "success", "skipped", "neutral":
			default:
				pending = true
			}
		}
		if len(failed) == 0 && pending {
			return
		}
		for _, number := range prNumbers {
			// never publish failure feedback for an outdated head — delayed
			// events for the previous commit must not overwrite the feedback
			// for the push a contributor is looking at now (#137)
			prBody, err := client.Do("GET", fmt.Sprintf("/repos/%s/pulls/%d", ev.Repo.FullName, number), nil)
			if err != nil {
				continue
			}
			var prDetail struct {
				State string `json:"state"`
				Head  struct {
					SHA string `json:"sha"`
				} `json:"head"`
			}
			if json.Unmarshal(prBody, &prDetail) != nil || prDetail.Head.SHA != sha || prDetail.State != "open" {
				log.Printf("PR #%d: event sha %.7s is not current head — skipping", number, sha)
				continue
			}

			var body string
			if len(failed) == 0 {
				// checks green again — a comment still screaming failure on a
				// repaired PR is worse than no comment (#137)
				body = marker + "\n✅ CI is green on the latest push."
			} else {
				body = marker + "\n**CI is failing** on the latest push:\n\n" + strings.Join(failed, "\n") +
					"\n\n_Click a check to see the logs._"
			}
			// green resolution only edits an existing warning — posting a
			// fresh "CI is green" comment on a PR that never had a failure
			// would be noise on every successful push
			client.ManageComment(ev.Repo.FullName, number, marker, body, len(failed) > 0)
		}
	}
}
