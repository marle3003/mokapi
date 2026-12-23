---
title: Generate Realistic Test Data
description: Mokapi generates random realistic test data or lets you customize responses with JavaScript to match your specific use case and scenarios.
subtitle: Mokapi automatically generates realistic test data from your API specifications. Customize responses with JavaScript or use declarative formats to match your exact testing needs.
cards:
  items:
    - title: Dashboard Guide
      href: docs/get-started/dashboard
      description: Learn how to validate and visualize your mock data
    - title: Write Scripts
      href: /docs/javascript-api/overview
      description: Add dynamic behavior to your mocks with JavaScript
    - title: Configure Mokapi
      href: /docs/configuration/overview
      description: Customize ports, providers, and other settings
    - title: Explore Tutorials
      href: /resources
      description: Follow step-by-step guides for REST, Kafka, LDAP, and SMTP
---

# Generate Realistic Test Data

Creating reliable test data is essential for accurate API testing and development.
Mokapi provides a powerful data generation engine that creates realistic test data
based on your API specifications.

You have multiple options for controlling generated data:

- **Automatic Generation**  
  Mokapi analyzes your schema and generates context-aware, realistic data automatically
- **Declarative Formats**  
  Use standard formats like `date`, `email`, `uuid` in your schema
- **JavaScript Customization**  
  Extend the generator with custom logic for specific fields or patterns
- **Full Response Control**
  Write complete response handlers with conditional logic and dynamic behavior

## Automatic Test Data Generation

By default, Mokapi analyzes your API's data structure and types to generate
meaningful responses. It also tailors responses based on request parameters,
ensuring relevant data is returned.

### Context-Aware Generation

For example, if a request filters for available pets, the response includes
only pets with `status: "available":

```bash tab=Single Pet
GET http://localhost/api/v3/pet/4
HTTP/1.1 200 OK
Content-Type: application/json
{
    "id": 4,
    "name": "Larry",
    "category": {
        "id": 1,
        "name":"dog"
    },
    "photoUrls": [ 
        "https://www.dynamicsyndicate.biz/reintermediate/models"
    ],
    "tags": [
        {
            "id": 46110,
            "name": "Lux"
        }
    ],
    "status": "pending"
}
```
```bash tab=Filtered List
GET http://localhost/api/v3/pet/findByStatus?status=available
HTTP/1.1 200 OK
Content-Type: application/json
[
    {
        "name": "Yoda",
        "photoUrls": [
            "http://www.internalbandwidth.com/b2c/magnetic/dot-com/collaborative"
        ],
        "status": "available"
    }
]
```

Notice how the status field in the second example matches the query parameter.
Mokapi understands the request context and generates appropriate data.

A request parameter is copied only into the properties with the same name at the shallowest
object level where such a property exists. For `GET /users/123` with a schema
`{ id, friends: [{ id }] }`, the root `id` is `123` and the `id` of each friend is generated
randomly. Query filters in a root array or in a wrapper such as `{ items: [...] }` still
apply to every item, because the items are the shallowest level that has the property.

### Consistent Locations

Properties that describe a place belong to one country. Mokapi picks a country for the object and
generates all location properties from it, so a customer doesn't live in Zürich with a Brazilian
zip code and a Japanese phone number:

```yaml
schema:
  type: object
  properties:
    firstName: { type: string }
    phone: { type: string }
    currency: { type: string }
    address:
      type: object
      properties:
        street: { type: string }
        city: { type: string }
        zipCode: { type: string }
        state: { type: string }
        country: { type: string }
        countryCode: { type: string }
