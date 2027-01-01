package auth

import (
	"hash/maphash"
	"sync"
	"time"
)

const (
	maxExchangesInFlight  = 4
	maxExchangesStarted   = 60
	maxExchangesPerCaller = 15
	exchangeWindow        = 60 * time.Second
)

// callerSeed keys the hashes exchangeLimit keeps, so one means nothing outside
// this process.
var callerSeed = maphash.MakeSeed()

// exchangeLimit bounds this instance's code exchanges: at most 4 in flight
// and 60 started in any 60 s, 15 of them by one caller. That keeps an instance
// far under WorkOS's own rate limit, and one address sending made-up codes
// cannot fill the 60. The accepted exposure is that real sign-ins end as
// unavailable while four addresses fill the 60, while one address's exchanges
// hold all 4 in flight, which callers share, or, in an app that names no
// header to tell callers apart, while anyone fills the 60.
type exchangeLimit struct {
	mu       sync.Mutex
	inFlight int
	starts   []exchangeStart // those still inside the window, oldest first
}

// exchangeStart is one start in the window. An entry can outlast the window,
// since only the next start drops it, so it holds a hash of the caller and
// never the address.
type exchangeStart struct {
	at     time.Time
	caller uint64
}

// start takes a slot for an exchange by caller starting at now. ok is false,
// and nothing is recorded, when 4 are in flight, or when 60 started in the
// 60 s before now, or 15 by caller; a start exactly 60 s old no longer counts.
// caller is the key of an address that tells callers apart, else "", which has
// no share of its own. release gives the slot back; a second call does nothing.
func (this *exchangeLimit) start(now time.Time, caller string) (release func(), ok bool) {
	this.mu.Lock()
	defer this.mu.Unlock()

	expired := 0
	for expired < len(this.starts) && now.Sub(this.starts[expired].at) >= exchangeWindow {
		expired++
	}
	this.starts = this.starts[expired:]

	if this.inFlight >= maxExchangesInFlight || len(this.starts) >= maxExchangesStarted {
		return nil, false
	}
	hash := maphash.String(callerSeed, caller)
	if caller != "" {
		started := 0
		for _, earlier := range this.starts {
			if earlier.caller == hash {
				started++
			}
		}
		if started >= maxExchangesPerCaller {
			return nil, false
		}
	}
	this.inFlight++
	this.starts = append(this.starts, exchangeStart{at: now, caller: hash})

	var once sync.Once
	return func() {
		once.Do(func() {
			this.mu.Lock()
			defer this.mu.Unlock()
			this.inFlight--
		})
	}, true
}
