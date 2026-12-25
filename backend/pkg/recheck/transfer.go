package recheck

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// CommandTimeout is what a runner should give Command. It is longer than what the request may take,
// so that curl ends first and says why.
const CommandTimeout = 30 * time.Second

// Command is the shell command that sends one GET request to address, follows no redirect and
// prints the answer. boundary marks the end of the answer; the page never learns it.
func Command(address, boundary string) string {
	// -q must come first to keep curl from reading a .curlrc of the sandbox. head bounds the answer,
	// because --max-filesize does not in every version when the server names no length.
	return `{ curl -q -sS -i --globoff --path-as-is --insecure --suppress-connect-headers` +
		` --proto '=http,https' --connect-timeout 5 --max-time 15 --url ` + quote(address) +
		` 2>&1; printf '\n%s exit %s\n' ` + quote(boundary) + ` "$?"; } | head -c 262144;` +
		` printf '\n%s end\n' ` + quote(boundary)
}

// quote makes one literal word of text for a POSIX shell.
func quote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

var statusLine = regexp.MustCompile(`^HTTP/[0-9.]+ ([0-9]{3})\b`)

// ParseResponse reads what Command printed. Carriage returns are dropped, because the terminal of
// the sandbox adds some of its own.
func ParseResponse(output, boundary string) (Response, error) {
	answer, _, ended := strings.Cut(strings.ReplaceAll(output, "\r", ""), "\n"+boundary+" end\n")
	if !ended {
		return Response{}, errors.New("the request was interrupted")
	}

	response := Response{Header: http.Header{}}
	answer, exit, exited := strings.Cut(answer, "\n"+boundary+" exit ")
	if exited && strings.HasSuffix(exit, "\n") {
		if code := strings.TrimSpace(exit); code != "0" {
			return Response{}, errors.New(failure(code))
		}
	} else {
		response.Truncated = true
	}

	for {
		var head string
		head, answer, _ = strings.Cut(answer, "\n\n")
		lines := strings.Split(head, "\n")
		status := statusLine.FindStringSubmatch(lines[0])
		if status == nil {
			return Response{}, errors.New("the answer is not HTTP")
		}
		if status[1][0] == '1' {
			continue // an interim answer; the final one follows
		}
		response.Status, _ = strconv.Atoi(status[1])
		for _, line := range lines[1:] {
			if name, value, ok := strings.Cut(line, ":"); ok {
				response.Header.Add(strings.TrimSpace(name), strings.TrimSpace(value))
			}
		}
		response.Body = answer
		return response, nil
	}
}

// failure words the exit codes of curl. What curl printed is left out: a page may have a part in it.
func failure(code string) string {
	switch code {
	case "6":
		return "the host name does not resolve"
	case "7":
		return "the server cannot be reached"
	case "28":
		return "the server did not answer in time"
	case "35":
		return "the TLS handshake failed"
	case "52", "56":
		return "the server closed the connection without a full answer"
	case "127":
		return "curl is not installed in the sandbox"
	}
	return fmt.Sprintf("curl failed with exit code %s", code)
}
