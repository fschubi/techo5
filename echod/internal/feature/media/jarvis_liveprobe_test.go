package media

// echo-jarvis-os: tests for jarvis_liveprobe.go.

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// onAir serves a converted stream the way a station does: what it holds for a new listener at once
// (1LIVE: some five seconds), then one second of audio each second, for as long as it is read. lead is
// what it keeps ahead after that, handed over at once whenever the reader catches up: the station's
// queue for this listener.
func onAir(t *testing.T, lead time.Duration) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(testWAV(0))
		_, _ = w.Write(make([]byte, int(lead.Seconds()*pcmRate)/frame*frame))
		w.(http.Flusher).Flush()
		const piece = 4 * 1024
		every := time.Second * piece / pcmRate
		tick := time.NewTicker(every)
		defer tick.Stop()
		buf := make([]byte, piece)
		for {
			select {
			case <-r.Context().Done():
				return
			case <-tick.C:
			}
			if _, err := w.Write(buf); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	return srv.URL
}

// heldByATurn plays url with music set to pause for a turn, and holds it with a turn until the test ends.
func heldByATurn(t *testing.T, url string) *Stream {
	t.Helper()
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	if err := config.Set().Media().OnTurn(config.OnTurnPause); err != nil {
		t.Fatal(err)
	}
	d := speaker.NewDriver(speaker.New())
	a := d.Backgrounds()
	s := NewStream(d, speaker.New(), func() {}, func(string) {})
	t.Cleanup(s.Stop)
	s.Play(url)
	time.Sleep(300 * time.Millisecond)
	if s.Live() {
		t.Fatal("the track is live before anything looked at how it arrives")
	}
	a.Duck("turn", true)
	t.Cleanup(func() { a.Duck("turn", false) })
	return s
}

// A station played with nothing to say it is one (Home Assistant's radio browser) is found by how it
// arrives while a turn holds it, and is then read on like any station.
func TestAStationNobodyNamedIsFoundByHowItArrives(t *testing.T) {
	url := onAir(t, time.Second)
	liveOnly(t) // the radio feature knows no station
	s := heldByATurn(t, url)
	within := rateWindow + 3*time.Second
	deadline := time.Now().Add(within)
	for !s.Live() && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if !s.Live() {
		t.Fatalf("a stream arriving as it plays was not taken for live radio within %s of a turn", within)
	}
}

// A file, which comes as fast as it is read, is never taken for radio.
func TestAFileIsNotTakenForRadio(t *testing.T) {
	url, _ := endless(t)
	liveOnly(t)
	s := heldByATurn(t, url)
	time.Sleep(rateWindow + 3*time.Second)
	if s.Live() {
		t.Error("a stream arriving faster than it plays was taken for live radio")
	}
}

// heldStream is a Stream with a track held up by a turn, for probe alone.
func heldStream() (*Stream, *track) {
	tr := &track{item: "http://ha.invalid/proxy.wav"}
	s := &Stream{track: tr, gate: make(chan struct{}), holds: 1, gates: 1}
	return s, tr
}

// What is read while looking is kept in order, and a file is not looked at again once found.
func TestWhatIsReadWhileLookingIsKeptInOrder(t *testing.T) {
	s, tr := heldStream()
	var p liveProbe
	var sent [][]byte
	for i := 0; !p.file; i++ {
		if i > 1000 {
			t.Fatal("a stream arriving at once was never found to be a file")
		}
		pcm := bytes.Repeat([]byte{byte(i)}, chunk)
		sent = append(sent, pcm)
		if !s.probe(tr, &p, pcm) {
			t.Fatalf("chunk %d was not kept while the hold was looked at", i)
		}
	}
	if len(p.kept) != len(sent) {
		t.Fatalf("kept %d chunks, want %d", len(p.kept), len(sent))
	}
	for i := range sent {
		if !bytes.Equal(p.kept[i], sent[i]) {
			t.Fatalf("kept chunk %d is not the chunk read %d-th", i, i)
		}
	}
	if s.probe(tr, &p, make([]byte, chunk)) {
		t.Error("a track found to be a file was looked at again")
	}
	if tr.live.Load() {
		t.Error("a file was marked live")
	}
}

