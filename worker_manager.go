package textual

// worker_manager.go is a faithful Go port of textual/worker_manager.py.
//
// WorkerManager manages the [workers](/guide/workers) of an app. It is
// accessed via App.workers or DOMNode.workers.
//
// The WorkerManager type originally lived in worker.go together with Worker;
// it has been moved here so that each Python module maps to its own Go file.
// The behaviour is unchanged apart from:
//
//   - the Go port exposes the Python dunder methods as named methods
//     (Len, Bool, Contains, Workers, ReverseWorkers) because Go has no
//     operator overloading;
//   - String keeps the compact "WorkerManager(...)" form used by existing
//     tests, while Repr returns the Python rich repr ("<WorkerManager ...>").
//   - methods are safe to call on a nil *WorkerManager receiver, matching the
//     defensive behaviour expected by callers when there is no active app.

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// WorkerManager manages a number of workers for an app (Python's
// WorkerManager).
type WorkerManager struct {
	mu      sync.Mutex
	app     any
	workers map[*Worker]struct{}
}

// NewWorkerManager creates a WorkerManager for app (Python's
// WorkerManager(app)).
func NewWorkerManager(app any) *WorkerManager {
	return &WorkerManager{app: app, workers: map[*Worker]struct{}{}}
}

// App returns the app the manager is attached to (Python's _app attribute).
func (m *WorkerManager) App() any {
	if m == nil {
		return nil
	}
	return m.app
}

// Len returns the number of managed workers (Python's __len__).
func (m *WorkerManager) Len() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.workers)
}

// IsEmpty reports whether the manager has no workers.
func (m *WorkerManager) IsEmpty() bool { return m.Len() == 0 }

// Bool reports whether the manager has any workers (Python's __bool__).
func (m *WorkerManager) Bool() bool { return m.Len() > 0 }

// Contains reports whether the worker is managed (Python's __contains__).
func (m *WorkerManager) Contains(worker *Worker) bool {
	if m == nil || worker == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.workers[worker]
	return ok
}

// Workers returns the managed workers sorted by creation time (Python's
// __iter__). Workers created at the same time keep their creation order.
func (m *WorkerManager) Workers() []*Worker {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	workers := make([]*Worker, 0, len(m.workers))
	for worker := range m.workers {
		workers = append(workers, worker)
	}
	m.mu.Unlock()
	sort.Slice(workers, func(i, j int) bool {
		if workers[i].createdTime != workers[j].createdTime {
			return workers[i].createdTime < workers[j].createdTime
		}
		return workers[i].sequence < workers[j].sequence
	})
	return workers
}

// ReverseWorkers returns the managed workers in reverse creation order
// (Python's __reversed__).
func (m *WorkerManager) ReverseWorkers() []*Worker {
	workers := m.Workers()
	for left, right := 0, len(workers)-1; left < right; left, right = left+1, right-1 {
		workers[left], workers[right] = workers[right], workers[left]
	}
	return workers
}

// AddWorker adds a new worker (Python's add_worker).
//
// start starts the worker immediately when true; otherwise the worker must be
// started manually with Worker.Start. exclusive cancels all workers in the
// same group as worker before adding it. Both default to Python's defaults
// (start=true, exclusive=true) when omitted.
func (m *WorkerManager) AddWorker(worker *Worker, start bool, exclusive ...bool) {
	if m == nil || worker == nil {
		return
	}
	cancelSameGroup := true
	if len(exclusive) > 0 {
		cancelSameGroup = exclusive[0]
	}
	if cancelSameGroup && worker.group != "" {
		m.CancelGroup(worker.node, worker.group)
	}
	m.mu.Lock()
	if m.workers == nil {
		m.workers = map[*Worker]struct{}{}
	}
	m.workers[worker] = struct{}{}
	m.mu.Unlock()
	if start {
		worker.Start(m.app, m.RemoveWorker)
	}
}

// NewWorker creates and registers a worker from work (Python's private
// _new_worker).
//
// name defaults to the function name of work, and description defaults to the
// representation of work.
func (m *WorkerManager) NewWorker(work any, node any, options ...RunWorkerOption) *Worker {
	config := DefaultRunWorkerConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	name := config.Name
	if name == "" {
		name = workerFuncName(work)
	}
	description := config.Description
	if description == "" {
		description = workerRepr(work)
	}
	worker := NewWorker(
		node,
		work,
		WithWorkerName(name),
		WithWorkerGroup(config.Group),
		WithWorkerDescription(description),
		WithWorkerExitOnError(config.ExitOnError),
		WithWorkerThread(config.Thread),
	)
	m.AddWorker(worker, config.Start, config.Exclusive)
	return worker
}

