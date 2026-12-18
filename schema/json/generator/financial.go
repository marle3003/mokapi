package generator

import (
	"fmt"
	"math"
	"mokapi/schema/json/schema"
	"strconv"
	"strings"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/brianvoe/gofakeit/v7/data"
)

type currency struct {
	code string
	name string
}

var currencies map[string]currency

func financials() []*Node {
	return []*Node{
		{
			Name:       "currency",
			Attributes: []string{"currency"},
			Fake:       fakeCurrency,
			Children: []*Node{
				{
					Name:       "code",
					Attributes: []string{"code"},
					Fake:       fakeCurrencyCode,
				},
				{
					Name:       "name",
					Attributes: []string{"name"},
					DependsOn:  []string{"code"},
					Fake:       fakeCurrencyName,
				},
			},
		},
		{
			Name:       "price",
			Attributes: []string{"price", "priceValue", "priceAmount", "amount", "total"},
			Fake:       fakePriceValue,
		},
		{
			Name:       "creditcard",
			Fake:       fakeCreditCard,
			Attributes: []string{"creditcard"},
		},
	}
}

func fakeCurrency(r *Request) (any, error) {
	if r.Schema.IsObject() {
		code, _ := fakeCurrencyCode(r)
		name, _ := fakeCurrencyName(r)
		return map[string]any{
			"code": code,
			"name": name,
		}, nil
	}
	return fakeCurrencyCode(r)
}

// fakeCurrencyCode follows the country of the record but never chooses one, a currency is also
// used for prices and accounts that have nothing to do with a location.
func fakeCurrencyCode(r *Request) (any, error) {
	var v string
	if c := existingLocation(r); c != nil {
		v = c.currency
	} else {
		v = gofakeit.CurrencyShort()
	}
	r.Context.Values["currency"] = v
	return v, nil
}

func fakeCurrencyName(r *Request) (any, error) {
	if code, ok := r.Context.Values["currency"]; ok {
		ensureCurrencies()
		return currencies[code.(string)].name, nil
	}
	return gofakeit.Currency(), nil
}

func ensureCurrencies() {
	if currencies == nil {
		currencies = map[string]currency{}
		long := data.Currency["long"]
		for i, v := range data.Currency["short"] {
			c := currency{
				code: v,
				name: long[i],
			}
			currencies[c.code] = c
		}
	}
}

// Defaults for an amount of money without minimum or maximum.
const (
	defaultMinPrice = 1.0
	defaultMaxPrice = 1000.0
	// cent is the step of a price with two decimals.
	cent = 0.01
)

// fakePriceValue returns an amount of money between 1 and 1000 with two decimals. Bounds and
// multipleOf of the schema win. As a string it is formatted with two decimals, e.g. "49.90".
func fakePriceValue(r *Request) (any, error) {
	s := r.Schema
	switch {
	case s.IsInteger():
		v, err := fakeMoneyAmount(s, 1)
		if err != nil {
			return nil, err
		}
		if s.Format == "int32" {
			return int32(v), nil
		}
		return int64(v), nil
	case s.IsString():
		v, err := fakeMoneyAmount(s, cent)
		if err != nil {
			return nil, err
		}
		text := strconv.FormatFloat(v, 'f', 2, 64)
		if _, ok := firstFitting(s, text); !ok {
			return nil, NotSupported
		}
		return text, nil
	case s.IsAny() || s.IsNumber():
		return fakeMoneyAmount(s, cent)
	}
	return nil, NotSupported
}

// fakeMoneyAmount draws a multiple of the step within the bounds of the schema. The step is a
// cent, 1 for an integer or the multipleOf of the schema.
func fakeMoneyAmount(s *schema.Schema, step float64) (float64, error) {
	if s != nil && s.MultipleOf != nil {
		step = *s.MultipleOf
	}
	b, err := priceBounds(s)
	if err != nil {
		return 0, err
	}
	first, last := b.indexRange(step)
	if first > last {
		return 0, fmt.Errorf("no valid multiple of %v in range %v to %v in %s", step, b.min, b.max, s)
	}
	if s != nil && s.MultipleOf != nil {
		return drawExactMultiple(first, last, step), nil
	}
	n := gofakeit.Number(int(first), int(last))
	// rounding removes the float error of a product like 7 * 0.01
	return math.Round(float64(n)*step*1e8) / 1e8, nil
}

// maxMultipleAttempts limits the redraws in drawExactMultiple.
const maxMultipleAttempts = 20

