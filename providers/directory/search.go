package directory

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	engine "mokapi/engine/common"
	"mokapi/ldap"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/brianvoe/gofakeit/v7"
	log "github.com/sirupsen/logrus"
)

type predicate func(entry Entry) bool

func guidFromBytes(b []byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%02x%02x-%x",
		binary.LittleEndian.Uint32(b[0:4]),
		binary.LittleEndian.Uint16(b[4:6]),
		binary.LittleEndian.Uint16(b[6:8]),
		b[8], b[9],
		b[10:16],
	)
}

func updateBaseDnForGuidIfNeeded(msg *ldap.SearchRequest, e *Entry) {
	binGuid, ok := e.Attributes["objectGUID"]
	if !ok || len(binGuid) == 0 {
		return
	}
	msgGuid := msg.BaseDN[6 : len(msg.BaseDN)-1]
	if guidFromBytes([]byte(binGuid[0])) != msgGuid {
		return
	}
	log.Infof("Attributes: %+v", guidFromBytes([]byte(e.Attributes["objectGUID"][0])))
	msg.BaseDN = e.Dn
}

var matchingRules = map[string]string{
	"1.3.6.1.4.1.1466.115.121.1.38": "objectIdentifierMatch",
	"1.3.6.1.4.1.1466.115.121.1.15": "caseIgnoreMatch",
	"1.3.6.1.4.1.1466.115.121.1.26": "caseExactMatch",
	"1.3.6.1.4.1.1466.115.121.1.7":  "booleanMatch",
	"1.3.6.1.4.1.1466.115.121.1.27": "integerMatch",
	"1.3.6.1.4.1.1466.115.121.1.12": "distinguishedNameMatch",
	"1.3.6.1.4.1.1466.115.121.1.24": "generalizedTimeMatch",
	"1.3.6.1.4.1.1466.115.121.1.5":  "octetStringMatch",
}

func inferMatchingRule(syntaxOID string) string {
	if v, ok := matchingRules[syntaxOID]; ok {
		return v
	}
	return "caseExactMatch"
}

