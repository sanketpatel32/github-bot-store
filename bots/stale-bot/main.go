// stale-bot — marks issues/PRs with no activity for STALE_DAYS as stale,
// then closes them CLOSE_DAYS later if nothing happens. Any genuine
// contributor activity removes the stale label and resets the clock.
//
// Cron-style: polls on an interval instead of reacting to webhooks.
// State (when each item was marked stale) persists in stale-state.json.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sanketpatel32/repo-triage/shared/ghbot"
)

// envIntValidated parses a positive integer env var. Zero, negative, or
// malformed values are fatal with a helpful message — silently falling back
// would hide configuration mistakes that change destructive behavior.
func envIntValidated(key string, fallback, min, max int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("%s=%q is not a number — expected an integer between %d and %d", key, v, min, max)
	}
	if n < min || n > max {
		log.Fatalf("%s=%d out of range — expected between %d and %d", key, n, min, max)
	}
	return n
}

type issue struct {
	State string `json:"state"`
	User  struct {
		Type string `json:"type"`
	} `json:"user"`
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
	Draft     bool      `json:"draft"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Assignees   []struct{} `json:"assignees"`
	Milestone   *struct{}  `json:"milestone"`
	PullRequest *struct{}  `json:"pull_request"`
}

func hasLabel(i issue, name string) bool {
	for _, l := range i.Labels {
		if strings.EqualFold(l.Name, name) {
			return true
		}
	}
	return false
}

// state tracks when each issue/PR number was marked stale, so close timing
// and activity detection don't depend on updated_at alone (which our own
// bot comments also bump).
// keys are repo-scoped ("owner/repo#123") — reusing a working directory
// across repositories must never apply repo A's close timer to repo B's
// same-numbered issue (#139)
type state struct {
	mu          sync.Mutex
	Marked      map[string]time.Time `json:"marked"`
	WarningOnly map[string]bool
	path        string
	repo        string
}

func (s *state) key(number int) string { return s.repo + "#" + fmt.Sprint(number) }

func loadState(path, repo string) *state {
	s := &state{Marked: map[string]time.Time{}, WarningOnly: map[string]bool{}, path: path, repo: repo}
	if data, err := os.ReadFile(path); err == nil {
		var raw map[string]string
		if json.Unmarshal(data, &raw) == nil {
			for k, v := range raw {
				if num, err := strconv.Atoi(k); err == nil && num > 0 {
					// legacy unscoped key — belongs to the repo this state
					// file was always written for
					k = repo + "#" + k
				}
				stamp, warningOnly := strings.CutPrefix(v, "warning:")
				if t, err := time.Parse(time.RFC3339, stamp); err == nil && !t.IsZero() {
					s.Marked[k] = t
					if warningOnly {
						s.WarningOnly[k] = true
					}
				}
			}
		}
	}
	return s
}

func (s *state) save() {
	raw := map[string]string{}
	for k, t := range s.Marked {
		raw[k] = t.UTC().Format(time.RFC3339)
		if s.WarningOnly[k] {
			raw[k] = "warning:" + raw[k]
		}
	}
	if data, err := json.Marshal(raw); err == nil {
		if err := ghbot.SaveState(s.path, data); err != nil {
			ghbot.ReportFailure("save stale timers: %v", err)
		}
	}
}

type options struct {
	exemptLabels    map[string]bool
	exemptPrefixes  []string
	exemptAssigned  bool
	exemptMilestone bool
	exemptDraftPRs  bool
	exemptBots      bool
	exemptPRs       bool
	dryRun          bool
}

func loadOptions() options {
	o := options{
		exemptLabels:    map[string]bool{},
		exemptBots:      os.Getenv("EXEMPT_BOTS") == "true",
		exemptPRs:       os.Getenv("EXEMPT_PRS") == "true",
		exemptAssigned:  os.Getenv("EXEMPT_ASSIGNED") == "true",
		exemptMilestone: os.Getenv("EXEMPT_MILESTONE") == "true",
		exemptDraftPRs:  os.Getenv("EXEMPT_DRAFT_PRS") != "false", // drafts exempt by default
		dryRun:          os.Getenv("DRY_RUN") == "true",
	}
	for _, l := range strings.Split(os.Getenv("EXEMPT_LABELS"), ",") {
		if l = strings.TrimSpace(l); l != "" {
			o.exemptLabels[strings.ToLower(l)] = true
		}
	}
	o.exemptLabels["pinned"] = true // pinned is always exempt
	for _, prefix := range strings.Split(os.Getenv("EXEMPT_TITLE_PREFIXES"), ",") {
		if prefix = strings.TrimSpace(prefix); prefix != "" {
			o.exemptPrefixes = append(o.exemptPrefixes, strings.ToLower(prefix))
		}
	}
	return o
}

func (opts options) exempt(i issue) bool {
	exempt := false
	title := strings.ToLower(strings.TrimSpace(i.Title))
	for _, prefix := range opts.exemptPrefixes {
		if strings.HasPrefix(title, prefix) {
			exempt = true
			break
		}
	}
	for _, l := range i.Labels {
		if opts.exemptLabels[strings.ToLower(l.Name)] {
			exempt = true
		}
	}
	if opts.exemptAssigned && len(i.Assignees) > 0 {
		exempt = true
	}
	if opts.exemptMilestone && i.Milestone != nil {
		exempt = true
	}
	if opts.exemptDraftPRs && i.PullRequest != nil && i.Draft {
		exempt = true
	}

	return exempt || (opts.exemptBots && i.User.Type == "Bot") || (opts.exemptPRs && i.PullRequest != nil)
}

func sweep(client *ghbot.Client, repo string, st *state, staleDays, closeDays int, opts options) {
	items, trial, err := client.SweepItems(repo, "issues")
	if err != nil {
		ghbot.ReportFailure("list issues: %v", err)
		return
	}

	defer trial.Finish()
	now := time.Now()
	staleCutoff := now.Add(-time.Duration(staleDays) * 24 * time.Hour)
	take := ghbot.ItemBudget()

	st.mu.Lock()
	defer st.mu.Unlock()
	if trial != nil {
		// Trials only issue fresh reminders. Leave scheduled timers untouched.
		closeDays = 0
	} else if closeDays == 0 && !opts.dryRun {
		// Switching to reminders only cancels all close timers, including items
		// beyond this run's budget. Preserve timestamps for activity detection.
		changed := false
		for key := range st.Marked {
			if strings.HasPrefix(key, repo+"#") && !st.WarningOnly[key] {
				changed = true
				st.WarningOnly[key] = true
			}
		}
		if changed {
			st.save()
		}
	}

	for _, raw := range items {
		var i issue
		if json.Unmarshal(raw, &i) != nil || i.Number <= 0 {
			continue
		}
		kind := "issue"
		if i.PullRequest != nil {
			kind = "pull request"
		}
		exempt := opts.exempt(i)

		key := st.key(i.Number)
		markedAt, isMarked := st.Marked[key]
		stale := hasLabel(i, "stale")

		if isMarked {
			if trial != nil {
				continue
			}
			// Manual label removal and new exemptions cancel an existing timer.
			// The warning was recorded only after GitHub accepted it.
			if exempt || !stale || i.UpdatedAt.After(markedAt) {
				if stale && !take() {
					return
				}
				if opts.dryRun {
					log.Printf("[dry-run] would cancel stale timer for %s #%d", kind, i.Number)
					continue
				}
				if stale {
					if _, err := client.Do("DELETE", fmt.Sprintf("/repos/%s/issues/%d/labels/stale", repo, i.Number), nil); err != nil {
						log.Printf("remove stale from #%d: %v", i.Number, err)
						continue
					}
				}
				delete(st.Marked, key)
				delete(st.WarningOnly, key)
				st.save()
				log.Printf("canceled stale timer for %s #%d", kind, i.Number)
				continue
			}
			if closeDays == 0 {
				continue
			}
			if st.WarningOnly[key] {
				// An old informational comment is never consent for closure. Issue
				// a fresh warning and allow a full grace period when policy changes.
				if i.UpdatedAt.IsZero() || !i.UpdatedAt.Before(staleCutoff) {
					continue
				}
				if !take() {
					return
				}
				if opts.dryRun {
					log.Printf("[dry-run] would start a new grace period for #%d", i.Number)
					continue
				}
				if err := client.Comment(repo, i.Number, warning(kind, staleDays, closeDays)); err != nil {
					continue
				}
				delete(st.WarningOnly, key)
				st.Marked[key] = time.Now()
				st.save()
				continue
			}
			if now.Sub(markedAt) >= time.Duration(closeDays)*24*time.Hour {
				// A sweep can take minutes. Re-read the individual item before closing
				// to catch a new reply, assignment or label since pagination started.
				path := fmt.Sprintf("/repos/%s/issues/%d", repo, i.Number)
				data, err := client.Do("GET", path, nil)
				if err != nil {
					log.Printf("refresh before closing #%d: %v", i.Number, err)
					continue
				}
				var fresh issue
				if json.Unmarshal(data, &fresh) != nil || fresh.Number != i.Number || fresh.State != "open" || fresh.UpdatedAt.IsZero() ||
					fresh.UpdatedAt.After(markedAt) || !hasLabel(fresh, "stale") || opts.exempt(fresh) || (fresh.PullRequest != nil) != (i.PullRequest != nil) {
					log.Printf("skip #%d: changed or incomplete before closing", i.Number)
					continue
				}
				if !take() {
					return
				}
				if fresh.PullRequest != nil {
					path = fmt.Sprintf("/repos/%s/pulls/%d", repo, i.Number)
				}
				if opts.dryRun {
					log.Printf("[dry-run] would close %s #%d", kind, i.Number)
					continue
				}
				if _, err := client.DoOnce("PATCH", path,
					map[string]string{"state": "closed"}); err != nil {
					log.Printf("close %s #%d: %v", kind, i.Number, err)
					continue
				}
				client.Comment(repo, i.Number, "Closed due to inactivity. Comment if this still needs attention.")
				delete(st.Marked, key)
				delete(st.WarningOnly, key)
				st.save()
				log.Printf("closed %s #%d", kind, i.Number)
				ghbot.Notify("stale-bot", fmt.Sprintf("closed stale issue #%d in %s", i.Number, repo))
			}
			continue
		}

		if exempt {
			continue
		}

		// not marked — is it inactive long enough? (client-side filter; the
		// API `since` param selects *recently updated* items, the opposite)
		if stale {
			// A label from another bot or a lost state file is not proof that
			// we posted a warning. Never infer a close deadline from it.
			log.Printf("skip %s #%d: stale label without a recorded warning", kind, i.Number)
			continue
		}
		if !i.UpdatedAt.IsZero() && i.UpdatedAt.Before(staleCutoff) {
			if !take() {
				return
			}
			if opts.dryRun {
				trial.Record(i.Number, "Stale label and reminder")
				log.Printf("[dry-run] would mark %s #%d stale", kind, i.Number)
				continue
			}
			if err := client.PrepareLabel(repo, "stale", "ededed", "Inactive work awaiting review"); err != nil {
				log.Printf("prepare stale label: %v", err)
				return
			}
			if err := client.AddLabels(repo, i.Number, []string{"stale"}); err != nil {
				log.Printf("mark stale #%d: %v", i.Number, err)
				continue
			}
			if err := client.Comment(repo, i.Number, warning(kind, staleDays, closeDays)); err != nil {
				log.Printf("warn on #%d: %v", i.Number, err)
				// Do not start a close timer without the promised warning.
				client.Do("DELETE", fmt.Sprintf("/repos/%s/issues/%d/labels/stale", repo, i.Number), nil)
				continue
			}
			if trial != nil {
				trial.Record(i.Number, "Stale label and reminder")
				continue
			}
			// record the mark only after the comment lands — everything after
			// this timestamp is genuinely new activity, no guessing window
			st.Marked[key] = time.Now()
			if closeDays == 0 {
				st.WarningOnly[key] = true
			}
			st.save()
			log.Printf("marked %s #%d stale", kind, i.Number)
		}
	}
}

func warning(kind string, idle, closeDays int) string {
	text := fmt.Sprintf("This %s has been inactive for over %d days and is now marked stale. ", kind, idle)
	if closeDays == 0 {
		return text + "This is a reminder only. It will stay open."
	}
	return text + fmt.Sprintf("It will close in %d days unless there is new activity. A comment resets the clock.", closeDays)
}

func main() {
	cfg := ghbot.LoadConfig("stale-bot", "8103")
	if ghbot.HandleCLIArgs("stale-bot", cfg, "cron") {
		return
	}
	client := ghbot.NewClient(cfg.Token)

	repo := os.Getenv("REPO") // owner/name — required for cron bots
	if repo == "" {
		log.Fatal("REPO (owner/name) env var is required")
	}
	staleDays := envIntValidated("STALE_DAYS", 30, 1, 365)
	closeDays := envIntValidated("CLOSE_AFTER_DAYS", 7, 0, 90)
	intervalHours := envIntValidated("SWEEP_INTERVAL_HOURS", 12, 1, 168)
	opts := loadOptions()
	if opts.dryRun {
		log.Printf("DRY_RUN enabled — logging actions without writing to GitHub")
	}
	statePath := os.Getenv("STATE_FILE")
	if statePath == "" {
		statePath = "stale-state.json"
	}
	st := loadState(statePath, repo)

	if os.Getenv("GITHUB_ACTIONS") == "true" {
		ghbot.RunOnce("stale-bot", func() { sweep(client, repo, st, staleDays, closeDays, opts) })
		return
	}

	go func() {
		for {
			log.Printf("sweeping %s (stale>%dd, close after %dd marked)", repo, staleDays, closeDays)
			sweep(client, repo, st, staleDays, closeDays, opts)
			time.Sleep(time.Duration(intervalHours) * time.Hour)
		}
	}()

	// no webhooks needed — just the health endpoint
	ghbot.ServeHealth(cfg, "stale-bot")
}
