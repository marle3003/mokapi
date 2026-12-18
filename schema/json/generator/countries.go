package generator

import "fmt"

// country is the dataset behind a consistent location: everything a mock needs to generate a
// city, street, zip, phone number and currency that belong to the same country.
type country struct {
	// code is the ISO 3166-1 alpha-2 code
	code string
	// name is the English name
	name        string
	callingCode string
	// currency is the ISO 4217 code
	currency string
	// nationalPhoneLength is the number of digits after the calling code
	nationalPhoneLength int
	// zipFormat has # for a digit and ? for an upper case letter, everything else is literal
	zipFormat string
	// numberFirst is true if the house number precedes the street name: 221 Main Street
	numberFirst bool
	streets     []string
	cities      []city
	// timezones are IANA zone names, e.g. Europe/Zurich
	timezones []string
	// locales are BCP 47 tags with the country as region, e.g. de-CH
	locales []string
}

type city struct {
	name  string
	zip   string
	state state
}

type state struct {
	name string
	code string
}

func countryByCode(code string) (*country, bool) {
	for _, c := range countries {
		if c.code == code {
			return c, true
		}
	}
	return nil, false
}

// street formats the street with the house number in the order of the country.
func (c *country) street(name string, number int) string {
	if c.numberFirst {
		return fmt.Sprintf("%d %s", number, name)
	}
	return fmt.Sprintf("%s %d", name, number)
}

// cityNamed returns the city with the given name or nil, if the country has no such city.
func (c *country) cityNamed(name any) *city {
	for i := range c.cities {
		if c.cities[i].name == name {
			return &c.cities[i]
		}
	}
	return nil
}

// cityIn describes a city with its real zip and the state it belongs to.
func cityIn(name, zip, stateName, stateCode string) city {
	return city{name: name, zip: zip, state: state{name: stateName, code: stateCode}}
}

