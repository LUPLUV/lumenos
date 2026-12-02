// This file is only a template for the iOS overlay build. It is excluded from
// regular builds so that `go build ./...` does not treat build/ios as a
// standalone main package without a main function.

//go:build ignore

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// modifyOptionsForIOS is a no-op on non-iOS platforms
func modifyOptionsForIOS(opts *application.Options) {
	// No modifications needed for non-iOS platforms
}