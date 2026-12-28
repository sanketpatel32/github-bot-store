// release-reminder maintains a single issue when unreleased commits pile up.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

const marker = "<!-- release-reminder -->"

func unreleased(client *ghbot.Client, repo string) (int, string, error) {
	base := "/repos/" + repo
	body, err := client.Do("GET", base+"/releases/latest", nil)
	if ghbot.IsNotFound(err) {
		// Only an actual 404 indicates a possible first release. A fresh
		// release with zero new commits is not the same thing.
		commits, err := client.GetAll(base + "/commits")
		return len(commits), "No releases yet.", err
	}
	if err != nil {
		return 0, "", err
	}
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if json.Unmarshal(body, &rel) != nil || rel.Tag == "" {
		return 0, "", fmt.Errorf("missing latest release tag")
	}
	body, err = client.Do("GET", base, nil)
	if err != nil {
		return 0, "", err
	}
	var info struct {
		Branch string `json:"default_branch"`
	}
	if json.Unmarshal(body, &info) != nil || info.Branch == "" {
		return 0, "", fmt.Errorf("missing default branch")
	}
	body, err = client.Do("GET", base+"/compare/"+url.PathEscape(rel.Tag)+"..."+url.PathEscape(info.Branch)+"?per_page=1", nil)
	if err != nil {
		return 0, "", err
	}
	var cmp struct {
		Ahead *int `json:"ahead_by"`
	}
	if json.Unmarshal(body, &cmp) != nil || cmp.Ahead == nil || *cmp.Ahead < 0 {
		return 0, "", fmt.Errorf("missing commit comparison")
	}
	return *cmp.Ahead, fmt.Sprintf("The latest release is `%s`.", rel.Tag), nil
}

func sweep(client *ghbot.Client, repo string, threshold int) error {
	count, since, err := unreleased(client, repo)
	if err != nil {
		return err
	}

	// Keep the text stable between runs so a timer alone never bumps the issue.
	title := fmt.Sprintf("Release reminder: %d unreleased commits", count)
	body := fmt.Sprintf("%s\nThere are **%d unreleased commits** on the default branch. %s\n\nThe reminder closes when the count falls below %d commits.", marker, count, since, threshold)
	return client.TrackIssue(repo, "release", title, body, count < threshold)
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
	if value := os.Getenv("THRESHOLD_COMMITS"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			log.Fatal("THRESHOLD_COMMITS must be a positive integer")
		}
		threshold = n
	}
	ghbot.ServeCron(cfg, "release-reminder", ghbot.SweepInterval(24), func() {
		if err := sweep(client, repo, threshold); err != nil {
			if os.Getenv("GITHUB_ACTIONS") == "true" {
				log.Fatal(err)
			}
			log.Printf("release reminder: %v", err)
		}
	})
}
