package grblsim

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

// Config configures the virtual GRBL/grblHAL machine simulator.
type Config struct {
	TickInterval    time.Duration
	RapidMMPerMin   float64
	SpeedPct        float64
	PlannerCapacity int
	ProbeSurfaceZ   float64
	MaxTravel       machine.Axes
	Logger          *log.Logger
	VerboseStatus   bool
}

type moveCmd struct {
	target     machine.Axes
	feedMMMin  float64
	spindleRPM float64
	isJog      bool
}

// Simulator emulates a GRBL/grblHAL controller over TCP for testing without hardware.
type Simulator struct {
	cfg Config

	mu         sync.Mutex
	status     machine.Status
	mpos       machine.Axes
	wco        machine.Axes
	motionMode int // 0=G0, 1=G1, 2=G2, 3=G3
	plane      gcode.Plane
	feedMMMin  float64
	spindleRPM float64
	absolute   bool
	unitScale  float64
	settings    map[int]float64
	queue       []moveCmd
	hold        bool
	feedOv      int
	rapidOv     int
	spindleOv   int
	plannerCond *sync.Cond
}

// New creates a Simulator with sensible hobby-CNC defaults.
func New(cfg Config) *Simulator {
	if cfg.TickInterval <= 0 {
		cfg.TickInterval = 25 * time.Millisecond
	}
	if cfg.RapidMMPerMin <= 0 {
		cfg.RapidMMPerMin = 3000
	}
	if cfg.SpeedPct <= 0 {
		cfg.SpeedPct = 100
	}
	if cfg.PlannerCapacity <= 0 {
		cfg.PlannerCapacity = 15
	}
	if cfg.MaxTravel == (machine.Axes{}) {
		cfg.MaxTravel = machine.Axes{X: 300, Y: 300, Z: 100}
	}
	s := &Simulator{
		cfg:       cfg,
		status:    machine.StatusIdle,
		plane:     gcode.PlaneXY,
		absolute:  true,
		unitScale: 1.0,
		feedOv:    100,
		rapidOv:   100,
		spindleOv: 100,
		settings: map[int]float64{
			0:   10,
			1:   25,
			2:   0,
			3:   0,
			4:   0,
			5:   0,
			6:   0,
			10:  1,
			11:  0.010,
			12:  0.002,
			13:  0,
			20:  0,
			21:  1,
			22:  1,
			23:  0,
			24:  25.0,
			25:  500.0,
			26:  250,
			27:  1.0,
			30:  24000,
			31:  0,
			32:  0,
			100: 80.0,
			101: 80.0,
			102: 400.0,
			110: cfg.RapidMMPerMin,
			111: cfg.RapidMMPerMin,
			112: 1500.0,
			120: 100.0,
			121: 100.0,
			122: 50.0,
			130: cfg.MaxTravel.X,
			131: cfg.MaxTravel.Y,
			132: cfg.MaxTravel.Z,
		},
	}
	s.plannerCond = sync.NewCond(&s.mu)
	return s
}

func (s *Simulator) logf(format string, args ...any) {
	if s.cfg.Logger != nil {
		s.cfg.Logger.Printf(format, args...)
	}
}

// Serve accepts TCP connections on ln until ctx is canceled.
func (s *Simulator) Serve(ctx context.Context, ln net.Listener) error {
	go s.motionLoop(ctx)
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				return err
			}
		}
		go s.handleConn(ctx, conn)
	}
}

func (s *Simulator) motionLoop(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.TickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.stepMotion(s.cfg.TickInterval)
		}
	}
}

func (s *Simulator) stepMotion(dt time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hold {
		if s.status == machine.StatusRun || s.status == machine.StatusJog {
			s.status = machine.StatusHold
		}
		return
	}
	if len(s.queue) == 0 {
		if s.status == machine.StatusRun || s.status == machine.StatusJog || s.status == machine.StatusHold {
			s.status = machine.StatusIdle
		}
		return
	}

	cur := s.queue[0]
	if cur.isJog {
		s.status = machine.StatusJog
	} else {
		s.status = machine.StatusRun
	}

	ovScale := float64(s.feedOv) / 100.0
	if cur.feedMMMin >= s.cfg.RapidMMPerMin && !cur.isJog {
		ovScale = float64(s.rapidOv) / 100.0
	}
	stepMax := (cur.feedMMMin / 60.0) * dt.Seconds() * (s.cfg.SpeedPct / 100.0) * ovScale
	dist := s.mpos.Distance3D(cur.target)
	if dist <= stepMax || stepMax <= 0 {
		s.mpos = cur.target
		s.queue = s.queue[1:]
		s.plannerCond.Broadcast()
		if len(s.queue) == 0 {
			s.status = machine.StatusIdle
		}
		return
	}

	t := stepMax / dist
	s.mpos.X += (cur.target.X - s.mpos.X) * t
	s.mpos.Y += (cur.target.Y - s.mpos.Y) * t
	s.mpos.Z += (cur.target.Z - s.mpos.Z) * t
	s.mpos.A += (cur.target.A - s.mpos.A) * t
}

