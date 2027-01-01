package mokapi_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"mokapi/pkg/cmd/mokapi"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// The command wires the config watcher to the App, so the dashboard API shows a file that can't be parsed.
func TestMain_ServesFileThatFailedToLoad(t *testing.T) {
	output := logrus.StandardLogger().Out
	logrus.SetOutput(io.Discard)
	defer logrus.SetOutput(output)
	spec := createTempFile(t, "broken.yaml", "openapi: 3.0\npaths: [")
	port := try.GetFreePort()

	cmd := mokapi.NewCmdMokapi()
	// no health server: it would use the default port 8080. No search: the test stops Mokapi before
	// the search index is ready.
	cmd.SetArgs([]string{
		"--providers-file-filename", spec,
		"--api-port", fmt.Sprint(port),
		"--no-health-enabled",
		"--no-api-search-enabled",
	})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error)
	go func() { stopped <- cmd.ExecuteWithContext(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-stopped)
	}()

	try.WaitFor(t, func() bool {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/configs", port))
		if err != nil {
			return false
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return strings.Contains(string(body), `broken.yaml","provider":"file"`) && strings.Contains(string(body), `"error":{`)
	})
}

// startupReport is the part of GET /api/system/config this test reads.
type startupReport struct {
	ConfigFile string   `json:"configFile"`
	Searched   []string `json:"searched"`
	Values     []struct {
		Key      string `json:"key"`
		Value    string `json:"value"`
		Source   string `json:"source"`
		Name     string `json:"name"`
		Replaces []struct {
			Source string `json:"source"`
			Name   string `json:"name"`
			Value  string `json:"value"`
		} `json:"replaces"`
	} `json:"values"`
}

// The command wires the startup report to the dashboard API. Mokapi starts with every kind of secret
// in the config and the report shows where each value comes from, but none of the secrets.
// The acceptance suite builds the server without the CLI, so this test covers the wiring.
func TestMain_ServesHowItWasStarted(t *testing.T) {
	output := logrus.StandardLogger().Out
	logrus.SetOutput(io.Discard)
	defer logrus.SetOutput(output)

	// a marker is text in front of the PEM block, which the parser skips, or inside a value that is never parsed
	secrets := map[string]string{}
	marked := func(name, content string) string {
		marker := "SECRET_" + name
		secrets[name] = marker
		return marker + "\n" + content
	}
	// a URL with credentials, a query value and a fragment that no one may see
	secretUrl := func(name, base string) string {
		secrets[name+"_PASSWORD"] = "PW_" + name
		secrets[name+"_QUERY"] = "QUERY_" + name
		secrets[name+"_FRAGMENT"] = "FRAGMENT_" + name
		return fmt.Sprintf("%s?token=QUERY_%s#FRAGMENT_%s", strings.Replace(base, "://", "://user_"+name+":PW_"+name+"@", 1), name, name)
	}
	// nothing listens on these ports, so the providers fail at once and don't need the network
	unused := func() string { return fmt.Sprintf("127.0.0.1:%d", try.GetFreePort()) }

	caCert, caKey := newTestCertificate(t, true)
	staticCert, staticKey := newTestCertificate(t, false)
	dir := t.TempDir()
	keyFromFlag := filepath.Join(dir, "key-from-flag.pem")
	require.NoError(t, os.WriteFile(keyFromFlag, []byte(marked("ROOT_CA_KEY_FILE_FLAG", caKey)), 0o600))
	secrets["ROOT_CA_KEY_BODY"] = strings.Split(caKey, "\n")[1]
	secrets["STATIC_KEY_BODY"] = strings.Split(staticKey, "\n")[1]

	spec := createTempFile(t, "petstore.yaml", "openapi: 3.0.0\ninfo:\n  title: Petstore\n  version: '1'\npaths: {}\n")
	file := map[string]any{
		"log": map[string]any{"level": "warn"},
		// replaced by the environment, which the flag replaces again
		"rootCaCert": marked("ROOT_CA_CERT", caCert),
		"rootCaKey":  marked("ROOT_CA_KEY_FILE", caKey),
		"certificates": map[string]any{"static": []any{
			map[string]any{"cert": marked("STATIC_CERT", staticCert), "key": marked("STATIC_KEY", staticKey)},
		}},
		"providers": map[string]any{
			"git": map[string]any{"repositories": []any{map[string]any{
				"url": secretUrl("GIT_FILE", "https://"+unused()+"/repo.git"),
				"auth": map[string]any{"github": map[string]any{
					"appId": 1, "installationId": 2, "privateKey": marked("GITHUB_PRIVATE_KEY", "not a key"),
				}},
			}}},
			"http": map[string]any{
				"urls":  []any{secretUrl("HTTP_FILE", "http://"+unused()+"/a.yaml")},
				"proxy": secretUrl("PROXY_FILE", "http://"+unused()),
				"ca":    marked("HTTP_CA", "not a certificate"),
			},
			"npm": map[string]any{"packages": []any{map[string]any{"name": secretUrl("NPM_FILE", "npm://"+unused()+"/pkg")}}},
		},
		"configs": []any{map[string]any{"openapi": "3.0.0", "info": map[string]any{"title": marked("INLINE_CONFIG_FILE", "x")}}},
	}
	data, err := yaml.Marshal(file)
	require.NoError(t, err)
	configFile := createTempFile(t, "mokapi.yaml", string(data))

	t.Setenv("MOKAPI_LOG_LEVEL", "info")
	t.Setenv("MOKAPI_EVENT_STORE_DEFAULT_SIZE", "500")
	t.Setenv("MOKAPI_ROOT_CA_KEY", marked("ROOT_CA_KEY_ENV", caKey))
	t.Setenv("MOKAPI_PROVIDERS_HTTP_PROXY", secretUrl("PROXY_ENV", "http://"+unused()))

	port := try.GetFreePort()
	cmd := mokapi.NewCmdMokapi()
	cmd.SetArgs([]string{
		"--config-file", configFile,
		"--log-level", "debug",
		"--api-port", fmt.Sprint(port),
		"--no-health-enabled",
		"--no-mcp-server-enabled",
		"--no-api-search-enabled",
		"--root-ca-key", "file://" + keyFromFlag,
		"--providers-git-url", secretUrl("GIT_FLAG", "https://"+unused()+"/repo.git"),
		"--config", `{"openapi":"3.0.0","info":{"title":"` + marked("INLINE_CONFIG_FLAG", "x") + `"}}`,
		// the list flag --config takes every value that follows, until "--"
		"--",
		spec,
		secretUrl("HTTP_ARG", "http://"+unused()+"/b.yaml"),
		secretUrl("GIT_ARG", "git+https://"+unused()+"/repo.git"),
		secretUrl("NPM_ARG", "npm://"+unused()+"/pkg"),
	})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error)
	go func() { stopped <- cmd.ExecuteWithContext(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-stopped)
	}()

	var status int
	var body []byte
	try.WaitFor(t, func() bool {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/system/config", port))
		if err != nil {
			return false
		}
		defer res.Body.Close()
		status = res.StatusCode
		body, _ = io.ReadAll(res.Body)
		return true
	})

	require.Equal(t, http.StatusOK, status)
	for name, secret := range secrets {
		require.NotContains(t, string(body), secret, "the report shows %s", name)
	}

	var report startupReport
	require.NoError(t, json.Unmarshal(body, &report))
	require.Equal(t, configFile, report.ConfigFile)
	require.Empty(t, report.Searched)

	byKey := map[string]int{}
	for i, v := range report.Values {
		byKey[v.Key] = i
	}
	value := func(key string) int {
		i, ok := byKey[key]
		require.True(t, ok, "no value for %s", key)
		return i
	}

	// one value set three times: the flag wins over the environment and the file
	logLevel := report.Values[value("log.level")]
	require.Equal(t, "debug", logLevel.Value)
	require.Equal(t, "cli", logLevel.Source)
	require.Equal(t, "--log-level", logLevel.Name)
	require.Len(t, logLevel.Replaces, 2)
	require.Equal(t, "env", logLevel.Replaces[0].Source)
	require.Equal(t, "MOKAPI_LOG_LEVEL", logLevel.Replaces[0].Name)
	require.Equal(t, "info", logLevel.Replaces[0].Value)
	require.Equal(t, "file", logLevel.Replaces[1].Source)
	require.Equal(t, "warn", logLevel.Replaces[1].Value)

	eventStoreSize := report.Values[value("event.store.default.size")]
	require.Equal(t, "500", eventStoreSize.Value)
	require.Equal(t, "env", eventStoreSize.Source)
	require.Equal(t, "MOKAPI_EVENT_STORE_DEFAULT_SIZE", eventStoreSize.Name)

	require.Equal(t, "cli", report.Values[value("api.port")].Source)

	filename := report.Values[value("providers.file.filenames[0]")]
	require.Equal(t, spec, filename.Value)
	require.Equal(t, "arg", filename.Source)
}

