package events

import (
	"context"

	log "github.com/sirupsen/logrus"
)

type logOnlyKey struct{}

// LogOnly returns a log entry that is written to the log but not stored as an event. Use it for a
// line that only repeats what the event of an HTTP request already says. The marker is in the
// context of the entry, because no formatter of logrus prints it.
func LogOnly() *log.Entry {
	return log.WithContext(context.WithValue(context.Background(), logOnlyKey{}, true))
}

// IsLogOnly reports whether the entry was created by LogOnly.
func IsLogOnly(entry *log.Entry) bool {
	if entry.Context == nil {
		return false
	}
	marked, _ := entry.Context.Value(logOnlyKey{}).(bool)
	return marked
}
