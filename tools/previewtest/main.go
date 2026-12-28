// previewtest runs real bot binaries against an isolated loopback GitHub API.
// Only fixture data enters the child process. No shared ports, user credentials,
// webhook URLs, external processes or checkout state are needed.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

const base = "/repos/example/demo"

var slug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type sandbox struct {
	dir     string
	verbose bool
}

func main() {
	scenario := flag.String("scenario", "", "fixture folder, e.g. large-pr")
	bot := flag.String("bot", "", "bot to run with the fixture, e.g. pr-size-labeler")
	flag.Parse()
	if err := preview(*scenario, *bot); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func preview(scenario, bot string) error {
	dir, err := os.MkdirTemp("", "repo-triage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	s := sandbox{dir: dir, verbose: scenario != ""}
	if scenario != "" || bot != "" {
		if !slug.MatchString(scenario) || !slug.MatchString(bot) {
			return errors.New("provide both -scenario and -bot using their directory names")
		}
		return s.fixture(scenario, bot)
	}
	for _, example := range [][2]string{{"bug-report-issue", "keyword-issue-labeler"}, {"large-pr", "pr-size-labeler"}} {
		if err := s.fixture(example[0], example[1]); err != nil {
			return err
		}
	}
	if err := s.contributions(); err != nil {
		return err
	}
	if err := s.completions(); err != nil {
		return err
	}
	if err := s.trials(); err != nil {
		return err
	}
	fmt.Println("All local behavior checks passed.")
	return nil
}

// Rehearse the same bounded, manual runs as the downloadable workflows.
// Unlisted GETs and any extra mutations fail the replay.
func (s sandbox) trials() error {
	const old = "2020-01-01T00:00:00Z"
	const issue = `{"number":7,"state":"open","labels":[],"assignees":[],"created_at":"` + old + `","updated_at":"` + old + `"}`
	const pull = `{"number":7,"state":"open","labels":[],"created_at":"` + old + `","requested_reviewers":[{"login":"alex"}]}`
	reads := map[string]string{
		"GET " + base + "/issues/7":             issue,
		"GET " + base + "/issues/8":             `{"number":8,"state":"closed"}`,
		"GET " + base + "/pulls/7":              pull,
		"GET " + base + "/pulls/8":              `{"number":8,"state":"closed"}`,
		"GET " + base + "/labels/needs-triage":  "{}",
		"GET " + base + "/labels/stale":         "{}",
		"GET " + base + "/labels/aging/ancient": "{}",
		"GET " + base + "/issues/7/timeline":    `[{"event":"review_requested","requested_reviewer":{"login":"alex"},"created_at":"` + old + `"}]`,
		"GET " + base + "/issues/7/comments":    "[]",
	}
	const label = "POST " + base + "/issues/7/labels | "
	const comment = "POST " + base + "/issues/7/comments | "
	for _, test := range []struct {
		bot  string
		want []string
	}{
		{"stale-bot", []string{label + `"stale"`, comment + "This is a reminder only. It will stay open."}},
		{"issue-triage-reminder", []string{label + `"needs-triage"`}},
		{"pr-aging-bot", []string{label + `"aging/ancient"`}},
		{"review-reminder", []string{comment + "@alex — could you review this PR when you have a chance?"}},
	} {
		for _, dry := range []bool{true, false} {
			summary := filepath.Join(s.dir, "trial-summary.md")
			if err := os.WriteFile(summary, nil, 0600); err != nil {
				return err
			}
			calls := api{reads: reads}
			if !dry {
				calls.want = test.want
			}
			if err := s.replay(test.bot, "workflow_dispatch", "{}", calls, "TRIAL_ITEMS=example/demo#8,7",
				"GITHUB_STEP_SUMMARY="+summary, fmt.Sprintf("DRY_RUN=%t", dry)); err != nil {
				return err
			}
			out, err := os.ReadFile(summary)
			text := string(out)
			if err != nil || strings.Contains(text, "No changes were made.") != dry ||
				!strings.Contains(text, "Skipped · already closed") || !strings.Contains(text, "[#7]") ||
				strings.Count(text, "https://github.com/example/demo/") != 2 ||
				strings.Contains(text, "No change needed") || strings.Contains(text, "alex") {
				return fmt.Errorf("%s: incorrect trial summary: %s", test.bot, text)
			}
		}
		fmt.Printf("ok  %s trial · dry run and selected item only\n", test.bot)
	}
	return nil
}

func (s sandbox) binary(bot string) (string, error) {
	if !slug.MatchString(bot) {
		return "", fmt.Errorf("invalid bot name %q", bot)
	}
	path := filepath.Join(s.dir, bot)
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", path, "./bots/"+bot)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build %s: %w\n%s", bot, err, out)
	}
	return path, nil
}

