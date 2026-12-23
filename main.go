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
		Title:       "muon",
		Width:       520,
		Height:      300,
		AssetServer: &assetserver.Options{Assets: assets},
		OnStartup:   app.startup,
		OnShutdown:  app.shutdown,
		Bind:        []any{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
