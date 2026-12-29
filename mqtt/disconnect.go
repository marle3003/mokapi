package mqtt

type DisconnectReason uint8

const (
	DisconnectNormal           DisconnectReason = iota
	DisconnectWithWillMessage  DisconnectReason = 4
	DisconnectProtocolError    DisconnectReason = 0x82
	DisconnectKeepAliveTimeout DisconnectReason = 0x8D
	DisconnectSessionTakenOver DisconnectReason = 0x8E
	DisconnectPacketTooLarge   DisconnectReason = 0x95
)

type DisconnectRequest struct {
	Reason     DisconnectReason
	Properties Properties
}

func (r *DisconnectRequest) Read(d *Decoder, _ *Header) {
	if d.leftSize > 0 {
		r.Reason = DisconnectReason(d.ReadUInt8())
	}
	// properties are optional if the packet ends after the reason code
	if d.IsV5() && d.leftSize > 0 {
		r.Properties = Properties{}
		r.Properties.Read(d)
	}
}

func (r *DisconnectRequest) Write(e *Encoder, _ *Header) {
	if r.Reason != 0 {
		e.writeByte(uint8(r.Reason))
	}
}
