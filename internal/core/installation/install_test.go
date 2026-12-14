package installation

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUninstallOnlyRunningBinary(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("native uninstall supported only on macOS and Linux")
	}
	dir := t.TempDir()
	binary, config := filepath.Join(dir, "thinkthinking"), filepath.Join(dir, "config.yaml")
	for _, p := range []string{binary, config} {
		if err := os.WriteFile(p, []byte("leave unrelated files alone"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := Uninstall(binary, false); err != nil || got.Status != "preview" {
		t.Fatalf("uninstall preview = %+v, %v", got, err)
	}
	if got, err := Uninstall(binary, true); err != nil || got.Status != "uninstalled" {
		t.Fatalf("uninstall apply = %+v, %v", got, err)
	}
	if _, err := os.Stat(binary); !os.IsNotExist(err) {
		t.Fatalf("binary should be gone: %v", err)
	}
	if _, err := os.Stat(config); err != nil {
		t.Fatalf("configuration was touched: %v", err)
	}
}

func TestUninstallManagedPackage(t *testing.T) {
	base := filepath.Join(t.TempDir(), "node_modules", "@thinkthinking")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "thinkthinking")
	if err := os.WriteFile(path, []byte("managed"), 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := Uninstall(path, false); err != nil || got.Channel != "npm" || got.Status != "managed" {
		t.Fatalf("managed preview = %+v, %v", got, err)
	}
	if _, err := Uninstall(path, true); err == nil {
		t.Fatal("managed binary removal must be refused")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("managed binary no longer exists: %v", err)
	}
}
