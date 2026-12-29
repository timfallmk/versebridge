package main

import (
	"bytes"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/timfallmk/versebridge/internal/mockgame"
)

func TestCheckPrintsNoValues(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g := &mockgame.Game{Passphrase: "hush hush now", Interval: 10 * time.Millisecond, Frame: mockgame.Flight}
	go g.Serve(t.Context(), l)

	keyring.MockInit()
	t.Setenv(passphraseEnv, "")
	if err := keyring.Set(keyService, keyUser, "hush hush now"); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(t.Context(), []string{"check", "--seconds", "1", "--address", l.Addr().String()}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "actor.state.uec_balance") {
		t.Error("field names missing")
	}
	for _, secret := range []string{"hush", "MockCitizen", "1234567", "Cutlass", "Area18"} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("check printed %q", secret)
		}
	}
}

func TestBadCommands(t *testing.T) {
	for _, args := range [][]string{{"engage"}, {"check", "extra"}, {"check", "--address", "10.0.0.5:2942"}, {"serve", "--telemetry", "--address", "10.0.0.5:2942"}} {
		if err := run(t.Context(), args, &bytes.Buffer{}); err == nil {
			t.Errorf("%v should fail", args)
		}
	}
}

func TestMissingPassphrase(t *testing.T) {
	keyring.MockInit()
	t.Setenv(passphraseEnv, "")
	if _, err := savedPassphrase(); err == nil || !strings.Contains(err.Error(), "versebridge setup") {
		t.Error(err)
	}
}

func TestTelemetryNeedsAClearYes(t *testing.T) {
	for v, want := range map[string]bool{"true": true, "false": false, "": false, "${user_config.telemetry}": false} {
		t.Setenv(telemetryEnv, v)
		if telemetryFromEnv() != want {
			t.Errorf("%q should give %v", v, want)
		}
	}
}
