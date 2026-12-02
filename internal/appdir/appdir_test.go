package appdir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultHonoursEnvAndEnsureCreatesFolders(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	t.Setenv(EnvHome, root)
	d, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if d.Root != root || d.Projects != filepath.Join(root, "projects") || d.Fixtures != filepath.Join(root, "fixtures") ||
		d.Audio != filepath.Join(root, "audio") || d.AISettings != filepath.Join(root, "ai_settings.json") {
		t.Fatalf("dirs = %+v", d)
	}
	if err := d.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{d.Root, d.Projects, d.Fixtures, d.Audio} {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			t.Errorf("%s not created: %v", dir, err)
		}
	}
}

func TestDefaultUsesHomeFolder(t *testing.T) {
	t.Setenv(EnvHome, "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	d, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if d.Root != filepath.Join(home, "lumenos") {
		t.Errorf("root = %s", d.Root)
	}
}