```

```json
{
  "firstName": "Anna",
  "phone": "+41448203917",
  "currency": "CHF",
  "address": {
    "street": "Bahnhofstrasse 12",
    "city": "Zürich",
    "zipCode": "8001",
    "state": "Zürich",
    "country": "Switzerland",
    "countryCode": "CH"
  }
}
```

Mokapi has data for 15 countries: US, CA, MX, BR, GB, DE, FR, CH, IT, ES, NL, SE, IN, JP and
AU. The country is picked randomly, and a fixed `Seed` gives the same country every time.

These properties follow the country:

| Property                                  | Value                                                                  |
|-------------------------------------------|------------------------------------------------------------------------|
| `city`                                    | A city of the country                                                  |
| `zip`, `zipCode`, `postalCode`            | The zip code of the city, or the zip format of the country             |
| `street`                                  | A street name with a house number in the order of the country          |
| `country`, `countryCode`                  | The English name and the ISO 3166-1 alpha-2 code                       |
| `phone`, `fax`                            | Compact E.164 number with the calling code of the country, `+41448203917` |
| `address` (as a string)                   | `Bahnhofstrasse 12, Zürich ZH 8001`                                    |

`currency` and `state` (also `region` and `province`) only follow a country that another property
has already chosen. A `currency` or `state` without any other location property is generated as
before, so order states such as `pending` are not affected. If the object has a `city`, the
`state` is the state of that city.

A nested object uses the country of its parent. If the parent has no country yet, each nested
object picks its own. A `billingAddress` and a `shippingAddress` are therefore each consistent,
but they may be in different countries.

Constraints in your schema win. Values from `enum` and `const` are used as they are, and a
generated value that doesn't fit `pattern`, `minLength` or `maxLength` is replaced as
before. An `enum` on `country` doesn't change the country of the other properties.

### Consistent People

An email address, a company and a person's age belong together. Mokapi builds the email domain
from the company or website of the same object and derives the birth date from the age, so an
employee of "Golden Helix" doesn't get an address at a random domain, and a person who is
34 years old doesn't have a birth date in 1962:

```yaml
schema:
  type: object
  properties:
    firstName: { type: string }
    lastName: { type: string }
    company: { type: string }
    email: { type: string }
    birthDate: { type: string, format: date }
    age: { type: integer, minimum: 18, maximum: 65 }
    contact:
      type: object
      properties:
        email: { type: string }
```

```json
{
  "firstName": "Anna",
  "lastName": "Keller",
  "company": "Golden Helix",
  "email": "anna.keller@goldenhelix.com",
  "birthDate": "1991-03-14",
  "age": 35,
  "contact": {
    "email": "anna.keller@goldenhelix.com"
  }
}
```

The domain of an `email` comes from the first of these properties of the same object:

| Property                                                       | Domain of the email                                       |
|----------------------------------------------------------------|-----------------------------------------------------------|
| `website`                                                      | The host of the website, `golden-helix.com`               |
| `domain`, `domainName`                                         | The domain as it is                                       |
| `company`, `organization`, `companyName`, `organizationName`   | The company name as a domain, `goldenhelix.com`           |

For a company name, Mokapi removes diacritics, punctuation, spaces and a legal suffix such as
`Inc`, `LLC`, `GmbH`, `AG`, `Ltd`, `Corp`, `Co`, `SA` or `BV`, and always adds `.com`. "Müller & Söhne GmbH"
becomes `mullersohne.com`. A name with nothing usable left, such as "Inc", gives no domain, and the email
keeps its random domain.

If the object has a `firstName` and a `lastName`, the email is `firstname.lastname@domain`. Without
them, the local part is random and only the domain follows the object. Only these names count,
`url` and `dob` don't. A `url` can point anywhere, so it isn't used for the email.

A nested object such as `contact` uses the company, website and domain of its parent, like it
does for first and last names.

If an object has both an age and a birth date, they always fit each other, whatever order the
properties have. Mokapi generates the age first, so `minimum` and `maximum` of the age always
hold, and picks a birth date that matches it. The birth date can be `birthDate`, `birthday`,
`birth` or `dateOfBirth`, with `format: date` or `date-time` (without a format the date is
used). Age and birth date are per object: the age of a parent doesn't change the birth date of
a nested object, such as a `child`.

Constraints in your schema win. Values from `enum` and `const` are used as they are. An `enum` on
`website`, `domain` or `company` still sets the email domain, but a `const` doesn't, and a
`const` or `enum` on `birthDate` doesn't change the age. A generated value that doesn't fit
`pattern`, `minLength` or `maxLength` is replaced as before, and the email or birth date may
then follow the discarded value.

### Common Fields and Money

Some everyday properties get values that fit their meaning. This order has a plausible status, a
price and a time zone and locale that match the country of its address:

```yaml
schema:
  type: object
  properties:
    orderId: { type: string }
    status: { type: string }
    total: { type: number }
    timezone: { type: string }
    locale: { type: string }
    address:
      type: object
      properties:
        city: { type: string }
        countryCode: { type: string }
