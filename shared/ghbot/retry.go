// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// One token can be used by many handlers. Keep GitHub's cooldown per client
// so a later item in the same sweep cannot hammer an exhausted credential.
type requestBudget struct {
	mu        sync.Mutex
	retryAt   time.Time
	lastWrite time.Time
}

func (b *requestBudget) before(write bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if time.Now().Before(b.retryAt) {
		return fmt.Errorf("GitHub request limit reached. Retry after %s", b.retryAt.UTC().Format(time.RFC3339))
	}
	if write && apiBase() == "https://api.github.com" {
		// Space bulk mutations as advised in GitHub's REST best practices.
		if delay := time.Until(b.lastWrite.Add(time.Second)); delay > 0 {
			time.Sleep(delay)
		}
		b.lastWrite = time.Now()
	}
	return nil
}

func cooldown(header http.Header, now time.Time) time.Time {
	if raw := header.Get("Retry-After"); raw != "" {
		if seconds, err := strconv.ParseInt(raw, 10, 32); err == nil && seconds > 0 {
			return now.Add(time.Duration(seconds) * time.Second)
		}
		if t, err := http.ParseTime(raw); err == nil && t.After(now) {
			return t
		}
	}
	if reset, err := strconv.ParseInt(header.Get("X-RateLimit-Reset"), 10, 64); err == nil && reset > now.Unix() {
		return time.Unix(reset, 0)
	}
	return now.Add(time.Minute)
}

func (b *requestBudget) deferRequests(until time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if until.After(b.retryAt) {
		b.retryAt = until
	}
}

// Handle short interruptions inline. A long cooldown should surface as a
// failed job or queued delivery, not consume a worker for an hour.
func (b *requestBudget) retry(resp *http.Response, attempt int) (time.Duration, bool) {
	status := resp.StatusCode
	limited := status == 429 || status == 403 && (resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "")
	if !limited && status != 502 && status != 503 && status != 504 {
		return 0, false
	}
	if !limited && resp.Header.Get("Retry-After") == "" {
		return retryBackoff(attempt), true
	}
	now := time.Now()
	until := cooldown(resp.Header, now)
	if limited {
		b.deferRequests(until)
	}
	wait := until.Sub(now)
	return wait, wait <= 10*time.Second
}
