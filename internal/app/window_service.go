package app

import (
	"errors"
	"log"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// StageWindowName is the Wails name of the detached 3D window.
const StageWindowName = "stage3d"

// StageWindowURL loads the frontend in stage-only mode.
const StageWindowURL = "/?window=stage"

// StageWindowState tells all windows whether the 3D view is detached.
type StageWindowState struct {
	Open bool `json:"open"`
}

// WindowService pops the 3D stage out into its own OS window (e.g. on a
// second monitor) and docks it back. While it is open the main window hides
// its embedded 3D canvas, so the scene is rendered only once.
type WindowService struct {
	c *Console

	mu  sync.Mutex
	win *application.WebviewWindow
}

// NewWindowService creates the service.
func NewWindowService(c *Console) *WindowService { return &WindowService{c: c} }

// GetStageWindow returns whether the 3D window is open.
func (s *WindowService) GetStageWindow() StageWindowState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return StageWindowState{Open: s.win != nil}
}

// OpenStageWindow detaches the 3D view into its own window (or focuses it).
func (s *WindowService) OpenStageWindow() (StageWindowState, error) {
	app := application.Get()
	if app == nil {
		return StageWindowState{}, errors.New("application not running")
	}
	s.mu.Lock()
	if w := s.win; w != nil {
		s.mu.Unlock()
		w.Show()
		w.Focus()
		return StageWindowState{Open: true}, nil
	}
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             StageWindowName,
		Title:            "LumenOS — Stage 3D",
		Width:            1280,
		Height:           800,
		MinWidth:         480,
		MinHeight:        320,
		BackgroundColour: application.NewRGB(5, 6, 8),
		URL:              StageWindowURL,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 38,
			Backdrop:                application.MacBackdropNormal,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})
	s.win = w
	s.mu.Unlock()

	// Closing the window (title bar button or CloseStageWindow) docks the
	// view back into the main window.
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		s.mu.Lock()
		docked := s.win == w
		if docked {
			s.win = nil
		}
		s.mu.Unlock()
		if docked {
			log.Print("stage window closed: 3D view docked")
			s.c.emitEvent(EventStageWindow, StageWindowState{Open: false})
		}
	})
	w.Show()
	log.Print("stage window opened")
	st := StageWindowState{Open: true}
	s.c.emitEvent(EventStageWindow, st)
	return st, nil
}

// CloseStageWindow closes the 3D window, docking the view back.
func (s *WindowService) CloseStageWindow() StageWindowState {
	s.mu.Lock()
	w := s.win
	s.mu.Unlock()
	if w != nil {
		w.Close()
	}
	return StageWindowState{Open: false}
}
