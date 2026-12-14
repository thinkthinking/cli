// Package skills reads a declarative catalog. It never accepts commands or
// installer options from the catalog, only source identifiers and skill names.
package skills

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const catalogURL = "https://raw.githubusercontent.com/thinkthinking/cli/master/internal/core/skills/catalog.json"

//go:embed catalog.json
var bundled []byte

type Catalog struct {
	Groups []Group `json:"groups"`
	Origin string  `json:"origin"`
}

type Group struct {
	Name   string  `json:"name"`
	Skills []Entry `json:"skills"`
}

type Entry struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Bundle bool   `json:"bundle,omitempty"`
}

var (
	namePattern   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$`)
	sourcePattern = regexp.MustCompile(`^([a-zA-Z0-9][a-zA-Z0-9_-]*/[a-zA-Z0-9][a-zA-Z0-9._-]*|https://[a-zA-Z0-9][a-zA-Z0-9.-]*\.[a-zA-Z]{2,}(/[a-zA-Z0-9._/-]*)?)$`)
)

func parse(data []byte, origin string) (Catalog, error) {
	var doc struct {
		Groups []Group `json:"groups"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&doc); err != nil || d.Decode(new(any)) != io.EOF || len(doc.Groups) == 0 {
		return Catalog{}, errors.New("invalid skills catalog: expected JSON with nonempty groups")
	}
	seen := map[string]bool{}
	for _, g := range doc.Groups {
		if len(g.Skills) == 0 || strings.TrimSpace(g.Name) == "" || len(g.Name) > 64 || strings.IndexFunc(g.Name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			return Catalog{}, errors.New("invalid or empty skills group")
		}
		for _, e := range g.Skills {
			key := strings.ToLower(e.Name)
			if !namePattern.MatchString(e.Name) || seen[key] || len(e.Source) > 512 || !sourcePattern.MatchString(e.Source) || strings.Contains(e.Source, "..") || (e.Bundle && !strings.HasPrefix(e.Source, "https://")) {
				return Catalog{}, fmt.Errorf("invalid name, duplicate or unsupported source in group %q", g.Name)
			}
			seen[key] = true
		}
	}
	return Catalog{Groups: doc.Groups, Origin: origin}, nil
}

// Load takes one snapshot per visit. Never silently replace a malformed
// catalog, an explicit override or a cancelled request with bundled defaults.
func Load(ctx context.Context) (Catalog, error) {
	path := os.Getenv("THINKTHINKING_SKILLS_CATALOG")
	if path != "" && !strings.HasPrefix(path, "https://") {
		if strings.Contains(path, "://") {
			return Catalog{}, errors.New("skills catalog must be an HTTPS URL or local file")
		}
		f, err := os.Open(path)
		if err != nil {
			return Catalog{}, err
		}
		defer f.Close()
		return readCatalog(f, "Local file")
	}
	if path == "" {
		path = catalogURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return Catalog{}, errors.New("invalid skills catalog URL")
	}
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			origin := "Remote catalog"
			if path == catalogURL {
				origin = "GitHub"
			}
			return readCatalog(resp.Body, origin)
		}
	}
	if ctx.Err() != nil {
		return Catalog{}, ctx.Err()
	}
	if path != catalogURL {
		return Catalog{}, errors.New("could not download the specified skills catalog")
	}
	return parse(bundled, "Bundled snapshot (GitHub unavailable)")
}

func readCatalog(r io.Reader, origin string) (Catalog, error) {
	const limit = 256 << 10
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(data) > limit {
		return Catalog{}, errors.New("skills catalog unreadable or larger than 256 KiB")
	}
	return parse(data, origin)
}

// ForCompletion never contacts the network. A local catalog override is safe
// to read for a Tab press; remote catalogs use the embedded snapshot.
func ForCompletion() (Catalog, error) {
	path := os.Getenv("THINKTHINKING_SKILLS_CATALOG")
	if path == "" || strings.Contains(path, "://") {
		return parse(bundled, "Bundled snapshot")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return parse(bundled, "Bundled snapshot")
	}
	f, err := os.Open(path)
	if err != nil {
		return Catalog{}, err
	}
	defer f.Close()
	return readCatalog(f, "Local file")
}
