package controller_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

type fakeGrblCmd struct {
	cmd string
	n   int
}

// fakeGrblTransport implements controller.Transport backed by an in-memory
// GRBL simulator enforcing the 128-byte RX buffer and real-time commands.
type fakeGrblTransport struct {
	mu            sync.Mutex
	rxBufBytes    int
	maxRXBytes    int
	overflowed    bool
	inQueue       []string
	outPipeR      *io.PipeReader
	outPipeW      *io.PipeWriter
	linePartial   bytes.Buffer
	injectError   map[string]string
	injectAlarm   map[string]int
	probeReply    string
	probeHandler  func(cmd string) string
	statusHandler func() string
	commandHook   func(cmd string)
	settingsReply string
	sentCommands  []string
	cmdCh         chan fakeGrblCmd
	doneCh        chan struct{}
	closed        bool
}

func newFakeGrbl() *fakeGrblTransport {
	pr, pw := io.Pipe()
	f := &fakeGrblTransport{
		maxRXBytes:  128,
		outPipeR:    pr,
		outPipeW:    pw,
		injectError: make(map[string]string),
		injectAlarm: make(map[string]int),
		cmdCh:       make(chan fakeGrblCmd, 128),
		doneCh:      make(chan struct{}),
	}
	go f.processLoop()
	return f
}

func (f *fakeGrblTransport) processLoop() {
	for {
		select {
		case <-f.doneCh:
			return
		case item := <-f.cmdCh:
			time.Sleep(1 * time.Millisecond)
			f.mu.Lock()
			if f.closed {
				f.mu.Unlock()
				return
			}
			f.rxBufBytes -= item.n
			if f.rxBufBytes < 0 {
				f.rxBufBytes = 0
			}
			if errCode, ok := f.injectError[item.cmd]; ok {
				_, _ = f.outPipeW.Write([]byte(errCode + "\n"))
				f.mu.Unlock()
				continue
			}
			if alarmCode, ok := f.injectAlarm[item.cmd]; ok {
				_, _ = f.outPipeW.Write([]byte(fmt.Sprintf("ALARM:%d\n", alarmCode)))
				f.mu.Unlock()
				continue
			}
			if item.cmd == "$$" && f.settingsReply != "" {
				_, _ = f.outPipeW.Write([]byte(f.settingsReply))
			}
			if f.commandHook != nil {
				f.commandHook(item.cmd)
			}
			if strings.HasPrefix(item.cmd, "G38.2") {
				reply := f.probeReply
				if f.probeHandler != nil {
					reply = f.probeHandler(item.cmd)
				}
				if reply != "" {
					_, _ = f.outPipeW.Write([]byte(reply + "\n"))
				}
			}
			_, _ = f.outPipeW.Write([]byte("ok\n"))
			f.mu.Unlock()
		}
	}
}

func (f *fakeGrblTransport) Read(p []byte) (int, error) {
	return f.outPipeR.Read(p)
}

func (f *fakeGrblTransport) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, io.ErrClosedPipe
	}

	for _, b := range p {
		switch b {
		case controller.CmdStatusReport:
			reply := "<Idle|MPos:0.000,0.000,0.000|FS:0,0>\n"
			if f.statusHandler != nil {
				reply = f.statusHandler()
			}
			_, _ = f.outPipeW.Write([]byte(reply))
			continue
		case controller.CmdSoftReset:
			f.rxBufBytes = 0
			f.inQueue = nil
			f.linePartial.Reset()
			for len(f.cmdCh) > 0 {
				<-f.cmdCh
			}
			_, _ = f.outPipeW.Write([]byte("\nGrbl 1.1h ['$' for help]\n"))
			continue
		case controller.CmdFeedHold, controller.CmdCycleStart:
			continue
		}

		f.linePartial.WriteByte(b)
		f.rxBufBytes++
		if f.rxBufBytes > f.maxRXBytes {
			f.overflowed = true
			_, _ = f.outPipeW.Write([]byte("error:11\n"))
			return len(p), nil
		}

		if b == '\n' {
			line := strings.TrimSpace(f.linePartial.String())
			lineBytes := f.linePartial.Len()
			f.linePartial.Reset()
			f.sentCommands = append(f.sentCommands, line)

			// Process asynchronously in strict FIFO order like real GRBL.
			select {
			case f.cmdCh <- fakeGrblCmd{cmd: line, n: lineBytes}:
			case <-f.doneCh:
			}
		}
	}
	return len(p), nil
}

func (f *fakeGrblTransport) Close() error {
	f.mu.Lock()
	wasClosed := f.closed
	f.closed = true
	f.mu.Unlock()
	if !wasClosed {
		close(f.doneCh)
	}
	_ = f.outPipeW.Close()
	return f.outPipeR.Close()
}

func TestSessionLockExclusivity(t *testing.T) {
	lock := controller.NewSessionLock()
	if err := lock.Acquire("win-1"); err != nil {
		t.Fatalf("win-1 Acquire() failed: %v", err)
	}
	if err := lock.Acquire("win-2"); err == nil {
		t.Fatal("expected win-2 Acquire() to fail while win-1 holds lock")
	}
	if err := lock.Require("win-2"); err == nil {
		t.Fatal("expected Require(win-2) to fail")
	}
	if err := lock.Require("win-1"); err != nil {
		t.Fatalf("Require(win-1) failed: %v", err)
	}
	if err := lock.Release("win-1"); err != nil {
		t.Fatalf("Release(win-1) failed: %v", err)
	}
	if err := lock.Acquire("win-2"); err != nil {
		t.Fatalf("win-2 Acquire() after release failed: %v", err)
	}
}

