package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

func TestReminderSweep(t *testing.T) {
	const base = "/repos/example/demo"
	for _, tc := range []struct {
		name  string
		ahead int
		want  string
	}{
		{"existing on second page", 37, "PATCH /issues/8"},
		{"new reminder", 20, "POST /issues"},
		{"create failure", 20, "POST /issues"},
		{"first release", 0, "POST /issues"},
		{"released today", 0, "PATCH /issues/8"},
		{"issue lookup failed", 37, ""},
		{"bad comparison", 0, ""},
		{"release lookup failed", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path := strings.TrimPrefix(r.URL.Path, base)
				if r.Method != "GET" {
					writes = append(writes, r.Method+" "+path)
					var data struct{ State, Body string }
					if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
						t.Error(err)
					}
					if tc.name == "released today" {
						if data.State != "closed" {
							t.Error("expected close")
						}
					} else if !strings.HasPrefix(data.Body, marker+"\n") {
						t.Error("missing reminder marker")
					}
					if tc.name == "create failure" {
						w.WriteHeader(http.StatusBadGateway)
						return
					}
					fmt.Fprint(w, "{}")
					return
				}
				switch path {
				case "/releases/latest":
					if tc.name == "first release" {
						w.WriteHeader(404)
						return
					}
					if tc.name == "release lookup failed" {
						w.WriteHeader(401)
						return
					}
					fmt.Fprintf(w, `{"tag_name":"v1","published_at":%q}`, time.Now().UTC().Format(time.RFC3339))
				case "":
					fmt.Fprint(w, `{"default_branch":"trunk"}`)
				case "/compare/v1...trunk":
					if tc.name == "bad comparison" {
						fmt.Fprint(w, "{}")
						return
					}
					fmt.Fprintf(w, `{"ahead_by":%d}`, tc.ahead)
				case "/commits":
					if tc.name != "first release" {
						t.Error("unexpected full history lookup")
					}
					json.NewEncoder(w).Encode(make([]struct{}, 20))
				case "/issues":
					if tc.name == "issue lookup failed" {
						w.WriteHeader(401)
						return
					}
					q := r.URL.Query()
					if q.Has("labels") || q.Get("state") != "open" || q.Get("sort") != "created" || q.Get("direction") != "asc" {
						t.Error("wrong issue filter")
					}
					if tc.name == "existing on second page" && r.URL.Query().Get("page") == "1" {
						json.NewEncoder(w).Encode(make([]struct{}, 100))
						return
					}
					issues := []map[string]any{
						{"number": 1, "body": marker, "pull_request": map[string]any{}},
						{"number": 2, "body": "example\n" + marker},
					}
					if tc.name != "new reminder" && tc.name != "create failure" && tc.name != "first release" {
						issues = append(issues, map[string]any{"number": 8, "body": marker + "\r\nold reminder"})
						issues = append(issues, map[string]any{"number": 9, "body": marker})
					}
					json.NewEncoder(w).Encode(issues)
				default:
					t.Errorf("unexpected path %s", path)
					w.WriteHeader(404)
				}
			}))
			t.Setenv("GITHUB_API_URL", server.URL)
			t.Setenv("DRY_RUN", "false")
			sweep(ghbot.NewClient("test"), "example/demo", 20)
			server.Close()
			if got := strings.Join(writes, ","); got != tc.want {
				t.Fatalf("writes = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReminderOnlyWritesChanges(t *testing.T) {
	const base = "/repos/example/demo"
	var issue struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		Body   string `json:"body"`
	}
	var writes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + strings.TrimPrefix(r.URL.Path, base) {
		case "GET /releases/latest":
			w.WriteHeader(http.StatusNotFound)
		case "GET /commits":
			fmt.Fprint(w, `[{"commit":{}}]`)
		case "GET /issues":
			if issue.Number == 0 {
				fmt.Fprint(w, "[]")
				return
			}
			json.NewEncoder(w).Encode([]any{issue})
		case "POST /issues", "PATCH /issues/42":
			writes = append(writes, r.Method)
			if err := json.NewDecoder(r.Body).Decode(&issue); err != nil {
				t.Error(err)
			}
			issue.Number = 42
			issue.Body = strings.ReplaceAll(issue.Body, "\n", "\r\n")
			fmt.Fprint(w, "{}")
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Setenv("GITHUB_API_URL", server.URL)
	t.Setenv("DRY_RUN", "false")
	client := ghbot.NewClient("test")
	sweep(client, "example/demo", 1)
	sweep(client, "example/demo", 1)
	server.Close()
	if got := strings.Join(writes, ","); got != "POST" {
		t.Errorf("identical sweep wrote %s, expected only the original POST", got)
	}
	if issue.Title != "Release reminder: 1 unreleased commit" {
		t.Errorf("unexpected age for unknown commit date: %q", issue.Title)
	}
}
