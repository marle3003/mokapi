package mqtt

import (
	"bytes"
	"fmt"
)

const (
	PayloadFormatIndicator   byte = 0x1
	MessageExpiryInterval    byte = 0x2
	ContentType              byte = 0x3
	ResponseTopic            byte = 0x8
	CorrelationData          byte = 0x9
	SessionExpiryInterval    byte = 0x11
	AssignedClientIdentifier byte = 0x12
	ReasonString             byte = 0x1F
	MaximumPacketSize        byte = 0x27
	UserProperty             byte = 0x26
)

type Properties map[byte]any

func (p Properties) Read(d *Decoder) {
	propLen := d.ReadVariableInt()
	if propLen == 0 {
		return
	}

	stopAt := d.leftSize - propLen
	for d.leftSize > stopAt && d.leftSize > 0 && d.err == nil {
		propID := d.ReadUInt8()
		switch propID {
		case SessionExpiryInterval, MaximumPacketSize:
			p[propID] = d.ReadInt32()
		case ReasonString, ContentType, AssignedClientIdentifier:
			p[propID] = d.ReadString()
		case UserProperty:
			if p[propID] == nil {
				p[propID] = map[string]string{}
			}
			key := d.ReadString()
			val := d.ReadString()
			p[propID].(map[string]string)[key] = val
		default:
			d.skipProperty(propID)
		}
	}
}

func (p Properties) Write(e *Encoder) {
	if len(p) == 0 {
		e.WriteVariableInt(0)
		return
	}

	var b bytes.Buffer
	propBuffer := NewEncoder(&b, e.protocolVersion)
	for id, val := range p {
		propBuffer.writeByte(id)

		switch v := val.(type) {
		case string:
			propBuffer.writeString(v)
		case int32:
			propBuffer.writeInt32(v)
		}
	}

	e.WriteVariableInt(b.Len())
	e.Write(b.Bytes())
}

func (p Properties) SessionExpiryInterval() int32 {
	if p == nil {
		return 0
	}
	v, ok := p[SessionExpiryInterval]
	if !ok {
		return 0
	}
	return v.(int32)
}

func (p Properties) ReasonString() string {
	if p == nil {
		return ""
	}
	v, ok := p[ReasonString]
	if !ok {
		return ""
	}
	return v.(string)
}

// PublishProperties are the MQTT 5 properties of a PUBLISH packet that Mokapi
// forwards and exposes. Other properties are skipped when reading.
type PublishProperties struct {
	ContentType            string
	PayloadFormatIndicator *byte
	ResponseTopic          string
	CorrelationData        []byte
	MessageExpiryInterval  *uint32
}

func (p *PublishProperties) Read(d *Decoder) {
	propLen := d.ReadVariableInt()
	stopAt := d.leftSize - propLen
	for d.leftSize > stopAt && d.err == nil {
		propID := d.ReadUInt8()
		switch propID {
		case PayloadFormatIndicator:
			v := d.ReadUInt8()
			p.PayloadFormatIndicator = &v
		case MessageExpiryInterval:
			v := d.ReadUInt32()
			p.MessageExpiryInterval = &v
		case ContentType:
			p.ContentType = d.ReadString()
		case ResponseTopic:
			p.ResponseTopic = d.ReadString()
		case CorrelationData:
			p.CorrelationData = d.ReadBytes()
		default:
			d.skipProperty(propID)
		}
	}
}

// Write writes the properties in the order of their identifiers so that the
// encoded packet is deterministic.
func (p *PublishProperties) Write(e *Encoder) {
	var b bytes.Buffer
	pe := NewEncoder(&b, e.protocolVersion)
	if p.PayloadFormatIndicator != nil {
		pe.writeByte(PayloadFormatIndicator)
		pe.writeByte(*p.PayloadFormatIndicator)
	}
	if p.MessageExpiryInterval != nil {
		pe.writeByte(MessageExpiryInterval)
		pe.writeUInt32(*p.MessageExpiryInterval)
	}
	if p.ContentType != "" {
		pe.writeByte(ContentType)
		pe.writeString(p.ContentType)
	}
	if p.ResponseTopic != "" {
		pe.writeByte(ResponseTopic)
		pe.writeString(p.ResponseTopic)
	}
	if len(p.CorrelationData) > 0 {
		pe.writeByte(CorrelationData)
		pe.writeBinary(p.CorrelationData)
	}

	e.WriteVariableInt(b.Len())
	e.Write(b.Bytes())
}

// skipProperty consumes the value of a property Mokapi does not use. The
// value type is defined by the property identifier (MQTT 5, section 2.2.2.2).
func (d *Decoder) skipProperty(id byte) {
	switch id {
	case 0x01, 0x17, 0x19, 0x24, 0x25, 0x28, 0x29, 0x2A: // byte
		d.ReadUInt8()
	case 0x13, 0x21, 0x22, 0x23: // two byte integer
		d.ReadUInt16()
	case 0x02, 0x11, 0x18, 0x27: // four byte integer
		d.ReadUInt32()
	case 0x0B: // variable byte integer
		d.ReadVariableInt()
	case 0x03, 0x08, 0x12, 0x15, 0x1A, 0x1C, 0x1F: // UTF-8 string
		d.ReadString()
	case 0x09, 0x16: // binary data
		d.ReadBytes()
	case UserProperty: // string pair
		d.ReadString()
		d.ReadString()
	default:
		d.err = fmt.Errorf("mqtt: unknown property identifier 0x%x", id)
	}
}
