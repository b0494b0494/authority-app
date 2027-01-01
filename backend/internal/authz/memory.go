package authz

import (
	"context"
	"strings"
	"sync"
)

// Memory is an in-process stand-in for OpenFGA, used by tests and evals.
// It mirrors the rules in model.fga: change both together.
type Memory struct {
	mu     sync.Mutex
	tuples map[Tuple]bool
}

func NewMemory() *Memory { return &Memory{tuples: map[Tuple]bool{}} }

func (m *Memory) Check(_ context.Context, t Tuple) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.check(t, 0), nil
}

var implies = map[string]string{"writer": "owner", "reader": "writer"}

func (m *Memory) check(t Tuple, depth int) bool {
	if depth > 64 {
		return false
	}
	if m.tuples[t] {
		return true
	}
	if stronger, ok := implies[t.Relation]; ok && m.check(Tuple{t.User, stronger, t.Object}, depth+1) {
		return true
	}
	for p := range m.tuples {
		if p.Object == t.Object && p.Relation == "parent" && strings.HasPrefix(p.User, "directory:") &&
			m.check(Tuple{t.User, t.Relation, p.User}, depth+1) {
			return true
		}
	}
	return false
}

func (m *Memory) HasDirect(_ context.Context, t Tuple) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tuples[t], nil
}

func (m *Memory) Direct(_ context.Context, object string) ([]Tuple, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Tuple
	for t := range m.tuples {
		if t.Object == object {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *Memory) Write(_ context.Context, writes, deletes []Tuple) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range writes {
		m.tuples[t] = true
	}
	for _, t := range deletes {
		delete(m.tuples, t)
	}
	return nil
}
