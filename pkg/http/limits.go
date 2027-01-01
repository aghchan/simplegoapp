package http

import (
	"context"
	"fmt"
	"hash/maphash"
	"net/http"
	"net/netip"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

const (
	placeKey  ctxKey = "place"
	callerKey ctxKey = "caller"
)

// unknownCaller keys a request whose RemoteAddr is no address: an empty key
// would lift the limit.
const unknownCaller = "unknown"

// limiterBuckets is fixed, so a Limiter's memory does not grow with callers.
const limiterBuckets = 4096

// Limits is what one connection, request, answer and caller may cost the
// server. Each int is in its config key's own unit: a count, bytes, seconds,
// or, for a rate, requests a second.
type Limits struct {
	ClientIPHeader  string
	Connections     int
	HeaderBytes     int
	HeaderSeconds   int
	IdleSeconds     int
	BodyBytes       int
	ResponseBytes   int
	InFlight        int
	AddressInFlight int
	AddressRate     int
	AddressBurst    int
	SubjectInFlight int
	SubjectRate     int
	SubjectBurst    int
	ShutdownSeconds int
}

// NewLimits reads the limit_* keys of config. A key that is absent, "" or the
// integer 0 takes its default, because a config struct's int field that the
// loaded file leaves out arrives as 0. It panics on a number outside its key's
// range, and on an address or subject share that is not below limit_in_flight,
// since one caller could then hold every place.
func NewLimits(config map[string]interface{}) Limits {
	header, _ := config["limit_client_ip_header"].(string)
	inFlight := limitValue(config, "limit_in_flight", 20, 2, 65536)
	// the shares follow limit_in_flight down, so an app can lower it alone
	share := min(8, max(1, inFlight*2/5))

	limits := Limits{
		ClientIPHeader:  header,
		Connections:     limitValue(config, "limit_connections", 128, 1, 65536),
		HeaderBytes:     limitValue(config, "limit_header_bytes", 16384, 1024, 1048576),
		HeaderSeconds:   limitValue(config, "limit_header_seconds", 5, 1, 15),
		IdleSeconds:     limitValue(config, "limit_idle_seconds", 120, 1, 3600),
		BodyBytes:       limitValue(config, "limit_body_bytes", 16384, 1, 67108864),
		ResponseBytes:   limitValue(config, "limit_response_bytes", 1048576, 1, 67108864),
		InFlight:        inFlight,
		AddressInFlight: limitValue(config, "limit_address_in_flight", share, 1, 65535),
		AddressRate:     limitValue(config, "limit_address_rate", 20, 1, 1000000),
		AddressBurst:    limitValue(config, "limit_address_burst", 100, 1, 1000000),
		SubjectInFlight: limitValue(config, "limit_subject_in_flight", share, 1, 65535),
		SubjectRate:     limitValue(config, "limit_subject_rate", 10, 1, 1000000),
		SubjectBurst:    limitValue(config, "limit_subject_burst", 40, 1, 1000000),
		ShutdownSeconds: limitValue(config, "limit_shutdown_seconds", 20, 1, 300),
	}

	if limits.AddressInFlight >= limits.InFlight {
		panic("limit_address_in_flight must be below limit_in_flight")
	}
	if limits.SubjectInFlight >= limits.InFlight {
		panic("limit_subject_in_flight must be below limit_in_flight")
	}

	return limits
}

func limitValue(config map[string]interface{}, key string, fallback, low, high int) int {
	value := reflect.ValueOf(config[key])
	n, ok := int64(0), true
	switch {
	case !value.IsValid():
		return fallback
	case value.Kind() == reflect.String:
		if value.Len() == 0 {
			return fallback
		}
		parsed, err := strconv.ParseInt(value.String(), 10, 64)
		n, ok = parsed, err == nil
	case value.CanInt(), value.CanUint():
		if value.IsZero() {
			return fallback
		}
		if value.CanInt() {
			n = value.Int()
		} else {
			n = int64(value.Uint()) // past int64 it turns negative, so out of range
		}
	default:
		ok = false
	}
	if !ok || n < int64(low) || n > int64(high) {
		panic(fmt.Sprintf("%s must be a whole number from %d to %d", key, low, high))
	}

	return int(n)
}

// Limiter bounds how often each caller may ask, and how many requests each
// caller, and all of them together, may have running. Callers are told apart
// by a hash into a fixed number of buckets, so two may share one.
type Limiter struct {
	total, each int
	rate, burst float64
	key         func(*http.Request) string
	light       func(*http.Request) bool
	seed        maphash.Seed

	mu      sync.Mutex
	held    int
	buckets [limiterBuckets]bucket
}

// bucket needs no set-up: its zero time is so long ago that the first refill
// fills it.
type bucket struct {
	held   int
	tokens float64
	filled time.Time
}

// NewLimiter admits, for each key, burst requests at once and rate a second
// after that, with at most each of them running, and at most total running
// over all keys (0 is no such bound). A request whose key is "" is not
// limited. One that light reports spends from the rate and is not counted as
// running; a nil light reports none.
func NewLimiter(total, each, rate, burst int, key func(*http.Request) string, light func(*http.Request) bool) *Limiter {
	return &Limiter{
		total: total,
		each:  each,
		rate:  float64(rate),
		burst: float64(burst),
		key:   key,
		light: light,
		seed:  maphash.MakeSeed(),
	}
}

// Middleware answers 429 to a caller over its rate or its places and 503 when
// every place is held, both with Retry-After: 1. Otherwise the request keeps
// its place until its handler has returned and its answer is written or cut,
// whichever is later: Buffered's handler can outlive the answer, and a slow
// client's answer can outlive the handler.
func (this *Limiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := this.key(r)
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}

		held, err := this.take(key, this.light != nil && this.light(r), time.Now())
		if err != nil {
			w.Header().Set("Retry-After", "1")
			apierror.Write(w, r, err)
			return
		}
		if held == nil {
			next.ServeHTTP(w, r)
			return
		}

		defer held.finish()
		// Inside another Limiter, the answer may be written only after this
		// one returns; the outer one returns after the write.
		if outer := placeFrom(r.Context()); outer != nil {
			held.hold()
			if !outer.dropAtFinish(held) {
				held.drop()
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), placeKey, held)))
	})
}

