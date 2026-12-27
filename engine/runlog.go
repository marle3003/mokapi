package engine

import "sync"

// runLog takes the log lines of one run (a job run or an event handler) until the run ends. A
// script can write later, e.g. from a timer. Such a line must not change a run that is already
// published, and not end up in another run, so Close ends the log: it waits for a line that is
// being written, and later lines are dropped.
type runLog struct {
	m      sync.Mutex
	closed bool
	append func(level, message string)
}

func newRunLog(append func(level, message string)) *runLog {
	return &runLog{append: append}
}

func (l *runLog) Write(level, message string) {
	l.m.Lock()
	defer l.m.Unlock()
	if !l.closed {
		l.append(level, message)
	}
}

// Close has to be called before the run is published or read.
func (l *runLog) Close() {
	l.m.Lock()
	defer l.m.Unlock()
	l.closed = true
}
