package alert

import (
	"fmt"
	"sync"
	"time"
)

type Attempt struct {
	OperationID string    `json:"operation_id"`
	AttemptID   string    `json:"attempt_id"`
	Tries       int       `json:"tries"`
	LastError   string    `json:"last_error,omitempty"`
	Completed   bool      `json:"completed"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Retry struct {
	mu       sync.Mutex
	attempts map[string]Attempt
}

func NewRetry() *Retry {
	return &Retry{attempts: make(map[string]Attempt)}
}

func (r *Retry) Begin(operationID, attemptID string) (Attempt, error) {
	if operationID == "" || attemptID == "" {
		return Attempt{}, fmt.Errorf("retry identity is incomplete")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	attempt := r.attempts[operationID]
	if attempt.Completed {
		return attempt, nil
	}
	if attempt.AttemptID == "" {
		attempt.OperationID = operationID
		attempt.AttemptID = attemptID
	}
	if attempt.AttemptID != attemptID {
		return Attempt{}, fmt.Errorf("retry attempt identity changed for operation")
	}
	attempt.Tries++
	attempt.UpdatedAt = time.Now().UTC()
	r.attempts[operationID] = attempt
	return attempt, nil
}

func (r *Retry) Fail(operationID string, cause error) (Attempt, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	attempt, ok := r.attempts[operationID]
	if !ok {
		return Attempt{}, fmt.Errorf("retry operation not found")
	}
	if cause != nil {
		attempt.LastError = cause.Error()
	}
	attempt.UpdatedAt = time.Now().UTC()
	r.attempts[operationID] = attempt
	return attempt, nil
}

func (r *Retry) Complete(operationID string) (Attempt, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	attempt, ok := r.attempts[operationID]
	if !ok {
		return Attempt{}, fmt.Errorf("retry operation not found")
	}
	attempt.Completed = true
	attempt.LastError = ""
	attempt.UpdatedAt = time.Now().UTC()
	r.attempts[operationID] = attempt
	return attempt, nil
}

func (r *Retry) Get(operationID string) (Attempt, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	attempt, ok := r.attempts[operationID]
	return attempt, ok
}
