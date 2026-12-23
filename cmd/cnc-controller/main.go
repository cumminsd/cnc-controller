package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/cumminsd/cnc-controller/frontend"
	"github.com/cumminsd/cnc-controller/internal/config"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/profile"
	"github.com/cumminsd/cnc-controller/internal/server"
	"github.com/cumminsd/cnc-controller/internal/version"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func main() {
	headless := flag.Bool("headless", false, "run HTTP/WebSocket server only without a desktop window")
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP/WebSocket listen address")
	flag.Parse()

	ver, err := version.Current()
	if err != nil {
		log.Fatalf("startup failed: %v", err)
	}

	assets, err := frontend.DistFS()
	if err != nil {
		log.Fatalf("failed to load embedded frontend assets: %v", err)
	}

	settingsPath, err := config.UserConfigPath("settings.json")
	if err != nil {
		log.Fatalf("failed to resolve settings path: %v", err)
	}
	settingsStore, err := config.NewStore(settingsPath)
	if err != nil {
		log.Fatalf("failed to initialize settings store: %v", err)
	}

	profilesPath, err := config.UserConfigPath("profiles.json")
	if err != nil {
		log.Fatalf("failed to resolve profiles path: %v", err)
	}
	profiles, err := profile.NewFileStore(profilesPath)
	if err != nil {
		log.Fatalf("failed to initialize machine profile store: %v", err)
	}

	srv, err := server.New(server.Config{
		Addr:       *addr,
		Version:    ver,
		Assets:     assets,
		Settings:   settingsStore,
		Profiles:   profiles,
		ListPorts:  controller.ListSerialPorts,
		DialSerial: controller.OpenSerial,
		DialTCP:    controller.OpenTCP,
	})
	if err != nil {
		log.Fatalf("failed to initialize server: %v", err)
	}

	if *headless {
		log.Printf("cnc-controller %s listening in headless mode on http://%s", ver, *addr)
		if err := srv.ListenAndServe(); err != nil {
			log.Fatalf("server exited: %v", err)
		}
		return
	}

	app := application.New(application.Options{
		Name:        "CNC Controller",
		Description: fmt.Sprintf("All-in-one CNC CAM, 3D Simulator, and GRBL/grblHAL Controller (%s)", ver),
		Assets: application.AssetOptions{
			Handler: srv.Handler(),
		},
	})

	curSettings := settingsStore.Get()
	winOpts := application.WebviewWindowOptions{
		Title:  fmt.Sprintf("CNC Controller (%s)", ver),
		Width:  curSettings.Window.Width,
		Height: curSettings.Window.Height,
	}
	if curSettings.Window.HasPosition {
		winOpts.InitialPosition = application.WindowXY
		winOpts.X = curSettings.Window.X
		winOpts.Y = curSettings.Window.Y
	}
	win := app.Window.NewWithOptions(winOpts)

	saveGeometry := func() {
		w, h := win.Size()
		x, y := win.Position()
		if w < 640 || h < 480 {
			return
		}
		next := settingsStore.Get()
		next.Window = config.WindowGeometry{
			Width:       w,
			Height:      h,
			X:           x,
			Y:           y,
			HasPosition: true,
		}
		_ = settingsStore.Update(next)
	}

	win.OnWindowEvent(events.Common.WindowDidResize, func(_ *application.WindowEvent) { saveGeometry() })
	win.OnWindowEvent(events.Common.WindowDidMove, func(_ *application.WindowEvent) { saveGeometry() })
	win.OnWindowEvent(events.Common.WindowClosing, func(_ *application.WindowEvent) { saveGeometry() })

	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "application error: %v\n", err)
		os.Exit(1)
	}
}
