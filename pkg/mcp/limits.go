package mcp

import (
	"sync"
	"sync/atomic"
)

const (
	maxSlots             = 32
	maxSlotsPerSubject   = 8
	maxReaders           = 40
	maxReadersPerSubject = 8
)

// limits counts the tool calls a handler is running (slots, tools/call only)
// and the request bodies it is reading (reader places, every request).
type limits struct {
	mu        sync.Mutex
	slots     int
	slotsBy   map[string]int
	readers   int
	readersBy map[string]int
}

func newLimits() *limits {
	return &limits{slotsBy: map[string]int{}, readersBy: map[string]int{}}
}

// takeSlot is false when the handler holds 32 slots or subject holds 8.
func (this *limits) takeSlot(subject string) bool {
	this.mu.Lock()
	defer this.mu.Unlock()
	if this.slots >= maxSlots || this.slotsBy[subject] >= maxSlotsPerSubject {
		return false
	}
	this.slots++
	this.slotsBy[subject]++
	return true
}

// releaseSlot returns a slot taken by takeSlot and deletes the subject's
// entry at zero.
func (this *limits) releaseSlot(subject string) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.slots--
	if this.slotsBy[subject]--; this.slotsBy[subject] <= 0 {
		delete(this.slotsBy, subject)
	}
}

// takeReader takes a reader place for subject; ok is false when the handler
// holds 40 or subject holds 8. The place has two holders, and drop is called
// once by each: the second call frees it and deletes the subject's entry at
// zero.
func (this *limits) takeReader(subject string) (drop func(), ok bool) {
	this.mu.Lock()
	defer this.mu.Unlock()
	if this.readers >= maxReaders || this.readersBy[subject] >= maxReadersPerSubject {
		return nil, false
	}
	this.readers++
	this.readersBy[subject]++
	var holds atomic.Int32
	holds.Store(2)
	return func() {
		if holds.Add(-1) != 0 {
			return
		}
		this.mu.Lock()
		defer this.mu.Unlock()
		this.readers--
		if this.readersBy[subject]--; this.readersBy[subject] <= 0 {
			delete(this.readersBy, subject)
		}
	}, true
}

// snapshot returns copies of every count.
func (this *limits) snapshot() (slots int, slotsBy map[string]int, readers int, readersBy map[string]int) {
	this.mu.Lock()
	defer this.mu.Unlock()
	slotsBy = make(map[string]int, len(this.slotsBy))
	for k, v := range this.slotsBy {
		slotsBy[k] = v
	}
	readersBy = make(map[string]int, len(this.readersBy))
	for k, v := range this.readersBy {
		readersBy[k] = v
	}
	return this.slots, slotsBy, this.readers, readersBy
}