// take spends a token of key's and takes a place with one hold on it. A light
// request gets no place, and a refused one spends nothing.
func (this *Limiter) take(key string, light bool, now time.Time) (*place, error) {
	bucket := this.bucketOf(key)
	this.mu.Lock()
	defer this.mu.Unlock()

	if since := now.Sub(bucket.filled); since > 0 {
		bucket.tokens = min(this.burst, bucket.tokens+since.Seconds()*this.rate)
		bucket.filled = now
	}
	switch {
	case bucket.tokens < 1, !light && bucket.held >= this.each:
		return nil, apierror.TooMany("too many requests")
	case !light && this.total > 0 && this.held >= this.total:
		return nil, apierror.Unavailable("server busy")
	}

	bucket.tokens--
	if light {
		return nil, nil
	}
	bucket.held++
	this.held++
	return &place{limiter: this, bucket: bucket, holds: 1}, nil
}

func (this *Limiter) bucketOf(key string) *bucket {
	return &this.buckets[maphash.String(this.seed, key)%limiterBuckets]
}

// place is one running request's share of a Limiter, given back when the last
// hold on it is dropped. The limiter's mutex guards its fields.
type place struct {
	limiter  *Limiter
	bucket   *bucket
	holds    int
	finished bool
	inner    []*place
}

// placeFrom is nil where no Limiter counted the request.
func placeFrom(ctx context.Context) *place {
	held, _ := ctx.Value(placeKey).(*place)
	return held
}

// hold and drop do nothing on a nil place, so Buffered works without a Limiter.
func (this *place) hold() {
	if this == nil {
		return
	}
	this.limiter.mu.Lock()
	defer this.limiter.mu.Unlock()
	this.holds++
}

func (this *place) drop() {
	if this == nil {
		return
	}
	this.limiter.mu.Lock()
	defer this.limiter.mu.Unlock()
	if this.holds--; this.holds == 0 {
		this.bucket.held--
		this.limiter.held--
	}
}

// dropAtFinish leaves a hold on inner for finish to drop. It is false when
// finish has run: the answer is out, and nothing is left to wait for.
func (this *place) dropAtFinish(inner *place) bool {
	this.limiter.mu.Lock()
	defer this.limiter.mu.Unlock()
	if this.finished {
		return false
	}
	this.inner = append(this.inner, inner)
	return true
}

// finish drops the Middleware's own hold and those left with dropAtFinish.
func (this *place) finish() {
	this.limiter.mu.Lock()
	inner := this.inner
	this.finished, this.inner = true, nil
	this.limiter.mu.Unlock()

	// not under this mutex: two limiters' mutexes are never held together
	for _, held := range inner {
		held.drop()
	}
	this.drop()
}

type caller struct {
	key   string
	named bool
}

// CallerAddress stores the key that CallerKey returns: the caller's address,
// an IPv6 one cut to its first 64 bits, which one household or host holds
// whole. The address is the last one in the named header, since a proxy adds
// its own after whatever the client sent. With header "" it is RemoteAddr's,
// and so it is when the header is missing or its last part is no address;
// absent, which header "" leaves unused, is called for each such request. A
// request that exempt reports gets no key; a nil exempt reports none.
func CallerAddress(header string, exempt func(*http.Request) bool, absent func()) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if exempt != nil && exempt(r) {
				next.ServeHTTP(w, r)
				return
			}

			from := caller{key: unknownCaller}
			if addr, ok := headerAddress(r, header); ok {
				from = caller{addressKey(addr), true}
			} else {
				if header != "" {
					absent()
				}
				if remote, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
					from.key = addressKey(remote.Addr())
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey, from)))
		})
	}
}

// CallerKey is the key the address limit counts the request under, and whether
// it was read from the header limit_client_ip_header names. It is never a
// signed-in subject. It is "" and false where that limit does not apply.
func CallerKey(ctx context.Context) (key string, named bool) {
	from, _ := ctx.Value(callerKey).(caller)
	return from.key, from.named
}

func headerAddress(r *http.Request, header string) (netip.Addr, bool) {
	values := r.Header.Values(header)
	if len(values) == 0 {
		return netip.Addr{}, false
	}
	last := values[len(values)-1]
	addr, err := netip.ParseAddr(strings.TrimSpace(last[strings.LastIndex(last, ",")+1:]))
	return addr, err == nil
}

func addressKey(addr netip.Addr) string {
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	// Prefix drops the zone; 64 bits are in range for every IPv6 address
	prefix, _ := addr.Prefix(64)
	return prefix.String()
}
