package app

import (
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/config"
)

func TestAdminListenerIPv6DefaultOff(t *testing.T) {
	t.Setenv("FONU_ADMIN_IPV6", "")
	t.Setenv("FONU_LISTEN", ":0")
	ln, err := listenAdmin(config.Load())
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	address := ln.Addr().(*net.TCPAddr)
	if address.IP.To4() == nil {
		t.Fatalf("management listener is not IPv4: %v", address)
	}
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	// A separate IPv6 bind on exactly the same port must succeed, proving
	// that the management listener has not reserved the IPv6 socket.
	probe, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("IPv6 loopback unavailable")
	}
	probe.Close()
	if conn, err := net.DialTimeout("tcp6", net.JoinHostPort("::1", strconv.Itoa(port)), time.Second); err == nil {
		conn.Close()
		t.Fatal("default management listener accepted an IPv6 connection")
	}
	v6, err := net.ListenTCP("tcp6", &net.TCPAddr{IP: net.IPv6loopback, Port: port})
	if err != nil {
		t.Fatalf("default management listener occupied IPv6 port: %v", err)
	}
	v6.Close()
}

func TestAdminListenerIPv6ExplicitOptIn(t *testing.T) {
	probe, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("IPv6 loopback unavailable")
	}
	probe.Close()
	t.Setenv("FONU_ADMIN_IPV6", "true")
	t.Setenv("FONU_LISTEN", "[::1]:0")
	ln, err := listenAdmin(config.Load())
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conn, err := net.DialTimeout("tcp6", ln.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

func TestAdminListenerRejectsIPv6WithoutOptIn(t *testing.T) {
	ln, err := listenAdmin(config.Config{ListenAddr: "[::1]:0"})
	if err == nil {
		ln.Close()
		t.Fatal("IPv6-only address accepted without explicit opt-in")
	}
}
