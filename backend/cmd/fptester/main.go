// Command fptester shows whether the findings of DefendIT are right: serve runs a small practice
// app with known weaknesses and harmless look-alikes, score grades the findings of a flow on it.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"defendit/pkg/report"
)

const (
	exitOK = iota
	exitBelowThreshold
	exitError
)

const usage = `Usage:
  fptester serve [-listen 127.0.0.1:8899] [-pause 2s]
  fptester score [-json] [-min-severity low] [-min-precision 0] [-min-recall 0] <findings.json or report.zip>

score exits with 1 when a threshold is not met and with 2 when it could not score.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitError
	}
	var code int
	var err error
	switch args[0] {
	case "serve":
		err = serve(ctx, args[1:], stdout, stderr)
	case "score":
		code, err = score(args[1:], stdout, stderr)
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
	default:
		err = fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case err != nil:
		fmt.Fprintln(stderr, err)
		return exitError
	}
	return code
}

func serve(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	listen := flags.String("listen", "127.0.0.1:8899", "Address to listen on")
	pause := flags.Duration("pause", 2*time.Second, "How long the export page takes for every answer")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("serve takes no arguments, got %q", flags.Args())
	}

	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}
	announce(listener.Addr(), stdout, stderr)

	server := &http.Server{Handler: newShop(*pause), ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 64 << 10}
	stopped := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stopped()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("the practice app stopped: %w", err)
	}
	return nil
}

func announce(address net.Addr, stdout, stderr io.Writer) {
	if tcp, ok := address.(*net.TCPAddr); !ok || !tcp.IP.IsLoopback() {
		fmt.Fprintf(stderr, "Warning: %s can be reached from other computers, and this app is vulnerable on purpose. "+
			"Use it on a network you trust and stop it afterwards.\n", address)
	}
	fmt.Fprintf(stdout, "Practice app on http://%s\n", address)
}

func score(args []string, stdout, stderr io.Writer) (int, error) {
	flags := flag.NewFlagSet("score", flag.ContinueOnError)
	flags.SetOutput(stderr)
	asJSON := flags.Bool("json", false, "Print the score as JSON")
	lowest := flags.String("min-severity", "low", "Set findings rated lower aside [critical, high, medium, low, info]")
	minPrecision := flags.Float64("min-precision", 0, "Lowest precision that passes, 0 to 1")
	minRecall := flags.Float64("min-recall", 0, "Lowest recall that passes, 0 to 1")
	if err := flags.Parse(args); err != nil {
		return exitError, err
	}
	if flags.NArg() != 1 {
		return exitError, errors.New("score needs one file, after the flags: findings.json or the report archive")
	}
	severity := report.Severity(strings.ToLower(*lowest))
	if !slices.Contains(severities, severity) {
		return exitError, fmt.Errorf("unknown severity %q", *lowest)
	}
	for _, threshold := range []float64{*minPrecision, *minRecall} {
		if !(threshold >= 0 && threshold <= 1) {
			return exitError, errors.New("a threshold must be between 0 and 1")
		}
	}

	findings, err := readFindings(flags.Arg(0))
	if err != nil {
		return exitError, err
	}
	result := grade(findings, severity)
	if *asJSON {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(result); err != nil {
			return exitError, fmt.Errorf("failed to write the score: %w", err)
		}
	} else {
		result.print(stdout)
	}

	code := exitOK
	if *minPrecision > 0 && (result.Precision == nil || *result.Precision < *minPrecision) {
		fmt.Fprintf(stderr, "Precision is below the threshold of %s\n", percent(*minPrecision))
		code = exitBelowThreshold
	}
	if result.Recall < *minRecall {
		fmt.Fprintf(stderr, "Recall is below the threshold of %s\n", percent(*minRecall))
		code = exitBelowThreshold
	}
	return code, nil
}
