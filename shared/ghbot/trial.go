// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// A trial is bound to one repository. Parse the entire list before any reads.
// An empty or malformed setting must never fall back to a full sweep.
func trialNumbers(repo, raw string) ([]int, error) {
	target, list, ok := strings.Cut(raw, "#")
	if !ok || !ValidRepository(target) || !strings.EqualFold(target, repo) {
		return nil, fmt.Errorf("TRIAL_ITEMS must match the target repository")
	}
	parts := strings.Split(list, ",")
	if len(parts) > 10 {
		return nil, fmt.Errorf("a trial supports at most 10 items")
	}
	seen := make(map[int]bool)
	numbers := make([]int, 0, len(parts))
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || strconv.Itoa(n) != part || seen[n] {
			return nil, fmt.Errorf("TRIAL_ITEMS requires distinct positive item numbers")
		}
		seen[n] = true
		numbers = append(numbers, n)
	}
	return numbers, nil
}

// Trial records only item numbers and bot-defined actions for the Actions
// summary. Never include issue text, reviewer logins or event bodies.
type Trial struct {
	repo, kind string
	numbers    []int
	results    map[int]string
	failures   int
}

func (t *Trial) Record(number int, action string) {
	if t != nil {
		t.results[number] = action
	}
}

func (t *Trial) Finish() {
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if t == nil || path == "" {
		return
	}
	var out strings.Builder
	if os.Getenv("DRY_RUN") == "true" {
		out.WriteString("## Trial preview\n\nNo changes were made.\n\n")
	} else {
		out.WriteString("## Trial results\n\n")
	}
	failed := apiFailureCount() > t.failures
	if failed {
		out.WriteString("Some requests failed. Check the job log before retrying.\n\n")
	}
	out.WriteString("| Item | Action |\n| --- | --- |\n")
	for _, n := range t.numbers {
		result := t.results[n]
		if result == "" {
			result = "No change needed"
			if failed {
				result = "Unconfirmed"
			}
		}
		fmt.Fprintf(&out, "| [#%d](https://github.com/%s/%s/%d) | %s |\n", n, t.repo, t.kind, n, result)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		_, err = f.WriteString(out.String())
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		ReportFailure("write trial summary: %v", err)
	}
}

// SweepItems keeps the normal paginated list for scheduled runs. Trials fetch
// only the chosen issues or PRs and never rely on data imported from a report.
func (c *Client) SweepItems(repo, resource string) ([]json.RawMessage, *Trial, error) {
	base := "/repos/" + repo + "/" + resource
	raw, trial := os.LookupEnv("TRIAL_ITEMS")
	if !trial {
		items, err := c.GetAll(base + "?state=open")
		return items, nil, err
	}
	numbers, err := trialNumbers(repo, raw)
	if err != nil {
		return nil, nil, err
	}
	if current := os.Getenv("GITHUB_REPOSITORY"); current != "" && !strings.EqualFold(current, repo) {
		return nil, nil, fmt.Errorf("trial belongs to a different repository")
	}
	t := &Trial{repo: repo, numbers: numbers, kind: "issues", results: make(map[int]string), failures: apiFailureCount()}
	if resource == "pulls" {
		t.kind = "pull"
	}
	var items []json.RawMessage
	for _, n := range numbers {
		body, err := c.Do("GET", base+"/"+strconv.Itoa(n), nil)
		if err != nil {
			return nil, nil, fmt.Errorf("read trial item #%d: %w", n, err)
		}
		var item struct {
			Number int    `json:"number"`
			State  string `json:"state"`
			PR     any    `json:"pull_request"`
		}
		if json.Unmarshal(body, &item) != nil || item.Number != n || (item.State != "open" && item.State != "closed") {
			return nil, nil, fmt.Errorf("unexpected response for trial item #%d", n)
		}
		if item.State == "closed" {
			t.Record(n, "Skipped · already closed")
			continue
		}
		if resource == "issues" && item.PR != nil {
			t.Record(n, "Skipped · pull request")
			continue
		}
		items = append(items, body)
	}
	return items, t, nil
}
