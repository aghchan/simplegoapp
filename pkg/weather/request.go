package weather

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// maxBodyBytes is the most of one response that is read: 256 KiB.
const maxBodyBytes = 262144

// call is what the requests of one FindPlace or Days call share: a context
// the first failure cancels, and that failure. err and status are read only
// after every request of the call has returned.
type call struct {
	ctx     context.Context
	cancel  context.CancelFunc
	started time.Time

	once   sync.Once
	err    error
	status int
}

// newCall returns a call on a cancellable child of the caller's ctx. The
// caller of newCall calls cancel when the call's requests have returned.
func newCall(ctx context.Context) *call {
	child, cancel := context.WithCancel(ctx)

	return &call{ctx: child, cancel: cancel, started: time.Now()}
}

// fail records the call's first failure, with the HTTP status that came with
// it or 0 when none arrived, and cancels the call's other requests. Later
// calls do nothing.
func (this *call) fail(err error, status int) {
	this.once.Do(func() {
		this.err = err
		this.status = status
		this.cancel()
	})
}

// log writes the one line of a call whose requests have all returned: its kind
// (find_place or days), the number of dates asked for when there are any, how
// long it took and, for a failed call, the HTTP status. It never writes a
// place name, a coordinate, a URL, an error's text or any of a body.
func (this *service) log(c *call, kind string, days int) {
	fields := []interface{}{"call", kind}
	if days > 0 {
		fields = append(fields, "day_count", days)
	}
	fields = append(fields, "duration_ms", time.Since(c.started).Milliseconds())

	if c.err != nil {
		this.logger.Error("weather call failed", append(fields, "status", c.status)...)
		return
	}
	this.logger.Info("weather call", fields...)
}

// send takes a place, fetches base?query on c's context and hands a 200's
// body to parse while it holds the place. Every failure goes to c.fail before
// the place is freed; a body parse refuses is ErrBadResponse, whatever error
// parse returned.
//
// A request waits for its place until c's context ends, and checks the
// context again once it has the place: a request that gets a place after the
// call has failed sends nothing.
func (this *service) send(c *call, base string, query url.Values, parse func(body []byte) error) {
	select {
	case this.places <- struct{}{}:
	case <-c.ctx.Done():
		c.fail(c.ctx.Err(), 0)
		return
	}
	defer func() { <-this.places }()

	if err := c.ctx.Err(); err != nil {
		c.fail(err, 0)
		return
	}

	status, body, err := this.fetch(c.ctx, base+"?"+query.Encode(), maxBodyBytes)
	switch {
	case err != nil && c.ctx.Err() != nil:
		// The context's own error, never errors.Is on err: GetBytes's 10s cut
		// is a deadline error too, and it is ErrUnavailable.
		c.fail(c.ctx.Err(), status)
	case err != nil:
		c.fail(ErrUnavailable, status)
	case status == http.StatusOK:
		if parse(body) != nil {
			c.fail(ErrBadResponse, status)
		}
	case status == http.StatusTooManyRequests:
		c.fail(ErrRateLimited, status)
	case status >= 500 && status <= 599:
		c.fail(ErrUnavailable, status)
	default:
		c.fail(ErrBadResponse, status)
	}
}
