package main

import (
	"context"
	"log"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/linvva/cf-node-bench/internal/storage"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

func main() {
	updater.HandleHelperMode()
	dataDir, err := storage.DefaultDir()
	if err != nil {
		log.Fatal(err)
	}
	if err := runDesktop(dataDir); err != nil {
		log.Fatal(err)
	}
}

func runDesktop(dataDir string) error {
	store, err := storage.Open(filepath.Join(dataDir, "data.json"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app := NewApp(store)
	app.ctx = ctx
	screen := newDesktop(app)
	mygo.App.SetName("CF Node Bench")
	app.configureUpdater(mygo.App.Quit)
	mygo.App.OnWindowAllClosed(mygo.App.Quit)
	mygo.App.OnQuit(cancel)
	mygo.App.WhenReady(screen.open)
	return mygo.App.Run()
}
