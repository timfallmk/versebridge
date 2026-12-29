// Package telemetry reads Star Citizen's local game telemetry service.
// It is read-only: nothing in this package can trigger a game action.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/timfallmk/versebridge/internal/scpb"
)

// DefaultAddress is where the game listens unless the player changes the port.
const DefaultAddress = "127.0.0.1:2942"

const (
	staleAfter = 5 * time.Second
	maxEvents  = 200
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
)

// ErrNoPassphrase means no passphrase has been configured.
var ErrNoPassphrase = errors.New("no telemetry passphrase is set up; run `versebridge setup` in a terminal")

// CheckAddress refuses an address outside this computer unless allowRemote is
// set, because the game's connection is not encrypted.
func CheckAddress(addr string, allowRemote bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("address %q must look like host:port: %w", addr, err)
	}
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) || allowRemote {
		return nil
	}
	return fmt.Errorf("%s is not this computer, and the game's connection is not encrypted; pass --allow-remote only on a network you trust", host)
}

// Stream connects once and calls fn for every frame until ctx ends, the stream
// fails, or fn returns an error.
func Stream(ctx context.Context, addr, passphrase string, fn func(*scpb.TelemetryStreamResponse) error) error {
	// WithNoProxy keeps the passphrase from ever reaching a configured proxy.
	conn, err := grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithNoProxy())
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+passphrase))
	defer cancel()
	s, err := scpb.NewGameTelemetryServiceClient(conn).TelemetryStream(ctx, &scpb.TelemetryStreamRequest{})
	if err != nil {
		return err
	}
	for {
		f, err := s.Recv()
		if err != nil {
			return err
		}
		if err := fn(f); err != nil {
			return err
		}
	}
}

// Explain turns a connection error into advice for the player.
func Explain(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNoPassphrase):
		return err.Error()
	}
	switch status.Code(err) {
	case codes.Unauthenticated:
		return "The game rejected the passphrase. Copy it again from Options > Comms, FOIP, VR & Head Tracking and run `versebridge setup`."
	case codes.ResourceExhausted:
		return "The game is briefly refusing connections after several wrong passphrases."
	case codes.Unavailable:
		return "Can't reach the game. Check that Star Citizen is running and that Game Telemetry is set to Yes in Options > Comms, FOIP, VR & Head Tracking."
	case codes.Unimplemented:
		return "Something answered on that address, but it isn't a telemetry service this version understands."
	}
	return "The telemetry connection ended unexpectedly (" + status.Code(err).String() + ")."
}

// Event is a discrete game event with the time it was received.
type Event struct {
	Time time.Time `json:"time"`
	Type string    `json:"type"`
}

// Status describes the connection without exposing any telemetry values.
type Status struct {
	Connected bool   `json:"connected"`
	Fresh     bool   `json:"fresh" jsonschema:"a frame arrived in the last few seconds"`
	GameState string `json:"game_state,omitempty"`
	Problem   string `json:"problem,omitempty"`
}

// Client keeps the newest frame in memory. Nothing is written to disk.
type Client struct {
	addr       string
	passphrase func() (string, error)
	now        func() time.Time

	mu       sync.Mutex
	frame    *scpb.TelemetryStreamResponse
	received time.Time
	contract *scpb.ContractDetails
	events   []Event
	lastSeq  uint64
	problem  string
}

// New returns a Client. passphrase is called on every connection attempt, so a
// passphrase regenerated in the game can be picked up without a restart.
func New(addr string, passphrase func() (string, error)) *Client {
	return &Client{addr: addr, passphrase: passphrase, now: time.Now, problem: "Connecting to the game."}
}

// Run keeps the client connected until ctx ends.
func (c *Client) Run(ctx context.Context) {
	backoff := minBackoff
	for ctx.Err() == nil {
		got := false
		pass, err := c.passphrase()
		if err == nil {
			err = Stream(ctx, c.addr, pass, func(f *scpb.TelemetryStreamResponse) error {
				got = true
				c.accept(f)
				return nil
			})
		}
		c.fail(err)
		if got {
			backoff = minBackoff
		}
		// A wrong passphrase stays wrong until the player acts, and bursts of
		// them make the game refuse everyone.
		if errors.Is(err, ErrNoPassphrase) || status.Code(err) == codes.Unauthenticated {
			backoff = maxBackoff
		}
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func (c *Client) accept(f *scpb.TelemetryStreamResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.problem = ""
	c.received = c.now()
	// A repeated sequence is the same frame sent again; don't count its events twice.
	if seq := f.GetHeader().GetSequence(); c.frame == nil || seq == 0 || seq != c.lastSeq {
		c.lastSeq = seq
		for _, e := range f.GetEvents().GetEvents() {
			c.events = append(c.events, Event{c.received, enumName(e.GetType().String(), "GAME_EVENT_TYPE_")})
		}
		if n := len(c.events); n > maxEvents {
			c.events = append([]Event(nil), c.events[n-maxEvents:]...)
		}
	}
	// The game sends contract details once per revision, so keep the last ones.
	if tc := f.GetActor().GetState().GetTrackedContract(); tc == nil {
		c.contract = nil
	} else if tc.Details != nil {
		c.contract = tc.Details
	} else if old := c.frame.GetActor().GetState().GetTrackedContract(); old != nil && old.GetRevision() != tc.GetRevision() {
		c.contract = nil // a new revision whose details have not arrived yet
	}
	c.frame = f
}

func (c *Client) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.frame, c.contract = nil, nil
	c.problem = Explain(err)
	if c.problem == "" {
		c.problem = "The game closed the telemetry connection."
	}
}

// Status reports the connection state.
func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Status{Connected: c.frame != nil, Problem: c.problem}
	if c.frame != nil {
		s.Fresh = c.now().Sub(c.received) <= staleAfter
		s.GameState = enumName(c.frame.GetGame().GetState().String(), "GAME_STATE_")
		if !s.Fresh {
			s.Problem = "Connected, but the game has stopped sending frames."
		}
	}
	return s
}

// Frame returns a copy of the newest frame, with the last known contract
// details filled in. It fails rather than return stale data.
func (c *Client) Frame() (*scpb.TelemetryStreamResponse, time.Time, error) {
	if s := c.Status(); !s.Fresh {
		return nil, time.Time{}, errors.New(s.Problem)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.frame == nil {
		return nil, time.Time{}, errors.New(c.problem)
	}
	f := proto.Clone(c.frame).(*scpb.TelemetryStreamResponse)
	if tc := f.GetActor().GetState().GetTrackedContract(); tc != nil && tc.Details == nil && c.contract != nil {
		tc.Details = proto.Clone(c.contract).(*scpb.ContractDetails)
	}
	return f, c.received, nil
}

// Events returns the events seen since the server started, newest first.
func (c *Client) Events(limit int) []Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Event{}
	for i := len(c.events) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, c.events[i])
	}
	return out
}
