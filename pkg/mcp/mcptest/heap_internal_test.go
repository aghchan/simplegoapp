package mcptest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"weak"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/aghchan/simplegoapp/pkg/mcp/internal/measure"
)

// recordingLogger keeps each line's message and outcome, nothing else.
type recordingLogger struct {
	mu    sync.Mutex
	lines [][2]string
}

func (this *recordingLogger) record(msg string, kvs []interface{}) {
	outcome := ""
	for i := 0; i+1 < len(kvs); i += 2 {
		if kvs[i] == "outcome" {
			outcome = fmt.Sprint(kvs[i+1])
		}
	}
	this.mu.Lock()
	defer this.mu.Unlock()
	this.lines = append(this.lines, [2]string{msg, outcome})
}

func (this *recordingLogger) Info(msg string, kvs ...interface{})  { this.record(msg, kvs) }
func (this *recordingLogger) Warn(msg string, kvs ...interface{})  { this.record(msg, kvs) }
func (this *recordingLogger) Error(msg string, kvs ...interface{}) { this.record(msg, kvs) }
func (this *recordingLogger) Fatal(msg string, kvs ...interface{}) { this.record(msg, kvs) }

// outcomes are the outcomes of the lines with msg, in order.
func (this *recordingLogger) outcomes(msg string) []string {
	this.mu.Lock()
	defer this.mu.Unlock()
	var out []string
	for _, l := range this.lines {
		if l[0] == msg {
			out = append(out, l[1])
		}
	}
	return out
}

func TestH3RequestHeapUsesLogger(t *testing.T) {
	const n = 3
	body := Heaviest[intsIn](t, "ints")[0]
	log := &recordingLogger{}
	requestHeap(t, log, testInfo, []mcp.Tool{emptyTool[intsIn]("ints")}, []Args{body, body, body})
	if got := len(log.outcomes("tool call")); got < n {
		t.Fatalf("%d tool call lines for %d calls", got, n)
	}
}

// appending keeps every argument it is given.
type appending struct{ kept []interface{} }

func (this *appending) Info(msg string, kvs ...interface{})  { this.kept = append(this.kept, kvs...) }
func (this *appending) Warn(msg string, kvs ...interface{})  { this.kept = append(this.kept, kvs...) }
func (this *appending) Error(msg string, kvs ...interface{}) { this.kept = append(this.kept, kvs...) }
func (this *appending) Fatal(msg string, kvs ...interface{}) { this.kept = append(this.kept, kvs...) }

var methods = map[string]func(logger.Logger, ...interface{}){
	"Info":  func(l logger.Logger, kvs ...interface{}) { l.Info("m", kvs...) },
	"Warn":  func(l logger.Logger, kvs ...interface{}) { l.Warn("m", kvs...) },
	"Error": func(l logger.Logger, kvs ...interface{}) { l.Error("m", kvs...) },
	"Fatal": func(l logger.Logger, kvs ...interface{}) { l.Fatal("m", kvs...) },
}

// logged passes a fresh value to method on l and returns a weak pointer to
// it, keeping no reference of its own.
func logged(l logger.Logger, method func(logger.Logger, ...interface{})) weak.Pointer[[64]byte] {
	v := new([64]byte)
	method(l, "k", v)
	return weak.Make(v)
}

func TestH3DiscardKeepsNothing(t *testing.T) {
	for name, method := range methods {
		w := logged(discard{}, method)
		runtime.GC()
		if w.Value() != nil {
			t.Fatalf("discard.%s kept its argument", name)
		}

		keeper := &appending{}
		w = logged(keeper, method)
		runtime.GC()
		if w.Value() == nil {
			t.Fatalf("appending.%s lost its argument: the weak check proves nothing", name)
		}
		runtime.KeepAlive(keeper)
	}
}

// TestH3FullPlacesGate holds the full-places filter: nothing is kept until
// all 32 handlers are entered and 40 places are held, the reading clients
// wait until it decides, and once seen it stays seen.
func TestH3FullPlacesGate(t *testing.T) {
	var readers atomic.Int64
	hook := &measure.Hook{}
	hook.SetReaders(func() int { return int(readers.Load()) })
	full := newFullPlaces(hook, 3, time.Now().Add(time.Hour))
	open := func() bool {
		select {
		case <-full.read:
			return false
		default:
			return true
		}
	}

	readers.Store(40)
	hook.Enter()
	hook.Enter()
	s := full.sample(metricsSource(goalBytes, osTotal))
	time.Sleep(20 * time.Millisecond)
	if peaks, all := s.stop(); peaks[0] != 0 || peaks[1] != 0 || all[0] == 0 {
		t.Fatalf("figures kept before every handler was entered: %v (every read: %v)", peaks, all)
	}
	if full.held() || !open() {
		t.Fatal("with 2 of 3 entered: held, or the clients may read")
	}

	hook.Enter()
	readers.Store(39)
	if full.held() || open() {
		t.Fatal("all entered with 39 places: held, or the clients still wait")
	}
	readers.Store(40)
	if !full.held() {
		t.Fatal("40 places not seen held")
	}
	readers.Store(0)
	if !full.held() {
		t.Fatal("seen held, then not")
	}
	s = full.sample(metricsSource(goalBytes, osTotal))
	if peaks, _ := s.stop(); peaks[0] == 0 || peaks[1] == 0 {
		t.Fatalf("figures not kept once held: %v", peaks)
	}

	late := newFullPlaces(&measure.Hook{}, 1, time.Now().Add(-time.Second))
	if late.held() {
		t.Fatal("held with nothing entered")
	}
	select {
	case <-late.read:
	default:
		t.Fatal("past its deadline, the clients still wait")
	}
}

