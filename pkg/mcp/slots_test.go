package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const busyText = "connector busy, try again"

// release is the channel the block tool waits on; each test makes a fresh one.
var release chan struct{}

var releaseOnce *sync.Once

var slowRuns atomic.Int32

func blockTool() Tool {
	return NewTool(Spec{Name: "block", Title: "Block", Description: "Waits for release", ReadOnly: true},
		func(ctx context.Context, in msgIn) (emptyOut, error) {
			<-release
			return emptyOut{V: "done"}, nil
		})
}

func failSlotTool() Tool {
	return failTool("fail", func(in msgIn) (emptyOut, error) { return emptyOut{}, errors.New("x") })
}

func boomTool() Tool {
	return NewTool(Spec{Name: "boom", Title: "Boom", Description: "panics", ReadOnly: true},
		func(ctx context.Context, in msgIn) (emptyOut, error) { panic("boom") })
}

// newRelease makes a fresh release channel. On cleanup it is closed (if the
// test has not) and every slot is awaited, so no handler outlives the test.
func newRelease(t *testing.T, c *connector) {
	t.Helper()
	release = make(chan struct{})
	releaseOnce = &sync.Once{}
	ch, once := release, releaseOnce
	t.Cleanup(func() {
		once.Do(func() { close(ch) })
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if slots, _, _, _ := c.inner.limits.snapshot(); slots == 0 {
				return
			}
			time.Sleep(time.Millisecond)
		}
	})
}

func closeRelease() { releaseOnce.Do(func() { close(release) }) }

func slotsHeld(c *connector, subject string) int {
	_, by, _, _ := c.inner.limits.snapshot()
	return by[subject]
}

func totalSlots(c *connector) int {
	slots, _, _, _ := c.inner.limits.snapshot()
	return slots
}

// startBlocked starts n block calls as subject and waits until they hold n
// slots. Each call's recorder is sent on the returned channel when it ends.
func startBlocked(t *testing.T, c *connector, h http.Handler, subject string, n int) <-chan *httptest.ResponseRecorder {
	t.Helper()
	token := c.token(subject)
	out := make(chan *httptest.ResponseRecorder, n)
	for i := 0; i < n; i++ {
		go func() {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, mcpRequest(token, toolCall("block", `{"mode":""}`)))
			out <- w
		}()
	}
	eventually(t, "blocked calls to hold slots", func() bool { return slotsHeld(c, subject) == n })
	return out
}

func echoText(t *testing.T, c *connector, subject string) callResult {
	t.Helper()
	return decodeCall(t, c.post(subject, toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)))
}

func TestM10Slots(t *testing.T) {
	c := newConnector(t, blockTool(), echoTool(), failSlotTool(), boomTool())
	newRelease(t, c)

	startBlocked(t, c, c.h, "A", 8)

	echoRuns.Store(0)
	for _, body := range []string{toolCall("echo", `{"text":"hi","nested":{"flag":true}}`), rpc("tools/list", "")} {
		w := c.post("A", body)
		checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 503, "unavailable", "connector busy")
		if got := w.Header().Get("Retry-After"); got != "1" {
			t.Fatalf("A 9th: Retry-After = %q", got)
		}
	}
	if echoRuns.Load() != 0 {
		t.Fatalf("echo ran for a refused request")
	}

	if r := echoText(t, c, "B"); r.IsError || r.Text == busyText {
		t.Fatalf("B echo: %+v", r)
	}

	startBlocked(t, c, c.h, "B", 8)
	startBlocked(t, c, c.h, "C", 8)
	startBlocked(t, c, c.h, "D", 8)
	if n := totalSlots(c); n != 32 {
		t.Fatalf("slots = %d", n)
	}
	if r := echoText(t, c, "E"); !r.IsError || r.Text != busyText {
		t.Fatalf("E echo at 32: %+v", r)
	}
	var busy logLine
	for _, l := range c.log.find("tool call") {
		if l.kv["outcome"] == "busy" {
			busy = l
		}
	}
	if busy.level != "info" || busy.kv["subject"] != "E" || busy.kv["tool"] != "echo" {
		t.Fatalf("busy line = %+v", busy)
	}

	for _, body := range []string{
		rpc("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}`),
		rpc("ping", ""),
		rpc("tools/list", ""),
	} {
		if w := c.post("E", body); w.Code != http.StatusOK {
			t.Fatalf("%s at 32 slots: %d %s", body, w.Code, w.Body.String())
		}
	}

	release <- struct{}{}
	eventually(t, "31 slots", func() bool { return totalSlots(c) == 31 })
	if r := echoText(t, c, "E"); r.IsError {
		t.Fatalf("E echo after release: %+v", r)
	}

	closeRelease()
	if r := decodeCall(t, c.post("F", toolCall("fail", `{"mode":""}`))); !r.IsError || r.Text != "internal error" {
		t.Fatalf("fail: %+v", r)
	}
	if r := decodeCall(t, c.post("F", toolCall("boom", `{"mode":""}`))); !r.IsError || r.Text != "internal error" {
		t.Fatalf("boom: %+v", r)
	}
	// A place is dropped a little after its slot, so wait for both.
	eventually(t, "all slots and places released", func() bool {
		slots, by, readers, readersBy := c.inner.limits.snapshot()
		return slots == 0 && len(by) == 0 && readers == 0 && len(readersBy) == 0
	})
	slots, by, readers, readersBy := c.inner.limits.snapshot()
	if slots != 0 || len(by) != 0 || readers != 0 || len(readersBy) != 0 {
		t.Fatalf("snapshot = %d %v %d %v", slots, by, readers, readersBy)
	}
}

