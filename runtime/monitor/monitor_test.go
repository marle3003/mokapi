package monitor_test

import (
	"context"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"mokapi/safe"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMonitor_Start(t *testing.T) {
	t.Parallel()

	m := monitor.New()
	m.RefreshRateSeconds = 1
	p := safe.NewPool(context.Background())
	m.Start(p)
	defer p.Stop()

	time.Sleep(2 * time.Second)
	require.Greater(t, m.MemoryUsage.Value(), float64(0))
	require.Greater(t, m.StartTime.Value(), float64(0))
}

func TestMonitor_FindAll(t *testing.T) {
	t.Parallel()

	m := monitor.New()
	m.Http.RequestCounter.WithLabel("s", "e", "m").Add(1)
	r := m.FindAll(metrics.ByNamespace("http"))
	require.Len(t, r, 1)
}

// Every protocol must be cleared by Monitor.Reset, including each of its metrics.
func TestMonitor_Reset(t *testing.T) {
	testcases := []struct {
		namespace string
		increment func(m *monitor.Monitor)
	}{
		{"http", func(m *monitor.Monitor) {
			m.Http.RequestCounter.WithLabel("s", "e", "m").Add(1)
			m.Http.RequestErrorCounter.WithLabel("s", "e", "m").Add(1)
			m.Http.LastRequest.WithLabel("s", "e", "m").Set(1)
		}},
		{"kafka", func(m *monitor.Monitor) {
			m.Kafka.Messages.WithLabel("s", "t").Add(1)
			m.Kafka.LastMessage.WithLabel("s", "t").Set(1)
			m.Kafka.Lags.WithLabel("s", "g", "t", "0").Set(1)
			m.Kafka.Commits.WithLabel("s", "g", "t", "0").Set(1)
			m.Kafka.LastRebalancing.WithLabel("s", "g").Set(1)
		}},
		{"mqtt", func(m *monitor.Monitor) {
			m.Mqtt.Messages.WithLabel("s", "t").Add(1)
			m.Mqtt.LastMessage.WithLabel("s", "t").Set(1)
		}},
		{"websocket", func(m *monitor.Monitor) {
			m.Websocket.Messages.WithLabel("s", "c").Add(1)
			m.Websocket.MessagesError.WithLabel("s", "c").Add(1)
			m.Websocket.LastMessage.WithLabel("s", "c").Set(1)
		}},
		{"ldap", func(m *monitor.Monitor) {
			m.Ldap.RequestCounter.WithLabel("s", "bind").Add(1)
			m.Ldap.Errors.WithLabel("s").Add(1)
			m.Ldap.LastRequest.WithLabel("s").Set(1)
		}},
		{"mail", func(m *monitor.Monitor) {
			m.Mail.Mails.WithLabel("s", "a@foo.bar").Add(1)
			m.Mail.LastMail.WithLabel("s").Set(1)
		}},
	}

	for _, tc := range testcases {
		t.Run(tc.namespace, func(t *testing.T) {
			m := monitor.New()
			tc.increment(m)

			m.Reset()

			found := m.FindAll(metrics.ByNamespace(tc.namespace))
			require.NotEmpty(t, found)
			for _, metric := range found {
				switch v := metric.(type) {
				case *metrics.Counter:
					require.Equal(t, float64(0), v.Value(), v.Info().String())
				case *metrics.Gauge:
					require.Equal(t, float64(0), v.Value(), v.Info().String())
				default:
					require.Fail(t, "unexpected metric type", "%T", metric)
				}
			}
		})
	}
}
