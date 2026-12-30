package imap

import (
	"fmt"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"strings"
	"time"
)

const SearchDateLayout = "2-Jan-2006"

const charsetKey = "CHARSET"

// searchCharsets are the charsets of SEARCH strings Mokapi accepts. Strings are
// compared as UTF-8, US-ASCII is a subset of it.
var searchCharsets = []string{"UTF-8", "US-ASCII"}

type SearchRequest struct {
	Criteria *SearchCriteria
	IsUid    bool
}

type SearchCriteria struct {
	Seq Set
	UID Set

	Flag    []Flag
	NotFlag []Flag

	Before     time.Time
	Since      time.Time
	SentBefore time.Time
	SentSince  time.Time

	Body []string
	Text []string

	Larger  int64
	Smaller int64

	Not []SearchCriteria
	Or  [][2]SearchCriteria

	Headers []HeaderCriteria
}

type HeaderCriteria struct {
	Name  string
	Value string
}

type SearchResponse struct {
	All Set
}

func (c *conn) handleSearch(tag string, d *Decoder, isUid bool) error {
	r := &SearchRequest{
		Criteria: &SearchCriteria{},
		IsUid:    isUid,
	}

	if startsWithKey(d, charsetKey) {
		charset, err := readCharset(d)
		if err != nil {
			return c.writeBadSearch(tag, err)
		}
		if !isSearchCharset(charset) {
			return c.writeResponse(tag, &response{
				status: no,
				code:   responseCode(fmt.Sprintf("BADCHARSET (%s)", strings.Join(searchCharsets, " "))),
				text:   "Charset is not supported",
			})
		}
	}

	for {
		err := readSearchKey(r.Criteria, d)
		if err != nil {
			return c.writeBadSearch(tag, err)
		}
		if !d.IsSP() {
			break
		}
		d.SP()
	}
	// literals and everything else the parser did not consume
	if err := d.Error(); err != nil {
		return c.writeBadSearch(tag, err)
	}
	if d.msg != "" {
		return c.writeBadSearch(tag, fmt.Errorf("unexpected %q", d.msg))
	}

	res, err := c.handler.Search(r, c.ctx)
	if err != nil {
		return c.writeResponse(tag, &response{
			status: no,
			text:   err.Error(),
		})
	}
	err = c.writeSearchResponse(res)
	if err != nil {
		return err
	}

	return c.writeResponse(tag, &response{
		status: ok,
		text:   "SEARCH completed",
	})
}

func (c *conn) writeBadSearch(tag string, err error) error {
	return c.writeResponse(tag, &response{
		status: bad,
		text:   fmt.Sprintf("Invalid SEARCH: %v", err),
	})
}

// startsWithKey reports whether the next word of d is key, in any case.
func startsWithKey(d *Decoder, key string) bool {
	if len(d.msg) < len(key) || !strings.EqualFold(d.msg[:len(key)], key) {
		return false
	}
	return len(d.msg) == len(key) || d.msg[len(key)] == ' '
}

// readCharset reads "CHARSET <name>" and the space that must be followed by at least one search key.
func readCharset(d *Decoder) (string, error) {
	d.Atom()
	name, err := d.SP().String()
	if err != nil {
		return "", err
	}
	if name == "" || d.ExpectSP() != nil || d.msg == "" {
		return "", fmt.Errorf("%s needs a charset and a search key", charsetKey)
	}
	return name, nil
}

func isSearchCharset(name string) bool {
	for _, c := range searchCharsets {
		if strings.EqualFold(c, name) {
			return true
		}
	}
	return false
}

func readSearchKey(criteria *SearchCriteria, d *Decoder) error {
	if d.IsList() {
		return d.List(func() error {
			return readSearchKey(criteria, d)
		})
	}
	return readAtomSearchKey(criteria, d)
}

