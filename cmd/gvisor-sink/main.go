// Command gvisor-sink receives gVisor's trace feed for one sandbox and writes
// one JSON record per line (internal/gvisor.Record). It runs on the VM, outside
// the sandbox, and must be listening before the sandbox starts.
package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"net"
	"os"

	"github.com/thesyedbasim/detonate/internal/gvisor"
)

func main() {
	socket := flag.String("socket", "", "unix socket gVisor connects to")
	logPath := flag.String("log", "", "JSON Lines output file")
	flag.Parse()

	os.Remove(*socket)
	l, err := net.Listen("unixpacket", *socket) // SOCK_SEQPACKET
	if err != nil {
		log.Fatal(err)
	}
	out, err := os.Create(*logPath)
	if err != nil {
		log.Fatal(err)
	}
	conn, err := l.Accept()
	if err != nil {
		log.Fatal(err)
	}
	buf := make([]byte, 1<<20)
	if _, err := conn.Read(buf); err != nil { // the sandbox's handshake
		log.Fatal(err)
	}
	if _, err := conn.Write(gvisor.HandshakeReply); err != nil {
		log.Fatal(err)
	}
	enc := json.NewEncoder(out)
	for {
		n, err := conn.Read(buf)
		if err == io.EOF || (err == nil && n == 0) {
			return // the sandbox is gone
		}
		if err != nil {
			log.Fatal(err)
		}
		ts := monotonic()
		r, ok, err := gvisor.Decode(buf[:n])
		if err != nil {
			log.Fatal(err)
		}
		if !ok && r.Dropped == 0 {
			continue
		}
		r.TS = ts
		if err := enc.Encode(r); err != nil {
			log.Fatal(err)
		}
	}
}
