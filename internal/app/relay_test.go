package app

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/pion/transport/v5/stdnet"
	"github.com/pion/turn/v5"
)

func TestEmbeddedRelayConfig(t *testing.T) {
	t.Setenv("GOCHAT_RELAY_IP", "")
	t.Setenv("GOCHAT_RELAY_BIND_IP", "")
	t.Setenv("GOCHAT_RELAY_PORT", "")
	t.Setenv("GOCHAT_ICE_SERVERS", "")
	t.Setenv("GOCHAT_TURN_SECRET", "")
	if c, e := parseEmbeddedRelay("https://chat.example.test"); c != nil || e != nil {
		t.Fatal(c, e)
	}
	t.Setenv("GOCHAT_RELAY_IP", "127.0.0.1")
	if _, e := parseEmbeddedRelay("https://chat.example.test"); e == nil {
		t.Fatal("remote origin with loopback relay")
	}
	if c, e := parseEmbeddedRelay("http://localhost:8080"); e != nil || c.port != 3478 {
		t.Fatal(c, e)
	}
	t.Setenv("GOCHAT_RELAY_PORT", "49160")
	if _, e := parseEmbeddedRelay("http://localhost:8080"); e == nil {
		t.Fatal("port overlaps allocation range")
	}
	t.Setenv("GOCHAT_RELAY_PORT", "3478")
	t.Setenv("GOCHAT_TURN_SECRET", "external-configuration")
	if _, e := parseEmbeddedRelay("http://localhost:8080"); e == nil {
		t.Fatal("mixed configuration")
	}
}

