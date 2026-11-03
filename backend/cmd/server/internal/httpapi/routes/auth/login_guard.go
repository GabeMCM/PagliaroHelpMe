package auth

import (
	"strings"
	"sync"
	"time"
)

type loginGuardState struct {
	failures     int
	blockedUntil time.Time
	lastSeen     time.Time
}

type loginGuard struct {
	mu       sync.Mutex
	accounts map[string]loginGuardState
	now      func() time.Time
}

func newLoginGuard() *loginGuard {
	return &loginGuard{accounts: make(map[string]loginGuardState), now: time.Now}
}

func (guard *loginGuard) Allow(account string) (bool, time.Duration) {
	account = strings.ToLower(strings.TrimSpace(account))
	if account == "" {
		return true, 0
	}
	now := guard.now()
	guard.mu.Lock()
	defer guard.mu.Unlock()
	guard.cleanupLocked(now)
	state := guard.accounts[account]
	state.lastSeen = now
	guard.accounts[account] = state
	if now.Before(state.blockedUntil) {
		return false, state.blockedUntil.Sub(now).Round(time.Second)
	}
	return true, 0
}

func (guard *loginGuard) Fail(account string) {
	account = strings.ToLower(strings.TrimSpace(account))
	if account == "" {
		return
	}
	now := guard.now()
	guard.mu.Lock()
	defer guard.mu.Unlock()
	state := guard.accounts[account]
	state.failures++
	state.lastSeen = now
	if state.failures >= 5 {
		delay := time.Duration(1<<min(state.failures-5, 4)) * 30 * time.Second
		state.blockedUntil = now.Add(delay)
	}
	guard.accounts[account] = state
}

func (guard *loginGuard) Reset(account string) {
	guard.mu.Lock()
	delete(guard.accounts, strings.ToLower(strings.TrimSpace(account)))
	guard.mu.Unlock()
}

func (guard *loginGuard) cleanupLocked(now time.Time) {
	for account, state := range guard.accounts {
		if now.Sub(state.lastSeen) > 30*time.Minute {
			delete(guard.accounts, account)
		}
	}
}
