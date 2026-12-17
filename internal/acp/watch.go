package acp

import "time"

// Watch the whole RPC, including a blocked pipe write. A timed-out stream
// cannot safely be reused: late updates carry a session ID, not a request ID.
type callWatch struct {
	id                                          string
	activity, pause, resume, cancel, stop, done chan struct{}
	finished                                    chan time.Duration
}

func newCallWatch(id string) *callWatch {
	return &callWatch{id: id, activity: make(chan struct{}, 1), pause: make(chan struct{}),
		resume: make(chan struct{}), cancel: make(chan struct{}), stop: make(chan struct{}),
		done: make(chan struct{}), finished: make(chan time.Duration, 1)}
}

func (w *callWatch) signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	case <-w.done:
	}
}

func (w *callWatch) run(idle time.Duration, disconnect func()) {
	defer close(w.done)
	timer := time.NewTimer(idle)
	defer timer.Stop()
	pending := 0
	cancelled := false
	for {
		select {
		case <-w.stop:
			w.finished <- 0
			return
		case <-timer.C:
			disconnect()
			w.finished <- idle
			return
		case <-w.cancel:
			cancelled = true
			idle = 15 * time.Second
			timer.Reset(idle)
		case <-w.pause:
			pending++
			if !cancelled {
				timer.Stop()
			}
		case <-w.resume:
			pending--
			if pending == 0 && !cancelled {
				timer.Reset(idle)
			}
		case <-w.activity:
			if pending == 0 && !cancelled {
				timer.Reset(idle)
			}
		}
	}
}
