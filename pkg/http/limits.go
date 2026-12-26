package http

import (
	"fmt"
	"reflect"
	"strconv"
)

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
