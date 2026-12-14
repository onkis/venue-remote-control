package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeEnv(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadReadsDotEnv(t *testing.T) {
	t.Setenv("VENUE_VNC_ADDR", "")
	t.Setenv("VENUE_VNC_PASSWORD", "")
	path := writeEnv(t, "# console\nVENUE_VNC_ADDR=192.168.111.190:5900\nVENUE_VNC_PASSWORD=hunter2\n")

	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "192.168.111.190:5900" || c.Password != "hunter2" {
		t.Errorf("got addr %q password %q", c.Addr, c.Password)
	}
}

func TestEnvironmentOverridesDotEnv(t *testing.T) {
	t.Setenv("VENUE_VNC_ADDR", "10.0.0.1:5900")
	t.Setenv("VENUE_VNC_PASSWORD", "")
	path := writeEnv(t, "VENUE_VNC_ADDR=192.168.111.190:5900\nVENUE_VNC_PASSWORD=hunter2\n")

	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "10.0.0.1:5900" {
		t.Errorf("Addr = %q, want the environment value 10.0.0.1:5900", c.Addr)
	}
}

func TestLoadWithoutDotEnvUsesEnvironment(t *testing.T) {
	t.Setenv("VENUE_VNC_ADDR", "10.0.0.1:5900")
	t.Setenv("VENUE_VNC_PASSWORD", "pw")
	c, err := Load(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil {
		t.Fatalf("Load without .env: %v", err)
	}
	if c.Addr != "10.0.0.1:5900" || c.Password != "pw" {
		t.Errorf("got addr %q password %q", c.Addr, c.Password)
	}
}

func TestLoadRequiresAddress(t *testing.T) {
	t.Setenv("VENUE_VNC_ADDR", "")
	t.Setenv("VENUE_VNC_PASSWORD", "pw")
	if _, err := Load(filepath.Join(t.TempDir(), "missing.env")); err == nil {
		t.Fatal("Load succeeded without VENUE_VNC_ADDR")
	}
}

func TestLoadDefaultsVersion(t *testing.T) {
	t.Setenv("VENUE_VNC_ADDR", "10.0.0.1:5900")
	t.Setenv("VENUE_VERSION", "")
	c, err := Load(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != "3.1.1.286" {
		t.Errorf("Version = %q, want 3.1.1.286", c.Version)
	}
}

func TestLoadReadsBindInterface(t *testing.T) {
	t.Setenv("VENUE_VNC_ADDR", "")
	t.Setenv("VENUE_VNC_BIND", "")
	path := writeEnv(t, "VENUE_VNC_ADDR=192.168.111.190:5900\nVENUE_VNC_BIND=en0\n")

	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Bind != "en0" {
		t.Errorf("Bind = %q, want en0", c.Bind)
	}
}
