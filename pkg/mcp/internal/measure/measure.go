// Package measure is the test-only hook mcptest.RequestHeap uses to hold and
// replace tool results. It imports nothing but sync and sync/atomic.
package measure

import (
	"sync"
	"sync/atomic"
)

// Current is the hook in force, nil in production.
var Current atomic.Pointer[Hook]

// Hook holds the result stand-in, the hold and the reader accessor, all
// guarded by its own mutex.
type Hook struct {
	mu       sync.Mutex
	readers  func() int
	standIn  []byte
	entered  int
	holdSize int
	arrived  int
	release  chan struct{}
}

// SetReaders registers the handler's reader count; the first registration is
// kept and later ones ignored.
func (this *Hook) SetReaders(f func() int) {
	this.mu.Lock()
	defer this.mu.Unlock()
	if this.readers == nil {
		this.readers = f
	}
}

// Readers is the registered handler's current reader count, 0 before
// registration.
func (this *Hook) Readers() int {
	this.mu.Lock()
	f := this.readers
	this.mu.Unlock()
	if f == nil {
		return 0
	}
	return f()
}

// SetStandIn makes Result return result in place of the handler's; nil keeps
// the handler's.
func (this *Hook) SetStandIn(result []byte) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.standIn = result
}

// Hold makes the next n results wait until n are in, then go together. It
// panics while a hold is pending. An armed hold that never fills blocks its
// waiters, which is why it is armed only over calls that succeed.
func (this *Hook) Hold(n int) {
	this.mu.Lock()
	defer this.mu.Unlock()
	if this.release != nil {
		panic("measure: Hold while a hold is pending")
	}
	this.holdSize = n
	this.arrived = 0
	this.release = make(chan struct{})
}

// Enter is called once a tool call has its slot, before the handler runs.
func (this *Hook) Enter() {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.entered++
}

// Entered is the number of handlers entered so far.
func (this *Hook) Entered() int {
	this.mu.Lock()
	defer this.mu.Unlock()
	return this.entered
}

// Result is called with the marshalled Out of a successful call. It returns
// the stand-in when one is set, else b, after waiting on the hold. It is not
// called for an error or a panic.
func (this *Hook) Result(b []byte) []byte {
	this.mu.Lock()
	if this.standIn != nil {
		b = this.standIn
	}
	release := this.release
	if release != nil {
		this.arrived++
		if this.arrived >= this.holdSize {
			close(release)
			this.release = nil
		}
	}
	this.mu.Unlock()
	if release != nil {
		<-release
	}
	return b
}
