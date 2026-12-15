package auth

import (
	"sync"
	"time"
)

const (
	maxExchangesInFlight = 4
	maxExchangesStarted  = 60
	exchangeWindow       = 60 * time.Second
)

// exchangeLimit bounds this instance's code exchanges: at most 4 in flight
// and 60 started in any 60 s. Someone sending made-up codes can fill the 60
// and turn real sign-ins in that minute into unavailable; that exposure is
// accepted, and it keeps an instance far under WorkOS's own rate limit.
type exchangeLimit struct {
	mu       sync.Mutex
	inFlight int
	starts   []time.Time // the start times still inside the window, oldest first
}

// start takes a slot for an exchange starting at now. ok is false, and
// nothing is recorded, when 4 are in flight or 60 started in the 60 s before
// now; a start exactly 60 s old no longer counts. release gives the slot
// back; a second call does nothing.
func (this *exchangeLimit) start(now time.Time) (release func(), ok bool) {
	this.mu.Lock()
	defer this.mu.Unlock()

	expired := 0
	for expired < len(this.starts) && now.Sub(this.starts[expired]) >= exchangeWindow {
		expired++
	}
	this.starts = this.starts[expired:]

	if this.inFlight >= maxExchangesInFlight || len(this.starts) >= maxExchangesStarted {
		return nil, false
	}
	this.inFlight++
	this.starts = append(this.starts, now)

	var once sync.Once
	return func() {
		once.Do(func() {
			this.mu.Lock()
			defer this.mu.Unlock()
			this.inFlight--
		})
	}, true
}
