package mcptest

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/auth"
	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/measure"
)

const mib = 1 << 20

var testInfo = mcp.Info{Name: "test", Version: "1.0.0"}

type empty struct{}

type intsIn struct {
	Ns []int `json:"ns"`
}

type bigIn struct {
	S string `json:"s"`
}

type bigOut struct {
	S string `json:"s"`
}

func spec(name string) mcp.Spec {
	return mcp.Spec{Name: name, Title: name, Description: "a tool RequestHeap measures", ReadOnly: true}
}

// emptyTool returns an empty Out for every call.
func emptyTool[In any](name string) mcp.Tool {
	return mcp.NewTool(spec(name), func(context.Context, In) (empty, error) { return empty{}, nil })
}

// requestHeapTB runs RequestHeap on its own goroutine behind a fakeTB and
// returns its Heap, or the message it failed with.
func requestHeapTB(t *testing.T, tools []mcp.Tool, args []Args) (heap Heap, failure string) {
	t.Helper()
	tb := &fakeTB{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		heap = RequestHeap(tb, testInfo, tools, args)
	}()
	<-done
	return heap, tb.failure
}

// settled fails t unless the hook is cleared and the goroutine count falls
// back to before: RequestHeap leaves nothing running.
func settled(t *testing.T, before int) {
	t.Helper()
	if measure.Current.Load() != nil {
		t.Fatal("measure.Current is set after RequestHeap returned")
	}
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		buf := make([]byte, 1<<20)
		t.Fatalf("%d goroutines after RequestHeap, %d before:\n%s", n, before, buf[:runtime.Stack(buf, true)])
	}
}

func inMiB(n uint64) float64 { return float64(n) / mib }

// The stop's PeakLive band. The design's range (line 1713), 4.17 MiB at
// GOMAXPROCS=1 to 5.32 MiB at 4, is a probe's; /gc/heap/live:bytes at GOGC=1
// carries upward sampling noise, as a sample can land on either side of a
// collection. The factors are this plan's tolerance. Measured through
// RequestHeap: 5.36 MiB typical and up to 7.15 MiB at 4 CPUs, 4.21 to
// 5.87 MiB at GOMAXPROCS=1, and 5.57 to 7.04 MiB beside a go test ./pkg/mcp
// -race load.
const (
	stopLowMiB     = 4.17
	stopHighMiB    = 5.32
	stopLowFactor  = 0.9
	stopHighFactor = 1.5
)

func TestH2Worst(t *testing.T) {
	t.Run("the stop beside the 8-byte element", func(t *testing.T) {
		before := runtime.NumGoroutine()
		// ints first, so a measurement that cannot tell bodies apart names it.
		args := append(Heaviest[intsIn](t, "ints"), Heaviest[stopsIn](t, "stops")...)
		heap := RequestHeap(t, testInfo, []mcp.Tool{emptyTool[intsIn]("ints"), emptyTool[stopsIn]("stops")}, args)
		settled(t, before)
		t.Logf("Worst %s %s %s, PeakLive %.4f MiB (%d B), GoalPeak %.1f MiB, OSPeak %.1f MiB, Baseline %.1f MiB, Bound %.1f MiB",
			heap.Worst.Tool, heap.Worst.Rule, heap.Worst.Path, inMiB(heap.PeakLive), heap.PeakLive, inMiB(heap.GoalPeak), inMiB(heap.OSPeak), inMiB(heap.Baseline), inMiB(heap.Bound()))
		if heap.Worst.Tool != "stops" || heap.Worst.Rule != "values" {
			t.Fatalf("Worst = %s %s, want stops values", heap.Worst.Tool, heap.Worst.Rule)
		}
		if low, high := stopLowMiB*stopLowFactor, stopHighMiB*stopHighFactor; inMiB(heap.PeakLive) < low || inMiB(heap.PeakLive) > high {
			t.Fatalf("PeakLive = %.2f MiB, want %.2f to %.2f MiB", inMiB(heap.PeakLive), low, high)
		}
	})

	t.Run("flags above ids", func(t *testing.T) {
		before := runtime.NumGoroutine()
		// H2 (design 3746-3754) orders these two bodies by figures a probe
		// took with no result at the cap. H3's stand-in gives every Heaviest
		// body that result, which then outweighs either body (ids 2.84-3.59
		// MiB against flags 3.07-3.83 measured), so the two are passed as
		// given, as the probe measured them. The tool's own result is 64 KiB,
		// enough for an answer to hold its place, far under the stand-in.
		tools := []mcp.Tool{mcp.NewTool(spec("ids_flags"), func(context.Context, idsFlagsIn) (bigOut, error) {
			return bigOut{S: strings.Repeat("a", 64<<10)}, nil
		})}
		var ids, flags Args
		for _, a := range Heaviest[idsFlagsIn](t, "ids_flags") {
			a.Rule = "given"
			switch a.Path {
			case "ids":
				ids = a
			case "flags":
				flags = a
			}
		}
		if ids.Path != "ids" || flags.Path != "flags" {
			t.Fatalf("Heaviest built no ids or no flags body")
		}
		both := RequestHeap(t, testInfo, tools, []Args{ids, flags})
		idsAlone := RequestHeap(t, testInfo, tools, []Args{ids})
		flagsAlone := RequestHeap(t, testInfo, tools, []Args{flags})
		settled(t, before)
		t.Logf("both: Worst %s %.3f MiB; flags %.3f MiB, ids %.3f MiB",
			both.Worst.Path, inMiB(both.PeakLive), inMiB(flagsAlone.PeakLive), inMiB(idsAlone.PeakLive))
		if both.Worst.Rule != "given" || both.Worst.Path != "flags" {
			t.Fatalf("Worst = %s %s, want given flags", both.Worst.Rule, both.Worst.Path)
		}
		if flagsAlone.PeakLive <= idsAlone.PeakLive {
			t.Fatalf("flags PeakLive %d is not above ids's %d", flagsAlone.PeakLive, idsAlone.PeakLive)
		}
	})

	t.Run("a body that fails the schema", func(t *testing.T) {
		before := runtime.NumGoroutine()
		args := []Args{{Tool: "ints", Rule: "given", Body: json.RawMessage(`{"ns":"x"}`)}}
		heap, failure := requestHeapTB(t, []mcp.Tool{emptyTool[intsIn]("ints")}, args)
		if want := "mcptest: tool ints given body did not reach the handler: status 200"; failure != want {
			t.Fatalf("failure = %q, want %q", failure, want)
		}
		if !reflect.DeepEqual(heap, Heap{}) {
			t.Fatalf("a failed run returned %+v", heap)
		}
		settled(t, before)
	})
}

