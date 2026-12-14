package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/thinkthinking/cli/internal/core/configfile"
)

type Status struct {
	ConfigFile        string `json:"config_file"`
	ConfigState       string `json:"config_state"`
	Provider          string `json:"provider,omitempty"`
	DefaultModel      string `json:"default_model,omitempty"`
	CatalogFile       string `json:"catalog_file,omitempty"`
	CatalogState      string `json:"catalog_state,omitempty"`
	ModelCount        *int   `json:"model_count,omitempty"`
	AuthFilePresent   bool   `json:"auth_file_present"`
	AuthBackupPresent bool   `json:"auth_backup_present"`
	ZenMuxKeyPresent  bool   `json:"zenmux_key_present"`
}

// Status reports root Codex configuration on disk, not profile overrides,
// process state or whether credentials actually work.
func (s *Service) Status() (Status, error) {
	home, err := configHome()
	if err != nil {
		return Status{}, err
	}
	r := Status{
		ConfigFile:        filepath.Join(home, "config.toml"),
		AuthFilePresent:   configfile.Inspect(filepath.Join(home, "auth.json")) == "present",
		AuthBackupPresent: configfile.Inspect(filepath.Join(home, "auth.json.bck")) == "present",
		ZenMuxKeyPresent:  strings.TrimSpace(os.Getenv("ZENMUX_API_KEY")) != "",
	}
	data, state := configfile.ReadForStatus(r.ConfigFile, 2<<20)
	r.ConfigState = state
	if state != "present" {
		return r, nil
	}
	var doc struct {
		Provider string `toml:"model_provider"`
		Model    string `toml:"model"`
		Catalog  string `toml:"model_catalog_json"`
	}
	if toml.Unmarshal(data, &doc) != nil {
		r.ConfigState = "invalid"
		return r, nil
	}
	r.ConfigState = "readable"
	r.Provider, r.DefaultModel = doc.Provider, doc.Model
	if r.Provider == "" {
		r.Provider = "openai"
	}
	r.CatalogState = "not_configured"
	if doc.Catalog != "" {
		if !filepath.IsAbs(doc.Catalog) && !strings.HasPrefix(doc.Catalog, "~/") {
			doc.Catalog = filepath.Join(home, doc.Catalog)
		}
		r.CatalogFile, err = configfile.AbsolutePath(doc.Catalog)
		if err != nil {
			r.CatalogState = "invalid"
			return r, nil
		}
		data, r.CatalogState = configfile.ReadForStatus(r.CatalogFile, 16<<20)
		if r.CatalogState == "present" {
			var catalog struct{ Models []json.RawMessage }
			if json.Unmarshal(data, &catalog) != nil || catalog.Models == nil {
				r.CatalogState = "invalid"
			} else {
				n := len(catalog.Models)
				r.ModelCount = &n
				r.CatalogState = "readable"
			}
		}
	}
	return r, nil
}
