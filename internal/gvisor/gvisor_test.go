package gvisor

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// Tiny protobuf encoders for building test messages.
func vint(num int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(num<<3)), v)
}
func blob(num int, b []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(num<<3|2))
	return append(binary.AppendUvarint(out, uint64(len(b))), b...)
}
func str(num int, s string) []byte { return blob(num, []byte(s)) }
func cat(parts ...[]byte) (out []byte) {
	for _, p := range parts {
		out = append(out, p...)
	}
	return
}
func msg(kind uint16, dropped uint32, body []byte) []byte {
	h := make([]byte, 8)
	binary.LittleEndian.PutUint16(h, 8)
	binary.LittleEndian.PutUint16(h[2:], kind)
	binary.LittleEndian.PutUint32(h[4:], dropped)
	return append(h, body...)
}

func TestDecode(t *testing.T) {
	ctx := blob(1, cat(vint(4, 7), str(8, "/home/node/app"), vint(10, 3)))
	base := Record{PID: 7, PPID: 3, Cwd: "/home/node/app"}
	with := func(f func(*Record)) Record { r := base; f(&r); return r }
	cases := []struct {
		name string
		in   []byte
		want Record
	}{
		{"exec uses execfn", msg(msgExec, 0, cat(ctx, str(2, "/usr/bin/env"), str(3, "node"), str(3, "x.js"), str(17, "/usr/local/bin/npm"))),
			with(func(r *Record) { r.Kind, r.Path, r.Argv = "exec", "/usr/local/bin/npm", []string{"node", "x.js"} })},
		{"relative open uses cwd", msg(msgOpen, 2, cat(ctx, str(6, "a.txt"), vint(7, 65))),
			with(func(r *Record) { r.Kind, r.Path, r.Flags, r.Dropped = "open", "/home/node/app/a.txt", 65, 2 })},
		{"relative open uses dir fd", msg(msgOpen, 0, cat(ctx, str(5, "/etc/"), str(6, "hosts"))),
			with(func(r *Record) { r.Kind, r.Path = "open", "/etc/hosts" })},
		{"connect", msg(msgConnect, 0, cat(ctx, blob(6, []byte{2, 0, 0, 80, 203, 0, 113, 9, 0, 0, 0, 0, 0, 0, 0, 0}))),
			with(func(r *Record) { r.Kind, r.Addr, r.Port = "connect", "203.0.113.9", 80 })},
		{"clone", msg(msgClone, 0, cat(ctx, vint(4, 9))),
			with(func(r *Record) { r.Kind, r.Child = "clone", 9 })},
	}
	for _, c := range cases {
		got, ok, err := Decode(c.in)
		if err != nil || !ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: ok=%v err=%v\n got %+v\nwant %+v", c.name, ok, err, got, c.want)
		}
	}
	if _, ok, _ := Decode(msg(msgClone, 0, cat(ctx, vint(4, 7)))); ok {
		t.Error("a new thread in the same group is not a process")
	}
	for _, bad := range [][]byte{nil, {1, 0, 0, 0, 0, 0, 0, 0}, msg(msgExec, 0, []byte{0x0a, 0x7f})} {
		if _, _, err := Decode(bad); err == nil {
			t.Errorf("want error for %x", bad)
		}
	}
}
