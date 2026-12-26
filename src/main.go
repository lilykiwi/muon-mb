// muon: a small music player
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// bakes the frontend folder into the exe
//
//go:embed all:frontend
var assets embed.FS

func main() {
	app := &App{}
	err := wails.Run(&options.App{
		Title:     "muon",
		Width:     1100,
		Height:    720,
		MinWidth:  900,
		MinHeight: 560,
		// muon draws its own title bar
		Frameless: true,
		// painted while the page catches up on resize, matches the css #1e1a24
		BackgroundColour: &options.RGBA{R: 0x1e, G: 0x1a, B: 0x24, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets, Handler: app.covers()},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind:             []any{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
