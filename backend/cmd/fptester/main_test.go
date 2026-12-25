package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"defendit/pkg/report"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain_Run_ExitsByTheThresholds(t *testing.T) {
	half := saveFindings(t, []report.Finding{
		{ID: 1, Title: "Reflected XSS", Severity: "high", Target: "/search"},
		{ID: 2, Title: "Reflected XSS", Severity: "high", Target: "/suggest"},
	})
	empty := saveFindings(t, []report.Finding{})

	for _, test := range []struct {
		name string
		args []string
		want int
	}{
		{"no thresholds", []string{half}, 0},
		{"both met exactly", []string{"-min-precision", "0.5", "-min-recall", "0.2", half}, 0},
		{"precision too low", []string{"-min-precision", "0.51", half}, 1},
		{"recall too low", []string{"-min-recall", "0.21", half}, 1},
		{"nothing found without thresholds", []string{empty}, 0},
		{"nothing found has no precision to pass with", []string{"-min-precision", "0.1", empty}, 1},
		{"a threshold out of range", []string{"-min-recall", "80", half}, 2},
		{"a threshold that is no number", []string{"-min-recall", "NaN", half}, 2},
		{"an unknown severity", []string{"-min-severity", "awful", half}, 2},
		{"no file", nil, 2},
		{"a flag after the file", []string{half, "-json"}, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			assert.Equal(t, test.want, run(context.Background(), append([]string{"score"}, test.args...), &stdout, &stderr))
			assert.Equal(t, test.want != 0, stderr.Len() > 0, "stderr: %s", stderr.String())
		})
	}
}

func TestMain_Run_ExplainsItself(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want int
		text string
	}{
		{"no command", nil, 2, "fptester serve"},
		{"an unknown command", []string{"grade"}, 2, `unknown command "grade"`},
		{"help", []string{"help"}, 0, "fptester score"},
		{"the address serve uses", []string{"serve", "-h"}, 0, `(default "127.0.0.1:8899")`},
		{"a stray argument", []string{"serve", "8080"}, 2, "serve takes no arguments"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			assert.Equal(t, test.want, run(context.Background(), test.args, &out, &out))
			assert.Contains(t, out.String(), test.text)
		})
	}
}

func TestMain_Serve_AnswersUntilItIsStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader, writer := io.Pipe()
	var stderr bytes.Buffer
	stopped := make(chan int, 1)
	go func() {
		code := run(ctx, []string{"serve", "-listen", "127.0.0.1:0"}, writer, &stderr)
		writer.Close()
		stopped <- code
	}()

	line, err := bufio.NewReader(reader).ReadString('\n')
	require.NoError(t, err)
	address := strings.TrimSpace(strings.TrimPrefix(line, "Practice app on "))
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Get(address + "/rates")
	require.NoError(t, err)
	response.Body.Close()
	assert.Equal(t, 200, response.StatusCode)

	cancel()
	select {
	case code := <-stopped:
		assert.Equal(t, 0, code)
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop when its context was cancelled")
	}
	assert.Empty(t, stderr.String(), "no warning on a loopback address")
}

func TestMain_Announce_WarnsUnlessOnlyThisComputerCanConnect(t *testing.T) {
	for address, warns := range map[string]bool{
		"127.0.0.1": false, "127.0.0.9": false, "::1": false, "0.0.0.0": true, "::": true, "172.17.0.1": true, "192.168.1.5": true,
	} {
		var stdout, stderr bytes.Buffer
		announce(&net.TCPAddr{IP: net.ParseIP(address), Port: 8899}, &stdout, &stderr)
		assert.Equal(t, warns, strings.Contains(stderr.String(), "can be reached from other computers"), address)
		assert.Contains(t, stdout.String(), ":8899\n", address)
	}
}
