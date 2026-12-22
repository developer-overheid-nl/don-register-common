package env

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadIgnoresMissingFile(t *testing.T) {
	if err := Load(filepath.Join(t.TempDir(), "bestaat-niet.env")); err != nil {
		t.Fatalf("Load() = %v, want nil", err)
	}
}

func TestLoadReadsFileWithoutOverriding(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("ENV_TEST_NEW=uit-bestand\nENV_TEST_SET=uit-bestand\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ENV_TEST_SET", "uit-omgeving")
	t.Setenv("ENV_TEST_NEW", "")

	if err := os.Unsetenv("ENV_TEST_NEW"); err != nil {
		t.Fatal(err)
	}

	if err := Load(path); err != nil {
		t.Fatalf("Load() = %v", err)
	}

	if got := os.Getenv("ENV_TEST_NEW"); got != "uit-bestand" {
		t.Errorf("ENV_TEST_NEW = %q, want uit-bestand", got)
	}

	if got := os.Getenv("ENV_TEST_SET"); got != "uit-omgeving" {
		t.Errorf("ENV_TEST_SET = %q, want uit-omgeving", got)
	}
}

func TestLoadFailsOnUnreadableFile(t *testing.T) {
	if err := Load(t.TempDir()); err == nil {
		t.Fatal("Load(map) = nil, want fout")
	}
}

func TestString(t *testing.T) {
	t.Setenv("ENV_TEST_STR", "  waarde ")
	t.Setenv("ENV_TEST_LEEG", " ")

	if got := String("ENV_TEST_STR", "def"); got != "waarde" {
		t.Errorf("String = %q, want waarde", got)
	}

	if got := String("ENV_TEST_LEEG", "def"); got != "def" {
		t.Errorf("String(leeg) = %q, want def", got)
	}

	if got := String("ENV_TEST_ONBEKEND", "def"); got != "def" {
		t.Errorf("String(onbekend) = %q, want def", got)
	}

	if IsSet("ENV_TEST_LEEG") || !IsSet("ENV_TEST_STR") {
		t.Error("IsSet klopt niet")
	}
}

func TestInt(t *testing.T) {
	t.Setenv("ENV_TEST_INT", "42")
	t.Setenv("ENV_TEST_FOUT", "veertig")

	if got, err := Int("ENV_TEST_INT", 1); err != nil || got != 42 {
		t.Errorf("Int = %d, %v; want 42, nil", got, err)
	}

	if got, err := Int("ENV_TEST_ONBEKEND", 7); err != nil || got != 7 {
		t.Errorf("Int(onbekend) = %d, %v; want 7, nil", got, err)
	}

	if got, err := Int("ENV_TEST_FOUT", 7); err == nil || got != 7 {
		t.Errorf("Int(fout) = %d, %v; want 7, fout", got, err)
	}
}

func TestBool(t *testing.T) {
	t.Setenv("ENV_TEST_BOOL", "true")
	t.Setenv("ENV_TEST_FOUT", "ja")

	if got, err := Bool("ENV_TEST_BOOL", false); err != nil || !got {
		t.Errorf("Bool = %v, %v; want true, nil", got, err)
	}

	if got, err := Bool("ENV_TEST_ONBEKEND", true); err != nil || !got {
		t.Errorf("Bool(onbekend) = %v, %v; want true, nil", got, err)
	}

	if _, err := Bool("ENV_TEST_FOUT", false); err == nil {
		t.Error("Bool(fout) gaf geen fout")
	}
}

func TestDuration(t *testing.T) {
	t.Setenv("ENV_TEST_DUUR", "90s")
	t.Setenv("ENV_TEST_FOUT", "anderhalve minuut")

	if got, err := Duration("ENV_TEST_DUUR", time.Second); err != nil || got != 90*time.Second {
		t.Errorf("Duration = %v, %v; want 90s, nil", got, err)
	}

	if got, err := Duration("ENV_TEST_ONBEKEND", time.Second); err != nil || got != time.Second {
		t.Errorf("Duration(onbekend) = %v, %v; want 1s, nil", got, err)
	}

	if _, err := Duration("ENV_TEST_FOUT", time.Second); err == nil {
		t.Error("Duration(fout) gaf geen fout")
	}
}