```

```json
{
  "orderId": "b7c2e1a0-5d4f-4c0e-9d1a-6f3e2a8b9c10",
  "status": "shipped",
  "total": 49.9,
  "timezone": "Europe/Zurich",
  "locale": "de-CH",
  "address": {
    "city": "Zürich",
    "countryCode": "CH"
  }
}
```

A `status` without `enum` is `active`, `inactive` or `pending`. If the object looks like an
order, the status is `pending`, `paid`, `shipped`, `delivered` or `cancelled`. Mokapi detects an
order by properties such as `orderId`, `items` and `total`, by a URL path such as `/orders`, or
by the property name `orderStatus`. A `status` of another type, such as an integer HTTP status
code, is not affected.

`timezone` (also `tz`) is an IANA time zone such as `Europe/Zurich`, and `locale` is a BCP 47
language tag such as `de-CH`. Both follow the country of the object, like the properties in
[Consistent Locations](#consistent-locations). Without any location property, Mokapi picks a
country for them. A `language` is not tied to `locale`.

`price`, `amount` and `total` are numbers from 1 to 1000 with two decimals:

| Schema                                  | Value                                          |
|-----------------------------------------|------------------------------------------------|
| `type: number`                          | `49.9`                                         |
| `type: integer`                         | A whole number from 1 to 1000                  |
| `type: string`                          | `"49.90"`, always with two decimals            |
| `minimum: 5000`                         | A price from 5000 to 6000                      |
| `maximum: 0.5`                          | A price from 0 to 0.5                          |
| `minimum: 10`, `maximum: 20`            | A price from 10 to 20                          |
| `multipleOf: 5`                         | A multiple of 5, such as `35`                  |

`minimum`, `maximum`, their exclusive variants and `multipleOf` always win. If you set only a
minimum above 1000, the range moves up and keeps its width. If you set only a positive maximum
below 1, the range starts at 0. Values from `enum` and `const` are used as they are, and a
generated value that doesn't fit `pattern`, `minLength` or `maxLength` is replaced as before.

## Declarative Formats in Schema

Use standard OpenAPI formats to generate specific data types automatically. 
Mokapi recognizes these formats and produces realistic values:

| Format        | Type     | Example Output                                            |
|---------------|----------|-----------------------------------------------------------|
| date          | string   | 2017-07-21                                                |
| time          | string   | 17:32:28Z                                                 |
| date-time     | string   | 2017-07-21T17:32:28Z                                      |
| email         | string   | shanellewehner@cruickshank.biz                            |
| uuid          | string   | dd5742d1-82ad-4d42-8960-cb21bd02f3e7                      |
| uri           | string   | http://www.regionale-enable.info/virtual/portals/redefine |
| password      | string   | w*YoR94jFL@X                                              |
| ipv4          | string   | 68.244.174.93                                             |
| {zip} {city}  | string   | 82910 San Jose                                            |

### Example Schema

```yaml
schema:
  type: object
  properties:
    date:
      type: string
      format: date # 2017-07-21
    time:
      type: string
      format: date-time # 2017-07-21T17:32:28Z
    email:
      type: string
      format: email # demetrisdach@yost.org
    guid:
      type: string
      format: uuid # dd5742d1-82ad-4d42-8960-cb21bd02f3e7
```

This declarative approach requires no JavaScript, just add the `format` field to your schema.
Besides the formats above, Mokapi also supports `hostname` and `ipv6`.

### Custom Format with Placeholders

If `format` is not one of the built-in formats, Mokapi treats it as a template and replaces
every placeholder in curly braces with generated data. Text outside the braces is kept as is.
`#` is replaced by a digit and `?` by a letter.

```yaml
schema:
  type: object
  properties:
    fullName:
      type: string
      format: '{firstname} {lastname}' # Danny Robel
    orderNumber:
      type: string
      format: 'ORD-{number:1000,9999}' # ORD-4821
    phone:
      type: string
      format: '+41 ## ### ## ##' # +41 79 482 17 03
    price:
      type: string
      format: '{price:5,50} {currencyshort}' # 18.35 EUR
```

