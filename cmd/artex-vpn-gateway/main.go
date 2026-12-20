//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Autumn-27/artex/sandbox"
	"github.com/miekg/dns"
	"golang.org/x/sys/unix"
)

const (
	privateKeyPath = "/run/secrets/wireguard_private_key"
	socksPort      = 1080
	dnsPort        = 5353
	handoffEnv     = "ARTEX_VPN_HANDOFF_FD"
)

type config struct {
	gateway netip.Addr
	clients netip.Prefix
	// router, when valid, is a client network whose traffic is forwarded and
	// NATed into the tunnel (a routed default gateway), in addition to the
	// SOCKS and DNS services the clients network uses.
	router    netip.Prefix
	tunnel    netip.Prefix
	endpoint  netip.AddrPort
	dns       netip.AddrPort
	publicKey string
}

func readConfig() (config, error) {
	var c config
	var err error
	if c.gateway, err = netip.ParseAddr(os.Getenv("ARTEX_VPN_GATEWAY_IP")); err != nil || !c.gateway.Is4() || !c.gateway.IsPrivate() {
		return c, errors.New("ARTEX_VPN_GATEWAY_IP must be a private IPv4 address")
	}
	if c.clients, err = netip.ParsePrefix(os.Getenv("ARTEX_VPN_CLIENT_CIDR")); err != nil || !c.clients.Addr().Is4() || !c.clients.Contains(c.gateway) {
		return c, errors.New("ARTEX_VPN_CLIENT_CIDR must be an IPv4 subnet containing the gateway")
	}
	c.clients = c.clients.Masked()
	if !privateIPv4(c.clients) {
		return c, errors.New("ARTEX_VPN_CLIENT_CIDR must be a private IPv4 subnet")
	}
	if raw := strings.TrimSpace(os.Getenv("ARTEX_VPN_ROUTER_CIDR")); raw != "" {
		if c.router, err = netip.ParsePrefix(raw); err != nil || !c.router.Addr().Is4() || !privateIPv4(c.router.Masked()) {
			return c, errors.New("ARTEX_VPN_ROUTER_CIDR must be a private IPv4 subnet")
		}
		c.router = c.router.Masked()
		if c.router.Overlaps(c.clients) {
			return c, errors.New("ARTEX_VPN_ROUTER_CIDR must not overlap ARTEX_VPN_CLIENT_CIDR")
		}
	}
	if c.tunnel, err = netip.ParsePrefix(os.Getenv("ARTEX_VPN_TUNNEL_ADDRESS")); err != nil || !c.tunnel.Addr().Is4() || c.tunnel.Addr().IsUnspecified() {
		return c, errors.New("ARTEX_VPN_TUNNEL_ADDRESS must be an IPv4 address with prefix")
	}
	if c.endpoint, err = netip.ParseAddrPort(os.Getenv("ARTEX_VPN_ENDPOINT")); err != nil || !c.endpoint.Addr().Is4() || !c.endpoint.Addr().IsGlobalUnicast() || c.endpoint.Addr().IsPrivate() || c.endpoint.Port() == 0 {
		return c, errors.New("ARTEX_VPN_ENDPOINT must be a public IPv4 address and UDP port")
	}
	if c.dns, err = netip.ParseAddrPort(os.Getenv("ARTEX_VPN_DNS")); err != nil || !c.dns.Addr().Is4() || c.dns.Addr().IsUnspecified() || c.dns.Addr().IsLoopback() || c.dns.Addr().IsMulticast() || c.dns.Port() == 0 || c.clients.Contains(c.dns.Addr()) {
		return c, errors.New("ARTEX_VPN_DNS must be an IPv4 address and port outside the client subnet")
	}
	c.publicKey = strings.TrimSpace(os.Getenv("ARTEX_VPN_PEER_PUBLIC_KEY"))
	if c.publicKey == "" {
		return c, errors.New("ARTEX_VPN_PEER_PUBLIC_KEY is required")
	}
	return c, nil
}

// privateIPv4 reports whether p lies wholly inside 10/8, 172.16/12 or 192.168/16.
func privateIPv4(p netip.Prefix) bool {
	for _, block := range []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16")} {
		if block.Contains(p.Addr()) && p.Bits() >= block.Bits() {
			return true
		}
	}
	return false
}

type commandRunner interface {
	run(context.Context, string, ...string) error
	output(context.Context, string, ...string) ([]byte, error)
}

type systemCommands struct{}

func (systemCommands) run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s failed: %w", name, args[0], err)
	}
	return nil
}

func (systemCommands) output(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s failed: %w", name, args[0], err)
	}
	return out, nil
}

type route struct {
	Dev     string `json:"dev"`
	Gateway string `json:"gateway"`
}

