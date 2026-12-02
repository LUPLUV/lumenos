package app

import (
	"errors"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"lumenos/internal/showfile"
)

// ShowService handles creating, opening and saving .lshow files.
type ShowService struct {
	c *Console

	// allowClose is set once the user confirmed closing (saved or discarded),
	// so the close guard lets the next close request through.
	allowClose atomic.Bool
}

// NewShowService creates the service.
func NewShowService(c *Console) *ShowService { return &ShowService{c: c} }

// GetInfo returns a summary of the open show.
func (s *ShowService) GetInfo() ShowInfo {
	return s.c.Info()
}

// NewShow discards the current show and starts an empty one.
func (s *ShowService) NewShow() (ShowInfo, error) {
	err := s.c.NewShow()
	return s.c.Info(), err
}

// OpenShow shows a native open dialog. Returns nil if cancelled.
func (s *ShowService) OpenShow() (*ShowInfo, error) {
	path, err := showfile.PromptOpen(application.Get(), s.c.dialogDir())
	if errors.Is(err, showfile.ErrCancelled) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.OpenShowPath(path)
}

// OpenShowPath opens a show from a path.
func (s *ShowService) OpenShowPath(path string) (*ShowInfo, error) {
	err := s.c.LoadShow(path)
	info := s.c.Info()
	return &info, err
}

// SaveShow saves to the current path, prompting for one if the show is new.
// Returns nil if the dialog was cancelled.
func (s *ShowService) SaveShow() (*ShowInfo, error) {
	if s.c.Info().Path == "" {
		return s.SaveShowAs()
	}
	if err := s.c.SaveShow(""); err != nil {
		return nil, err
	}
	info := s.c.Info()
	return &info, nil
}

// SaveShowAs prompts for a path and saves. Returns nil if cancelled.
func (s *ShowService) SaveShowAs() (*ShowInfo, error) {
	path, err := showfile.PromptSave(application.Get(), s.c.Info().Name, s.c.dialogDir())
	if errors.Is(err, showfile.ErrCancelled) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.c.SaveShow(path); err != nil {
		return nil, err
	}
	info := s.c.Info()
	return &info, nil
}

// RenameShow sets the show's display name.
func (s *ShowService) RenameShow(name string) ShowInfo {
	s.c.mu.Lock()
	s.c.show.Name = name
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return s.c.Info()
}

// GuardWindowClose intercepts the window's close button: when the show has
// unsaved changes the close is cancelled and the frontend is asked to confirm
// via EventCloseRequested. The frontend then calls ConfirmClose.
//
// These are package functions rather than methods so they are not exposed as
// frontend bindings.
func GuardWindowClose(s *ShowService, w *application.WebviewWindow) {
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !s.shouldBlockClose() {
			return
		}
		e.Cancel()
		w.Focus()
	})
}

// QuitGuard returns a function for application.Options.ShouldQuit that holds
// back quitting (e.g. Cmd+Q on macOS) while there are unsaved changes.
func QuitGuard(s *ShowService) func() bool {
	return func() bool { return !s.shouldBlockClose() }
}

// shouldBlockClose reports whether a close must be held back for
// confirmation, and if so notifies the frontend.
func (s *ShowService) shouldBlockClose() bool {
	if s.allowClose.Load() || !s.c.Info().Dirty {
		return false
	}
	s.c.emitEvent(EventCloseRequested, s.c.Info())
	return true
}

// ConfirmClose closes the application without asking again. Called by the
// frontend after the user chose to save or discard the unsaved changes.
func (s *ShowService) ConfirmClose() {
	s.allowClose.Store(true)
	if app := application.Get(); app != nil {
		app.Quit()
	}
}
