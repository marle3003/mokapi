package openapi

import "time"

// SetStreamWriteTimeout replaces the write timeout of stream items and returns a function that restores it.
func SetStreamWriteTimeout(d time.Duration) (restore func()) {
	old := streamWriteTimeout
	streamWriteTimeout = d
	return func() { streamWriteTimeout = old }
}
