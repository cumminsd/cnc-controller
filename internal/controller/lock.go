package controller

import (
	"fmt"
	"sync"
)

// SessionLock enforces that only one UI/API session controls an active machine.
type SessionLock struct {
	mu     sync.Mutex
	holder string
}

// NewSessionLock constructs an unlocked SessionLock.
func NewSessionLock() *SessionLock {
	return &SessionLock{}
}

// Acquire grants the control lock to sessionID if unlocked or already held by sessionID.
func (l *SessionLock) Acquire(sessionID string) error {
	if sessionID == "" {
		return fmt.Errorf("sessionID is required")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.holder != "" && l.holder != sessionID {
		return fmt.Errorf("machine is locked by another session (%s)", l.holder)
	}
	l.holder = sessionID
	return nil
}

// Release frees the lock if currently held by sessionID.
func (l *SessionLock) Release(sessionID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.holder != "" && l.holder != sessionID {
		return fmt.Errorf("cannot release lock held by %s", l.holder)
	}
	l.holder = ""
	return nil
}

// Require verifies that sessionID currently holds the control lock.
func (l *SessionLock) Require(sessionID string) error {
	if sessionID == "" {
		return fmt.Errorf("sessionID is required")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.holder != sessionID {
		if l.holder == "" {
			return fmt.Errorf("no active machine control lock")
		}
		return fmt.Errorf("machine control lock is held by %s", l.holder)
	}
	return nil
}

// Holder returns the current lock holder session ID (empty if unlocked).
func (l *SessionLock) Holder() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.holder
}
