package app

// The optional embedded TURN service is intentionally a *closed* GoChat relay.
// It forwards UDP only between live allocations belonging to the same call.
// It does not expose a generic TURN proxy, forward to arbitrary destinations,
// or open media-port listeners on public interfaces. Browsers can still use
// their direct ICE candidates when those work.
import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	randv2 "math/rand/v2"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/turn/v5"
	"golang.org/x/time/rate"
)

const (
	relayRealm          = "GoChat"
	relayMaxAllocations = 64
	relayPerParticipant = 8
	relayFirstPort      = 49160
	relayLastPort       = 49259
	relayMaxTCP         = 128
)

type relayConfig struct {
	ip, bind net.IP
	port     int
}

func parseEmbeddedRelay(origin string) (*relayConfig, error) {
	raw := os.Getenv("GOCHAT_RELAY_IP")
	if raw == "" {
		if os.Getenv("GOCHAT_RELAY_BIND_IP") != "" || os.Getenv("GOCHAT_RELAY_PORT") != "" {
			return nil, errors.New("GOCHAT_RELAY_IP is required for embedded relay settings")
		}
		return nil, nil
	}
	ip := net.ParseIP(raw).To4()
	bind := ip
	if s := os.Getenv("GOCHAT_RELAY_BIND_IP"); s != "" {
		bind = net.ParseIP(s).To4()
	}
	valid := func(ip net.IP) bool { return ip != nil && (ip.IsGlobalUnicast() || ip.IsLoopback()) }
	if !valid(ip) || !(valid(bind) || (bind != nil && bind.IsUnspecified())) || ip.IsLoopback() != bind.IsLoopback() {
		return nil, errors.New("embedded relay requires a concrete advertised IPv4 and valid local bind IPv4")
	}
	if ip.IsLoopback() && !strings.HasPrefix(origin, "http://localhost:") && !strings.HasPrefix(origin, "http://127.0.0.1:") {
		return nil, errors.New("loopback embedded relay is only supported with a local development origin")
	}
	if os.Getenv("GOCHAT_ICE_SERVERS") != "" || os.Getenv("GOCHAT_TURN_SECRET") != "" {
		return nil, errors.New("choose embedded relay or external TURN configuration, not both")
	}
	port := 3478
	if s := os.Getenv("GOCHAT_RELAY_PORT"); s != "" {
		var err error
		port, err = strconv.Atoi(s)
		if err != nil || port < 1024 || port > 65535 || (port >= relayFirstPort && port <= relayLastPort) {
			return nil, errors.New("GOCHAT_RELAY_PORT must be 1024–65535 outside the local relay allocation range")
		}
	}
	return &relayConfig{ip: ip, bind: bind, port: port}, nil
}

func relaySecret() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

type embeddedRelay struct {
	server  *turn.Server
	sockets *closedRelay
}

func (r *embeddedRelay) Close() {
	_ = r.server.Close()
	r.sockets.close()
}

func startEmbeddedRelay(cfg *relayConfig, calls *callService) (*embeddedRelay, error) {
	address := net.JoinHostPort(cfg.bind.String(), strconv.Itoa(cfg.port))
	udp, err := net.ListenPacket("udp4", address)
	if err != nil {
		return nil, fmt.Errorf("embedded relay UDP listener: %w", err)
	}
	tcp, err := net.Listen("tcp4", address)
	if err != nil {
		_ = udp.Close()
		return nil, fmt.Errorf("embedded relay TCP listener: %w", err)
	}
	t := &relayListener{Listener: tcp, connections: map[*relayTCPConn]struct{}{}}
	g := &closedRelay{public: cfg.ip, active: map[int]*relayPacket{}, authorize: calls.relayAuthorized}
	// The permitted address is the advertised relay IP only; a second
	// boundary below checks actual peer ports and same-room membership.
	permission := func(_ net.Addr, ip net.IP) bool { return cfg.ip.Equal(ip) }
	s, err := turn.NewServer(turn.ServerConfig{
		Realm: relayRealm,
		AuthHandler: func(r *turn.RequestAttributes) (string, []byte, bool) {
			if r.Realm != relayRealm || !calls.relayAuthorized(r.Username) {
				return "", nil, false
			}
			key := turn.GenerateAuthKey(r.Username, r.Realm, turnPassword(calls.turnSecret, r.Username))
			return r.Username, key, true
		},
		PacketConnConfigs:   []turn.PacketConnConfig{{PacketConn: udp, RelayAddressGenerator: g, PermissionHandler: permission}},
		ListenerConfigs:     []turn.ListenerConfig{{Listener: t, RelayAddressGenerator: g, PermissionHandler: permission}},
		AllocationLifetime:  5 * time.Minute,
		StrictAddressFamily: true,
	})
	if err != nil {
		_ = udp.Close()
		_ = t.Close()
		g.close()
		return nil, err
	}
	return &embeddedRelay{server: s, sockets: g}, nil
}

// Every allocation is bound to the exact issued live-call credential. Ports
// exist only on loopback; packets to a public relay candidate are translated
// to the corresponding local packet socket, never to the advertised host.
type closedRelay struct {
	public    net.IP
	authorize func(string) bool
	mu        sync.Mutex
	active    map[int]*relayPacket
	closed    bool
}

func (g *closedRelay) Validate() error {
	if g.public.To4() == nil || g.authorize == nil {
		return errors.New("invalid call relay")
	}
	return nil
}
func (g *closedRelay) AllocateListener(turn.AllocateListenerConfig) (net.Listener, net.Addr, error) {
	return nil, nil, errors.New("TCP peer allocations disabled")
}
func (g *closedRelay) AllocateConn(turn.AllocateConnConfig) (net.Conn, error) {
	return nil, errors.New("TCP peer connections disabled")
}
func relayRoom(username string) string {
	x := strings.Split(username, ":")
	if len(x) != 3 || x[0] == "" || x[1] == "" || x[2] == "" {
		return ""
	}
	return x[1]
}

