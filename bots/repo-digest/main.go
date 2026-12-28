// repo-digest — opens a weekly digest issue summarizing repo activity:
// merged PRs (authoritative pull-request data), new/closed issues, top
// contributors. Idempotent: one digest per ISO week, even across restarts.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 720 {
			return n
		}
	}
	return fallback
}

type issue struct {
	Number    int        `json:"number"`
	State     string     `json:"state"`
	CreatedAt time.Time  `json:"created_at"`
	ClosedAt  *time.Time `json:"closed_at"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest *struct{} `json:"pull_request"`
}

func hasLabel(i issue, name string) bool {
	for _, l := range i.Labels {
		if l.Name == name {
			return true
		}
	}
	return false
}

// isoWeekPeriod is the stable period identifier: e.g. "2026-W48".
func isoWeekPeriod(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

func lastDigestPeriod() string {
	data, err := os.ReadFile("digest-state.json")
	if err != nil {
		return ""
	}
	var s struct {
		Period string `json:"period"`
	}
	json.Unmarshal(data, &s)
	return s.Period
}

func saveDigestPeriod(period string) {
	data, _ := json.Marshal(map[string]string{"period": period})
	if err := ghbot.SaveState("digest-state.json", data); err != nil {
		ghbot.ReportFailure("save digest period: %v", err)
	}
}

func runDigest(client *ghbot.Client, repo string) bool {
	now := time.Now().UTC()
	period := isoWeekPeriod(now)
	key := repo + "#" + period
	if lastDigestPeriod() == key {
		return true
	}
	weekStart := now.Add(-7 * 24 * time.Hour)
	// Search indexing can lag behind issue creation. Read labeled issues directly,
	// including closed digests. A failed lookup cannot authorize another POST.
	digests, err := client.GetAll(fmt.Sprintf("/repos/%s/issues?state=all&labels=digest&since=%s", repo, weekStart.Format(time.RFC3339)))
	if err != nil {
		log.Printf("existing digests: %v", err)
		return false
	}
	for _, raw := range digests {
		var it struct {
			Title string `json:"title"`
			PR    any    `json:"pull_request"`
		}
		if json.Unmarshal(raw, &it) != nil || it.Title == "" {
			return false
		}
		if it.PR == nil && strings.Contains(it.Title, "Weekly digest") && strings.HasSuffix(it.Title, "("+period+")") {
			saveDigestPeriod(key)
			return true
		}
	}

	// --- merged PRs: authoritative pulls endpoint, not issue-list metadata.
	// merged_at on the issue object is unreliable, so count by pulls whose
	// merged_at falls inside the window; closed-unmerged PRs are excluded.
	rawPulls, err := client.GetUntil(fmt.Sprintf("/repos/%s/pulls?state=closed&sort=updated&direction=desc", repo), func(raw json.RawMessage) bool {
		var pr struct {
			UpdatedAt time.Time `json:"updated_at"`
		}
		return json.Unmarshal(raw, &pr) == nil && !pr.UpdatedAt.IsZero() && pr.UpdatedAt.Before(weekStart)
	})
	if err != nil {
		log.Printf("pulls fetch: %v", err)
		return false
	}
	type mergedPR struct {
		Number int
		Title  string
		Login  string
	}
	var merged []mergedPR
	contributors := map[string]int{}
	for _, raw := range rawPulls {
		var pr struct {
			Number   int        `json:"number"`
			Title    string     `json:"title"`
			MergedAt *time.Time `json:"merged_at"`
			User     struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if json.Unmarshal(raw, &pr) != nil {
			continue
		}
		if pr.MergedAt != nil && pr.MergedAt.After(weekStart) {
			merged = append(merged, mergedPR{pr.Number, pr.Title, pr.User.Login})
			contributors[pr.User.Login]++
		}
	}

	// --- issues: exclude PRs and exclude the bot's own digest issues
	rawIssues, err := client.GetAll(fmt.Sprintf(
		"/repos/%s/issues?state=all&since=%s&sort=updated",
		repo, weekStart.UTC().Format(time.RFC3339)))
	if err != nil {
		log.Printf("issues fetch: %v", err)
		return false
	}
	newIssues, closedIssues := 0, 0
	for _, raw := range rawIssues {
		var it issue
		if json.Unmarshal(raw, &it) != nil {
			continue
		}
		if it.PullRequest != nil || hasLabel(it, "digest") {
			continue
		}
		if it.CreatedAt.After(weekStart) {
			newIssues++
		}
		if it.ClosedAt != nil && it.ClosedAt.After(weekStart) {
			closedIssues++
		}
	}

	type kv struct {
		login string
		count int
	}
	var ranked []kv
	for login, count := range contributors {
		ranked = append(ranked, kv{login, count})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].count == ranked[j].count {
			return ranked[i].login < ranked[j].login
		}
		return ranked[i].count > ranked[j].count
	})

	week := now.Format("Jan 2, 2006")
	var b strings.Builder
	b.WriteString(fmt.Sprintf("## Weekly digest — week of %s (%s)\n\n", week, period))
	b.WriteString(fmt.Sprintf("**%d** PRs merged · **%d** issues opened · **%d** issues closed\n\n",
		len(merged), newIssues, closedIssues))

	if len(merged) > 0 {
		b.WriteString("### Merged PRs\n")
		for _, pr := range merged {
			b.WriteString(fmt.Sprintf("- #%d %s (@%s)\n", pr.Number, pr.Title, pr.Login))
		}
		b.WriteString("\n")
	}
	if len(ranked) > 0 {
		b.WriteString("### Top contributors\n")
		for i, c := range ranked {
			if i >= 5 {
				break
			}
			b.WriteString(fmt.Sprintf("- @%s — %d merged\n", c.login, c.count))
		}
		b.WriteString("\n")
	}
	b.WriteString("_Generated by repo-digest_")

	if err := client.PrepareLabel(repo, "digest", "ededed", "Weekly activity summary"); err != nil {
		log.Printf("digest label: %v", err)
		return false
	}
	_, err = client.DoOnce("POST", fmt.Sprintf("/repos/%s/issues", repo),
		map[string]any{"title": fmt.Sprintf("📊 Weekly digest — %s (%s)", week, period), "body": b.String(),
			"labels": []string{"digest"}})
	if err != nil {
		log.Printf("create digest: %v", err)
		return false
	}
	saveDigestPeriod(key)
	if os.Getenv("DRY_RUN") != "true" {
		log.Printf("posted digest for %s", period)
	}
	return true
}

func main() {
	cfg := ghbot.LoadConfig("repo-digest", "8111")
	if ghbot.HandleCLIArgs("repo-digest", cfg, "cron") {
		return
	}
	client := ghbot.NewClient(cfg.Token)

	repo := os.Getenv("REPO")
	if repo == "" {
		log.Fatal("REPO (owner/name) env var is required")
	}
	intervalHours := envInt("DIGEST_INTERVAL_HOURS", 24)

	if os.Getenv("GITHUB_ACTIONS") == "true" {
		ghbot.RunOnce("repo-digest", func() {
			if !runDigest(client, repo) {
				log.Fatal("digest failed")
			}
		})
		return
	}

	go func() {
		for {
			// run often (default daily) but only post once per ISO week —
			// restarts and missed windows self-heal
			runDigest(client, repo)
			time.Sleep(time.Duration(intervalHours) * time.Hour)
		}
	}()

	ghbot.ServeHealth(cfg, "repo-digest")
}
