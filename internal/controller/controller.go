package controller

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/cumminsd/cnc-controller/internal/machine"
)

const grblRXBufferBytes = 128

// EventType identifies asynchronous controller events sent to UI subscribers.
type EventType string

const (
	EventStatus     EventType = "status"
	EventToolChange EventType = "tool_change"
	EventAlarm      EventType = "alarm"
	EventError      EventType = "error"
	EventConsole    EventType = "console"
	EventProgress   EventType = "progress"
)

// Event represents a state change, alarm, or tool-change prompt.
type Event struct {
	Type        EventType     `json:"type"`
	State       machine.State `json:"state,omitempty"`
	ToolNumber  int           `json:"toolNumber,omitempty"`
	Code        int           `json:"code,omitempty"`
	Message     string        `json:"message,omitempty"`
	CurrentLine int           `json:"currentLine,omitempty"`
	TotalLines  int           `json:"totalLines,omitempty"`
}

// Controller manages GRBL/grblHAL communication, streaming, and machine state.
type Controller struct {
	transport Transport
	lock      *SessionLock

	mu           sync.Mutex
	state        machine.State
	statusSeq    uint64
	settings     map[int]float64
	listeners  []func(Event)
	started    bool
	ackCh      chan ackResult
	probeCh    chan probeResult
	resumeM6Ch   chan struct{}
	waitingM6    bool
	streamCancel context.CancelFunc
}

type ackResult struct {
	err error
}

type probeResult struct {
	pos     machine.Axes
	success bool
}

var toolNumberPattern = regexp.MustCompile(`(?i)\bT(\d+)\b`)
var m6Pattern = regexp.MustCompile(`(?i)\bM0*6\b`)

// New creates a Controller wrapping the injected Transport.
func New(transport Transport) *Controller {
	return &Controller{
		transport: transport,
		lock:      NewSessionLock(),
		state: machine.State{
			Status:   machine.StatusIdle,
			HeadType: machine.HeadSpindle,
		},
		settings:   make(map[int]float64),
		ackCh:      make(chan ackResult, 64),
		probeCh:    make(chan probeResult, 4),
		resumeM6Ch: make(chan struct{}, 1),
	}
}

// AcquireLock acquires the exclusive machine control lock for sessionID.
func (c *Controller) AcquireLock(sessionID string) error {
	return c.lock.Acquire(sessionID)
}

// ReleaseLock releases the exclusive machine control lock for sessionID.
func (c *Controller) ReleaseLock(sessionID string) error {
	return c.lock.Release(sessionID)
}

// OnEvent registers a callback for controller events.
func (c *Controller) OnEvent(fn func(Event)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.listeners = append(c.listeners, fn)
}

// State returns a thread-safe snapshot of the current machine state.
func (c *Controller) State() machine.State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Start begins reading responses from the transport until ctx is canceled.
func (c *Controller) Start(ctx context.Context) {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()

	go c.readLoop(ctx)
}

func (c *Controller) emit(ev Event) {
	c.mu.Lock()
	listeners := append([]func(Event){}, c.listeners...)
	c.mu.Unlock()
	for _, fn := range listeners {
		fn(ev)
	}
}

func (c *Controller) readLoop(ctx context.Context) {
	scanner := bufio.NewScanner(c.transport)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return
		default:
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		c.handleLine(line)
	}

	if ctx.Err() != nil {
		return
	}
	msg := "Machine connection lost"
	if err := scanner.Err(); err != nil {
		msg = fmt.Sprintf("Machine connection lost: %v", err)
	}
	c.mu.Lock()
	cancel := c.streamCancel
	c.waitingM6 = false
	c.state.Status = machine.StatusDisconnected
	st := c.state
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	c.emit(Event{Type: EventStatus, State: st, Message: msg})
}

