package postgres

import (
	"net/url"
	"strings"
	"testing"
)

const (
	errSSLMode     = "postgres: postgres_sslmode must be one of disable, allow, prefer, require, verify-ca, verify-full"
	errProdSSLMode = "postgres: in production postgres_sslmode must be require, verify-ca or verify-full"
	errProdUser    = "postgres: in production postgres_user must be set"
	errProdPass    = "postgres: in production postgres_password must be set"
	baseDSN        = "postgres://postgres:password@localhost:5433/postgres"
)

func dsnConfig(sslmode *string) map[string]interface{} {
	c := map[string]interface{}{
		"postgres_user":     "postgres",
		"postgres_password": "password",
		"postgres_host":     "localhost",
		"postgres_port":     "5433",
		"postgres_database": "postgres",
	}
	if sslmode != nil {
		c["postgres_sslmode"] = *sslmode
	}

	return c
}

func sp(s string) *string { return &s }

func wantErr(t *testing.T, got string, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("dsn = %q, err = %v, want error %q", got, err, want)
	}
}

func TestDSNUnchangedWithoutSSLMode(t *testing.T) {
	t.Setenv("ENV", "")
	for _, c := range []map[string]interface{}{dsnConfig(nil), dsnConfig(sp(""))} {
		got, err := dsn(c)
		if err != nil || got != baseDSN {
			t.Fatalf("dsn = %q, err = %v, want %q", got, err, baseDSN)
		}
	}
}

func TestDSNSSLModes(t *testing.T) {
	t.Setenv("ENV", "")
	for _, m := range []string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"} {
		got, err := dsn(dsnConfig(sp(m)))
		if want := baseDSN + "?sslmode=" + m; err != nil || got != want {
			t.Fatalf("dsn = %q, err = %v, want %q", got, err, want)
		}
	}
}

func TestDSNRejectsBadSSLMode(t *testing.T) {
	t.Setenv("ENV", "")
	for _, m := range []string{"require&x=y", "bogus", "REQUIRE"} {
		got, err := dsn(dsnConfig(sp(m)))
		wantErr(t, got, err, errSSLMode)
	}
}

func TestDSNProductionSSLMode(t *testing.T) {
	t.Setenv("ENV", "PRODUCTION")
	for _, c := range []map[string]interface{}{
		dsnConfig(nil), dsnConfig(sp("disable")), dsnConfig(sp("allow")), dsnConfig(sp("prefer")),
	} {
		got, err := dsn(c)
		wantErr(t, got, err, errProdSSLMode)
	}
	for _, m := range []string{"require", "verify-ca", "verify-full"} {
		got, err := dsn(dsnConfig(sp(m)))
		if err != nil || !strings.HasSuffix(got, "?sslmode="+m) {
			t.Fatalf("dsn = %q, err = %v", got, err)
		}
	}
}

func TestDSNProductionCredentials(t *testing.T) {
	t.Setenv("ENV", "PRODUCTION")

	c := dsnConfig(sp("require"))
	c["postgres_user"] = ""
	got, err := dsn(c)
	wantErr(t, got, err, errProdUser)

	c = dsnConfig(sp("require"))
	c["postgres_password"] = ""
	got, err = dsn(c)
	wantErr(t, got, err, errProdPass)
}

func TestDSNEscapesCredentials(t *testing.T) {
	t.Setenv("ENV", "")
	c := dsnConfig(nil)
	c["postgres_user"] = "app@x"
	c["postgres_password"] = "p@ss/w:rd?#1"

	got, err := dsn(c)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	pw, _ := u.User.Password()
	if u.User.Username() != "app@x" || pw != "p@ss/w:rd?#1" {
		t.Fatalf("parsed user %q password %q", u.User.Username(), pw)
	}
	if !strings.Contains(got, "p%40ss%2Fw%3Ard%3F%231") {
		t.Fatalf("dsn %q lacks the escaped password", got)
	}
}

func TestDSNPercentEncodedPasswordStaysLiteral(t *testing.T) {
	t.Setenv("ENV", "")
	c := dsnConfig(nil)
	c["postgres_password"] = "p%40ss"

	got, err := dsn(c)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if pw, _ := u.User.Password(); pw != "p%40ss" {
		t.Fatalf("parsed password %q, want p%%40ss", pw)
	}
}
