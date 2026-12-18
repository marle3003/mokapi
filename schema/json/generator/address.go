package generator

import (
	"fmt"
	"mokapi/schema/json/schema"
	"strconv"
	"strings"

	"github.com/brianvoe/gofakeit/v7"
)

func addresses() []*Node {
	return []*Node{
		{
			Name:       "address",
			Attributes: []string{"address"},
			DependsOn:  []string{locationKey},
			Fake:       fakeAddress,
			Children: append([]*Node{
				{
					Name:       "co",
					Attributes: []string{"co"},
					Fake:       fakePersonName,
				},
				{
					Name:       "line1",
					Attributes: []string{"line1"},
					Fake:       fakePersonName,
				},
				{
					Name:       "line2",
					Attributes: []string{"line2"},
					DependsOn:  []string{locationKey},
					Fake:       fakeStreet,
				},
				{
					Name:       "line3",
					Attributes: []string{"line3"},
					DependsOn:  []string{locationKey},
					Fake:       fakeAddressLine3,
				},
				{
					Name:       "floor",
					Attributes: []string{"floor"},
					Fake:       fakeFloor,
					Children: []*Node{
						{
							Name:       "door",
							Attributes: []string{"door"},
							Fake:       fakeRoom,
						},
					},
				},
				{
					Name:       "room",
					Attributes: []string{"door", "apartment", "suite", "flat", "room"},
					Fake:       fakeRoom,
				},
			},
				personal[0].Children...,
			),
		},
		{
			Name:       "co",
			Attributes: []string{"coAddress"},
			Fake:       fakePersonName,
		},
		{
			Name:       "street",
			Attributes: []string{"street"},
			DependsOn:  []string{locationKey},
			Fake:       fakeStreet,
		},
		{
			Name:       "city",
			Attributes: []string{"city", "locality"},
			DependsOn:  []string{locationKey},
			Fake:       fakeCity,
		},
		{
			Name:       "state",
			Attributes: []string{"state", "region", "province"},
			DependsOn:  []string{"city"},
			Fake:       fakeState,
		},
		{
			Name:       "zip",
			Attributes: []string{"zip", "zipCode", "postcode", "postal", "postalCode"},
			DependsOn:  []string{locationKey, "city"},
			Fake:       fakePostcode,
		},
		{
			Name:       "house",
			Attributes: []string{"house", "houseNumber", "building", "buildingNumber"},
			Fake:       fakeHouseNumber,
		},
	}
}

func fakeStreet(r *Request) (any, error) {
	v, ok := randomStreet(locationOf(r), r.Schema)
	if !ok {
		return nil, NotSupported
	}
	r.Context.Values["street"] = v
	return v, nil
}

// randomStreet returns a street with a house number of the country that fits the schema.
func randomStreet(c *country, s *schema.Schema) (string, bool) {
	number := gofakeit.Number(1, 200)
	streets := fitting(c.streets, s, func(name string) string { return c.street(name, number) })
	if len(streets) == 0 {
		return "", false
	}
	return c.street(pick(streets), number), true
}

// cityLine is the last line of an address: city, state code and zip.
func cityLine(ct city) string {
	return fmt.Sprintf("%v %v %v", ct.name, ct.state.code, ct.zip)
}

func fakeCity(r *Request) (any, error) {
	var v any
	var err error
	s := r.Schema
	if s.IsAny() || s.IsString() {
		c := locationOf(r)
		cities := fitting(c.cities, s, func(ct city) string { return ct.name })
		if len(cities) == 0 {
			return nil, NotSupported
		}
		v = pick(cities).name
	} else if s.IsInteger() {
		v, err = newPostCode(s)
	} else {
		return nil, NotSupported
	}
	if err != nil {
		return nil, err
	}
	r.Context.Values["city"] = v
	return v, nil
}

// fakeState follows the country of the record, it never chooses one: a state is also the
// status of an order or a workflow. It uses the state of the city already generated for the
// record, or the state of a random city of the country.
func fakeState(r *Request) (any, error) {
	c := existingLocation(r)
	if c == nil {
		return nil, NotSupported
	}
	var st state
	if ct := c.cityNamed(r.Context.Values["city"]); ct != nil {
		st = ct.state
	} else {
		st = pick(c.cities).state
	}
	v, ok := nameOrCode(r.Schema, st.name, st.code)
	if !ok {
		return nil, NotSupported
	}
	return v, nil
}

