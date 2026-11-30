package try

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// A condition that uses require (like AssertBody with require.Len) fails with FailNow on a
// non-final attempt. GetRequest runs those attempts with a bare &testing.T{}, so FailNow ends the
// calling goroutine with runtime.Goexit instead of letting GetRequest retry.
func TestGetRequest_RequireFailureOnNonFinalAttemptIsRetried(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			_, _ = fmt.Fprint(w, "wrong")
			return
		}
		_, _ = fmt.Fprint(w, "right")
	}))
	defer server.Close()

	completed := make(chan bool)
	go func() {
		returned := false
		// runs when GetRequest returns and also when it is aborted by runtime.Goexit
		defer func() { completed <- returned }()
		GetRequest(t, server.URL, nil, AssertBody(func(t *testing.T, body string) {
			require.Equal(t, "right", body)
		}))
		returned = true
	}()

	require.True(t, <-completed, "GetRequest was aborted by a require failure after %d request(s), expected a retry", requests.Load())
	require.Equal(t, int32(2), requests.Load())
}

// A failing GetRequest fails the test it runs in, so the failure is observed in a child process
// running this test binary.
func TestGetRequest_RequireFailureOnEveryAttemptFailsTheTestWithItsMessage(t *testing.T) {
	if os.Getenv("TRY_GETREQUEST_ALWAYS_FAILS") == "1" {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, "wrong")
		}))
		defer server.Close()
		GetRequest(t, server.URL, nil, AssertBody(func(t *testing.T, body string) {
			require.Equal(t, "right", body, "body is not right")
		}))
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), "TRY_GETREQUEST_ALWAYS_FAILS=1")
	out, err := cmd.CombinedOutput()

	require.Error(t, err, "child test should fail")
	require.Contains(t, string(out), "body is not right")
	require.NotContains(t, string(out), "runtime.Goexit")
}
