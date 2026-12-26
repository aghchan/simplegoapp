package mcp_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/aghchan/simplegoapp/pkg/mcp/mcptest"
	"github.com/aghchan/simplegoapp/pkg/webapp"
)

const mib = 1 << 20

// heapMeasured keeps B2 and M1 to one RequestHeap per process between them,
// whatever b.N: Baseline, and so Bound, mean something only for the first.
var heapMeasured bool

// shapesHeap is one mcptest.RequestHeap over the framework's shapes as given
// bodies, run after load, whose allocations Baseline then holds.
func shapesHeap(b *testing.B, load func()) mcptest.Heap {
	b.Helper()
	if heapMeasured {
		b.Skip("one RequestHeap per process: Baseline, and so Bound, mean something only for the first")
	}
	heapMeasured = true
	mcp.CheckShapes(b)
	load()

	var args []mcptest.Args
	for _, s := range mcp.ShapeBodies() {
		args = append(args, mcptest.Args{Tool: s.Tool, Rule: "given", Body: json.RawMessage(s.Args)})
	}
	return mcptest.RequestHeap(b, mcp.Info{Name: "b2", Version: "1.0.0"}, mcp.ShapeTools(), args)
}

// compareMiB logs got against bound, both in bytes, and fails b when it is over.
func compareMiB(b *testing.B, what string, got, bound float64) {
	b.Helper()
	verdict := "PASS"
	if got > bound {
		verdict = "FAIL"
		b.Fail()
	}
	b.Logf("%s  %s: %.3f MiB against %.3f MiB", verdict, what, got/mib, bound/mib)
}

// BenchmarkRequestHeap is B2, the memory budget's reviewer-read gate: one
// mcptest.RequestHeap over the framework's shapes as given bodies, its
// figures in MiB, the resident set as evidence, and the three comparisons.
// Run it alone (-run '^$' -benchtime 1x) on a quiet machine.
func BenchmarkRequestHeap(b *testing.B) {
	heap := shapesHeap(b, func() {})

	// go test keeps the first 9 lines of a benchmark's log, so this is 9.
	b.Logf("shapes both, result, values (8,191 values into a slice of 8-byte elements, a pointer to an int: ~8 bytes of decoded In per value), args, all given; Worst %s (%s)",
		heap.Worst.Tool, heap.Worst.Rule)
	b.Logf("PeakLive:  %.3f MiB (%d bytes; one request, GOGC=1, /gc/heap/live:bytes); 40 x PeakLive %.1f MiB, reported, not compared",
		float64(heap.PeakLive)/mib, heap.PeakLive, 40*float64(heap.PeakLive)/mib)
	b.Logf("GoalPeak:  %.1f MiB (every place full, /gc/heap/goal:bytes)", float64(heap.GoalPeak)/mib)
	b.Logf("OSPeak:    %.1f MiB (every place full, /memory/classes/total:bytes; evidence); Baseline %.1f MiB (/memory/classes/total:bytes before the first request)",
		float64(heap.OSPeak)/mib, float64(heap.Baseline)/mib)
	b.Logf("Bound():   %.1f MiB (2 x 40 x PeakLive + Baseline)", float64(heap.Bound())/mib)
	b.Logf("%s", vmHWM())

	compareMiB(b, "PeakLive ≤ 3.82 MiB", float64(heap.PeakLive), 3.82*mib)
	compareMiB(b, "GoalPeak ≤ 305.6 MiB + Baseline", float64(heap.GoalPeak), 305.6*mib+float64(heap.Baseline))
	compareMiB(b, "Bound() ≤ 400 MiB", float64(heap.Bound()), 400*mib)
}

// BenchmarkHeapWithExport is M1, read by the reviewer as B2 is: B2's
// measurement in a process that holds a web export of 32 MiB, app.WebApp's cap.
// Baseline holds the export once, and the heap goal counts live bytes twice, so
// Bound takes its bytes once more. Run it alone, as B2.
func BenchmarkHeapWithExport(b *testing.B) {
	const export = 32 * mib
	var h http.Handler
	heap := shapesHeap(b, func() {
		// Files on disk: an export held in memory here would count twice.
		dir := b.TempDir()
		index := []byte("<!doctype html><title>M1</title>")
		if err := os.WriteFile(filepath.Join(dir, "index.html"), index, 0o600); err != nil {
			b.Fatal(err)
		}
		app := filepath.Join(dir, "app.js")
		if err := os.WriteFile(app, nil, 0o600); err != nil {
			b.Fatal(err)
		}
		if err := os.Truncate(app, export-int64(len(index))); err != nil {
			b.Fatal(err)
		}
		h = webapp.New(os.DirFS(dir), false, quietLogger{})
	})
	runtime.KeepAlive(h)

	b.Logf("PeakLive:  %.3f MiB (one request, GOGC=1)", float64(heap.PeakLive)/mib)
	b.Logf("GoalPeak:  %.1f MiB (every place full)", float64(heap.GoalPeak)/mib)
	b.Logf("Baseline:  %.1f MiB (the 32 MiB export in it)", float64(heap.Baseline)/mib)
	b.Logf("Bound():   %.1f MiB (2 x 40 x PeakLive + Baseline)", float64(heap.Bound())/mib)
	b.Logf("%s", vmHWM())
	compareMiB(b, "GoalPeak ≤ 400 MiB", float64(heap.GoalPeak), 400*mib)
	compareMiB(b, "Bound() + the export ≤ 400 MiB", float64(heap.Bound())+export, 400*mib)
}

type quietLogger struct{}

func (quietLogger) Info(string, ...interface{})  {}
func (quietLogger) Warn(string, ...interface{})  {}
func (quietLogger) Error(string, ...interface{}) {}
func (quietLogger) Fatal(string, ...interface{}) {}

// vmHWM is the peak resident set from /proc/self/status, or why it is
// missing.
func vmHWM() string {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return "VmHWM unavailable: no /proc/self/status"
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		if rest, ok := strings.CutPrefix(lines.Text(), "VmHWM:"); ok {
			kb, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 64)
			if err != nil {
				return "VmHWM unavailable: " + strings.TrimSpace(rest)
			}
			return fmt.Sprintf("VmHWM:     %.1f MiB (peak resident set, /proc/self/status; evidence)", kb/1024)
		}
	}
	return "VmHWM unavailable: no VmHWM line in /proc/self/status"
}