func (c *Controller) handleLine(line string) {
	switch {
	case line == "ok":
		select {
		case c.ackCh <- ackResult{}:
		default:
			slog.Warn("controller ackCh full, dropping ok")
		}
	case strings.HasPrefix(line, "error:"):
		code, _ := strconv.Atoi(strings.TrimPrefix(line, "error:"))
		msg := DescribeError(code)
		err := fmt.Errorf("error:%d (%s)", code, msg)
		c.emit(Event{Type: EventError, Code: code, Message: msg})
		select {
		case c.ackCh <- ackResult{err: err}:
		default:
			slog.Warn("controller ackCh full, dropping error", "code", code)
		}
	case strings.HasPrefix(line, "ALARM:"):
		code, _ := strconv.Atoi(strings.TrimPrefix(line, "ALARM:"))
		msg := DescribeAlarm(code)
		c.mu.Lock()
		c.state.Status = machine.StatusAlarm
		c.state.AlarmCode = code
		st := c.state
		c.mu.Unlock()
		c.emit(Event{Type: EventAlarm, State: st, Code: code, Message: msg})
		select {
		case c.ackCh <- ackResult{err: fmt.Errorf("ALARM:%d (%s)", code, msg)}:
		default:
			slog.Warn("controller ackCh full, dropping alarm", "code", code)
		}
	case strings.HasPrefix(line, "<") && strings.HasSuffix(line, ">"):
		rep, err := ParseStatusReport(line)
		if err != nil {
			slog.Debug("malformed grbl status report", "line", line, "err", err)
			return
		}
		c.mu.Lock()
		c.state.Status = rep.Status
		if rep.HasWCO {
			c.state.WCO = rep.WCO
		}
		if rep.HasMPos {
			c.state.MPos = rep.MPos
			c.state.WPos = machine.MachineToWork(rep.MPos, c.state.WCO)
		} else if rep.HasWPos {
			c.state.WPos = rep.WPos
			c.state.MPos = machine.WorkToMachine(rep.WPos, c.state.WCO)
		}
		c.state.FeedRate = rep.FeedRate
		c.state.SpindleRPM = rep.SpindleRPM
		c.state.Pins = rep.Pins
		if rep.HasOv {
			c.state.FeedOv = rep.FeedOv
			c.state.RapidOv = rep.RapidOv
			c.state.SpindleOv = rep.SpindleOv
		}
		c.statusSeq++
		st := c.state
		c.mu.Unlock()
		c.emit(Event{Type: EventStatus, State: st})
	default:
		if pos, okProbe, isPrb := ParseProbe(line); isPrb {
			select {
			case c.probeCh <- probeResult{pos: pos, success: okProbe}:
			default:
				slog.Warn("controller probeCh full, dropping probe result")
			}
		}
		if id, val, ok := ParseSetting(line); ok {
			c.mu.Lock()
			c.settings[id] = val
			c.mu.Unlock()
		}
		c.emit(Event{Type: EventConsole, Message: line})
	}
}

// SendRealtime sends a single-byte real-time command (?, !, ~, 0x18, overrides).
func (c *Controller) SendRealtime(sessionID string, cmd byte) error {
	if cmd != CmdStatusReport {
		if err := c.lock.Require(sessionID); err != nil {
			return err
		}
	}
	_, err := c.transport.Write([]byte{cmd})
	return err
}

// SoftReset immediately cancels any active stream and sends GRBL soft-reset (0x18).
func (c *Controller) SoftReset(sessionID string) error {
	if err := c.lock.Require(sessionID); err != nil {
		return err
	}
	c.mu.Lock()
	cancel := c.streamCancel
	c.waitingM6 = false
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return c.SendRealtime(sessionID, CmdSoftReset)
}

