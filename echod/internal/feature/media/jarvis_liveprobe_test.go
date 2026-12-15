package media

// echo-jarvis-os: tests for jarvis_liveprobe.go.

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// onAir serves a converted stream the way a station does: a second of audio at once, then one second
// of audio each second, for as long as it is read.
func onAir(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(testWAV(0))
		_, _ = w.Write(make([]byte, pcmRate))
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
	url := onAir(t)
	liveOnly(t) // the radio feature knows no station
	s := heldByATurn(t, url)
	deadline := time.Now().Add(probeFor + 4*time.Second)
	for !s.Live() && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if !s.Live() {
		t.Fatalf("a stream arriving as it plays was not taken for live radio within %s of a turn", probeFor+4*time.Second)
	}
}

// A file, which comes as fast as it is read, is never taken for radio.
func TestAFileIsNotTakenForRadio(t *testing.T) {
	url, _ := endless(t)
	liveOnly(t)
	s := heldByATurn(t, url)
	time.Sleep(probeFor + time.Second)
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
