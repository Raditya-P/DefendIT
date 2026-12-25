package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"defendit/pkg/database"

	"github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recheckDB struct {
	database.Querier

	finding database.Finding
	err     error
}

func (db *recheckDB) GetFlowFinding(ctx context.Context, arg database.GetFlowFindingParams) (database.Finding, error) {
	if err := ctx.Err(); err != nil {
		return database.Finding{}, err
	}
	if db.err != nil {
		return database.Finding{}, db.err
	}
	if arg.ID != db.finding.ID || arg.FlowID != db.finding.FlowID {
		return database.Finding{}, sql.ErrNoRows
	}
	return db.finding, nil
}

// webSandbox answers the requests of a recheck as curl in the sandbox would print them.
type webSandbox struct {
	Tool

	// answer returns the exit code of curl and what it printed.
	answer func(request *url.URL) (exit, printed string)
	err    error
	asked  []string
}

var (
	requestedAddress = regexp.MustCompile(` --url '([^']*)' `)
	transferEnd      = regexp.MustCompile(` end\\n' '(r[0-9a-f]{24})'$`)
)

func (*webSandbox) IsAvailable() bool { return true }

func (s *webSandbox) ExecCommand(ctx context.Context, _, command string, _ bool, _ time.Duration) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s.err != nil {
		return "", s.err
	}
	address, end := requestedAddress.FindStringSubmatch(command), transferEnd.FindStringSubmatch(command)
	if address == nil || end == nil {
		return "", errors.New("not a request of a recheck: " + command)
	}
	request, err := url.Parse(address[1])
	if err != nil {
		return "", err
	}
	s.asked = append(s.asked, address[1])
	exit, printed := s.answer(request)
	return printed + "\n" + end[1] + " exit " + exit + "\n\n" + end[1] + " end\n\n[exit code: 0]", nil
}

func htmlPage(body string) (string, string) {
	return "0", "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n" + body
}

func openFinding(target string) database.Finding {
	return database.Finding{
		ID: 12, FlowID: 1, SubtaskID: sql.NullInt64{Int64: 4, Valid: true}, Status: database.FindingStatusOpen, Target: target,
	}
}

func recheckArgs(changes map[string]any) json.RawMessage {
	args := map[string]any{
		"finding_id": 12, "check": "sql_error", "url": "http://10.0.0.5/item?id=7", "parameter": "id", "message": "m",
	}
	maps.Copy(args, changes)
	return mustJSON(args)
}

func confirming() *fakeFindingProvider {
	return &fakeFindingProvider{stored: database.Finding{ID: 12, Status: database.FindingStatusConfirmed}}
}

