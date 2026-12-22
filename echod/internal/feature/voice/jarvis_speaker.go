package voice

// echo-jarvis-os: "Letzter Sprecher", for Home Assistant: whose voice opened the newest turn, so what a
// request does there can differ by who asked ("Gute Nacht, Schubi."). Its automation finds the sensor
// through the device the request came from.
//
// The voice is worked out about half a second after the wake word, long before a request is said to the
// end, so the sensor is right by the time Home Assistant acts on it. A turn never shows the name of the
// one before: it opens as speakerNobody unless its own wake word's voice is already known. Only the
// first voice after a turn's wake word is its: a television set off while the turn runs is not who
// asked. A follow-up keeps the name, and a turn nobody woke (the button, a question from Home Assistant)
// has none.

import (
	"log/slog"
	"sync"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/component"
	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

const (
	// speakerNobody is a voice not known. Not "unknown", which Home Assistant keeps for a sensor that
	// has no value.
	speakerNobody = "unbekannt"
	// speakerEarly is how long before the time a turn was asked for its voice may have been worked out,
	// and speakerLate how long after it: later than that it is another wake word's.
	speakerEarly = time.Second
	speakerLate  = 3 * time.Second
)

func init() { component.Register(component.Network, lastSpeaker) }

var lastSpeaker = newJarvisSpeaker()

type jarvisSpeaker struct {
	sensor *esphome.TextSensor

	mu      sync.Mutex
	waiting bool // a turn is open whose voice is not known yet
	slot    int
	woke    time.Time
	want    string

	pub sync.Mutex // held to publish, so the newest is what Home Assistant is left with
}

func newJarvisSpeaker() *jarvisSpeaker {
	return &jarvisSpeaker{sensor: &esphome.TextSensor{Base: esphome.Base{
		ObjectID: "letzter_sprecher", Name: "Letzter Sprecher", Icon: "mdi:account-voice",
	}}, want: speakerNobody}
}

func (s *jarvisSpeaker) Name() string { return "last speaker" }

func (s *jarvisSpeaker) Entities() []esphome.Entity { return []esphome.Entity{s.sensor} }

// Restore shows nobody until somebody has called.
func (s *jarvisSpeaker) Restore(config.Config) { s.publish() }

// opens is a turn opening on slot, asked for at at. woke is whether a wake word did.
func (s *jarvisSpeaker) opens(slot int, woke, followUp bool, at time.Time) {
	if followUp {
		return
	}
	if at.IsZero() {
		at = greetClock()
	}
	s.mu.Lock()
	// Read with mu held: a voice worked out from here on is handed to heard, which waits for it.
	named.Lock()
	name, namedSlot, namedAt := named.name, named.slot, named.at
	named.Unlock()
	s.slot, s.woke, s.waiting, s.want = slot, at, woke, speakerNobody
	if woke && s.mine(namedSlot, namedAt) {
		s.settle(name)
	}
	s.mu.Unlock()
	s.show()
}

// heard is the voice of the wake word on slot worked out at at; an empty name is one not known.
func (s *jarvisSpeaker) heard(slot int, name string, at time.Time) {
	s.mu.Lock()
	mine := s.waiting && s.mine(slot, at)
	if mine {
		s.settle(name)
	}
	s.mu.Unlock()
	if mine {
		s.show()
	}
}

// mine is whether a voice worked out at at is the open turn's. Held with mu.
func (s *jarvisSpeaker) mine(slot int, at time.Time) bool {
	return slot == s.slot && !at.Before(s.woke.Add(-speakerEarly)) && !at.After(s.woke.Add(speakerLate))
}

// settle is the open turn's voice known. Held with mu.
func (s *jarvisSpeaker) settle(name string) {
	s.waiting = false
	if name != "" {
		s.want = name
	}
}

// show publishes off the caller's path: a slow connection would hold it, and it is the turn's own.
func (s *jarvisSpeaker) show() { safe.Go("last speaker", s.publish) }

// publish sends the newest name, if it is not what is shown already.
func (s *jarvisSpeaker) publish() {
	s.pub.Lock()
	defer s.pub.Unlock()
	s.mu.Lock()
	want := s.want
	s.mu.Unlock()
	if s.sensor.Get() == want {
		return
	}
	s.sensor.Set(want)
	slog.Info("last speaker", "name", want)
}
