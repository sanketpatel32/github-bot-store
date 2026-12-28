// Copyright (c) 2026 Sanket Patel. MIT license.

package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sanketpatel32/github-bot-store/shared/ghbot"
)

// Exercise both real webhook servers. The only upstream is a loopback test
// server that checks the credential and intentionally denies one status write.
func TestGatewayWithTwoBinaries(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two bot binaries")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for _, name := range []string{"pr-size-labeler", "conventional-pr-check"} {
		exe := filepath.Join(dir, name)
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		cmd := exec.CommandContext(ctx, "go", "build", "-o", exe, "../bots/"+name)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build: %v %s", err, out)
		}
	}
	calls := make(chan string, 16)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := "size-local"
		if strings.Contains(r.URL.Path, "/statuses/") {
			token = "status-local"
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("wrong scoped credential")
			http.Error(w, "denied", 403)
			return
		}
		if r.Method == "GET" {
			if strings.HasSuffix(r.URL.Path, "/labels") {
				fmt.Fprint(w, "[]")
			} else {
				fmt.Fprint(w, "{}")
			}
			return
		}
		data, _ := io.ReadAll(r.Body)
		if token == "status-local" {
			http.Error(w, "denied", 403)
		} else {
			fmt.Fprint(w, "{}")
		}
		calls <- r.URL.Path + " " + string(data)
	}))
	defer api.Close()

	// Reserve distinct test ports together. The supervisor and both children
	// bind loopback only and run with throwaway credentials and directories.
	var ports []int
	var listeners []net.Listener
	for range 3 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners = append(listeners, ln)
		ports = append(ports, ln.Addr().(*net.TCPAddr).Port)
	}
	for _, ln := range listeners {
		ln.Close()
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PORT", fmt.Sprint(ports[0]))
	t.Setenv("BIND_ADDR", "127.0.0.1")
	t.Setenv("GITHUB_API_URL", api.URL)
	t.Setenv("WEBHOOK_SECRET", "test-ingress")
	t.Setenv("SIZE_TOKEN", "size-local")
	t.Setenv("TITLE_TOKEN", "status-local")
	t.Setenv("GITHUB_TOKEN", "not-inherited")
	config := fmt.Sprintf(`{"version":1,"state_dir":"data","bots":[
  {"name":"pr-size-labeler","port":%d,"token_env":"SIZE_TOKEN","dry_run":false,"repositories":["team/code"],"settings":{"EXCLUDE_GENERATED":"false"}},
  {"name":"conventional-pr-check","port":%d,"token_env":"TITLE_TOKEN","dry_run":false,"repositories":["team/code"]}
 ]}`, ports[1], ports[2])
	path := filepath.Join(dir, "gateway.json")
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	g, children, err := loadGateway(path, "../manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range children {
		if strings.Contains(strings.Join(c.env, "\n"), "not-inherited") || strings.Contains(strings.Join(c.env, "\n"), "test-ingress") {
			t.Fatal("ambient credentials leaked")
		}
	}
	done := make(chan error, 1)
	go func() { done <- run(ctx, children, g) }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(12 * time.Second):
			t.Error("children failed to stop")
		}
		for _, port := range ports {
			ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				t.Errorf("listener still running on %d", port)
			} else {
				ln.Close()
			}
		}
	}()
	client := http.Client{Timeout: 3 * time.Second}
	base := "http://" + g.address
	await := func(ready func() bool) {
		t.Helper()
		end := time.Now().Add(20 * time.Second)
		for !ready() {
			if time.Now().After(end) {
				t.Fatal("timed out waiting for local bots")
			}
			time.Sleep(40 * time.Millisecond)
		}
	}
	await(func() bool {
		resp, err := client.Get(base + "/healthz")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == 200
	})
	payload := `{"action":"opened","repository":{"full_name":"team/code"},"number":7,"pull_request":{"title":"fix: broken build","additions":32,"head":{"sha":"abc"}}}`
	req, err := http.NewRequest("POST", base+"/webhook", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-GitHub-Delivery", "fixture")
	req.Header.Set("X-GitHub-Event", "pull_request")
	req.Header.Set("X-Hub-Signature-256", ghbot.SignWebhook("test-ingress", []byte(payload)))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 202 {
		t.Fatalf("gateway returned %d", resp.StatusCode)
	}
	await(func() bool { return len(calls) >= 2 })
	writes := <-calls + "\n" + <-calls
	if !strings.Contains(writes, `/repos/team/code/issues/7/labels {"labels":["size/S"]}`) || !strings.Contains(writes, "/repos/team/code/statuses/abc") {
		t.Fatalf("expected label and status, got %s", writes)
	}
	await(func() bool {
		_, ok := os.Stat(filepath.Join(dir, "data", "pr-size-labeler", "spool", "fixture.json"))
		result, err := os.ReadFile(filepath.Join(dir, "data", "conventional-pr-check", "spool", "fixture.json"))
		return os.IsNotExist(ok) && err == nil && strings.Contains(string(result), `"attempts":1`)
	})
}
