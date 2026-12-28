// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
)

// WorkflowRun is the portion of a completed Actions run used for PR metadata.
// No artifact, output or checkout from the triggering PR is needed.
type WorkflowRun struct {
	ID             int64  `json:"id"`
	WorkflowID     int64  `json:"workflow_id"`
	Number         int    `json:"run_number"`
	Attempt        int    `json:"run_attempt"`
	Name           string `json:"name"`
	Event          string `json:"event"`
	Status         string `json:"status"`
	Conclusion     string `json:"conclusion"`
	HeadSHA        string `json:"head_sha"`
	HeadBranch     string `json:"head_branch"`
	HeadRepository struct {
		FullName string `json:"full_name"`
	} `json:"head_repository"`
	PullRequests []struct {
		Number int `json:"number"`
	} `json:"pull_requests"`
	Repo string `json:"-"`
}

func (r *WorkflowRun) URL() string {
	return fmt.Sprintf("https://github.com/%s/actions/runs/%d", r.Repo, r.ID)
}

// CompletedWorkflow accepts only the explicitly selected PR workflow. Re-read
// the run so a delayed completion cannot overwrite or act on a newer attempt.
func (c *Client) CompletedWorkflow(payload []byte) *WorkflowRun {
	var event struct {
		Action string `json:"action"`
		Repo   struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		Run WorkflowRun `json:"workflow_run"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil
	}
	run := event.Run
	selected := os.Getenv("CI_WORKFLOW_NAME")
	if event.Action != "completed" || run.Event != "pull_request" || selected == "" ||
		run.Name != selected || run.Name == os.Getenv("GITHUB_WORKFLOW") {
		return nil
	}
	if event.Repo.FullName == "" || run.ID < 1 || run.WorkflowID < 1 || run.Attempt < 1 || run.HeadSHA == "" {
		log.Print("incomplete workflow_run event")
		recordAPIFailure()
		return nil
	}
	data, err := c.Do("GET", fmt.Sprintf("/repos/%s/actions/runs/%d", event.Repo.FullName, run.ID), nil)
	if err != nil {
		log.Printf("workflow run: %v", err)
		return nil
	}
	var current WorkflowRun
	if err := json.Unmarshal(data, &current); err != nil {
		recordAPIFailure()
		return nil
	}
	if current.ID != run.ID || current.WorkflowID != run.WorkflowID || current.Attempt != run.Attempt ||
		current.Event != "pull_request" || current.HeadSHA != run.HeadSHA || current.Status != "completed" ||
		current.Name != selected || current.Conclusion == "" || current.Conclusion != run.Conclusion {
		log.Printf("ignored outdated workflow run %d attempt %d", run.ID, run.Attempt)
		return nil
	}
	current.Repo = event.Repo.FullName
	return &current
}

// CurrentPRs handles the empty pull_requests array GitHub can return for forks.
// A head branch hint alone is never enough to authorize a comment or merge.
func (c *Client) CurrentPRs(run *WorkflowRun) []int {
	path := "/repos/" + run.Repo + "/pulls"
	var candidates []int
	for _, pr := range run.PullRequests {
		if pr.Number > 0 {
			candidates = append(candidates, pr.Number)
		}
	}
	if len(candidates) == 0 {
		owner, _, ok := strings.Cut(run.HeadRepository.FullName, "/")
		if !ok || owner == "" || run.HeadBranch == "" {
			return nil
		}
		items, err := c.GetAll(path + "?state=open&head=" + url.QueryEscape(owner+":"+run.HeadBranch))
		if err != nil {
			log.Printf("PR lookup: %v", err)
			return nil
		}
		for _, raw := range items {
			var pr struct {
				Number int `json:"number"`
			}
			if json.Unmarshal(raw, &pr) != nil || pr.Number < 1 {
				ReportFailure("invalid pull request in fork lookup for run %d", run.ID)
				return nil
			}
			candidates = append(candidates, pr.Number)
		}
	}
	var matched []int
	for _, number := range candidates {
		data, err := c.Do("GET", fmt.Sprintf("%s/%d", path, number), nil)
		if err != nil {
			log.Printf("PR #%d: %v", number, err)
			if len(run.PullRequests) == 0 {
				// An unreadable candidate is not evidence that another PR
				// is the only match for this fork.
				return nil
			}
			continue
		}
		var pr struct {
			State string `json:"state"`
			Head  struct {
				SHA  string `json:"sha"`
				Ref  string `json:"ref"`
				Repo struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
		}
		if json.Unmarshal(data, &pr) != nil || pr.State == "" || pr.State == "open" && pr.Head.SHA == "" {
			ReportFailure("incomplete metadata for PR #%d", number)
			return nil
		}
		if pr.State != "open" || pr.Head.SHA != run.HeadSHA ||
			(run.HeadBranch != "" && pr.Head.Ref != run.HeadBranch) ||
			(run.HeadRepository.FullName != "" && !strings.EqualFold(pr.Head.Repo.FullName, run.HeadRepository.FullName)) {
			continue
		}
		matched = append(matched, number)
	}
	// A single fork branch can target more than one base branch. When
	// GitHub omits the association, never guess which PR owns the run.
	if len(run.PullRequests) == 0 && len(matched) > 1 {
		log.Printf("run %d matches several open PRs, leaving them unchanged", run.ID)
		return nil
	}
	return matched
}

type CheckRun struct {
	Name       string `json:"name"`
	URL        string `json:"html_url"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

type PullFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Status           string `json:"status"`
	Patch            string `json:"patch"`
}

// PullFiles is shared by PR metadata jobs. A truncated listing must not
// produce a passing status, an incorrect size label or a partial review request.
func (c *Client) PullFiles(repo string, number, expected int) ([]PullFile, error) {
	items, err := c.GetAll(fmt.Sprintf("/repos/%s/pulls/%d/files", repo, number))
	if err != nil {
		return nil, err
	}
	if expected > 0 && len(items) != expected {
		recordAPIFailure()
		return nil, fmt.Errorf("PR #%d: received %d of %d files", number, len(items), expected)
	}
	files := make([]PullFile, len(items))
	for i, raw := range items {
		f := &files[i]
		if json.Unmarshal(raw, f) != nil || f.Filename == "" || f.Additions < 0 || f.Deletions < 0 {
			recordAPIFailure()
			return nil, fmt.Errorf("PR #%d: incomplete metadata for file %d", number, i+1)
		}
	}
	return files, nil
}

// CheckRuns reads the entire set. A truncated first page must never be treated
// as a green build or erase a failure reported on a later page.
func (c *Client) CheckRuns(repo, sha string) ([]CheckRun, error) {
	var result []CheckRun
	expected := -1
	for page := 1; ; page++ {
		body, err := c.Do("GET", fmt.Sprintf("/repos/%s/commits/%s/check-runs?per_page=100&page=%d", repo, sha, page), nil)
		if err != nil {
			return nil, err
		}
		var chunk struct {
			Count *int       `json:"total_count"`
			Runs  []CheckRun `json:"check_runs"`
		}
		if json.Unmarshal(body, &chunk) != nil || chunk.Count == nil || *chunk.Count < 0 || chunk.Runs == nil {
			return nil, fmt.Errorf("invalid check runs for %.10s", sha)
		}
		if expected >= 0 && expected != *chunk.Count {
			return nil, fmt.Errorf("the set of check runs changed during pagination")
		}
		expected = *chunk.Count
		result = append(result, chunk.Runs...)
		if len(result) == *chunk.Count {
			return result, nil
		}
		if len(result) > *chunk.Count || len(chunk.Runs) == 0 {
			return nil, fmt.Errorf("received %d of %d check runs", len(result), *chunk.Count)
		}
	}
}