func TestStreamJobRespects128ByteBufferAndM6(t *testing.T) {
	fake := newFakeGrbl()
	defer fake.Close()

	ctrl := controller.New(fake)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := ctrl.AcquireLock("session-1"); err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	ctrl.Start(ctx)

	var lines []string
	for i := 0; i < 40; i++ {
		if i == 15 {
			lines = append(lines, "T2 M6")
			continue
		}
		lines = append(lines, fmt.Sprintf("G1 X%.3f Y%.3f F1000", float64(i)*1.5, float64(i)*0.5))
	}

	toolChanges := make(chan int, 1)
	ctrl.OnEvent(func(ev controller.Event) {
		if ev.Type == controller.EventToolChange {
			toolChanges <- ev.ToolNumber
		}
	})

	done := make(chan error, 1)
	go func() {
		done <- ctrl.StreamLines(ctx, "session-1", lines)
	}()

	select {
	case tool := <-toolChanges:
		if tool != 2 {
			t.Fatalf("tool change tool = %d, want 2", tool)
		}
		if err := ctrl.ResumeToolChange("session-1"); err != nil {
			t.Fatalf("ResumeToolChange: %v", err)
		}
	case err := <-done:
		t.Fatalf("stream finished before M6 tool change: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for M6 tool change")
	}

	if err := <-done; err != nil {
		t.Fatalf("StreamLines() failed: %v", err)
	}

	fake.mu.Lock()
	overflowed := fake.overflowed
	cmds := append([]string(nil), fake.sentCommands...)
	fake.mu.Unlock()

	if overflowed {
		t.Fatal("GRBL 128-byte RX buffer overflowed!")
	}
	for _, cmd := range cmds {
		if strings.Contains(cmd, "M6") {
			t.Fatalf("M6 should be intercepted by streamer, not sent to GRBL: %q", cmd)
		}
	}
	if len(cmds) != 39 {
		t.Fatalf("sent %d commands, want 39", len(cmds))
	}
}

func TestStreamHaltsOnAlarmAndSoftReset(t *testing.T) {
	fake := newFakeGrbl()
	defer fake.Close()
	fake.injectAlarm["G1 X100"] = 2

	ctrl := controller.New(fake)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	_ = ctrl.AcquireLock("s1")
	ctrl.Start(ctx)

	err := ctrl.StreamLines(ctx, "s1", []string{"G0 X0", "G1 X100", "G1 X200"})
	if err == nil {
		t.Fatal("expected StreamLines to fail on ALARM:2")
	}
	if ctrl.State().Status != machine.StatusAlarm {
		t.Fatalf("State().Status = %v, want Alarm", ctrl.State().Status)
	}
	if err := ctrl.SoftReset("s1"); err != nil {
		t.Fatalf("SoftReset: %v", err)
	}
	_ = bufio.NewReader
}

func TestSafeGoToXYZeroRetractsZFirst(t *testing.T) {
	fake := newFakeGrbl()
	defer fake.Close()

	ctrl := controller.New(fake)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = ctrl.AcquireLock("s1")
	ctrl.Start(ctx)

	if err := ctrl.SafeGoToXYZero(ctx, "s1", 12.5); err != nil {
		t.Fatalf("SafeGoToXYZero: %v", err)
	}
	fake.mu.Lock()
	cmds := append([]string(nil), fake.sentCommands...)
	fake.mu.Unlock()
	if len(cmds) < 2 || !strings.Contains(cmds[0], "G0 Z12.500") || !strings.Contains(cmds[1], "G0 X0 Y0") {
		t.Fatalf("expected Z retract before XY rapid, got: %v", cmds)
	}
}

func TestStreamLinesRejectsOver128ByteLineAndNotWaitingM6(t *testing.T) {
	fake := newFakeGrbl()
	defer fake.Close()
	ctrl := controller.New(fake)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = ctrl.AcquireLock("s1")
	ctrl.Start(ctx)

	longLine := "G1 X1 " + strings.Repeat("Y1 ", 50)
	if err := ctrl.StreamLines(ctx, "s1", []string{longLine}); err == nil {
		t.Fatal("expected error for >128-byte line")
	}
	if err := ctrl.ResumeToolChange("s1"); err == nil {
		t.Fatal("expected error when ResumeToolChange called while not waiting")
	}
}

func TestReadLoopDisconnectEmitsDisconnected(t *testing.T) {
	fake := newFakeGrbl()
	ctrl := controller.New(fake)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	discCh := make(chan struct{}, 1)
	ctrl.OnEvent(func(ev controller.Event) {
		if ev.Type == controller.EventStatus && ev.State.Status == machine.StatusDisconnected {
			select {
			case discCh <- struct{}{}:
			default:
			}
		}
	})
	ctrl.Start(ctx)
	_ = fake.Close()

	select {
	case <-discCh:
	case <-time.After(1 * time.Second):
		t.Fatal("expected StatusDisconnected event after transport close")
	}
}
