package try

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/stretchr/testify/require"
)

type TestResponse struct {
	res  *http.Response
	body []byte
}

type ResponseCondition func(t *testing.T, r *TestResponse)

func GetRequest(t *testing.T, url string, headers map[string]string, conditions ...ResponseCondition) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	require.NoError(t, err)

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := newClient()

	var lastErr error
	const (
		maxAttempts = 10
		delay       = 200 * time.Millisecond
	)

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		res, err := client.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(delay)
			continue
		}

		tr := &TestResponse{res: res}

		if attempt == maxAttempts {
			// final attempt: real t, in the test goroutine, for the real failure message
			if conditionsHold(t, tr, conditions) {
				return
			}
		} else if conditionsHoldOnThrowawayT(tr, conditions) {
			return
		}

		// wait and retry
		_ = res.Body.Close()
		time.Sleep(delay)
	}

	// fail test if we never satisfied conditions
	require.NoError(t, lastErr, "conditions not met after %d attempts", maxAttempts)
	t.Fatalf("conditions not met after %d attempts", maxAttempts)
}

func conditionsHold(t *testing.T, tr *TestResponse, conditions []ResponseCondition) bool {
	for _, cond := range conditions {
		cond(t, tr)
		if t.Failed() {
			return false
		}
	}
	return true
}

// conditionsHoldOnThrowawayT keeps a failure on a non-final attempt from reaching the test. A
// condition that fails with require ends its goroutine with runtime.Goexit, so the conditions run in
// their own goroutine and a Goexit counts as a failed attempt.
func conditionsHoldOnThrowawayT(tr *TestResponse, conditions []ResponseCondition) bool {
	held := make(chan bool)
	go func() {
		ok := false
		defer func() { held <- ok }()
		ok = conditionsHold(&testing.T{}, tr, conditions)
	}()
	return <-held
}

func Request(t *testing.T, method, url string, headers map[string]string, body io.Reader, conditions ...ResponseCondition) {
	req, err := http.NewRequest(method, url, body)
	require.NoError(t, err)

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := newClient()

	res, err := client.Do(req)
	require.NoError(t, err)

	tr := &TestResponse{res: res}
	for _, cond := range conditions {
		cond(t, tr)
	}
}

func Handler(t *testing.T, method string, url string, headers map[string]string, body string, handler http.Handler, conditions ...ResponseCondition) {
	r, err := http.NewRequest(method, url, strings.NewReader(body))
	require.NoError(t, err)

	for k, v := range headers {
		r.Header.Set(k, v)
	}

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, r)

	tr := &TestResponse{res: rr.Result()}
	for _, cond := range conditions {
		cond(t, tr)
	}
}

func HasStatusCode(status int) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		assert.Equal(t, status, tr.res.StatusCode, string(tr.GetBody()))
	}
}

func HasHeader(name, value string) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		v := tr.res.Header.Get(name)
		assert.Equal(t, value, v)
	}
}

func HasHeaderXor(name string, values ...string) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		v := tr.res.Header.Get(name)
		matched := ""
		for _, exp := range values {
			if v == exp {
				if matched != "" {
					require.Fail(t, fmt.Sprintf("header '%v' matches at least two values: '%v' and '%v'", name, matched, exp))
				}
				matched = exp
			}
		}
		if matched == "" {
			require.Fail(t, fmt.Sprintf("header '%v' value '%v' does not match one of: %v", name, v, values))
		}
	}
}

func HasBody(expected string) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		body := string(tr.GetBody())
		assert.Equal(t, expected, body)
	}
}

func AssertBody(assert func(t *testing.T, body string)) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		assert(t, string(tr.GetBody()))
	}
}

func BodyContains(s string) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		body := string(tr.GetBody())
		assert.Contains(t, body, s)
	}
}

func BodyMatch(regexp string) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		body := string(tr.GetBody())
		assert.Regexp(t, regexp, body)
	}
}

func BodyContainsData(expected map[string]interface{}) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		var test func(expected, actual any)
		test = func(expected any, actual any) {
			if actual == nil {
				assert.Fail(t, "expected a non-nil actual")
				return
			}
			switch e := expected.(type) {
			case map[string]any:
				assert.IsType(t, e, actual)
				m := actual.(map[string]any)
				for k, v := range e {
					assert.Contains(t, m, k)
					if _, ok := m[k]; !ok {
						continue
					}
					test(v, m[k])
				}
			case []any:
				assert.IsType(t, e, actual)
				assert.Len(t, actual, len(e))
				for i, v := range e {
					test(v, actual.([]any)[i])
				}
			default:
				assert.Equal(t, expected, actual)
			}
		}

		body := tr.GetBody()
		var actual map[string]interface{}
		err := json.Unmarshal(body, &actual)
		assert.NoError(t, err)
		test(expected, actual)
	}
}

func IsTls(commonName string) ResponseCondition {
	return func(t *testing.T, tr *TestResponse) {
		assert.NotNil(t, tr.res.TLS)
		assert.Len(t, tr.res.TLS.PeerCertificates, 2)
		assert.Equal(t, commonName, tr.res.TLS.PeerCertificates[0].Subject.CommonName)
	}
}

func (tr *TestResponse) GetBody() []byte {
	if tr.body != nil {
		return tr.body
	}
	var err error
	tr.body, err = io.ReadAll(tr.res.Body)
	if err != nil {
		return []byte(err.Error())
	}
	return tr.body
}

func newClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
				VerifyPeerCertificate: func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
					for _, rawCert := range rawCerts {
						c, _ := x509.ParseCertificate(rawCert)
						if c.Issuer.CommonName == "Mokapi MockServer" {
							return nil
						}
					}
					return fmt.Errorf("unknown certificate")
				}},
		},
	}
}