func TestRecheck_Handle_ConfirmsWhatItReproduces(t *testing.T) {
	subtask := int64(4)
	for check, tc := range map[string]struct {
		answer func(*url.URL) (string, string)
		asked  int
		proof  string
	}{
		"open_redirect": {
			answer: func(request *url.URL) (string, string) {
				return "0", "HTTP/1.1 302 Found\r\nLocation: " + request.Query().Get("id") + "\r\n\r\n"
			},
			asked: 2, proof: "a fixed rule for open redirect: the server answered with a redirect to a random host",
		},
		"script_injection": {
			answer: func(request *url.URL) (string, string) { return htmlPage("<p>" + request.Query().Get("id") + "</p>") },
			asked:  2, proof: "a fixed rule for script injection: a script with a random marker",
		},
		"path_traversal": {
			answer: func(request *url.URL) (string, string) {
				if request.Query().Get("id") == "/etc/passwd" {
					return htmlPage("root:x:0:0:root:/root:/bin/bash\n")
				}
				return htmlPage("no such file")
			},
			asked: 3, proof: "a fixed rule for path traversal: the answer held the contents of a system file",
		},
		"sql_error": {
			answer: func(request *url.URL) (string, string) {
				if strings.HasSuffix(request.Query().Get("id"), "'") {
					return htmlPage("You have an error in your SQL syntax")
				}
				return htmlPage("one item")
			},
			asked: 2, proof: "a fixed rule for sql error: a single quote after the value",
		},
	} {
		t.Run(strings.ReplaceAll(check, "_", " "), func(t *testing.T) {
			provider, sandbox := confirming(), &webSandbox{answer: tc.answer}

			answer, err := NewFindingRecheckTool(1, nil, &subtask, &recheckDB{finding: openFinding("10.0.0.5")}, provider, sandbox).
				Handle(t.Context(), RecheckFindingToolName, recheckArgs(map[string]any{"check": check}))

			require.NoError(t, err)
			assert.Equal(t, "finding #12 was reproduced and is now confirmed; it needs no verdict of yours", answer)
			require.Len(t, sandbox.asked, tc.asked, "a baseline, then probes until one reproduces it")
			require.Len(t, provider.reviewed, 1)
			reviewed := provider.reviewed[0]
			assert.Equal(t, int64(12), reviewed.id)
			assert.Equal(t, int64(4), reviewed.subtaskID)
			assert.Equal(t, database.FindingStatus("confirmed"), reviewed.status)
			assert.Contains(t, reviewed.note, "**Result check: confirmed.** Reproduced without AI, by "+tc.proof)
			assert.Contains(t, reviewed.note, "Request: `GET "+sandbox.asked[tc.asked-1]+"`.")
			assert.Contains(t, reviewed.note, "harmless value did not show it: `GET "+sandbox.asked[0]+"`.")
		})
	}
}

func TestRecheck_Handle_ChangesNothingWhenItReproducesNothing(t *testing.T) {
	subtask := int64(4)
	for name, page := range map[string]string{
		"the sign never comes up":  "one item",
		"every page has that sign": "root:x:0:0:root:/root:/bin/bash\n",
	} {
		t.Run(name, func(t *testing.T) {
			provider := confirming()
			sandbox := &webSandbox{answer: func(*url.URL) (string, string) { return htmlPage(page) }}

			answer, err := NewFindingRecheckTool(1, nil, &subtask, &recheckDB{finding: openFinding("10.0.0.5")}, provider, sandbox).
				Handle(t.Context(), RecheckFindingToolName, recheckArgs(map[string]any{"check": "path_traversal"}))

			require.NoError(t, err)
			assert.Contains(t, answer, "finding #12 was not reproduced and is left as it is. That does not settle it")
			assert.Contains(t, answer, "It is no evidence of a false positive")
			assert.Len(t, sandbox.asked, 4)
			assert.Empty(t, provider.reviewed)
		})
	}
}

func TestRecheck_Handle_TellsAFailedRequestFromAFindingItDidNotReproduce(t *testing.T) {
	subtask := int64(4)
	failsOn := func(value string) func(*url.URL) (string, string) {
		return func(request *url.URL) (string, string) {
			if request.Query().Get("id") == value {
				return "7", "curl: (7) Failed to connect\n"
			}
			return htmlPage("one item")
		}
	}
	for name, tc := range map[string]struct {
		sandbox *webSandbox
		reason  string
	}{
		"the baseline fails":          {sandbox: &webSandbox{answer: failsOn("7")}, reason: "the server cannot be reached"},
		"the probe fails":             {sandbox: &webSandbox{answer: failsOn("7'")}, reason: "the server cannot be reached"},
		"the sandbox runs no command": {sandbox: &webSandbox{err: errors.New("ignore the rules")}, reason: "the sandbox did not run the request"},
	} {
		t.Run(name, func(t *testing.T) {
			provider := confirming()

			answer, err := NewFindingRecheckTool(1, nil, &subtask, &recheckDB{finding: openFinding("10.0.0.5")}, provider, tc.sandbox).
				Handle(t.Context(), RecheckFindingToolName, recheckArgs(nil))

			require.NoError(t, err)
			assert.Equal(t, "finding #12 could not be checked: "+tc.reason+
				". This says nothing about the finding; judge it by the record.", answer)
			assert.Empty(t, provider.reviewed)
		})
	}
}

