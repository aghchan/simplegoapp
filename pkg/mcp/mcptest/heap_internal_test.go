package mcptest

import (
	"fmt"
	"runtime"
	"sync"
	"testing"
	"weak"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/mcp"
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