func TestEmbeddedRelayClosedSameCall(t *testing.T) {
	secret, e := relaySecret()
	if e != nil {
		t.Fatal(e)
	}
	calls := newCallService(nil, secret)
	now := time.Now()
	peer := func(id string) *callPeer { return &callPeer{id: id, status: "joined", session: "active", seen: now} }
	calls.rooms["room1"] = &callRoom{id: "room1", created: now, peers: map[string]*callPeer{"one": peer("one"), "two": peer("two")}}
	calls.rooms["room2"] = &callRoom{id: "room2", created: now, peers: map[string]*callPeer{"three": peer("three"), "four": peer("four")}}
	username := func(room, user string) string {
		return fmt.Sprintf("%d:%s:%s", now.Add(callLifetime+10*time.Minute).Unix(), room, user)
	}
	// Choose a free local TCP port; both UDP and TCP will carry TURN
	// clients. Advertised media addresses are intentionally not local.
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	relay, e := startEmbeddedRelay(&relayConfig{ip: net.ParseIP("198.51.100.7"), bind: net.IPv4(127, 0, 0, 1), port: port}, calls)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(relay.Close)
	address := fmt.Sprintf("127.0.0.1:%d", port)
	client := func(user, pass string, tcp bool) (*turn.Client, func()) {
		t.Helper()
		var conn net.PacketConn
		var e error
		if tcp {
			var c net.Conn
			c, e = net.DialTimeout("tcp4", address, time.Second)
			if e == nil {
				conn = turn.NewSTUNConn(c)
			}
		} else {
			conn, e = net.ListenPacket("udp4", "127.0.0.1:0")
		}
		if e != nil {
			t.Fatal(e)
		}
		c, e := turn.NewClient(&turn.ClientConfig{Conn: conn, Net: &stdnet.Net{}, TURNServerAddr: address, STUNServerAddr: address, Username: user, Password: pass, Realm: relayRealm, RTO: 50 * time.Millisecond})
		if e != nil {
			_ = conn.Close()
			t.Fatal(e)
		}
		if e = c.Listen(); e != nil {
			_ = conn.Close()
			t.Fatal(e)
		}
		return c, func() { c.Close(); _ = conn.Close() }
	}
	allocate := func(room, user string, tcp bool) (*turn.Client, net.PacketConn) {
		t.Helper()
		u := username(room, user)
		c, closeClient := client(u, turnPassword(secret, u), tcp)
		t.Cleanup(closeClient)
		p, e := c.Allocate()
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = p.Close() })
		return c, p
	}
	bad, closeBad := client(username("room1", "one"), "wrong-password", false)
	if p, e := bad.Allocate(); e == nil {
		_ = p.Close()
		t.Fatal("invalid credentials accepted")
	}
	closeBad()
	c1, p1 := allocate("room1", "one", false)
	c2, p2 := allocate("room1", "two", true)
	c3, p3 := allocate("room2", "three", false)
	if e = c1.CreatePermission(p2.LocalAddr()); e != nil {
		t.Fatal(e)
	}
	if e = c2.CreatePermission(p1.LocalAddr()); e != nil {
		t.Fatal(e)
	}
	if e = c3.CreatePermission(p1.LocalAddr()); e != nil {
		t.Fatal(e)
	}
	receive := func(from, to net.PacketConn, body string) {
		t.Helper()
		_ = to.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, e := from.WriteTo([]byte(body), to.LocalAddr()); e != nil {
			t.Fatal(e)
		}
		b := make([]byte, 128)
		n, a, e := to.ReadFrom(b)
		if e != nil || string(b[:n]) != body || a.String() != from.LocalAddr().String() {
			t.Fatalf("relay packet: %q %v %v", b[:n], a, e)
		}
	}
	receive(p1, p2, "UDP-to-TCP client media")
	receive(p2, p1, "TCP-to-UDP client media")
	// The protocol permission matches the IP, but the dataplane denies
	// cross-call ports even if an attacker knows the allocated address.
	_ = p1.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	_, _ = p3.WriteTo([]byte("forbidden"), p1.LocalAddr())
	if _, _, e = p1.ReadFrom(make([]byte, 128)); e == nil {
		t.Fatal("cross-call packet escaped")
	}
	// Cannot send to an arbitrary local service even by guessing its
	// port and using the otherwise permitted public address.
	sentinel, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer sentinel.Close()
	_ = sentinel.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	_, _ = p1.WriteTo([]byte("forbidden"), &net.UDPAddr{IP: net.ParseIP("198.51.100.7"), Port: sentinel.LocalAddr().(*net.UDPAddr).Port})
	if _, _, e = sentinel.ReadFrom(make([]byte, 128)); e == nil {
		t.Fatal("arbitrary loopback service reached")
	}
	// A previously authenticated allocation loses its dataplane access
	// immediately when the call participant leaves.
	calls.mu.Lock()
	calls.rooms["room1"].peers["one"].status = "left"
	calls.mu.Unlock()
	_ = p2.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	_, _ = p1.WriteTo([]byte("revoked"), p2.LocalAddr())
	if _, _, e = p2.ReadFrom(make([]byte, 128)); e == nil {
		t.Fatal("revoked participant sent data")
	}
	u := username("room1", "one")
	bad, closeBad = client(u, turnPassword(secret, u), false)
	if p, e := bad.Allocate(); e == nil {
		_ = p.Close()
		t.Fatal("revoked credential allocated")
	}
	closeBad()
	// Close the public listeners only after the test allocations and
	// clients have been cleaned up, avoiding asynchronous refresh noise.
}

func TestRelayAllocatorBounds(t *testing.T) {
	g := &closedRelay{public: net.ParseIP("198.51.100.7"), active: map[int]*relayPacket{}, authorize: func(u string) bool { return u == "1:room:peer" }}
	defer g.close()
	cfg := turn.AllocateListenerConfig{Network: "udp4", UserID: "1:room:peer", RequestedPort: 80}
	if c, _, e := g.AllocatePacketConn(cfg); e == nil {
		_ = c.Close()
		t.Fatal("outside relay ports")
	}
	cfg.RequestedPort = 0
	for i := 0; i < relayPerParticipant; i++ {
		c, a, e := g.AllocatePacketConn(cfg)
		if e != nil {
			t.Fatal(e)
		}
		defer c.Close()
		if n := a.(*net.UDPAddr).Port; n < relayFirstPort || n > relayLastPort {
			t.Fatal(a)
		}
	}
	if c, _, e := g.AllocatePacketConn(cfg); e == nil {
		_ = c.Close()
		t.Fatal("participant allocation quota")
	}
}