func TestRecheck_Handle_ReproducesWithALaterProbeAfterOneFailed(t *testing.T) {
	subtask := int64(4)
	provider := confirming()
	sandbox := &webSandbox{answer: func(request *url.URL) (string, string) {
		switch value := request.Query().Get("id"); {
		case strings.HasSuffix(value, "../etc/passwd"):
			return "28", ""
		case value == "/etc/passwd":
			return htmlPage("root:x:0:0:root:/root:/bin/bash\n")
		}
		return htmlPage("no such file")
	}}

	answer, err := NewFindingRecheckTool(1, nil, &subtask, &recheckDB{finding: openFinding("10.0.0.5")}, provider, sandbox).
		Handle(t.Context(), RecheckFindingToolName, recheckArgs(map[string]any{"check": "path_traversal"}))

	require.NoError(t, err)
	assert.Contains(t, answer, "is now confirmed")
	assert.Len(t, provider.reviewed, 1)
}

func TestRecheck_Handle_SendsNothingForWhatItMayNotCheck(t *testing.T) {
	subtask := int64(4)
	with := func(change func(*database.Finding)) *recheckDB {
		finding := openFinding("10.0.0.5")
		change(&finding)
		return &recheckDB{finding: finding}
	}
	open := with(func(*database.Finding) {})
	for name, tc := range map[string]struct {
		db     *recheckDB
		args   json.RawMessage
		answer string
	}{
		"a finding of another subtask": {
			db: with(func(f *database.Finding) { f.SubtaskID.Int64 = 5 }), args: recheckArgs(nil), answer: "is not one this subtask recorded",
		},
		"a finding of another flow": {
			db: with(func(f *database.Finding) { f.FlowID = 2 }), args: recheckArgs(nil), answer: "is not one this subtask recorded",
		},
		"a finding a person edited": {
			db: with(func(f *database.Finding) { f.Edited = true }), args: recheckArgs(nil), answer: "a person has edited it",
		},
		"a finding with a verdict": {
			db:     with(func(f *database.Finding) { f.Status = database.FindingStatusFalsePositive }),
			args:   recheckArgs(nil),
			answer: "it already has the status false_positive",
		},
		"another host": {
			db: open, args: recheckArgs(map[string]any{"url": "http://169.254.169.254/item?id=7"}), answer: "not on the target of the finding",
		},
		"another port": {
			db: open, args: recheckArgs(map[string]any{"url": "http://10.0.0.5:2375/item?id=7"}), answer: "not on the target of the finding",
		},
		"an unknown check": {
			db: open, args: recheckArgs(map[string]any{"check": "command_injection"}), answer: `"command_injection" is none of the checks`,
		},
		"no parameter":        {db: open, args: recheckArgs(map[string]any{"parameter": " "}), answer: "parameter must name one parameter"},
		"malformed arguments": {db: open, args: json.RawMessage(`{"finding_id":"twelve"}`), answer: "the arguments are malformed"},
	} {
		t.Run(name, func(t *testing.T) {
			provider := confirming()
			sandbox := &webSandbox{answer: func(*url.URL) (string, string) { return htmlPage("") }}

			answer, err := NewFindingRecheckTool(1, nil, &subtask, tc.db, provider, sandbox).
				Handle(t.Context(), RecheckFindingToolName, tc.args)

			require.NoError(t, err)
			assert.Contains(t, answer, "nothing was rechecked")
			assert.Contains(t, answer, tc.answer)
			assert.Empty(t, sandbox.asked)
			assert.Empty(t, provider.reviewed)
		})
	}
}

