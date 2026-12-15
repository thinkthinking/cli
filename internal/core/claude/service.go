// Package claude manages the ZenMux model picker in Claude Code user settings.
package claude

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/thinkthinking/cli/internal/core/configfile"
	"github.com/thinkthinking/cli/internal/core/zenmux"
)

type Service struct {
	download func(context.Context, string) ([]byte, error)
}

func NewService() *Service { return &Service{download: zenmux.DownloadPublic} }

func DefaultSettings() string {
	dir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR"))
	if dir == "" {
		return "~/.claude/settings.json"
	}
	return filepath.Join(dir, "settings.json")
}

func settingsPath(path string) (string, error) {
	if path == "" {
		path = DefaultSettings()
	}
	return configfile.AbsolutePath(path)
}

type Catalog struct {
	ModelCount int                     `json:"model_count"`
	Models     []zenmux.AnthropicModel `json:"models"`
}

func (s *Service) Models(ctx context.Context) (*Catalog, error) {
	raw, err := s.download(ctx, zenmux.AnthropicModelsURL)
	if err != nil {
		return nil, err
	}
	models, err := zenmux.ParseAnthropic(raw)
	if err != nil {
		return nil, err
	}
	return &Catalog{ModelCount: len(models), Models: models}, nil
}

type Result struct {
	Provider   string   `json:"provider"`
	ConfigFile string   `json:"config_file"`
	ModelsOnly bool     `json:"models_only"`
	ModelCount int      `json:"model_count"`
	Changed    bool     `json:"changed"`
	BackupFile string   `json:"backup_file,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
}

func (s *Service) Sync(ctx context.Context, path string, modelsOnly bool) (*Result, error) {
	path, err := settingsPath(path)
	if err != nil {
		return nil, err
	}
	path, err = configfile.ManagedPath(path)
	if err != nil {
		return nil, err
	}
	before, state := configfile.ReadForStatus(path, 16<<20)
	if state != "present" && state != "missing" {
		return nil, errors.New("could not read Claude Code settings: " + state)
	}
	cfg, err := parseSettings(before)
	if err != nil {
		return nil, err
	}
	if modelsOnly {
		if !cfg.configured() {
			return nil, errors.New("ZenMux is not configured; run thinkthinking claude switch zenmux first")
		}
	} else if err := cfg.configure(); err != nil {
		return nil, err
	}
	catalog, err := s.Models(ctx)
	if err != nil {
		return nil, err
	}
	after, err := cfg.render(catalog.Models)
	if err != nil {
		return nil, err
	}
	change := &configfile.Change{Path: path, Before: before, After: after}
	res := &Result{Provider: "zenmux", ConfigFile: path, ModelsOnly: modelsOnly, ModelCount: catalog.ModelCount, Changed: change.Changed()}
	if cfg.root["apiKeyHelper"] == keyHelper() && !hasKey() {
		res.Warnings = append(res.Warnings, "Export ZENMUX_API_KEY before starting Claude Code.")
	}
	if _, ok := cfg.root["availableModels"]; ok {
		res.Warnings = append(res.Warnings, "Your availableModels allowlist can restrict the models shown in /model.")
	}
	if !res.Changed {
		return res, nil
	}
	unlock, err := configfile.Lock(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := configfile.Commit([]*configfile.Change{change}, true); err != nil {
		return nil, err
	}
	res.BackupFile = change.Backup
	return res, nil
}

func hasKey() bool { return strings.TrimSpace(os.Getenv("ZENMUX_API_KEY")) != "" }

type Status struct {
	ConfigFile       string `json:"config_file"`
	ConfigState      string `json:"config_state"`
	ZenMuxConfigured bool   `json:"zenmux_configured"`
	ZenMuxKeyPresent bool   `json:"zenmux_key_present"`
	ModelCount       int    `json:"model_count"`
}

func (s *Service) Status(path string) (Status, error) {
	path, err := settingsPath(path)
	if err != nil {
		return Status{}, err
	}
	data, state := configfile.ReadForStatus(path, 16<<20)
	r := Status{ConfigFile: path, ConfigState: state, ZenMuxKeyPresent: hasKey()}
	if state != "present" && state != "missing" {
		return r, nil
	}
	cfg, err := parseSettings(data)
	if err != nil {
		r.ConfigState = "invalid"
		return r, nil
	}
	if state == "present" {
		r.ConfigState = "readable"
	}
	r.ZenMuxConfigured = cfg.configured()
	r.ModelCount = len(cfg.options)
	return r, nil
}
