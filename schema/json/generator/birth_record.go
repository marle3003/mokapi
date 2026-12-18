package generator

import (
	"time"

	"github.com/brianvoe/gofakeit/v7"
)

// birthKey is the key in Context.Values that holds the birthRecord of the current object, so a
// birth date can be derived from the age of the same person.
const birthKey = "$birth"

// birthRecord is the age of the person an object describes. level is the object level of the
// property that wrote it: the age of an enclosing object does not belong to a nested person.
type birthRecord struct {
	level int
	age   int
}

// storeAge remembers the age of the person of the current object.
func storeAge(r *Request, age int) {
	r.Context.Values[birthKey] = birthRecord{level: r.level, age: age}
}

// storedAge returns the age stored by a property of the current object, if there is one.
func storedAge(r *Request) (int, bool) {
	record, ok := r.Context.Values[birthKey].(birthRecord)
	if !ok || record.level != r.level {
		return 0, false
	}
	return record.age, true
}

// dobForAge returns a random date of birth (midnight UTC) of a person who is age years old on
// the day of now, that is a day in (now - (age+1) years, now - age years].
func dobForAge(age int, now time.Time) time.Time {
	latest := yearsBefore(now, age)
	earliest := yearsBefore(now, age+1).AddDate(0, 0, 1)
	days := int(latest.Sub(earliest).Hours()/24) + 1
	return earliest.AddDate(0, 0, gofakeit.Number(0, days-1))
}

// yearsBefore returns the date n years before day at midnight UTC. 29 February becomes
// 28 February in a year without it, because AddDate would move it to 1 March.
func yearsBefore(day time.Time, n int) time.Time {
	year, month, d := day.Date()
	if month == time.February && d == 29 && !isLeapYear(year-n) {
		d = 28
	}
	return time.Date(year-n, month, d, 0, 0, 0, 0, time.UTC)
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}
