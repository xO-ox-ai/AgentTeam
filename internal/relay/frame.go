package relay

import (
	"encoding/binary"
	"errors"
)

// Frame is the subset of codex.exec_server.relay.v1 used by the controller.
// The decoder skips unknown fields for forward compatibility and bounds input.
type Frame struct {
	Stream  string
	Kind    int
	Seq     uint32
	Payload []byte
}

const (
	Data      = 5
	Ack       = 6
	Resume    = 7
	Reset     = 8
	Heartbeat = 9
	Handshake = 10
)

func field(b []byte, n int, p []byte) []byte {
	b = binary.AppendUvarint(b, uint64(n<<3|2))
	b = binary.AppendUvarint(b, uint64(len(p)))
	return append(b, p...)
}
func number(b []byte, n int, v uint64) []byte {
	b = binary.AppendUvarint(b, uint64(n<<3))
	return binary.AppendUvarint(b, v)
}
func (f Frame) Encode() []byte {
	b := number(nil, 1, 1)
	b = field(b, 2, []byte(f.Stream))
	var body []byte
	switch f.Kind {
	case Data:
		body = number(body, 1, uint64(f.Seq))
		body = number(body, 3, 1)
		body = field(body, 4, f.Payload)
	case Handshake:
		body = field(body, 1, f.Payload)
	case Reset:
		body = field(body, 1, []byte("controller_disconnected"))
	}
	return field(b, f.Kind, body)
}

type value struct {
	n, wire int
	u       uint64
	b       []byte
}

func fields(b []byte) ([]value, error) {
	var out []value
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 || tag>>3 == 0 {
			return nil, errors.New("invalid protobuf tag")
		}
		b = b[n:]
		v := value{n: int(tag >> 3), wire: int(tag & 7)}
		switch v.wire {
		case 0:
			v.u, n = binary.Uvarint(b)
			if n <= 0 {
				return nil, errors.New("invalid protobuf varint")
			}
			b = b[n:]
		case 2:
			sz, m := binary.Uvarint(b)
			if m <= 0 || sz > uint64(len(b)-m) {
				return nil, errors.New("invalid protobuf length")
			}
			b = b[m:]
			v.b = b[:int(sz)]
			b = b[int(sz):]
		case 1:
			if len(b) < 8 {
				return nil, errors.New("truncated fixed64")
			}
			b = b[8:]
		case 5:
			if len(b) < 4 {
				return nil, errors.New("truncated fixed32")
			}
			b = b[4:]
		default:
			return nil, errors.New("unsupported protobuf wire type")
		}
		out = append(out, v)
		if len(out) > 128 {
			return nil, errors.New("too many protobuf fields")
		}
	}
	return out, nil
}
func Decode(b []byte) (Frame, error) {
	var f Frame
	if len(b) > 256*1024 {
		return f, errors.New("relay frame too large")
	}
	fs, err := fields(b)
	if err != nil {
		return f, err
	}
	version := uint64(0)
	for _, v := range fs {
		switch {
		case v.n == 1 && v.wire == 0:
			version = v.u
		case v.n == 2 && v.wire == 2:
			f.Stream = string(v.b)
		case v.n >= 5 && v.n <= 10 && v.wire == 2:
			if f.Kind != 0 {
				return f, errors.New("multiple relay bodies")
			}
			f.Kind = v.n
			body, err := fields(v.b)
			if err != nil {
				return f, err
			}
			var segments, index uint64
			for _, x := range body {
				if f.Kind == Data {
					switch x.n {
					case 1:
						f.Seq = uint32(x.u)
						if x.u > 1<<32-1 {
							return f, errors.New("sequence overflow")
						}
					case 2:
						index = x.u
					case 3:
						segments = x.u
					case 4:
						f.Payload = x.b
					}
				} else if x.n == 1 {
					f.Payload = x.b
				}
			}
			if f.Kind == Data && (segments != 1 || index != 0 || len(f.Payload) == 0) {
				return f, errors.New("invalid relay data")
			}
		}
	}
	if version != 1 || f.Stream == "" || len(f.Stream) > 128 || f.Kind == 0 {
		return f, errors.New("invalid relay frame")
	}
	return f, nil
}
