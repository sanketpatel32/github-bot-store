// merge-conflict-detector — when any base branch moves, checks PRs targeting
// that exact branch and maintains ONE warning comment per PR: posted on the
// clean→conflicted transition, edited on repeat checks, marked resolved when
// the conflict clears.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

const marker = "<!-- merge-conflict-detector -->"

type PushEvent struct {
	Ref  string `json:"ref"` // refs/heads/<branch>
	Repo struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func branchFromRef(ref string) string {
	return strings.TrimPrefix(ref, "refs/heads/")
}

func main() {
	cfg := ghbot.LoadConfig("merge-conflict-detector", "8109")
	if ghbot.HandleCLIArgs("merge-conflict-detector", cfg, "webhook") {
		return
	}
	client := ghbot.NewClient(cfg.Token)

	ghbot.Serve(cfg, "merge-conflict-detector", func(event string, payload []byte) {
		if event != "push" {
			return
		}
		var ev PushEvent
		if err := json.Unmarshal(payload, &ev); err != nil {
			return
		}
		branch := branchFromRef(ev.Ref)
		if branch == ev.Ref {
			return // not a branch push (tag, etc.)
		}

		// PRs targeting THIS branch — a develop push shouldn't warn
		// main-targeted PRs, and non-default targets are covered too.
		// Also PRs whose HEAD is this branch: pushing a conflict fix to the
		// feature branch must re-evaluate promptly, not wait for the next
		// base-branch push (#128)
		seen := map[int]bool{}
		owner, _, _ := strings.Cut(ev.Repo.FullName, "/")
		queries := []string{
			fmt.Sprintf("/repos/%s/pulls?state=open&base=%s", ev.Repo.FullName, url.QueryEscape(branch)),
			fmt.Sprintf("/repos/%s/pulls?state=open&head=%s", ev.Repo.FullName, url.QueryEscape(owner+":"+branch)),
		}
		for _, q := range queries {
			rawPRs, err := client.GetAll(q)
			if err != nil {
				log.Printf("list prs: %v", err)
				continue
			}
			for _, raw := range rawPRs {
				var pr struct {
					Number int `json:"number"`
					Base   struct {
						Ref string `json:"ref"`
					} `json:"base"`
				}
				if json.Unmarshal(raw, &pr) != nil || seen[pr.Number] {
					continue
				}
				seen[pr.Number] = true
				checkOne(client, ev.Repo.FullName, pr.Number, pr.Base.Ref)
			}
		}
	})
}

func checkOne(client *ghbot.Client, repo string, number int, branch string) {
	// mergeable is computed async — bounded retries, then give up quietly
	var mergeable *bool
	for attempt := 0; attempt < 3; attempt++ {
		mergeable = fetchMergeable(client, repo, number)
		if mergeable != nil {
			break
		}
		if attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * 2 * time.Second)
		}
	}
	if mergeable == nil {
		log.Printf("PR #%d mergeability unknown after retries — skipping", number)
		return
	}

	body := marker + "\nConflicts resolved. This PR can merge cleanly again."
	if !*mergeable {
		body = marker + "\n" + fmt.Sprintf("This PR conflicts with the base branch %s. Rebase or merge the base branch to resolve the conflict.", strings.ReplaceAll(branch, "@", "@\u200b"))
	}
	client.ManageComment(repo, number, marker, body, !*mergeable)
}

func fetchMergeable(client *ghbot.Client, repo string, number int) *bool {
	body, err := client.Do("GET", fmt.Sprintf("/repos/%s/pulls/%d", repo, number), nil)
	if err != nil {
		return nil
	}
	var pr struct {
		Mergeable *bool `json:"mergeable"`
	}
	if json.Unmarshal(body, &pr) != nil {
		return nil
	}
	return pr.Mergeable
}
