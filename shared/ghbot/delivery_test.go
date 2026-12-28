// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestReplayRespectsCurrentPolicyAndPreview(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DRY_RUN", "true")
	payload := []byte(`{"repository":{"full_name":"Team/Repo"}}`)
	if err := writeSpool(dir, "issues", "dry", payload); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DRY_RUN", "false")
	if err := writeSpool(dir, "issues", "live", payload); err != nil {
		t.Fatal(err)
	}
	var count int
	handler := func(string, []byte) { count++ }
	replaySpool(dir, "fixture", map[string]bool{"other/repo": true}, handler)
	if count != 0 {
		t.Fatal("removed repo was replayed")
	}
	allowed := map[string]bool{"team/repo": true}
	replaySpool(dir, "fixture", allowed, handler)
	if count != 1 {
		t.Fatal("preview was promoted to live")
	}
	if _, err := os.Stat(spoolPath(dir, "dry")); err != nil {
		t.Fatal("preview removed early")
	}
	t.Setenv("DRY_RUN", "true")
	replaySpool(dir, "fixture", allowed, handler)
	if count != 2 {
		t.Fatal("expected one preview")
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatal("processed deliveries were not cleared")
	}
}

func TestSpoolIsolatesConcurrentFailuresAndRetainsFailedPayload(t *testing.T) {
	t.Setenv("DRY_RUN", "false")
	dir := t.TempDir()
	var wg sync.WaitGroup
	for _, id := range []string{"bad", "good"} {
		if err := writeSpool(dir, "issues", id, []byte("{}")); err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			processDelivery(dir, "test", id, "issues", nil, func(string, []byte) {
				if id == "bad" {
					recordAPIFailure()
				}
			})
		})
	}
	wg.Wait()
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "bad.json" {
		t.Fatal("unexpected replay set")
	}
	for range maxSpoolAttempts {
		replaySpool(dir, "test", nil, func(string, []byte) { panic("fixture") })
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.json.failed")); err != nil {
		t.Fatal(err)
	}
	replaySpool(dir, "test", nil, func(string, []byte) { t.Fatal("replayed quarantined delivery") })
}

func TestTrackingSkipsForeignCommentsAndDuplicateClosures(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("BOT_LOGIN", "")
	var writes atomic.Int32
	client := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			switch r.URL.Path {
			case "/repos/o/r/issues":
				fmt.Fprint(w, `[{"number":4,"user":{"login":"github-actions[bot]"},"body":"<!-- demo -->"},{"number":8,"user":{"login":"github-actions[bot]"},"body":"<!-- demo -->"}]`)
			case "/repos/o/r/issues/7/comments":
				fmt.Fprint(w, `[{"id":45,"body":"<!-- demo -->","user":{"login":"contributor"}},{"id":91,"body":"<!-- demo -->\nold","user":{"login":"github-actions[bot]"}}]`)
			default:
				t.Errorf("unexpected read %s", r.URL.Path)
			}
			return
		}
		if r.Method != "PATCH" || r.URL.Path != "/repos/o/r/issues/comments/91" {
			t.Errorf("unexpected write: %s %s", r.Method, r.URL.Path)
		}
		writes.Add(1)
		http.Error(w, "write rejected", 403)
	})
	if err := client.TrackIssue("o/r", "release", "Title", "<!-- demo -->\nready", true); err != nil {
		t.Fatal(err)
	}
	client.ManageComment("o/r", 7, "<!-- demo -->", "<!-- demo -->\nnew", true)
	if writes.Load() != 1 {
		t.Fatalf("got %d writes, want one edit and no fallback POST", writes.Load())
	}
}