// A pause the listener asked for, a titled track and one that is not held are not looked at.
func TestOnlyATrackHeldByATurnIsLookedAt(t *testing.T) {
	pcm := make([]byte, chunk)

	s, tr := heldStream()
	s.paused = true
	if s.probe(tr, &liveProbe{}, pcm) {
		t.Error("a track the listener paused was looked at")
	}

	s, tr = heldStream()
	tr.title = &Title{}
	if s.probe(tr, &liveProbe{}, pcm) {
		t.Error("a titled track was looked at")
	}

	s, tr = heldStream()
	s.gate, s.holds = nil, 0
	if s.probe(tr, &liveProbe{}, pcm) {
		t.Error("a track playing freely was looked at")
	}
}

// fakeClock makes probe read the time from the test.
func fakeClock(t *testing.T) *time.Time {
	t.Helper()
	now := time.Date(2026, 12, 15, 19, 36, 0, 0, time.UTC)
	old := probeNow
	probeNow = func() time.Time { return now }
	t.Cleanup(func() { probeNow = old })
	return &now
}

// arrive hands probe audio worth of chunks, spread evenly over took on the test's clock, until the
// track is found live or a file.
func arrive(s *Stream, tr *track, p *liveProbe, now *time.Time, audio, took time.Duration) {
	n := int(audio.Seconds() * pcmRate / chunk)
	for i := 0; i < n && !p.file && !tr.live.Load(); i++ {
		*now = now.Add(took / time.Duration(n))
		s.probe(tr, p, make([]byte, chunk))
	}
}

// A station that hands over a lead at once when a turn lets it be read, as 1LIVE does with some five
// seconds, is still a station once the lead is through. Counting all that arrived took 1LIVE for a
// file at the first turn (2026-12-15).
func TestAStationWithALeadIsFoundOnceTheLeadIsThrough(t *testing.T) {
	for _, lead := range []time.Duration{0, 6 * time.Second, 20 * time.Second} {
		t.Run(lead.String(), func(t *testing.T) {
			now := fakeClock(t)
			s, tr := heldStream()
			var p liveProbe
			arrive(s, tr, &p, now, lead, 100*time.Millisecond) // the lead, at once
			arrive(s, tr, &p, now, 4*time.Second, 4*time.Second)
			if !tr.live.Load() {
				t.Fatalf("a station with a lead of %s was not taken for live radio (file=%v)", lead, p.file)
			}
			if p.kept != nil {
				t.Error("what was kept of a station was not let go")
			}
		})
	}
}

// A file is never taken for radio, however it comes: at once, or a few times faster than it plays
// over a slow link. Nor is a stall, a stream that stops arriving for a while.
func TestAFileOrAStallIsNotTakenForRadio(t *testing.T) {
	for _, speed := range []float64{50, 3} {
		now := fakeClock(t)
		s, tr := heldStream()
		var p liveProbe
		arrive(s, tr, &p, now, 60*time.Second, time.Duration(60/speed*float64(time.Second)))
		if tr.live.Load() || !p.file {
			t.Errorf("a file arriving %vx as fast as it plays: live=%v file=%v, want a file", speed, tr.live.Load(), p.file)
		}
	}

	now := fakeClock(t)
	s, tr := heldStream()
	var p liveProbe
	arrive(s, tr, &p, now, 2*time.Second, 100*time.Millisecond)
	*now = now.Add(5 * time.Second) // nothing arrives
	s.probe(tr, &p, make([]byte, chunk))
	if tr.live.Load() {
		t.Error("a stream that stalled was taken for live radio")
	}
}

// A turn that comes while the track waits is looked at, not waited out. On a Dot a playing track
// spends nearly all its time waiting for room in the speaker's queue, so that is where a turn finds it
// (2026-12-15: jarvis.5 never looked at 1LIVE through 20 turns). The tests have no speaker to fill, so
// here the track waits at a gate instead, the listener's pause, which a turn then takes over.
func TestATurnThatComesWhileWaitingIsLookedAt(t *testing.T) {
	s, tr := heldStream()
	s.paused = true
	var p liveProbe
	done := make(chan error, 1)
	go func() { done <- s.feedLive(context.Background(), tr, &p, make([]byte, chunk)) }()
	time.Sleep(100 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("a paused track was handed on (err %v)", err)
	default:
	}

	s.mu.Lock()
	waiting := s.gate
	s.paused, s.gate = false, make(chan struct{})
	close(waiting) // what waits on a gate is woken to ask again when another takes its place
	s.mu.Unlock()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("a turn that came while the track waited was waited out, not looked at")
	}
	if len(p.kept) != 1 {
		t.Errorf("kept %d chunks, want the one that waited", len(p.kept))
	}
}
