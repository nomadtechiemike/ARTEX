package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"

	"golang.org/x/net/proxy"
)

// SOCKSUpstreamDialer carries policy-approved, pinned TCP destinations through
// an unauthenticated SOCKS5 service at a literal IP address.
func SOCKSUpstreamDialer(endpoint string) (func(context.Context, string, string) (net.Conn, error), error) {
	addr, err := gatewayEndpoint(endpoint)
	if err != nil {
		return nil, fmt.Errorf("SOCKS upstream: %w", err)
	}
	return func(ctx context.Context, network, target string) (net.Conn, error) {
		forward := &socksForwardDialer{Dialer: net.Dialer{Timeout: 15 * time.Second}}
		d, err := proxy.SOCKS5("tcp", addr.String(), nil, forward)
		if err != nil {
			return nil, fmt.Errorf("create SOCKS upstream dialer: %w", err)
		}
		contextDialer, ok := d.(proxy.ContextDialer)
		if !ok {
			return nil, errors.New("SOCKS upstream does not support cancellation")
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		conn, err := contextDialer.DialContext(ctx, network, target)
		if err != nil {
			return nil, err
		}
		return &socksTunnelConn{Conn: conn, upstream: forward.conn}, nil
	}, nil
}

func gatewayEndpoint(endpoint string) (netip.AddrPort, error) {
	addr, err := netip.ParseAddrPort(endpoint)
	if err != nil || addr.Port() == 0 || addr.Addr().IsUnspecified() || addr.Addr().IsMulticast() || addr.Addr().Zone() != "" {
		return netip.AddrPort{}, errors.New("endpoint must be a unicast IP:port")
	}
	return netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port()), nil
}

// ValidateWorkerGateway requires the SOCKS and DNS services on the same gateway.
func ValidateWorkerGateway(socks, dns string) error {
	if socks == "" && dns == "" {
		return nil
	}
	socksAddr, err := gatewayEndpoint(socks)
	if err != nil {
		return fmt.Errorf("%s: %w", EnvWorkerEgressSOCKS, err)
	}
	dnsAddr, err := gatewayEndpoint(dns)
	if err != nil {
		return fmt.Errorf("%s: %w", EnvWorkerEgressDNS, err)
	}
	if socksAddr.Addr() != dnsAddr.Addr() {
		return fmt.Errorf("%s and %s must have the same IP address", EnvWorkerEgressSOCKS, EnvWorkerEgressDNS)
	}
	return nil
}

// GatewayDNSResolver sends target lookups only to the configured DNS service.
func GatewayDNSResolver(endpoint string) (func(context.Context, string) ([]netip.Addr, error), error) {
	addr, err := gatewayEndpoint(endpoint)
	if err != nil {
		return nil, fmt.Errorf("gateway DNS: %w", err)
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp", addr.String())
		},
	}
	return func(ctx context.Context, host string) ([]netip.Addr, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return resolver.LookupNetIP(ctx, "ip", host)
	}, nil
}

type socksForwardDialer struct {
	net.Dialer
	conn net.Conn
}

func (d *socksForwardDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, address)
	if err == nil {
		d.conn = conn
	}
	return conn, err
}

type socksTunnelConn struct {
	net.Conn
	upstream net.Conn
}

func (c *socksTunnelConn) CloseWrite() error {
	if conn, ok := c.upstream.(interface{ CloseWrite() error }); ok {
		return conn.CloseWrite()
	}
	return errors.New("SOCKS upstream connection cannot close its write side")
}
