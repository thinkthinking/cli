package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"time"

	"github.com/thinkthinking/cli/internal/core/configfile"
)

const (
	modelsURL       = "https://zenmux.ai/api/v1/models"
	capabilitiesURL = "https://zenmux.ai/models?sort=newest&supported_protocol=responses"
)

type limitedOutput struct{ buf bytes.Buffer }

func (b *limitedOutput) Write(data []byte) (int, error) {
	if len(data) > (16<<20)-b.buf.Len() {
		return 0, errors.New("Codex output exceeds 16 MiB")
	}
	return b.buf.Write(data)
}
func debugModels(ctx context.Context, args ...string) ([]byte, error) {
	bin := os.Getenv("CODEX_BIN")
	if bin == "" {
		bin = "codex"
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, append([]string{"debug", "models"}, args...)...)
	cmd.WaitDelay = time.Second
	var b limitedOutput
	cmd.Stdout = &b
	// Do not surface Codex stderr: invalid TOML diagnostics may quote secrets.
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("codex debug models failed; check CODEX_BIN, your Codex version and configuration: %w", err)
	}
	return b.buf.Bytes(), nil
}

type CatalogResult struct {
	Counts
	OutputFile  string    `json:"output_file"`
	RefreshedAt time.Time `json:"refreshed_at"`
}

// Desktop-only installations can use ZenMux's canonical model IDs. Only a
// missing executable is optional; errors from an installed CLI still matter.
func (s *Service) bundledModels(ctx context.Context) ([]nativeModel, error) {
	data, err := s.models(ctx, "--bundled")
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var bundled struct {
		Models []nativeModel `json:"models"`
	}
	if json.Unmarshal(data, &bundled) != nil || len(bundled.Models) == 0 {
		return nil, errors.New("invalid or empty built-in Codex catalog")
	}
	return bundled.Models, nil
}

func (s *Service) sources(ctx context.Context) ([]nativeModel, []byte, map[string]capability, error) {
	bundled, err := s.bundledModels(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	raw, err := s.download(ctx, modelsURL)
	if err != nil {
		return nil, nil, nil, err
	}
	page, err := s.download(ctx, capabilitiesURL)
	if err != nil {
		return nil, nil, nil, err
	}
	caps, err := parseCapabilities(page)
	return bundled, raw, caps, err
}

type Model struct {
	ID      string   `json:"id"`
	Name    string   `json:"display_name"`
	Context int64    `json:"context_length"`
	Input   []string `json:"input_modalities"`
}
type ModelList struct {
	ModelCount int     `json:"model_count"`
	Excluded   int     `json:"excluded"`
	Models     []Model `json:"models"`
}

// Models lists the picker entries refresh would write, without needing a
// Codex configuration or writing any file.
func (s *Service) Models(ctx context.Context) (*ModelList, error) {
	bundled, raw, caps, err := s.sources(ctx)
	if err != nil {
		return nil, err
	}
	catalog, counts, _, err := buildCatalog(raw, bundled, caps)
	if err != nil {
		return nil, err
	}
	res := &ModelList{ModelCount: counts.Selectable, Excluded: counts.Excluded}
	for _, m := range catalog.Models {
		if m.Visibility == "list" {
			res.Models = append(res.Models, Model{m.Slug, m.Display, m.Context, m.Input})
		}
	}
	return res, nil
}

func (s *Service) refresh(ctx context.Context, path string) (*CatalogResult, error) {
	unlock, err := configfile.Lock(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	bundled, raw, caps, err := s.sources(ctx)
	if err != nil {
		return nil, err
	}
	catalog, counts, excluded, err := buildCatalog(raw, bundled, caps)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(catalog)
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	staged, err := configfile.PrivateTemp(path, ".*.tmp", data)
	if err != nil {
		return nil, err
	}
	defer os.Remove(staged)
	if len(bundled) > 0 {
		if err := s.validateCatalog(ctx, staged, catalog); err != nil {
			return nil, err
		}
	}
	res := &CatalogResult{Counts: counts, OutputFile: path, RefreshedAt: time.Now().UTC()}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	source, err := json.Marshal(map[string]any{"refreshedAt": res.RefreshedAt, "modelsUrl": modelsURL, "capabilitiesUrl": capabilitiesURL, "raw": json.RawMessage(raw), "capabilities": caps, "counts": counts, "excluded": excluded})
	if err != nil {
		return nil, err
	}
	sourcePath := path + ".source.json"
	sourceTemp, err := configfile.PrivateTemp(sourcePath, ".*.tmp", append(source, '\n'))
	if err != nil {
		return nil, err
	}
	defer os.Remove(sourceTemp)
	if err := os.Rename(sourceTemp, sourcePath); err != nil {
		return nil, err
	}
	if err := os.Rename(staged, path); err != nil {
		return nil, fmt.Errorf("source snapshot updated, but writing the model catalog failed: %w", err)
	}
	return res, nil
}

func (s *Service) validateCatalog(ctx context.Context, staged string, catalog catalog) error {
	quoted, _ := json.Marshal(staged)
	checked, err := s.models(ctx, "-c", "model_catalog_json="+string(quoted))
	if err != nil {
		return err
	}
	var loaded struct {
		Models []nativeModel `json:"models"`
	}
	var got, want []string
	if json.Unmarshal(checked, &loaded) == nil {
		for _, m := range loaded.Models {
			got = append(got, m.Slug)
		}
	}
	for _, m := range catalog.Models {
		want = append(want, m.Slug)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return errors.New("Codex loaded a different catalog; the existing catalog was preserved")
	}
	return nil
}