func (d *Directory) serveSearch(rw ldap.ResponseWriter, r *ldap.Request) {
	msg := r.Message.(*ldap.SearchRequest)
	m, doMonitor := monitor.LdapFromContext(r.Context)
	// the id is reserved before the handlers run, so what they start points to this request
	origin := events.Begin("")
	event := NewSearchLogEvent(origin, msg, d.eh, d.traits())
	defer func() {
		i := r.Context.Value("time")
		if i != nil {
			t := i.(time.Time)
			event.SetDuration(time.Now().Sub(t).Milliseconds())
		}
	}()

	log.Infof("ldap search request: messageId=%v, Scope=%v BaseDN=%v Filter=%v",
		r.MessageId, msg.Scope, msg.BaseDN, msg.Filter)

	if doMonitor {
		m.RequestCounter.WithLabel(d.config.Info.Name, "search").Add(1)
		m.LastRequest.WithLabel(d.config.Info.Name).Set(float64(time.Now().Unix()))
	}
	countError := func() {
		if doMonitor {
			m.Errors.WithLabel(d.config.Info.Name).Add(1)
		}
	}

	n := int64(0)
	sizeLimit := msg.SizeLimit
	pageLimit, pagedStoredIndex := getPageInfo(msg.Controls, r.Context)
	skipPageIndex := int64(0)
	maxSizeLimit := d.config.getSizeLimit()
	var results []ldap.SearchResult
	p := &parser{s: d.config.Schema}
	predicate, pos, err := p.parse(msg.Filter)
	if pos != len(msg.Filter) || err != nil {
		reason := fmt.Sprintf("unsupported filter: %v", msg.Filter)
		if err != nil {
			reason = err.Error()
			log.Errorf("ldap: filter syntax error: %v", err)
		} else {
			log.Errorf("ldap: %s", reason)
		}
		countError()
		event.SetStatus(ldap.OperationsError, reason)
		_ = rw.Write(&ldap.SearchResponse{Status: ldap.OperationsError})
		return
	}
	switch msg.Scope {
	case ldap.ScopeBaseObject, ldap.ScopeSingleLevel, ldap.ScopeWholeSubtree:
	default:
		log.Errorf("ldap: unsupported search scope: %v", msg.Scope)
		countError()
		const reason = "unsupported search scope"
		event.SetStatus(ldap.ProtocolError, reason)
		_ = rw.Write(&ldap.SearchResponse{Status: ldap.ProtocolError, Message: reason})
		return
	}
	status := ldap.Success
	// the client gets only the status as message, the log names what was exceeded
	var sizeLimitError string
	subschemaDN := d.subschemaDN()
	for _, e := range d.config.Entries.Entries() {
		if !predicate(e) {
			continue
		}

		switch msg.Scope {
		case ldap.ScopeBaseObject:
			// handle Active Directory extended DN (see MS-ADTS for details)
			if strings.HasPrefix(msg.BaseDN, "<GUID=") {
				updateBaseDnForGuidIfNeeded(msg, &e)
			}
			if e.Dn != msg.BaseDN {
				continue
			}
		case ldap.ScopeSingleLevel:
			parts := strings.Split(e.Dn, ",")
			if len(parts) < 2 && e.Dn != msg.BaseDN {
				continue
			}
			if dn := strings.Join(parts[1:], ","); dn != msg.BaseDN {
				continue
			}
		case ldap.ScopeWholeSubtree:
			if !strings.HasSuffix(strings.ToLower(e.Dn), strings.ToLower(msg.BaseDN)) {
				continue
			}
		}
		if isHiddenSubschema(&e, msg.BaseDN, subschemaDN) {
			continue
		}

		if pagedStoredIndex != 0 && skipPageIndex < pagedStoredIndex {
			skipPageIndex++
			continue
		}
		if sizeLimit != 0 && n >= sizeLimit {
			break
		}
		if pageLimit > 0 && n >= pageLimit {
			setPageCookie(msg.Controls, n, r.Context)
			break
		}
		if maxSizeLimit > 0 && n >= maxSizeLimit {
			log.Errorf("ldap search query %v: size limit exceeded", msg.Filter)
			status = ldap.SizeLimitExceeded
			sizeLimitError = fmt.Sprintf("size limit of %d exceeded", maxSizeLimit)
			break
		}
		n++

		res := ldap.NewSearchResult(e.Dn)
		res.Attributes = getAttributes(msg.Attributes, &e)

		log.Debugf("found result for message %v: %v", r.MessageId, res.Dn)
		results = append(results, res)
	}

	res := &ldap.SearchResponse{
		Status:   status,
		Results:  results,
		Message:  ldap.StatusText[status],
		Controls: msg.Controls,
	}

	answered := outcome{status: res.Status, message: res.Message}
	event.SetActions(d.emitter.EmitLdap(origin.Id, d.newLdapEvent(engine.LdapSearch, msg.BaseDN, engine.NewLdapSearchRequest(d.apiName(), msg), res)))
	res.Message = answerAfterHandlers(answered, outcome{status: res.Status, message: res.Message}).message
	// a JavaScript handler may have changed status and results, so log and count them after emitting
	reason := res.Message
	if sizeLimitError != "" && res.Message == answered.message {
		reason = sizeLimitError
	}
	event.SetResponse(res, reason, res.Status != answered.status)
	if res.Status != ldap.Success {
		countError()
	}

	if err := rw.Write(res); err != nil {
		log.Errorf("ldap: send search done: %v", err)
	}
}

func getAttributes(attr []string, e *Entry) map[string][]string {
	result := make(map[string][]string)
	plus := slices.Contains(attr, "+")
	star := slices.Contains(attr, "*") || len(attr) == 0

	if slices.Contains(attr, "1.1") {
		result["dn"] = []string{e.Dn}
		return result
	}

	for k, v := range e.Attributes {
		switch k {
		case "subschemaSubentry",
			"namingContexts",
			"objectClasses":
			if plus || slices.Contains(attr, k) {
				result[k] = v
			}
		default:
			if star || slices.Contains(attr, k) {
				result[k] = v
			}
		}
	}

	return result
}

type parser struct {
	s *Schema
}

