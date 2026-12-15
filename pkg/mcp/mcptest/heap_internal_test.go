package mcptest

import (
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
	s := full.sample(goalBytes, osTotal)
	time.Sleep(20 * time.Millisecond)
	if peaks := s.stop(); peaks[0] != 0 || peaks[1] != 0 {
		t.Fatalf("figures kept before every handler was entered: %v", peaks)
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
	s = full.sample(goalBytes, osTotal)
	if peaks := s.stop(); peaks[0] == 0 || peaks[1] == 0 {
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

const firstInProcess = "MCPTEST_FIRST_IN_PROCESS"

// TestH3FullPlacesFigures checks the full-places figures against what the
// process held just before the 32 were sent. It runs in a process of its own,
// where its RequestHeap is the first, so the memory from the OS has room to
// rise.
func TestH3FullPlacesFigures(t *testing.T) {
	if os.Getenv(firstInProcess) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestH3FullPlacesFigures$", "-test.count=1", "-test.v")
		cmd.Env = append(os.Environ(), firstInProcess+"=1")
		out, err := cmd.CombinedOutput()
		t.Logf("in its own process:\n%s", out)
		if err != nil {
			t.Fatalf("in its own process: %v", err)
		}
		return
	}
	hook := &measure.Hook{}
	if !measure.Current.CompareAndSwap(nil, hook) {
		t.Fatal("measure.Current already set")
	}
	s := &session{t: t, hook: hook, gcPercent: -2}
	heap := func() Heap {
		defer s.close()
		return s.measure(discard{}, testInfo, []mcp.Tool{emptyTool[bigIn]("big")}, Heaviest[bigIn](t, "big"))
	}()
	goal, total := s.before[0], s.before[1]
	t.Logf("before the 32: goal %d, total %d; GoalPeak %d, OSPeak %d, Baseline %d", goal, total, heap.GoalPeak, heap.OSPeak, heap.Baseline)
	if heap.GoalPeak <= goal || heap.GoalPeak > 1<<30 {
		t.Fatalf("GoalPeak %d, want above the %d goal before the 32 and under 1 GiB", heap.GoalPeak, goal)
	}
	if heap.OSPeak <= total || total < heap.Baseline {
		t.Fatalf("OSPeak %d, want above the %d taken before the 32, itself at least Baseline %d", heap.OSPeak, total, heap.Baseline)
	}
}
