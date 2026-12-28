// Copyright (c) 2026 Sanket Patel. MIT license.

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

type selection struct {
	Name         string            `json:"name"`
	Repositories []string          `json:"repositories"`
	TokenEnv     string            `json:"token_env"`
	Port         int               `json:"port,omitempty"`
	Events       []string          `json:"events,omitempty"`
	DryRun       *bool             `json:"dry_run,omitempty"`
	Settings     map[string]string `json:"settings,omitempty"`
}

type subscription struct {
	Name   string              `json:"name"`
	Type   string              `json:"type"`
	Port   int                 `json:"port"`
	Events []string            `json:"gh_events"`
	Types  map[string][]string `json:"event_types"`
}

type route struct {
	name, endpoint, secret string
	repos                  map[string]bool
	events                 map[string][]string
}

type gateway struct {
	address, secret string
	routes          []route
	client          *http.Client
	slots           chan struct{}
}

var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
var deliveryID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Keep the subprocess environment small. In particular, no other bot's
// token, server port, GitHub Actions context or notification URL is inherited.
var settings = map[string][]string{
	"pr-size-labeler":        {"SIZE_TIER_MAX", "EXCLUDE_GENERATED", "GENERATED_PATTERNS", "REPO_POLICY_FILE"},
	"reviewer-assigner":      {"REPO_POLICY_FILE"},
	"auto-merger":            {"MERGE_METHOD", "CI_WORKFLOW_NAME"},
	"ci-failure-commenter":   {"CI_WORKFLOW_NAME"},
	"flaky-test-tracker":     {"FLAKE_THRESHOLD", "CI_WORKFLOW_NAME"},
	"branch-sweeper":         {"PROTECTED_BRANCHES"},
	"pr-template-checker":    {"REQUIRED_SECTIONS", "OPTIONAL_SECTIONS"},
	"conventional-pr-check":  {"ALLOWED_TYPES", "REQUIRE_SCOPE", "ALLOW_BREAKING"},
	"changelog-checker":      {"CHANGELOG_FILE", "SKIP_LABEL"},
	"license-header-checker": {"HEADER_TEXT", "SOURCE_EXTENSIONS"},
	"project-board-sync":     {"PROJECT_NUMBER", "PROJECT_OWNER"},
}

func loadGateway(path, manifest string) (*gateway, []child, error) {
	var cfg struct {
		Version int         `json:"version"`
		State   string      `json:"state_dir"`
		Bots    []selection `json:"bots"`
	}
	if err := ghbot.ReadSettings(path, &cfg); err != nil {
		return nil, nil, err
	}
	if cfg.Version != 1 || len(cfg.Bots) == 0 || cfg.State == "" {
		return nil, nil, fmt.Errorf("gateway requires version 1, state_dir and selected bots")
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		return nil, nil, err
	}
	var bots []subscription
	if err := json.Unmarshal(data, &bots); err != nil {
		return nil, nil, err
	}
	catalog := map[string]subscription{}
	for _, bot := range bots {
		catalog[bot.Name] = bot
	}
	port := 8100
	if v := os.Getenv("PORT"); v != "" {
		port, err = strconv.Atoi(v)
	}
	if err != nil || port < 1 || port > 65535 {
		return nil, nil, fmt.Errorf("invalid gateway PORT")
	}
	bind := os.Getenv("BIND_ADDR")
	if bind == "" {
		bind = "127.0.0.1"
	}
	g := &gateway{slots: make(chan struct{}, 32), address: net.JoinHostPort(bind, strconv.Itoa(port)), secret: ghbot.ReadSecret("WEBHOOK_SECRET"),
		client: &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if g.secret == "" {
		return nil, nil, fmt.Errorf("WEBHOOK_SECRET is required for gateway mode")
	}
	root, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	resolve := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(root, p)
	}
	used := map[int]bool{port: true}
	names := map[string]bool{}
	var children []child
	for _, b := range cfg.Bots {
		meta, ok := catalog[b.Name]
		if !ok || meta.Type != "webhook" || names[b.Name] || !botName.MatchString(b.Name) {
			return nil, nil, fmt.Errorf("unknown, scheduled or duplicate bot %q", b.Name)
		}
		names[b.Name] = true
		if b.Port == 0 {
			b.Port = meta.Port
		}
		if used[b.Port] || b.Port < 1 || b.Port > 65535 {
			return nil, nil, fmt.Errorf("conflicting or invalid port for %s", b.Name)
		}
		used[b.Port] = true
		addr := "127.0.0.1:" + strconv.Itoa(b.Port)
		entry := route{name: b.Name, endpoint: "http://" + addr, secret: rand.Text(), repos: map[string]bool{}, events: map[string][]string{}}
		if len(b.Repositories) == 0 || !envName.MatchString(b.TokenEnv) {
			return nil, nil, fmt.Errorf("%s requires repositories and token_env", b.Name)
		}
		for _, repo := range b.Repositories {
			if !ghbot.ValidRepository(repo) {
				return nil, nil, fmt.Errorf("invalid repository for %s", b.Name)
			}
			entry.repos[strings.ToLower(repo)] = true
		}
		if b.Events == nil {
			b.Events = meta.Events
		}
		if len(b.Events) == 0 {
			return nil, nil, fmt.Errorf("empty subscriptions for %s", b.Name)
		}
		for _, event := range b.Events {
			if !slices.Contains(meta.Events, event) {
				return nil, nil, fmt.Errorf("%s does not handle %q", b.Name, event)
			}
			if event == "workflow_run" && b.Settings["CI_WORKFLOW_NAME"] == "" {
				return nil, nil, fmt.Errorf("%s requires CI_WORKFLOW_NAME for workflow_run", b.Name)
			}
			entry.events[event] = meta.Types[event]
		}
		token := ghbot.ReadSecret(b.TokenEnv)
		if token == "" {
			return nil, nil, fmt.Errorf("missing %s for %s", b.TokenEnv, b.Name)
		}
		dir := filepath.Join(resolve(cfg.State), b.Name)
		env := []string{"GITHUB_TOKEN=" + token, "WEBHOOK_SECRET=" + entry.secret, "PORT=" + strconv.Itoa(b.Port),
			"ALLOWED_REPOS=" + strings.Join(b.Repositories, ","), "BIND_ADDR=127.0.0.1", "SPOOL_DIR=" + filepath.Join(dir, "spool"),
			"DRY_RUN=" + strconv.FormatBool(b.DryRun == nil || *b.DryRun)}
		if api := os.Getenv("GITHUB_API_URL"); api != "" {
			env = append(env, "GITHUB_API_URL="+api)
		}
		for key, value := range b.Settings {
			if !slices.Contains(settings[b.Name], key) || strings.ContainsRune(value, 0) {
				return nil, nil, fmt.Errorf("%s does not support setting %s", b.Name, key)
			}
			if key == "REPO_POLICY_FILE" {
				value = resolve(value)
				if _, err := ghbot.LoadPolicies(value); err != nil {
					return nil, nil, err
				}
			}
			env = append(env, key+"="+value)
		}
		g.routes = append(g.routes, entry)
		children = append(children, child{name: b.Name, env: env, dir: dir})
	}
	for i, c := range children {
		if children[i].exe, err = resolveBinary(c.name); err != nil {
			return nil, nil, err
		}
		listener, err := net.Listen("tcp", strings.TrimPrefix(g.routes[i].endpoint, "http://"))
		if err != nil {
			return nil, nil, fmt.Errorf("%s local port: %w", c.name, err)
		}
		listener.Close()
		if err := os.MkdirAll(c.dir, 0700); err != nil {
			return nil, nil, err
		}
	}
	return g, children, nil
}