// QuerySettings sends `$$` to GRBL, waits for the `ok` terminator, and returns all settings.
func (c *Controller) QuerySettings(ctx context.Context) (map[int]float64, error) {
	for {
		select {
		case <-c.ackCh:
		default:
			goto drained
		}
	}
drained:
	if _, err := c.transport.Write([]byte("$$\n")); err != nil {
		return nil, fmt.Errorf("write $$: %w", err)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-c.ackCh:
		if res.err != nil {
			return nil, res.err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[int]float64, len(c.settings))
	for k, v := range c.settings {
		out[k] = v
	}
	return out, nil
}

// WriteSetting writes a single `$id=val` setting to GRBL and waits for acknowledgment.
func (c *Controller) WriteSetting(ctx context.Context, sessionID string, id int, val float64) error {
	if err := c.lock.Require(sessionID); err != nil {
		return err
	}
	if id < 0 {
		return fmt.Errorf("invalid setting id %d", id)
	}
	for {
		select {
		case <-c.ackCh:
		default:
			goto drained
		}
	}
drained:
	cmd := fmt.Sprintf("$%d=%g\n", id, val)
	if _, err := c.transport.Write([]byte(cmd)); err != nil {
		return fmt.Errorf("write %s: %w", strings.TrimSpace(cmd), err)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case res := <-c.ackCh:
		if res.err != nil {
			return res.err
		}
	}
	c.mu.Lock()
	c.settings[id] = val
	c.mu.Unlock()
	return nil
}

// ResumeToolChange unblocks a stream paused at an M6 tool change.
func (c *Controller) ResumeToolChange(sessionID string) error {
	if err := c.lock.Require(sessionID); err != nil {
		return err
	}
	c.mu.Lock()
	waiting := c.waitingM6
	c.mu.Unlock()
	if !waiting {
		return fmt.Errorf("controller is not waiting for a tool change")
	}
	select {
	case c.resumeM6Ch <- struct{}{}:
	default:
	}
	return nil
}

// StreamLines streams G-code lines using GRBL's 128-byte character-counting protocol.
func (c *Controller) StreamLines(ctx context.Context, sessionID string, lines []string) error {
	if err := c.lock.Require(sessionID); err != nil {
		return err
	}

	streamCtx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	if c.streamCancel != nil && !c.waitingM6 {
		c.mu.Unlock()
		cancel()
		return fmt.Errorf("a stream is already active")
	}
	prevCancel := c.streamCancel
	c.streamCancel = cancel
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		c.streamCancel = prevCancel
		c.mu.Unlock()
	}()

	var inFlight []int
	buffered := 0
	totalLines := len(lines)

	drainOne := func() error {
		select {
		case <-streamCtx.Done():
			return streamCtx.Err()
		case res := <-c.ackCh:
			if len(inFlight) > 0 {
				buffered -= inFlight[0]
				inFlight = inFlight[1:]
			}
			return res.err
		}
	}

	for idx, raw := range lines {
		lineNum := idx + 1
		line := stripStreamComments(raw)
		if line == "" || line == "%" {
			continue
		}

		// Intercept M6 tool changes so GRBL does not error on unsupported M6.
		if m6Pattern.MatchString(line) {
			for len(inFlight) > 0 {
				if err := drainOne(); err != nil {
					return err
				}
			}
			toolNum := c.State().ToolNumber
			if m := toolNumberPattern.FindStringSubmatch(line); len(m) == 2 {
				if n, err := strconv.Atoi(m[1]); err == nil {
					toolNum = n
				}
			}
			c.mu.Lock()
			c.state.ToolNumber = toolNum
			c.waitingM6 = true
			st := c.state
			c.mu.Unlock()

			c.emit(Event{Type: EventToolChange, State: st, ToolNumber: toolNum})
			select {
			case <-streamCtx.Done():
				return streamCtx.Err()
			case <-c.resumeM6Ch:
				c.mu.Lock()
				c.waitingM6 = false
				c.mu.Unlock()
			}
			continue
		}

		payload := line + "\n"
		if len(payload) > grblRXBufferBytes {
			return fmt.Errorf("line exceeds GRBL %d-byte RX buffer (%d bytes): %q", grblRXBufferBytes, len(payload), line)
		}

		for buffered+len(payload) > grblRXBufferBytes {
			if err := drainOne(); err != nil {
				return err
			}
		}

		if _, err := c.transport.Write([]byte(payload)); err != nil {
			return fmt.Errorf("write gcode line: %w", err)
		}
		inFlight = append(inFlight, len(payload))
		buffered += len(payload)

		if lineNum == totalLines || lineNum%10 == 0 {
			c.emit(Event{Type: EventProgress, CurrentLine: lineNum, TotalLines: totalLines})
		}
	}

	for len(inFlight) > 0 {
		if err := drainOne(); err != nil {
			return err
		}
	}
	c.emit(Event{Type: EventProgress, CurrentLine: totalLines, TotalLines: totalLines})
	return nil
}

func stripStreamComments(raw string) string {
	var b strings.Builder
	inParen := false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if !inParen && ch == ';' {
			break
		}
		if ch == '(' {
			inParen = true
			continue
		}
		if ch == ')' {
			inParen = false
			continue
		}
		if !inParen {
			b.WriteByte(ch)
		}
	}
	return strings.TrimSpace(b.String())
}