func TestM3SchemaFailureTakesNoSlot(t *testing.T) {
	c := newConnector(t, blockTool(), echoTool())
	newRelease(t, c)
	// A holds 7, not 8: each blocked call also holds one of A's 8 reader
	// places. The others fill the instance to 32, so a call from A that took a
	// slot before the schema check would be answered busy.
	startBlocked(t, c, c.h, "A", 7)
	startBlocked(t, c, c.h, "B", 8)
	startBlocked(t, c, c.h, "C", 8)
	startBlocked(t, c, c.h, "D", 8)
	startBlocked(t, c, c.h, "E", 1)
	if n := totalSlots(c); n != 32 {
		t.Fatalf("slots = %d", n)
	}

	r := decodeCall(t, c.post("A", toolCall("echo", `{"nested":{"flag":true}}`)))
	if !r.IsError || r.Text == "" || r.Text == busyText {
		t.Fatalf("missing text: %+v", r)
	}
	if n, total := slotsHeld(c, "A"), totalSlots(c); n != 7 || total != 32 {
		t.Fatalf("A slots = %d, total %d", n, total)
	}
}

func TestM5PanicsReleaseSlots(t *testing.T) {
	c := newConnector(t,
		NewTool(Spec{Name: "p_string", Title: "p", Description: "panics", ReadOnly: true}, panicString),
		NewTool(Spec{Name: "p_error", Title: "p", Description: "panics", ReadOnly: true}, panicError),
		NewTool(Spec{Name: "p_nil", Title: "p", Description: "panics", ReadOnly: true}, panicNil),
		NewTool(Spec{Name: "p_bounds", Title: "p", Description: "panics", ReadOnly: true}, panicBounds),
		failSlotTool())
	for _, name := range []string{"p_string", "p_error", "p_nil", "p_bounds"} {
		if r := decodeCall(t, c.post("A", toolCall(name, `{"index":987654}`))); r.Text != "internal error" {
			t.Fatalf("%s: %+v", name, r)
		}
	}
	if r := decodeCall(t, c.post("A", toolCall("fail", `{"mode":""}`))); r.Text != "internal error" {
		t.Fatalf("fail: %+v", r)
	}
	slots, by, _, _ := c.inner.limits.snapshot()
	if slots != 0 || len(by) != 0 {
		t.Fatalf("snapshot = %d %v", slots, by)
	}
}

func TestM11SlotOutlivesCut(t *testing.T) {
	c := newConnector(t, blockTool(), echoTool())
	newRelease(t, c)
	withCallDeadline(t, 100*time.Millisecond)

	done := startBlocked(t, c, c.h, "A", 8)
	for i := 0; i < 8; i++ {
		select {
		case w := <-done:
			checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 504, "timeout", "request timed out")
		case <-time.After(2 * time.Second):
			t.Fatalf("call %d never cut", i)
		}
	}
	if s, r := slotsHeld(c, "A"), readersHeld(c, "A"); s != 8 || r != 8 {
		t.Fatalf("A after the cut: slots %d, readers %d", s, r)
	}
	w := c.post("A", toolCall("echo", `{"text":"hi","nested":{"flag":true}}`))
	checkProblem(t, w.Code, w.Header(), w.Body.Bytes(), 503, "unavailable", "connector busy")

	closeRelease()
	eventually(t, "slots and places to drain", func() bool {
		slots, _, readers, _ := c.inner.limits.snapshot()
		return slots == 0 && readers == 0
	})
	if r := echoText(t, c, "A"); r.IsError {
		t.Fatalf("A echo after drain: %+v", r)
	}
}

func TestM13Concurrent(t *testing.T) {
	c := newConnector(t, NewTool(Spec{Name: "echo", Title: "Echo", Description: "Echoes slowly", ReadOnly: true},
		func(ctx context.Context, in echoIn) (echoOut, error) {
			time.Sleep(20 * time.Millisecond)
			slowRuns.Add(1)
			return echoOut{Text: in.Text}, nil
		}))
	subjects := []string{"s0", "s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8", "s9"}
	tokens := map[string]string{}
	for _, s := range subjects {
		tokens[s] = c.token(s)
	}
	burst := func(perSubject int) (ok, busy int) {
		var wg sync.WaitGroup
		var okN, busyN atomic.Int32
		for _, s := range subjects {
			for i := 0; i < perSubject; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					w := httptest.NewRecorder()
					c.h.ServeHTTP(w, mcpRequest(tokens[s], toolCall("echo", `{"text":"hi","nested":{"flag":true}}`)))
					if w.Code == http.StatusServiceUnavailable {
						// 50 requests at once can find the 40 reader places taken.
						if !strings.Contains(w.Body.String(), `"detail":"connector busy"`) {
							t.Errorf("503 body = %s", w.Body.String())
						}
						busyN.Add(1)
						return
					}
					if w.Code != http.StatusOK {
						t.Errorf("status = %d: %s", w.Code, w.Body.String())
						return
					}
					r := decodeCall(t, w)
					switch {
					case !r.IsError && r.Text != "":
						okN.Add(1)
					case r.IsError && r.Text == busyText:
						busyN.Add(1)
					default:
						t.Errorf("unexpected result: %+v", r)
					}
				}()
			}
		}
		wg.Wait()
		return int(okN.Load()), int(busyN.Load())
	}

	slowRuns.Store(0)
	if ok, busy := burst(3); ok != 30 || busy != 0 || slowRuns.Load() != 30 {
		t.Fatalf("30 calls: ok %d busy %d runs %d", ok, busy, slowRuns.Load())
	}

	slowRuns.Store(0)
	ok, busy := burst(5)
	if ok+busy != 50 || int(slowRuns.Load()) != ok {
		t.Fatalf("50 calls: ok %d busy %d runs %d", ok, busy, slowRuns.Load())
	}
	eventually(t, "slots to drain", func() bool { return totalSlots(c) == 0 })
}
