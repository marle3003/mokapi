package store_test

import (
	"encoding/json"
	"mokapi/engine/common"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/runtime/events"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKafkaLog_Title(t *testing.T) {
	v := store.KafkaMessageLog{}
	require.Equal(t, "", v.Title())

	v = store.KafkaMessageLog{Key: &store.LogValue{Value: "foo"}}
	require.Equal(t, "foo", v.Title())

	v = store.KafkaMessageLog{Key: &store.LogValue{Binary: []byte("foo")}}
	require.Equal(t, "foo", v.Title())
}

func TestKafkaLog_Failure(t *testing.T) {
	failedHandler := []*common.Action{{Error: &common.Error{Message: "boom"}}}
	testcases := []struct {
		name    string
		log     *store.KafkaMessageLog
		failure *events.Failure
	}{
		{name: "stored", log: &store.KafkaMessageLog{}},
		{
			name:    "rejected",
			log:     &store.KafkaMessageLog{Error: "invalid value"},
			failure: &events.Failure{Status: "Rejected", Reason: "invalid value"},
		},
		{
			name:    "failed handler",
			log:     &store.KafkaMessageLog{Actions: failedHandler},
			failure: &events.Failure{Status: "Script error", Reason: "boom"},
		},
		{
			name:    "rejected and failed handler",
			log:     &store.KafkaMessageLog{Error: "invalid value", Actions: failedHandler},
			failure: &events.Failure{Status: "Rejected", Reason: "invalid value"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.failure, tc.log.Failure())
		})
	}
}

func TestKafkaLog_ErrorInJson(t *testing.T) {
	b, err := json.Marshal(&store.KafkaMessageLog{Error: "invalid value"})
	require.NoError(t, err)
	require.Contains(t, string(b), `"error":"invalid value"`)

	b, err = json.Marshal(&store.KafkaMessageLog{})
	require.NoError(t, err)
	require.NotContains(t, string(b), `"error"`)
}

func TestKafkaLog_ValidationErrorsInJson(t *testing.T) {
	path := "/a"
	b, err := json.Marshal(&store.KafkaMessageLog{Validation: events.Validation{
		ValidationErrors:     []events.ValidationError{{Location: "message.key", Path: &path, Keyword: "type", Message: "no"}},
		ValidationErrorCount: 21,
	}})
	require.NoError(t, err)
	require.Contains(t, string(b), `"validationErrors":[{"location":"message.key","path":"/a","keyword":"type","message":"no"}],"validationErrorCount":21`)

	b, err = json.Marshal(&store.KafkaMessageLog{})
	require.NoError(t, err)
	require.NotContains(t, string(b), `"validationError`)
}
