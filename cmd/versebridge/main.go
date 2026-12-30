// Command versebridge is an unofficial MCP server for Star Citizen.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
	"golang.org/x/term"

	"github.com/timfallmk/versebridge/internal/contracts"
	"github.com/timfallmk/versebridge/internal/gamedata"
	"github.com/timfallmk/versebridge/internal/mining"
	"github.com/timfallmk/versebridge/internal/mockgame"
	"github.com/timfallmk/versebridge/internal/scpb"
	"github.com/timfallmk/versebridge/internal/server"
	"github.com/timfallmk/versebridge/internal/telemetry"
	"github.com/timfallmk/versebridge/internal/trade"
)

// version is set at release time.
var version = ""

const (
	keyService    = "versebridge"
	keyUser       = "game-telemetry"
	passphraseEnv = "VERSEBRIDGE_PASSPHRASE"
	telemetryEnv  = "VERSEBRIDGE_TELEMETRY" // set by the desktop bundle's switch
)

const usage = `Versebridge: an unofficial MCP server for Star Citizen.

Usage:
  versebridge [serve] [--telemetry]   run the MCP server (your AI app starts this)
  versebridge setup                   save the game's telemetry passphrase in this computer's credential store
  versebridge forget                  delete the saved passphrase
  versebridge check                   test live telemetry; prints field names, never your values
  versebridge mock                    run a simulated game for testing
  versebridge version

Options for serve and check:
  --address host:port   where the game listens (default ` + telemetry.DefaultAddress + `)
  --allow-remote        allow an address that isn't this computer (the connection is not encrypted)

` + server.Disclaimer + `
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "versebridge:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(fs.Output(), usage) }
	addr := fs.String("address", telemetry.DefaultAddress, "")
	remote := fs.Bool("allow-remote", false, "")
	live := fs.Bool("telemetry", false, "")
	seconds := fs.Int("seconds", 10, "")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q; see versebridge help", fs.Arg(0))
	}
	switch cmd {
	case "serve":
		return serve(ctx, *live || telemetryFromEnv(), *addr, *remote)
	case "setup":
		return setup(out)
	case "forget":
		err := keyring.Delete(keyService, keyUser)
		if errors.Is(err, keyring.ErrNotFound) {
			fmt.Fprintln(out, "No passphrase was saved.")
			return nil
		}
		if err == nil {
			fmt.Fprintln(out, "Deleted the saved passphrase.")
		}
		return err
	case "check":
		return check(ctx, out, *addr, *remote, time.Duration(max(*seconds, 1))*time.Second)
	case "mock":
		return mock(ctx, out, *addr)
	case "version":
		fmt.Fprintln(out, "versebridge", versionString())
		return nil
	case "help":
		fmt.Fprint(out, usage)
		return nil
	}
	return fmt.Errorf("unknown command %q; see versebridge help", cmd)
}

func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "dev"
}

func serve(ctx context.Context, live bool, addr string, remote bool) error {
	dir, err := gamedata.DefaultDir()
	if err != nil {
		return err
	}
	o := server.Options{Version: versionString(), Data: gamedata.NewStore(dir), Trade: trade.NewStore(dir), Jobs: contracts.NewStore(dir), Mining: mining.NewStore(dir)}
	if live {
		if err := telemetry.CheckAddress(addr, remote); err != nil {
			return err
		}
		o.Live = telemetry.New(addr, savedPassphrase)
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		go o.Live.Run(ctx)
	}
	return server.New(o).Run(ctx, &mcp.StdioTransport{})
}

// telemetryFromEnv is true only for a clear yes, so an unfilled setting leaves
// telemetry off.
func telemetryFromEnv() bool {
	on, err := strconv.ParseBool(os.Getenv(telemetryEnv))
	return err == nil && on
}

func savedPassphrase() (string, error) {
	if p := os.Getenv(passphraseEnv); p != "" {
		return p, nil
	}
	p, err := keyring.Get(keyService, keyUser)
	if errors.Is(err, keyring.ErrNotFound) || (err == nil && p == "") {
		return "", telemetry.ErrNoPassphrase
	}
	if err != nil {
		return "", fmt.Errorf("could not read the credential store: %w", err)
	}
	return p, nil
}

func readPassphrase(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	var s string
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		s = string(b)
	} else {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		s = line
	}
	if s = strings.TrimSpace(s); s == "" {
		return "", errors.New("no passphrase entered")
	}
	for _, r := range s {
		if r < ' ' || r > '~' {
			return "", errors.New("the passphrase can only contain plain letters, digits, spaces and symbols")
		}
	}
	return s, nil
}

func setup(out io.Writer) error {
	fmt.Fprintln(out, "In the game, open Options > Comms, FOIP, VR & Head Tracking, set Game Telemetry to Yes and click Game Telemetry Passphrase to copy it.")
	p, err := readPassphrase("Paste the passphrase (it stays hidden) and press Enter: ")
	if err != nil {
		return err
	}
	if err := keyring.Set(keyService, keyUser, p); err != nil {
		return fmt.Errorf("could not save to the credential store: %w", err)
	}
	fmt.Fprintln(out, "Saved in this computer's credential store. Test it with: versebridge check")
	return nil
}

func check(ctx context.Context, out io.Writer, addr string, remote bool, d time.Duration) error {
	if err := telemetry.CheckAddress(addr, remote); err != nil {
		return err
	}
	p, err := savedPassphrase()
	if errors.Is(err, telemetry.ErrNoPassphrase) {
		p, err = readPassphrase("Paste the game's telemetry passphrase (it stays hidden and is not saved) and press Enter: ")
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Versebridge %s: listening to the game for %s. Only field names are printed, never values.\n", versionString(), d)
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	c := telemetry.NewCoverage()
	err = telemetry.Stream(ctx, addr, p, func(f *scpb.TelemetryStreamResponse) error { c.Add(f); return nil })
	if c.Frames == 0 {
		if ctx.Err() != nil {
			return errors.New("connected, but the game sent nothing; load into the universe and try again")
		}
		return errors.New(telemetry.Explain(err))
	}
	fmt.Fprintf(out, "\nConnected. Received %d frames.\n", c.Frames)
	by := c.ByState()
	for _, s := range []telemetry.FieldState{telemetry.HasData, telemetry.Default, telemetry.Absent} {
		fmt.Fprintf(out, "\n%s (%d):\n", s, len(by[s]))
		for _, f := range by[s] {
			fmt.Fprintln(out, "  "+f)
		}
	}
	return nil
}

func mock(ctx context.Context, out io.Writer, addr string) error {
	if err := telemetry.CheckAddress(addr, false); err != nil {
		return err
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Simulated game on %s with the passphrase \"mock\". Press Ctrl+C to stop.\n", l.Addr())
	g := &mockgame.Game{Passphrase: "mock", Interval: 50 * time.Millisecond, Frame: mockgame.Flight}
	return g.Serve(ctx, l)
}
