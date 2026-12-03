package postgres

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

var sslModes = map[string]bool{
	"disable":     true,
	"allow":       true,
	"prefer":      true,
	"require":     true,
	"verify-ca":   true,
	"verify-full": true,
}

func dsn(config map[string]interface{}) (string, error) {
	user := config["postgres_user"].(string)
	password := config["postgres_password"].(string)
	host := config["postgres_host"].(string)
	port := config["postgres_port"].(string)
	database := config["postgres_database"].(string)

	sslmode := ""
	if v, ok := config["postgres_sslmode"]; ok {
		s, isString := v.(string)
		if !isString {
			return "", errors.New("postgres: postgres_sslmode must be one of disable, allow, prefer, require, verify-ca, verify-full")
		}
		sslmode = s
	}

	out := "postgres://" + url.UserPassword(user, password).String() + "@" + host + ":" + port + "/" + database

	if sslmode != "" {
		if !sslModes[sslmode] {
			return "", errors.New("postgres: postgres_sslmode must be one of disable, allow, prefer, require, verify-ca, verify-full")
		}
		out += "?sslmode=" + sslmode
	}

	if os.Getenv("ENV") == "PRODUCTION" {
		if sslmode != "require" && sslmode != "verify-ca" && sslmode != "verify-full" {
			return "", errors.New("postgres: in production postgres_sslmode must be require, verify-ca or verify-full")
		}
		if user == "" {
			return "", errors.New("postgres: in production postgres_user must be set")
		}
		if password == "" {
			return "", errors.New("postgres: in production postgres_password must be set")
		}
	}

	return out, nil
}

func redact(text, dsn, password string) string {
	pairs := []string{dsn, "xxxxx"}
	if password != "" {
		escaped := strings.TrimPrefix(url.UserPassword("", password).String(), ":")
		pairs = append(pairs, escaped, "xxxxx", password, "xxxxx")
	}

	return strings.NewReplacer(pairs...).Replace(text)
}