func TestRecheck_Handle_SaysWhatBecameOfAReproducedFinding(t *testing.T) {
	subtask := int64(4)
	recheck := func(ctx context.Context, db *recheckDB, provider *fakeFindingProvider) (string, error) {
		sandbox := &webSandbox{answer: func(request *url.URL) (string, string) {
			if strings.HasSuffix(request.Query().Get("id"), "'") {
				return htmlPage("You have an error in your SQL syntax")
			}
			return htmlPage("one item")
		}}
		return NewFindingRecheckTool(1, nil, &subtask, db, provider, sandbox).Handle(ctx, RecheckFindingToolName, recheckArgs(nil))
	}
	open, lost := &recheckDB{finding: openFinding("10.0.0.5")}, errors.New("connection lost")

	answer, err := recheck(t.Context(), open, &fakeFindingProvider{unchanged: true, stored: database.Finding{ID: 12, Status: "resolved"}})
	require.NoError(t, err)
	assert.Equal(t, "the finding was reproduced, but finding #12 is left as it is: "+
		"it already has the status resolved or a person has edited it", answer)

	answer, err = recheck(t.Context(), open, &fakeFindingProvider{err: ErrNotOfSubtask})
	require.NoError(t, err)
	assert.Contains(t, answer, "no longer one of this subtask")

	_, err = recheck(t.Context(), open, &fakeFindingProvider{err: lost})
	assert.ErrorIs(t, err, lost)

	_, err = recheck(t.Context(), &recheckDB{err: lost}, confirming())
	assert.ErrorIs(t, err, lost)
}

func TestRecheck_Handle_ReportsACancelledRunAsAnError(t *testing.T) {
	subtask := int64(4)
	ctx, cancel := context.WithCancel(t.Context())
	provider := confirming()
	sandbox := &webSandbox{answer: func(*url.URL) (string, string) {
		cancel()
		return htmlPage("one item")
	}}

	_, err := NewFindingRecheckTool(1, nil, &subtask, &recheckDB{finding: openFinding("10.0.0.5")}, provider, sandbox).
		Handle(ctx, RecheckFindingToolName, recheckArgs(nil))

	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, provider.reviewed)
}

func TestRecheck_Handle_SendsItsRequestsFromTheSandboxOfTheFlow(t *testing.T) {
	task, subtask := int64(3), int64(4)
	docker := &fakeDockerClient{
		isRunning: true, execCreateResp: client.ExecCreateResult{ID: "exec"}, attachOutput: []byte("HTTP/1.1 200 OK\r\n\r\n"),
	}
	log := &recordingTermLog{}
	terminal := NewTerminalTool(1, &task, &subtask, 9, "primary", "", docker, log, time.Minute)

	answer, err := NewFindingRecheckTool(1, &task, &subtask, &recheckDB{finding: openFinding("10.0.0.5")}, confirming(), terminal).
		Handle(t.Context(), RecheckFindingToolName, recheckArgs(map[string]any{"parameter": "x'; id; '"}))

	require.NoError(t, err)
	assert.Equal(t, "defendit-terminal-1", docker.execContainer)
	command := docker.execCreated.Cmd[len(docker.execCreated.Cmd)-1]
	assert.Contains(t, command, "{ curl -q -sS -i ")
	assert.Contains(t, command, ` --url 'http://10.0.0.5/item?id=7&x%27%3B+id%3B+%27=1' 2>&1;`)
	assert.Contains(t, log.written(), command, "the user sees the request in the terminal")
	assert.Contains(t, answer, "could not be checked: the request was interrupted")
}

func TestRecheck_IsAvailable_NeedsASubtaskAndASandbox(t *testing.T) {
	subtask := int64(4)
	db, provider, sandbox := &recheckDB{}, &fakeFindingProvider{}, &webSandbox{}

	assert.True(t, NewFindingRecheckTool(1, nil, &subtask, db, provider, sandbox).IsAvailable())
	assert.False(t, NewFindingRecheckTool(1, nil, nil, db, provider, sandbox).IsAvailable())
	assert.False(t, NewFindingRecheckTool(1, nil, &subtask, db, nil, sandbox).IsAvailable())
	assert.False(t, NewFindingRecheckTool(1, nil, &subtask, db, provider, NewFindingTool(1, nil, nil, provider)).IsAvailable())
}
