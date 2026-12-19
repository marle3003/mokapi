package generator

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/brianvoe/gofakeit/v7"
)

var personal = []*Node{
	{
		Name:       "person",
		Attributes: []string{"person", "owner"},
		Fake:       fakePerson,
		Children: []*Node{
			{
				Name:       "name",
				Attributes: []string{"name", "fullName"},
				DependsOn:  []string{"firstname", "lastname"},
				Fake:       fakePersonName,
			},
			{
				Name:       "firstname",
				Attributes: []string{"firstname", "firstname2", "givenName"},
				DependsOn:  []string{"gender", "sex"},
				Weight:     1.0,
				Fake:       fakeFirstname,
			},
			{
				Name:       "middlename",
				Attributes: []string{"middleName"},
				DependsOn:  []string{"gender", "sex"},
				Weight:     1.0,
				Fake:       fakeMiddlename,
			},
			{
				Name:       "lastname",
				Attributes: []string{"lastname", "familyName", "surname"},
				Weight:     1.0,
				Fake:       fakeLastname,
			},
			{
				Name:       "sex",
				Attributes: []string{"sex", "gender"},
				Weight:     1.0,
				Fake:       fakeGender,
			},
			{
				Name:       "age",
				Attributes: []string{"age"},
				Weight:     0.5,
				Fake:       fakeAgeWithDefaultRange(1, 100),
			},
			{
				Name:       "birthday",
				Attributes: []string{"birthday", "birth", "birthdayDate", "birthDate", "dateOfBirth"},
				DependsOn:  []string{"age"},
				Weight:     0.5,
				Fake:       fakeBirthday,
			},
			{
				Name:       "title",
				Attributes: []string{"title"},
				DependsOn:  []string{"gender", "sex"},
				Fake:       fakePersonTitle,
			},
			{
				Name:       "alias",
				Attributes: []string{"alias"},
				DependsOn:  []string{"firstname", "lastname", "name"},
				Fake:       fakePersonAlias,
			},
			{
				Name:       "aliases",
				Attributes: []string{"aliases"},
				DependsOn:  []string{"firstname", "lastname", "name"},
				Fake:       fakePersonAliases,
			},
		},
	},
	{
		Name:       "sex",
		Attributes: []string{"sex", "gender"},
		Fake:       fakeGender,
	},
	{
		Name:       "phone",
		Attributes: []string{"phone", "phoneNumber"},
		DependsOn:  []string{locationKey},
		Fake:       fakePhone,
	},
	{
		Name:       "fax",
		Attributes: []string{"fax", "faxNumber"},
		DependsOn:  []string{locationKey},
		Fake:       fakePhone,
	},
	{
		Name:       "contact",
		Attributes: []string{"contact"},
		DependsOn:  []string{"firstname", "lastname", locationKey},
		Children: []*Node{
			{
				Name:       "phone",
				Attributes: []string{"phone", "phoneNumber"},
				Weight:     0.5,
				Fake:       fakePhone,
			},
			{
				Name:       "email",
				Attributes: []string{"email", "emailAddress"},
				DependsOn:  emailDependencies,
				Weight:     0.5,
				Fake:       fakeEmail,
			},
			{
				Name:       "type",
				Attributes: []string{"type"},
				Fake:       fakeContactType,
			},
		},
		Fake: fakeContact,
	},
}

func fakePersonName(r *Request) (any, error) {
	var err error

	first, ok := r.Context.Values["firstname"]
	if !ok {
		first, err = fakeFirstname(r)
		if err != nil {
			return nil, err
		}
	}
	middle := r.Context.Values["middlename"]
	last, ok := r.Context.Values["lastname"]
	if !ok {
		last, err = fakeLastname(r)
		if err != nil {
			return nil, err
		}
	}

	if middle != nil {
		return fmt.Sprintf("%s %s %s", first, middle, last), nil
	}

	return fmt.Sprintf("%s %s", first, last), nil
}

func fakeFirstname(r *Request) (any, error) {
	if v, ok := r.Context.valueAt("firstname", r.level); ok {
		return v, nil
	}

	v, err := fakeGender(r)
	if err != nil {
		return nil, err
	}
	sex := v.(string)

	pool := femaleFirstNames
	if sex[0] == 'm' {
		pool = maleFirstNames
	}

	index := gofakeit.Number(0, len(pool)-1)
	firstname := pool[index]
	r.Context.Values["firstname"] = firstname
	return firstname, nil
}

func fakeMiddlename(r *Request) (any, error) {
	if v, ok := r.Context.valueAt("middlename", r.level); ok {
		return v, nil
	}

	v, err := fakeGender(r)
	if err != nil {
		return nil, err
	}
	sex := v.(string)

	pool := middleNamesFemale
	if sex[0] == 'm' {
		pool = middleNamesMale
	}

	index := gofakeit.Number(0, len(pool)-1)
	middle := pool[index]
	r.Context.Values["middlename"] = middle
	return middle, nil
}

