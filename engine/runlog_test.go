package engine

import (
	"testing"

	r "github.com/stretchr/testify/require"
)

func TestRunLog(t *testing.T) {
	t.Run("lines are kept in order until the log is closed", func(t *testing.T) {
		var lines []string
		l := newRunLog(func(level, message string) { lines = append(lines, level+": "+message) })

		l.Write("log", "first")
		l.Write("warn", "second")
		l.Close()
		l.Write("log", "late")

		r.Equal(t, []string{"log: first", "warn: second"}, lines)
	})

	t.Run("closing twice is fine", func(t *testing.T) {
		l := newRunLog(func(level, message string) {})
		l.Close()
		l.Close()
	})

	t.Run("closing waits for the line that is being written", func(t *testing.T) {
		writing := make(chan struct{})
		release := make(chan struct{})
		var lines []string
		l := newRunLog(func(level, message string) {
			close(writing)
			<-release
			lines = append(lines, message)
		})
		t.Cleanup(func() {
			select {
			case <-release:
			default:
				close(release)
			}
		})

		go l.Write("log", "message")
		<-writing

		closed := make(chan struct{})
		go func() {
			l.Close()
			close(closed)
		}()
		select {
		case <-closed:
			r.FailNow(t, "the log was closed while a line was being written")
		default:
		}
		close(release)
		<-closed

		// read after Close: the race detector reports it if Close had not waited
		r.Equal(t, []string{"message"}, lines)
	})
}
