package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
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
	ringHandler := server.NewLogRingHandler(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}), 150)
	logger := slog.New(ringHandler)
	slog.SetDefault(logger)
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
		srv          *server.Server
		app          *application.App
		forceClosing atomic.Bool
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
		Logger:     logger,
		LogRing:    ringHandler,
		QuitApp: func() {
			forceClosing.Store(true)
			if app != nil {
				app.Quit()
			}
		},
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

	sigCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	mode := "desktop"
	if *headless {
		mode = "headless"
	}
	logger.Info("cnc-controller starting",
		"version", ver,
		"mode", mode,
		"addr", *addr,
		"goos", runtime.GOOS,
		"goarch", runtime.GOARCH,
		"configDir", filepath.Dir(settingsPath),
	)

	if *headless {
		errCh := make(chan error, 1)
		go func() {
			errCh <- srv.ListenAndServe()
		}()
		select {
		case err := <-errCh:
			if err != nil {
				log.Fatalf("server exited: %v", err)
			}
		case <-sigCtx.Done():
			shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := srv.Shutdown(shutCtx); err != nil {
				logger.Warn("graceful shutdown error", "err", err)
			}
		}
		return
	}

	// Bind the HTTP + WebSocket listener synchronously before creating the Wails window
	// so the WebView loads from the same http:// origin as /api and /ws.
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen %s: %v", *addr, err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	host, _, _ := net.SplitHostPort(*addr)
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	webviewURL := fmt.Sprintf("http://%s:%s/", host, port)

	go func() {
		if err := srv.Serve(ln); err != nil {
			logger.Warn("http/ws server exited", "err", err)
		}
	}()
	go func() {
		<-sigCtx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		if app != nil {
			app.Quit()
		}
	}()

	appIcon, _ := fs.ReadFile(assets, "appicon.png")

	app = application.New(application.Options{
		Name:        "CNC Controller",
		Description: fmt.Sprintf("All-in-one CNC CAM, 3D Simulator, and GRBL/grblHAL Controller (%s)", ver),
		Icon:        appIcon,
	})

	curSettings := settingsStore.Get()
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           fmt.Sprintf("CNC Controller (%s)", ver),
		URL:             webviewURL,
		Width:           curSettings.Window.Width,
		Height:          curSettings.Window.Height,
		MinWidth:        640,
		MinHeight:       480,
		InitialPosition: application.WindowCentered,
	})

	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !forceClosing.Load() && srv.HasDirtyProjects() {
			e.Cancel()
			logger.Info("window close intercepted for unsaved projects")
			srv.RequestAppClose()
			return
		}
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