func fakeLastname(r *Request) (any, error) {
	if v, ok := r.Context.valueAt("lastname", r.level); ok {
		return v, nil
	}

	index := gofakeit.Number(0, len(lastNames)-1)
	last := lastNames[index]
	r.Context.Values["lastname"] = last
	return last, nil
}

func fakeGender(r *Request) (any, error) {
	if v, ok := r.Context.valueAt("gender", r.level); ok {
		return v, nil
	}
	if v, ok := r.Context.valueAt("sex", r.level); ok {
		return v, nil
	}

	v := gofakeit.Gender()

	if r.Schema != nil && r.Schema.MaxLength != nil {
		m := *r.Schema.MaxLength
		if m < len(v) {
			v = v[:m]
		}
	}

	r.Context.Values["gender"] = v
	r.Context.Values["sex"] = v

	return v, nil
}

func fakePerson(r *Request) (any, error) {
	gender, _ := fakeGender(r)
	first, _ := fakeFirstname(r)
	last, _ := fakeLastname(r)
	email, _ := fakeEmail(r)

	return map[string]any{
		"firstname": first,
		"lastname":  last,
		"gender":    gender,
		"email":     email,
	}, nil
}

// minNationalPhoneLength is the shortest national number a phone gets when a maxLength cuts it.
const minNationalPhoneLength = 4

// fakePhone returns a compact E.164 number with the calling code of the record's country.
// The national number has the length of the country, minLength and maxLength of the schema
// shorten or lengthen it.
func fakePhone(r *Request) (any, error) {
	s := r.Schema
	c := locationOf(r)

	prefixLen := 1 + len(c.callingCode)
	nationalLen := c.nationalPhoneLength
	if s != nil && s.MinLength != nil {
		nationalLen = max(nationalLen, *s.MinLength-prefixLen)
	}
	if s != nil && s.MaxLength != nil {
		nationalLen = min(nationalLen, *s.MaxLength-prefixLen)
	}
	if nationalLen < minNationalPhoneLength {
		return nil, NotSupported
	}
	return "+" + c.callingCode + gofakeit.Numerify(strings.Repeat("#", nationalLen)), nil
}

func fakeContact(r *Request) (any, error) {
	phone, err := fakePhone(r)
	if err != nil {
		return nil, err
	}
	email, err := fakeEmail(r)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"phone": phone,
		"email": email,
	}, nil
}

// fakeBirthday returns the date of birth of the age generated for the same object. Without an
// age it is a random date since 1940.
func fakeBirthday(r *Request) (any, error) {
	age, ok := storedAge(r)
	if !ok {
		return fakeDateInPastWithMinYear(r, 1940)
	}
	d := dobForAge(age, time.Now())
	d = d.Add(time.Duration(gofakeit.Number(0, 24*60*60-1)) * time.Second)
	return formatDate(r, d), nil
}

func fakeDateInPastWithMinYear(r *Request, minYear int) (any, error) {
	now := time.Now()

	year := gofakeit.Number(1940, time.Now().Year())
	year = int(math.Max(float64(year), float64(minYear)))
	month := gofakeit.Number(1, 12)
	if year == now.Year() {
		month = gofakeit.Number(1, int(now.Month()))
	}

	day := gofakeit.Number(1, maxDayInMonth[month-1])
	hour := gofakeit.Number(0, 23)
	minute := gofakeit.Number(0, 59)
	second := gofakeit.Number(0, 59)
	nanosecond := gofakeit.Number(0, 999999999)

	d := time.Date(year, time.Month(month), day, hour, minute, second, nanosecond, time.UTC)
	return formatDate(r, d), nil
}

// formatDate returns d as date-time if the schema says so, otherwise as date.
func formatDate(r *Request, d time.Time) string {
	if r.Schema != nil && r.Schema.Format == "date-time" {
		return d.Format(time.RFC3339)
	}
	return d.Format("2006-01-02")
}

func fakeContactType(_ *Request) (any, error) {
	index := gofakeit.Number(0, len(contactTypes)-1)
	return contactTypes[index], nil
}

func fakePersonTitle(r *Request) (any, error) {
	if v, ok := r.Context.valueAt("title", r.level); ok {
		return v, nil
	}

	var gender string
	if v, ok := r.Context.Values["gender"]; ok {
		gender = v.(string)
	}
	if gender == "" {
		v, err := fakeGender(r)
		if err != nil {
			return nil, err
		}
		gender = v.(string)
	}
	pool := femaleTitles
	if gender[0] == 'm' {
		pool = maleTitles
	}

	index := gofakeit.Number(0, len(pool)-1)
	title := pool[index]
	r.Context.Values["title"] = title
	return title, nil
}

