package nearest

// echo-jarvis-os: keeps the way to the other devices warm, and tries a claim twice.
//
// The first wake word after a long pause often found nobody: on 26 and 27 December 5 of 10 claims from
// the Show 8 that followed more than 20 minutes of quiet ran into the 500 ms limit, 1 of 22 otherwise, and
// the farther device answered (docs/messungen/2026-12-27-fehlausloeser-erster-ruf.md). The web server closes
// a connection after two minutes unused, and one packet lost while a new one opens costs a second. So each
// device asks the others something small now and then, over the connection its claims take, and a claim
// that has no answer soon goes out once more, on a connection of its own.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/announce"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

const (
	// jarvisWarmEvery is how often the others are asked: well under the server's two minutes.
	jarvisWarmEvery = 30 * time.Second
	// jarvisAgainAfter is how long a claim waits on its answer before it goes out again. An ordinary one
	// takes a few milliseconds, and the window it has to arrive in is about 300.
	jarvisAgainAfter = 100 * time.Millisecond
)

// jarvisKeepWarm asks the others every jarvisWarmEvery for as long as the program runs.
func (n *Nearest) jarvisKeepWarm() {
	for range time.Tick(jarvisWarmEvery) {
		n.jarvisWarmAll()
	}
}

// jarvisWarmAll asks every device a claim would go to, while this one takes part.
func (n *Nearest) jarvisWarmAll() {
	n.mu.Lock()
	on := n.enabled
	n.mu.Unlock()
	if !on || !n.open() {
		return
	}
	for _, p := range capPeers(hearing(n.peers())) {
		safe.Go("nearest keep warm", func() { jarvisWarm(p) })
	}
}

// jarvisWarm sends p a turn state in p's own name, signed like any other. A device takes no notice of what
// comes from itself (receiveTurn), and says so with a 204 that leaves the connection open for the next
// claim. Anything it refuses it closes the connection over (web.Refuse), so an unsigned question would
// not do; a device on plain TECHO5 answers this the same way.
func jarvisWarm(p announce.Peer) {
	word := config.Get().Home.HouseWord
	body, err := json.Marshal(turnState{From: p.Name, Seq: 1})
	if err != nil || word == "" {
		return
	}
	url := "http://" + net.JoinHostPort(p.Address, fmt.Sprint(p.Port)) + turnPath
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(authHeader, sign(word, p.Name, body, time.Now()))
	resp, err := client.Do(req)
	if err != nil {
		note(time.Now(), p.Name, "nearest device: not reached while keeping warm", "to", p.Name, "err", err)
		return
	}
	jarvisDone(resp)
}

// jarvisDone reads what is left of an answer, since only then is its connection used again.
func jarvisDone(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
}

// jarvisPost is post, once more when the first try was not answered within jarvisAgainAfter. The first answer
// counts and ends the other try. The same claim arriving twice changes nothing over there.
func jarvisPost(p announce.Peer, c claim) (answeredThere bool) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct{ there, delivered bool }
	done := make(chan result, 2)
	try := func() {
		var r result
		defer func() { done <- r }()
		r.there, r.delivered = postWith(ctx, p, c)
	}
	safe.Go("nearest claim", try)
	again := time.NewTimer(jarvisAgainAfter)
	defer again.Stop()
	start, tries := time.Now(), 1
	for open := 1; open > 0 || tries < 2; {
		select {
		case <-again.C:
			tries, open = 2, open+1
			safe.Go("nearest claim again", try)
		case r := <-done:
			open--
			if r.delivered {
				if tries > 1 {
					slog.Info("nearest device: claim delivered after a second try", "to", p.Name,
						"ms", time.Since(start).Milliseconds())
				}
				return r.there
			}
		}
	}
	return false
}
