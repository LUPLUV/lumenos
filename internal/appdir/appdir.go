// Package appdir locates LumenOS's per-user data folder:
//
//	~/lumenos/
//	  projects/   show files (.lshow); default location of the open/save dialogs
//	  fixtures/   imported fixture types, loaded at startup
//
// The LUMENOS_HOME environment variable overrides the root (for tests,
// portable installs or development).
package appdir

import (
	"fmt"
	"os"
	"path/filepath"
)

// EnvHome overrides the data folder location when set.
const EnvHome = "LUMENOS_HOME"

// Dirs holds the absolute paths of the data folder and its subfolders.
type Dirs struct {
	Root       string
	Projects   string
	Fixtures   string
	Audio      string
	AISettings string
}

// At returns the folder layout under root without touching the disk.
func At(root string) Dirs {
	return Dirs{
		Root:       root,
		Projects:   filepath.Join(root, "projects"),
		Fixtures:   filepath.Join(root, "fixtures"),
		Audio:      filepath.Join(root, "audio"),
		AISettings: filepath.Join(root, "ai_settings.json"),
	}
}

// Default returns the layout under $LUMENOS_HOME, or ~/lumenos.
func Default() (Dirs, error) {
	if root := os.Getenv(EnvHome); root != "" {
		abs, err := filepath.Abs(root)
		if err != nil {
			return Dirs{}, fmt.Errorf("appdir: %w", err)
		}
		return At(abs), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Dirs{}, fmt.Errorf("appdir: cannot find the user folder: %w", err)
	}
	return At(filepath.Join(home, "lumenos")), nil
}

// Ensure creates the data folder and all subfolders if they are missing.
func (d Dirs) Ensure() error {
	for _, dir := range []string{d.Root, d.Projects, d.Fixtures, d.Audio} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("appdir: %w", err)
		}
	}
	return nil
}