func setup(ctx context.Context, c config, commands commandRunner) error {
	for _, family := range []string{"iptables", "ip6tables"} {
		for _, chain := range []string{"OUTPUT", "INPUT", "FORWARD"} {
			if err := commands.run(ctx, family, "-w", "-P", chain, "DROP"); err != nil {
				return err
			}
			if err := commands.run(ctx, family, "-w", "-F", chain); err != nil {
				return err
			}
		}
	}
	raw, err := commands.output(ctx, "ip", "-j", "-4", "route", "get", c.endpoint.Addr().String())
	if err != nil {
		return err
	}
	var routes []route
	if err := json.Unmarshal(raw, &routes); err != nil || len(routes) != 1 {
		return errors.New("could not identify the VPN endpoint uplink route")
	}
	uplink := routes[0]
	gateway, err := netip.ParseAddr(uplink.Gateway)
	if err != nil || !gateway.Is4() || uplink.Dev == "" || uplink.Dev == "wg0" {
		return errors.New("VPN endpoint route must have an IPv4 gateway and uplink interface")
	}
	clientCIDR, gatewayIP := c.clients.String(), c.gateway.String()
	endpointIP, endpointPort := c.endpoint.Addr().String(), strconv.Itoa(int(c.endpoint.Port()))
	rules := [][]string{
		{"INPUT", "-i", "lo", "-s", "127.0.0.1/32", "-d", "127.0.0.1/32", "-j", "ACCEPT"},
		{"OUTPUT", "-o", "lo", "-s", "127.0.0.1/32", "-d", "127.0.0.1/32", "-j", "ACCEPT"},
		{"INPUT", "-i", "wg0", "-m", "conntrack", "--ctstate", "ESTABLISHED,RELATED", "-j", "ACCEPT"},
		{"OUTPUT", "-o", "wg0", "-j", "ACCEPT"},
		{"INPUT", "-i", uplink.Dev, "-p", "udp", "-s", endpointIP, "--sport", endpointPort, "-m", "conntrack", "--ctstate", "ESTABLISHED", "-j", "ACCEPT"},
		{"OUTPUT", "-o", uplink.Dev, "-p", "udp", "-d", endpointIP, "--dport", endpointPort, "-j", "ACCEPT"},
	}
	for _, port := range []int{socksPort, dnsPort} {
		p := strconv.Itoa(port)
		rules = append(rules,
			[]string{"INPUT", "-p", "tcp", "-s", clientCIDR, "-d", gatewayIP, "--dport", p, "-j", "ACCEPT"},
			[]string{"OUTPUT", "-p", "tcp", "-s", gatewayIP, "-d", clientCIDR, "--sport", p, "-m", "conntrack", "--ctstate", "ESTABLISHED", "-j", "ACCEPT"},
		)
	}
	for _, rule := range rules {
		args := append([]string{"-w", "-A"}, rule...)
		if err := commands.run(ctx, "iptables", args...); err != nil {
			return err
		}
	}
	if c.router.IsValid() {
		router := c.router.String()
		// Forwarding is only ever allowed from the router network into the
		// tunnel, never to another interface, so a routed client cannot reach
		// the SOCKS clients, the uplink or any other internal network.
		routerRules := [][]string{
			{"-A", "FORWARD", "-s", router, "-o", "wg0", "-j", "ACCEPT"},
			{"-A", "FORWARD", "-i", "wg0", "-d", router, "-m", "conntrack", "--ctstate", "ESTABLISHED,RELATED", "-j", "ACCEPT"},
			{"-t", "nat", "-A", "POSTROUTING", "-s", router, "-o", "wg0", "-j", "MASQUERADE"},
			{"-t", "mangle", "-A", "FORWARD", "-s", router, "-o", "wg0", "-p", "tcp", "--tcp-flags", "SYN,RST", "SYN", "-j", "TCPMSS", "--clamp-mss-to-pmtu"},
		}
		for _, rule := range routerRules {
			if err := commands.run(ctx, "iptables", append([]string{"-w"}, rule...)...); err != nil {
				return err
			}
		}
	}
	steps := [][]string{
		{"ip", "link", "add", "wg0", "type", "wireguard"},
		{"wg", "set", "wg0", "private-key", privateKeyPath, "peer", c.publicKey, "endpoint", c.endpoint.String(), "allowed-ips", "0.0.0.0/0", "persistent-keepalive", "25"},
		{"ip", "address", "add", c.tunnel.String(), "dev", "wg0"},
		{"ip", "link", "set", "wg0", "up"},
		{"ip", "route", "replace", endpointIP + "/32", "via", gateway.String(), "dev", uplink.Dev},
		{"ip", "route", "replace", "default", "dev", "wg0"},
	}
	for _, step := range steps {
		if err := commands.run(ctx, step[0], step[1:]...); err != nil {
			return err
		}
	}
	return nil
}