func (g *closedRelay) AllocatePacketConn(c turn.AllocateListenerConfig) (net.PacketConn, net.Addr, error) {
	room := relayRoom(c.UserID)
	if c.Network != "udp4" || room == "" || !g.authorize(c.UserID) {
		return nil, nil, errors.New("relay allocation not authorized")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed || len(g.active) >= relayMaxAllocations {
		return nil, nil, errors.New("relay full")
	}
	count := 0
	for _, p := range g.active {
		if p.user == c.UserID {
			count++
		}
	}
	if count >= relayPerParticipant {
		return nil, nil, errors.New("participant relay quota reached")
	}
	first, last := relayFirstPort, relayLastPort
	if c.RequestedPort != 0 {
		if c.RequestedPort < first || c.RequestedPort > last {
			return nil, nil, errors.New("relay port outside permitted range")
		}
		first, last = c.RequestedPort, c.RequestedPort
	}
	n := last - first + 1
	offset := randv2.IntN(n)
	for i := 0; i < n; i++ {
		port := first + (offset+i)%n
		if g.active[port] != nil {
			continue
		}
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err != nil {
			continue
		}
		p := &relayPacket{UDPConn: conn, g: g, port: port, room: room, user: c.UserID, in: rate.NewLimiter(500000, 128<<10), out: rate.NewLimiter(500000, 128<<10)}
		g.active[port] = p
		return p, &net.UDPAddr{IP: g.public, Port: port}, nil
	}
	return nil, nil, errors.New("no available relay port")
}

func (g *closedRelay) close() {
	g.mu.Lock()
	g.closed = true
	peers := make([]*relayPacket, 0, len(g.active))
	for _, p := range g.active {
		peers = append(peers, p)
	}
	g.mu.Unlock()
	for _, p := range peers {
		_ = p.Close()
	}
}

type relayPacket struct {
	*net.UDPConn
	g          *closedRelay
	port       int
	room, user string
	in, out    *rate.Limiter
	once       sync.Once
}

func (p *relayPacket) peer(port int) *relayPacket {
	p.g.mu.Lock()
	defer p.g.mu.Unlock()
	q := p.g.active[port]
	if q == nil || q.room != p.room || q.user == p.user || p.g.active[p.port] != p {
		return nil
	}
	return q
}
func (p *relayPacket) WriteTo(b []byte, addr net.Addr) (int, error) {
	a, ok := addr.(*net.UDPAddr)
	if !ok || !p.g.public.Equal(a.IP) {
		return len(b), nil
	}
	q := p.peer(a.Port)
	if q == nil || !p.g.authorize(p.user) || !p.g.authorize(q.user) || !p.out.AllowN(time.Now(), len(b)) {
		return len(b), nil
	}
	// Hold the destination registry lock across the write; the allocated
	// loopback port cannot be released and reassigned to another call here.
	p.g.mu.Lock()
	defer p.g.mu.Unlock()
	if p.g.active[a.Port] != q || p.g.active[p.port] != p {
		return len(b), nil
	}
	return p.UDPConn.WriteToUDP(b, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: a.Port})
}
func (p *relayPacket) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		n, a, err := p.UDPConn.ReadFromUDP(b)
		if err != nil {
			return n, a, err
		}
		q := p.peer(a.Port)
		if !a.IP.Equal(net.IPv4(127, 0, 0, 1)) || q == nil || !p.g.authorize(p.user) || !p.g.authorize(q.user) || !p.in.AllowN(time.Now(), n) {
			continue
		}
		return n, &net.UDPAddr{IP: p.g.public, Port: a.Port}, nil
	}
}
func (p *relayPacket) Close() error {
	var err error
	p.once.Do(func() {
		p.g.mu.Lock()
		err = p.UDPConn.Close()
		if p.g.active[p.port] == p {
			delete(p.g.active, p.port)
		}
		p.g.mu.Unlock()
	})
	return err
}

// Bound unauthenticated TCP connection growth and idle lifetime. Pion
// handles standard TURN-over-TCP framing and authentication.
type relayListener struct {
	net.Listener
	mu          sync.Mutex
	connections map[*relayTCPConn]struct{}
	closed      bool
}

func (l *relayListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		l.mu.Lock()
		if l.closed || len(l.connections) >= relayMaxTCP {
			_ = c.Close()
			l.mu.Unlock()
			continue
		}
		q := &relayTCPConn{Conn: c, l: l}
		l.connections[q] = struct{}{}
		l.mu.Unlock()
		return q, nil
	}
}
func (l *relayListener) Close() error {
	err := l.Listener.Close()
	l.mu.Lock()
	l.closed = true
	cs := make([]*relayTCPConn, 0, len(l.connections))
	for c := range l.connections {
		cs = append(cs, c)
	}
	l.mu.Unlock()
	for _, c := range cs {
		_ = c.Close()
	}
	return err
}

type relayTCPConn struct {
	net.Conn
	l    *relayListener
	once sync.Once
}

func (c *relayTCPConn) Read(b []byte) (int, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	return c.Conn.Read(b)
}
func (c *relayTCPConn) Write(b []byte) (int, error) {
	_ = c.Conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.Conn.Write(b)
}
func (c *relayTCPConn) Close() error {
	var err error
	c.once.Do(func() { err = c.Conn.Close(); c.l.mu.Lock(); delete(c.l.connections, c); c.l.mu.Unlock() })
	return err
}
