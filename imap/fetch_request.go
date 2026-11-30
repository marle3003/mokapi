package imap

import (
	"strings"
)

func parseFetch(d *Decoder) (*FetchRequest, error) {
	r := &FetchRequest{}
	var err error

	r.Sequence, err = d.Sequence()
	if err != nil {
		return r, err
	}

	if !d.SP().is("(") {
		err = parseFetchAttribute(d, r, true)
	} else {
		err = d.List(func() error {
			return parseFetchAttribute(d, r, false)
		})
	}

	return r, err
}

// parseFetchAttribute reads one fetch attribute into r. The macros ALL, FAST
// and FULL are only valid as a single attribute without parentheses
// (RFC 3501 fetch = sequence-set SP ("ALL" / "FULL" / "FAST" / fetch-att / "(" fetch-att *(SP fetch-att) ")")).
func parseFetchAttribute(d *Decoder, r *FetchRequest, macrosAllowed bool) error {
	key, err := d.String()
	if err != nil {
		return err
	}
	key = strings.ToUpper(key)

	if macrosAllowed {
		switch key {
		case "FAST":
			r.Options.Flags = true
			r.Options.InternalDate = true
			r.Options.RFC822Size = true
			return nil
		case "ALL":
			r.Options.Flags = true
			r.Options.InternalDate = true
			r.Options.RFC822Size = true
			r.Options.Envelope = true
			return nil
		case "FULL":
			r.Options.Flags = true
			r.Options.InternalDate = true
			r.Options.RFC822Size = true
			r.Options.Envelope = true
			r.Options.BodyStructure = true
			return nil
		}
	}

	switch key {
	case "UID":
		r.Options.UID = true
	case "FLAGS":
		r.Options.Flags = true
	case "INTERNALDATE":
		r.Options.InternalDate = true
	case "RFC822.SIZE":
		r.Options.RFC822Size = true
	case "BODYSTRUCTURE":
		r.Options.BodyStructure = true
	case "BODY.PEEK":
		body := FetchBodySection{Peek: true}
		if err = body.decode(d); err != nil {
			return err
		}
		r.Options.Body = append(r.Options.Body, body)
	case "BODY":
		if !d.is("[") {
			r.Options.BodyStructure = true
			return nil
		}
		body := FetchBodySection{}
		if err = body.decode(d); err != nil {
			return err
		}
		r.Options.Body = append(r.Options.Body, body)
	}
	return nil
}

func (s *FetchBodySection) decode(d *Decoder) error {
	var err error
	if err = d.expect("["); err != nil {
		return err
	}

	var specifier string
	s.Parts, specifier = parseSectionParts(d)

	switch strings.ToUpper(specifier) {
	case "HEADER":
		s.Specifier = "header"
	case "HEADER.FIELDS":
		s.Specifier = "header"
		err = d.SP().List(func() error {
			var field string
			field, err = d.String()
			s.Fields = append(s.Fields, field)
			return err
		})
		if err != nil {
			return err
		}
	case "TEXT":
		s.Specifier = "text"
	default:
		s.Specifier = strings.ToLower(specifier)
	}
	if err = d.expect("]"); err != nil {
		return err
	}
	if d.is("<") {
		part := BodyPart{}
		_ = d.expect("<")
		part.Offset, err = d.Number()
		if err != nil {
			return err
		}
		if err = d.expect("."); err != nil {
			return err
		}
		part.Limit, err = d.Number()
		if err != nil {
			return err
		}
		if err = d.expect(">"); err != nil {
			return err
		}
		s.Partially = &part
	}
	return nil
}

func parseSectionParts(d *Decoder) (parts []int, specifier string) {
	for {
		if len(parts) > 0 {
			if err := d.expect("."); err != nil {
				return
			}
		}
		num, err := d.Number()
		if err != nil {
			specifier, _ = d.String()
			return
		}
		parts = append(parts, int(num))
	}
}
