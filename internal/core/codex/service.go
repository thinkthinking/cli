package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/thinkthinking/cli/internal/core/configfile"
	"github.com/thinkthinking/cli/internal/core/output"
	"github.com/thinkthinking/cli/internal/core/zenmux"
)

// Only the public downloads and Codex validation subprocess are external.
// OpenAI restoration uses neither of them.
type Service struct {
	download func(context.Context, string) ([]byte, error)
	models   func(context.Context, ...string) ([]byte, error)
}

func NewService() *Service { return &Service{download: zenmux.DownloadPublic, models: debugModels} }

func configHome() (string, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		home = "~/.codex"
	}
	return configfile.AbsolutePath(home)
}

// Desktop and CLI share this file. Check it before taking locks (which create
// directories), contacting ZenMux, or trying to restore authentication.
func installedHome() (string, error) {
	home, err := configHome()
	if err != nil {
		return "", err
	}
	path := filepath.Join(home, "config.toml")
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "", output.Newf(output.CodeFileNotFound, "Codex configuration not found at %s; install and start Codex Desktop or Codex CLI, or check CODEX_HOME", path)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", output.Newf(output.CodeConfigError, "expected a regular Codex configuration file at %s", path)
	}
	return home, nil
}

func catalogIn(home string) string { return filepath.Join(home, "model-catalogs", "zenmux.json") }

type AuthOptions struct {
	FullAccessPreset bool
	AuthFile         string
}
type AuthResult struct {
	Provider   string         `json:"provider"`
	ConfigFile string         `json:"config_file"`
	Changed    bool           `json:"changed"`
	BackupFile string         `json:"backup_file,omitempty"`
	Auth       *RestoredAuth  `json:"auth,omitempty"`
	Catalog    *CatalogResult `json:"catalog,omitempty"`
}
type RestoredAuth struct {
	Source  string `json:"source_file"`
	Target  string `json:"target_file"`
	Backup  string `json:"backup_file,omitempty"`
	Changed bool   `json:"changed"`
}

func (s *Service) Auth(ctx context.Context, provider string, opts AuthOptions) (*AuthResult, error) {
	if provider != "zenmux" && provider != "openai" {
		return nil, output.New(output.CodeInvalidInput, "supported providers: zenmux and openai")
	}
	if opts.AuthFile != "" && provider != "openai" {
		return nil, output.New(output.CodeInvalidInput, "--auth-file is only valid when switching to openai")
	}
	if opts.FullAccessPreset && provider != "zenmux" {
		return nil, output.New(output.CodeInvalidInput, "--full-access-preset is only valid when switching to zenmux")
	}
	home, err := installedHome()
	if err != nil {
		return nil, err
	}
	catalog := catalogIn(home)
	config, err := configfile.ManagedPath(filepath.Join(home, "config.toml"))
	if err != nil {
		return nil, err
	}
	var authPath, source string
	if provider == "openai" {
		authPath, err = configfile.ManagedPath(filepath.Join(home, "auth.json"))
		if err != nil {
			return nil, err
		}
		source = opts.AuthFile
		if source == "" {
			source = filepath.Join(home, "auth.json.bck")
		}
		source, err = configfile.AbsolutePath(source)
		if err != nil {
			return nil, err
		}
		p, err := configfile.ManagedPath(source)
		if err != nil {
			return nil, err
		}
		if authPath == config || p == config {
			return nil, errors.New("authentication and configuration files must not point to the same target")
		}
	}
	prepare := func() (*AuthResult, []*configfile.Change, error) {
		before, err := os.ReadFile(config)
		if err != nil {
			return nil, nil, err
		}
		after, err := accountConfig(before, provider, catalog, opts.FullAccessPreset)
		if err != nil {
			return nil, nil, err
		}
		cfg := &configfile.Change{Path: config, Before: before, After: after}
		res := &AuthResult{Provider: provider, ConfigFile: config, Changed: cfg.Changed()}
		var changes []*configfile.Change
		if provider == "openai" {
			data, err := os.ReadFile(source)
			if os.IsNotExist(err) {
				return nil, nil, output.Newf(output.CodeFileNotFound, "OpenAI authentication backup not found at %s; provide a trusted backup with --auth-file", source)
			}
			if err != nil {
				return nil, nil, err
			}
			var obj map[string]json.RawMessage
			if json.Unmarshal(data, &obj) != nil || len(obj) == 0 {
				return nil, nil, errors.New("OpenAI authentication backup must be a nonempty JSON object; provider unchanged")
			}
			old, err := configfile.ReadOptional(authPath)
			if err != nil {
				return nil, nil, err
			}
			auth := &configfile.Change{Path: authPath, Before: old, After: data}
			changes = append(changes, auth)
			res.Auth = &RestoredAuth{Source: source, Target: authPath, Changed: auth.Changed()}
			res.Changed = res.Changed || auth.Changed()
		}
		return res, append(changes, cfg), nil
	}
	var refreshed *CatalogResult
	if provider == "zenmux" {
		// Validate the current config before replacing the catalog.
		if _, _, err := prepare(); err != nil {
			return nil, err
		}
		refreshed, err = s.refresh(ctx, catalog)
		if err != nil {
			return nil, err
		}
	}
	// Re-read under lock after the network round trip, even for a no-op switch.
	apply := func() (*AuthResult, error) {
		paths := []string{config}
		if authPath != "" {
			paths = append(paths, authPath)
		}
		unlock, err := configfile.Lock(paths...)
		if err != nil {
			return nil, err
		}
		defer unlock()
		res, changes, err := prepare()
		if err != nil {
			return nil, err
		}
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if err := configfile.Commit(changes, true); err != nil {
			return nil, err
		}
		res.BackupFile = changes[len(changes)-1].Backup
		res.Catalog = refreshed
		if res.Auth != nil {
			res.Auth.Backup = changes[0].Backup
		}
		return res, nil
	}
	res, err := apply()
	if err != nil && refreshed != nil {
		return nil, fmt.Errorf("catalog refreshed, but the account switch failed: %w", err)
	}
	return res, err
}

func (s *Service) Refresh(ctx context.Context, outputFile string) (*CatalogResult, error) {
	home, err := installedHome()
	if err != nil {
		return nil, err
	}
	if outputFile == "" {
		outputFile = catalogIn(home)
	} else {
		outputFile, err = configfile.AbsolutePath(outputFile)
		if err != nil {
			return nil, err
		}
		// A custom catalog destination must never overwrite the active account.
		target, err := configfile.ManagedPath(outputFile)
		if err != nil {
			return nil, err
		}
		for _, name := range []string{"config.toml", "auth.json", "auth.json.bck"} {
			p, err := configfile.ManagedPath(filepath.Join(home, name))
			if err != nil {
				return nil, err
			}
			if p == target {
				return nil, errors.New("the catalog must not overwrite a Codex account file")
			}
		}
	}
	return s.refresh(ctx, outputFile)
}
