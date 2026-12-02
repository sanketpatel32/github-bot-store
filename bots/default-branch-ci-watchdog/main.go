// default-branch-ci-watchdog tracks failures in a GitHub Actions workflow on
// the default branch. It keeps one open issue per failing workflow.
package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

const name = "default-branch-ci-watchdog"
const label = "bot:default-branch-ci"
const markerPrefix = "<!-- " + name + ":"

var repoName = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
var workflowName = regexp.MustCompile(`^(?:[A-Za-z0-9_.-]+\.ya?ml|[0-9]+)$`)
var legacyRunLink = regexp.MustCompile(`\[Open run #([0-9]+), attempt ([0-9]+)\]\(`)

type workflow struct {
	ID   int64  `json:"id"`
	Path string `json:"path"`
}

type workflowRun struct {
	ID         int64  `json:"id"`
	WorkflowID int64  `json:"workflow_id"`
	Number     int    `json:"run_number"`
	Attempt    int    `json:"run_attempt"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"html_url"`
}

func (r workflowRun) compare(other workflowRun) int {
	return cmp.Or(cmp.Compare(r.Number, other.Number), cmp.Compare(r.Attempt, other.Attempt))
}

type alertIssue struct {
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	PullRequest json.RawMessage `json:"pull_request"`
	run         workflowRun
}

func sweep(client *ghbot.Client, repo, workflowRef string) error {
	base := "/repos/" + repo
	body, err := client.Do("GET", base, nil)
	if err != nil {
		return fmt.Errorf("read repository: %w", err)
	}
	var info struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal(body, &info); err != nil || info.DefaultBranch == "" {
		return fmt.Errorf("missing default branch for %s", repo)
	}

	workflowPath := base + "/actions/workflows/" + workflowRef
	body, err = client.Do("GET", workflowPath, nil)
	if ghbot.IsNotFound(err) {
		return fmt.Errorf("workflow %q is missing or inaccessible in %s. Check CI_WORKFLOW and Actions read access: %w", workflowRef, repo, err)
	}
	if err != nil {
		return fmt.Errorf("read workflow %s: %w", workflowRef, err)
	}
	var selected workflow
	if err := json.Unmarshal(body, &selected); err != nil || selected.ID <= 0 || selected.Path == "" {
		return fmt.Errorf("invalid metadata for workflow %s", workflowRef)
	}
	id := strconv.FormatInt(selected.ID, 10)
	run, err := latestResult(client, base+"/actions/workflows/"+id+"/runs", info.DefaultBranch)
	if err != nil || run.ID == 0 {
		return err
	}
	alerts, err := findAlerts(client, base, selected, run)
	if err != nil {
		return err
	}
	for _, alert := range alerts {
		order := run.compare(alert.run)
		if order < 0 || (order == 0 && run.Conclusion == "success") {
			return nil
		}
	}
	if run.Conclusion == "success" {
		return closeAlerts(client, base, alerts, "completed")
	}

	filename := path.Base(selected.Path)
	marker := fmt.Sprintf("%s%d:%d:%d -->", markerPrefix, selected.ID, run.Number, run.Attempt)
	title := "Default branch check failed: " + filename
	alert := fmt.Sprintf("%s\nThe latest push run of **%s** on `%s` ended with **%s**.\n\n[Open run #%d, attempt %d](%s)\n\nThis issue closes when this run or a newer push run passes.",
		marker, filename, info.DefaultBranch, run.Conclusion, run.ID, run.Attempt, run.URL)
	if len(alerts) > 0 {
		slices.SortFunc(alerts, func(a, b alertIssue) int { return cmp.Compare(a.Number, b.Number) })
		existing := alerts[0]
		if existing.Title != title || existing.Body != alert {
			if _, err := client.Do("PATCH", fmt.Sprintf("%s/issues/%d", base, existing.Number),
				map[string]string{"title": title, "body": alert}); err != nil {
				return err
			}
		}
		return closeAlerts(client, base, alerts[1:], "not_planned")
	}

	labelPath := base + "/labels/" + url.PathEscape(label)
	if _, err := client.Do("GET", labelPath, nil); err != nil {
		if !ghbot.IsNotFound(err) {
			return fmt.Errorf("read alert label: %w", err)
		}
		if _, err := client.DoOnce("POST", base+"/labels", map[string]string{
			"name": label, "color": "b60205", "description": "Managed default branch workflow alerts",
		}); err != nil {
			// Another workflow's watchdog may have just created the same label.
			if _, checkErr := client.Do("GET", labelPath, nil); checkErr != nil {
				return fmt.Errorf("create alert label: %w", err)
			}
		}
	}
	// An uncertain POST result is reconciled on the next sweep before creating again.
	_, err = client.DoOnce("POST", base+"/issues",
		map[string]any{"title": title, "body": alert, "labels": []string{label}})
	return err
}

func latestResult(client *ghbot.Client, runsPath, branch string) (workflowRun, error) {
	const pageSize = 100
	query := url.Values{"branch": {branch}, "event": {"push"}, "per_page": {strconv.Itoa(pageSize)}}
	for page := 1; page <= 1000/pageSize; page++ {
		query.Set("page", strconv.Itoa(page))
		body, err := client.Do("GET", runsPath+"?"+query.Encode(), nil)
		if err != nil {
			return workflowRun{}, fmt.Errorf("read workflow runs: %w", err)
		}
		var runs struct {
			Runs []workflowRun `json:"workflow_runs"`
		}
		if err := json.Unmarshal(body, &runs); err != nil {
			return workflowRun{}, fmt.Errorf("decode workflow runs: %w", err)
		}
		for _, run := range runs.Runs {
			if run.Status != "completed" {
				return workflowRun{}, nil
			}
			switch run.Conclusion {
			case "success", "failure", "timed_out", "action_required", "startup_failure":
				if run.ID <= 0 || run.Number <= 0 || run.Attempt <= 0 {
					return workflowRun{}, fmt.Errorf("incomplete metadata for workflow run %d", run.ID)
				}
				return run, nil
			}
		}
		if len(runs.Runs) < pageSize {
			break
		}
	}
	return workflowRun{}, nil
}

