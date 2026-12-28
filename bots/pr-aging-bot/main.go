// pr-aging-bot — cron bot that labels open PRs by how long they've been
// waiting: aging/fresh, aging/week, aging/stale, aging/ancient. Makes the
// review backlog visible at a glance.
package main

import (
	"encoding/json"
	"log"
	"os"
	"time"

	"github.com/sanketpatel32/repo-triage/shared/ghbot"
)

var ageLabels = map[string]string{
	"aging/fresh": "3fb950", "aging/week": "d29922", "aging/stale": "db6d28", "aging/ancient": "f85149",
}

func labelForAge(age time.Duration) string {
	days := int(age.Hours() / 24)
	switch {
	case days >= 30:
		return "aging/ancient"
	case days >= 14:
		return "aging/stale"
	case days >= 7:
		return "aging/week"
	default:
		return "aging/fresh"
	}
}

func sweep(client *ghbot.Client, repo string) {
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
			Number    int       `json:"number"`
			CreatedAt time.Time `json:"created_at"`
			Draft     bool      `json:"draft"`
			Labels    []struct {
				Name string `json:"name"`
			} `json:"labels"`
		}
		if json.Unmarshal(raw, &pr) != nil || pr.Number <= 0 || pr.CreatedAt.IsZero() {
			continue
		}
		if pr.Draft && os.Getenv("SKIP_DRAFTS") != "false" {
			continue
		}
		want := labelForAge(now.Sub(pr.CreatedAt))
		var labels []string
		for _, l := range pr.Labels {
			if _, managed := ageLabels[l.Name]; managed {
				labels = append(labels, l.Name)
			}
		}
		if len(labels) == 1 && labels[0] == want {
			continue
		}
		if !take() {
			return
		}
		added, err := client.ReplaceTier(repo, pr.Number, labels, ageLabels, want, "PR age")
		if err != nil {
			log.Printf("age label PR #%d: %v", pr.Number, err)
			continue
		}
		trial.Record(pr.Number, "Age label · "+want)
		if added {
			log.Printf("PR #%d -> %s", pr.Number, want)
		}
	}
}

func main() {
	cfg := ghbot.LoadConfig("pr-aging-bot", "8116")
	if ghbot.HandleCLIArgs("pr-aging-bot", cfg, "cron") {
		return
	}
	client := ghbot.NewClient(cfg.Token)
	repo := os.Getenv("REPO")
	if repo == "" {
		log.Fatal("REPO is not set (owner/repo)")
	}
	ghbot.ServeCron(cfg, "pr-aging-bot", ghbot.SweepInterval(24), func() { sweep(client, repo) })
}
