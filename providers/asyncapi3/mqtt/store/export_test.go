package store

import "time"

// SetClock replaces the clock to test message expiry without waiting. It must
// be called before clients connect.
func (s *Store) SetClock(now func() time.Time) {
	s.m.Lock()
	defer s.m.Unlock()
	s.now = now
}
