package kev

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// inUse is a store with ten entries released on 2 January 2026.
func inUse(t *testing.T) *store {
	t.Helper()
	current, err := parse([]byte(feedOf("2026-01-02T00:00:00Z", 10, numbered(10)...)))
	require.NoError(t, err)
	s := &store{}
	s.current.Store(current)
	return s
}

func serve(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func TestUpdate_Refresh_TakesOverANewerCatalog(t *testing.T) {
	s := inUse(t)
	require.Empty(t, s.lookup("CVE-2026-1234"))
	var asked *http.Request
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		asked = r
		rows := append(numbered(8), row("CVE-2026-1234", "2026-01-03", "2026-01-24", "Known"))
		fmt.Fprint(w, feedOf("2026-01-03T00:00:00Z", 9, rows...))
	})

	replaced, err := s.refresh(t.Context(), server.Client(), server.URL+"/kev.json")

	require.NoError(t, err)
	assert.True(t, replaced)
	assert.Equal(t, []Entry{{CVE: "CVE-2026-1234", Added: "2026-01-03", Due: "2026-01-24", Ransomware: true}}, s.lookup("CVE-2026-1234"))
	assert.Empty(t, s.lookup("CVE-2020-1009"))
	assert.Equal(t, "GET /kev.json", asked.Method+" "+asked.URL.String())
	assert.Zero(t, asked.ContentLength)
}

func TestUpdate_Refresh_KeepsTheCatalogInUse(t *testing.T) {
	good := numbered(10)
	inTwoDays := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	broken := func(last string) string { return feedOf("2026-01-03T00:00:00Z", 10, append(numbered(9), last)...) }
	for name, tc := range map[string]struct{ body, err string }{
		"the same release":           {feedOf("2026-01-02T00:00:00Z", 1, row("CVE-2026-1234", "2026-01-03", "", "Known")), ""},
		"an older release":           {feedOf("2026-01-01T23:59:59Z", 10, good...), "is older than"},
		"a release of the future":    {feedOf(inTwoDays, 10, good...), "is dated in the future"},
		"too few entries":            {feedOf("2026-01-03T00:00:00Z", 8, numbered(8)...), "it holds 8 entries, the one in use 10"},
		"no entries":                 {feedOf("2026-01-03T00:00:00Z", 0), "it lists nothing"},
		"a count that does not hold": {feedOf("2026-01-03T00:00:00Z", 11, good...), "it announces 11 entries and holds 10"},
		"no version":                 {strings.Replace(feedOf("2026-01-03T00:00:00Z", 10, good...), `"test"`, `""`, 1), "it names no version"},
		"no release date":            {feedOf("", 10, good...), "its release date cannot be read"},
		"a page instead of JSON":     {"<html>Access denied</html>", "it cannot be read"},
		"JSON that breaks off":       {feedOf("2026-01-03T00:00:00Z", 10, good...)[:400], "it cannot be read"},
		"an id that is none":         {broken(row("CVE-2020-10x", "2020-05-01", "", "Known")), `"CVE-2020-10x" is not a CVE id`},
		"an id with text around it":  {broken(row("see CVE-2020-1009", "2020-05-01", "", "Known")), `"see CVE-2020-1009" is not a CVE id`},
		"an id listed twice":         {broken(row("CVE-2020-1000", "2020-05-01", "", "Known")), "it lists CVE-2020-1000 twice"},
		"a date added that is none":  {broken(row("CVE-2020-1009", "yesterday", "", "Known")), "the date CVE-2020-1009 was added cannot be read"},
		"a due date that is none":    {broken(row("CVE-2020-1009", "2020-05-01", "2020-13-01", "Known")), "the due date of CVE-2020-1009 cannot be read"},
		"more than 16 MiB":           {feedOf("2026-01-03T00:00:00Z", 10, good...) + strings.Repeat(" ", 16<<20), "it is larger than 16 MiB"},
	} {
		t.Run(name, func(t *testing.T) {
			s := inUse(t)
			server := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, tc.body) })

			replaced, err := s.refresh(t.Context(), server.Client(), server.URL)

			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.err)
			}
			assert.False(t, replaced)
			assert.Len(t, s.current.Load().entries, 10)
			assert.Equal(t, []Entry{{CVE: "CVE-2020-1009", Added: "2020-05-01", Due: "2020-05-15"}}, s.lookup("CVE-2020-1009"))
		})
	}
}