// fakePostcode uses the zip of the city already generated for the record. If there is none, or
// the city is not part of the country, it generates a zip in the format of the country. A zip
// that does not fit the length or range of the schema is replaced by a random one.
func fakePostcode(r *Request) (any, error) {
	s := r.Schema
	if s != nil && s.Pattern != "" {
		return nil, NotSupported
	}
	c := locationOf(r)
	var zip string
	if ct := c.cityNamed(r.Context.Values["city"]); ct != nil {
		zip = ct.zip
	} else {
		zip = generateZip(c.zipFormat)
	}

	var v any = zip
	if s.IsInteger() || s.IsNumber() {
		n, err := strconv.Atoi(zip)
		if err != nil {
			return newPostCode(s)
		}
		v = n
		if s.IsNumber() {
			v = float64(n)
		}
	}
	if _, err := validate(v, r); err != nil {
		return newPostCode(s)
	}
	return v, nil
}

// generateZip replaces # with a digit and ? with an upper case letter.
func generateZip(format string) string {
	var sb strings.Builder
	for _, ch := range format {
		switch ch {
		case '#':
			sb.WriteRune('0' + rune(gofakeit.Number(0, 9)))
		case '?':
			sb.WriteRune('A' + rune(gofakeit.Number(0, 25)))
		default:
			sb.WriteRune(ch)
		}
	}
	return sb.String()
}

func newPostCode(s *schema.Schema) (any, error) {
	if s == nil || s.IsAny() {
		s = &schema.Schema{Type: []string{"string"}}
	}
	if s.Pattern != "" {
		return nil, NotSupported
	}
	minLength := 4
	maxLength := 6
	if s.IsInteger() || s.IsNumber() {
		if s.Minimum != nil {
			minLength = len(fmt.Sprintf("%v", *s.Minimum))
		}
		if s.Maximum != nil {
			maxLength = len(fmt.Sprintf("%v", *s.Maximum))
		}
	} else if s.IsString() {
		if s.MinLength != nil {
			minLength = *s.MinLength
		}
		if s.MaxLength != nil {
			maxLength = *s.MaxLength
		}
	}

	var n int
	if minLength == maxLength {
		n = minLength
	} else {
		n = gofakeit.Number(minLength, maxLength)
	}

	code := gofakeit.Numerify(strings.Repeat("#", n))
	if s.IsInteger() {
		codeN, _ := strconv.ParseInt(code, 10, 32)
		return int(codeN), nil
	} else if s.IsNumber() {
		codeN, _ := strconv.ParseInt(code, 10, 32)
		return float64(codeN), nil
	}
	return code, nil
}

func fakeAddress(r *Request) (any, error) {
	c := locationOf(r)
	ct := pick(c.cities)
	street, _ := randomStreet(c, nil)
	return map[string]any{
		"address":   fmt.Sprintf("%v, %v", street, cityLine(ct)),
		"street":    street,
		"city":      ct.name,
		"state":     ct.state.name,
		"zip":       ct.zip,
		"country":   c.name,
		"latitude":  gofakeit.Latitude(),
		"longitude": gofakeit.Longitude(),
	}, nil
}

func fakeAddressLine3(r *Request) (any, error) {
	c := locationOf(r)
	return cityLine(pick(c.cities)), nil
}

func fakeHouseNumber(r *Request) (any, error) {
	if r.Schema.IsNumber() || r.Schema.IsString() {
		n, err := fakeIntegerWithRange(r.Schema, 1, 100)
		if err != nil {
			return nil, err
		}
		if r.Schema.IsString() {
			return fmt.Sprintf("%v", n), nil
		}
		return n, nil
	}
	return gofakeit.StreetNumber(), nil
}

func fakeFloor(_ *Request) (any, error) {
	index := gofakeit.Number(0, len(floor)-1)
	return floor[index], nil
}

func fakeRoom(_ *Request) (any, error) {
	index := gofakeit.Number(0, len(room)-1)
	return room[index], nil
}

var (
	floor = []string{
		"1", "2", "3", "G", "LG", "UG", "B1", "M", "10", "PH", "R",
	}
	room = []string{
		"12A",
		"3B",
		"101",
		"7-14",
		"B2",
		"G5", // Ground floor unit 5
		"2F", // 2nd Floor
		"Unit 8",
		"Apt. 305",
		"Suite 12",
		"Flat 4",
		"PH1", // Penthouse 1
		"12B North",
		"Block C, 402",
	}
)
