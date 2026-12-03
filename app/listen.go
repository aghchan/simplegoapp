package app

import (
	"fmt"
	"os"
	"strconv"
)

// ListenAddr returns the host and port to listen on: HOST and PORT when set
// and not empty, else the defaults.
func ListenAddr(defaultHost string, defaultPort int) (string, int) {
	host := defaultHost
	if v := os.Getenv("HOST"); v != "" {
		host = v
	}

	port := defaultPort
	if v := os.Getenv("PORT"); v != "" {
		n, err := strconv.Atoi(v)
		if !allDigits(v) || err != nil || n < 1 || n > 65535 {
			panic(fmt.Sprintf("PORT must be a port number from 1 to 65535, got %q", v))
		}
		port = n
	}

	return host, port
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}

	return true
}
