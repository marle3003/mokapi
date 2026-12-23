package dynamic

import (
	"crypto/md5"
	"encoding/hex"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	log "github.com/sirupsen/logrus"
)

// PlaygroundProvider is the Provider of scripts that run from the dashboard playground.
const PlaygroundProvider = "playground"

type ConfigInfo struct {
	Provider    string
	Url         *url.URL
	Checksum    []byte
	Time        time.Time
	inner       *ConfigInfo
	Tags        []string
	ContentType string
}

func (ci *ConfigInfo) Path() string {
	if ci.Url == nil {
		return ""
	}

	if len(ci.Url.Opaque) > 0 {
		return ci.Url.Opaque
	}
	u := ci.Url
	path, _ := url.PathUnescape(ci.Url.Path)
	query, _ := url.QueryUnescape(ci.Url.RawQuery)
	var sb strings.Builder
	if len(u.Scheme) > 0 {
		sb.WriteString(u.Scheme + ":")
	}
	if len(u.Scheme) > 0 || len(u.Host) > 0 {
		sb.WriteString("//")
	}
	if len(u.Host) > 0 {
		sb.WriteString(u.Host)
	}
	sb.WriteString(path)
	if len(query) > 0 {
		sb.WriteString("?" + query)
	}
	return sb.String()
}

func (ci *ConfigInfo) Inner() *ConfigInfo {
	return ci.inner
}

func (ci *ConfigInfo) Update(checksum []byte) {
	ci.Time = time.Now()
	ci.Checksum = checksum
}

func (ci *ConfigInfo) Key() string {
	if ci.Url == nil {
		return ""
	}

	hash := md5.New()
	hash.Write([]byte(ci.Url.String()))
	s := hex.EncodeToString(hash.Sum(nil))
	id, err := uuid.FromBytes([]byte(s[0:16]))
	if err != nil {
		log.Errorf("generate config key '%v' failed: %v", ci.Url.String(), err)
	}
	return id.String()
}

func (ci *ConfigInfo) Kernel() *ConfigInfo {
	current := ci
	for {
		next := current.Inner()
		if next == nil {
			return current
		}
		current = next
	}
}

func (ci *ConfigInfo) Match(u *url.URL) bool {
	current := ci
	for {
		if current.Url.String() == u.String() {
			return true
		}

		next := current.Inner()
		if next == nil {
			return false
		}
		current = next
	}
}
