package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/thinkthinking/cli/internal/core/output"
)

// Only the public downloads and Codex validation subprocess are external.
// OpenAI restoration uses neither of them.
type Service struct {
	download func(context.Context, string) ([]byte, error)
	models   func(context.Context, ...string) ([]byte, error)
}

func NewService() *Service { return &Service{download: downloadPublic, models: debugModels} }

func codexHome() (string, error) {
	if p := os.Getenv("CODEX_HOME"); p != "" {
		return absolutePath(p)
	}
	p, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(p, ".codex"), nil
}

func catalogIn(home string) string { return filepath.Join(home, "model-catalogs", "zenmux.json") }

type AuthOptions struct {
	DryRun, FullAccessPreset bool
	AuthFile                 string
}
type AuthResult struct {
	Provider   string         `json:"provider"`
	ConfigFile string         `json:"config_file"`
	DryRun     bool           `json:"dry_run"`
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
	home, err := codexHome()
	if err != nil {
		return nil, err
	}
	catalog := catalogIn(home)
	config, err := managedPath(filepath.Join(home, "config.toml"))
	if err != nil {
		return nil, err
	}
	var authPath, source string
	if provider == "openai" {
		authPath, err = managedPath(filepath.Join(home, "auth.json"))
		if err != nil {
			return nil, err
		}
		source = opts.AuthFile
		if source == "" {
			source = filepath.Join(home, "auth.json.bck")
		}
		source, err = absolutePath(source)
		if err != nil {
			return nil, err
		}
		p, err := managedPath(source)
		if err != nil {
			return nil, err
		}
		if authPath == config || p == config {
			return nil, errors.New("authentication and configuration files must not point to the same target")
		}
	}
	prepare := func() (*AuthResult, []*change, error) {
		before, err := optionalFile(config)
		if err != nil {
			return nil, nil, err
		}
		after, err := accountConfig(before, provider, catalog, opts.FullAccessPreset)
		if err != nil {
			return nil, nil, err
		}
		cfg := &change{path: config, before: before, after: after}
		res := &AuthResult{Provider: provider, ConfigFile: config, DryRun: opts.DryRun, Changed: cfg.changed()}
		var changes []*change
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
			old, err := optionalFile(authPath)
			if err != nil {
				return nil, nil, err
			}
			auth := &change{path: authPath, before: old, after: data}
			changes = append(changes, auth)
			res.Auth = &RestoredAuth{Source: source, Target: authPath, Changed: auth.changed()}
			res.Changed = res.Changed || auth.changed()
		}
		return res, append(changes, cfg), nil
	}
	res, _, err := prepare()
	if err != nil {
		return nil, err
	}
	var refreshed *CatalogResult
	if provider == "zenmux" {
		refreshed, err = s.refresh(ctx, catalog, opts.DryRun)
		if err != nil {
			return nil, err
		}
		res.Catalog = refreshed
	}
	if opts.DryRun {
		return res, nil
	}
	// Re-read under lock after the network round trip, even for a no-op switch.
	apply := func() (*AuthResult, error) {
		paths := []string{config}
		if authPath != "" {
			paths = append(paths, authPath)
		}
		unlock, err := lockFiles(paths...)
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
		if err := commit(changes, true); err != nil {
			return nil, err
		}
		res.BackupFile = changes[len(changes)-1].backup
		res.Catalog = refreshed
		if res.Auth != nil {
			res.Auth.Backup = changes[0].backup
		}
		return res, nil
	}
	res, err = apply()
	if err != nil && refreshed != nil {
		return nil, fmt.Errorf("catalog refreshed, but the account switch failed: %w", err)
	}
	return res, err
}

func (s *Service) Refresh(ctx context.Context, outputFile string, dryRun bool) (*CatalogResult, error) {
	home, err := codexHome()
	if err != nil {
		return nil, err
	}
	if outputFile == "" {
		outputFile = catalogIn(home)
	} else {
		outputFile, err = absolutePath(outputFile)
		if err != nil {
			return nil, err
		}
		// A custom catalog destination must never overwrite the active account.
		target, err := managedPath(outputFile)
		if err != nil {
			return nil, err
		}
		for _, name := range []string{"config.toml", "auth.json", "auth.json.bck"} {
			p, err := managedPath(filepath.Join(home, name))
			if err != nil {
				return nil, err
			}
			if p == target {
				return nil, errors.New("the catalog must not overwrite a Codex account file")
			}
		}
	}
	return s.refresh(ctx, outputFile, dryRun)
}
