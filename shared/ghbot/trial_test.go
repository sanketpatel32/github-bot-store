// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestTrialNumbers(t *testing.T) {
	numbers, err := trialNumbers("Owner/Repo", "owner/repo#9,2")
	if err != nil || !reflect.DeepEqual(numbers, []int{9, 2}) {
		t.Fatalf("numbers=%v err=%v", numbers, err)
	}
	for _, raw := range []string{"", "other/repo#9", "owner/repo", "owner/repo#", "owner/repo#1,",
		"owner/repo#2,2", "owner/repo#0", "owner/repo#01", "owner/repo#-1", "owner/repo#1, 2",
		"owner/repo#1/2", "owner/repo#1,2,3,4,5,6,7,8,9,10,11", "owner/repo#99999999999999999999"} {
		if _, err := trialNumbers("owner/repo", raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestTrialReadsOnlySelectedItems(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/o/r/issues/8":
			fmt.Fprint(w, `{"number":8,"state":"open"}`)
		case "GET /repos/o/r/issues/9":
			fmt.Fprint(w, `{"number":9,"state":"closed"}`)
		case "GET /repos/o/r/issues/10":
			fmt.Fprint(w, `{"number":10,"state":"open","pull_request":{}}`)
		case "GET /repos/o/r/issues/11":
			fmt.Fprint(w, `{"number":111,"state":"open"}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("GITHUB_API_URL", server.URL)
	t.Setenv("GITHUB_REPOSITORY", "o/r")
	client := NewClient("fixture")
	t.Setenv("TRIAL_ITEMS", "o/r#9,8,10")
	items, _, err := client.SweepItems("o/r", "issues")
	if err != nil || len(items) != 1 || string(items[0]) != `{"number":8,"state":"open"}` {
		t.Fatalf("items=%s err=%v", items, err)
	}
	for _, scope := range []string{"", "other/repo#8", "o/r#8,11"} {
		t.Setenv("TRIAL_ITEMS", scope)
		if items, _, err := client.SweepItems("o/r", "issues"); err == nil || len(items) != 0 {
			t.Errorf("expected no work for %q, got %s", scope, items)
		}
	}
	t.Setenv("TRIAL_ITEMS", "o/r#8")
	t.Setenv("GITHUB_REPOSITORY", "other/repo")
	if _, _, err := client.SweepItems("o/r", "issues"); err == nil {
		t.Error("allowed a trial in a different repository")
	}
}
