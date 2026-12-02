package showfile

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ErrCancelled is returned when the user dismisses a file dialog.
var ErrCancelled = errors.New("cancelled by user")

const filterName = "LumenOS Show (*.lshow)"
const filterPattern = "*" + Extension

func currentWindow(app *application.App) application.Window {
	if app == nil {
		return nil
	}
	return app.Window.Current()
}

// PromptOpen shows a native "open" dialog filtered to .lshow files, starting
// in dir (if not empty).
func PromptOpen(app *application.App, dir string) (string, error) {
	if app == nil {
		return "", errors.New("application not running")
	}
	dlg := app.Dialog.OpenFile().
		SetTitle("Open Show").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter(filterName, filterPattern)
	if dir != "" {
		dlg.SetDirectory(dir)
	}
	if w := currentWindow(app); w != nil {
		dlg.AttachToWindow(w)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", ErrCancelled
	}
	return path, nil
}

// PromptSave shows a native "save" dialog filtered to .lshow files. The
// returned path always carries the .lshow extension. The dialog starts in dir
// (if not empty).
func PromptSave(app *application.App, defaultName, dir string) (string, error) {
	if app == nil {
		return "", errors.New("application not running")
	}
	if defaultName == "" {
		defaultName = "Untitled"
	}
	dlg := app.Dialog.SaveFile().
		SetMessage("Save Show").
		SetFilename(WithExtension(defaultName)).
		CanCreateDirectories(true).
		AddFilter(filterName, filterPattern)
	if dir != "" {
		dlg.SetDirectory(dir)
	}
	if w := currentWindow(app); w != nil {
		dlg.AttachToWindow(w)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", ErrCancelled
	}
	return WithExtension(path), nil
}
