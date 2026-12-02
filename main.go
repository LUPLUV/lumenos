package main

import (
	"embed"
	"flag"
	"fmt"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"lumenos/internal/app"
	"lumenos/internal/appdir"
	"lumenos/internal/engine"
	"lumenos/internal/output"
	"lumenos/internal/programmer"
	"lumenos/internal/timeline"
)

// The built frontend (frontend/dist) is embedded into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Typed custom events: the binding generator emits TypeScript types for these.
	application.RegisterEvent[engine.Frame](app.EventFrame)
	application.RegisterEvent[app.ShowInfo](app.EventShowChanged)
	application.RegisterEvent[[]output.OutputStatus](app.EventOutputsStatus)
	application.RegisterEvent[app.ShowInfo](app.EventCloseRequested)
	application.RegisterEvent[programmer.State](app.EventProgrammer)
	application.RegisterEvent[[]int](app.EventSelection)
	application.RegisterEvent[timeline.Transport](app.EventTransport)
	application.RegisterEvent[app.TempoInfo](app.EventTempo)
	application.RegisterEvent[app.StageWindowState](app.EventStageWindow)
	application.RegisterEvent[app.AIProgress](app.EventAIProgress)
}

func main() {
	stageWindow := flag.Bool("stage-window", false, "open the 3D stage in its own window at start (e.g. on a second monitor)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: lumenos [--stage-window] [show.lshow]\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	console := app.NewConsole()
	setupDataDirs(console)
	if path := flag.Arg(0); path != "" {
		if err := console.LoadShow(path); err != nil {
			log.Printf("open %s: %v", path, err)
		}
	}
	showService := app.NewShowService(console)
	windowService := app.NewWindowService(console)

	wailsApp := application.New(application.Options{
		Name:        "LumenOS",
		Description: "Professional lighting control console",
		Services: []application.Service{
			application.NewService(app.NewEngineService(console)),
			application.NewService(app.NewPatchService(console)),
			application.NewService(app.NewOutputService(console)),
			application.NewService(showService),
			application.NewService(app.NewProgrammerService(console)),
			application.NewService(app.NewPresetService(console)),
			application.NewService(app.NewTempoService(console)),
			application.NewService(app.NewTimelineService(console)),
			application.NewService(app.NewAIService(console)),
			application.NewService(windowService),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: app.AudioMiddleware(),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// Hold back quitting while the show has unsaved changes.
		ShouldQuit: app.QuitGuard(showService),
	})

	mainWindow := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "LumenOS",
		Width:            1440,
		Height:           900,
		MinWidth:         1024,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(9, 10, 12),
		URL:              "/",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 38,
			Backdrop:                application.MacBackdropNormal,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})

	// Ask to save / discard / cancel when closing with unsaved changes.
	app.GuardWindowClose(showService, mainWindow)
	// Closing the console closes the whole application, including a
	// detached 3D window (which would otherwise keep it alive).
	mainWindow.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		wailsApp.Quit()
	})
	if *stageWindow {
		wailsApp.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			if _, err := windowService.OpenStageWindow(); err != nil {
				log.Printf("stage window: %v", err)
			}
		})
	}

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

// setupDataDirs creates ~/lumenos (projects/, fixtures/) and points the
// console at it. Problems are logged; the app still runs without it.
func setupDataDirs(console *app.Console) {
	dirs, err := appdir.Default()
	if err == nil {
		err = dirs.Ensure()
	}
	if err != nil {
		log.Printf("data folder unavailable, imported fixtures will not be kept: %v", err)
		return
	}
	if err := console.UseDataDirs(dirs); err != nil {
		log.Printf("fixture library (%s): %v", dirs.Fixtures, err)
	}
}