func (p *parser) parse(filter string) (predicate, int, error) {
	if len(filter) == 0 || filter[0] != '(' {
		return nil, 0, fmt.Errorf("filter syntax error: expected starting with ( got %v", filter)
	}

	var attr *bytes.Buffer
	var v *bytes.Buffer
	var op int
	var rule string
	for pos := 0; pos < len(filter); pos++ {
		c := filter[pos]
		switch {
		case c == '(':
			v = bytes.NewBuffer(nil)
		case c == ')':
			p, err := p.predicate(op, attr.String(), v.String(), rule)
			return p, pos + 1, err
		case c == '=' && op == 0:
			op = ldap.FilterEqualityMatch
			attr = v
			v = bytes.NewBuffer(nil)
		case c == '>' && filter[pos+1] == '=' && op == 0:
			pos++
			op = ldap.FilterGreaterOrEqual
			attr = v
			v = bytes.NewBuffer(nil)
		case c == '<' && filter[pos+1] == '=' && op == 0:
			pos++
			op = ldap.FilterLessOrEqual
			attr = v
			v = bytes.NewBuffer(nil)
		case c == '~' && filter[pos+1] == '=' && op == 0:
			pos++
			op = ldap.FilterApproxMatch
			attr = v
			v = bytes.NewBuffer(nil)
		case c == '!':
			f, n, err := p.parse(filter[pos+1:])
			return not(f), pos + n + 2, err
		case c == '&':
			fs, n, err := p.parseSet(filter[pos+1:])
			return and(fs), pos + n + 2, err
		case c == '|':
			fs, n, err := p.parseSet(filter[pos+1:])
			return or(fs), pos + n + 2, err
		case c == ':':
			// We have an extensible match. Now look ahead.
			// Find the next ':=' which separates rule from value.
			ruleStart := pos + 1
			ruleEnd := strings.Index(filter[ruleStart:], ":=")
			if ruleEnd < 0 {
				return nil, 0, fmt.Errorf("invalid extensible filter syntax")
			}
			ruleEnd += ruleStart

			// Extract matching rule OID
			rule = filter[ruleStart:ruleEnd]

			// Move parser position to after "rule:="
			pos = ruleEnd + 1 // because pos++ will run

			op = ldap.FilterExtensibleMatch
			attr = v // attribute name
			v = bytes.NewBuffer(nil)
		default:
			v.WriteByte(c)
		}
	}

	return nil, 0, fmt.Errorf("unexpected filter end: %v", filter)
}

func (p *parser) parseSet(filter string) ([]predicate, int, error) {
	pos := 0
	var fs []predicate
	for pos < len(filter) && filter[pos] != ')' {
		f, n, err := p.parse(filter[pos:])

		if err != nil {
			return nil, 0, err
		}
		fs = append(fs, f)
		pos += n
	}
	return fs, pos, nil
}

func (p *parser) predicate(op int, name, value, rule string) (predicate, error) {
	if strings.ToLower(name) == "memberof" {
		value = ldap.NormalizeDN(value)
	}

	switch op {
	case ldap.FilterEqualityMatch:
		if strings.Contains(value, "*") {
			return p.substring(name, value), nil
		}
		return p.equal(name, value)
	case ldap.FilterGreaterOrEqual:
		return p.greaterOrEqual(name, value), nil
	case ldap.FilterLessOrEqual:
		return p.lessOrEqual(name, value), nil
	case ldap.FilterApproxMatch:
		return p.check(name, func(s string) bool {
			n := len(s)

			if n > 5 && strings.Contains(s, value) {
				return true
			}
			distance := levenshtein(value, s)
			threshold := n / 5
			return distance <= threshold
		}), nil
	case ldap.FilterExtensibleMatch:
		return p.predicateExtensible(name, rule, value), nil
	default:
		return nil, fmt.Errorf("unsupported filter operation for attribute %v: %v", name, op)
	}
}

func (p *parser) substring(name, value string) predicate {
	name = strings.ToLower(name)

	if value == "*" {
		return func(e Entry) bool {
			// special case for objectClass
			// Matches all entries, even if objectClass is not explicitly present,
			// because objectClass is fundamental to every LDAP entry by definition.
			if name == "objectclass" {
				return true
			}

			for k := range e.Attributes {
				if strings.ToLower(k) == name {
					return true
				}
			}
			return false
		}
	}

	parts := strings.Split(value, "*")
	var fs []func(string) bool
	for i, part := range parts {
		part := part
		if len(part) == 0 {
			continue
		}
		var f func(string, string) bool
		switch i {
		case 0:
			f = strings.HasPrefix
		case len(parts) - 1:
			f = strings.HasSuffix
		default:
			f = strings.Contains
		}
		fs = append(fs, func(s string) bool {
			return f(s, part)
		})
	}
	match := func(s string) bool {
		for _, f := range fs {
			if !f(s) {
				return false
			}
		}
		return true
	}

	return p.check(name, match)
}