type api struct {
	reads map[string]string
	deny  string
	// Expected writes are matched by method, path, order and a body fragment.
	want []string
}

func (s sandbox) replay(bot, event, payload string, a api, env ...string) error {
	exe, err := s.binary(bot)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	var writes, unknown []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		key := r.Method + " " + r.URL.Path
		if r.Method == "GET" {
			if a.deny == key {
				http.NotFound(w, r)
				return
			}
			if val, ok := a.reads[key+"?"+r.URL.RawQuery]; ok {
				fmt.Fprint(w, val)
				return
			}
			if val, ok := a.reads[key]; ok {
				fmt.Fprint(w, val)
				return
			}
			unknown = append(unknown, key+"?"+r.URL.RawQuery)
			http.NotFound(w, r)
			return
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			unknown = append(unknown, err.Error())
		}
		writes = append(writes, key+" "+string(data))
		if a.deny == key {
			http.Error(w, "fixture denied", http.StatusForbidden)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/merge") {
			fmt.Fprint(w, `{"merged":true}`)
			return
		}
		fmt.Fprint(w, `{"id":99}`)
	}))
	defer server.Close()
	work := filepath.Join(s.dir, bot+"-state")
	if err := os.MkdirAll(work, 0o700); err != nil {
		return err
	}
	file := filepath.Join(work, "event.json")
	if err := os.WriteFile(file, []byte(payload), 0o600); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Dir = work
	cmd.Env = append([]string{"GITHUB_TOKEN=fixture", "GITHUB_API_URL=" + server.URL, "GITHUB_ACTIONS=true",
		"GITHUB_EVENT_NAME=" + event, "GITHUB_EVENT_PATH=" + file, "GITHUB_REPOSITORY=example/demo",
		"REPO=example/demo", "CI_WORKFLOW_NAME=ci", "GITHUB_WORKFLOW=bot checks", "FLAKE_THRESHOLD=1"}, env...)
	out, err := cmd.CombinedOutput()
	server.Close()
	mu.Lock()
	defer mu.Unlock()
	if a.deny != "" {
		if err == nil || !strings.Contains(string(out), "GitHub API operations failed") {
			return fmt.Errorf("%s: rejected request did not fail the job: %s", bot, out)
		}
	} else if err != nil {
		return fmt.Errorf("%s: %v\n%s", bot, err, out)
	}
	if s.verbose {
		fmt.Printf("Local replay of %s · %s\n", event, bot)
		if len(writes) == 0 {
			fmt.Println("No writes requested.")
		}
		for _, write := range writes {
			fmt.Println(write)
		}
		if len(unknown) > 0 {
			fmt.Println("Reads without fixtures:", unknown)
		}
		return nil
	}
	if len(unknown) > 0 {
		return fmt.Errorf("%s: unexpected reads: %v", bot, unknown)
	}
	if len(writes) != len(a.want) {
		return fmt.Errorf("%s: expected %v, got %v\n%s", bot, a.want, writes, out)
	}
	for i, want := range a.want {
		path, part, _ := strings.Cut(want, " | ")
		if !strings.HasPrefix(writes[i], path+" ") || !strings.Contains(writes[i], part) {
			return fmt.Errorf("%s: expected %q, got %q", bot, want, writes[i])
		}
	}
	return nil
}

func fixture(name string) (string, map[string]string, error) {
	root := filepath.Join("fixtures", name)
	payload, err := os.ReadFile(filepath.Join(root, "payload.json"))
	if err != nil {
		return "", nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, "responses.json"))
	if err != nil {
		return "", nil, err
	}
	var responses map[string]json.RawMessage
	if err := json.Unmarshal(data, &responses); err != nil {
		return "", nil, err
	}
	reads := map[string]string{}
	for k, v := range responses {
		reads[k] = string(v)
	}
	return string(payload), reads, nil
}

func (s sandbox) fixture(name, bot string) error {
	payload, reads, err := fixture(name)
	if err != nil {
		return err
	}
	event := "issues"
	var want []string
	var evt struct {
		PR any `json:"pull_request"`
	}
	if err := json.Unmarshal([]byte(payload), &evt); err != nil {
		return err
	}
	if evt.PR != nil {
		event = "pull_request_target"
		want = []string{`POST ` + base + `/issues/7/labels | "size/XL"`, "POST " + base + "/issues/7/comments | 1200 lines"}
	} else {
		want = []string{`POST ` + base + `/labels | "name":"bug"`, `POST ` + base + `/issues/42/labels | "bug"`}
	}
	if err := s.replay(bot, event, payload, api{reads: reads, want: want}); err != nil {
		return err
	}
	fmt.Printf("ok  %s · %s\n", name, bot)
	return nil
}
