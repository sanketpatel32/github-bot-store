// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
)

// TrackIssue keeps a single labeled report up to date. Its first line is a
// machine marker, not searchable prose. A failed lookup must never authorize
// creating another issue. Older duplicate threads are left for human review.
func (c *Client) TrackIssue(repo, label, title, body string, resolved bool) error {
	marker, _, _ := strings.Cut(body, "\n")
	if !strings.HasPrefix(marker, "<!-- ") || !strings.HasSuffix(marker, " -->") {
		return fmt.Errorf("missing issue marker")
	}
	path := "/repos/" + repo + "/issues"
	items, err := c.GetAll(path + "?state=open&labels=" + url.QueryEscape(label))
	if err != nil {
		return fmt.Errorf("look up %s issues: %w", label, err)
	}
	type trackedIssue struct {
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		Number int
		Title  string
		Body   string
		PR     any `json:"pull_request"`
	}
	var newest trackedIssue
	found := 0
	for _, raw := range items {
		var issue trackedIssue
		if err := json.Unmarshal(raw, &issue); err != nil || issue.Number < 1 {
			return fmt.Errorf("invalid issue in %s results", label)
		}
		line, _, _ := strings.Cut(issue.Body, "\n")
		legacyFlake := strings.HasPrefix(issue.Body, "<!-- flaky-test-tracker -->") &&
			strings.HasPrefix(marker, "<!-- flaky:") && strings.HasSuffix(strings.TrimSpace(issue.Body), "\n"+marker)
		if issue.PR != nil || (strings.TrimSuffix(line, "\r") != marker && !legacyFlake) {
			continue
		}
		if !owned(issue.User.Login) {
			continue
		}
		found++
		if issue.Number > newest.Number {
			newest = issue
		}
	}
	if found > 1 {
		log.Printf("found %d open %s reports. Review duplicates before closing.", found, label)
		if resolved {
			return nil
		}
	}
	if found > 0 {
		issue := newest
		update := map[string]string{"title": title, "body": body}
		if resolved {
			update = map[string]string{"state": "closed"}
		} else if issue.Title == title && issue.Body == body {
			return nil
		}
		_, err := c.Do("PATCH", fmt.Sprintf("%s/%d", path, issue.Number), update)
		return err
	}
	if resolved {
		return nil
	}
	// A repository can start with none of the bot's labels. Don't create a
	// report we couldn't find on the next sweep.
	if err := c.PrepareLabel(repo, label, "ededed", ""); err != nil {
		return fmt.Errorf("prepare %s label: %w", label, err)
	}
	// A timed-out create might already have succeeded. Reconcile on the
	// next scheduled run instead of retrying the POST.
	_, err = c.DoOnce("POST", path, map[string]any{
		"title": title, "body": body, "labels": []string{label},
	})
	return err
}

// PrepareLabel avoids a write when the label exists and accepts a concurrent
// create. Other failures stop the caller before it adds or removes any label.
func (c *Client) PrepareLabel(repo, name, color, description string) error {
	path := "/repos/" + repo + "/labels"
	_, err := c.Do("GET", path+"/"+url.PathEscape(name), nil)
	if !IsNotFound(err) {
		return err
	}
	_, err = c.DoOnce("POST", path, map[string]string{"name": name, "color": color, "description": description})
	if labelExists(err) {
		return nil
	}
	return err
}

// ReplaceTier adds the desired tier before removing outdated ones. It never
// edits unrelated labels even if a human chose the same prefix.
func (c *Client) ReplaceTier(repo string, number int, current []string, colors map[string]string, want, description string) (bool, error) {
	found := false
	var obsolete []string
	for _, l := range current {
		if l == want {
			found = true
		} else if _, ok := colors[l]; ok {
			obsolete = append(obsolete, l)
		}
	}
	if !found {
		if err := c.PrepareLabel(repo, want, colors[want], description); err != nil {
			return false, err
		}
		if err := c.AddLabels(repo, number, []string{want}); err != nil {
			return false, err
		}
	}
	for _, l := range obsolete {
		if _, err := c.Do("DELETE", fmt.Sprintf("/repos/%s/issues/%d/labels/%s", repo, number, url.PathEscape(l)), nil); err != nil && !IsNotFound(err) {
			return false, err
		}
	}
	return !found, nil
}

// In Actions only maintain messages posted by the workflow token. An outside
// contributor can copy a marker. Self-hosted installations may name their
// bot account explicitly, including when using a GitHub App.
func owned(login string) bool {
	expected := os.Getenv("BOT_LOGIN")
	if expected == "" && os.Getenv("GITHUB_ACTIONS") == "true" {
		expected = "github-actions[bot]"
	}
	return expected == "" || strings.EqualFold(expected, login)
}

// ManageComment reconciles one bot's exact first-line marker. A failed read
// or edit never falls through to a second comment. Passing feedback updates
// an existing warning without starting a new thread.
func (c *Client) ManageComment(repo string, number int, marker, body string, create bool) {
	WithResourceLock(fmt.Sprintf("%s#%d:%s", repo, number, marker), func() {
		comments, err := c.GetAll(fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number))
		if err != nil {
			log.Printf("list comments: %v", err)
			return
		}
		for _, raw := range comments {
			var comment struct {
				ID   int64
				Body string
				User struct {
					Login string `json:"login"`
				} `json:"user"`
			}
			if json.Unmarshal(raw, &comment) != nil || comment.ID < 1 {
				ReportFailure("invalid issue comment")
				return
			}
			first, _, _ := strings.Cut(comment.Body, "\n")
			if strings.TrimSuffix(first, "\r") != marker || !owned(comment.User.Login) {
				continue
			}
			if comment.Body != body {
				if _, err := c.Do("PATCH", fmt.Sprintf("/repos/%s/issues/comments/%d", repo, comment.ID), map[string]string{"body": body}); err != nil {
					log.Printf("edit comment: %v", err)
				}
			}
			return
		}
		if create {
			if err := c.Comment(repo, number, body); err != nil {
				log.Printf("post comment: %v", err)
			}
		}
	})
}