func TestUpdate_Refresh_TakesOnlyASuccessfulAnswer(t *testing.T) {
	s := inUse(t)
	server := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, feedOf("2026-01-03T00:00:00Z", 10, numbered(10)...))
	})

	_, err := s.refresh(t.Context(), server.Client(), server.URL)
	require.ErrorContains(t, err, "the server answered 403 Forbidden")

	server.Close()
	_, err = s.refresh(t.Context(), server.Client(), server.URL)
	require.ErrorContains(t, err, "failed to download the catalog")
	assert.Equal(t, "2026-01-02", s.current.Load().released.Format(time.DateOnly))
}

func TestUpdate_KeepCurrent_AsksAgainAfterAFailureUntilItIsStopped(t *testing.T) {
	logged := captureLog(t)
	s := inUse(t)
	var requests atomic.Int32
	server := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, feedOf("2026-01-03T00:00:00Z", 11, append(numbered(10), row("CVE-2026-1234", "2026-01-03", "", "Known"))...))
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		s.keepCurrent(ctx, server.Client(), server.URL, 10*time.Millisecond)
	}()

	require.Eventually(t, func() bool { return len(s.lookup("CVE-2026-1234")) == 1 }, 30*time.Second, 5*time.Millisecond)
	cancel()
	select {
	case <-stopped:
	case <-time.After(30 * time.Second):
		t.Fatal("KeepCurrent goes on after its context is done")
	}
	assert.Contains(t, logged(), "level=warning msg=\"the catalog of known exploited vulnerabilities was not updated\"")
	assert.Contains(t, logged(), "the server answered 502 Bad Gateway")
}

func TestUpdate_KeepCurrent_AsksNobodyWithoutAnAddress(t *testing.T) {
	logged := captureLog(t)
	client := &http.Client{Transport: refuse{t}}
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		KeepCurrent(t.Context(), client, "")
	}()

	select {
	case <-returned:
	case <-time.After(30 * time.Second):
		t.Fatal("KeepCurrent waits although it has nothing to download")
	}
	assert.Contains(t, logged(), "downloads of the catalog of known exploited vulnerabilities are off")
}

func TestUpdate_Refresh_LetsReadersGoOnMeanwhile(t *testing.T) {
	s := inUse(t)
	var release atomic.Int32
	server := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		released := time.Date(2026, 1, 2, 0, 0, int(release.Add(1)), 0, time.UTC).Format(time.RFC3339)
		fmt.Fprint(w, feedOf(released, 10, numbered(10)...))
	})
	var readers sync.WaitGroup
	done := make(chan struct{})
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
					assert.Len(t, s.lookup("CVE-2020-1000 CVE-2020-1009"), 2)
				}
			}
		})
	}

	for range 20 {
		replaced, err := s.refresh(t.Context(), server.Client(), server.URL)
		assert.NoError(t, err)
		assert.True(t, replaced)
	}
	close(done)
	readers.Wait()
}

type refuse struct{ t *testing.T }

func (r refuse) RoundTrip(request *http.Request) (*http.Response, error) {
	r.t.Errorf("unexpected request to %s", request.URL)
	return nil, http.ErrServerClosed
}

// captureLog collects what the package logs until the test ends.
func captureLog(t *testing.T) func() string {
	t.Helper()
	var mu sync.Mutex
	var lines bytes.Buffer
	logger := logrus.StandardLogger()
	out, formatter := logger.Out, logger.Formatter
	logrus.SetOutput(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return lines.Write(p)
	}))
	logrus.SetFormatter(&logrus.TextFormatter{DisableColors: true, DisableTimestamp: true})
	t.Cleanup(func() {
		logrus.SetOutput(out)
		logrus.SetFormatter(formatter)
	})
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return lines.String()
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
