package app

import (
	"os"
	"testing"
)

type flattenTestConfig struct {
	S struct {
		A string `config:"s_a" env:"SGA_TEST_A"`
		B string `config:"s_b"`
	}
}

func newFlattenConfig(a string) *flattenTestConfig {
	cfg := &flattenTestConfig{}
	cfg.S.A = a
	cfg.S.B = "yaml-b"

	return cfg
}

func TestFlattenEnvSetWins(t *testing.T) {
	t.Setenv("SGA_TEST_A", "env-a")
	cfg := newFlattenConfig("yaml-a")

	m := flattenConfig(cfg)

	if cfg.S.A != "env-a" || m["s_a"] != "env-a" {
		t.Fatalf("field = %q, map = %v, want env-a", cfg.S.A, m["s_a"])
	}
}

func TestFlattenEnvUnsetExportsYAML(t *testing.T) {
	t.Setenv("SGA_TEST_A", "")
	os.Unsetenv("SGA_TEST_A")
	cfg := newFlattenConfig("yaml-a")

	m := flattenConfig(cfg)

	if cfg.S.A != "yaml-a" || m["s_a"] != "yaml-a" || os.Getenv("SGA_TEST_A") != "yaml-a" {
		t.Fatalf("field = %q, map = %v, env = %q", cfg.S.A, m["s_a"], os.Getenv("SGA_TEST_A"))
	}
}

func TestFlattenEnvEmptyExportsYAML(t *testing.T) {
	t.Setenv("SGA_TEST_A", "")
	cfg := newFlattenConfig("yaml-a")

	m := flattenConfig(cfg)

	if cfg.S.A != "yaml-a" || m["s_a"] != "yaml-a" || os.Getenv("SGA_TEST_A") != "yaml-a" {
		t.Fatalf("field = %q, map = %v, env = %q", cfg.S.A, m["s_a"], os.Getenv("SGA_TEST_A"))
	}
}

func TestFlattenEnvOnlyDeploy(t *testing.T) {
	t.Setenv("SGA_TEST_A", "env-a")
	cfg := newFlattenConfig("")

	m := flattenConfig(cfg)

	if cfg.S.A != "env-a" || m["s_a"] != "env-a" {
		t.Fatalf("field = %q, map = %v, want env-a", cfg.S.A, m["s_a"])
	}
}

func TestFlattenEnvTagOnNonStringPanics(t *testing.T) {
	type bad struct {
		Twilio struct {
			Count int `config:"n" env:"SGA_TEST_N"`
		}
	}
	want := "config: Twilio.Count has an env tag but is not a string"

	defer func() {
		if r := recover(); r != want {
			t.Fatalf("panic = %v, want %q", r, want)
		}
	}()
	flattenConfig(&bad{})
}

func TestFlattenUntaggedUnchanged(t *testing.T) {
	t.Setenv("SGA_TEST_A", "env-a")
	t.Setenv("s_b", "env-b")
	cfg := newFlattenConfig("yaml-a")

	m := flattenConfig(cfg)

	if m["s_b"] != "yaml-b" {
		t.Fatalf("s_b = %v, want yaml-b", m["s_b"])
	}
}
