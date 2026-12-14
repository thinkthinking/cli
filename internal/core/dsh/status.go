package dsh

import (
	"errors"
	"os"
	"strings"

	"github.com/thinkthinking/cli/internal/core/configfile"
	"gopkg.in/yaml.v3"
)

type Status struct {
	ConfigFile       string `json:"config_file"`
	ConfigState      string `json:"config_state"`
	ZenMuxConfigured bool   `json:"zenmux_configured"`
	ZenMuxKeyPresent bool   `json:"zenmux_key_present"`
	ModelsState      string `json:"models_state,omitempty"`
	ModelCount       *int   `json:"model_count,omitempty"`
}

// Status inspects the profile patch without interpreting !!js nodes or
// contacting ZenMux. It does not claim the live Harness has loaded this patch.
func (s *Service) Status(path string) (Status, error) {
	path, err := configfile.AbsolutePath(path)
	if err != nil {
		return Status{}, err
	}
	data, state := configfile.ReadForStatus(path, 16<<20)
	r := Status{ConfigFile: path, ConfigState: state, ZenMuxKeyPresent: strings.TrimSpace(os.Getenv("ZENMUX_API_KEY")) != ""}
	if state != "present" {
		return r, nil
	}
	r.ConfigState = "readable"
	p, err := parsePatch(data, true)
	if errors.Is(err, missingRoute) {
		return r, nil
	}
	if err != nil {
		r.ConfigState = "invalid"
		return r, nil
	}
	r.ZenMuxConfigured = true
	m := field(p.route, "models")
	switch {
	case m == nil:
		r.ModelsState = "missing"
	case m.Kind != yaml.SequenceNode || m.ShortTag() != "!!seq":
		r.ModelsState = "not_a_list"
	default:
		n := len(m.Content)
		r.ModelCount = &n
		r.ModelsState = "readable"
	}
	return r, nil
}
