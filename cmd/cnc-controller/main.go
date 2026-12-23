package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/cumminsd/cnc-controller/frontend"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/profile"
	"github.com/cumminsd/cnc-controller/internal/server"
	"github.com/cumminsd/cnc-controller/internal/version"
	"github.com/wailsapp/wails/v3/pkg/application"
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

	configDir, err := os.UserConfigDir()
	if err != nil {
		log.Fatalf("failed to resolve user config dir: %v", err)
	}
	profiles, err := profile.NewFileStore(filepath.Join(configDir, "cnc-controller", "profiles.json"))
	if err != nil {
		log.Fatalf("failed to initialize machine profile store: %v", err)
	}

	srv, err := server.New(server.Config{
		Addr:       *addr,
		Version:    ver,
		Assets:     assets,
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

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  fmt.Sprintf("CNC Controller (%s)", ver),
		Width:  1280,
		Height: 800,
	})

	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "application error: %v\n", err)
		os.Exit(1)
	}
}
