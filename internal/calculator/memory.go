package calculator

import (
	"math/big"
	"sync"
)

// answer is immutable once published. Display rounding does not affect its value.
type answer struct {
	value       *big.Rat
	approximate bool
}

// Memory holds the last confirmed answer and up to ten confirmed expressions. Its zero value is ready for use.
// It is safe to share across input sessions and is kept only in memory.
type Memory struct {
	mu      sync.RWMutex
	answer  *answer
	history []string
	draft   string
	cursor  int
}

// Evaluate previews an expression against the last confirmed answer.
// A successful evaluation does not replace ans until Store is called.
func (m *Memory) Evaluate(expression string, clipboard ...func() (string, error)) (Result, error) {
	m.mu.RLock()
	previous := m.answer
	m.mu.RUnlock()
	return evaluate(expression, previous, clipboard...)
}

// Store remembers a confirmed expression and its numeric value, preserving precision.
// A zero Result has no value and leaves the previous answer unchanged.
func (m *Memory) Store(expression string, result Result) {
	if result.answer == nil {
		return
	}
	m.mu.Lock()
	m.answer = result.answer
	if expression != "" && len(expression) <= MaxInput {
		if len(m.history) == 10 {
			copy(m.history, m.history[1:])
			m.history[9] = expression
		} else {
			m.history = append(m.history, expression)
		}
	}
	m.mu.Unlock()
}

// History returns a snapshot of the most recent ten expressions, newest first.
func (m *Memory) History() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]string, len(m.history))
	for i, expression := range m.history {
		result[len(result)-1-i] = expression
	}
	return result
}

// SaveDraft preserves the private editor without confirming a result.
func (m *Memory) SaveDraft(expression string, cursor int) {
	m.mu.Lock()
	m.draft, m.cursor = expression, cursor
	m.mu.Unlock()
}

// Draft returns the last unfinished expression and its cursor position.
func (m *Memory) Draft() (string, int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.draft, m.cursor
}
