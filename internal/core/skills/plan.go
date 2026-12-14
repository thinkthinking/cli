package skills

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	Project = "project"
	Global  = "global"
)

type Destinations struct {
	Path       string `json:"path"`
	ClaudePath string `json:"claude_path"`
}

func Destination(scope string) (Destinations, error) {
	var base string
	var err error
	switch scope {
	case Project:
		base, err = os.Getwd()
	case Global:
		base, err = os.UserHomeDir()
	default:
		return Destinations{}, errors.New("choose a scope: project or global")
	}
	if err != nil {
		return Destinations{}, err
	}
	base, err = filepath.Abs(base)
	if err != nil {
		return Destinations{}, err
	}
	claude := filepath.Join(base, ".claude")
	// Match skills' global override; project installs always use .claude.
	if custom := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); scope == Global && custom != "" {
		claude, err = filepath.Abs(custom)
		if err != nil {
			return Destinations{}, err
		}
	}
	return Destinations{Path: filepath.Join(base, ".agents", "skills"), ClaudePath: filepath.Join(claude, "skills")}, nil
}

type Target struct {
	Entry
	Members []string
}

type Plan struct {
	Targets []Target
	Skipped []string
	Count   int
}

// Prepare resolves bundles before confirmation. Pass only the reviewed names
// to npx, not a wildcard that could change while the menu is open.
func (c Catalog) Prepare(ctx context.Context, names []string) (Plan, error) {
	return c.prepare(ctx, names, bundleIndex)
}

func (c Catalog) prepare(ctx context.Context, names []string, index func(context.Context, string) ([]string, error)) (Plan, error) {
	entries := map[string]Entry{}
	reserved := map[string]bool{}
	for _, g := range c.Groups {
		for _, e := range g.Skills {
			entries[e.Name] = e
			// Even when unchecked, a separately curated skill must never
			// sneak back into the selection via a third-party bundle.
			if !e.Bundle {
				reserved[strings.ToLower(e.Name)] = true
			}
		}
	}
	var p Plan
	for _, name := range names {
		e, ok := entries[name]
		if !ok {
			return Plan{}, fmt.Errorf("unknown or repeated skill: %s", name)
		}
		delete(entries, name)
		t := Target{Entry: e}
		if !e.Bundle {
			t.Members = []string{name}
		} else {
			members, err := index(ctx, e.Source)
			if err != nil {
				return Plan{}, fmt.Errorf("%s: %w; retry or deselect this bundle", name, err)
			}
			for _, member := range members {
				if !namePattern.MatchString(member) {
					return Plan{}, fmt.Errorf("%s: invalid skill name in bundle", name)
				}
				key := strings.ToLower(member)
				if reserved[key] {
					p.Skipped = append(p.Skipped, member)
					continue
				}
				reserved[key] = true
				t.Members = append(t.Members, member)
			}
		}
		if len(t.Members) > 0 {
			p.Count += len(t.Members)
			p.Targets = append(p.Targets, t)
		}
	}
	if p.Count == 0 {
		return Plan{}, errors.New("select at least one non-duplicate skill")
	}
	return p, nil
}

func bundleIndex(ctx context.Context, source string) ([]string, error) {
	url := strings.TrimRight(source, "/") + "/.well-known/agent-skills/index.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var doc struct {
		Skills []struct {
			Name string `json:"name"`
		} `json:"skills"`
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK || json.Unmarshal(data, &doc) != nil || len(doc.Skills) == 0 || len(doc.Skills) > 200 {
		return nil, errors.New("could not read a valid bundle index (1–200 skills)")
	}
	var names []string
	for _, s := range doc.Skills {
		names = append(names, s.Name)
	}
	return names, nil
}
