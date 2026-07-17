// Package circuitbreaker implements the circuit breaker pattern for CBS internal calls.
// When a downstream service (ledger, EventStoreDB) fails repeatedly, the circuit
// opens and fast-fails requests until the downstream recovers.
//
// States:
//   CLOSED   — normal operation, requests pass through
//   OPEN     — downstream is unhealthy, requests fail immediately (no downstream call)
//   HALF_OPEN — cooldown expired, one probe request allowed through to test recovery
package circuitbreaker

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
)

type State string

const (
	StateClosed   State = "CLOSED"
	StateOpen     State = "OPEN"
	StateHalfOpen State = "HALF_OPEN"
)

// Config controls circuit breaker behaviour.
type Config struct {
	Name            string
	FailureThreshold int          // number of failures before opening
	SuccessThreshold int          // successes in HALF_OPEN before closing
	Timeout         time.Duration // how long to stay OPEN before trying HALF_OPEN
}

// CircuitBreaker protects a downstream call.
type CircuitBreaker struct {
	cfg            Config
	mu             sync.Mutex
	state          State
	failureCount   int
	successCount   int
	lastFailedAt   time.Time
	openedAt       time.Time
}

// New creates a new circuit breaker with the given configuration.
func New(cfg Config) *CircuitBreaker {
	if cfg.FailureThreshold == 0 {
		cfg.FailureThreshold = 5
	}
	if cfg.SuccessThreshold == 0 {
		cfg.SuccessThreshold = 2
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &CircuitBreaker{cfg: cfg, state: StateClosed}
}

// ErrCircuitOpen is returned when the circuit is open and the call is fast-failed.
type ErrCircuitOpen struct {
	Name     string
	OpenedAt time.Time
}

func (e *ErrCircuitOpen) Error() string {
	return fmt.Sprintf("circuit breaker %q is OPEN (opened at %s) — downstream is unhealthy",
		e.Name, e.OpenedAt.Format(time.RFC3339))
}

// Execute runs fn through the circuit breaker.
// If the circuit is OPEN and the cooldown has not expired, returns ErrCircuitOpen immediately.
func (cb *CircuitBreaker) Execute(ctx context.Context, fn func(ctx context.Context) error) error {
	cb.mu.Lock()
	state := cb.currentState()
	if state == StateOpen {
		cb.mu.Unlock()
		return &ErrCircuitOpen{Name: cb.cfg.Name, OpenedAt: cb.openedAt}
	}
	cb.mu.Unlock()

	// Execute the function
	err := fn(ctx)

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err != nil {
		cb.onFailure(err)
		return err
	}

	cb.onSuccess()
	return nil
}

// State returns the current circuit state — useful for health checks.
func (cb *CircuitBreaker) CurrentState() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.currentState()
}

// currentState must be called with cb.mu held.
func (cb *CircuitBreaker) currentState() State {
	if cb.state == StateOpen {
		if time.Since(cb.openedAt) >= cb.cfg.Timeout {
			cb.state = StateHalfOpen
			cb.successCount = 0
			log.Info().Str("circuit", cb.cfg.Name).Msg("circuit breaker: OPEN → HALF_OPEN (cooldown expired)")
		}
	}
	return cb.state
}

// onFailure records a failure. Must be called with cb.mu held.
func (cb *CircuitBreaker) onFailure(err error) {
	cb.lastFailedAt = time.Now()
	cb.successCount = 0

	switch cb.state {
	case StateClosed:
		cb.failureCount++
		if cb.failureCount >= cb.cfg.FailureThreshold {
			cb.state = StateOpen
			cb.openedAt = time.Now()
			log.Warn().
				Str("circuit", cb.cfg.Name).
				Int("failures", cb.failureCount).
				Err(err).
				Msg("circuit breaker: CLOSED → OPEN")
		}
	case StateHalfOpen:
		// Probe failed — go back to OPEN
		cb.state = StateOpen
		cb.openedAt = time.Now()
		log.Warn().Str("circuit", cb.cfg.Name).Err(err).Msg("circuit breaker: HALF_OPEN → OPEN (probe failed)")
	}
}

// onSuccess records a success. Must be called with cb.mu held.
func (cb *CircuitBreaker) onSuccess() {
	cb.failureCount = 0
	switch cb.state {
	case StateHalfOpen:
		cb.successCount++
		if cb.successCount >= cb.cfg.SuccessThreshold {
			cb.state = StateClosed
			cb.successCount = 0
			log.Info().Str("circuit", cb.cfg.Name).Msg("circuit breaker: HALF_OPEN → CLOSED (recovered)")
		}
	case StateClosed:
		// Reset failure count on success
		cb.failureCount = 0
	}
}