func (p *parser) equal(name, value string) (predicate, error) {
	f := func(s string) bool {
		return strings.ToLower(value) == strings.ToLower(s)
	}

	if p.s != nil {
		t, ok := p.s.AttributeTypes[name]
		if ok {
			if t.Equality == "" {
				t.Equality = inferMatchingRule(t.Syntax)
			}
			switch t.Equality {
			case "caseIgnoreMatch", "2.5.13.2":
				f = func(s string) bool {
					return strings.EqualFold(value, s)
				}
			case "caseExactMatch", "2.5.13.5":
				f = func(s string) bool {
					return value == s
				}
			case "integerMatch", "2.5.13.14":
				v, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("invalid integer value %v: %v", value, err)
				}
				f = func(s string) bool {
					i, err := strconv.ParseInt(s, 10, 64)
					if err != nil {
						return false
					}
					return i == v
				}
			case "octetStringMatch", "2.5.13.17":
				v, err := base64.StdEncoding.DecodeString(value)
				if err != nil {
					return nil, fmt.Errorf("invalid octet value %v: %v", value, err)
				}
				f = func(s string) bool {
					b := []byte(s)
					return bytes.Equal(b, v)
				}
			case "booleanMatch", "2.5.13.13":
				f = func(s string) bool {
					return value == s
				}
			case "numericStringMatch", "2.5.13.8":
				if !isNumericString(value) {
					f = func(s string) bool { return false }
				} else {
					f = func(s string) bool {
						if !isNumericString(s) {
							return false
						}
						return value == s
					}
				}
			case "distinguishedNameMatch", "2.5.13.1":
				f = func(s string) bool {
					return strings.EqualFold(value, s)
				}
			case "telephoneNumberMatch", "2.5.13.20":
				v := strings.ReplaceAll(value, " ", "")
				v = strings.ReplaceAll(v, "-", "")
				f = func(s string) bool {
					s = strings.ReplaceAll(value, " ", "")
					s = strings.ReplaceAll(v, "-", "")
					return v == s
				}
			case "activeDirectoryObjectSidMatch", "0.0.0.0":
				v, err := sidToBytes(value)
				if err != nil {
					return nil, fmt.Errorf("invalid SID '%v': %v", value, err)
				}
				f = func(s string) bool {
					b := []byte(s)
					return bytes.Equal(b, v) || value == s
				}
			default:
				return nil, fmt.Errorf("unsupported equality type: %v", t)
			}
		}
	}
	return p.check(name, f), nil
}

func and(fs []predicate) predicate {
	return func(e Entry) bool {
		for _, f := range fs {
			if !f(e) {
				return false
			}
		}
		return true
	}
}

func or(fs []predicate) predicate {
	return func(e Entry) bool {
		for _, f := range fs {
			if f(e) {
				return true
			}
		}
		return false
	}
}

func not(f predicate) predicate {
	return func(e Entry) bool {
		return !f(e)
	}
}

func (p *parser) greaterOrEqual(name, value string) predicate {
	n, err := strconv.ParseFloat(value, 64)
	var f func(string) bool
	if err != nil {
		f = func(s string) bool {
			return s >= value
		}
	} else {
		f = func(s string) bool {
			toCompare, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return false
			}
			return toCompare >= n
		}
	}
	return p.check(name, f)
}

func (p *parser) lessOrEqual(name, value string) predicate {
	n, err := strconv.ParseFloat(value, 64)
	var f func(string) bool
	if err != nil {
		f = func(s string) bool {
			return s <= value
		}
	} else {
		f = func(s string) bool {
			toCompare, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return false
			}
			return toCompare <= n
		}
	}
	return p.check(name, f)
}

func (p *parser) check(name string, f func(string) bool) predicate {
	return func(e Entry) bool {
		for k, attrs := range e.Attributes {
			if strings.ToLower(name) != strings.ToLower(k) {
				continue
			}
			for _, attr := range attrs {
				if f(attr) {
					return true
				}
			}
		}
		return false
	}
}