Some placeholders take parameters after a colon, separated by commas, such as `{number:1,10}`
or `{price:5,50}`. If a placeholder is unknown, Mokapi keeps it unchanged in the output.
A `format` is ignored if the schema also sets `pattern`, `minLength` or `maxLength`. In the
last two cases Mokapi generates a random string of the requested length instead.

Placeholders such as `{city}`, `{zip}`, `{country}` and `{phone}` are generated independently of
each other. They are not tied to the country of the object, so `{zip} {city}` can combine a
zip code and a city from different countries. Use properties named `city`, `zipCode` and so on
if the values must fit together (see [Consistent Locations](#consistent-locations)).

The placeholders `{email}` and `{company}` are generated independently as well. They are not
tied to the other values of the object, so `{email}` doesn't use the company or the name of the
same object. Use properties named `email`, `company`, `firstName` and so on if the values must
fit together (see [Consistent People](#consistent-people)).

`{timezone}` and `{price}` work the same way. `{timezone}` returns a Windows-style name such as
"Kaliningrad Standard Time", not an IANA zone, and doesn't follow the country of the object.
`{price}` ignores the bounds of the schema. Use properties named `timezone` and `price` for
values that fit (see [Common Fields and Money](#common-fields-and-money)).

These placeholders are commonly used:

| Category    | Placeholders                                                                              |
|-------------|-------------------------------------------------------------------------------------------|
| Person      | `{name}`, `{firstname}`, `{lastname}`, `{gender}`, `{email}`, `{phone}`                   |
| Auth        | `{username}`, `{password}`                                                                |
| Address     | `{street}`, `{city}`, `{state}`, `{zip}`, `{country}`, `{latitude}`, `{longitude}`        |
| Company     | `{company}`, `{jobtitle}`                                                                 |
| Text        | `{noun}`, `{verb}`, `{sentence}`, `{paragraph}`, `{question}`, `{phrase}`                 |
| Numbers     | `{number:min,max}`, `{int32}`, `{int64}`, `{uint32}`, `{float32}`, `{float64}`, `{float32range:min,max}` |
| Payment     | `{price:min,max}`, `{currencyshort}`, `{currencylong}`, `{creditcardnumber}`              |
| Date/Time   | `{date}`, `{date:format}`, `{year}`, `{month}`, `{day}`, `{weekday}`, `{hour}`, `{minute}`, `{second}` |
| Internet    | `{url}`, `{domainname}`, `{ipv4address}`, `{ipv6address}`, `{macaddress}`, `{httpstatuscode}`, `{httpmethod}`, `{useragent}` |
| Colors      | `{color}`, `{hexcolor}`, `{rgbcolor}`, `{safecolor}`                                      |
| Misc        | `{bool}`, `{uuid}`, `{fileextension}`, `{filemimetype}`, `{language}`                     |

`{date}` formats the value as RFC3339 by default. Pass one of `ANSIC`, `UnixDate`, `RubyDate`,
`RFC822`, `RFC822Z`, `RFC850`, `RFC1123`, `RFC1123Z`, `RFC3339` or `RFC3339Nano`, or a Go time
layout, for example `{date:RFC1123}`.

The placeholders come from [gofakeit](https://github.com/brianvoe/gofakeit), so you can use any
of its lookup functions, including many that this table doesn't list (food, animals, cars,
beer, emojis and more). See its README for the full list.

### Restrict Values with pattern and enum

Use `pattern` to describe a string with a regular expression, and `enum` to pick from a fixed
list of values:

```yaml
schema:
  type: object
  properties:
    ssn:
      type: string
      pattern: '^\d{3}-\d{2}-\d{4}$' # 123-45-6789
    color:
      type: string
      enum: [red, green, blue]
```

## Customize with JavaScript

For more control, extend Mokapi's data generator with JavaScript. This is useful
when you need values from a specific list, complex patterns, or custom logic.

### Example: Custom Enum Values

Generate random values from a predefined list:

```javascript
import { fake, findByName, ROOT_NAME } from 'mokapi/faker';

export default function() {
    const frequencyItems = ['never', 'daily', 'weekly', 'monthly', 'yearly'];
    const root = findByName(ROOT_NAME);
    root.children.unshift({
        name: 'Frequency',
        attributes: [ 'frequency' ],
        fake: () => {
            return frequencyItems[Math.floor(Math.random()*frequencyItems.length)]
        }
    });
};
```

Now any field named `frequency` will randomly return one of these values.

``` box=tip title="Best Practice: Use Enums in Spec"
It's recommended to define possible values using `enum` in your OpenAPI 
specification. This allows Mokapi to randomly select from the list automatically
and clearly documents all available options for API users. The JavaScript
approach shown here demonstrates Mokapi's flexibility for cases where
enum isn't suitable.
```

## Full Response Control with Scripts

For complete control over API behavior, use Mokapi Scripts to customize 
responses, simulate errors, add delays, or implement complex logic.

### Example: Dynamic Time API

Create an API that returns the current timestamp:

```javascript tab=time.js
import {on} from 'mokapi'

export default function() {
    on('http', function(request, response) {
        if (request.operationId === 'time') {
            response.data = new Date().toISOString()
            return true
        }
        return false
    })
}
```

```yaml tab=api.yaml
openapi: 3.0.0
info:
  title: Time API
  version: 0.1.0
servers:
  - url: /time
paths:
  /:
    get:
      summary: Get the current date and time,
      operationId: time
      responses:
        '200': 
          description: The current date and time
          content:
            application/json:
              schema: 
                type: string
                format: date-time
```

This script intercepts requests to the `time` operation and returns the current
timestamp instead of a static mock value.

## Validate in the Dashboard

Open the dashboard at `http://localhost:8080` and click Faker in the activity bar. The page
shows which node generates a value, so you can check that your own node is used before you call
the API. See [Using Mokapi Dashboard](/docs/get-started/dashboard.md#faker) for an overview.

<img src="/docs/get-started/dashboard-faker-explorer.png" width="700" alt="The Faker page with the tree, the Try it card and the details of a node" />

### Find your node

The Faker tree starts with a root row. Click the chevron of a node to open or close its
children, and click the node to show its details: name, path, attributes, weight, dependencies
and whether it is custom. A folder icon marks a node that only groups its children and has no
fake function. A person icon marks a node that a script added or changed. You can also move
through the tree with the arrow keys: Up and Down select the previous and next node, Right and
Left open, close or step to the child or parent.

Type in the filter field to search by name or attribute. While a filter is active, the matches
are shown open. **Custom only** hides everything except the nodes that your scripts changed, for
example the `Frequency` node from the example above. The tree is loaded when you open the page.
Click **Reload** after a script has changed it.

### Test a value

The **Try it** card generates a value and explains how Mokapi got it. Enter a property path, a
schema, or both, and click **Generate**:

| Field         | Example                                    |
|---------------|--------------------------------------------|
| Property path | `customerEmail`                            |
| Schema        | `{"type": "string", "format": "email"}`    |

The property path is a dot-separated path such as `address.city`, the schema is JSON. Below the
value, the Matches table has one row for each generated value:

| Column        | Description                                                                          |
|---------------|--------------------------------------------------------------------------------------|
| Property path | The location of the value. `tags[]` is an array item, `*` a value of `additionalProperties`. |
| Node          | The path of the node that produced the value. Click it to show the node in the tree. |
| Tokens        | The words of the property name that Mokapi matched against the tree.                 |
| Value         | The generated value                                                                  |

For example, the property path `customerEmail` resolves to the node `/email` with the token
`email`.

Some rows show `-` as Node and a note such as "from enum". The value didn't come from a node but
from the schema: `enum`, `const`, `examples`, the context or `null`. If no node fits, the node is
`fakeBySchema`, the fallback that generates a value from the schema type and format alone. If
your node doesn't appear, check its `attributes` and the tokens of the row.

``` box=info
If a custom `fake` function calls `fake()` again, Mokapi doesn't break down the nested values.
The Matches table shows only the row of the outer node.
```

## What's Next?

Explore related topics to get more out of Mokapi's test data generation:

{{ card-grid key="cards" }}
