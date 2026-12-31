package app

import (
	"errors"
	"fmt"
	nethttp "net/http"
	"os"
	"runtime"
	"runtime/metrics"
	"strings"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

// The most the live heap may grow, in MiB. The design's sum for a 512 MiB host
// rests on both, so a build over one has something to find, not a bound to
// raise.
const (
	floodBound  = 44
	placesBound = 92
)

// defaultConnections and defaultPlaces are limit_connections and
// limit_in_flight when no key is set.
const (
	defaultConnections = 128
	defaultPlaces      = 20
)

const figureMark = "figure: "

// figure prints one measured line for the parent to log.
func figure(format string, args ...any) { fmt.Printf(figureMark+format+"\n", args...) }

// inChild reports whether this is the child that measures. In the parent it
// runs that child, since what an earlier test still holds lowers the growth
// that is read, and logs its figures.
func inChild(t *testing.T, id string) bool {
	t.Helper()
	if os.Getenv(childVar) != "" {
		return true
	}
	out, err := child(t, id).CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		if text, ok := strings.CutPrefix(line, figureMark); ok {
			t.Log(text)
		}
	}
	if err != nil {
		t.Errorf("the child ended with %v:\n%s", err, out)
	}
	return false
}

// liveHeap is what the heap holds that is still in use, in MiB. The second
// collection empties the pools, which keep what they hold through the first.
func liveHeap() float64 {
	runtime.GC()
	runtime.GC()
	sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(sample)
	return float64(sample[0].Value.Uint64()) / (1 << 20)
}

func TestLimitsF1HeaderFlood(t *testing.T) {
	if !inChild(t, "F1") {
		return
	}
	app, _ := newLimitsApp(t, limitsOptions{})
	addr := startApp(t, app)
	lines := strings.Builder{}
	lines.WriteString("GET /health HTTP/1.1\r\nHost: a\r\n")
	for i := 100; lines.Len() < 20400; i++ {
		fmt.Fprintf(&lines, "%x:\r\n", i)
	}
	if lines.Len() != 20401 {
		t.Fatalf("the headers are %d bytes, want 20,401", lines.Len())
	}

	before := liveHeap()
	var flood []client
	for range defaultConnections {
		conn := connect(t, addr)
		conn.send(t, lines.String())
		flood = append(flood, conn)
	}
	health := connect(t, addr)
	health.get(t, "/health")
	sent := time.Now()
	answered := make(chan time.Duration, 1)
	go func() {
		health.in.Peek(1)
		answered <- time.Since(sent)
	}()

	// Nothing outside the server says when it has read every line, so the most
	// that any reading finds until the flood has timed out is the figure.
	most, wait := 0.0, time.Duration(0)
	for wait == 0 {
		most = max(most, liveHeap()-before)
		select {
		case wait = <-answered:
		case <-time.After(50 * time.Millisecond):
			if time.Since(sent) > 7*time.Second {
				t.Fatal("GET /health was not answered within 7 s")
			}
		}
	}
	health.want200(t, time.Second, "GET /health sent during the flood")
	flood[0].wantSilence(t, time.Second, "the flood's first connection, once GET /health is answered")
	if wait > 7*time.Second {
		t.Errorf("GET /health waited %s, want 7 s or less", wait)
	}
	figure("F1: %d connections of unfinished headers hold %.1f MiB (bound %d); GET /health waited %.1f s",
		defaultConnections, most, floodBound, wait.Seconds())
	if most > floodBound {
		t.Errorf("live heap grew by %.1f MiB, want %d or less", most, floodBound)
	}
	if input := float64(defaultConnections*lines.Len()) / (1 << 20); most < input {
		t.Errorf("live heap grew by %.1f MiB, under the %.1f sent: the headers were not held", most, input)
	}
}

