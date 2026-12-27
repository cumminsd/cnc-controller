package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/cumminsd/cnc-controller/frontend"
	"github.com/cumminsd/cnc-controller/internal/config"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/macro"
	"github.com/cumminsd/cnc-controller/internal/profile"
	"github.com/cumminsd/cnc-controller/internal/server"
	"github.com/cumminsd/cnc-controller/internal/stats"
	"github.com/cumminsd/cnc-controller/internal/tool"
	"github.com/cumminsd/cnc-controller/internal/updater"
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

	toolsPath, err := config.UserConfigPath("tools.json")
	if err != nil {
		log.Fatalf("failed to resolve tools path: %v", err)
	}
	toolsStore, err := tool.NewFileStore(toolsPath)
	if err != nil {
		log.Fatalf("failed to initialize tool library store: %v", err)
	}

	macrosPath, err := config.UserConfigPath("macros.json")
	if err != nil {
		log.Fatalf("failed to resolve macros path: %v", err)
	}
	macrosStore, err := macro.NewFileStore(macrosPath)
	if err != nil {
		log.Fatalf("failed to initialize macro store: %v", err)
	}
	statsPath, err := config.UserConfigPath("stats.json")
	if err != nil {
		log.Fatalf("failed to resolve stats path: %v", err)
	}
	statsStore, err := stats.NewFileStore(statsPath)
	if err != nil {
		log.Fatalf("failed to initialize stats store: %v", err)
	}

	var (
		srv *server.Server
		app *application.App
	)
	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	up, err := updater.New(updater.Config{
		Repo:          "cumminsd/cnc-controller",
		CurrentVer:    ver,
		GOOS:          runtime.GOOS,
		GOARCH:        runtime.GOARCH,
		Executable:    exePath,
		HTTP:          &http.Client{Timeout: 30 * time.Second},
		MachineActive: func() bool { return srv != nil && srv.IsMachineActive() },
	})
	if err != nil {
		log.Fatalf("failed to initialize OTA updater: %v", err)
	}

	srv, err = server.New(server.Config{
		Addr:       *addr,
		Version:    ver,
		Assets:     assets,
		Settings:   settingsStore,
		Profiles:   profiles,
		Tools:      toolsStore,
		Macros:     macrosStore,
		Stats:      statsStore,
		Updater:    up,
		ListPorts:  controller.ListSerialPorts,
		DialSerial: controller.OpenSerial,
		DialTCP:    controller.OpenTCP,
		OpenFileDialog: func(opts server.OpenFileOptions) (string, error) {
			if app == nil {
				return "", fmt.Errorf("desktop dialog not initialized")
			}
			filters := make([]application.FileFilter, 0, len(opts.Filters))
			for _, f := range opts.Filters {
				filters = append(filters, application.FileFilter{DisplayName: f.DisplayName, Pattern: f.Pattern})
			}
			return app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
				Title:          opts.Title,
				Directory:      opts.Directory,
				Filters:        filters,
				CanChooseFiles: true,
			}).PromptForSingleSelection()
		},
		SaveFileDialog: func(opts server.SaveFileOptions) (string, error) {
			if app == nil {
				return "", fmt.Errorf("desktop dialog not initialized")
			}
			filters := make([]application.FileFilter, 0, len(opts.Filters))
			for _, f := range opts.Filters {
				filters = append(filters, application.FileFilter{DisplayName: f.DisplayName, Pattern: f.Pattern})
			}
			return app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
				Title:                opts.Title,
				Directory:            opts.Directory,
				Filename:             opts.DefaultFilename,
				Filters:              filters,
				CanCreateDirectories: true,
			}).PromptForSingleSelection()
		},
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

	// Also run the HTTP + WebSocket server in desktop mode so Wails WebView
	// and auxiliary browser panels can connect to /ws reliably.
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			log.Printf("http/ws server exited: %v", err)
		}
	}()

	app = application.New(application.Options{
		Name:        "CNC Controller",
		Description: fmt.Sprintf("All-in-one CNC CAM, 3D Simulator, and GRBL/grblHAL Controller (%s)", ver),
		Assets: application.AssetOptions{
			Handler: srv.Handler(),
		},
	})

	curSettings := settingsStore.Get()
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           fmt.Sprintf("CNC Controller (%s)", ver),
		Width:           curSettings.Window.Width,
		Height:          curSettings.Window.Height,
		MinWidth:        640,
		MinHeight:       480,
		InitialPosition: application.WindowCentered,
	})

	win.OnWindowEvent(events.Common.WindowClosing, func(_ *application.WindowEvent) {
		w, h := win.Size()
		if w >= 640 && h >= 480 {
			next := settingsStore.Get()
			next.Window.Width = w
			next.Window.Height = h
			next.Window.HasPosition = false
			_ = settingsStore.Update(next)
		}
	})

	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "application error: %v\n", err)
		os.Exit(1)
	}
}
