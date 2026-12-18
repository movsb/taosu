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

// Memory holds the last confirmed answer. Its zero value is ready for use.
// It is safe to share across input sessions and is kept only in memory.
type Memory struct {
	mu     sync.RWMutex
	answer *answer
}

// Evaluate previews an expression against the last confirmed answer.
// A successful evaluation does not replace ans until Store is called.
func (m *Memory) Evaluate(expression string) (Result, error) {
	m.mu.RLock()
	previous := m.answer
	m.mu.RUnlock()
	return evaluate(expression, previous)
}

// Store remembers the numeric value of a successful result, preserving precision.
// A zero Result has no value and leaves the previous answer unchanged.
func (m *Memory) Store(result Result) {
	if result.answer == nil {
		return
	}
	m.mu.Lock()
	m.answer = result.answer
	m.mu.Unlock()
}
