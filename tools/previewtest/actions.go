// Copyright (c) 2026 Sanket Patel. MIT license.

package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// A PR event is untrusted metadata. Fork, Dependabot and same-repo payloads
// must take the same path without executing the PR or requiring its checkout.
func (s sandbox) contributions() error {
	payload, reads, err := fixture("large-pr")
	if err != nil {
		return err
	}
	status := "POST " + base + "/statuses/abc123def456"
	labels := "POST " + base + "/issues/7/labels"
	comment := "POST " + base + "/issues/7/comments"
	files := "GET " + base + "/pulls/7/files"
	reads["GET "+base+"/issues/7/comments"] = "[]"
	reads["GET "+base+"/contents/.github/CODEOWNERS?ref=main"] = fmt.Sprintf(`{"content":"%s"}`, base64.StdEncoding.EncodeToString([]byte("* @maintainer")))
	reads["GET "+base+"/pulls/7/requested_reviewers"] = `{"users":[],"teams":[]}`
	reads["GET "+base+"/pulls/7/reviews"] = "[]"
	reads["GET "+base+"/labels/area/src"] = `{"name":"area/src"}`
	reads["GET /search/issues"] = `{"total_count":1}`
	// Exercise the license check as well as the size calculation.
	reads[files] = strings.Replace(reads[files], `"modified"`, `"added"`, 1)
	for _, contributor := range []struct{ login, repo, kind string }{{"octocat", "octocat/demo", "User"}, {"dependabot[bot]", "example/demo", "Bot"}, {"member", "example/demo", "User"}} {
		var pr map[string]any
		if err := json.Unmarshal([]byte(payload), &pr); err != nil {
			return err
		}
		actor := map[string]string{"login": contributor.login, "type": contributor.kind}
		pr["sender"] = actor
		detail := pr["pull_request"].(map[string]any)
		detail["user"] = actor
		detail["author_association"] = "FIRST_TIME_CONTRIBUTOR"
		if contributor.login == "member" {
			detail["author_association"] = "MEMBER"
		}
		detail["head"].(map[string]any)["repo"] = map[string]any{"full_name": contributor.repo, "fork": contributor.repo != "example/demo"}
		data, _ := json.Marshal(pr)
		pr["action"] = "closed"
		detail["merged"] = true
		merged, _ := json.Marshal(pr)
		var welcome, milestone []string
		if contributor.login == "octocat" {
			welcome = []string{comment + " | Welcome, @octocat"}
		}
		if contributor.kind != "Bot" {
			milestone = []string{comment + " | First merged PR"}
		}
		for _, tc := range []struct {
			bot   string
			event []byte
			want  []string
		}{
			{"pr-size-labeler", data, []string{labels + ` | "size/XL"`, comment + " | 1200 lines"}},
			{"pr-template-checker", data, []string{comment + " | PR description is empty"}},
			{"conventional-pr-check", data, []string{status + ` | "state":"failure"`, comment + " | conventional commits"}},
			{"reviewer-assigner", data, []string{"POST " + base + `/pulls/7/requested_reviewers | "maintainer"`}},
			{"pr-path-labeler", data, []string{labels + ` | "area/src"`}},
			{"breaking-change-guard", data, []string{status + ` | "context":"breaking-change"`}},
			{"changelog-checker", data, []string{status + ` | "context":"changelog"`}},
			{"license-header-checker", data, []string{status + ` | "state":"failure"`, comment + " | src/module0.go"}},
			{"first-touch-welcomer", data, welcome},
			{"contributor-milestones", merged, milestone},
		} {
			if err := s.replay(tc.bot, "pull_request_target", string(tc.event), api{reads: reads, want: tc.want}); err != nil {
				return fmt.Errorf("%s: %w", contributor.login, err)
			}
		}
		fmt.Printf("ok  trusted PR metadata · %s · 10 jobs checked\n", contributor.login)
	}
	if err := s.replay("pr-size-labeler", "pull_request_target", payload, api{reads: reads, deny: files}); err != nil {
		return err
	}
	if err := s.replay("conventional-pr-check", "pull_request_target", payload, api{deny: status, want: []string{status}}); err != nil {
		return err
	}
	if err := s.replay("conventional-pr-check", "pull_request_target", payload, api{deny: comment, want: []string{status, comment}}); err != nil {
		return err
	}
	if err := s.replay("pr-size-labeler", "pull_request_target", payload, api{reads: reads, deny: labels, want: []string{labels}}); err != nil {
		return err
	}
	if err := s.replay("conventional-pr-check", "pull_request_target", payload, api{}, "DRY_RUN=true"); err != nil {
		return err
	}
	fmt.Println("ok  denied label, comment or status fails the job · dry run sends no writes")
	return nil
}

