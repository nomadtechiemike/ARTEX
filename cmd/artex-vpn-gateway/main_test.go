//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Autumn-27/artex/sandbox"
	"github.com/miekg/dns"
	"golang.org/x/sys/unix"
)

func testConfig(t *testing.T) config {
	t.Helper()
	t.Setenv("ARTEX_VPN_GATEWAY_IP", "172.30.0.2")
	t.Setenv("ARTEX_VPN_CLIENT_CIDR", "172.30.0.0/24")
	t.Setenv("ARTEX_VPN_TUNNEL_ADDRESS", "10.2.0.2/32")
	t.Setenv("ARTEX_VPN_ENDPOINT", "203.0.113.10:51820")
	t.Setenv("ARTEX_VPN_DNS", "10.2.0.1:53")
	t.Setenv("ARTEX_VPN_PEER_PUBLIC_KEY", "public-key")
	c, err := readConfig()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestConfigRejectsUnsafeNetworkSettings(t *testing.T) {
	testConfig(t)
	for _, tc := range []struct {
		name, key, value string
	}{
		{"public gateway", "ARTEX_VPN_GATEWAY_IP", "8.8.8.8"},
		{"non-private client network", "ARTEX_VPN_CLIENT_CIDR", "172.30.0.0/8"},
		{"overbroad private network", "ARTEX_VPN_CLIENT_CIDR", "172.16.0.0/11"},
		{"local VPN endpoint", "ARTEX_VPN_ENDPOINT", "127.0.0.1:51820"},
		{"DNS in client network", "ARTEX_VPN_DNS", "172.30.0.1:53"},
		{"no public key", "ARTEX_VPN_PEER_PUBLIC_KEY", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := readConfig(); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}

func TestInitializationHandoff(t *testing.T) {
	for _, invalid := range []string{"", "2", "not-a-fd"} {
		if err := consumeHandoff(invalid); err == nil {
			t.Fatalf("accepted invalid handoff %q", invalid)
		}
	}
	read, err := prepareHandoff()
	if err != nil {
		t.Fatal(err)
	}
	flags, err := unix.FcntlInt(read.Fd(), unix.F_GETFD, 0)
	if err != nil || flags&unix.FD_CLOEXEC != 0 {
		t.Fatalf("handoff descriptor flags = %d, error = %v", flags, err)
	}
	fd, err := unix.Dup(int(read.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if err := read.Close(); err != nil {
		t.Fatal(err)
	}
	if err := consumeHandoff(strconv.Itoa(fd)); err != nil {
		t.Fatal(err)
	}

	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := write.Write([]byte{0}); err != nil {
		t.Fatal(err)
	}
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	fd, err = unix.Dup(int(read.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if err := read.Close(); err != nil {
		t.Fatal(err)
	}
	if err := consumeHandoff(strconv.Itoa(fd)); err == nil {
		t.Fatal("accepted invalid handoff data")
	}
}

type fakeCommands struct {
	calls  []string
	failAt int
	route  string
}

func (f *fakeCommands) call(name string, args ...string) error {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if len(f.calls) == f.failAt {
		return errors.New("fixture command failed")
	}
	return nil
}

func (f *fakeCommands) run(_ context.Context, name string, args ...string) error {
	return f.call(name, args...)
}

func (f *fakeCommands) output(_ context.Context, name string, args ...string) ([]byte, error) {
	if err := f.call(name, args...); err != nil {
		return nil, err
	}
	return []byte(f.route), nil
}

func TestSetupInstallsFirewallBeforeWireGuard(t *testing.T) {
	c := testConfig(t)
	f := &fakeCommands{route: `[{"dev":"eth0","gateway":"172.18.0.1"}]`}
	if err := setup(context.Background(), c, f); err != nil {
		t.Fatal(err)
	}
	wantFirst := []string{
		"iptables -w -P OUTPUT DROP", "iptables -w -F OUTPUT",
		"iptables -w -P INPUT DROP", "iptables -w -F INPUT",
		"iptables -w -P FORWARD DROP", "iptables -w -F FORWARD",
		"ip6tables -w -P OUTPUT DROP", "ip6tables -w -F OUTPUT",
		"ip6tables -w -P INPUT DROP", "ip6tables -w -F INPUT",
		"ip6tables -w -P FORWARD DROP", "ip6tables -w -F FORWARD",
	}
	if len(f.calls) < len(wantFirst) || !slices.Equal(f.calls[:len(wantFirst)], wantFirst) {
		t.Fatalf("firewall initialization = %v", f.calls)
	}
	for _, want := range []string{
		"iptables -w -A OUTPUT -o wg0 -j ACCEPT",
		"iptables -w -A OUTPUT -o eth0 -p udp -d 203.0.113.10 --dport 51820 -j ACCEPT",
		"iptables -w -A INPUT -p tcp -s 172.30.0.0/24 -d 172.30.0.2 --dport 1080 -j ACCEPT",
		"iptables -w -A OUTPUT -p tcp -s 172.30.0.2 -d 172.30.0.0/24 --sport 1080 -m conntrack --ctstate ESTABLISHED -j ACCEPT",
		"iptables -w -A INPUT -p tcp -s 172.30.0.0/24 -d 172.30.0.2 --dport 5353 -j ACCEPT",
		"iptables -w -A OUTPUT -p tcp -s 172.30.0.2 -d 172.30.0.0/24 --sport 5353 -m conntrack --ctstate ESTABLISHED -j ACCEPT",
		"ip route replace 203.0.113.10/32 via 172.18.0.1 dev eth0",
		"ip route replace default dev wg0",
	} {
		if !slices.Contains(f.calls, want) {
			t.Errorf("missing setup command %q", want)
		}
	}
	for failAt := 1; failAt <= len(f.calls); failAt++ {
		t.Run(fmt.Sprintf("failure-%d", failAt), func(t *testing.T) {
			broken := &fakeCommands{route: f.route, failAt: failAt}
			if err := setup(context.Background(), c, broken); err == nil || len(broken.calls) != failAt {
				t.Fatalf("setup error = %v, commands = %d, want failure at %d", err, len(broken.calls), failAt)
			}
		})
	}
}

func TestRouterConfigAndRules(t *testing.T) {
	c := testConfig(t)
	if c.router.IsValid() {
		t.Fatal("router enabled without ARTEX_VPN_ROUTER_CIDR")
	}
	for _, bad := range []string{"8.8.8.0/24", "172.30.0.0/25", "172.16.0.0/11", "not-a-cidr", "fd00::/64"} {
		t.Setenv("ARTEX_VPN_ROUTER_CIDR", bad)
		if _, err := readConfig(); err == nil {
			t.Fatalf("accepted router network %q", bad)
		}
	}
	t.Setenv("ARTEX_VPN_ROUTER_CIDR", "172.31.0.0/24")
	c, err := readConfig()
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeCommands{route: `[{"dev":"eth0","gateway":"172.18.0.1"}]`}
	if err := setup(context.Background(), c, f); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"iptables -w -A FORWARD -s 172.31.0.0/24 -o wg0 -j ACCEPT",
		"iptables -w -A FORWARD -i wg0 -d 172.31.0.0/24 -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT",
		"iptables -w -t nat -A POSTROUTING -s 172.31.0.0/24 -o wg0 -j MASQUERADE",
		"iptables -w -t mangle -A FORWARD -s 172.31.0.0/24 -o wg0 -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --clamp-mss-to-pmtu",
	} {
		if !slices.Contains(f.calls, want) {
			t.Errorf("missing router command %q", want)
		}
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "ip6tables") && strings.Contains(call, "ACCEPT") {
			t.Errorf("router opened IPv6: %s", call)
		}
	}
}

func TestSetupRejectsInvalidUplink(t *testing.T) {
	c := testConfig(t)
	for _, raw := range []string{`[]`, `[{"dev":"wg0","gateway":"172.18.0.1"}]`, `[{"dev":"eth0"}]`, `invalid`} {
		f := &fakeCommands{route: raw}
		if err := setup(context.Background(), c, f); err == nil {
			t.Fatalf("accepted uplink %q", raw)
		}
		for _, call := range f.calls {
			if strings.Contains(call, " -A ") || strings.HasPrefix(call, "wg ") {
				t.Fatalf("configured gateway after invalid route: %s", call)
			}
		}
	}
}

func TestForwardDNSFailsWhenUpstreamStops(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	upstream := &dns.Server{Listener: ln, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		reply := new(dns.Msg)
		reply.SetReply(req)
		_ = w.WriteMsg(reply)
	})}
	done := make(chan error, 1)
	go func() { done <- upstream.ActivateAndServe() }()
	t.Cleanup(func() { _ = upstream.Shutdown() })
	addr, err := netip.ParseAddrPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	w := &recordDNSResponse{}
	req := new(dns.Msg)
	req.SetQuestion("gateway-check.test.", dns.TypeA)
	forwardDNS(addr).ServeDNS(w, req)
	if w.msg == nil || w.msg.Rcode != dns.RcodeSuccess {
		t.Fatalf("DNS response = %v", w.msg)
	}
	if err := upstream.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	w.msg = nil
	forwardDNS(addr).ServeDNS(w, req)
	if w.msg == nil || w.msg.Rcode != dns.RcodeServerFailure {
		t.Fatalf("DNS response with upstream down = %v", w.msg)
	}
}

func TestWorkerGatewayDNSAndSOCKSChain(t *testing.T) {
	var targetHits, gatewayDials, dnsQueries atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetHits.Add(1)
		_, _ = io.WriteString(w, "target reached")
	}))
	defer target.Close()
	_, port, err := net.SplitHostPort(target.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	startDNS := func(handler dns.Handler) (*dns.Server, net.Listener) {
		t.Helper()
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		server := &dns.Server{Listener: ln, Handler: handler}
		go func() { _ = server.ActivateAndServe() }()
		t.Cleanup(func() { _ = server.Shutdown() })
		return server, ln
	}
	_, upstreamDNS := startDNS(dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		dnsQueries.Add(1)
		reply := new(dns.Msg)
		reply.SetReply(req)
		if len(req.Question) == 1 && req.Question[0].Name == "allowed.test." && req.Question[0].Qtype == dns.TypeA {
			reply.Answer = []dns.RR{&dns.A{
				Hdr: dns.RR_Header{Name: req.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
				A:   net.IPv4(203, 0, 113, 42),
			}}
		}
		_ = w.WriteMsg(reply)
	}))
	dnsAddr, err := netip.ParseAddrPort(upstreamDNS.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	gatewayDNS, gatewayDNSListener := startDNS(forwardDNS(dnsAddr))

	gatewayPolicy, err := sandbox.NewEgressPolicy("gateway-test", nil, []string{"0.0.0.0/0"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	gatewayPolicy.Dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if network != "tcp" || addr != net.JoinHostPort("203.0.113.42", port) {
			return nil, fmt.Errorf("unexpected pinned destination: %s %s", network, addr)
		}
		gatewayDials.Add(1)
		return (&net.Dialer{}).DialContext(ctx, "tcp", target.Listener.Addr().String())
	}
	socks, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socks.Close()
	go func() { _ = sandbox.NewEgressProxy(gatewayPolicy).ServeSOCKS5(context.Background(), socks) }()

	workerPolicy, err := sandbox.NewEgressPolicy("worker-test", []string{"allowed.test"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	workerPolicy.Resolver, err = sandbox.GatewayDNSResolver(gatewayDNSListener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	workerPolicy.Dialer, err = sandbox.SOCKSUpstreamDialer(socks.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	proxy := sandbox.NewEgressProxy(workerPolicy)
	request := func(host string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/", nil)
		proxy.ServeHTTP(rec, req)
		return rec
	}
	if rec := request("allowed.test"); rec.Code != http.StatusOK || rec.Body.String() != "target reached" {
		t.Fatalf("allowed request = %d %q", rec.Code, rec.Body.String())
	}
	if targetHits.Load() != 1 || gatewayDials.Load() != 1 || dnsQueries.Load() == 0 {
		t.Fatalf("target hits = %d, gateway dials = %d, DNS queries = %d", targetHits.Load(), gatewayDials.Load(), dnsQueries.Load())
	}
	beforeDNS := dnsQueries.Load()
	if rec := request("denied.test"); rec.Code != http.StatusForbidden {
		t.Fatalf("out-of-scope request = %d", rec.Code)
	}
	if dnsQueries.Load() != beforeDNS || gatewayDials.Load() != 1 {
		t.Fatal("out-of-scope request reached gateway DNS or SOCKS")
	}
	if err := socks.Close(); err != nil {
		t.Fatal(err)
	}
	if rec := request("allowed.test"); rec.Code != http.StatusBadGateway {
		t.Fatalf("request with SOCKS down = %d", rec.Code)
	}
	if err := gatewayDNS.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if rec := request("allowed.test"); rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "TARGET_RESOLVE_FAILED") {
		t.Fatalf("request with gateway DNS down = %d %q", rec.Code, rec.Body.String())
	}
	if targetHits.Load() != 1 || gatewayDials.Load() != 1 {
		t.Fatalf("gateway failure reached target: hits = %d, dials = %d", targetHits.Load(), gatewayDials.Load())
	}
}

type recordDNSResponse struct{ msg *dns.Msg }

func (*recordDNSResponse) LocalAddr() net.Addr           { return &net.TCPAddr{} }
func (*recordDNSResponse) RemoteAddr() net.Addr          { return &net.TCPAddr{} }
func (w *recordDNSResponse) WriteMsg(msg *dns.Msg) error { w.msg = msg; return nil }
func (*recordDNSResponse) Write(b []byte) (int, error)   { return len(b), nil }
func (*recordDNSResponse) Close() error                  { return nil }
func (*recordDNSResponse) TsigStatus() error             { return nil }
func (*recordDNSResponse) TsigTimersOnly(bool)           {}
func (*recordDNSResponse) Hijack()                       {}
