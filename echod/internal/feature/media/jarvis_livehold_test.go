package media

// echo-jarvis-os: tests for jarvis_livehold.go.

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// endless serves a converted stream that never ends, as fast as it is read, and counts what it sent.
func endless(t *testing.T) (string, *atomic.Int64) {
	t.Helper()
	var sent atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(testWAV(0))
		buf := make([]byte, 32*1024)
		for r.Context().Err() == nil {
			n, err := w.Write(buf)
			sent.Add(int64(n))
			if err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	return srv.URL, &sent
}

// readThroughTurn plays url, holds it with a turn (music set to pause for a turn), and gives how much
// the server got rid of while the turn lasted.
func readThroughTurn(t *testing.T, url string, sent *atomic.Int64, enough int64) int64 {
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
	time.Sleep(300 * time.Millisecond) // playing, and the socket's buffers as full as they get

	a.Duck("turn", true)
	defer a.Duck("turn", false)
	before := sent.Load()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && sent.Load()-before < enough {
		time.Sleep(20 * time.Millisecond)
	}
	return sent.Load() - before
}

// far more than any socket buffer holds: read only if the stream is read on through the turn.
const throughTurn = 64 << 20

// Live radio held by a turn is read on, so it does not fall behind the station.
func TestLiveRadioIsReadOnThroughATurn(t *testing.T) {
	url, sent := endless(t)
	liveOnly(t, url)
	if got := readThroughTurn(t, url, sent, throughTurn); got < throughTurn {
		t.Errorf("live radio read %d bytes through a turn, want it read on (at least %d)", got, throughTurn)
	}
}

// A track that is not radio waits unread through a turn, to go on where it stopped.
func TestATrackThatIsNotRadioWaitsThroughATurn(t *testing.T) {
	url, sent := endless(t)
	liveOnly(t, "http://station.invalid/live")
	if got := readThroughTurn(t, url, sent, throughTurn); got >= throughTurn {
		t.Errorf("a track that is not radio read %d bytes through a turn, want it to wait", got)
	}
}