func (s sandbox) completions() error {
	const sha = "abc123def456"
	const repo = `{"full_name":"example/demo"}`
	const pr = `{"state":"open","number":7,"mergeable":true,"labels":[{"name":"automerge"}],"head":{"sha":"abc123def456","ref":"fix/one","repo":{"full_name":"fork/demo"}}}`
	const run = `{"id":82,"workflow_id":23,"name":"ci","run_number":9,"run_attempt":1,"event":"pull_request","status":"completed","conclusion":"failure","head_sha":"abc123def456","head_repository":{"full_name":"fork/demo"},"head_branch":"fix/one","pull_requests":[]}`
	pass := strings.Replace(strings.Replace(run, `"run_attempt":1`, `"run_attempt":2`, 1), `"failure"`, `"success"`, 1)
	reads := map[string]string{
		"GET " + base + "/actions/runs/82":                                            run,
		"GET " + base + "/pulls?state=open&head=fork%3Afix%2Fone&per_page=100&page=1": `[{"number":7}]`,
		"GET " + base + "/pulls/7":                                                    pr,
		"GET " + base + "/issues/7/comments":                                          "[]",
		"GET " + base + "/issues?state=open&labels=flaky-test&per_page=100&page=1":    "[]",
		"GET " + base + "/labels/flaky-test":                                          `{"name":"flaky-test"}`,
		"GET " + base + "/commits/" + sha + "/check-runs":                             `{"total_count":1,"check_runs":[{"status":"completed","conclusion":"success"}]}`,
		"GET " + base + "/commits/" + sha + "/status":                                 `{"total_count":0,"state":"pending"}`,
	}
	replay := func(bot, run string, want ...string) error {
		event := `{"repository":` + repo + `,"action":"completed","workflow_run":` + run + "}"
		return s.replay(bot, "workflow_run", event, api{reads: reads, want: want})
	}
	const commenter = "ci-failure-commenter"
	const tracker = "flaky-test-tracker"
	const merger = "auto-merger"
	if err := replay(commenter, run, "POST "+base+"/issues/7/comments | Run #9, attempt 1"); err != nil {
		return err
	}
	if err := replay(tracker, run); err != nil {
		return err
	}
	if err := replay(merger, run); err != nil {
		return err
	}
	fmt.Println("ok  failed fork CI · found PR from current head · posted one comment · no merge")
	reads["GET "+base+"/actions/runs/82"] = pass
	reads["GET "+base+"/actions/runs?event=pull_request&head_sha="+sha+"&per_page=100"] = `{"workflow_runs":[` + pass + "]}"
	reads["GET "+base+"/issues/7/comments"] = `[{"id":99,"user":{"login":"github-actions[bot]"},"body":"<!-- ci-failure-commenter:workflow:23 -->\nfailed"}]`
	if err := replay(commenter, pass, "PATCH "+base+"/issues/comments/99 | passed"); err != nil {
		return err
	}
	if err := replay(tracker, pass, "POST "+base+"/issues | Flaky check: ci"); err != nil {
		return err
	}
	if err := replay(tracker, pass); err != nil {
		return err
	}
	if err := replay(merger, pass, "PUT "+base+`/pulls/7/merge | "sha":"abc123def456"`); err != nil {
		return err
	}
	fmt.Println("ok  same-SHA rerun · edited comment · tracked flake once · merge pinned to verified head")
	if err := replay(commenter, run); err != nil {
		return err
	}
	reads["GET "+base+"/pulls/7"] = strings.Replace(pr, sha, "updated", 1)
	if err := replay(commenter, pass); err != nil {
		return err
	}
	if err := replay(merger, pass); err != nil {
		return err
	}
	fmt.Println("ok  delayed failure and moved PR head · no writes")

	// The Actions adapter must not consume or overwrite third-party check feedback.
	reads["GET "+base+"/pulls/7"] = pr
	const external = `{"repository":` + repo + `,"action":"completed","check_run":{"name":"external tests","conclusion":"failure","head_sha":"abc123def456","pull_requests":[{"number":7}]}}`
	reads["GET "+base+"/commits/"+sha+"/check-runs"] = `{"total_count":1,"check_runs":[{"name":"external tests","status":"completed","conclusion":"failure"}]}`
	if err := s.replay(commenter, "check_run", external, api{reads: reads, want: []string{"POST " + base + "/issues/7/comments | external tests"}}); err != nil {
		return err
	}
	reads["GET "+base+"/issues/7/comments"] = `[{"id":313,"user":{"login":"github-actions[bot]"},"body":"<!-- ci-failure-commenter -->\nfailed"}]`
	reads["GET "+base+"/commits/"+sha+"/check-runs"] = `{"total_count":1,"check_runs":[{"status":"completed","conclusion":"success"}]}`
	suite := strings.Replace(external, `"check_run"`, `"check_suite"`, 1)
	if err := s.replay(commenter, "check_suite", strings.Replace(suite, "failure", "success", 1), api{reads: reads, want: []string{"PATCH " + base + "/issues/comments/313 | CI is green"}}); err != nil {
		return err
	}
	fmt.Println("ok  third-party check failure and recovery · separate from Actions feedback")
	return nil
}
