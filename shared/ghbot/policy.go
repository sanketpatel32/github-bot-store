// Copyright (c) 2026 Sanket Patel. MIT license.

package ghbot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Policies are trusted local configuration, loaded once before accepting any
// deliveries. They never grant access to a repository or carry credentials.
type Policies struct {
	Version      int               `json:"version"`
	Defaults     Policy            `json:"defaults"`
	Repositories map[string]Policy `json:"repositories"`
}

type Policy struct {
	Size   *SizePolicy   `json:"pr-size-labeler"`
	Review *ReviewPolicy `json:"reviewer-assigner"`
}

type SizePolicy struct {
	Bounds []int `json:"size_tier_max"`
}

type ReviewPolicy struct {
	Rules []ReviewRule `json:"rules"`
}

type ReviewRule struct {
	Pattern string   `json:"pattern"`
	Owners  []string `json:"owners"`
}

var repoSlug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_.-]{1,100}$`)
var reviewer = regexp.MustCompile(`^@?[a-zA-Z0-9][a-zA-Z0-9-]{0,38}(/[a-zA-Z0-9][a-zA-Z0-9_-]*)?$`)

func ValidRepository(name string) bool {
	return repoSlug.MatchString(name) && !strings.HasSuffix(name, "/.") && !strings.HasSuffix(name, "/..")
}

func (p Policy) validate(repo string) error {
	if p.Size != nil {
		bounds := p.Size.Bounds
		if len(bounds) != 4 || bounds[0] <= 0 || bounds[0] >= bounds[1] || bounds[1] >= bounds[2] || bounds[2] >= bounds[3] {
			return fmt.Errorf("pr-size-labeler.size_tier_max requires four increasing positive integers")
		}
	}
	if p.Review != nil {
		if p.Review.Rules == nil {
			return fmt.Errorf("reviewer-assigner.rules must be an array")
		}
		org, _, _ := strings.Cut(repo, "/")
		for i, rule := range p.Review.Rules {
			if rule.Pattern == "" || strings.TrimSpace(rule.Pattern) != rule.Pattern || len(rule.Pattern) > 256 || strings.ContainsAny(rule.Pattern, "\n\r\x00") || len(rule.Owners) == 0 {
				return fmt.Errorf("reviewer-assigner.rules[%d] needs a path pattern and at least one owner", i)
			}
			for _, owner := range rule.Owners {
				if !reviewer.MatchString(owner) {
					return fmt.Errorf("reviewer-assigner.rules[%d] expected a reviewer login or @org/team", i)
				}
				if teamOrg, _, team := strings.Cut(strings.TrimPrefix(owner, "@"), "/"); team && org != "" && !strings.EqualFold(teamOrg, org) {
					return fmt.Errorf("reviewer-assigner.rules[%d] team must belong to %s", i, org)
				}
			}
		}
	}
	return nil
}

// ReadSettings rejects ambiguous JSON, including duplicate keys, which the
// default decoder would otherwise silently combine or overwrite.
func ReadSettings(path string, target any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	const maxSize = 1 << 20
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return err
	}
	if len(data) > maxSize {
		return fmt.Errorf("settings file exceeds 1 MiB")
	}
	if !utf8.Valid(data) {
		return fmt.Errorf("settings must be valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("expected one settings document")
	}
	tokens := json.NewDecoder(bytes.NewReader(data))
	return checkKeys(tokens)
}

func checkKeys(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token == nil {
		return fmt.Errorf("settings must not contain null")
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return nil
	}
	keys := map[string]bool{}
	for d.More() {
		if token == json.Delim('{') {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name := strings.ToLower(key.(string))
			if keys[name] {
				return fmt.Errorf("duplicate setting %q", name)
			}
			keys[name] = true
		}
		if err := checkKeys(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

func LoadPolicies(path string) (Policies, error) {
	var cfg Policies
	if path == "" {
		return cfg, nil
	}
	if err := ReadSettings(path, &cfg); err != nil {
		return Policies{}, err
	}
	if cfg.Version != 1 {
		return Policies{}, fmt.Errorf("unsupported policy version, expected 1")
	}
	if err := cfg.Defaults.validate(""); err != nil {
		return Policies{}, fmt.Errorf("defaults: %w", err)
	}
	normalized := make(map[string]Policy, len(cfg.Repositories))
	for repo, p := range cfg.Repositories {
		if !ValidRepository(repo) {
			return Policies{}, fmt.Errorf("invalid repository key, expected owner/repo")
		}
		if err := p.validate(repo); err != nil {
			return Policies{}, fmt.Errorf("%s: %w", repo, err)
		}
		normalized[strings.ToLower(repo)] = p
	}
	cfg.Repositories = normalized
	return cfg, nil
}

// For applies each repository override to that bot only. Unspecified bots
// keep file defaults, then their existing environment or CODEOWNERS behavior.
func (cfg Policies) For(repo string) Policy {
	p := cfg.Defaults
	local := cfg.Repositories[strings.ToLower(repo)]
	if local.Size != nil {
		p.Size = local.Size
	}
	if local.Review != nil {
		p.Review = local.Review
	}
	return p
}
