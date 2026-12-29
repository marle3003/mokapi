package mqtt

type ConnectRequest struct {
	Protocol     string
	Version      byte
	HasUsername  bool
	HasPassword  bool
	WillRetain   bool
	WillQoS      byte
	WillFlag     bool
	CleanSession bool
	KeepAlive    uint16
	ClientId     string
	Topic        string
	Message      []byte
	Username     string
	Password     string
	Properties   Properties

	// WillProperties are the MQTT 5 properties of the will message
	WillProperties PublishProperties
}

func (r *ConnectRequest) Read(d *Decoder, _ *Header) {
	r.Protocol = d.ReadString()
	r.Version = d.ReadUInt8()

	b := d.ReadUInt8()
	r.HasUsername = (b>>7)&0x1 > 0
	r.HasPassword = (b>>6)&0x1 > 0
	r.WillRetain = (b>>5)&0x1 > 0
	r.WillQoS = (b >> 3) & 0x3
	r.WillFlag = (b>>2)&0x1 > 0
	r.CleanSession = (b>>1)&0x1 > 0
	r.KeepAlive = d.ReadUInt16()

	if r.Version == 5 {
		r.Properties = Properties{}
		r.Properties.Read(d)
	}

	r.ClientId = d.ReadString()

	if r.WillFlag {
		if r.Version == 5 {
			r.WillProperties.Read(d)
		}
		r.Topic = d.ReadString()
		r.Message = d.ReadBytes()
	}

	if r.HasUsername {
		r.Username = d.ReadString()
	}
	if r.HasPassword {
		r.Password = d.ReadString()
	}
}

func (r *ConnectRequest) Write(e *Encoder, _ *Header) {
	e.writeString(r.Protocol)
	e.writeByte(r.Version)
	b := byte(0)
	if r.HasUsername {
		b |= 0x1 << 7
	}
	if r.HasPassword {
		b |= 0x1 << 6
	}
	if r.WillRetain {
		b |= 0x1 << 5
	}
	b |= (r.WillQoS & 0x3) << 3
	if r.WillFlag {
		b |= 0x1 << 2
	}
	if r.CleanSession {
		b |= 0x1 << 1
	}
	e.writeByte(b)
	e.writeUInt16(r.KeepAlive)

	if r.Version == 5 {
		r.Properties.Write(e)
	}

	e.writeString(r.ClientId)

	if r.WillFlag {
		if r.Version == 5 {
			r.WillProperties.Write(e)
		}
		e.writeString(r.Topic)
		e.writeInt16(int16(len(r.Message)))
		e.Write(r.Message)
	}

	if r.HasUsername {
		e.writeString(r.Username)
	}
	if r.HasPassword {
		e.writeString(r.Password)
	}
}

type ConnectResponse struct {
	SessionPresent bool
	ReasonCode     Code
	Properties     Properties
}

func (r *ConnectResponse) Write(e *Encoder, _ *Header) {
	if r.SessionPresent {
		e.writeByte(0x1)
	} else {
		e.writeByte(0x0)
	}
	e.writeByte(r.ReasonCode.Code)
	if e.IsV5() {
		r.Properties.Write(e)
	}
}

func (r *ConnectResponse) Read(d *Decoder, _ *Header) {
	r.SessionPresent = d.ReadUInt8() == 0x1
	r.ReasonCode = Code{
		Code: d.ReadUInt8(),
	}

	if d.IsV5() {
		r.Properties = Properties{}
		r.Properties.Read(d)
	}
}
