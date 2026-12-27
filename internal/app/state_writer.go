package app

import "sync"

// stateWriter is a single ordered disk writer with one pending snapshot.
// Rapid navigation replaces an unwritten snapshot with the newest one.
// An in-flight write always precedes the newest write; graceful shutdown
// drains the final snapshot before returning.
type stateWriter struct {
	mu      sync.Mutex
	wake    *sync.Cond
	pending *State
	closed  bool
	done    chan struct{}
	err     error
	write   func(State) error
	notify  func()
}

func newStateWriter(write func(State) error, notify func()) *stateWriter {
	w := &stateWriter{done: make(chan struct{}), write: write, notify: notify}
	w.wake = sync.NewCond(&w.mu)
	go w.loop()
	return w
}
func (w *stateWriter) submit(s State) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.pending = &s
	w.wake.Signal()
}
func (w *stateWriter) loop() {
	defer close(w.done)
	for {
		w.mu.Lock()
		for w.pending == nil && !w.closed {
			w.wake.Wait()
		}
		if w.pending == nil {
			w.mu.Unlock()
			return
		}
		s := *w.pending
		w.pending = nil
		w.mu.Unlock()
		e := w.write(s)
		w.mu.Lock()
		w.err = e
		w.mu.Unlock()
		if e != nil && w.notify != nil {
			w.notify()
		}
	}
}
func (w *stateWriter) takeError() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	e := w.err
	w.err = nil
	return e
}
func (w *stateWriter) close() error {
	w.mu.Lock()
	w.closed = true
	w.wake.Signal()
	w.mu.Unlock()
	<-w.done
	return w.takeError()
}