// TestH3FullPlacesKeepsAfter40 drives the full-places sampler with a source
// that reads high while fewer than 40 places are held and low from then on:
// the peak it reports is the low one, the high one only among every read.
func TestH3FullPlacesKeepsAfter40(t *testing.T) {
	const high, low = 900, 100
	var readers atomic.Int64
	hook := &measure.Hook{}
	hook.SetReaders(func() int { return int(readers.Load()) })
	hook.Enter()
	full := newFullPlaces(hook, 1, time.Now().Add(time.Hour))
	values := make([]uint64, 1)
	source := func() []uint64 {
		values[0] = high
		if readers.Load() == places {
			values[0] = low
		}
		return values
	}

	readers.Store(places - 1)
	s := full.sample(source)
	time.Sleep(20 * time.Millisecond)
	readers.Store(places)
	time.Sleep(20 * time.Millisecond)
	kept, all := s.stop()
	if kept[0] != low || all[0] != high {
		t.Fatalf("kept peak %d, every read %d; want %d and %d", kept[0], all[0], low, high)
	}
}

const firstInProcess = "MCPTEST_FIRST_IN_PROCESS"

// riseShare is, in tenths, the share of a figure's measured rise its
// full-places peak must carry.
const riseShare = 9

// TestH3FullPlacesFigures checks the full-places figures against what the
// process held just before the 32 were sent. It runs in a process of its own,
// where its RequestHeap is the first, so the memory from the OS has room to
// rise.
func TestH3FullPlacesFigures(t *testing.T) {
	if os.Getenv(firstInProcess) == "" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestH3FullPlacesFigures$", "-test.count=1", "-test.v", "-test.timeout=5m")
		cmd.Env = append(os.Environ(), firstInProcess+"=1")
		out, err := cmd.CombinedOutput()
		t.Logf("in its own process:\n%s", out)
		if err != nil {
			t.Fatalf("in its own process: %v", err)
		}
		return
	}
	heap, s := measured(t, []mcp.Tool{emptyTool[bigIn]("big")}, Heaviest[bigIn](t, "big"))
	after := readMetrics(osTotal)[0]
	goal, total := s.before[0], s.before[1]
	t.Logf("before the 32: goal %d, total %d; GoalPeak %d (every read %d), OSPeak %d (every read %d), total after %d, Baseline %d",
		goal, total, heap.GoalPeak, s.unfiltered[0], heap.OSPeak, s.unfiltered[1], after, heap.Baseline)
	if s.released != 0 {
		t.Fatalf("a healthy run sent %d release calls", s.released)
	}
	// The 40 answers, at least 256 KiB each, are live together once every
	// place is held, so the goal rises by at least their size.
	if low := goal + places*256<<10; heap.GoalPeak < low || heap.GoalPeak > s.unfiltered[0] {
		t.Fatalf("GoalPeak %d, want from %d (the goal before the 32 and 40 answers) to %d (the peak over every read)", heap.GoalPeak, low, s.unfiltered[0])
	}
	// The memory from the OS never falls.
	if heap.OSPeak <= total || heap.OSPeak > after || total < heap.Baseline {
		t.Fatalf("OSPeak %d, want above the %d taken before the 32 (itself at least Baseline %d) and at most the %d after", heap.OSPeak, total, heap.Baseline, after)
	}
	// The peaks come after the 40 are held, so each figure carries nearly all
	// of the rise measured in this run: 0.9 of it leaves a tenth for a peak
	// reached before the count read 40, while a fixed figure cannot follow a
	// rise that moves about 18% between runs.
	if low := goal + riseShare*(s.unfiltered[0]-goal)/10; heap.GoalPeak < low {
		t.Fatalf("GoalPeak %d, want at least %d, 0.9 of the rise from %d to %d", heap.GoalPeak, low, goal, s.unfiltered[0])
	}
	if low := total + riseShare*(after-total)/10; heap.OSPeak < low {
		t.Fatalf("OSPeak %d, want at least %d, 0.9 of the rise from %d to %d", heap.OSPeak, low, total, after)
	}
}

// measured runs requestHeap's flow on a session the test keeps, so it can
// read what the session saw.
func measured(t *testing.T, tools []mcp.Tool, args []Args) (Heap, *session) {
	t.Helper()
	hook := &measure.Hook{}
	if !measure.Current.CompareAndSwap(nil, hook) {
		t.Fatal("measure.Current already set")
	}
	s := &session{t: t, hook: hook, gcPercent: -2}
	defer s.close()
	return s.measure(discard{}, testInfo, tools, args), s
}

// TestH3SlowHealthyRunReleasesNothing: handlers that take their time but all
// return a result are a healthy run. It succeeds, and no release call is sent.
func TestH3SlowHealthyRunReleasesNothing(t *testing.T) {
	slow := mcp.NewTool(spec("slow"), func(ctx context.Context, in bigIn) (empty, error) {
		if h := measure.Current.Load(); h != nil && h.Entered() > 1+placesPerOwner {
			time.Sleep(2 * time.Second)
		}
		return empty{}, nil
	})
	heap, s := measured(t, []mcp.Tool{slow}, Heaviest[bigIn](t, "slow"))
	if s.released != 0 || heap.GoalPeak == 0 {
		t.Fatalf("released %d, GoalPeak %d", s.released, heap.GoalPeak)
	}
}
