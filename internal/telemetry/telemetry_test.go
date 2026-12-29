package telemetry_test

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timfallmk/versebridge/internal/mockgame"
	"github.com/timfallmk/versebridge/internal/scpb"
	"github.com/timfallmk/versebridge/internal/telemetry"
)

func start(t *testing.T, frame func(int) *scpb.TelemetryStreamResponse) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g := &mockgame.Game{Passphrase: "right words here", Interval: 5 * time.Millisecond, Frame: frame}
	go g.Serve(t.Context(), l)
	return l.Addr().String()
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 400 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for " + what)
}

func pass(p string) func() (string, error) { return func() (string, error) { return p, nil } }

func TestClientReadsFrames(t *testing.T) {
	c := telemetry.New(start(t, mockgame.Flight), pass("right words here"))
	go c.Run(t.Context())
	eventually(t, "several frames", func() bool {
		f, _, err := c.Frame()
		return err == nil && f.GetHeader().GetSequence() > 5
	})
	f, _, _ := c.Frame()
	if got := f.GetActor().GetState().GetTrackedContract().GetDetails().GetTitle(); got != "Mock Delivery" {
		t.Errorf("contract details sent only in the first frame were lost: %q", got)
	}
	if ev := c.Events(10); len(ev) != 1 || ev[0].Type != "actor_enter_seat" {
		t.Errorf("events = %+v", ev)
	}
}

func TestContractDetailsDoNotOutliveTheirRevision(t *testing.T) {
	c := telemetry.New(start(t, func(n int) *scpb.TelemetryStreamResponse {
		f := mockgame.Flight(n)
		if n > 2 {
			f.Actor.State.TrackedContract.Revision = 8
		}
		return f
	}), pass("right words here"))
	go c.Run(t.Context())
	eventually(t, "new revision", func() bool {
		f, _, err := c.Frame()
		return err == nil && f.GetActor().GetState().GetTrackedContract().GetRevision() == 8
	})
	f, _, _ := c.Frame()
	if f.GetActor().GetState().GetTrackedContract().Details != nil {
		t.Error("old contract details shown for a new revision")
	}
}

func TestRepeatedSequenceCountsEventsOnce(t *testing.T) {
	c := telemetry.New(start(t, func(int) *scpb.TelemetryStreamResponse { return mockgame.Flight(0) }), pass("right words here"))
	go c.Run(t.Context())
	time.Sleep(150 * time.Millisecond)
	if n := len(c.Events(100)); n != 1 {
		t.Errorf("got %d events, want 1", n)
	}
}

func TestWrongPassphraseIsExplainedAndNotLeaked(t *testing.T) {
	c := telemetry.New(start(t, mockgame.Flight), pass("wrong-secret"))
	go c.Run(t.Context())
	eventually(t, "rejection", func() bool { return strings.Contains(c.Status().Problem, "rejected") })
	if _, _, err := c.Frame(); err == nil || strings.Contains(err.Error(), "wrong-secret") {
		t.Errorf("err = %v", err)
	}
}

func TestDataIsDroppedWhenTheGameCloses(t *testing.T) {
	c := telemetry.New(start(t, func(n int) *scpb.TelemetryStreamResponse {
		if n > 3 {
			return nil
		}
		return mockgame.Flight(n)
	}), pass("right words here"))
	go c.Run(t.Context())
	eventually(t, "connection", func() bool { return len(c.Events(1)) > 0 })
	eventually(t, "disconnect", func() bool { _, _, err := c.Frame(); return err != nil })
}

func TestCheckAddress(t *testing.T) {
	for addr, ok := range map[string]bool{"127.0.0.1:2942": true, "localhost:1": true, "[::1]:2942": true, "192.168.1.5:2942": false, "example.com:2942": false} {
		if err := telemetry.CheckAddress(addr, false); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}
	if err := telemetry.CheckAddress("192.168.1.5:2942", true); err != nil {
		t.Error(err)
	}
	if telemetry.CheckAddress("127.0.0.1", false) == nil {
		t.Error("missing port accepted")
	}
}

func TestViewDropsMissingReadings(t *testing.T) {
	v := telemetry.View(mockgame.Flight(0).Vehicle, "class_name")
	b, _ := json.Marshal(v)
	s := string(b)
	for _, bad := range []string{"radar_altitude", "class_name", "RETRACTED", "e+38"} {
		if strings.Contains(s, bad) {
			t.Errorf("%s should not appear in %s", bad, s)
		}
	}
	for _, want := range []string{`"gear":"retracted"`, `"state":"traveling"`, `"is_landed":false`, `"quantum_fuel":0.75`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
}

func TestCoverageNamesFieldsButNeverValues(t *testing.T) {
	c := telemetry.NewCoverage()
	c.Add(mockgame.Flight(0))
	c.Add(mockgame.Flight(1))
	by := c.ByState()
	for state, p := range map[telemetry.FieldState]string{
		telemetry.HasData: "actor.state.player_name",
		telemetry.Default: "actor.state.crime_stat",
		telemetry.Absent:  "turret.light_amplification",
	} {
		if !slices.Contains(by[state], p) {
			t.Errorf("%s should be %q", p, state)
		}
	}
	if !slices.Contains(by[telemetry.HasData], "vehicle.state.flight.state.is_landed") {
		t.Error("a false boolean must look the same as a true one")
	}
	b, _ := json.Marshal(by)
	for _, secret := range []string{"MockCitizen", "1234567", "Cutlass", "ArcCorp"} {
		if strings.Contains(string(b), secret) {
			t.Errorf("coverage leaked %s", secret)
		}
	}
}

func TestStreamStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	n := 0
	err := telemetry.Stream(ctx, start(t, mockgame.Flight), "right words here", func(*scpb.TelemetryStreamResponse) error { n++; return nil })
	if err == nil || n == 0 {
		t.Errorf("n=%d err=%v", n, err)
	}
}