// placesGrowth is by how many MiB the live heap grows while every place holds
// a POST of body to path, which must call held.wait. The requests come from
// three addresses, since one may hold 8 places.
func placesGrowth(t *testing.T, held *holdRoutes, opts limitsOptions, path, contentType, body string) float64 {
	t.Helper()
	defer held.release()
	opts.limits = headerNamed
	app, _ := newLimitsApp(t, opts)
	addresses := apartAddresses(t, app, 3)
	addr := startApp(t, app)

	before := liveHeap()
	for i := range defaultPlaces {
		connect(t, addr).send(t, fmt.Sprintf(
			"POST %s HTTP/1.1\r\nHost: x\r\n%s: %s\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n%s",
			path, addressHeader, addresses[i/8], contentType, len(body), body))
	}
	late := time.After(30 * time.Second)
	for i := range defaultPlaces {
		select {
		case <-held.entered:
		case <-late:
			t.Fatalf("%d requests are held, want %d", i, defaultPlaces)
		}
	}
	grown := liveHeap() - before
	if n := held.returned.Load(); n != 0 {
		t.Fatalf("%d handlers had returned when the heap was read", n)
	}
	return grown
}

// heldWriter passes a write of nearly 1 MiB on, which fills the framework's
// buffer, and then holds the writer inside it with its own copy in use.
type heldWriter struct {
	nethttp.ResponseWriter
	t    *testing.T
	held *holdRoutes
}

func (this heldWriter) Write(b []byte) (int, error) {
	n, err := this.ResponseWriter.Write(b)
	if err != nil || len(b) < 1040000 || len(b) > 1<<20 {
		this.t.Errorf("a write of %d bytes, error %v; want 1,040,000 to 1,048,576 and none", len(b), err)
	}
	this.held.wait()
	runtime.KeepAlive(b)
	return n, err
}

// wide is an app's struct of 128 bytes.
type wide struct{ A, B, C, D, E, F, G, H string }

// distinctRows are 26,880 rows of two strings that no other row or request
// has. Each encodes to 38 bytes.
func distinctRows(request int) []struct{ A, B string } {
	rows := make([]struct{ A, B string }, 26880)
	for i := range rows {
		rows[i].A = fmt.Sprintf("a%03d-%06d", request, i)
		rows[i].B = fmt.Sprintf("b%03d-%07d", request, i)
	}
	return rows
}

// fullGrowth is placesGrowth for what the design counts for a place: a decoded
// hostile body, the rows of a 1 MiB answer, their encoding and the buffer.
func fullGrowth(t *testing.T) float64 {
	t.Helper()
	held := newHoldRoutes()
	c := pkghttp.Controller{}
	requests := make(chan int, defaultPlaces)
	for i := range defaultPlaces {
		requests <- i
	}
	route := specMount(func(r *Router) {
		r.HandleFunc("/v1/full", func(w nethttp.ResponseWriter, r *nethttp.Request) {
			var body []wide
			if err := c.Bind(r, &body); err != nil || len(body) != 5461 {
				t.Errorf("bound %d elements, error %v; want 5,461 and none", len(body), err)
				return
			}
			rows := distinctRows(<-requests)
			c.Respond(heldWriter{w, t, held}, r, 200, rows)
			runtime.KeepAlive(rows)
			runtime.KeepAlive(body)
		})
	})
	body := "[" + strings.Repeat("{},", 5460) + "{}]"
	if len(body) != 16384 {
		t.Fatalf("the body is %d bytes, want 16,384", len(body))
	}
	return placesGrowth(t, held, limitsOptions{routes: []interface{}{route}}, "/v1/full", "application/json", body)
}

func TestLimitsF2FullPlaces(t *testing.T) {
	if !inChild(t, "F2") {
		return
	}
	grown := fullGrowth(t)
	figure("F2: %d full places hold %.1f MiB (bound %d), %.2f each", defaultPlaces, grown, placesBound, grown/defaultPlaces)
	if grown > placesBound {
		t.Errorf("live heap grew by %.1f MiB, want %d or less", grown, placesBound)
	}
}

