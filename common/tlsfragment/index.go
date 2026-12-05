package tf

import (
	"encoding/binary"
)

const (
	recordLayerHeaderLen    int    = 5
	handshakeHeaderLen      int    = 6
	randomDataLen           int    = 32
	sessionIDHeaderLen      int    = 1
	cipherSuiteHeaderLen    int    = 2
	compressMethodHeaderLen int    = 1
	extensionsHeaderLen     int    = 2
	extensionHeaderLen      int    = 4
	sniExtensionHeaderLen   int    = 5
	dummyCCSRecordLen       int    = 6
	changeCipherSpecType    uint8  = 20
	contentType             uint8  = 22
	handshakeType           uint8  = 1
	sniExtensionType        uint16 = 0
	sniNameDNSHostnameType  uint8  = 0
	tlsVersionBitmask       uint16 = 0xFFFC
	tls13                   uint16 = 0x0304
)

type MyServerName struct {
	Index                     int
	Length                    int
	ServerName                string
	ExtensionsListLengthIndex int
}

// IndexTLSServerName finds the SNI in the first TLS record of payload.
//
// The handshake is indexed against the record's declared length, not against
// everything after its header. A write may carry more than the ClientHello - a
// TLS 1.3 client coalesces its next records into the same write, and the
// post-HelloRetryRequest flight may carry a dummy ChangeCipherSpec in front of
// the second ClientHello - and requiring the handshake to be the whole tail made
// the SNI unfindable exactly in those cases (upstream b954b3563).
func IndexTLSServerName(payload []byte) *MyServerName {
	if len(payload) < recordLayerHeaderLen || payload[0] != contentType {
		return nil
	}
	segmentLen := binary.BigEndian.Uint16(payload[3:5])
	if len(payload) < recordLayerHeaderLen+int(segmentLen) {
		return nil
	}
	serverName := indexTLSServerNameFromHandshake(payload[recordLayerHeaderLen : recordLayerHeaderLen+int(segmentLen)])
	if serverName == nil {
		return nil
	}
	serverName.Index += recordLayerHeaderLen
	serverName.ExtensionsListLengthIndex += recordLayerHeaderLen
	return serverName
}

func indexTLSServerNameFromHandshake(handshake []byte) *MyServerName {
	if len(handshake) < handshakeHeaderLen+randomDataLen+sessionIDHeaderLen {
		return nil
	}
	if handshake[0] != handshakeType {
		return nil
	}
	handshakeLen := uint32(handshake[1])<<16 | uint32(handshake[2])<<8 | uint32(handshake[3])
	if len(handshake[4:]) != int(handshakeLen) {
		return nil
	}
	tlsVersion := uint16(handshake[4])<<8 | uint16(handshake[5])
	if tlsVersion&tlsVersionBitmask != 0x0300 && tlsVersion != tls13 {
		return nil
	}
	sessionIDLen := handshake[38]
	currentIndex := handshakeHeaderLen + randomDataLen + sessionIDHeaderLen + int(sessionIDLen)
	if len(handshake) < currentIndex {
		return nil
	}
	cipherSuites := handshake[currentIndex:]
	if len(cipherSuites) < cipherSuiteHeaderLen {
		return nil
	}
	csLen := uint16(cipherSuites[0])<<8 | uint16(cipherSuites[1])
	if len(cipherSuites) < cipherSuiteHeaderLen+int(csLen)+compressMethodHeaderLen {
		return nil
	}
	compressMethodLen := uint16(cipherSuites[cipherSuiteHeaderLen+int(csLen)])
	currentIndex += cipherSuiteHeaderLen + int(csLen) + compressMethodHeaderLen + int(compressMethodLen)
	if len(handshake) < currentIndex {
		return nil
	}
	serverName := indexTLSServerNameFromExtensions(handshake[currentIndex:])
	if serverName == nil {
		return nil
	}
	serverName.Index += currentIndex
	serverName.ExtensionsListLengthIndex = currentIndex
	return serverName
}

func indexTLSServerNameFromExtensions(exs []byte) *MyServerName {
	if len(exs) == 0 {
		return nil
	}
	if len(exs) < extensionsHeaderLen {
		return nil
	}
	exsLen := uint16(exs[0])<<8 | uint16(exs[1])
	exs = exs[extensionsHeaderLen:]
	if len(exs) < int(exsLen) {
		return nil
	}
	for currentIndex := extensionsHeaderLen; len(exs) > 0; {
		if len(exs) < extensionHeaderLen {
			return nil
		}
		exType := uint16(exs[0])<<8 | uint16(exs[1])
		exLen := uint16(exs[2])<<8 | uint16(exs[3])
		if len(exs) < extensionHeaderLen+int(exLen) {
			return nil
		}
		sex := exs[extensionHeaderLen : extensionHeaderLen+int(exLen)]

		switch exType {
		case sniExtensionType:
			if len(sex) < sniExtensionHeaderLen {
				return nil
			}
			sniType := sex[2]
			if sniType != sniNameDNSHostnameType {
				return nil
			}
			sniLen := uint16(sex[3])<<8 | uint16(sex[4])
			sex = sex[sniExtensionHeaderLen:]

			return &MyServerName{
				Index:      currentIndex + extensionHeaderLen + sniExtensionHeaderLen,
				Length:     int(sniLen),
				ServerName: string(sex),
			}
		}
		exs = exs[4+exLen:]
		currentIndex += 4 + int(exLen)
	}
	return nil
}

// isDummyChangeCipherSpec reports whether payload starts with a ChangeCipherSpec
// record of the shape a TLS 1.3 client sends for middlebox compatibility: the
// legacy TLS 1.0-1.2 record version and the single byte 0x01.
//
// A HelloRetryRequest makes the client send that record immediately before the
// second ClientHello (crypto/tls sendDummyChangeCipherSpec). The 6 bytes are not
// part of the handshake the fragmenter rewrites, but they do sit in front of it,
// so they have to be recognised and carried through unchanged instead of being
// parsed as the ClientHello header.
func isDummyChangeCipherSpec(payload []byte) bool {
	if len(payload) < dummyCCSRecordLen || payload[0] != changeCipherSpecType {
		return false
	}
	tlsVersion := binary.BigEndian.Uint16(payload[1:3])
	if tlsVersion&tlsVersionBitmask != 0x0300 && tlsVersion != tls13 {
		return false
	}
	return payload[3] == 0x00 && payload[4] == 0x01 && payload[5] == 0x01
}