func (g *gateway) call(ctx context.Context, target route, headers http.Header, data []byte) error {
	method, path := "POST", "/webhook"
	if headers == nil {
		method, path = "GET", "/healthz"
	}
	req, err := http.NewRequestWithContext(ctx, method, target.endpoint+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	if headers != nil {
		req.Header.Set("Content-Type", "application/json")
		for _, key := range []string{"X-GitHub-Event", "X-GitHub-Delivery"} {
			req.Header.Set(key, headers.Get(key))
		}
		req.Header.Set("X-Hub-Signature-256", ghbot.SignWebhook(target.secret, data))
	}
	response, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return nil
}

// Fan out independently. A child acknowledges only after persisting the
// delivery in its own spool. A rejected handoff returns a visible 503.
func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var data []byte
	var headers http.Header
	var event, repo, action string
	switch {
	case r.Method == "GET" && r.URL.Path == "/healthz":
	case r.Method == "POST" && r.URL.Path == "/webhook":
		if g.slots != nil {
			select {
			case g.slots <- struct{}{}:
				defer func() { <-g.slots }()
			default:
				w.Header().Set("Retry-After", "5")
				http.Error(w, "busy", http.StatusTooManyRequests)
				return
			}
		}
		headers = r.Header
		event = headers.Get("X-GitHub-Event")
		if event == "" || !deliveryID.MatchString(headers.Get("X-GitHub-Delivery")) {
			http.Error(w, "missing event or delivery ID", 400)
			return
		}
		var err error
		data, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "invalid or oversized body", 413)
			return
		}
		if !ghbot.VerifySignature(g.secret, data, headers.Get("X-Hub-Signature-256")) {
			http.Error(w, "bad signature", 401)
			return
		}
		if event == "ping" {
			fmt.Fprintln(w, "pong")
			return
		}
		var envelope struct {
			Action string `json:"action"`
			Repo   struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
		}
		if json.Unmarshal(data, &envelope) != nil || !ghbot.ValidRepository(envelope.Repo.FullName) {
			http.Error(w, "missing repository", 400)
			return
		}
		repo, action = strings.ToLower(envelope.Repo.FullName), envelope.Action
	case r.URL.Path == "/webhook" || r.URL.Path == "/healthz":
		method := "POST"
		if r.URL.Path == "/healthz" {
			method = "GET"
		}
		w.Header().Set("Allow", method)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	default:
		http.NotFound(w, r)
		return
	}
	failed := make(chan string, len(g.routes))
	var wg sync.WaitGroup
	for _, target := range g.routes {
		types, subscribed := target.events[event]
		if headers != nil && (!target.repos[repo] || !subscribed || len(types) > 0 && !slices.Contains(types, action)) {
			continue
		}
		wg.Go(func() {
			if err := g.call(r.Context(), target, headers, data); err != nil {
				log.Printf("[%s] local handoff: %v", target.name, err)
				failed <- target.name
			}
		})
	}
	wg.Wait()
	close(failed)
	if len(failed) > 0 {
		var names []string
		for name := range failed {
			names = append(names, name)
		}
		w.Header().Set("Retry-After", "5")
		slices.Sort(names)
		reason := "unavailable"
		if headers != nil {
			reason += ": " + strings.Join(names, ", ")
		}
		http.Error(w, reason, http.StatusServiceUnavailable)
		return
	}
	if headers == nil {
		fmt.Fprintln(w, "ok")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
