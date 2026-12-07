// Package sinkhole is the fake internet of the sandbox: a DNS server that
// answers every name with its own address, and the token scanner used on the
// web requests that then arrive. Everything seen is written as one Record per
// line; internal/observe merges those records with the eBPF events.
package sinkhole

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"sort"
	"strings"
)

// Record is one thing the sinkhole saw.
type Record struct {
	TS    uint64 `json:"ts"`   // CLOCK_MONOTONIC nanoseconds, the clock eBPF's nsecs uses
	Kind  string `json:"kind"` // "dns", "http" or "leak"
	Host  string `json:"host,omitempty"`
	Port  int    `json:"port,omitempty"`  // server port the data arrived on (53, 80, 443)
	Path  string `json:"path,omitempty"`  // http only, for humans
	Token string `json:"token,omitempty"` // leak only: the token's name, never its value
}

// Leaked returns the names of the tokens whose value appears in data, either
// as is or base64, hex or URL encoded. Matching ignores case so that a value
// smuggled through DNS names is still found. Encrypted or otherwise
// transformed values are NOT found.
func Leaked(data []byte, tokens map[string]string) []string {
	hay := strings.ToLower(string(data))
	var names []string
	for name, value := range tokens {
		if value == "" {
			continue
		}
		for _, enc := range encodings(value) {
			if strings.Contains(hay, strings.ToLower(enc)) {
				names = append(names, name)
				break
			}
		}
	}
	sort.Strings(names)
	return names
}

func encodings(v string) []string {
	b := []byte(v)
	return []string{
		v,
		base64.RawStdEncoding.EncodeToString(b),
		base64.RawURLEncoding.EncodeToString(b),
		hex.EncodeToString(b),
		url.QueryEscape(v),
	}
}

// AnswerDNS parses a query and builds the reply: an A question gets ip, any
// other type gets an empty success. It returns the queried name and type.
func AnswerDNS(q []byte, ip net.IP) (reply []byte, name string, qtype uint16, err error) {
	bad := errors.New("malformed DNS query")
	if len(q) < 12 || binary.BigEndian.Uint16(q[4:6]) < 1 {
		return nil, "", 0, bad
	}
	var labels []string
	i := 12
	for {
		if i >= len(q) {
			return nil, "", 0, bad
		}
		n := int(q[i])
		i++
		if n == 0 {
			break
		}
		if n > 63 || i+n > len(q) {
			return nil, "", 0, bad
		}
		labels = append(labels, string(q[i:i+n]))
		i += n
	}
	if i+4 > len(q) {
		return nil, "", 0, bad
	}
	qtype = binary.BigEndian.Uint16(q[i : i+2])
	end := i + 4
	ip4 := ip.To4()
	answers := uint16(0)
	if qtype == 1 && ip4 != nil {
		answers = 1
	}
	reply = append(reply, q[0], q[1], 0x81, 0x80) // id; response, recursion available, no error
	reply = binary.BigEndian.AppendUint16(reply, 1)
	reply = binary.BigEndian.AppendUint16(reply, answers)
	reply = append(reply, 0, 0, 0, 0)
	reply = append(reply, q[12:end]...)
	if answers == 1 {
		reply = append(reply, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4) // name pointer, A, IN, TTL 1, 4 bytes
		reply = append(reply, ip4...)
	}
	return reply, strings.Join(labels, "."), qtype, nil
}
