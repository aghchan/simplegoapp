package mcp_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/mcp"
	"github.com/aghchan/simplegoapp/pkg/mcp/mcptest"
)

const mib = 1 << 20

// heapMeasured keeps B2 to one RequestHeap per process, whatever b.N:
// Baseline, and so Bound, mean something only for the first.
var heapMeasured bool

// BenchmarkRequestHeap is B2, the memory budget's reviewer-read gate: one
// mcptest.RequestHeap over the framework's shapes as given bodies, its
// figures in MiB, the resident set as evidence, and the three comparisons.
// Run it alone (-run '^$' -benchtime 1x) on a quiet machine.
func BenchmarkRequestHeap(b *testing.B) {
	if heapMeasured {
		b.Skip("B2 runs one RequestHeap per process: Baseline, and so Bound, mean something only for the first")
	}
	heapMeasured = true
	mcp.CheckShapes(b)

	var args []mcptest.Args
	for _, s := range mcp.ShapeBodies() {
		args = append(args, mcptest.Args{Tool: s.Tool, Rule: "given", Body: json.RawMessage(s.Args)})
	}
	heap := mcptest.RequestHeap(b, mcp.Info{Name: "b2", Version: "1.0.0"}, mcp.ShapeTools(), args)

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

	compare := func(what string, got, bound float64) {
		verdict := "PASS"
		if got > bound {
			verdict = "FAIL"
		}
		b.Logf("%s  %s: %.3f MiB against %.3f MiB", verdict, what, got/mib, bound/mib)
		if verdict == "FAIL" {
			b.Fail()
		}
	}
	compare("PeakLive ≤ 3.82 MiB", float64(heap.PeakLive), 3.82*mib)
	compare("GoalPeak ≤ 305.6 MiB + Baseline", float64(heap.GoalPeak), 305.6*mib+float64(heap.Baseline))
	compare("Bound() ≤ 400 MiB", float64(heap.Bound()), 400*mib)
}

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
