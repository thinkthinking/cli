package configfile

import (
	"io"
	"os"
)

// Inspect returns a stable state, without returning data or parser errors that
// might include secrets. It follows user-managed config symlinks.
func Inspect(path string) string {
	info, err := os.Stat(path)
	switch {
	case os.IsNotExist(err):
		return "missing"
	case err != nil:
		return "unreadable"
	case !info.Mode().IsRegular():
		return "invalid"
	default:
		return "present"
	}
}

func ReadForStatus(path string, limit int64) ([]byte, string) {
	if state := Inspect(path); state != "present" {
		return nil, state
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "unreadable"
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, "unreadable"
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, "unreadable"
	}
	if int64(len(data)) > limit {
		return nil, "too_large"
	}
	return data, "present"
}