var countries = []*country{
	{
		code: "US", name: "United States", callingCode: "1", currency: "USD", nationalPhoneLength: 10,
		timezones: []string{"America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Phoenix"},
		locales:   []string{"en-US", "es-US"},
		zipFormat: "#####", numberFirst: true,
		streets: []string{"Main Street", "Oak Avenue", "Maple Street", "Washington Boulevard", "Park Avenue", "Elm Street", "Lake Drive", "Cedar Lane", "Sunset Boulevard"},
		cities: []city{
			cityIn("New York", "10001", "New York", "NY"),
			cityIn("Los Angeles", "90001", "California", "CA"),
			cityIn("Chicago", "60601", "Illinois", "IL"),
			cityIn("Houston", "77001", "Texas", "TX"),
			cityIn("Phoenix", "85001", "Arizona", "AZ"),
			cityIn("Seattle", "98101", "Washington", "WA"),
			cityIn("Miami", "33101", "Florida", "FL"),
			cityIn("Boston", "02101", "Massachusetts", "MA"),
		},
	},
	{
		code: "CA", name: "Canada", callingCode: "1", currency: "CAD", nationalPhoneLength: 10,
		timezones: []string{"America/Toronto", "America/Vancouver", "America/Edmonton", "America/Winnipeg", "America/Halifax"},
		locales:   []string{"en-CA", "fr-CA"},
		zipFormat: "?#? #?#", numberFirst: true,
		streets: []string{"Maple Avenue", "King Street", "Queen Street", "Yonge Street", "Bloor Street", "Main Street", "Elm Street", "Lakeshore Road", "Granville Street"},
		cities: []city{
			cityIn("Toronto", "M5H 2N2", "Ontario", "ON"),
			cityIn("Montreal", "H2Y 1C6", "Quebec", "QC"),
			cityIn("Vancouver", "V6B 1A1", "British Columbia", "BC"),
			cityIn("Calgary", "T2P 1J9", "Alberta", "AB"),
			cityIn("Ottawa", "K1P 1J1", "Ontario", "ON"),
			cityIn("Edmonton", "T5J 0N3", "Alberta", "AB"),
			cityIn("Winnipeg", "R3C 0A5", "Manitoba", "MB"),
			cityIn("Halifax", "B3J 1S9", "Nova Scotia", "NS"),
		},
	},
	{
		code: "MX", name: "Mexico", callingCode: "52", currency: "MXN", nationalPhoneLength: 10,
		timezones: []string{"America/Mexico_City", "America/Cancun", "America/Tijuana"},
		locales:   []string{"es-MX"},
		zipFormat: "#####",
		streets:   []string{"Avenida Reforma", "Calle Juárez", "Avenida Insurgentes", "Calle Hidalgo", "Avenida Revolución", "Calle Morelos", "Calle Madero", "Avenida Universidad"},
		cities: []city{
			cityIn("Mexico City", "06000", "Ciudad de México", "CMX"),
			cityIn("Guadalajara", "44100", "Jalisco", "JAL"),
			cityIn("Monterrey", "64000", "Nuevo León", "NLE"),
			cityIn("Puebla", "72000", "Puebla", "PUE"),
			cityIn("Tijuana", "22000", "Baja California", "BCN"),
			cityIn("León", "37000", "Guanajuato", "GUA"),
			cityIn("Cancún", "77500", "Quintana Roo", "ROO"),
			cityIn("Mérida", "97000", "Yucatán", "YUC"),
		},
	},
	{
		code: "BR", name: "Brazil", callingCode: "55", currency: "BRL", nationalPhoneLength: 11,
		timezones: []string{"America/Sao_Paulo", "America/Manaus", "America/Fortaleza"},
		locales:   []string{"pt-BR"},
		zipFormat: "#####-###",
		streets:   []string{"Rua das Flores", "Avenida Paulista", "Rua XV de Novembro", "Avenida Brasil", "Rua São José", "Rua da Praia", "Avenida Atlântica", "Rua Augusta"},
		cities: []city{
			cityIn("São Paulo", "01001-000", "São Paulo", "SP"),
			cityIn("Rio de Janeiro", "20010-000", "Rio de Janeiro", "RJ"),
			cityIn("Brasília", "70040-010", "Distrito Federal", "DF"),
			cityIn("Salvador", "40020-000", "Bahia", "BA"),
			cityIn("Fortaleza", "60025-000", "Ceará", "CE"),
			cityIn("Belo Horizonte", "30110-000", "Minas Gerais", "MG"),
			cityIn("Curitiba", "80010-000", "Paraná", "PR"),
			cityIn("Porto Alegre", "90010-000", "Rio Grande do Sul", "RS"),
		},
	},
	{
		code: "GB", name: "United Kingdom", callingCode: "44", currency: "GBP", nationalPhoneLength: 10,
		timezones: []string{"Europe/London"},
		locales:   []string{"en-GB"},
		zipFormat: "?# #??", numberFirst: true,
		streets: []string{"High Street", "Station Road", "Church Lane", "Victoria Road", "Green Lane", "Park Road", "Mill Lane", "Kings Road", "Queen Street"},
		cities: []city{
			cityIn("London", "E1 6AN", "England", "ENG"),
			cityIn("Manchester", "M1 1AE", "England", "ENG"),
			cityIn("Birmingham", "B1 1AA", "England", "ENG"),
			cityIn("Liverpool", "L1 8JQ", "England", "ENG"),
			cityIn("Glasgow", "G1 1XQ", "Scotland", "SCT"),
			cityIn("Sheffield", "S1 2HE", "England", "ENG"),
		},
	},
	{
		code: "DE", name: "Germany", callingCode: "49", currency: "EUR", nationalPhoneLength: 10,
		timezones: []string{"Europe/Berlin"},
		locales:   []string{"de-DE"},
		zipFormat: "#####",
		streets:   []string{"Hauptstraße", "Bahnhofstraße", "Schulstraße", "Gartenstraße", "Dorfstraße", "Bergstraße", "Kirchstraße", "Waldstraße", "Lindenstraße"},
		cities: []city{
			cityIn("Berlin", "10115", "Berlin", "BE"),
			cityIn("Hamburg", "20095", "Hamburg", "HH"),
			cityIn("München", "80331", "Bayern", "BY"),
			cityIn("Köln", "50667", "Nordrhein-Westfalen", "NW"),
			cityIn("Frankfurt am Main", "60311", "Hessen", "HE"),
			cityIn("Stuttgart", "70173", "Baden-Württemberg", "BW"),
			cityIn("Dresden", "01067", "Sachsen", "SN"),
			cityIn("Hannover", "30159", "Niedersachsen", "NI"),
		},
	},
	{
		code: "FR", name: "France", callingCode: "33", currency: "EUR", nationalPhoneLength: 9,
		timezones: []string{"Europe/Paris"},
		locales:   []string{"fr-FR"},
		zipFormat: "#####", numberFirst: true,
		streets: []string{"Rue de la Paix", "Rue Victor Hugo", "Avenue des Champs-Élysées", "Rue du Commerce", "Boulevard Saint-Germain", "Rue de la République", "Rue Pasteur", "Avenue de la Gare"},
		cities: []city{
			cityIn("Paris", "75001", "Île-de-France", "IDF"),
			cityIn("Marseille", "13001", "Provence-Alpes-Côte d'Azur", "PAC"),
			cityIn("Lyon", "69001", "Auvergne-Rhône-Alpes", "ARA"),
			cityIn("Toulouse", "31000", "Occitanie", "OCC"),
			cityIn("Nice", "06000", "Provence-Alpes-Côte d'Azur", "PAC"),
			cityIn("Nantes", "44000", "Pays de la Loire", "PDL"),
			cityIn("Bordeaux", "33000", "Nouvelle-Aquitaine", "NAQ"),
			cityIn("Lille", "59000", "Hauts-de-France", "HDF"),
		},
	},
	{
		code: "CH", name: "Switzerland", callingCode: "41", currency: "CHF", nationalPhoneLength: 9,
		timezones: []string{"Europe/Zurich"},
		locales:   []string{"de-CH", "fr-CH", "it-CH"},
		zipFormat: "####",
		streets:   []string{"Bahnhofstrasse", "Hauptstrasse", "Dorfstrasse", "Seestrasse", "Kirchgasse", "Rue du Rhône", "Schulstrasse", "Birkenweg"},
		cities: []city{
			cityIn("Zürich", "8001", "Zürich", "ZH"),
			cityIn("Genève", "1201", "Genève", "GE"),
			cityIn("Basel", "4001", "Basel-Stadt", "BS"),
			cityIn("Bern", "3011", "Bern", "BE"),
			cityIn("Lausanne", "1003", "Vaud", "VD"),
			cityIn("Luzern", "6003", "Luzern", "LU"),
			cityIn("St. Gallen", "9000", "St. Gallen", "SG"),
			cityIn("Lugano", "6900", "Ticino", "TI"),
		},
	},
	{
		code: "IT", name: "Italy", callingCode: "39", currency: "EUR", nationalPhoneLength: 10,
		timezones: []string{"Europe/Rome"},
		locales:   []string{"it-IT"},
		zipFormat: "#####",
		streets:   []string{"Via Roma", "Via Garibaldi", "Via Dante", "Corso Italia", "Via Mazzini", "Via Verdi", "Via Marconi", "Via Cavour"},
		cities: []city{
			cityIn("Roma", "00100", "Roma", "RM"),
			cityIn("Milano", "20121", "Milano", "MI"),
			cityIn("Napoli", "80100", "Napoli", "NA"),
			cityIn("Torino", "10121", "Torino", "TO"),
			cityIn("Palermo", "90133", "Palermo", "PA"),
			cityIn("Genova", "16121", "Genova", "GE"),
			cityIn("Bologna", "40121", "Bologna", "BO"),
			cityIn("Firenze", "50123", "Firenze", "FI"),
		},
	},
	{
		code: "ES", name: "Spain", callingCode: "34", currency: "EUR", nationalPhoneLength: 9,
		timezones: []string{"Europe/Madrid", "Atlantic/Canary"},
		locales:   []string{"es-ES", "ca-ES"},
		zipFormat: "#####",
		streets:   []string{"Calle Mayor", "Calle Real", "Avenida de la Constitución", "Calle del Sol", "Gran Vía", "Calle Alcalá", "Paseo de la Castellana", "Calle Cervantes"},
		cities: []city{
			cityIn("Madrid", "28001", "Madrid", "M"),
			cityIn("Barcelona", "08001", "Barcelona", "B"),
			cityIn("Valencia", "46001", "Valencia", "V"),
			cityIn("Sevilla", "41001", "Sevilla", "SE"),
			cityIn("Zaragoza", "50001", "Zaragoza", "Z"),
			cityIn("Málaga", "29001", "Málaga", "MA"),
			cityIn("Bilbao", "48001", "Bizkaia", "BI"),
			cityIn("Alicante", "03001", "Alicante", "A"),
		},
	},
	{
		code: "NL", name: "Netherlands", callingCode: "31", currency: "EUR", nationalPhoneLength: 9,
		timezones: []string{"Europe/Amsterdam"},
		locales:   []string{"nl-NL"},
		zipFormat: "#### ??",
		streets:   []string{"Kerkstraat", "Dorpsstraat", "Hoofdstraat", "Stationsweg", "Molenweg", "Julianastraat", "Schoolstraat", "Wilhelminastraat"},
		cities: []city{
			cityIn("Amsterdam", "1012 JS", "Noord-Holland", "NH"),
			cityIn("Rotterdam", "3011 AD", "Zuid-Holland", "ZH"),
			cityIn("Den Haag", "2511 CV", "Zuid-Holland", "ZH"),
			cityIn("Utrecht", "3511 AB", "Utrecht", "UT"),
			cityIn("Eindhoven", "5611 AA", "Noord-Brabant", "NB"),
			cityIn("Groningen", "9711 AA", "Groningen", "GR"),
			cityIn("Maastricht", "6211 AA", "Limburg", "LI"),
			cityIn("Arnhem", "6811 AA", "Gelderland", "GE"),
		},
	},
	{
		code: "SE", name: "Sweden", callingCode: "46", currency: "SEK", nationalPhoneLength: 9,
		timezones: []string{"Europe/Stockholm"},
		locales:   []string{"sv-SE"},
		zipFormat: "### ##",
		streets:   []string{"Drottninggatan", "Storgatan", "Kungsgatan", "Vasagatan", "Kyrkogatan", "Skolgatan", "Hamngatan", "Södra Vägen"},
		cities: []city{
			cityIn("Stockholm", "111 20", "Stockholms län", "AB"),
			cityIn("Göteborg", "411 01", "Västra Götalands län", "O"),
			cityIn("Malmö", "211 22", "Skåne län", "M"),
			cityIn("Uppsala", "753 10", "Uppsala län", "C"),
			cityIn("Västerås", "722 11", "Västmanlands län", "U"),
			cityIn("Örebro", "702 11", "Örebro län", "T"),
			cityIn("Linköping", "582 24", "Östergötlands län", "E"),
			cityIn("Helsingborg", "252 20", "Skåne län", "M"),
		},
	},
	{
		code: "IN", name: "India", callingCode: "91", currency: "INR", nationalPhoneLength: 10,
		timezones: []string{"Asia/Kolkata"},
		locales:   []string{"en-IN", "hi-IN"},
		zipFormat: "######", numberFirst: true,
		streets: []string{"MG Road", "Gandhi Road", "Nehru Street", "Station Road", "Park Street", "Residency Road", "Church Road", "Temple Road"},
		cities: []city{
			cityIn("Mumbai", "400001", "Maharashtra", "MH"),
			cityIn("Delhi", "110001", "Delhi", "DL"),
			cityIn("Bengaluru", "560001", "Karnataka", "KA"),
			cityIn("Chennai", "600001", "Tamil Nadu", "TN"),
			cityIn("Kolkata", "700001", "West Bengal", "WB"),
			cityIn("Hyderabad", "500001", "Telangana", "TG"),
			cityIn("Pune", "411001", "Maharashtra", "MH"),
			cityIn("Ahmedabad", "380001", "Gujarat", "GJ"),
		},
	},
	{
		code: "JP", name: "Japan", callingCode: "81", currency: "JPY", nationalPhoneLength: 10,
		timezones: []string{"Asia/Tokyo"},
		locales:   []string{"ja-JP"},
		zipFormat: "###-####",
		streets:   []string{"Chuo Street", "Sakura Street", "Aoyama Street", "Ginza Street", "Showa Street", "Meiji Street", "Station Street", "Higashi Street"},
		cities: []city{
			cityIn("Tokyo", "100-0001", "Tokyo", "13"),
			cityIn("Osaka", "530-0001", "Osaka", "27"),
			cityIn("Yokohama", "220-0011", "Kanagawa", "14"),
			cityIn("Nagoya", "450-0002", "Aichi", "23"),
			cityIn("Sapporo", "060-0001", "Hokkaido", "01"),
			cityIn("Kyoto", "600-8216", "Kyoto", "26"),
			cityIn("Fukuoka", "810-0001", "Fukuoka", "40"),
			cityIn("Kobe", "650-0001", "Hyogo", "28"),
		},
	},
	{
		code: "AU", name: "Australia", callingCode: "61", currency: "AUD", nationalPhoneLength: 9,
		timezones: []string{"Australia/Sydney", "Australia/Melbourne", "Australia/Brisbane", "Australia/Perth", "Australia/Adelaide"},
		locales:   []string{"en-AU"},
		zipFormat: "####", numberFirst: true,
		streets: []string{"George Street", "Collins Street", "Queen Street", "King Street", "Elizabeth Street", "Pitt Street", "Flinders Street", "Victoria Road"},
		cities: []city{
			cityIn("Sydney", "2000", "New South Wales", "NSW"),
			cityIn("Melbourne", "3000", "Victoria", "VIC"),
			cityIn("Brisbane", "4000", "Queensland", "QLD"),
			cityIn("Perth", "6000", "Western Australia", "WA"),
			cityIn("Adelaide", "5000", "South Australia", "SA"),
			cityIn("Hobart", "7000", "Tasmania", "TAS"),
			cityIn("Canberra", "2600", "Australian Capital Territory", "ACT"),
			cityIn("Darwin", "0800", "Northern Territory", "NT"),
		},
	},
}
