package measure

import (
	"sync"
	"testing"
	"time"
)

func TestSetReadersFirstWins(t *testing.T) {
	h := &Hook{}
	if got := h.Readers(); got != 0 {
		t.Fatalf("Readers before registration = %d, want 0", got)
	}
	h.SetReaders(func() int { return 7 })
	h.SetReaders(func() int { return 9 })
	if got := h.Readers(); got != 7 {
		t.Fatalf("Readers = %d, want 7 (first registration kept)", got)
	}
}

func TestHoldReleasesTogether(t *testing.T) {
	h := &Hook{}
	h.Hold(3)
	done := make(chan int, 3)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.Result([]byte("r"))
			done <- i
		}()
		if i < 2 {
			select {
			case <-done:
				t.Fatalf("result %d released before all 3 were in", i)
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	wg.Wait()
	if len(done) != 3 {
		t.Fatalf("released %d, want 3", len(done))
	}
}

func TestHoldIsOneShot(t *testing.T) {
	h := &Hook{}
	h.Hold(1)
	h.Result([]byte("a"))
	finished := make(chan struct{})
	go func() { h.Result([]byte("b")); close(finished) }()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("a result after the hold was released waits")
	}
}

func TestStandIn(t *testing.T) {
	h := &Hook{}
	if got := string(h.Result([]byte("real"))); got != "real" {
		t.Fatalf("no stand-in: %q", got)
	}
	h.SetStandIn([]byte("fake"))
	if got := string(h.Result([]byte("real"))); got != "fake" {
		t.Fatalf("stand-in: %q", got)
	}
	h.SetStandIn(nil)
	if got := string(h.Result([]byte("real"))); got != "real" {
		t.Fatalf("stand-in cleared: %q", got)
	}
}

func TestEntered(t *testing.T) {
	h := &Hook{}
	for i := 1; i <= 4; i++ {
		h.Enter()
		if got := h.Entered(); got != i {
			t.Fatalf("Entered = %d, want %d", got, i)
		}
	}
}

func TestSecondHoldPanicsAndStrandsNobody(t *testing.T) {
	h := &Hook{}
	h.Hold(2)
	done := make(chan struct{})
	go func() { h.Result([]byte("a")); close(done) }()
	time.Sleep(50 * time.Millisecond)
	func() {
		defer func() {
			if v := recover(); v != "measure: Hold while a hold is pending" {
				t.Fatalf("recovered %v", v)
			}
		}()
		h.Hold(5)
	}()
	h.Result([]byte("b"))
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("first hold's waiter stranded")
	}
}
