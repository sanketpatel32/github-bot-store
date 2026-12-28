// license-header-checker — verifies new source files in a PR carry a license
// header comment. Posts one managed comment listing files that miss it and
// a commit status.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

const marker = "<!-- license-header-checker -->"

type PREvent struct {
	Action string `json:"action"`
	Number int    `json:"number"`
	PR     struct {
		ChangedFiles int `json:"changed_files"`
		Head         struct {
			SHA string `json:"sha"`
		} `json:"head"`
	} `json:"pull_request"`
	Repo struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func headerNeedle() string {
	if h := os.Getenv("HEADER_TEXT"); h != "" {
		return h
	}
	return "copyright"
}

func sourceExt(path string) bool {
	for _, ext := range strings.Split(os.Getenv("SOURCE_EXTENSIONS"), ",") {
		if ext == "" {
			continue
		}
		if strings.HasSuffix(path, strings.TrimSpace(ext)) {
			return true
		}
	}
	// defaults when unset
	if os.Getenv("SOURCE_EXTENSIONS") == "" {
		for _, ext := range []string{".go", ".js", ".ts", ".py", ".java", ".c", ".h", ".cpp", ".rs", ".rb"} {
			if strings.HasSuffix(path, ext) {
				return true
			}
		}
	}
	return false
}

func main() {
	cfg := ghbot.LoadConfig("license-header-checker", "8120")
	if ghbot.HandleCLIArgs("license-header-checker", cfg, "webhook") {
		return
	}
	client := ghbot.NewClient(cfg.Token)

	ghbot.Serve(cfg, "license-header-checker", func(event string, payload []byte) {
		if event != "pull_request" {
			return
		}
		var ev PREvent
		if err := json.Unmarshal(payload, &ev); err != nil {
			return
		}
		switch ev.Action {
		case "opened", "synchronize", "reopened":
		default:
			return
		}

		files, err := client.PullFiles(ev.Repo.FullName, ev.Number, ev.PR.ChangedFiles)
		if err != nil {
			log.Printf("files: %v", err)
			return
		}
		needle := strings.ToLower(headerNeedle())
		var missing []string
		for _, f := range files {
			if f.Status == "" {
				ghbot.ReportFailure("cannot determine which files were added to PR #%d", ev.Number)
				return
			}
			// only newly added source files need headers
			if f.Status != "added" || !sourceExt(f.Filename) {
				continue
			}
			if f.Patch == "" {
				// no patch means NOT INSPECTED — passing uninspected content
				// defeats the check's purpose; fail closed and say so (#135)
				missing = append(missing, f.Filename+" (content unavailable — could not verify)")
				continue
			}
			// a header lives at the TOP of the file — accepting the needle
			// anywhere in the diff passes files that merely mention the
			// license in a comment halfway down (#135)
			var added []string
			for _, line := range strings.Split(f.Patch, "\n") {
				if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
					added = append(added, strings.ToLower(line[1:]))
				}
				if len(added) >= 15 {
					break
				}
			}
			found := false
			for _, l := range added {
				if strings.Contains(l, needle) {
					found = true
					break
				}
			}
			if !found {
				missing = append(missing, f.Filename)
			}
		}

		state, desc := "success", "all new source files carry license headers"
		if len(missing) > 0 {
			state = "failure"
			desc = fmt.Sprintf("%d file(s) missing license header", len(missing))
		}
		if _, err := client.Do("POST", fmt.Sprintf("/repos/%s/statuses/%s", ev.Repo.FullName, ev.PR.Head.SHA),
			map[string]string{"state": state, "context": "license-headers", "description": desc}); err != nil {
			log.Printf("license status: %v", err)
			return
		}

		// one managed comment listing missing files
		body := marker + "\n"
		if len(missing) > 0 {
			body += "**Missing license headers** in new files:\n"
			for _, m := range missing {
				body += "- `" + m + "`\n"
			}
			body += fmt.Sprintf("\nExpected header text: `%s` (configure with HEADER_TEXT)", headerNeedle())
		} else {
			body += "✅ All new source files have license headers."
		}
		client.ManageComment(ev.Repo.FullName, ev.Number, marker, body, len(missing) > 0)
		log.Printf("PR #%d: %d files missing headers", ev.Number, len(missing))
	})
}
