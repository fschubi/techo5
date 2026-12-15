package media

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// echo-jarvis-os: live radio found by how its stream arrives.
//
// readOnLive (jarvis_livehold.go) reads a track on through a turn only once it is known to be live
// radio, and that is known only from the radio feature (SetLive, MarkLive). Home Assistant playing a
// station from its radio browser sends neither a title nor anything else that says so: on Dot A, with
// no radio section set up, 1LIVE played as live=false (2026-12-14), and still stopped after some 70
// seconds of turns.
//
// The stream itself says it. A station sends its audio as it is broadcast, about one second a second,
// however fast it is read; a file, Home Assistant's conversion included, comes as fast as it is read.
// So when a turn or a reply holds up a track that is not known to be live, the track is read on and
// what arrives is kept, not played and not dropped (probe). What decides is how fast it arrived over
// the last rateWindow, not how much has come in all: a station read again after the speaker's queue
// held it back first hands over at once what it holds for this listener. 1LIVE gives some five seconds
// of it on connecting and keeps that lead (2026-12-15: a first version that counted it all took 1LIVE
// for a file at the first turn, and it stopped as before).
//
//   - between liveLeast and liveMost of real time over the last rateWindow: a station. The track is
//     marked live for good: read on through every hold from now on, fetched again when it drops
//     (resume.go), and what was kept goes. Less than liveLeast is a stall, which says nothing.
//   - more than keptMost of audio kept: a file, which only a file outruns that far. Reading stops, the
//     track waits out the hold as it always did, and what was kept plays first once it may, so nothing
//     of the song is lost.
//   - the hold over before either: what was kept plays first, and the next hold looks again.
const (
	rateWindow = 2 * time.Second
	liveLeast  = 0.5
	liveMost   = 1.5
	keptMost   = 30 * time.Second
)

// probeNow is the clock probe reads; tests set their own.
var probeNow = time.Now

// pcmRate is how many bytes of the speaker's samples (pcmSource) make a second.
const pcmRate = speaker.Rate * frame

// liveProbe is what one fetch of a track has found out about how its stream arrives.
type liveProbe struct {
	file  bool        // outran keptMost: not radio, for as long as this fetch lasts
	gates uint64      // the hold being looked at (Stream.gates)
	start time.Time   // when the first chunk of that hold was read
	got   int         // bytes read since start
	marks []probeMark // got as it grew, over the last rateWindow and one before it
	kept  [][]byte    // what was read while looking, oldest first, to play if it is not radio
}

// probeMark is how much had been read by when.
type probeMark struct {
	at  time.Time
	got int
}

// feedLive hands pcm, read from the stream, on: read on through a hold for live radio (readOnLive),
// kept while a hold is looked at (probe), and otherwise played once the track may, after anything
// kept before it.
//
// A turn mostly begins while pcm waits for room in the speaker's queue, which is where a playing
// track spends nearly all its time: the wait has to let go of it for the hold to be looked at too, or
// it waits the hold out (2026-12-15: jarvis.5 on Dot A never looked at 1LIVE through 20 turns, while
// the tests, with no speaker to fill, never waited).
func (m *Stream) feedLive(ctx context.Context, t *track, p *liveProbe, pcm []byte) error {
	readOn := m.readOnLive(t)
	letGo := func() bool { return readOn() || m.probeable(t, p) }
	for {
		if m.probe(t, p, pcm) {
			return nil
		}
		if err := m.waitUnless(ctx, letGo); err != nil {
			return err
		}
		switch {
		case t.live.Load():
			p.kept = nil
			m.feed(t, pcm)
			return nil
		case m.probeable(t, p):
			// a turn came while it waited: probe keeps pcm, after what it kept before
		case len(p.kept) > 0:
			m.feed(t, p.kept[0])
			p.kept = p.kept[1:]
		default:
			m.feed(t, pcm)
			return nil
		}
	}
}

// probeable is whether t is to be looked at now: held up by a turn or a reply, not paused by the
// listener, not known to be live or a file, and a track the radio could be (markLive's rule).
func (m *Stream) probeable(t *track, p *liveProbe) bool {
	if p.file || t.live.Load() || t.received || len(t.sounds) > 0 || t.title != nil || t.guarded {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.track == t && m.gate != nil && m.holds > 0 && !m.paused
}

// probe keeps pcm and says true if t is to be looked at now (probeable), and decides what it is once
// it can.
func (m *Stream) probe(t *track, p *liveProbe, pcm []byte) bool {
	if !m.probeable(t, p) {
		return false
	}
	m.mu.Lock()
	gates := m.gates
	m.mu.Unlock()

	now := probeNow()
	if p.start.IsZero() || p.gates != gates {
		p.gates, p.start, p.got, p.marks = gates, now, 0, nil
	}
	p.kept = append(p.kept, append([]byte(nil), pcm...))
	p.got += len(pcm)
	p.marks = append(p.marks, probeMark{now, p.got})
	for len(p.marks) > 1 && !p.marks[1].at.After(now.Add(-rateWindow)) {
		p.marks = p.marks[1:]
	}

	kept := time.Duration(p.got) * time.Second / pcmRate
	since := now.Sub(p.start)
	if since >= rateWindow {
		base := p.marks[0]
		took := now.Sub(base.at)
		audio := time.Duration(p.got-base.got) * time.Second / pcmRate
		if took > 0 {
			rate := float64(audio) / float64(took)
			if rate >= liveLeast && rate <= liveMost {
				t.live.Store(true)
				p.kept = nil
				slog.Info("media: arrives as it plays, taken for live radio", "rate", fmt.Sprintf("%.2f", rate), "lead", kept.Round(time.Millisecond), "in", since.Round(time.Millisecond))
				return true
			}
		}
	}
	if kept > keptMost {
		p.file = true
		slog.Info("media: arrives faster than it plays, not radio", "kept", kept.Round(time.Millisecond), "in", since.Round(time.Millisecond))
	}
	return true
}
