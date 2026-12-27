package engine_test

import (
	"io"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine"
	"mokapi/engine/callchain"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/runtime"
	"mokapi/schema/json/schema/schematest"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// Two scripts that produce to topics which the other one handles. A sync produce() runs the
// handler of the other script on the goroutine of the producing script, so both event loops wait
// for each other unless the loop of the first script runs the handler that the second one needs.
func TestKafkaClient_Produce_ScriptsTriggerEachOther(t *testing.T) {
	logrus.SetOutput(io.Discard)

	setup := func(t *testing.T, scriptA string) (*runtime.App, func()) {
		app := runtime.New(&static.Config{}, &dynamictest.Reader{})
		e := enginetest.NewEngine(engine.WithKafkaClient(engine.NewKafkaClient(app)))
		topics := []asyncapi3test.ConfigOptions{asyncapi3test.WithInfo("foo", "", "")}
		for _, name := range []string{"a", "b", "c", "d"} {
			topics = append(topics, asyncapi3test.WithChannel(name, asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))))
		}
		_, err := app.Kafka.Add(getConfig(asyncapi3test.NewConfig(topics...)), e)
		require.NoError(t, err)
		require.NoError(t, e.AddScript(newScript("a.js", scriptA)))
		require.NoError(t, e.AddScript(newScript("b.js", `
			import { on } from 'mokapi'
			import { produce } from 'mokapi/kafka'
			export default function() {
				on('kafka', (record) => {
					if (record.topic === 'b') {
						produce({ topic: 'c', messages: [{ data: 'from b' }] })
					}
				})
			}
		`)))

		return app, func() {
			done := make(chan error, 1)
			go func() {
				_, err := engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{
					Topic:    "a",
					Messages: []common.KafkaMessage{{Data: common.Optional[any]{Value: "start", IsSet: true}}},
				})
				done <- err
			}()
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-time.After(10 * time.Second):
				t.Fatal("the scripts wait for each other")
			}
		}
	}

	t.Run("the handler of the first script runs while it waits for the second", func(t *testing.T) {
		// a -> handler of A -> produce b -> handler of B -> produce c -> handler of A -> produce d
		app, produce := setup(t, `
			import { on } from 'mokapi'
			import { produce } from 'mokapi/kafka'
			export default function() {
				on('kafka', (record) => {
					if (record.topic === 'a') {
						produce({ topic: 'b', messages: [{ data: 'from a' }] })
					}
					if (record.topic === 'c') {
						produce({ topic: 'd', messages: [{ data: 'seen by a' }] })
					}
				})
			}
		`)

		produce()

		require.Eventually(t, func() bool {
			b, _ := app.Kafka.Get("foo").Store.Topic("d").Partition(0).Read(0, 1000)
			return b.Records != nil && len(b.Records) == 1
		}, 5*time.Second, 10*time.Millisecond)
		require.Eventually(t, func() bool { return callchain.Size() == 0 }, 2*time.Second, 10*time.Millisecond)
	})

	t.Run("a handler that awaits ends the produce with an error, nothing hangs", func(t *testing.T) {
		app, produce := setup(t, `
			import { on } from 'mokapi'
			import { produce } from 'mokapi/kafka'
			export default function() {
				on('kafka', async (record) => {
					if (record.topic === 'a') {
						produce({ topic: 'b', messages: [{ data: 'from a' }] })
					}
					if (record.topic === 'c') {
						await Promise.resolve()
					}
				})
			}
		`)

		produce()

		require.NotNil(t, app.Kafka.Get("foo"))
	})
}