func findAlerts(client *ghbot.Client, base string, selected workflow, current workflowRun) ([]alertIssue, error) {
	rawIssues, err := client.GetAll(base + "/issues?state=open&labels=" + url.QueryEscape(label))
	if err != nil {
		return nil, fmt.Errorf("find existing alert: %w", err)
	}
	var alerts []alertIssue
	for _, raw := range rawIssues {
		var issue alertIssue
		if err := json.Unmarshal(raw, &issue); err != nil {
			return nil, fmt.Errorf("decode alert issue: %w", err)
		}
		if issue.Number <= 0 || (len(issue.PullRequest) != 0 && string(issue.PullRequest) != "null") {
			continue
		}
		header, _, _ := strings.Cut(issue.Body, "\n")
		fields, found := strings.CutPrefix(strings.TrimSuffix(header, "\r"), markerPrefix)
		fields, closed := strings.CutSuffix(fields, " -->")
		if !found || !closed {
			continue
		}
		run, err := alertRun(client, base, issue, fields, selected, current)
		if err != nil {
			return nil, err
		}
		if run.WorkflowID == selected.ID {
			issue.run = run
			alerts = append(alerts, issue)
		}
	}
	return alerts, nil
}

func alertRun(client *ghbot.Client, base string, issue alertIssue, marker string, selected workflow, current workflowRun) (workflowRun, error) {
	id, ordering, canonical := strings.Cut(marker, ":")
	if canonical {
		if id != strconv.FormatInt(selected.ID, 10) {
			return workflowRun{}, nil
		}
		number, attempt, _ := strings.Cut(ordering, ":")
		n, _ := strconv.Atoi(number)
		a, _ := strconv.Atoi(attempt)
		if n <= 0 || a <= 0 {
			return workflowRun{}, fmt.Errorf("invalid tracking marker in issue #%d", issue.Number)
		}
		return workflowRun{WorkflowID: selected.ID, Number: n, Attempt: a}, nil
	}

	// Older alerts identified the workflow by filename or ID. The run URL's
	// ID lets us verify the workflow even after its file is renamed.
	legacyID, numericErr := strconv.ParseInt(marker, 10, 64)
	if numericErr == nil && legacyID != selected.ID {
		return workflowRun{}, nil
	}
	sameRef := legacyID == selected.ID || marker == path.Base(selected.Path)
	match := legacyRunLink.FindStringSubmatch(issue.Body)
	if match == nil {
		if sameRef {
			return workflowRun{}, fmt.Errorf("cannot identify the failed run in legacy alert #%d", issue.Number)
		}
		return workflowRun{}, nil
	}
	attempt, err := strconv.Atoi(match[2])
	if err != nil || attempt <= 0 {
		return workflowRun{}, fmt.Errorf("invalid attempt in legacy alert #%d", issue.Number)
	}
	if match[1] == strconv.FormatInt(current.ID, 10) {
		return workflowRun{WorkflowID: selected.ID, Number: current.Number, Attempt: attempt}, nil
	}
	body, err := client.Do("GET", base+"/actions/runs/"+match[1], nil)
	if ghbot.IsNotFound(err) && !sameRef {
		return workflowRun{}, nil
	}
	if err != nil {
		return workflowRun{}, fmt.Errorf("identify the failed run in legacy alert #%d: %w", issue.Number, err)
	}
	var run workflowRun
	if err := json.Unmarshal(body, &run); err != nil || run.WorkflowID <= 0 || run.Number <= 0 {
		return workflowRun{}, fmt.Errorf("invalid run metadata for legacy alert #%d", issue.Number)
	}
	// Keep the attempt from the alert even if GitHub is serving a newer one.
	run.Attempt = attempt
	return run, nil
}

func closeAlerts(client *ghbot.Client, base string, alerts []alertIssue, reason string) error {
	for _, alert := range alerts {
		if _, err := client.Do("PATCH", fmt.Sprintf("%s/issues/%d", base, alert.Number),
			map[string]string{"state": "closed", "state_reason": reason}); err != nil {
			return err
		}
	}
	return nil
}

func validateConfig(repo, workflow string) error {
	if !repoName.MatchString(repo) || !workflowName.MatchString(workflow) {
		return fmt.Errorf("set REPO to owner/repository and CI_WORKFLOW to a workflow filename, e.g. ci.yml, or its numeric ID")
	}
	return nil
}

func main() {
	cfg := ghbot.LoadConfig("default-branch-ci-watchdog", "8133")
	repo := os.Getenv("REPO")
	workflow := os.Getenv("CI_WORKFLOW")
	cfg.ValidateBotConfig = func() error { return validateConfig(repo, workflow) }
	if ghbot.HandleCLIArgs(name, cfg, "cron") {
		return
	}
	if err := cfg.ValidateBotConfig(); err != nil {
		log.Fatal(err)
	}
	client := ghbot.NewClient(cfg.Token)
	ghbot.ServeCron(cfg, name, ghbot.SweepInterval(1), func() {
		if err := sweep(client, repo, workflow); err != nil {
			if os.Getenv("GITHUB_ACTIONS") == "true" {
				log.Fatal(err)
			}
			log.Print(err)
		}
	})
}
