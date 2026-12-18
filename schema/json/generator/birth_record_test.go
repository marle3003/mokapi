package generator

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newBirthRequest(level int) *Request {
	return &Request{Context: newContext(), level: level}
}

func TestBirthRecord(t *testing.T) {
	t.Run("no age before an age was generated", func(t *testing.T) {
		r := newBirthRequest(1)

		_, ok := storedAge(r)

		require.False(t, ok)
		require.False(t, r.Context.Has(birthKey))
	})

	t.Run("stored age is sticky within one object", func(t *testing.T) {
		r := newBirthRequest(1)

		storeAge(r, 42)

		for i := 0; i < 3; i++ {
			age, ok := storedAge(r)
			require.True(t, ok)
			require.Equal(t, 42, age)
		}
	})

	t.Run("the age of another object level is ignored", func(t *testing.T) {
		r := newBirthRequest(1)
		storeAge(r, 42)

		_, ok := storedAge(newBirthRequestWith(r.Context, 2))

		require.False(t, ok)
	})

	t.Run("age stored in a nested level is discarded on Restore", func(t *testing.T) {
		r := newBirthRequest(2)

		r.Context.Snapshot()
		storeAge(r, 42)
		r.Context.Restore()

		_, ok := storedAge(r)
		require.False(t, ok)
	})

	t.Run("a foreign value under the key is ignored", func(t *testing.T) {
		r := newBirthRequest(1)
		r.Context.Values[birthKey] = "x"

		_, ok := storedAge(r)

		require.False(t, ok)
	})

	t.Run("the last stored age wins", func(t *testing.T) {
		r := newBirthRequest(1)
		storeAge(r, 10)
		storeAge(r, 20)

		age, _ := storedAge(r)
		require.Equal(t, 20, age)
	})
}

func newBirthRequestWith(ctx *Context, level int) *Request {
	return &Request{Context: ctx, level: level}
}

// ageOn returns the full years between a birth date and a day, the way a person counts them.
func ageOn(birth, day time.Time) int {
	years := day.Year() - birth.Year()
	if day.Month() < birth.Month() || (day.Month() == birth.Month() && day.Day() < birth.Day()) {
		years--
	}
	return years
}

func TestDobForAge(t *testing.T) {
	date := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 15, 30, 0, 0, time.UTC) }

	testcases := []struct {
		name string
		now  time.Time
	}{
		{"an ordinary day", date(2026, time.December, 18)},
		{"new year", date(2026, time.January, 1)},
		{"last day of the year", date(2026, time.December, 31)},
		{"29 February", date(2024, time.February, 29)},
		{"28 February before a leap day", date(2025, time.February, 28)},
		{"1 March after a leap day", date(2025, time.March, 1)},
		{"1 March in a leap year", date(2024, time.March, 1)},
	}
	for _, tc := range testcases {
		for _, age := range []int{0, 1, 4, 36, 99, 100} {
			t.Run(tc.name, func(t *testing.T) {
				for seed := int64(1); seed <= 100; seed++ {
					Seed(seed)

					dob := dobForAge(age, tc.now)

					require.Equal(t, age, ageOn(dob, tc.now), "age %v on %v: %v", age, tc.now.Format("2006-01-02"), dob.Format("2006-01-02"))
					require.Equal(t, time.UTC, dob.Location())
				}
			})
		}
	}

	t.Run("every day of the year is reachable", func(t *testing.T) {
		now := date(2026, time.December, 18)
		seen := map[string]bool{}
		for seed := int64(1); seed <= 3000; seed++ {
			Seed(seed)
			seen[dobForAge(30, now).Format("2006-01-02")] = true
		}

		require.True(t, seen["1996-12-18"], "the birthday itself")
		require.True(t, seen["1995-12-19"], "the day after the previous birthday")
		require.False(t, seen["1995-12-18"], "turns 31 on this day")
		require.False(t, seen["1996-12-19"], "turns 30 tomorrow")
	})

	t.Run("a person of age 0 is born within the last year", func(t *testing.T) {
		Seed(1)
		now := date(2026, time.December, 18)

		dob := dobForAge(0, now)

		require.False(t, dob.After(now))
		require.True(t, dob.After(now.AddDate(-1, 0, 0)))
	})
}