// watcher is what the big tool's handler sees: the hook, the most reader
// places held while a handler runs, and a second RequestHeap started from
// inside the first.
type watcher struct {
	mu      sync.Mutex
	hook    *measure.Hook
	most    int
	second  string
	started bool
	t       *testing.T
}

func (this *watcher) tool() mcp.Tool {
	return mcp.NewTool(spec("big"), func(ctx context.Context, in bigIn) (bigOut, error) {
		this.mu.Lock()
		h := measure.Current.Load()
		if this.hook == nil {
			this.hook = h
		}
		if h != nil {
			this.most = max(this.most, h.Readers())
		}
		first := !this.started
		this.started = true
		this.mu.Unlock()
		if first {
			_, failure := requestHeapTB(this.t, []mcp.Tool{emptyTool[intsIn]("ints")}, Heaviest[intsIn](this.t, "ints"))
			this.mu.Lock()
			this.second = failure
			this.mu.Unlock()
		}
		// Over the 256 KiB result cap, so only a stand-in result passes it.
		return bigOut{S: strings.Repeat("a", 300000)}, nil
	})
}

func TestH3FullPlaces(t *testing.T) {
	t.Run("every place full", func(t *testing.T) {
		before := runtime.NumGoroutine()
		w := &watcher{t: t}
		log := &recordingLogger{}
		heaviest := Heaviest[bigIn](t, "big")
		given := Args{Tool: "big", Rule: "given", Body: json.RawMessage(`{"s":"x"}`)}
		heap := requestHeap(t, log, testInfo, []mcp.Tool{w.tool()}, append(heaviest, given))
		settled(t, before)
		t.Logf("Worst %s %s, PeakLive %.4f MiB (%d B), GoalPeak %.1f MiB, OSPeak %.1f MiB, Baseline %.1f MiB",
			heap.Worst.Tool, heap.Worst.Rule, inMiB(heap.PeakLive), heap.PeakLive, inMiB(heap.GoalPeak), inMiB(heap.OSPeak), inMiB(heap.Baseline))

		if w.second != "mcptest: RequestHeap is already running in this process; do not use t.Parallel with it" {
			t.Fatalf("second RequestHeap failed with %q", w.second)
		}
		if w.hook == nil {
			t.Fatal("the handler ran with no hook set")
		}
		// NewHandler registered its reader count: the last of the 32 held
		// handlers runs with the 8 quiet clients' places and all 32 held.
		if w.most != places {
			t.Fatalf("most reader places held while a handler ran = %d, want %d", w.most, places)
		}
		if got := w.hook.Readers(); got != 0 {
			t.Fatalf("Readers after RequestHeap = %d, want 0", got)
		}
		// Enter counts once per call: two bodies alone, then 8 + 32.
		if got := w.hook.Entered(); got != len(heaviest)+1+places {
			t.Fatalf("Entered = %d, want %d", got, len(heaviest)+1+places)
		}
		if heap.Worst.Rule != "string" {
			t.Fatalf("Worst = %+v, want the Heaviest string body", heap.Worst.Rule)
		}
		// Baseline is the memory the process had mapped before the first
		// request, which a run earlier in the same process leaves raised, so
		// OSPeak can equal it.
		if heap.GoalPeak == 0 || heap.OSPeak == 0 || heap.Baseline == 0 || heap.OSPeak < heap.Baseline {
			t.Fatalf("full-places figures not taken: GoalPeak %d, OSPeak %d, Baseline %d", heap.GoalPeak, heap.OSPeak, heap.Baseline)
		}

		// The stand-in replaces the handler's 300,000-byte result before the
		// cap check; a given body keeps the handler's, which the cap refuses.
		outcomes := log.outcomes("tool call")
		want := []string{"ok", "result too large"}
		for range places {
			want = append(want, "ok")
		}
		if strings.Join(outcomes, ",") != strings.Join(want, ",") {
			t.Fatalf("outcomes = %v, want %v", outcomes, want)
		}
	})

	t.Run("places that cannot fill report nothing", func(t *testing.T) {
		before := runtime.NumGoroutine()
		fail := mcp.NewTool(spec("fail"), func(context.Context, bigIn) (empty, error) { return empty{}, errors.New("no") })
		heap, failure := requestHeapTB(t, []mcp.Tool{fail}, []Args{{Tool: "fail", Rule: "given", Body: json.RawMessage(`{"s":"x"}`)}})
		// The 8 quiet clients' answers are errors, too small to stay in their
		// places, so the run fails before the 32 are sent.
		if !strings.HasPrefix(failure, "mcptest: tool fail given body: reader places did not reach 8 (") {
			t.Fatalf("failure = %q", failure)
		}
		if !reflect.DeepEqual(heap, Heap{}) {
			t.Fatalf("a failed run returned %+v", heap)
		}
		settled(t, before)
	})
}

