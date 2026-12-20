package media

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestParseContentType(t *testing.T) {
	testcases := []struct {
		s        string
		validate func(t *testing.T, ct ContentType)
	}{
		{
			s: "",
			validate: func(t *testing.T, ct ContentType) {
				require.Equal(t, "", ct.Type)
				require.Equal(t, "", ct.Subtype)
				require.Equal(t, "", ct.Key())
				require.True(t, ct.IsEmpty())
				require.True(t, ct.IsAny())
			},
		},
		{
			s: "text/plain",
			validate: func(t *testing.T, ct ContentType) {
				require.Equal(t, "text", ct.Type)
				require.Equal(t, "plain", ct.Subtype)
				require.Equal(t, "text/plain", ct.Key())
				require.False(t, ct.IsRange())
				require.True(t, ct.IsPrecise())
			},
		},
		{
			s: "*/*",
			validate: func(t *testing.T, ct ContentType) {
				require.Equal(t, "*", ct.Type)
				require.Equal(t, "*", ct.Subtype)
				require.Equal(t, "*/*", ct.Key())
				require.True(t, ct.IsAny())
			},
		},
		{
			s: "text/*",
			validate: func(t *testing.T, ct ContentType) {
				require.Equal(t, "text", ct.Type)
				require.Equal(t, "*", ct.Subtype)
				require.Equal(t, "text/*", ct.Key())
				require.True(t, ct.IsRange())
			},
		},
		{
			s: "application/xhtml+xml",
			validate: func(t *testing.T, ct ContentType) {
				require.Equal(t, "application", ct.Type)
				require.Equal(t, "xhtml+xml", ct.Subtype)
				require.Equal(t, "application/xhtml+xml", ct.Key())
				require.False(t, ct.IsRange())
			},
		},
		{
			s: "application/xml;q=0.9",
			validate: func(t *testing.T, ct ContentType) {
				require.Equal(t, "application", ct.Type)
				require.Equal(t, "xml", ct.Subtype)
				require.Equal(t, 0.9, ct.Q)
				require.Equal(t, "application/xml", ct.Key())
				require.Equal(t, "application/xml;q=0.9", ct.String())
				require.False(t, ct.IsRange())
			},
		},
		{
			s: `application/xml;boundary="foo"`,
			validate: func(t *testing.T, ct ContentType) {
				require.Equal(t, "application", ct.Type)
				require.Equal(t, "xml", ct.Subtype)
				require.Equal(t, "foo", ct.Parameters["boundary"])
				require.False(t, ct.IsRange())
			},
		},
	}

	for _, testcase := range testcases {
		test := testcase
		t.Run(test.s, func(t *testing.T) {
			ct := ParseContentType(test.s)
			test.validate(t, ct)
		})
	}
}

func TestContentType_Match(t *testing.T) {
	testcases := []struct {
		name string
		a    string
		b    string
		exp  bool
	}{
		{
			"text/plain - text/plain",
			"text/plain",
			"text/plain",
			true,
		},
		{
			"text/plain - */*",
			"text/plain",
			"*/*",
			true,
		},
		{
			"*/* - text/plain",
			"*/*",
			"text/plain",
			true,
		},
		{
			"text/plain - text/*",
			"text/plain",
			"text/*",
			true,
		},
		{
			"text/* - text/plain",
			"text/*",
			"text/plain",
			true,
		},
		{
			"text/plain;format=flowed - text/plain",
			"text/plain;format=flowed",
			"text/plain",
			true,
		},
		{
			"text/plain - text/plain; format=flowed",
			"text/plain",
			"text/plain; format=flowed",
			true,
		},
		{
			"text/plain;format=flowed - text/plain;format=flowed",
			"text/plain;format=flowed",
			"text/plain;format=flowed",
			true,
		},
		{
			"text/plain;format=flowed - text/plain;format=fixed",
			"text/plain;format=flowed",
			"text/plain;format=fixed",
			false,
		},
		{
			"text/plain - image/png",
			"text/plain",
			"image/png",
			false,
		},
		{
			"text/plain - text/html",
			"text/plain",
			"text/html",
			false,
		},
	}

	for _, testcase := range testcases {
		test := testcase
		t.Run(test.name, func(t *testing.T) {
			m := ParseContentType(test.a).Match(ParseContentType(test.b))
			require.Equal(t, test.exp, m)
		})

	}
}

func TestContentType_IsJson(t *testing.T) {
	testcases := []struct {
		contentType string
		isJson      bool
	}{
		{contentType: "application/json", isJson: true},
		{contentType: "application/json; charset=utf-8", isJson: true},
		{contentType: "application/vnd.api+json", isJson: true},
		{contentType: "text/json", isJson: true},
		{contentType: "text/plain", isJson: false},
		{contentType: "application/xml", isJson: false},
		{contentType: "", isJson: false},
	}

	for _, tc := range testcases {
		t.Run(tc.contentType, func(t *testing.T) {
			require.Equal(t, tc.isJson, ParseContentType(tc.contentType).IsJson())
		})
	}
}

func TestContentType_IsStreaming(t *testing.T) {
	testcases := []struct {
		contentType string
		streaming   bool
	}{
		{contentType: "text/event-stream", streaming: true},
		{contentType: "text/event-stream; charset=utf-8", streaming: true},
		{contentType: "application/jsonl", streaming: true},
		{contentType: "application/x-ndjson", streaming: true},
		{contentType: "application/json-seq", streaming: true},
		{contentType: "application/json", streaming: false},
		{contentType: "text/plain", streaming: false},
		{contentType: "*/*", streaming: false},
		{contentType: "", streaming: false},
	}

	for _, tc := range testcases {
		t.Run(tc.contentType, func(t *testing.T) {
			require.Equal(t, tc.streaming, ParseContentType(tc.contentType).IsStreaming())
		})
	}
}
