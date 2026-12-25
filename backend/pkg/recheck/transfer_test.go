package recheck

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransfer_Command_KeepsAHostileAddressOneWord(t *testing.T) {
	plan, err := NewPlan(SQLError, "10.0.0.5", "http://10.0.0.5/a';id;'$(id)&b?x=$(id)'|id #", "p';id;`id`", "rmark")
	require.NoError(t, err)

	command := Command(plan.Probes[0], "rend")

	assert.Contains(t, command,
		` --url 'http://10.0.0.5/a'\'';id;'\''$(id)&b?p%27%3Bid%3B%60id%60=1%27&x=%24%28id%29%27%7Cid+' 2>&1;`)
}

// sandbox runs a command as the sandbox does, apart from Docker.
func sandbox(t *testing.T, command string, needs ...string) string {
	t.Helper()
	for _, name := range append(needs, "sh") {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s is not installed", name)
		}
	}
	run := exec.CommandContext(t.Context(), "sh", "-c", command)
	run.Dir = t.TempDir()
	output, err := run.CombinedOutput()
	require.NoError(t, err, string(output))
	return string(output)
}

func TestTransfer_Command_HandsTheAddressToCurlUnchanged(t *testing.T) {
	const address = "http://10.0.0.5/'; echo injected; '$(echo injected)`echo injected`\"&&echo injected|cat #*[1-3]{a,b}"

	// A function takes the place of curl and prints its last argument.
	output := sandbox(t, `curl() { for last in "$@"; do :; done; printf 'HTTP/1.1 200 OK\n\n%s' "$last"; }; `+Command(address, "rend"))
	response, err := ParseResponse(output, "rend")

	require.NoError(t, err)
	assert.Equal(t, address, response.Body)
}

func TestTransfer_Command_BringsBackTheAnswerOfARealServer(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.RequestURI)
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, "/next", http.StatusFound)
		case "/long":
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, strings.Repeat("x", 300_000))
		default:
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, "<p>%s</p>", r.URL.Query().Get("q"))
		}
	}))
	defer server.Close()

	page, err := ParseResponse(sandbox(t, Command(server.URL+"/a?q=%3Cb%3E", "rend"), "curl"), "rend")
	require.NoError(t, err)
	assert.Equal(t, 200, page.Status)
	assert.Equal(t, "text/html", page.Header.Get("Content-Type"))
	assert.Equal(t, "<p><b></p>", page.Body)
	assert.False(t, page.Truncated)

	away, err := ParseResponse(sandbox(t, Command(server.URL+"/away", "rend"), "curl"), "rend")
	require.NoError(t, err)
	assert.Equal(t, 302, away.Status)
	assert.Equal(t, "/next", away.Header.Get("Location"))

	_, err = ParseResponse(sandbox(t, Command(server.URL+"/a[1-2]", "rend"), "curl"), "rend")
	require.NoError(t, err)

	long, err := ParseResponse(sandbox(t, Command(server.URL+"/long", "rend"), "curl"), "rend")
	require.NoError(t, err)
	assert.True(t, long.Truncated)
	assert.Less(t, len(long.Body), 262_144)
	assert.Greater(t, len(long.Body), 250_000)

	assert.Equal(t, []string{"GET /a?q=%3Cb%3E", "GET /away", "GET /a[1-2]", "GET /long"}, asked,
		"no redirect is followed and no pattern is expanded")
}

func TestTransfer_ParseResponse_ReadsTheFinalAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		output string
		want   Response
	}{
		"through a terminal": {
			output: "HTTP/1.1 200 OK\r\r\nContent-Type: text/html\r\r\n\r\r\na\r\nb\r\nrend exit 0\r\n\r\nrend end\r\n\n[exit code: 0]",
			want:   Response{Status: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: "a\nb"},
		},
		"after an interim answer": {
			output: "HTTP/1.1 103 Early Hints\nLink: </a.css>\n\nHTTP/2 302 \nlocation: /a:b\n\n\nrend exit 0\n\nrend end\n",
			want:   Response{Status: 302, Header: http.Header{"Location": {"/a:b"}}},
		},
		"cut short": {
			output: "HTTP/1.1 200 OK\n\nabc\nrend end\n",
			want:   Response{Status: 200, Header: http.Header{}, Body: "abc", Truncated: true},
		},
		"cut within the exit code": {
			output: "HTTP/1.1 200 OK\n\nabc\nrend exit 5\nrend end\n",
			want:   Response{Status: 200, Header: http.Header{}, Body: "abc", Truncated: true},
		},
		"with an end the page made up": {
			output: "HTTP/1.1 200 OK\n\nabc\nother exit 7\n\nother end\nd\nrend exit 0\n\nrend end\n",
			want:   Response{Status: 200, Header: http.Header{}, Body: "abc\nother exit 7\n\nother end\nd"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ParseResponse(tc.output, "rend")

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTransfer_ParseResponse_SaysWhyThereIsNoAnswer(t *testing.T) {
	for name, tc := range map[string]struct{ output, wantErr string }{
		"interrupted":             {output: "HTTP/1.1 200 OK\n\nabc", wantErr: "the request was interrupted"},
		"no route":                {output: "curl: (7) Failed to connect\n\nrend exit 7\n\nrend end\n", wantErr: "the server cannot be reached"},
		"half of an answer":       {output: "HTTP/1.1 200 OK\n\nabc\nrend exit 28\n\nrend end\n", wantErr: "did not answer in time"},
		"without curl":            {output: "sh: 1: curl: not found\n\nrend exit 127\n\nrend end\n", wantErr: "curl is not installed"},
		"another failure":         {output: "\nrend exit 99\n\nrend end\n", wantErr: "curl failed with exit code 99"},
		"an answer of no web app": {output: "SSH-2.0-OpenSSH\n\nrend exit 0\n\nrend end\n", wantErr: "not HTTP"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseResponse(tc.output, "rend")

			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}
