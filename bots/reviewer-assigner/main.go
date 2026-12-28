// reviewer-assigner — assigns reviewers to PRs based on which paths changed.
// Supports a CODEOWNERS file in the repo (standard syntax, including @org/team
// reviewers) or a local reviewers.json fallback. Skips drafts, the author,
// and anyone already requested or who already reviewed.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

type PREvent struct {
	Action string `json:"action"`
	Number int    `json:"number"`
	PR     struct {
		ChangedFiles int  `json:"changed_files"`
		Draft        bool `json:"draft"`
		User         struct {
			Login string `json:"login"`
		} `json:"user"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	} `json:"pull_request"`
	Repo struct {
		FullName      string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
	} `json:"repository"`
}

// rule is one path pattern mapped to owners (@user or @org/team).
type rule struct {
	pattern string
	owners  []string
}

// parseCODEOWNERS parses standard CODEOWNERS syntax: lines of
// "pattern owner1 owner2", full-line #-comments, and inline comments.
// Patterns keep their globs — matching is real glob evaluation, not the
// static-prefix approximation that disagreed with native review requests (#127).
func parseCODEOWNERS(content string) []rule {
	var rules []rule
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		// inline comments: tokens from a "#" onward are not owners (#127)
		var owners []string
		for _, f := range fields[1:] {
			if strings.HasPrefix(f, "#") {
				break
			}
			owners = append(owners, f)
		}
		if len(owners) == 0 {
			continue
		}
		rules = append(rules, rule{fields[0], owners})
	}
	return rules
}

// globMatch evaluates one CODEOWNERS pattern against a repo-relative path
// using gitignore-style rules: a pattern containing a slash is anchored to
// the repo root, one without slashes matches the basename anywhere; "*"
// stays within a path segment, "**" crosses them, trailing "/" matches the
// whole directory subtree.
func globMatch(pattern, path string) bool {
	// a leading slash anchors the pattern to the repo root — capture that
	// before trimming it (#127 anchoring)
	anchored := strings.HasPrefix(pattern, "/")
	pattern = strings.TrimPrefix(pattern, "/")
	dirOnly := strings.HasSuffix(pattern, "/")
	pattern = strings.TrimSuffix(pattern, "/")

	if strings.Contains(pattern, "/") {
		anchored = true
	}
	var re strings.Builder
	re.WriteString("^")
	if !anchored {
		re.WriteString("(?:.*/)?")
	}
	for len(pattern) > 0 {
		switch {
		case strings.HasPrefix(pattern, "**/"):
			re.WriteString("(?:.*/)?")
			pattern = pattern[3:]
		case strings.HasPrefix(pattern, "**"):
			re.WriteString(".*")
			pattern = pattern[2:]
		case pattern[0] == '*':
			re.WriteString("[^/]*")
			pattern = pattern[1:]
		case pattern[0] == '?':
			re.WriteString("[^/]")
			pattern = pattern[1:]
		default:
			n := strings.IndexAny(pattern, "*?")
			if n < 0 {
				n = len(pattern)
			}
			re.WriteString(regexp.QuoteMeta(pattern[:n]))
			pattern = pattern[n:]
		}
	}
	out := re.String()
	if dirOnly {
		out += "(/|$)"
	} else {
		out += "$"
	}
	matched, err := regexp.MatchString(out, path)
	if err != nil {
		return false
	}
	return matched
}

// loadRules tries the repo's CODEOWNERS first, then local reviewers.json.
func loadRules(client *ghbot.Client, repo, branch string) []rule {
	for _, path := range []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"} {
		body, err := client.Do("GET",
			fmt.Sprintf("/repos/%s/contents/%s?ref=%s", repo, path, url.QueryEscape(branch)), nil)
		if err != nil {
			if ghbot.IsNotFound(err) {
				continue
			}
			log.Printf("CODEOWNERS: %v", err)
			return nil
		}
		var file struct {
			Content string `json:"content"`
		}
		if json.Unmarshal(body, &file) != nil {
			ghbot.ReportFailure("invalid CODEOWNERS response")
			return nil
		}
		if file.Content == "" {
			return nil
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
		if err != nil {
			ghbot.ReportFailure("invalid CODEOWNERS data")
			return nil
		}
		log.Printf("using %s", path)
		return parseCODEOWNERS(string(decoded))
	}

	if data, err := os.ReadFile("reviewers.json"); err == nil {
		var cfg map[string][]string
		if json.Unmarshal(data, &cfg) == nil {
			var rules []rule
			for prefix, owners := range cfg {
				if prefix == "" {
					prefix = "*"
				}
				rules = append(rules, rule{prefix, owners})
			}
			// A JSON object is unordered. Apply specific prefixes after broad ones.
			sort.Slice(rules, func(i, j int) bool {
				a, b := rules[i].pattern, rules[j].pattern
				if len(a) != len(b) {
					return len(a) < len(b)
				}
				return a < b
			})
			log.Printf("using local reviewers.json")
			return rules
		}
	}
	log.Printf("no CODEOWNERS or reviewers.json found — nothing to assign")
	return nil
}

// matchOwners returns deduped owners for the changed files. CODEOWNERS
// semantics: the LAST matching pattern in file order wins per file —
// later, more specific rules override earlier general ones (#127).
func matchOwners(rules []rule, filenames []string) []string {
	set := map[string]bool{}
	for _, f := range filenames {
		var best []string
		for _, r := range rules {
			if globMatch(r.pattern, f) {
				best = r.owners
			}
		}
		for _, o := range best {
			set[o] = true
		}
	}
	out := make([]string, 0, len(set))
	for o := range set {
		out = append(out, o)
	}
	sort.Strings(out)
	return out
}

func main() {
	cfg := ghbot.LoadConfig("reviewer-assigner", "8106")
	if ghbot.HandleCLIArgs("reviewer-assigner", cfg, "webhook") {
		return
	}
	client := ghbot.NewClient(cfg.Token)

	ghbot.Serve(cfg, "reviewer-assigner", handler(client, cfg.Policies))
}

func handler(client *ghbot.Client, policies ghbot.Policies) ghbot.WebhookHandler {
	return func(event string, payload []byte) {
		if event != "pull_request" {
			return
		}
		var ev PREvent
		if err := json.Unmarshal(payload, &ev); err != nil {
			return
		}
		if ev.Action != "opened" && ev.Action != "synchronize" && ev.Action != "ready_for_review" {
			return
		}
		if ev.PR.Draft {
			log.Printf("PR #%d is draft — not assigning reviewers", ev.Number)
			return
		}

		// ownership rules come from the branch the PR TARGETS — a PR into
		// release/2.x must use that branch's CODEOWNERS, which can differ
		// from the default branch's (#127)
		branch := ev.PR.Base.Ref
		if branch == "" {
			branch = ev.Repo.DefaultBranch
		}
		var rules []rule
		if policy := policies.For(ev.Repo.FullName).Review; policy != nil {
			for _, r := range policy.Rules {
				rules = append(rules, rule{r.Pattern, r.Owners})
			}
		} else {
			rules = loadRules(client, ev.Repo.FullName, branch)
		}
		if len(rules) == 0 {
			return
		}

		files, err := client.PullFiles(ev.Repo.FullName, ev.Number, ev.PR.ChangedFiles)
		if err != nil {
			log.Printf("files: %v", err)
			return
		}
		var filenames []string
		for _, f := range files {
			// renamed files count under both names — owners of the old
			// location often care about moves out of their area
			filenames = append(filenames, f.Filename)
			if f.PreviousFilename != "" {
				filenames = append(filenames, f.PreviousFilename)
			}
		}

		owners := matchOwners(rules, filenames)
		if len(owners) == 0 {
			return
		}
		existing, err := existingReviewers(client, ev.Repo.FullName, ev.Number)
		if err != nil {
			log.Printf("reviewer lookup: %v", err)
			return
		}
		existing[strings.ToLower(ev.PR.User.Login)] = true
		org, _, _ := strings.Cut(ev.Repo.FullName, "/")
		var users, teams []string
		for _, o := range owners {
			o = strings.TrimPrefix(o, "@")
			if owner, team, ok := strings.Cut(o, "/"); ok {
				key := "/" + strings.ToLower(team)
				if strings.EqualFold(owner, org) && team != "" && !existing[key] {
					teams = append(teams, team)
					existing[key] = true
				}
			} else if o != "" && !existing[strings.ToLower(o)] {
				users = append(users, o)
				existing[strings.ToLower(o)] = true
			}
		}
		if len(users) == 0 && len(teams) == 0 {
			return
		}
		req := map[string]any{}
		if len(users) > 0 {
			req["reviewers"] = users
		}
		if len(teams) > 0 {
			req["team_reviewers"] = teams
		}
		if _, err := client.DoOnce("POST", fmt.Sprintf("/repos/%s/pulls/%d/requested_reviewers", ev.Repo.FullName, ev.Number), req); err != nil {
			log.Printf("assign: %v", err)
			return
		}
		log.Printf("PR #%d: requested %d users and %d teams", ev.Number, len(users), len(teams))
	}
}

// Every read must succeed before requesting reviews. Missing a page can
// cause a new notification to someone who already finished their review.
func existingReviewers(client *ghbot.Client, repo string, number int) (map[string]bool, error) {
	path := fmt.Sprintf("/repos/%s/pulls/%d", repo, number)
	data, err := client.Do("GET", path+"/requested_reviewers", nil)
	if err != nil {
		return nil, err
	}
	var rr struct {
		Users []struct {
			Login string `json:"login"`
		} `json:"users"`
		Teams []struct {
			Slug string `json:"slug"`
		} `json:"teams"`
	}
	if err := json.Unmarshal(data, &rr); err != nil {
		return nil, err
	}
	if rr.Users == nil || rr.Teams == nil {
		ghbot.ReportFailure("incomplete reviewer list")
		return nil, fmt.Errorf("incomplete reviewer list")
	}
	seen := map[string]bool{}
	for _, u := range rr.Users {
		seen[strings.ToLower(u.Login)] = true
	}
	for _, t := range rr.Teams {
		seen["/"+strings.ToLower(t.Slug)] = true
	}
	reviews, err := client.GetAll(path + "/reviews")
	if err != nil {
		return nil, err
	}
	for _, raw := range reviews {
		var review struct {
			User struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if err := json.Unmarshal(raw, &review); err != nil {
			return nil, err
		}
		seen[strings.ToLower(review.User.Login)] = true
	}
	return seen, nil
}