func (p *parser) predicateExtensible(name, rule, value string) predicate {
	switch rule {
	case "1.2.840.113556.1.4.803": // bitwise AND
		mask, _ := strconv.Atoi(value)
		return func(e Entry) bool {
			v := e.getInt(name)
			return v&mask == mask
		}
	case "1.2.840.113556.1.4.804": // bitwise OR
		mask, _ := strconv.Atoi(value)
		return func(e Entry) bool {
			v := e.getInt(name)
			return v&mask != 0
		}
	}
	// fallback: unsupported rule
	return func(e Entry) bool { return false }
}

func getPageInfo(controls []ldap.Control, ctx context.Context) (int64, int64) {
	for _, control := range controls {
		switch ctrl := control.(type) {
		case *ldap.PagedResultsControl:
			page := ldap.PagingFromContext(ctx)
			pagedIndex, ok := page.Cookies[ctrl.Cookie]
			if !ok {
				pagedIndex = 0
			}
			return ctrl.PageSize, pagedIndex
		}
	}
	return -1, 0
}

func setPageCookie(controls []ldap.Control, pageIndex int64, ctx context.Context) {
	for _, control := range controls {
		switch ctrl := control.(type) {
		case *ldap.PagedResultsControl:
			name := gofakeit.LetterN(6)
			ctrl.Cookie = name
			page := ldap.PagingFromContext(ctx)
			page.Cookies[name] = pageIndex
		}
	}
}

func isNumericString(s string) bool {
	for _, ch := range s {
		if !unicode.IsNumber(ch) {
			return false
		}
	}
	return true
}

// Levenshtein function calculates the Levenshtein distance between two strings.
func levenshtein(a, b string) int {
	// Create a matrix to hold the distances
	matrix := make([][]int, len(a)+1)
	for i := range matrix {
		matrix[i] = make([]int, len(b)+1)
	}

	// Initialize the first row and column
	for i := 0; i <= len(a); i++ {
		matrix[i][0] = i
	}
	for j := 0; j <= len(b); j++ {
		matrix[0][j] = j
	}

	// Fill in the rest of the matrix
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			substitutionCost := 0
			if a[i-1] != b[j-1] {
				substitutionCost = 1
			}
			// get the smallest of three numbers
			matrix[i][j] = int(math.Min(
				float64(matrix[i-1][j]+1), // Deletion
				math.Min(
					float64(matrix[i][j-1]+1), // Insertion
					float64(matrix[i-1][j-1]+substitutionCost),
				), // Substitution
			))
		}
	}

	// Return the final Levenshtein distance
	return matrix[len(a)][len(b)]
}

// Converts sddl Sid to []byte
func sidToBytes(sid string) ([]byte, error) {
	sid = strings.ReplaceAll(sid, "S-", "")
	parts := strings.Split(sid, "-")

	if len(parts) < 3 {
		return nil, fmt.Errorf("invalid sid string format %v", sid)
	}

	var result []byte

	// Revision
	rev, revErr := strconv.ParseUint(parts[0], 10, 32)
	if revErr != nil {
		return nil, fmt.Errorf("invalid SID revision value value '%v' at position: %v", parts[0], 0)
	}
	if rev > 255 {
		return nil, fmt.Errorf("SID revision value '%v' out of byte range (0-255) at position: %v", parts[1], 0)
	}
	result = append(result, byte(rev))

	// SubAuthorityCount
	result = append(result, byte(len(parts)-2))

	// IdentifierAuthority
	for range 5 {
		result = append(result, 0)
	}
	authId, authIdErr := strconv.ParseUint(parts[1], 10, 32)
	if authIdErr != nil {
		return nil, fmt.Errorf("invalid uint value '%v' at position: %v", parts[1], 1)
	}
	if authId > 255 {
		return nil, fmt.Errorf("IdentifierAuthority value '%v' out of byte range (0-255) at position: %v", parts[1], 1)
	}
	result = append(result, byte(authId))
	for i, part := range parts[2:] {
		val, valErr := strconv.ParseUint(part, 10, 32)
		if valErr != nil {
			return nil, fmt.Errorf("invalid uint value '%v' at position: %v", part, i+2)
		}
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, uint32(val))
		result = append(result, b...)
	}

	return result, nil
}
