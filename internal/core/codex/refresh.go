package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
		bin = os.Getenv("DINGTALK_CODEX_BIN")
	}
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
	DryRun      bool      `json:"dry_run"`
}

func (s *Service) refresh(ctx context.Context, path string, dryRun bool) (*CatalogResult, error) {
	// Even dry-run runs the real loader, but never creates CODEX_HOME or a
	// production catalog/snapshot/lock just to stage its own candidate file.
	dir := filepath.Dir(path)
	if dryRun {
		dir = os.TempDir()
	} else {
		unlock, err := configfile.Lock(path)
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	bundled, err := s.models(ctx, "--bundled")
	if err != nil {
		return nil, err
	}
	raw, err := s.download(ctx, modelsURL)
	if err != nil {
		return nil, err
	}
	page, err := s.download(ctx, capabilitiesURL)
	if err != nil {
		return nil, err
	}
	caps, err := parseCapabilities(page)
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
	staged, err := configfile.PrivateTemp(filepath.Join(dir, filepath.Base(path)), ".*.tmp", data)
	if err != nil {
		return nil, err
	}
	defer os.Remove(staged)
	quoted, _ := json.Marshal(staged)
	checked, err := s.models(ctx, "-c", "model_catalog_json="+string(quoted))
	if err != nil {
		return nil, err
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
		return nil, errors.New("Codex loaded a different catalog; the existing catalog was preserved")
	}
	res := &CatalogResult{Counts: counts, OutputFile: path, RefreshedAt: time.Now().UTC(), DryRun: dryRun}
	if dryRun {
		return res, nil
	}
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