// newTestCertificate returns a self-signed certificate and its private key, both PEM encoded.
func newTestCertificate(t *testing.T, ca bool) (cert, key string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "localhost"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		DNSNames:              []string{"localhost"},
		IsCA:                  ca,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	require.NoError(t, err)
	keyDer, err := x509.MarshalPKCS8PrivateKey(k)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDer}))
}

// The warnings come after the log options are applied, so the test starts Mokapi as a whole.
func TestMain_WarnsAboutDotSyntax(t *testing.T) {
	output := logrus.StandardLogger().Out
	logrus.SetOutput(io.Discard)
	defer logrus.SetOutput(output)
	hook := logtest.NewGlobal()
	defer logrus.StandardLogger().ReplaceHooks(make(logrus.LevelHooks))
	t.Setenv("MOKAPI_Log.Level", "info")

	cmd := mokapi.NewCmdMokapi()
	cmd.SetArgs([]string{
		"--api.port", fmt.Sprint(try.GetFreePort()),
		"--no-health-enabled",
		"--no-api-search-enabled",
	})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error)
	go func() { stopped <- cmd.ExecuteWithContext(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-stopped)
	}()

	hasWarning := func(text string) bool {
		for _, e := range hook.AllEntries() {
			if e.Level == logrus.WarnLevel && e.Message == text {
				return true
			}
		}
		return false
	}
	try.WaitFor(t, func() bool {
		return hasWarning("DEPRECATED: '--api.port' will be removed in Mokapi 2.0, use '--api-port' instead") &&
			hasWarning("DEPRECATED: 'MOKAPI_Log.Level' will be removed in Mokapi 2.0, use 'MOKAPI_LOG_LEVEL' instead")
	})
}