func forwardDNS(upstream netip.AddrPort) dns.Handler {
	client := &dns.Client{Net: "tcp4", Timeout: 10 * time.Second}
	return dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		if len(req.Question) != 1 {
			reply := new(dns.Msg)
			reply.SetRcode(req, dns.RcodeFormatError)
			_ = w.WriteMsg(reply)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		reply, _, err := client.ExchangeContext(ctx, req, upstream.String())
		if err != nil {
			log.Printf("[vpn-gateway] DNS upstream unavailable: %v", err)
			reply = new(dns.Msg)
			reply.SetRcode(req, dns.RcodeServerFailure)
		}
		if err := w.WriteMsg(reply); err != nil {
			log.Printf("[vpn-gateway] DNS reply failed: %v", err)
		}
	})
}

func serve(ctx context.Context, c config) error {
	policy, err := sandbox.NewEgressPolicy("vpn-gateway", nil, []string{"0.0.0.0/0"}, nil)
	if err != nil {
		return err
	}
	proxy := sandbox.NewEgressProxy(policy)
	socks, err := net.Listen("tcp4", net.JoinHostPort(c.gateway.String(), strconv.Itoa(socksPort)))
	if err != nil {
		return fmt.Errorf("listen SOCKS: %w", err)
	}
	defer socks.Close()
	dnsListener, err := net.Listen("tcp4", net.JoinHostPort(c.gateway.String(), strconv.Itoa(dnsPort)))
	if err != nil {
		return fmt.Errorf("listen DNS: %w", err)
	}
	defer dnsListener.Close()
	dnsServer := &dns.Server{Listener: dnsListener, Handler: forwardDNS(c.dns)}
	errs := make(chan error, 2)
	go func() { errs <- proxy.ServeSOCKS5(ctx, socks) }()
	go func() { errs <- dnsServer.ActivateAndServe() }()
	log.Printf("[vpn-gateway] SOCKS and DNS listeners started; VPN connectivity must be independently verified")
	select {
	case <-ctx.Done():
		_ = socks.Close()
		_ = dnsServer.Shutdown()
		return nil
	case err := <-errs:
		_ = dnsServer.Shutdown()
		if err == nil {
			return errors.New("gateway listener stopped unexpectedly")
		}
		return err
	}
}

// The inherited pipe prevents an accidental direct invocation of serve. It is
// not a security boundary against an operator who can override the container.
func prepareHandoff() (*os.File, error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	if _, err := write.Write([]byte{1}); err != nil {
		_ = read.Close()
		_ = write.Close()
		return nil, err
	}
	if err := write.Close(); err != nil {
		_ = read.Close()
		return nil, err
	}
	if _, err := unix.FcntlInt(read.Fd(), unix.F_SETFD, 0); err != nil {
		_ = read.Close()
		return nil, err
	}
	return read, nil
}

func consumeHandoff(value string) error {
	fd, err := strconv.Atoi(value)
	if err != nil || fd < 3 {
		return errors.New("missing gateway initialization handoff")
	}
	file := os.NewFile(uintptr(fd), "gateway-handoff")
	if file == nil {
		return errors.New("invalid gateway initialization handoff")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 2))
	if err != nil || len(data) != 1 || data[0] != 1 {
		return errors.New("invalid gateway initialization handoff")
	}
	return nil
}

func main() {
	c, err := readConfig()
	if err != nil {
		log.Fatal("[vpn-gateway] ", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		handoff := os.Getenv(handoffEnv)
		_ = os.Unsetenv(handoffEnv)
		if os.Geteuid() != 10001 || os.Getegid() != 10001 {
			log.Fatal("[vpn-gateway] serve requires the unprivileged gateway identity")
		}
		if err := consumeHandoff(handoff); err != nil {
			log.Fatal("[vpn-gateway] ", err)
		}
		if err := serve(ctx, c); err != nil {
			log.Fatal("[vpn-gateway] ", err)
		}
		return
	}
	if err := setup(ctx, c, systemCommands{}); err != nil {
		log.Fatal("[vpn-gateway] setup failed: ", err)
	}
	handoff, err := prepareHandoff()
	if err != nil {
		log.Fatal("[vpn-gateway] initialization handoff failed: ", err)
	}
	defer handoff.Close()
	args := []string{"setpriv", "--reuid=10001", "--regid=10001", "--clear-groups", "--bounding-set=-all", "--inh-caps=-all", "--ambient-caps=-all", "--no-new-privs", "/usr/local/bin/artex-vpn-gateway", "serve"}
	_ = os.Unsetenv(handoffEnv)
	env := append(os.Environ(), handoffEnv+"="+strconv.FormatUint(uint64(handoff.Fd()), 10))
	if err := syscall.Exec("/usr/bin/setpriv", args, env); err != nil {
		log.Fatal("[vpn-gateway] dropping privileges failed: ", err)
	}
}
