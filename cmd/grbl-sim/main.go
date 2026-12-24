package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/cumminsd/cnc-controller/internal/grblsim"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:2323", "TCP listen address for virtual GRBL/grblHAL")
	probeZ := flag.Float64("probe-z", -15.0, "virtual touch plate Z height in machine coordinates (mm)")
	speed := flag.Float64("speed", 100.0, "simulation speed percentage (100 = real-time machine feed/rapid)")
	verboseStatus := flag.Bool("verbose-status", false, "also log periodic '?' status polls to console")
	flag.Parse()

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen %s: %v", *addr, err)
	}
	defer ln.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := log.New(os.Stdout, "[grbl-sim] ", log.LstdFlags)
	logger.Printf("Listening on tcp://%s (speed=%.0f%%, virtual probe surface Z=%.2fmm)", *addr, *speed, *probeZ)
	logger.Printf("Connect in the UI using: Virtual GRBL Simulator (TCP) -> %s", *addr)

	sim := grblsim.New(grblsim.Config{
		SpeedPct:      *speed,
		ProbeSurfaceZ: *probeZ,
		MaxTravel:     machine.Axes{X: 450, Y: 450, Z: 120},
		Logger:        logger,
		VerboseStatus: *verboseStatus,
	})
	if err := sim.Serve(ctx, ln); err != nil {
		log.Fatalf("simulator exited: %v", err)
	}
}
