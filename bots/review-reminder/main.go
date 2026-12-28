// review-reminder — cron bot that nudges requested reviewers who haven't
// responded within a configurable window. One reminder per review request,
// tracked via a managed comment marker.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/sanketpatel32/repo-triage/shared/ghbot"
)

const marker = "<!-- review-reminder -->"

func sweep(client *ghbot.Client, repo string, wait time.Duration) {
	items, trial, err := client.SweepItems(repo, "pulls")
	if err != nil {
		ghbot.ReportFailure("list pulls: %v", err)
		return
	}
	defer trial.Finish()
	now := time.Now()
	take := ghbot.ItemBudget()
	for _, raw := range items {
		var pr struct {
			Number int `json:"number"`
			Users  []struct {
				Login string `json:"login"`
			} `json:"requested_reviewers"`
			Draft bool `json:"draft"`
		}
		if json.Unmarshal(raw, &pr) != nil || pr.Draft {
			continue
		}

		if pr.Users == nil {
			data, err := client.Do("GET", fmt.Sprintf("/repos/%s/pulls/%d/requested_reviewers", repo, pr.Number), nil)
			var rr struct {
				Users []struct {
					Login string `json:"login"`
				} `json:"users"`
			}
			if err != nil || json.Unmarshal(data, &rr) != nil {
				continue
			}
			pr.Users = rr.Users
		}
		if len(pr.Users) == 0 {
			continue
		}

		// how long has each reviewer actually been waiting? updated_at is
		// wrong — new commits and edits reset it while the review request
		// keeps aging. The timeline's review_requested events carry the real
		// request timestamps (#134).
		timeline, err := client.GetAll(fmt.Sprintf("/repos/%s/issues/%d/timeline", repo, pr.Number))
		if err != nil {
			continue
		}
		requestedAt := map[string]time.Time{}
		for _, traw := range timeline {
			var t struct {
				Event     string    `json:"event"`
				CreatedAt time.Time `json:"created_at"`
				Reviewer  struct {
					Login string `json:"login"`
				} `json:"requested_reviewer"`
			}
			if json.Unmarshal(traw, &t) != nil {
				continue
			}
			// latest request wins — re-requests restart the clock
			if t.Event == "review_requested" && t.Reviewer.Login != "" && t.CreatedAt.After(requestedAt[t.Reviewer.Login]) {
				requestedAt[t.Reviewer.Login] = t.CreatedAt
			}
		}
		var overdue []string
		for _, u := range pr.Users {
			at, ok := requestedAt[u.Login]
			if ok && now.Sub(at) >= wait {
				overdue = append(overdue, u.Login)
			}
		}
		if len(overdue) == 0 {
			continue
		}

		// already reminded? look for our managed comment mentioning them
		comments, err := client.GetAll(fmt.Sprintf("/repos/%s/issues/%d/comments", repo, pr.Number))
		if err != nil {
			continue
		}
		var pending []string
		for _, login := range overdue {
			reminded := false
			for _, craw := range comments {
				var c struct {
					Body      string    `json:"body"`
					CreatedAt time.Time `json:"created_at"`
				}
				if json.Unmarshal(craw, &c) != nil {
					continue
				}
				if strings.HasPrefix(c.Body, marker+"\n") && mentionsUser(c.Body, login) && (c.CreatedAt.IsZero() || !c.CreatedAt.Before(requestedAt[login])) {
					reminded = true
					break
				}
			}
			if !reminded {
				pending = append(pending, login)
			}
		}
		if len(pending) == 0 {
			continue
		}
		if !take() {
			return
		}
		mentions := make([]string, len(pending))
		for i, p := range pending {
			mentions[i] = "@" + p
		}
		if err := client.Comment(repo, pr.Number, fmt.Sprintf(
			"%s\n%s — could you review this PR when you have a chance?",
			marker, strings.Join(mentions, " "))); err != nil {
			log.Printf("PR #%d: post review reminder: %v", pr.Number, err)
			continue
		}
		trial.Record(pr.Number, fmt.Sprintf("Review reminder · %d pending", len(pending)))
		log.Printf("PR #%d: reminded %v", pr.Number, pending)
	}
}

// mentionsUser reports whether body contains @login as a complete mention —
// substring matching makes a reminder for @bob suppress the one owed to
// @bobsmith (#134).
func mentionsUser(body, login string) bool {
	needle := "@" + login
	for idx := 0; ; {
		i := strings.Index(body[idx:], needle)
		if i == -1 {
			return false
		}
		pos := idx + i + len(needle)
		if pos >= len(body) {
			return true
		}
		c := body[pos]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
			return true
		}
		idx = pos
	}
}

func main() {
	cfg := ghbot.LoadConfig("review-reminder", "8117")
	if ghbot.HandleCLIArgs("review-reminder", cfg, "cron") {
		return
	}
	client := ghbot.NewClient(cfg.Token)
	repo := os.Getenv("REPO")
	if repo == "" {
		log.Fatal("REPO is not set (owner/repo)")
	}
	wait, err := time.ParseDuration(os.Getenv("REMIND_AFTER_HOURS") + "h")
	if err != nil || wait <= 0 {
		wait = 24 * time.Hour
	}
	ghbot.ServeCron(cfg, "review-reminder", ghbot.SweepInterval(24), func() { sweep(client, repo, wait) })
}
