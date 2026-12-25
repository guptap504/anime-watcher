package cast

import (
	"encoding/binary"
	"fmt"
	"io"
)

const (
	protoVersionCastV2 = 0
	payloadTypeString  = 0
	payloadTypeBinary  = 1

	nsConnection = "urn:x-cast:com.google.cast.tp.connection"
	nsHeartbeat  = "urn:x-cast:com.google.cast.tp.heartbeat"
	nsReceiver   = "urn:x-cast:com.google.cast.receiver"
	nsMedia      = "urn:x-cast:com.google.cast.media"

	defaultMediaReceiverAppID = "CC1AD845"
)

// CastMessage mirrors extensions.api.cast_channel.CastMessage (Cast v2 protobuf wire format).
type CastMessage struct {
	ProtocolVersion uint64
	SourceID        string
	DestinationID   string
	Namespace       string
	PayloadType     uint64
	PayloadUTF8     string
	PayloadBinary   []byte
}

// EncodeCastMessage serializes a CastMessage using standard protobuf wire encoding.
func EncodeCastMessage(m CastMessage) []byte {
	var out []byte
	// Field 1: protocol_version (varint, required)
	out = appendVarintField(out, 1, m.ProtocolVersion)
	// Field 2: source_id (string, required)
	out = appendBytesField(out, 2, []byte(m.SourceID))
	// Field 3: destination_id (string, required)
	out = appendBytesField(out, 3, []byte(m.DestinationID))
	// Field 4: namespace (string, required)
	out = appendBytesField(out, 4, []byte(m.Namespace))
	// Field 5: payload_type (varint, required)
	out = appendVarintField(out, 5, m.PayloadType)
	// Field 6: payload_utf8 (optional string)
	if m.PayloadType == payloadTypeString {
		out = appendBytesField(out, 6, []byte(m.PayloadUTF8))
	}
	// Field 7: payload_binary (optional bytes)
	if m.PayloadType == payloadTypeBinary && len(m.PayloadBinary) > 0 {
		out = appendBytesField(out, 7, m.PayloadBinary)
	}
	return out
}

// DecodeCastMessage decodes a protobuf-encoded CastMessage.
func DecodeCastMessage(data []byte) (CastMessage, error) {
	var m CastMessage
	i := 0
	n := len(data)
	for i < n {
		tag, read := binary.Uvarint(data[i:])
		if read <= 0 {
			return m, fmt.Errorf("invalid protobuf tag at offset %d", i)
		}
		i += read
		fieldNum := tag >> 3
		wireType := tag & 0x7

		switch wireType {
		case 0: // varint
			val, vread := binary.Uvarint(data[i:])
			if vread <= 0 {
				return m, fmt.Errorf("invalid varint for field %d", fieldNum)
			}
			i += vread
			switch fieldNum {
			case 1:
				m.ProtocolVersion = val
			case 5:
				m.PayloadType = val
			}
		case 2: // length-delimited
			l, lread := binary.Uvarint(data[i:])
			if lread <= 0 || i+lread+int(l) > n {
				return m, fmt.Errorf("invalid length-delimited field %d", fieldNum)
			}
			i += lread
			val := data[i : i+int(l)]
			i += int(l)
			switch fieldNum {
			case 2:
				m.SourceID = string(val)
			case 3:
				m.DestinationID = string(val)
			case 4:
				m.Namespace = string(val)
			case 6:
				m.PayloadUTF8 = string(val)
			case 7:
				cp := make([]byte, len(val))
				copy(cp, val)
				m.PayloadBinary = cp
			}
		case 1: // 64-bit fixed
			if i+8 > n {
				return m, fmt.Errorf("truncated 64-bit field %d", fieldNum)
			}
			i += 8
		case 5: // 32-bit fixed
			if i+4 > n {
				return m, fmt.Errorf("truncated 32-bit field %d", fieldNum)
			}
			i += 4
		default:
			return m, fmt.Errorf("unsupported protobuf wire type %d", wireType)
		}
	}
	return m, nil
}

// WriteFrame writes a 4-byte big-endian length-prefixed CastMessage to w.
func WriteFrame(w io.Writer, m CastMessage) error {
	payload := EncodeCastMessage(m)
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// ReadFrame reads a 4-byte big-endian length-prefixed CastMessage from r.
func ReadFrame(r io.Reader) (CastMessage, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return CastMessage{}, err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > 4*1024*1024 {
		return CastMessage{}, fmt.Errorf("invalid cast frame size: %d", size)
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return CastMessage{}, err
	}
	return DecodeCastMessage(buf)
}

func appendVarintField(dst []byte, fieldNum uint64, val uint64) []byte {
	dst = binary.AppendUvarint(dst, (fieldNum<<3)|0)
	dst = binary.AppendUvarint(dst, val)
	return dst
}

func appendBytesField(dst []byte, fieldNum uint64, val []byte) []byte {
	dst = binary.AppendUvarint(dst, (fieldNum<<3)|2)
	dst = binary.AppendUvarint(dst, uint64(len(val)))
	dst = append(dst, val...)
	return dst
}