// RemoveWorker removes a worker from the manager (Python's _remove_worker).
func (m *WorkerManager) RemoveWorker(worker *Worker) {
	if m == nil || worker == nil {
		return
	}
	m.mu.Lock()
	delete(m.workers, worker)
	m.mu.Unlock()
}

// StartAll starts all the workers (Python's start_all).
func (m *WorkerManager) StartAll() {
	if m == nil {
		return
	}
	for _, worker := range m.Workers() {
		worker.Start(m.app, m.RemoveWorker)
	}
}

// CancelAll cancels all workers (Python's cancel_all).
func (m *WorkerManager) CancelAll() {
	if m == nil {
		return
	}
	for _, worker := range m.Workers() {
		worker.Cancel()
	}
}

// CancelGroup cancels a single group for a node (Python's cancel_group). It
// returns the workers that were cancelled.
func (m *WorkerManager) CancelGroup(node any, group string) []*Worker {
	if m == nil {
		return nil
	}
	var cancelled []*Worker
	for _, worker := range m.Workers() {
		if worker.group == group && querySameNode(worker.node, node) {
			cancelled = append(cancelled, worker)
		}
	}
	for _, worker := range cancelled {
		worker.Cancel()
	}
	return cancelled
}

// CancelNode cancels all workers associated with a given node (Python's
// cancel_node). It returns the workers that were cancelled.
func (m *WorkerManager) CancelNode(node any) []*Worker {
	if m == nil {
		return nil
	}
	var cancelled []*Worker
	for _, worker := range m.Workers() {
		if querySameNode(worker.node, node) {
			cancelled = append(cancelled, worker)
		}
	}
	for _, worker := range cancelled {
		worker.Cancel()
	}
	return cancelled
}

// WaitForComplete waits for workers to complete (Python's wait_for_complete).
//
// When no workers are supplied all workers in the manager are awaited. The
// first error returned by any worker is returned (matching asyncio.gather).
func (m *WorkerManager) WaitForComplete(workers ...*Worker) error {
	var list []*Worker
	if len(workers) > 0 {
		list = workers
	} else if m != nil {
		list = m.Workers()
	}
	var firstErr error
	for _, worker := range list {
		if worker == nil {
			continue
		}
		if _, err := worker.Wait(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// stateCounts returns the number of workers in each state.
func (m *WorkerManager) stateCounts() ([]WorkerState, map[WorkerState]int) {
	counts := map[WorkerState]int{}
	for _, worker := range m.Workers() {
		counts[worker.State()]++
	}
	states := make([]WorkerState, 0, len(counts))
	for state := range counts {
		states = append(states, state)
	}
	sort.Slice(states, func(i, j int) bool { return states[i] < states[j] })
	return states, counts
}

// Repr returns the Python rich repr of the manager, for example
// "<WorkerManager PENDING=1>" (Python's __rich_repr__ with rich.repr.auto).
func (m *WorkerManager) Repr() string {
	if m == nil {
		return "<WorkerManager >"
	}
	states, counts := m.stateCounts()
	parts := make([]string, 0, len(states))
	for _, state := range states {
		parts = append(parts, fmt.Sprintf("%s=%d", state.Name(), counts[state]))
	}
	return "<WorkerManager " + strings.Join(parts, " ") + ">"
}

// String returns a representation of the manager similar to Python's rich
// repr. The empty manager is "WorkerManager()"; otherwise state counts are
// included, e.g. "WorkerManager(PENDING=1)".
func (m *WorkerManager) String() string {
	if m == nil {
		return "WorkerManager()"
	}
	states, counts := m.stateCounts()
	if len(states) == 0 {
		return "WorkerManager()"
	}
	parts := make([]string, 0, len(states))
	for _, state := range states {
		parts = append(parts, fmt.Sprintf("%s=%d", state.Name(), counts[state]))
	}
	return "WorkerManager(" + strings.Join(parts, ", ") + ")"
}
