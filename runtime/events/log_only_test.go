package events_test

import (
	"bytes"
	"mokapi/runtime/events"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestLogOnly(t *testing.T) {
	t.Run("entry without context is not marked", func(t *testing.T) {
		require.False(t, events.IsLogOnly(log.NewEntry(log.New())))
	})

	t.Run("entry of LogOnly is marked", func(t *testing.T) {
		require.True(t, events.IsLogOnly(events.LogOnly()))
	})

	t.Run("marker is kept by WithFields", func(t *testing.T) {
		entry := events.LogOnly().WithFields(log.Fields{"namespace": "http"})
		require.True(t, events.IsLogOnly(entry))
	})

	t.Run("marker is not part of the output", func(t *testing.T) {
		formatters := map[string]log.Formatter{
			"json":  &log.JSONFormatter{},
			"text":  &log.TextFormatter{DisableColors: true, FullTimestamp: true},
			"color": &log.TextFormatter{ForceColors: true, FullTimestamp: true},
		}
		for name, formatter := range formatters {
			t.Run(name, func(t *testing.T) {
				write := func(entry *log.Entry) string {
					var out bytes.Buffer
					logger := log.New()
					logger.SetOutput(&out)
					logger.SetFormatter(formatter)
					entry.Logger = logger
					entry.Time = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
					entry.Level = log.InfoLevel
					entry.Message = "processing HTTP request GET http://localhost/pets"
					b, err := formatter.Format(entry)
					require.NoError(t, err)
					return string(b)
				}

				unmarked := write(log.NewEntry(log.New()).WithField("namespace", "http"))
				marked := write(events.LogOnly().WithField("namespace", "http"))
				require.Equal(t, unmarked, marked)
			})
		}
	})
}