// One of the 32 reading clients never reaches the handler: a quiet client's
// call fails once its request is cut, holding its slot till then, and each of
// the 32 holds its own till its cut and then succeeds, so the last finds the
// 32 slots taken and is answered busy. The 31 others wait in the hold, which
// cannot fill. The run must still fail in bounded time, with the held
// handlers released and nothing left running.
func TestH3StuckHoldFailsInTime(t *testing.T) {
	before := runtime.NumGoroutine()
	var blocked atomic.Bool
	stuck := mcp.NewTool(spec("stuck"), func(ctx context.Context, in bigIn) (empty, error) {
		h := measure.Current.Load()
		id, _ := auth.FromContext(ctx)
		switch {
		case h == nil:
		case id.Subject == "s5" && blocked.CompareAndSwap(false, true):
			<-ctx.Done()
			return empty{}, ctx.Err()
		case id.Subject >= "s1" && id.Subject <= "s4" && h.Entered() > 1:
			<-ctx.Done()
		}
		return empty{}, nil
	})
	began := time.Now()
	heap, failure := requestHeapTB(t, []mcp.Tool{stuck}, Heaviest[bigIn](t, "stuck"))
	took := time.Since(began)
	t.Logf("failed after %v: %s", took, failure)
	if !strings.HasPrefix(failure, "mcptest: tool stuck string body: reader places did not reach 40 (") {
		t.Fatalf("failure = %q", failure)
	}
	if limit := waitLimit + clientLimit; took > limit {
		t.Fatalf("the run took %v, over %v", took, limit)
	}
	if !reflect.DeepEqual(heap, Heap{}) {
		t.Fatalf("a failed run returned %+v", heap)
	}
	settled(t, before)
}

// Every place is held, but one of the 32 calls fails instead of returning a
// result: it keeps its place until all 32 are in and the count has been read,
// then errors. The 31 others wait in the hold, which cannot fill. The run must
// fail, not report figures, in bounded time and with nothing left running.
func TestH3LateAnswerFails(t *testing.T) {
	before := runtime.NumGoroutine()
	var failed atomic.Bool
	// Entered by then: one call alone, the 8 quiet clients, and the 32.
	const allIn = 1 + 8 + 32
	late := mcp.NewTool(spec("late"), func(ctx context.Context, in bigIn) (empty, error) {
		h := measure.Current.Load()
		id, _ := auth.FromContext(ctx)
		if h == nil || id.Subject < "s1" || id.Subject > "s4" || h.Entered() < 2 || !failed.CompareAndSwap(false, true) {
			return empty{}, nil
		}
		for deadline := time.Now().Add(waitLimit); h.Entered() < allIn && time.Now().Before(deadline); {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(time.Second)
		return empty{}, errors.New("late")
	})
	began := time.Now()
	heap, failure := requestHeapTB(t, []mcp.Tool{late}, Heaviest[bigIn](t, "late"))
	took := time.Since(began)
	t.Logf("failed after %v: %s", took, failure)
	if want := "mcptest: tool late string body: with every place held, the 32 held calls did not all return a result within 10s"; failure != want {
		t.Fatalf("failure = %q, want %q", failure, want)
	}
	if limit := waitLimit + clientLimit; took > limit {
		t.Fatalf("the run took %v, over %v", took, limit)
	}
	if !reflect.DeepEqual(heap, Heap{}) {
		t.Fatalf("a failed run returned %+v", heap)
	}
	settled(t, before)
}

func TestH3Bound(t *testing.T) {
	if got := (Heap{PeakLive: 3, Baseline: 5}).Bound(); got != 2*40*3+5 {
		t.Fatalf("Bound = %d, want 245", got)
	}
}