func TestLimitsF2Rejected(t *testing.T) {
	if !inChild(t, "F2-rejected") {
		return
	}
	held := newHoldRoutes()
	c := pkghttp.Controller{}
	route := specMount(func(r *Router) {
		r.HandleFunc("/v1/rejected", func(w nethttp.ResponseWriter, r *nethttp.Request) {
			var body []wide
			err := c.Bind(r, &body)
			var refused *apierror.Error
			if !errors.As(err, &refused) || refused.Status != 400 || len(body) == 0 {
				t.Errorf("bound %d elements, error %v; want some and the 400", len(body), err)
				return
			}
			c.Problem(w, r, err)
			held.wait()
			runtime.KeepAlive(body)
		})
	})
	body := "[" + strings.Repeat("0,", 8190) + "0] "
	if len(body) != 16384 {
		t.Fatalf("the body is %d bytes, want 16,384", len(body))
	}
	// First, so that nothing the full places leave can lower it.
	rejected := placesGrowth(t, held, limitsOptions{routes: []interface{}{route}}, "/v1/rejected", "application/json", body)
	full := fullGrowth(t)
	figure("F2: %d places with a rejected body hold %.1f MiB, %.2f each, beside %.1f for full ones",
		defaultPlaces, rejected, rejected/defaultPlaces, full)
	if rejected >= full {
		t.Errorf("rejected bodies hold %.1f MiB, want less than the %.1f of full places", rejected, full)
	}
}

// heldForm is what formPage needs: where to hold, and the text of its page,
// which every request shares so that the figure has none of the app's data.
type heldForm struct {
	*holdRoutes
	t    *testing.T
	text string
}

type formPage struct {
	pkghttp.Controller
	Form *heldForm
}

func (this formPage) GET(pkghttp.ResponseWriter, *pkghttp.Request) {}

func (this formPage) POST(w pkghttp.ResponseWriter, r *pkghttp.Request) {
	this.RenderPage(heldWriter{w, this.Form.t, this.Form.holdRoutes}, r, 200, invitePageTmpl, this.Form.text)
	if n := len(r.PostForm); n != maxPageBody/3 {
		this.Form.t.Errorf("the form has %d keys, want %d", n, maxPageBody/3)
	}
	runtime.KeepAlive(r.PostForm)
}

// distinctKeys is a form of 64 KiB with as many different keys as fit: each is
// two bytes, of those that stand for themselves.
func distinctKeys() string {
	var plain []byte
	for b := byte(1); b < 255; b++ {
		if !strings.ContainsRune("%&+;=", rune(b)) {
			plain = append(plain, b)
		}
	}
	form := make([]byte, 0, maxPageBody)
	for _, a := range plain {
		for _, b := range plain {
			if len(form)+3 > maxPageBody {
				return string(form)
			}
			form = append(form, a, b, '&')
		}
	}
	return string(form)
}

func TestLimitsF2Pages(t *testing.T) {
	if !inChild(t, "F2-pages") {
		return
	}
	held := newHoldRoutes()
	form := &heldForm{held, t, strings.Repeat("a", 1048000)}
	grown := placesGrowth(t, held, limitsOptions{
		routes:   []interface{}{Page("/form", &formPage{})},
		services: []interface{}{func() *heldForm { return form }},
	}, "/form", formType, distinctKeys())
	figure("F2: %d page forms, each writing its page, hold %.1f MiB, %.2f each, without the page's data (no bound)",
		defaultPlaces, grown, grown/defaultPlaces)
}

func TestLimitsF3IdleFlood(t *testing.T) {
	if !inChild(t, "F3") {
		return
	}
	app, _ := newLimitsApp(t, limitsOptions{limits: "  idle_seconds: 2\n"})
	addr := startApp(t, app)
	before := liveHeap()
	var idle []client
	for range defaultConnections {
		conn := connect(t, addr)
		conn.get(t, "/health")
		idle = append(idle, conn)
	}
	for i, conn := range idle {
		conn.want200(t, 10*time.Second, fmt.Sprintf("connection %d", i+1))
	}

	last := connect(t, addr)
	last.get(t, "/health")
	sent := time.Now()
	grown := liveHeap() - before
	last.want200(t, time.Until(sent.Add(4*time.Second)), "GET /health sent during the flood")
	waited := time.Since(sent)
	idle[0].wantSilence(t, time.Second, "the first idle connection, once GET /health is answered")
	figure("F3: %d idle connections hold %.1f MiB; GET /health waited %.1f s",
		defaultConnections, grown, waited.Seconds())
}