func readAtomSearchKey(criteria *SearchCriteria, d *Decoder) error {
	key := strings.ToUpper(d.Read(func(r byte) bool {
		return r == '*' || isAtom(r)
	}))
	if key == "" {
		return nil
	}
	switch key {
	case "ALL":
		// do nothing
	case "ANSWERED", "DELETED", "DRAFT", "FLAGGED", "RECENT", "SEEN":
		criteria.Flag = append(criteria.Flag, toFlag(key))
	case "UNANSWERED", "UNDELETED", "UNDRAFT", "UNFLAGGED", "UNSEEN":
		criteria.NotFlag = append(criteria.NotFlag, toFlag(strings.TrimPrefix(key, "UN")))
	case "NEW":
		criteria.Flag = append(criteria.Flag, toFlag("RECENT"))
		criteria.NotFlag = append(criteria.NotFlag, toFlag("SEEN"))
	case "OLD":
		criteria.NotFlag = append(criteria.NotFlag, toFlag("RECENT"))
	case "KEYWORD", "UNKEYWORD":
		flag, err := readKeyword(d.SP())
		if err != nil {
			return err
		}
		if key == "KEYWORD" {
			criteria.Flag = append(criteria.Flag, flag)
		} else {
			criteria.NotFlag = append(criteria.NotFlag, flag)
		}
	case "BCC", "CC", "FROM", "TO", "SUBJECT":
		value, err := d.SP().String()
		if err != nil {
			return err
		}
		hc := HeaderCriteria{
			Name:  cases.Title(language.English).String(strings.ToLower(key)),
			Value: strings.ToLower(value),
		}
		criteria.Headers = append(criteria.Headers, hc)
	case "BEFORE", "ON", "SENTBEFORE", "SENTON", "SENTSINCE", "SINCE":
		value, err := d.SP().String()
		if err != nil {
			return err
		}
		date, err := time.Parse(SearchDateLayout, value)
		if err != nil {
			return err
		}

		op := &SearchCriteria{}
		switch key {
		case "BEFORE":
			op.Before = date
		case "ON":
			op.Since = date
			op.Before = date.Add(24 * time.Hour)
		case "SENTBEFORE":
			op.SentBefore = date
		case "SENTON":
			op.SentSince = date
			op.SentBefore = date.Add(24 * time.Hour)
		case "SENTSINCE":
			op.SentSince = date
		case "SINCE":
			op.Since = date
		}
		criteria.And(op)
	case "BODY":
		value, err := d.SP().String()
		if err != nil {
			return err
		}
		criteria.Body = append(criteria.Body, strings.ToLower(value))
	case "HEADER":
		hc := HeaderCriteria{}
		var err error
		hc.Name, err = d.SP().String()
		if err != nil {
			return err
		}
		hc.Value, err = d.SP().String()
		if err != nil {
			return err
		}
		hc.Value = strings.ToLower(hc.Value)
		criteria.Headers = append(criteria.Headers, hc)
	case "LARGER", "SMALLER":
		v, err := d.SP().Int64()
		if err != nil {
			return err
		}
		if key == "LARGER" {
			criteria.And(&SearchCriteria{Larger: v})
		} else {
			criteria.And(&SearchCriteria{Smaller: v})
		}
	case "NOT":
		not := SearchCriteria{}
		err := readSearchKey(&not, d.SP())
		if err != nil {
			return err
		}
		criteria.Not = append(criteria.Not, not)
	case "OR":
		var or [2]SearchCriteria
		if err := readSearchKey(&or[0], d.SP()); err != nil {
			return err
		}
		if err := readSearchKey(&or[1], d.SP()); err != nil {
			return err
		}
		criteria.Or = append(criteria.Or, or)
	case "TEXT":
		value, err := d.SP().String()
		if err != nil {
			return err
		}
		criteria.Text = append(criteria.Text, strings.ToLower(value))
	case "UID":
		set, err := d.SP().Sequence()
		if err != nil {
			return err
		}
		criteria.UID = &set
	default:
		set, err := parseSequence(key)
		if err != nil {
			return err
		}
		criteria.Seq = &set
	}
	return nil
}

func (c *conn) writeSearchResponse(res *SearchResponse) error {
	var nums []uint32
	if res.All != nil {
		var enumerable bool
		nums, enumerable = res.All.Nums()
		if !enumerable {
			return fmt.Errorf("failed to enumerate message numbers")
		}
	}
	// RFC 3501 7.2.5: also an empty result is answered with "* SEARCH"
	e := &Encoder{}
	e.Atom(untagged).SP().Atom("SEARCH")
	for _, n := range nums {
		e.SP().Number(n)
	}
	return e.WriteTo(c.tpc)
}

func (c *SearchCriteria) And(other *SearchCriteria) {
	c.Before = before(c.Before, other.Before)
	c.Since = after(c.Since, other.Since)
	c.SentBefore = before(c.SentBefore, other.SentBefore)
	c.SentSince = after(c.SentSince, other.SentSince)

	c.Larger = larger(c.Larger, other.Larger)
	c.Smaller = smaller(c.Smaller, other.Smaller)
}

func before(t1, t2 time.Time) time.Time {
	switch {
	case t1.IsZero():
		return t2
	case t2.IsZero():
		return t1
	case t1.Before(t2):
		return t1
	default:
		return t2
	}
}

func after(t1, t2 time.Time) time.Time {
	switch {
	case t1.IsZero():
		return t2
	case t2.IsZero():
		return t1
	case t1.After(t2):
		return t1
	default:
		return t2
	}
}

func larger(v1, v2 int64) int64 {
	if v1 > v2 {
		return v1
	}
	return v2
}

// smaller returns the lower limit, 0 means no limit.
func smaller(v1, v2 int64) int64 {
	switch {
	case v1 == 0:
		return v2
	case v2 == 0:
		return v1
	default:
		return min(v1, v2)
	}
}

// readKeyword reads the flag of KEYWORD and UNKEYWORD. A keyword keeps its name as written
// (STORE does the same), a system flag is normalized.
func readKeyword(d *Decoder) (Flag, error) {
	name, err := d.ReadFlag()
	if err != nil {
		return "", err
	}
	if name == "" || name == "\\" {
		return "", fmt.Errorf("missing flag")
	}
	if system, isSystem := strings.CutPrefix(name, "\\"); isSystem {
		return toFlag(system), nil
	}
	return Flag(name), nil
}

func toFlag(s string) Flag {
	return Flag("\\" + cases.Title(language.English).String(strings.ToLower(s)))
}