func (s *Simulator) waitPlannerSlot(ctx context.Context) {
	stop := context.AfterFunc(ctx, func() {
		s.mu.Lock()
		s.plannerCond.Broadcast()
		s.mu.Unlock()
	})
	defer stop()

	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.queue) >= s.cfg.PlannerCapacity && ctx.Err() == nil {
		s.plannerCond.Wait()
	}
}

func (s *Simulator) handleConn(ctx context.Context, conn net.Conn) {
	remote := conn.RemoteAddr().String()
	s.logf("client connected: %s", remote)
	defer func() {
		_ = conn.Close()
		s.logf("client disconnected: %s", remote)
	}()

	_, _ = io.WriteString(conn, "GrblHAL 1.1f ['$' or '$HELP' for help]\n")

	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	var lineBuf bytes.Buffer
	buf := make([]byte, 256)
	var writeMu sync.Mutex
	send := func(msg string) {
		writeMu.Lock()
		defer writeMu.Unlock()
		_, _ = io.WriteString(conn, msg)
	}

	lineCh := make(chan string, 32)
	go func() {
		for {
			select {
			case <-connCtx.Done():
				return
			case line, ok := <-lineCh:
				if !ok {
					return
				}
				s.waitPlannerSlot(connCtx)
				if connCtx.Err() != nil {
					return
				}
				resp := s.processLine(line)
				firstLine := strings.SplitN(strings.TrimSpace(resp), "\n", 2)[0]
				if strings.HasPrefix(firstLine, "error:") {
					code, _ := strconv.Atoi(strings.TrimPrefix(firstLine, "error:"))
					s.logf("RX %q -> %s (%s)", line, firstLine, controller.DescribeError(code))
				} else {
					s.logf("RX %q -> %s", line, firstLine)
				}
				send(resp)
			}
		}
	}()

	for {
		select {
		case <-connCtx.Done():
			return
		default:
		}
		n, err := conn.Read(buf)
		if n > 0 {
			for _, b := range buf[:n] {
				switch b {
				case controller.CmdStatusReport:
					st := s.formatStatus()
					if s.cfg.VerboseStatus {
						s.logf("RX '?' -> %s", st)
					}
					send(st + "\n")
				case controller.CmdFeedHold:
					s.mu.Lock()
					s.hold = true
					s.mu.Unlock()
					s.logf("RX '!' (Feed Hold)")
				case controller.CmdCycleStart:
					s.mu.Lock()
					s.hold = false
					s.mu.Unlock()
					s.logf("RX '~' (Cycle Start / Resume)")
				case controller.CmdJogCancel:
					s.mu.Lock()
					if s.status == machine.StatusJog || (len(s.queue) > 0 && s.queue[0].isJog) {
						s.queue = nil
						s.status = machine.StatusIdle
						s.plannerCond.Broadcast()
					}
					s.mu.Unlock()
					s.logf("RX 0x85 (Jog Cancel)")
				case controller.CmdFeedReset:
					s.setOverrides(100, -1, -1)
				case controller.CmdFeedCoarseInc:
					s.adjustOverride(&s.feedOv, 10, 10, 200)
				case controller.CmdFeedCoarseDec:
					s.adjustOverride(&s.feedOv, -10, 10, 200)
				case controller.CmdFeedFineInc:
					s.adjustOverride(&s.feedOv, 1, 10, 200)
				case controller.CmdFeedFineDec:
					s.adjustOverride(&s.feedOv, -1, 10, 200)
				case controller.CmdRapidReset:
					s.setOverrides(-1, 100, -1)
				case controller.CmdRapid50:
					s.setOverrides(-1, 50, -1)
				case controller.CmdRapid25:
					s.setOverrides(-1, 25, -1)
				case controller.CmdSpindleReset:
					s.setOverrides(-1, -1, 100)
				case controller.CmdSpindleCoarseInc:
					s.adjustOverride(&s.spindleOv, 10, 10, 200)
				case controller.CmdSpindleCoarseDec:
					s.adjustOverride(&s.spindleOv, -10, 10, 200)
				case controller.CmdSpindleFineInc:
					s.adjustOverride(&s.spindleOv, 1, 10, 200)
				case controller.CmdSpindleFineDec:
					s.adjustOverride(&s.spindleOv, -1, 10, 200)
				case controller.CmdSoftReset:
					s.mu.Lock()
					s.queue = nil
					s.hold = false
					s.spindleRPM = 0
					s.status = machine.StatusIdle
					s.plannerCond.Broadcast()
					s.mu.Unlock()
					lineBuf.Reset()
					for {
						select {
						case <-lineCh:
						default:
							goto drained
						}
					}
				drained:
					s.logf("RX 0x18 (Soft Reset)")
					send("\nGrblHAL 1.1f ['$' or '$HELP' for help]\n")
				case '\r':
					continue
				case '\n':
					line := strings.TrimSpace(lineBuf.String())
					lineBuf.Reset()
					if line != "" {
						select {
						case lineCh <- line:
						case <-connCtx.Done():
							return
						}
					}
				default:
					lineBuf.WriteByte(b)
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *Simulator) limitPinsLocked() string {
	var pins strings.Builder
	maxX := s.settings[130]
	maxY := s.settings[131]
	maxZ := s.settings[132]
	if maxX > 0 && (s.mpos.X <= -0.5 || s.mpos.X >= maxX-0.05) {
		pins.WriteByte('X')
	}
	if maxY > 0 && (s.mpos.Y <= -0.5 || s.mpos.Y >= maxY-0.05) {
		pins.WriteByte('Y')
	}
	if maxZ > 0 && (s.mpos.Z >= 0.5 || s.mpos.Z <= -maxZ+0.05) {
		pins.WriteByte('Z')
	}
	return pins.String()
}

func (s *Simulator) setOverrides(feed, rapid, spindle int) {
	s.mu.Lock()
	if feed > 0 {
		s.feedOv = feed
	}
	if rapid > 0 {
		s.rapidOv = rapid
	}
	if spindle > 0 {
		s.spindleOv = spindle
	}
	s.mu.Unlock()
}

func (s *Simulator) adjustOverride(target *int, delta, minV, maxV int) {
	s.mu.Lock()
	next := *target + delta
	if next < minV {
		next = minV
	}
	if next > maxV {
		next = maxV
	}
	*target = next
	s.mu.Unlock()
}

func (s *Simulator) formatStatus() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	pn := s.limitPinsLocked()
	if pn != "" {
		return fmt.Sprintf(
			"<%s|MPos:%.3f,%.3f,%.3f,%.3f,%.3f,%.3f|FS:%.0f,%.0f|WCO:%.3f,%.3f,%.3f|Ov:%d,%d,%d|Pn:%s>",
			s.status,
			s.mpos.X, s.mpos.Y, s.mpos.Z, s.mpos.A, s.mpos.B, s.mpos.C,
			s.feedMMMin, s.spindleRPM,
			s.wco.X, s.wco.Y, s.wco.Z,
			s.feedOv, s.rapidOv, s.spindleOv,
			pn,
		)
	}
	return fmt.Sprintf(
		"<%s|MPos:%.3f,%.3f,%.3f,%.3f,%.3f,%.3f|FS:%.0f,%.0f|WCO:%.3f,%.3f,%.3f|Ov:%d,%d,%d>",
		s.status,
		s.mpos.X, s.mpos.Y, s.mpos.Z, s.mpos.A, s.mpos.B, s.mpos.C,
		s.feedMMMin, s.spindleRPM,
		s.wco.X, s.wco.Y, s.wco.Z,
		s.feedOv, s.rapidOv, s.spindleOv,
	)
}

func (s *Simulator) processLine(line string) string {
	if line == "$$" {
		s.mu.Lock()
		keys := make([]int, 0, len(s.settings))
		for k := range s.settings {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		var out strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&out, "$%d=%.3f\n", k, s.settings[k])
		}
		s.mu.Unlock()
		out.WriteString("ok\n")
		return out.String()
	}
	if line == "$H" {
		s.mu.Lock()
		s.queue = nil
		s.mpos = machine.Axes{}
		s.status = machine.StatusIdle
		s.mu.Unlock()
		return "ok\n"
	}
	if line == "$X" {
		s.mu.Lock()
		s.status = machine.StatusIdle
		s.mu.Unlock()
		return "ok\n"
	}
	if id, val, ok := controller.ParseSetting(line); ok {
		s.mu.Lock()
		s.settings[id] = val
		s.mu.Unlock()
		return "ok\n"
	}
	if strings.HasPrefix(line, "$") && !strings.HasPrefix(strings.ToUpper(line), "$J=") {
		return "error:3\n"
	}

	isJog := strings.HasPrefix(strings.ToUpper(line), "$J=")
	if isJog {
		line = line[3:]
	}

	return s.execGCode(line, isJog)
}

var supportedGCodes = map[int]bool{
	0: true, 10: true, 20: true, 30: true, 40: true,
	100: true, 170: true, 180: true, 190: true, 200: true, 210: true,
	280: true, 300: true,
	382: true, 383: true, 384: true, 385: true,
	530: true, 540: true, 550: true, 560: true, 570: true, 580: true, 590: true,
	800: true, 900: true, 910: true, 920: true, 930: true, 940: true,
}

var supportedMCodes = map[int]bool{
	0: true, 1: true, 2: true, 3: true, 4: true, 5: true,
	7: true, 8: true, 9: true, 30: true,
}

func (s *Simulator) execGCode(line string, isJog bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Strip comments before tokenizing.
	if idx := strings.IndexByte(line, ';'); idx >= 0 {
		line = line[:idx]
	}
	upper := strings.TrimSpace(strings.ToUpper(line))
	if upper == "" || upper == "%" {
		return "ok\n"
	}

	tokens, errCode := tokenizeGRBLWords(upper)
	if errCode != 0 {
		return fmt.Sprintf("error:%d\n", errCode)
	}

	localAbs := s.absolute
	localScale := s.unitScale
	localMotion := s.motionMode
	localPlane := s.plane
	motionCount := 0
	isG10 := false
	isProbe := false

	targetW := machine.MachineToWork(s.mpos, s.wco)
	if len(s.queue) > 0 {
		targetW = machine.MachineToWork(s.queue[len(s.queue)-1].target, s.wco)
	}

	var hasX, hasY, hasZ, hasA, hasB, hasC bool
	var xV, yV, zV, aV, bV, cV float64
	var hasIJKorR bool

	for _, tok := range tokens {
		switch tok.letter {
		case 'N', 'P', 'L', 'T':
			// Valid GRBL parameter/line words.
		case 'G':
			code10 := int(math.Round(tok.val * 10))
			if !supportedGCodes[code10] {
				return "error:20\n"
			}
			switch code10 {
			case 0:
				localMotion = 0
				motionCount++
			case 10:
				localMotion = 1
				motionCount++
			case 20:
				localMotion = 2
				motionCount++
			case 30:
				localMotion = 3
				motionCount++
			case 100:
				isG10 = true
			case 170:
				localPlane = gcode.PlaneXY
			case 180:
				localPlane = gcode.PlaneZX
			case 190:
				localPlane = gcode.PlaneYZ
			case 200:
				localScale = 25.4
			case 210:
				localScale = 1.0
			case 382, 383, 384, 385:
				isProbe = true
			case 900:
				localAbs = true
			case 910:
				localAbs = false
			}
		case 'M':
			mCode := int(math.Round(tok.val))
			if !supportedMCodes[mCode] {
				return "error:20\n"
			}
			if mCode == 5 {
				s.spindleRPM = 0
			}
		case 'S':
			s.spindleRPM = tok.val
		case 'F':
			s.feedMMMin = tok.val * localScale
		case 'X':
			hasX, xV = true, tok.val*localScale
		case 'Y':
			hasY, yV = true, tok.val*localScale
		case 'Z':
			hasZ, zV = true, tok.val*localScale
		case 'A':
			hasA, aV = true, tok.val
		case 'B':
			hasB, bV = true, tok.val
		case 'C':
			hasC, cV = true, tok.val
		case 'I', 'J', 'K', 'R':
			hasIJKorR = true
		default:
			return "error:20\n"
		}
	}

	if motionCount > 1 {
		return "error:24\n"
	}

	if !isJog {
		s.absolute = localAbs
		s.unitScale = localScale
		s.motionMode = localMotion
		s.plane = localPlane
	}

	if isG10 {
		curM := s.mpos
		if hasX {
			s.wco.X = curM.X - xV
		}
		if hasY {
			s.wco.Y = curM.Y - yV
		}
		if hasZ {
			s.wco.Z = curM.Z - zV
		}
		return "ok\n"
	}

	if isProbe {
		s.queue = nil
		if hasX && !hasZ {
			startX := s.mpos.X
			endX := startX + xV
			if localAbs {
				endX = xV + s.wco.X
			}
			s.mpos.X = startX + (endX-startX)*0.4
			return fmt.Sprintf("[PRB:%.3f,%.3f,%.3f:1]\nok\n", s.mpos.X, s.mpos.Y, s.mpos.Z)
		}
		if hasY && !hasZ {
			startY := s.mpos.Y
			endY := startY + yV
			if localAbs {
				endY = yV + s.wco.Y
			}
			s.mpos.Y = startY + (endY-startY)*0.4
			return fmt.Sprintf("[PRB:%.3f,%.3f,%.3f:1]\nok\n", s.mpos.X, s.mpos.Y, s.mpos.Z)
		}
		startZ := s.mpos.Z
		endZ := startZ + zV
		if localAbs {
			endZ = zV + s.wco.Z
		}
		hit := (startZ >= s.cfg.ProbeSurfaceZ && endZ <= s.cfg.ProbeSurfaceZ) ||
			(startZ <= s.cfg.ProbeSurfaceZ && endZ >= s.cfg.ProbeSurfaceZ)
		if hit {
			s.mpos.Z = s.cfg.ProbeSurfaceZ
			return fmt.Sprintf("[PRB:%.3f,%.3f,%.3f:1]\nok\n", s.mpos.X, s.mpos.Y, s.mpos.Z)
		}
		s.mpos.Z = endZ
		return fmt.Sprintf("[PRB:%.3f,%.3f,%.3f:0]\nok\n", s.mpos.X, s.mpos.Y, s.mpos.Z)
	}

	if !hasX && !hasY && !hasZ && !hasA && !hasB && !hasC && !hasIJKorR {
		return "ok\n"
	}

	if localMotion != 0 && s.feedMMMin <= 0 {
		return "error:22\n"
	}

	// Validate and discretize G2/G3 arcs using internal/gcode.
	if localMotion == 2 || localMotion == 3 {
		unitCmd := "G21"
		if localScale > 1.0 {
			unitCmd = "G20"
		}
		distCmd := "G90"
		if !localAbs {
			distCmd = "G91"
		}
		startX := targetW.X / localScale
		startY := targetW.Y / localScale
		startZ := targetW.Z / localScale
		script := fmt.Sprintf(
			"G21 G90 %s\nG0 X%.6f Y%.6f Z%.6f\n%s %s G%d %s\n",
			localPlane, startX*localScale, startY*localScale, startZ*localScale,
			unitCmd, distCmd, localMotion, upper,
		)
		prog, err := gcode.Parse(strings.NewReader(script))
		if err != nil || len(prog.Segments) < 2 {
			return "error:33\n"
		}
		arcSeg := prog.Segments[len(prog.Segments)-1]
		pts := gcode.DiscretizeArc(arcSeg, 0.25)
		for _, pt := range pts[1:] {
			s.queue = append(s.queue, moveCmd{
				target:     machine.WorkToMachine(pt, s.wco),
				feedMMMin:  s.feedMMMin,
				spindleRPM: s.spindleRPM,
				isJog:      isJog,
			})
		}
		return "ok\n"
	}

	apply := func(cur, v float64, set bool) float64 {
		if !set {
			return cur
		}
		if localAbs {
			return v
		}
		return cur + v
	}

	targetW.X = apply(targetW.X, xV, hasX)
	targetW.Y = apply(targetW.Y, yV, hasY)
	targetW.Z = apply(targetW.Z, zV, hasZ)
	targetW.A = apply(targetW.A, aV, hasA)
	targetW.B = apply(targetW.B, bV, hasB)
	targetW.C = apply(targetW.C, cV, hasC)

	feed := s.feedMMMin
	if localMotion == 0 {
		feed = s.cfg.RapidMMPerMin
	}
	s.queue = append(s.queue, moveCmd{
		target:     machine.WorkToMachine(targetW, s.wco),
		feedMMMin:  feed,
		spindleRPM: s.spindleRPM,
		isJog:      isJog,
	})
	return "ok\n"
}

type grblToken struct {
	letter byte
	val    float64
}

func tokenizeGRBLWords(line string) ([]grblToken, int) {
	var out []grblToken
	i := 0
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) {
			break
		}
		ch := line[i]
		if ch < 'A' || ch > 'Z' {
			return nil, 1
		}
		i++
		start := i
		for i < len(line) && (line[i] == '+' || line[i] == '-' || line[i] == '.' || (line[i] >= '0' && line[i] <= '9')) {
			i++
		}
		if i == start {
			return nil, 2
		}
		v, err := strconv.ParseFloat(line[start:i], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, 2
		}
		out = append(out, grblToken{letter: ch, val: v})
	}
	return out, 0
}
