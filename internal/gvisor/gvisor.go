// Package gvisor decodes gVisor's runtime-monitoring feed (the "remote" trace
// sink). Under gVisor the package talks to a user-space kernel, so the host's
// eBPF observer cannot see it; the Sentry reports what it does instead.
//
// Wire format: a SOCK_SEQPACKET unix socket. Each message is an 8 byte header
// (header size, message type, count of dropped messages) and a protobuf body.
// Only the few messages and fields Detonate needs are decoded, by hand, so the
// project needs no protobuf dependency. Field numbers are from gVisor's
// pkg/sentry/seccheck/points/*.proto.
package gvisor

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
)

// Message types (gvisor.common.MessageType).
const (
	msgClone   = 2
	msgExec    = 3
	msgOpen    = 7
	msgConnect = 10
)

// HandshakeReply is a gvisor.common.Handshake{version: 1}.
var HandshakeReply = []byte{0x08, 0x01}

// Record is one decoded message, as written by cmd/gvisor-sink.
type Record struct {
	TS      uint64   `json:"ts"`                // host CLOCK_MONOTONIC when received
	Dropped uint32   `json:"dropped,omitempty"` // messages gVisor could not deliver so far
	Kind    string   `json:"kind"`              // "exec", "open", "connect" or "clone"
	PID     int      `json:"pid"`               // thread group id inside the sandbox
	PPID    int      `json:"ppid,omitempty"`
	Child   int      `json:"child,omitempty"` // clone: the new thread group
	Cwd     string   `json:"cwd,omitempty"`
	Path    string   `json:"path,omitempty"` // exec: program; open: path (made absolute)
	Argv    []string `json:"argv,omitempty"`
	Flags   uint32   `json:"flags,omitempty"`
	Addr    string   `json:"addr,omitempty"`
	Port    int      `json:"port,omitempty"`
}

var errMalformed = errors.New("malformed gVisor message")

type field struct {
	num    int
	varint uint64
	bytes  []byte
}

// fields splits a protobuf message into its fields.
func fields(b []byte) ([]field, error) {
	var out []field
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, errMalformed
		}
		b = b[n:]
		f := field{num: int(tag >> 3)}
		switch tag & 7 {
		case 0: // varint
			f.varint, n = binary.Uvarint(b)
			if n <= 0 {
				return nil, errMalformed
			}
			b = b[n:]
		case 2: // length-delimited
			l, n := binary.Uvarint(b)
			if n <= 0 || l > uint64(len(b)-n) {
				return nil, errMalformed
			}
			f.bytes = b[n : n+int(l)]
			b = b[n+int(l):]
		case 1:
			if len(b) < 8 {
				return nil, errMalformed
			}
			b = b[8:]
		case 5:
			if len(b) < 4 {
				return nil, errMalformed
			}
			b = b[4:]
		default:
			return nil, errMalformed
		}
		out = append(out, f)
	}
	return out, nil
}

// context fills in the fields of gvisor.common.ContextData.
func (r *Record) context(b []byte) error {
	fs, err := fields(b)
	for _, f := range fs {
		switch f.num {
		case 4:
			r.PID = int(int32(f.varint))
		case 8:
			r.Cwd = string(f.bytes)
		case 10:
			r.PPID = int(int32(f.varint))
		}
	}
	return err
}

// Decode parses one message. ok is false for message types we do not use.
func Decode(msg []byte) (r Record, ok bool, err error) {
	if len(msg) < 8 {
		return r, false, errMalformed
	}
	size := int(binary.LittleEndian.Uint16(msg[0:2]))
	kind := binary.LittleEndian.Uint16(msg[2:4])
	r.Dropped = binary.LittleEndian.Uint32(msg[4:8])
	if size < 8 || size > len(msg) {
		return r, false, errMalformed
	}
	fs, err := fields(msg[size:])
	if err != nil {
		return r, false, err
	}
	var dirPath, execfn string
	var sockaddr []byte
	for _, f := range fs {
		if f.num == 1 { // every message: context_data
			if err := r.context(f.bytes); err != nil {
				return r, false, err
			}
			continue
		}
		switch kind {
		case msgExec: // ExecveInfo
			switch f.num {
			case 2:
				r.Path = string(f.bytes)
			case 3:
				r.Argv = append(r.Argv, string(f.bytes))
			case 17:
				execfn = string(f.bytes)
			}
		case msgClone: // CloneInfo
			if f.num == 4 {
				r.Child = int(int32(f.varint))
			}
		case msgOpen: // syscall.Open
			switch f.num {
			case 5:
				dirPath = string(f.bytes)
			case 6:
				r.Path = string(f.bytes)
			case 7:
				r.Flags = uint32(f.varint)
			}
		case msgConnect: // syscall.Connect
			if f.num == 6 {
				sockaddr = f.bytes
			}
		}
	}
	switch kind {
	case msgExec:
		r.Kind = "exec"
		if execfn != "" { // the path as invoked; binary_path is after symlinks and #!
			r.Path = execfn
		}
		return r, r.Path != "", nil
	case msgClone:
		r.Kind = "clone"
		return r, r.Child != 0 && r.Child != r.PID, nil // same group: a new thread, not a process
	case msgOpen:
		r.Kind = "open"
		if r.Path == "" {
			return r, false, nil
		}
		if r.Path[0] != '/' { // relative to a directory fd, else to the working directory
			base := dirPath
			if base == "" {
				base = r.Cwd
			}
			r.Path = join(base, r.Path)
		}
		return r, true, nil
	case msgConnect:
		r.Kind = "connect"
		r.Addr, r.Port = parseSockaddr(sockaddr)
		return r, r.Port != 0, nil
	}
	return r, false, nil
}

func join(base, p string) string {
	if base == "" {
		return p
	}
	return strings.TrimSuffix(base, "/") + "/" + p
}

// parseSockaddr reads a Linux struct sockaddr_in or sockaddr_in6.
func parseSockaddr(b []byte) (addr string, port int) {
	if len(b) < 8 {
		return "", 0
	}
	family := binary.LittleEndian.Uint16(b[0:2])
	port = int(binary.BigEndian.Uint16(b[2:4]))
	switch {
	case family == 2:
		return netip.AddrFrom4([4]byte(b[4:8])).String(), port
	case family == 10 && len(b) >= 24:
		return netip.AddrFrom16([16]byte(b[8:24])).Unmap().String(), port
	}
	return "", 0
}
