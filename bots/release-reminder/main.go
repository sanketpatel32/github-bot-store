// release-reminder — cron bot that opens (or updates) a tracking issue when
// unreleased commits pile up on the default branch. Nudges maintainers to
// cut a release before the diff gets scary.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

const marker = "<!-- release-reminder -->"

type reminder struct {
	Number int
	Title  string
	Body   string
	PR     *struct{} `json:"pull_request"`
}

// GitHub issue search can lag a write and does not reliably index HTML comments.
// Labels can be removed or silently dropped. Check open issues oldest first.
func findReminder(client *ghbot.Client, repo string) (*reminder, error) {
	items, err := client.GetAll("/repos/" + repo + "/issues?state=open&sort=created&direction=asc")
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		var issue reminder
		if err := json.Unmarshal(item, &issue); err != nil {
			return nil, err
		}
		header, _, _ := strings.Cut(issue.Body, "\n")
		if issue.Number > 0 && issue.PR == nil && strings.TrimSuffix(header, "\r") == marker {
			return &issue, nil
		}
	}
	return nil, nil
}

func sweep(client *ghbot.Client, repo string, threshold int) {
	// accurate unreleased counting: compare the release TAG against the
	// default branch. Counting commits by published_at misses work that
	// landed before publish time but never made it into the release, and
	// offers no help at all before the first release (#143).
	var count int
	var since time.Time
	body, err := client.Do("GET", fmt.Sprintf("/repos/%s/releases/latest", repo), nil)
	firstRelease := ghbot.IsNotFound(err)
	if firstRelease {
		// no releases at all — every commit is unreleased; remind the
		// maintainer their FIRST release is due too (#143)
		commits, err := client.GetAll(fmt.Sprintf("/repos/%s/commits", repo))
		if err != nil {
			log.Printf("commits: %v", err)
			return
		}
		count = len(commits)
		// age measured from the repo's first commit
		if len(commits) > 0 {
			var first struct {
				Commit struct {
					Committer struct {
						Date time.Time `json:"date"`
					} `json:"committer"`
				} `json:"commit"`
			}
			if json.Unmarshal(commits[len(commits)-1], &first) == nil {
				since = first.Commit.Committer.Date
			}
		}
	} else if err != nil {
		log.Printf("latest release: %v", err)
		return
	} else {
		var rel struct {
			TagName     string    `json:"tag_name"`
			PublishedAt time.Time `json:"published_at"`
		}
		if json.Unmarshal(body, &rel) != nil || rel.TagName == "" || rel.PublishedAt.IsZero() {
			log.Print("invalid latest release")
			return
		}
		var r struct {
			DefaultBranch string `json:"default_branch"`
		}
		repoBody, err := client.Do("GET", "/repos/"+repo, nil)
		if err != nil || json.Unmarshal(repoBody, &r) != nil || r.DefaultBranch == "" {
			log.Print("could not determine default branch")
			return
		}
		var c struct {
			AheadBy *int `json:"ahead_by"`
		}
		cmp, err := client.Do("GET", fmt.Sprintf("/repos/%s/compare/%s...%s", repo, url.PathEscape(rel.TagName), url.PathEscape(r.DefaultBranch)), nil)
		if err != nil || json.Unmarshal(cmp, &c) != nil || c.AheadBy == nil {
			log.Print("could not compare latest release with default branch")
			return
		}
		count = *c.AheadBy
		since = rel.PublishedAt
	}

	unit := func(n int, word string) string {
		if n == 1 {
			return word
		}
		return word + "s"
	}
	title := fmt.Sprintf("Release reminder: %d unreleased %s", count, unit(count, "commit"))
	if !since.IsZero() && !since.After(time.Now()) {
		days := int(time.Since(since).Hours() / 24)
		title += fmt.Sprintf(" (%d %s)", days, unit(days, "day"))
	}
	log.Print(title)
	summary := fmt.Sprintf("**%d %s** since the last release.", count, unit(count, "commit"))
	if firstRelease {
		summary = fmt.Sprintf("**%d %s** on the default branch. No release has been published yet.", count, unit(count, "commit"))
	}
	bodyText := fmt.Sprintf(`%s
%s

The configured release threshold is %d %s (THRESHOLD_COMMITS).

_This issue closes when the unreleased count drops below the threshold._`,
		marker, summary, threshold, unit(threshold, "commit"))

	existing, err := findReminder(client, repo)
	if err != nil {
		log.Printf("find reminder: %v", err)
		return
	}

	if count < threshold {
		// below threshold — close any open reminder
		if existing != nil {
			_, err := client.Do("PATCH", fmt.Sprintf("/repos/%s/issues/%d", repo, existing.Number),
				map[string]string{"state": "closed"})
			if err != nil {
				log.Printf("close reminder: %v", err)
			}
		}
		return
	}

	if existing != nil {
		if existing.Title == title && strings.ReplaceAll(existing.Body, "\r\n", "\n") == bodyText {
			return
		}
		_, err := client.Do("PATCH", fmt.Sprintf("/repos/%s/issues/%d", repo, existing.Number),
			map[string]string{"title": title, "body": bodyText})
		if err != nil {
			log.Printf("update reminder: %v", err)
			return
		}
		log.Printf("updated reminder issue #%d", existing.Number)
	} else {
		_, err := client.DoOnce("POST", fmt.Sprintf("/repos/%s/issues", repo),
			map[string]any{"title": title, "body": bodyText, "labels": []string{"release"}})
		if err != nil {
			log.Printf("create: %v", err)
			return
		}
		log.Printf("opened release reminder issue")
	}
}

func main() {
	cfg := ghbot.LoadConfig("release-reminder", "8124")
	if ghbot.HandleCLIArgs("release-reminder", cfg, "cron") {
		return
	}
	client := ghbot.NewClient(cfg.Token)
	repo := os.Getenv("REPO")
	if repo == "" {
		log.Fatal("REPO is not set (owner/repo)")
	}
	threshold := 20
	if v := os.Getenv("THRESHOLD_COMMITS"); v != "" {
		fmt.Sscanf(v, "%d", &threshold)
	}
	ghbot.ServeCron(cfg, "release-reminder", ghbot.SweepInterval(24), func() { sweep(client, repo, threshold) })
}