// drawExactMultiple draws an index between first and last and returns index*step. The parser
// checks multipleOf with a plain division, so a few multiples of a decimal step such as 0.05
// (e.g. 1.2, which is 23.999999999999996 steps) are rejected in either spelling of the number.
// Such a draw is repeated.
func drawExactMultiple(first, last, step float64) float64 {
	var v float64
	for i := 0; i < maxMultipleAttempts; i++ {
		n := float64(gofakeit.Number(int(first), int(last)))
		product := n * step
		for _, v = range []float64{math.Round(product*1e8) / 1e8, product} {
			if q := v / step; q == math.Trunc(q) {
				return v
			}
		}
	}
	return v
}

type bounds struct {
	min, max                   float64
	minExclusive, maxExclusive bool
}

// priceBounds returns the bounds of the schema. A bound that is not given uses the default. If
// a single bound conflicts with the default of the other side, the other side is moved so the
// range keeps its default width, e.g. minimum 5000 gives 5000 to 6000. A positive maximum below
// the default minimum gives a range from 0 instead, e.g. maximum 0.5 gives 0 to 0.5.
func priceBounds(s *schema.Schema) (bounds, error) {
	b := bounds{min: defaultMinPrice, max: defaultMaxPrice}
	if s == nil {
		return b, nil
	}
	hasMin := s.Minimum != nil || s.ExclusiveMinimum != nil
	hasMax := s.Maximum != nil || s.ExclusiveMaximum != nil

	if s.Minimum != nil {
		b.min = *s.Minimum
		b.minExclusive = s.ExclusiveMinimum != nil && !s.ExclusiveMinimum.IsA() && s.ExclusiveMinimum.B
	}
	if s.ExclusiveMinimum != nil && s.ExclusiveMinimum.IsA() {
		b.min, b.minExclusive = s.ExclusiveMinimum.A, true
	}
	if s.Maximum != nil {
		b.max = *s.Maximum
		b.maxExclusive = s.ExclusiveMaximum != nil && !s.ExclusiveMaximum.IsA() && s.ExclusiveMaximum.B
	}
	if s.ExclusiveMaximum != nil && s.ExclusiveMaximum.IsA() {
		b.max, b.maxExclusive = s.ExclusiveMaximum.A, true
	}

	width := defaultMaxPrice - defaultMinPrice + 1
	if hasMin && !hasMax && b.min > b.max {
		b.max = b.min + width
	}
	if hasMax && !hasMin && b.min > b.max {
		b.min = b.max - width
		if b.max > 0 {
			// a price below the default minimum, such as maximum 0.5, starts at 0
			b.min = 0
		}
	}
	if err := validateRange(b.min, b.max); err != nil {
		return bounds{}, fmt.Errorf("%w in %s", err, s)
	}
	return b, nil
}

// indexRange returns the first and last index n for which n*step is within the bounds.
func (b bounds) indexRange(step float64) (first, last float64) {
	// a quotient like 1.1/0.01 = 110.00000000000001 must not count as a fraction
	const tolerance = 1e-9
	first = math.Ceil(b.min/step - tolerance)
	if b.minExclusive && first*step <= b.min+tolerance*step {
		first++
	}
	last = math.Floor(b.max/step + tolerance)
	if b.maxExclusive && last*step >= b.max-tolerance*step {
		last--
	}
	return first, last
}

func fakeCreditCard(r *Request) (any, error) {
	s := r.Schema

	if s != nil && len(s.Pattern) > 0 {
		return nil, NotSupported
	}

	minLength := 15
	maxLength := 19
	if s != nil {
		if s.MinLength != nil {
			minLength = *s.MinLength
		}
		if s.MaxLength != nil {
			maxLength = *s.MaxLength
		}
		if s.Minimum != nil {
			minLength = len(strconv.Itoa(int(*s.Minimum)))
		}
		if s.Maximum != nil {
			maxLength = len(strconv.Itoa(int(*s.Maximum)))
		}
	}
	n := gofakeit.Number(minLength, maxLength) - 1
	// major industry identifier
	mii := gofakeit.Number(1, 9)
	result := fmt.Sprintf("%d%s", mii, gofakeit.Numerify(strings.Repeat("#", n)))

	if s.IsString() {
		return result, nil
	}
	if s.IsInteger() || s.IsNumber() {
		return strconv.Atoi(result)
	}

	return nil, NotSupported
}
