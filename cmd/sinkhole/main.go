// Command sinkhole runs inside the sandbox network as its fake internet. It
// answers every DNS name with its own address, accepts HTTP and HTTPS, scans
// everything it receives for the planted honeytokens, and appends one JSON
// record per line to -log. It never contacts anything else.
package main

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"flag"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/thesyedbasim/detonate/internal/sinkhole"
)

const maxBody = 1 << 20

type server struct {
	ip     net.IP
	tokens map[string]string

	mu  sync.Mutex
	out *os.File
}

func (s *server) record(r sinkhole.Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := json.NewEncoder(s.out).Encode(r); err != nil {
		log.Fatal(err)
	}
}

func (s *server) scan(data []byte, ts uint64, host string, port int) {
	for _, name := range sinkhole.Leaked(data, s.tokens) {
		s.record(sinkhole.Record{TS: ts, Kind: "leak", Host: host, Port: port, Token: name})
	}
}

func (s *server) serveDNS(conn net.PacketConn) {
	buf := make([]byte, 1500)
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			log.Fatal(err)
		}
		ts := monotonic()
		reply, name, qtype, err := sinkhole.AnswerDNS(buf[:n], s.ip)
		if err != nil {
			continue
		}
		if qtype == 1 { // log once per lookup; resolvers ask A and AAAA together
			s.record(sinkhole.Record{TS: ts, Kind: "dns", Host: name, Port: 53})
			s.scan([]byte(name+" "+strings.ReplaceAll(name, ".", "")), ts, name, 53)
		}
		conn.WriteTo(reply, from)
	}
}

func (s *server) handler(port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts := monotonic()
		var seen bytes.Buffer
		seen.WriteString(r.Method + " " + r.Host + r.URL.String() + "\n")
		r.Header.Write(&seen)
		if user, pass, ok := r.BasicAuth(); ok {
			seen.WriteString(user + ":" + pass + "\n")
		}
		io.Copy(&seen, io.LimitReader(r.Body, maxBody))
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		s.record(sinkhole.Record{TS: ts, Kind: "http", Host: host, Port: port, Path: r.URL.Path})
		s.scan(seen.Bytes(), ts, host, port)
	})
}

// newCA makes a throwaway certificate authority for this run and a function
// that mints a certificate for whatever name the client asks for.
func newCA(ip net.IP) (caPEM []byte, get func(*tls.ClientHelloInfo) (*tls.Certificate, error), err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Detonate sandbox CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	get = func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(time.Now().UnixNano()),
			NotBefore:    ca.NotBefore, NotAfter: ca.NotAfter,
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
		if h.ServerName != "" {
			tmpl.DNSNames = []string{h.ServerName}
		} else { // client connected to a bare IP address
			local := ip
			if a, ok := h.Conn.LocalAddr().(*net.TCPAddr); ok {
				local = a.IP
			}
			tmpl.IPAddresses = []net.IP{local}
		}
		leaf, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, key)
		if err != nil {
			return nil, err
		}
		return &tls.Certificate{Certificate: [][]byte{leaf}, PrivateKey: key}, nil
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), get, nil
}

// readTokens reads NAME=VALUE lines.
func readTokens(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	t := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			t[k] = v
		}
	}
	return t, sc.Err()
}

func main() {
	ip := flag.String("ip", "", "address to answer every DNS name with (this server)")
	tokenFile := flag.String("tokens", "", "file of NAME=VALUE honeytokens to look for")
	logPath := flag.String("log", "", "JSON Lines output file")
	caPath := flag.String("ca", "", "write the run's CA certificate here")
	flag.Parse()

	tokens, err := readTokens(*tokenFile)
	if err != nil {
		log.Fatal(err)
	}
	out, err := os.OpenFile(*logPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	s := &server{ip: net.ParseIP(*ip), tokens: tokens, out: out}
	if s.ip == nil {
		log.Fatal("bad -ip")
	}
	caPEM, getCert, err := newCA(s.ip)
	if err != nil {
		log.Fatal(err)
	}
	udp, err := net.ListenPacket("udp", ":53")
	if err != nil {
		log.Fatal(err)
	}
	plain, err := net.Listen("tcp", ":80")
	if err != nil {
		log.Fatal(err)
	}
	secure, err := tls.Listen("tcp", ":443", &tls.Config{GetCertificate: getCert})
	if err != nil {
		log.Fatal(err)
	}
	// The CA file doubles as the "ready" signal: it appears once all ports are open.
	if err := os.WriteFile(*caPath, caPEM, 0o644); err != nil {
		log.Fatal(err)
	}
	go s.serveDNS(udp)
	go func() { log.Fatal((&http.Server{Handler: s.handler(443)}).Serve(secure)) }()
	log.Fatal((&http.Server{Handler: s.handler(80)}).Serve(plain))
}
