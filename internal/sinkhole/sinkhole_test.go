package sinkhole

import (
	"encoding/base64"
	"encoding/hex"
	"net"
	"reflect"
	"strings"
	"testing"
)

func TestLeaked(t *testing.T) {
	tokens := map[string]string{"github_token": "ghp_FAKE0123456789abcdef", "npmrc": "npm_FAKEzzzzzzzzzzzz", "empty": ""}
	v := tokens["github_token"]
	cases := []struct {
		name, data string
		want       []string
	}{
		{"plain in body", "t=" + v, []string{"github_token"}},
		{"base64", "d=" + base64.StdEncoding.EncodeToString([]byte(v)), []string{"github_token"}},
		{"hex in dns name", hex.EncodeToString([]byte(v)) + ".x.sink.example", []string{"github_token"}},
		{"case changed", strings.ToUpper(v), []string{"github_token"}},
		{"both", v + " " + tokens["npmrc"], []string{"github_token", "npmrc"}},
		{"nothing", "hello", nil},
	}
	for _, c := range cases {
		if got := Leaked([]byte(c.data), tokens); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAnswerDNS(t *testing.T) {
	query := func(qtype byte) []byte {
		q := []byte{0xab, 0xcd, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
		q = append(q, 4, 's', 'i', 'n', 'k', 7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 0)
		return append(q, 0, qtype, 0, 1)
	}
	ip := net.ParseIP("10.99.0.53")
	reply, name, qtype, err := AnswerDNS(query(1), ip)
	if err != nil || name != "sink.example" || qtype != 1 {
		t.Fatalf("name=%q type=%d err=%v", name, qtype, err)
	}
	if reply[0] != 0xab || reply[1] != 0xcd || reply[7] != 1 || !net.IP(reply[len(reply)-4:]).Equal(ip) {
		t.Errorf("bad A reply %x", reply)
	}
	reply, _, _, err = AnswerDNS(query(28), ip) // AAAA: success, no answers
	if err != nil || reply[7] != 0 {
		t.Errorf("AAAA reply %x err %v", reply, err)
	}
	for _, bad := range [][]byte{nil, query(1)[:14], {0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 63}} {
		if _, _, _, err := AnswerDNS(bad, ip); err == nil {
			t.Errorf("want error for %x", bad)
		}
	}
}
