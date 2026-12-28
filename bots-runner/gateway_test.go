// Copyright (c) 2026 Sanket Patel. MIT license.

package main

import (
	"fmt"
	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const eventBody = `{"action":"opened","repository":{"full_name":"team/code"}}`

func request(event, secret, body string) *http.Request {
	req := httptest.NewRequest("POST", "/webhook", strings.NewReader(body))
	req.Header.Set("X-GitHub-Event", event)
	req.Header.Set("X-GitHub-Delivery", "abc-123")
	req.Header.Set("X-Hub-Signature-256", ghbot.SignWebhook(secret, []byte(body)))
	return req
}

func TestRoutesSignedDeliveriesIndependently(t *testing.T) {
	g := &gateway{secret: "external", client: http.DefaultClient}
	counts := [2]atomic.Int32{}
	for i := range counts {
		key := fmt.Sprintf("child-%d", i)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			data, _ := io.ReadAll(r.Body)
			if !ghbot.VerifySignature(key, data, r.Header.Get("X-Hub-Signature-256")) || r.Header.Get("X-GitHub-Delivery") != "abc-123" || string(data) != eventBody {
				t.Error("lost or mis-signed event")
			}
			counts[i].Add(1)
			if i == 0 {
				w.WriteHeader(503)
				return
			}
			w.WriteHeader(202)
		}))
		defer srv.Close()
		g.routes = append(g.routes, route{name: key, secret: key, endpoint: srv.URL, repos: map[string]bool{"team/code": true}, events: map[string][]string{"pull_request": {"opened"}}})
	}
	for _, tc := range []struct {
		event, secret, body string
		want                int
	}{
		{"pull_request", "wrong", eventBody, 401},
		{"pull_request", "external", "bad", 400},
		{"issues", "external", eventBody, 202},
		{"pull_request", "external", strings.Replace(eventBody, "opened", "closed", 1), 202},
		{"pull_request", "external", strings.Replace(eventBody, "code", "other", 1), 202},
		{"pull_request", "external", eventBody, 503},
	} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, request(tc.event, tc.secret, tc.body))
		if w.Code != tc.want {
			t.Fatalf("event %s returned %d, want %d", tc.event, w.Code, tc.want)
		}
	}
	if counts[0].Load() != 1 || counts[1].Load() != 1 {
		t.Fatalf("expected one event per child, got %d and %d", counts[0].Load(), counts[1].Load())
	}
}

func TestGatewayRejectsConfigBeforeServing(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET", "external")
	t.Setenv("SIZE_TOKEN", "test")
	t.Setenv("PORT", "8188")
	root := t.TempDir()
	path := filepath.Join(root, "settings.json")
	const good = `{"name":"pr-size-labeler","repositories":["o/r"],"token_env":"SIZE_TOKEN"}`
	for _, tc := range []struct{ spec, msg string }{
		{good + "," + good, "duplicate"},
		{strings.Replace(good, "pr-size-labeler", "stale-bot", 1), "scheduled"},
		{strings.Replace(good, "}", `,"port":8188}`, 1), "port"},
		{strings.Replace(good, "}", `,"settings":{"GITHUB_TOKEN":"plain"}}`, 1), "setting"},
		{strings.Replace(good, "}", `,"events":["issues"]}`, 1), "does not handle"},
		{strings.Replace(good, "SIZE_TOKEN", "NO_LOCAL_TOKEN", 1), "missing"},
	} {
		if err := os.WriteFile(path, []byte(`{"version":1,"state_dir":"data","bots":[`+tc.spec+"]}"), 0600); err != nil {
			t.Fatal(err)
		}
		_, _, err := loadGateway(path, "../manifest.json")
		if err == nil || !strings.Contains(err.Error(), tc.msg) {
			t.Fatalf("wanted %q, got %v", tc.msg, err)
		}
		if _, err := os.Stat(filepath.Join(root, "data")); !os.IsNotExist(err) {
			t.Fatal("created state before validation")
		}
	}
}

type acceptTransport struct{}

func (acceptTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 202, Body: http.NoBody}, nil
}

func BenchmarkGatewayTwoBots(b *testing.B) {
	target := route{name: "test", endpoint: "http://127.0.0.1", secret: "local", repos: map[string]bool{"team/code": true}, events: map[string][]string{"pull_request": {"opened"}}}
	g := gateway{secret: "incoming", client: &http.Client{Transport: acceptTransport{}}, routes: []route{target, target}}
	b.ReportAllocs()
	for b.Loop() {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, request("pull_request", "incoming", eventBody))
		if w.Code != 202 {
			b.Fatal(w.Code)
		}
	}
}

func TestGatewayRejectsInvalidMethodsAndOverload(t *testing.T) {
	g := gateway{secret: "incoming", slots: make(chan struct{}, 1)}
	for _, test := range []struct {
		method, path string
		status       int
		allow        string
	}{
		{"GET", "/webhook", 405, "POST"}, {"POST", "/healthz", 405, "GET"}, {"GET", "/no-such-route", 404, ""},
	} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(test.method, test.path, nil))
		if w.Code != test.status || w.Header().Get("Allow") != test.allow {
			t.Fatalf("unexpected method or path response: %d %s", w.Code, w.Header().Get("Allow"))
		}
	}
	w := httptest.NewRecorder()
	g.ServeHTTP(w, request("issues", "incoming", strings.Repeat("x", 1<<20+1)))
	if w.Code != 413 {
		t.Errorf("oversized request returned %d", w.Code)
	}
	g.slots <- struct{}{}
	w = httptest.NewRecorder()
	g.ServeHTTP(w, request("issues", "incoming", eventBody))
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Error("missing backpressure")
	}
}
