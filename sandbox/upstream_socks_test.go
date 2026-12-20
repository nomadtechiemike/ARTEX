package sandbox

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestSOCKSUpstreamCarriesPinnedAddress(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		greeting := make([]byte, 3)
		if _, err := io.ReadFull(conn, greeting); err != nil || string(greeting) != "\x05\x01\x00" {
			done <- fmt.Errorf("greeting %x: %v", greeting, err)
			return
		}
		if _, err := conn.Write([]byte{5, 0}); err != nil {
			done <- err
			return
		}
		request := make([]byte, 10)
		if _, err := io.ReadFull(conn, request); err != nil || string(request) != "\x05\x01\x00\x01\x7f\x00\x00\x01\x01\xbb" {
			done <- fmt.Errorf("pinned request %x: %v", request, err)
			return
		}
		if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
			done <- err
			return
		}
		data, err := io.ReadAll(conn)
		if err != nil || string(data) != "ping" {
			done <- fmt.Errorf("tunnel data %q: %v", data, err)
			return
		}
		_, err = conn.Write([]byte("pong"))
		done <- err
	}()

	dial, err := SOCKSUpstreamDialer(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	pol, err := NewEgressPolicy("upstream", []string{"allowed.example"}, []string{"127.0.0.1/32"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pol.Resolver = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	pol.Dialer = dial
	conn, addr, err := pol.DialPinned(context.Background(), "allowed.example", 443, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if addr.String() != "127.0.0.1" {
		t.Fatalf("pinned address = %s", addr)
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	halfClose, ok := conn.(interface{ CloseWrite() error })
	if !ok {
		t.Fatal("SOCKS tunnel does not support half-closing")
	}
	if err := halfClose.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(conn, reply); err != nil || string(reply) != "pong" {
		t.Fatalf("tunnel reply %q: %v", reply, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSOCKSUpstreamFailureDoesNotDialTarget(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		hits.Add(1)
	}))
	defer target.Close()
	_, port, err := net.SplitHostPort(strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	upstream := ln.Addr().String()
	ln.Close()
	dial, err := SOCKSUpstreamDialer(upstream)
	if err != nil {
		t.Fatal(err)
	}
	pol, err := NewEgressPolicy("upstream", []string{"allowed.example"}, []string{"127.0.0.1/32"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pol.Resolver = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	pol.Dialer = dial
	req := httptest.NewRequest(http.MethodGet, "http://allowed.example:"+port+"/", nil)
	rec := httptest.NewRecorder()
	NewEgressProxy(pol).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway || hits.Load() != 0 {
		t.Fatalf("status = %d, target hits = %d; want 502 and no target connection", rec.Code, hits.Load())
	}
}

func TestSOCKSUpstreamRejectsInvalidEndpoint(t *testing.T) {
	for _, endpoint := range []string{"", "example.com:1080", "127.0.0.1:0", "0.0.0.0:1080", "224.0.0.1:1080", "socks5://127.0.0.1:1080", "[fe80::1%eth0]:1080"} {
		if _, err := SOCKSUpstreamDialer(endpoint); err == nil {
			t.Errorf("accepted upstream %q", endpoint)
		}
	}
	if _, err := SOCKSUpstreamDialer("[::1]:1080"); err != nil {
		t.Fatalf("IPv6 endpoint refused: %v", err)
	}
	if _, err := SOCKSUpstreamDialer("127.0.0.1:1080"); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerGatewayRequiresMatchingSOCKSAndDNS(t *testing.T) {
	for _, tc := range []struct {
		name, socks, dns string
		valid            bool
	}{
		{"disabled", "", "", true},
		{"same gateway", "127.0.0.1:1080", "127.0.0.1:53", true},
		{"IPv6 gateway", "[::1]:1080", "[::1]:53", true},
		{"missing DNS", "127.0.0.1:1080", "", false},
		{"missing SOCKS", "", "127.0.0.1:53", false},
		{"different gateways", "127.0.0.1:1080", "127.0.0.2:53", false},
		{"DNS hostname", "127.0.0.1:1080", "dns.example:53", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateWorkerGateway(tc.socks, tc.dns)
			if (err == nil) != tc.valid {
				t.Fatalf("ValidateWorkerGateway() = %v; valid = %t", err, tc.valid)
			}
		})
	}
}

func TestGatewayDNSResolverUsesOnlyGateway(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var queries atomic.Int32
	srv := &dns.Server{Listener: ln, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		queries.Add(1)
		reply := new(dns.Msg)
		reply.SetReply(req)
		if len(req.Question) == 1 && req.Question[0].Name == "gateway-check.test." && req.Question[0].Qtype == dns.TypeA {
			reply.Answer = []dns.RR{&dns.A{
				Hdr: dns.RR_Header{Name: req.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
				A:   net.IPv4(127, 0, 0, 1),
			}}
		}
		_ = w.WriteMsg(reply)
	})}
	done := make(chan error, 1)
	go func() { done <- srv.ActivateAndServe() }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	resolver, err := GatewayDNSResolver(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	addrs, err := resolver(context.Background(), "gateway-check.test.")
	if err != nil || len(addrs) != 1 || addrs[0].String() != "127.0.0.1" || queries.Load() == 0 {
		t.Fatalf("gateway lookup = %v, %v; queries = %d", addrs, err, queries.Load())
	}
	if err := srv.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := resolver(context.Background(), "gateway-check.test."); err == nil {
		t.Fatal("lookup succeeded with the gateway DNS unavailable")
	}
}
