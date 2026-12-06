package mcp

import "sync"

const (
	maxSlots           = 32
	maxSlotsPerSubject = 8
)

// limits counts the calls a handler is running. Only tools/call takes part.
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
