// Package dsh manages the ZenMux route in a DeepSeek Harness profile patch.
package dsh

import (
	"context"

	"github.com/thinkthinking/cli/internal/core/configfile"
	"github.com/thinkthinking/cli/internal/core/zenmux"
)

const DefaultPatch = "~/.dsh/profiles/desktop/cordis.patch.yml"

type Service struct {
	download func(context.Context, string) ([]byte, error)
}

func NewService() *Service { return &Service{download: zenmux.DownloadPublic} }

type Options struct {
	PatchFile  string
	ModelsOnly bool
}

type Result struct {
	Provider   string `json:"provider"`
	ConfigFile string `json:"config_file"`
	ModelsOnly bool   `json:"models_only"`
	ModelCount int    `json:"model_count"`
	Changed    bool   `json:"changed"`
	BackupFile string `json:"backup_file,omitempty"`
}

// Models lists what refresh would write, without reading or writing the patch.
func (s *Service) Models(ctx context.Context) (*zenmux.Catalog, error) {
	raw, err := s.download(ctx, zenmux.AnthropicModelsURL)
	if err != nil {
		return nil, err
	}
	models, err := parseModels(raw)
	if err != nil {
		return nil, err
	}
	res := &zenmux.Catalog{ModelCount: len(models), Models: make([]zenmux.AnthropicModel, len(models))}
	for i, m := range models {
		res.Models[i] = m.AnthropicModel
	}
	return res, nil
}

func (s *Service) Sync(ctx context.Context, opts Options) (*Result, error) {
	if opts.PatchFile == "" {
		opts.PatchFile = DefaultPatch
	}
	path, err := configfile.AbsolutePath(opts.PatchFile)
	if err != nil {
		return nil, err
	}
	path, err = configfile.ManagedPath(path)
	if err != nil {
		return nil, err
	}
	before, err := configfile.ReadOptional(path)
	if err != nil {
		return nil, err
	}
	patch, err := parsePatch(before, opts.ModelsOnly)
	if err != nil {
		return nil, err
	}
	raw, err := s.download(ctx, zenmux.AnthropicModelsURL)
	if err != nil {
		return nil, err
	}
	models, err := parseModels(raw)
	if err != nil {
		return nil, err
	}
	after, err := patch.render(models)
	if err != nil {
		return nil, err
	}
	change := &configfile.Change{Path: path, Before: before, After: after}
	res := &Result{Provider: "zenmux", ConfigFile: path, ModelsOnly: opts.ModelsOnly,
		ModelCount: len(models), Changed: change.Changed()}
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
	// Commit rechecks the bytes read before the download, including external edits.
	if err := configfile.Commit([]*configfile.Change{change}, true); err != nil {
		return nil, err
	}
	res.BackupFile = change.Backup
	return res, nil
}