func fakePersonAlias(r *Request) (any, error) {
	v, err := fakePersonName(r)
	if err != nil {
		return nil, err
	}
	s := v.(string)

	values := strings.Split(s, " ")
	if len(values) == 1 {
		return s, nil
	}
	alias := ""
	for _, p := range values[:len(values)-1] {
		alias += fmt.Sprintf("%c.", p[0])
	}
	return fmt.Sprintf("%s %s", alias, values[len(values)-1]), nil
}

func fakePersonAliases(r *Request) (any, error) {
	if !r.Schema.IsArray() && !r.Schema.IsAny() {
		return nil, NotSupported
	}
	items := r.Schema.Items
	if !items.IsString() && !items.IsAny() {
		return nil, NotSupported
	}

	v, err := fakePersonName(r)
	if err != nil {
		return nil, err
	}
	s := v.(string)

	values := strings.Split(s, " ")
	if len(values) == 1 {
		return []string{s}, nil
	}

	if len(values) == 3 {
		return []string{
			fmt.Sprintf("%c. %s", values[0][0], values[2]),
			fmt.Sprintf("%s %c %s", values[0], values[1][0], values[2]),
			fmt.Sprintf("%c. %c. %s", values[0][0], values[1][0], values[2]),
			fmt.Sprintf("%c. %c. %c.", values[0][0], values[1][0], values[2][0]),
		}, nil
	}

	return []string{
		fmt.Sprintf("%c. %s", values[0][0], values[1]),
		fmt.Sprintf("%c. %c.", values[0][0], values[1][0]),
	}, nil
}

var (
	femaleFirstNames = []string{
		"Emma", "Olivia", "Ava", "Sophia", "Isabella",
		"Mia", "Charlotte", "Amelia", "Evelyn", "Abigail",
		"Emily", "Ella", "Elizabeth", "Camila", "Luna",
		"Sofia", "Avery", "Mila", "Aria", "Scarlett",
		"Penelope", "Layla", "Chloe", "Victoria", "Madison",
		"Eleanor", "Grace", "Nora", "Riley", "Zoey",
		"Hannah", "Hazel", "Lily", "Ellie", "Violet",
		"Lillian", "Zoe", "Stella", "Aurora", "Natalie",
		"Emilia", "Everly", "Leah", "Aubrey", "Willow",
		"Addison", "Lucy", "Audrey", "Bella", "Claire",
	}

	maleFirstNames = []string{
		"Liam", "Noah", "Oliver", "Elijah", "James",
		"William", "Benjamin", "Lucas", "Henry", "Alexander",
		"Mason", "Michael", "Ethan", "Daniel", "Jacob",
		"Logan", "Jackson", "Levi", "Sebastian", "Mateo",
		"Jack", "Owen", "Theodore", "Aiden", "Samuel",
		"Joseph", "John", "David", "Wyatt", "Matthew",
		"Luke", "Asher", "Carter", "Julian", "Grayson",
		"Leo", "Jayden", "Gabriel", "Isaac", "Lincoln",
		"Anthony", "Hudson", "Dylan", "Ezra", "Thomas",
		"Charles", "Christopher", "Jaxon", "Maverick", "Josiah",
	}

	middleNamesNeutral = []string{
		"Taylor", "Jordan", "Morgan", "Riley", "Quinn", "Avery", "Reese", "Sky", "Blair", "Casey", "Drew", "Jules", "Sage", "Cameron", "Noel",
	}

	middleNamesFemale = append(middleNamesNeutral,
		"Marie", "Grace", "Rose", "Elizabeth", "Ann", "Jane", "Lynn",
		"May", "Nicole", "Renee", "Claire", "Faith", "Hope", "Michelle", "Kate")

	middleNamesMale = append(middleNamesNeutral,
		"James", "Michael", "Alexander", "William", "Joseph", "Edward", "Daniel",
		"Thomas", "Benjamin", "Lee", "Scott", "Anthony", "Charles", "David", "Andrew")

	lastNames = []string{
		"Smith", "Johnson", "Williams", "Brown", "Jones",
		"Garcia", "Miller", "Davis", "Rodriguez", "Martinez",
		"Hernandez", "Lopez", "Gonzalez", "Wilson", "Anderson",
		"Thomas", "Taylor", "Moore", "Jackson", "Martin",
		"Lee", "Perez", "Thompson", "White", "Harris",
		"Sanchez", "Clark", "Ramirez", "Lewis", "Robinson",
		"Walker", "Young", "Allen", "King", "Wright",
		"Scott", "Torres", "Nguyen", "Hill", "Flores",
		"Green", "Adams", "Nelson", "Baker", "Hall",
		"Rivera", "Campbell", "Mitchell", "Carter", "Roberts",
	}

	contactTypes = []string{
		"billing", "technical", "sales", "support", "legal", "marketing", "general",
	}

	unisexTitles = []string{
		"Mx.", "Dr.", "Prof.", "Rev.",
	}
	maleTitles   = append(unisexTitles, "Mr.")
	femaleTitles = append(unisexTitles, "Miss", "Mrs.", "Ms.")
)
