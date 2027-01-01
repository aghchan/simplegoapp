package http

import (
	"fmt"
	"strconv"
	"testing"
)

type limitKey struct {
	key           string
	field         func(l *Limits) *int
	min, mid, max int
}

var limitKeys = []limitKey{
	{"limit_connections", func(l *Limits) *int { return &l.Connections }, 1, 300, 65536},
	{"limit_header_bytes", func(l *Limits) *int { return &l.HeaderBytes }, 1024, 8192, 1048576},
	{"limit_header_seconds", func(l *Limits) *int { return &l.HeaderSeconds }, 1, 10, 15},
	{"limit_idle_seconds", func(l *Limits) *int { return &l.IdleSeconds }, 1, 60, 3600},
	{"limit_body_bytes", func(l *Limits) *int { return &l.BodyBytes }, 1, 32768, 67108864},
	{"limit_response_bytes", func(l *Limits) *int { return &l.ResponseBytes }, 1, 4096, 67108864},
	{"limit_in_flight", func(l *Limits) *int { return &l.InFlight }, 2, 14, 65536},
	{"limit_address_in_flight", func(l *Limits) *int { return &l.AddressInFlight }, 1, 30, 65535},
	{"limit_address_rate", func(l *Limits) *int { return &l.AddressRate }, 1, 50, 1000000},
	{"limit_address_burst", func(l *Limits) *int { return &l.AddressBurst }, 1, 250, 1000000},
	{"limit_subject_in_flight", func(l *Limits) *int { return &l.SubjectInFlight }, 1, 30, 65535},
	{"limit_subject_rate", func(l *Limits) *int { return &l.SubjectRate }, 1, 50, 1000000},
	{"limit_subject_burst", func(l *Limits) *int { return &l.SubjectBurst }, 1, 250, 1000000},
	{"limit_shutdown_seconds", func(l *Limits) *int { return &l.ShutdownSeconds }, 1, 25, 300},
}

func defaultLimits() Limits {
	return Limits{
		ClientIPHeader:  "",
		Connections:     128,
		HeaderBytes:     16384,
		HeaderSeconds:   5,
		IdleSeconds:     120,
		BodyBytes:       16384,
		ResponseBytes:   1048576,
		InFlight:        20,
		AddressInFlight: 8,
		AddressRate:     20,
		AddressBurst:    100,
		SubjectInFlight: 8,
		SubjectRate:     10,
		SubjectBurst:    40,
		ShutdownSeconds: 20,
	}
}

// limitsPanic is what NewLimits panics with, nil when it returns.
func limitsPanic(config map[string]interface{}) (got interface{}) {
	defer func() { got = recover() }()
	NewLimits(config)
	return nil
}

func TestLimitsC1Defaults(t *testing.T) {
	want := defaultLimits()
	configs := []map[string]interface{}{nil, {}, {"limit_client_ip_header": ""}}
	for _, k := range limitKeys {
		configs = append(configs,
			map[string]interface{}{k.key: ""},
			map[string]interface{}{k.key: 0},
			map[string]interface{}{k.key: nil})
	}
	for _, config := range configs {
		if got := NewLimits(config); got != want {
			t.Errorf("%#v: got %+v, want %+v", config, got, want)
		}
	}
}

func TestLimitsC1Values(t *testing.T) {
	for _, k := range limitKeys {
		for _, n := range []int{k.min, k.mid, k.max} {
			for _, value := range []interface{}{n, strconv.Itoa(n), int64(n), uint(n)} {
				t.Run(fmt.Sprintf("%s %T %v", k.key, value, value), func(t *testing.T) {
					want := defaultLimits()
					config := map[string]interface{}{}
					if k.key == "limit_address_in_flight" || k.key == "limit_subject_in_flight" {
						config["limit_in_flight"] = 65536
						want.InFlight = 65536
					}
					config[k.key] = value
					*k.field(&want) = n

					got := NewLimits(config)
					if k.key == "limit_in_flight" {
						// the shares follow it: TestLimitsC1Shares
						want.AddressInFlight, want.SubjectInFlight = got.AddressInFlight, got.SubjectInFlight
					}
					if got != want {
						t.Fatalf("got %+v, want %+v", got, want)
					}
				})
			}
		}
	}

	want := defaultLimits()
	want.ClientIPHeader = "CF-Connecting-IP"
	if got := NewLimits(map[string]interface{}{"limit_client_ip_header": "CF-Connecting-IP"}); got != want {
		t.Errorf("header: got %+v, want %+v", got, want)
	}
}

func TestLimitsC1Panics(t *testing.T) {
	for _, k := range limitKeys {
		want := fmt.Sprintf("%s must be a whole number from %d to %d", k.key, k.min, k.max)
		values := []interface{}{
			"0", "x", 1.5, "1.5", true, -1,
			strconv.Itoa(k.min - 1), k.max + 1, strconv.Itoa(k.max + 1),
			"99999999999999999999",
		}
		if k.min > 1 { // the integer 0 is the default
			values = append(values, k.min-1)
		}
		for _, value := range values {
			if got := limitsPanic(map[string]interface{}{k.key: value}); got != want {
				t.Errorf("%s = %#v: panic %v, want %q", k.key, value, got, want)
			}
		}
	}
}

func TestLimitsC1Shares(t *testing.T) {
	shares := []struct {
		config           map[string]interface{}
		address, subject int
	}{
		{map[string]interface{}{"limit_in_flight": 14}, 5, 5},
		{map[string]interface{}{"limit_in_flight": 8}, 3, 3},
		{map[string]interface{}{"limit_in_flight": 2}, 1, 1},
		{map[string]interface{}{"limit_in_flight": 64}, 8, 8},
		{map[string]interface{}{"limit_address_in_flight": 3}, 3, 8},
	}
	for _, c := range shares {
		got := NewLimits(c.config)
		if got.AddressInFlight != c.address || got.SubjectInFlight != c.subject {
			t.Errorf("%v: got %d and %d, want %d and %d", c.config,
				got.AddressInFlight, got.SubjectInFlight, c.address, c.subject)
		}
	}

	const (
		addressPanic = "limit_address_in_flight must be below limit_in_flight"
		subjectPanic = "limit_subject_in_flight must be below limit_in_flight"
	)
	panics := []struct {
		config map[string]interface{}
		want   string
	}{
		{map[string]interface{}{"limit_in_flight": 20, "limit_address_in_flight": 20}, addressPanic},
		{map[string]interface{}{"limit_in_flight": 20, "limit_subject_in_flight": 20}, subjectPanic},
		{map[string]interface{}{"limit_address_in_flight": 20, "limit_subject_in_flight": 20}, addressPanic},
	}
	for _, c := range panics {
		if got := limitsPanic(c.config); got != c.want {
			t.Errorf("%v: panic %v, want %q", c.config, got, c.want)
		}
	}
}
