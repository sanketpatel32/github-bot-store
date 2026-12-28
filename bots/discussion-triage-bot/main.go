// discussion-triage-bot — cron bot sweeping repo discussions: flags
// unanswered questions older than a grace period so they don't rot, and
// celebrates answered ones. Uses the GraphQL API (discussions aren't in REST).
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

type discussion struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
	Answered  bool      `json:"isAnswered"`
	Comments  struct {
		TotalCount int `json:"totalCount"`
	} `json:"comments"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
}

// oldest-first ordering: the bot only cares about discussions past the
// grace age, so scanning oldest-first lets it stop the moment it reaches
// fresh ones — correct and cheap at any discussion count (#138)
const query = `query($owner:String!, $repo:String!, $cursor:String) {
  repository(owner:$owner, name:$repo) {
    discussions(first:100, after:$cursor, orderBy:{field:CREATED_AT, direction:ASC}) {
      nodes {
        number
        title
        createdAt
        isAnswered
        comments { totalCount }
        author { login }
      }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

func sweep(client *ghbot.Client, repo string, graceDays int) {
	parts := strings.SplitN(repo, "/", 2)
	if len(parts) != 2 {
		log.Printf("REPO must be owner/repo, got %q", repo)
		return
	}
	now := time.Now()
	stale := 0
	var staleList []discussion
	cutoff := time.Duration(graceDays) * 24 * time.Hour
	// paginate — without cursors only the first page was ever scanned, and
	// with the old newest-first ordering precisely the stale threads the bot
	// exists to find were the ones cut off (#138)
	var cursor *string
scan:
	for {
		vars := map[string]any{"owner": parts[0], "repo": parts[1]}
		if cursor != nil {
			vars["cursor"] = *cursor
		}
		data, err := client.GraphQL(query, vars)
		if err != nil {
			log.Printf("graphql: %v", err)
			return
		}
		var result struct {
			Repository struct {
				Discussions struct {
					Nodes    []discussion `json:"nodes"`
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
				} `json:"discussions"`
			} `json:"repository"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			log.Printf("parse: %v", err)
			return
		}
		for _, d := range result.Repository.Discussions.Nodes {
			if now.Sub(d.CreatedAt) <= cutoff {
				// oldest-first: once we reach fresh discussions there is
				// nothing stale beyond this point
				break scan
			}
			if !d.Answered && d.Comments.TotalCount == 0 {
				stale++
				staleList = append(staleList, d)
				log.Printf("discussion #%d %q unanswered for %d+ days", d.Number, d.Title, graceDays)
			}
		}
		if !result.Repository.Discussions.PageInfo.HasNextPage {
			break
		}
		c := result.Repository.Discussions.PageInfo.EndCursor
		cursor = &c
	}

	// post/update one tracking issue rather than touching each discussion —
	// maintainers want a triage list, not noise in every thread
	title := fmt.Sprintf("Unanswered discussions: %d need attention", stale)
	marker := "<!-- discussion-triage -->"
	var sb strings.Builder
	sb.WriteString(marker + "\n")
	if stale == 0 {
		sb.WriteString("✅ No stale unanswered discussions.\n")
	} else {
		fmt.Fprintf(&sb, "**%d discussions** have no replies after %d days:\n\n", stale, graceDays)
		for _, d := range staleList {
			fmt.Fprintf(&sb, "- #%d %s (by @%s)\n", d.Number, d.Title, d.Author.Login)
		}
		sb.WriteString("\n_This issue updates itself on each sweep._")
	}

	if err := client.TrackIssue(repo, "discussions", title, sb.String(), stale == 0); err != nil {
		log.Printf("update tracking issue: %v", err)
	}
}

func main() {
	cfg := ghbot.LoadConfig("discussion-triage-bot", "8131")
	if ghbot.HandleCLIArgs("discussion-triage-bot", cfg, "cron") {
		return
	}
	client := ghbot.NewClient(cfg.Token)
	repo := os.Getenv("REPO")
	if repo == "" {
		log.Fatal("REPO is not set (owner/repo)")
	}
	grace := 3
	if v := os.Getenv("GRACE_DAYS"); v != "" {
		fmt.Sscanf(v, "%d", &grace)
	}
	ghbot.ServeCron(cfg, "discussion-triage-bot", ghbot.SweepInterval(24), func() {
		sweep(client, repo, grace)
	})
}
