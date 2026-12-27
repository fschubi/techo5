package nearest

import (
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/announce"
)

// jarvisPeer is this device's own handlers behind a real server, as the other device, and how many
// connections it was asked over.
func jarvisPeer(t *testing.T, h http.HandlerFunc) (announce.Peer, *atomic.Int32) {
	t.Helper()
	var conns atomic.Int32
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	host, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(port)
	return announce.Peer{Name: config.Get().Device.Name, Address: host, Port: n}, &conns
}

// Keeping warm goes through the real check of the other device, changes nothing there, and the claim
// after it takes the same connection.
func TestJarvisWarmKeepsTheClaimsConnection(t *testing.T) {
	h := newHouse(t)
	// A device always has a name, and a turn state without one is refused.
	t.Cleanup(config.UseWithRestore(filepath.Join(t.TempDir(), "state.json")))
	config.Started(config.Device{Name: "Office"})
	if err := config.Set().Home().HouseWord(word); err != nil {
		t.Fatal(err)
	}
	var codes sync.Map
	p, conns := jarvisPeer(t, func(w http.ResponseWriter, r *http.Request) {
		rec := &jarvisCode{ResponseWriter: w}
		if r.URL.Path == turnPath {
			h.n.receiveTurn(rec, r)
		} else {
			h.n.receive(rec, r)
		}
		codes.Store(r.URL.Path, rec.code)
	})
	for range 3 {
		jarvisWarm(p)
	}
	if c, _ := codes.Load(turnPath); c != http.StatusNoContent {
		t.Fatalf("keeping warm was answered %v, want %d", c, http.StatusNoContent)
	}
	if len(h.n.peerTurns) != 0 || len(h.n.others) != 0 {
		t.Errorf("keeping warm left something behind: %v %v", h.n.peerTurns, h.n.others)
	}
	if jarvisPost(p, claim{From: "Kitchen", Turn: "x", Word: "jarvis", Score: 22}) {
		t.Error("told the word was answered, though it was not")
	}
	if len(h.n.others) != 1 {
		t.Errorf("the claim arrived %d times, want once", len(h.n.others))
	}
	if got := conns.Load(); got != 1 {
		t.Errorf("took %d connections, want 1", got)
	}
}

type jarvisCode struct {
	http.ResponseWriter
	code int
}

func (c *jarvisCode) WriteHeader(code int)        { c.code = code; c.ResponseWriter.WriteHeader(code) }
func (c *jarvisCode) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// A first try that hangs is followed by a second, and its answer arrives well inside the window.
func TestJarvisPostTriesAgain(t *testing.T) {
	newHouse(t)
	var asked atomic.Int32
	stop := make(chan struct{})
	p, _ := jarvisPeer(t, func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) == 1 {
			select {
			case <-stop:
			case <-r.Context().Done():
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer close(stop)
	start := time.Now()
	jarvisPost(p, claim{From: "Kitchen", Turn: "x", Word: "jarvis", Score: 22})
	if took := time.Since(start); took < jarvisAgainAfter || took > 300*time.Millisecond {
		t.Errorf("took %v, want just over %v", took, jarvisAgainAfter)
	}
	if asked.Load() != 2 {
		t.Errorf("asked %d times, want 2", asked.Load())
	}
}

// A device that answers at once is asked once, and one that is not there ends after two tries.
func TestJarvisPostEnds(t *testing.T) {
	newHouse(t)
	var asked atomic.Int32
	p, _ := jarvisPeer(t, func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	jarvisPost(p, claim{From: "Kitchen", Turn: "x"})
	time.Sleep(2 * jarvisAgainAfter)
	if asked.Load() != 1 {
		t.Errorf("asked %d times, want once", asked.Load())
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.Port = l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	start := time.Now()
	if jarvisPost(p, claim{From: "Kitchen", Turn: "x"}) || time.Since(start) > time.Second {
		t.Errorf("a device that is not there: %v", time.Since(start))
	}
}

// Nothing is asked while this device does not take part.
func TestJarvisWarmOnlyWhileTakingPart(t *testing.T) {
	h := newHouse(t)
	var asked atomic.Int32
	p, _ := jarvisPeer(t, func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	h.n.peers = func() []announce.Peer { return []announce.Peer{p} }
	h.n.enabled = false
	h.n.jarvisWarmAll()
	time.Sleep(50 * time.Millisecond)
	if asked.Load() != 0 {
		t.Error("asked while off")
	}
	h.n.enabled = true
	h.n.jarvisWarmAll()
	for i := 0; i < 50 && asked.Load() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if asked.Load() != 1 {
		t.Errorf("asked %d times, want once", asked.Load())
	}
}
