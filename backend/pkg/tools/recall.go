package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"defendit/pkg/database"
)

const (
	recallDefaultCalls = 10
	recallMaxCalls     = 20
	recallWords        = 5
	recallExcerpts     = 3
	// Bytes around a match, and of the arguments, that a search result shows per call.
	recallContext   = 100
	recallArguments = 300
	recallMaxSearch = 14 * 1024

	recallDefaultPage = 8 * 1024
	recallMaxPage     = 16 * 1024
)

var terminalEscapes = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// recallTool looks up the recorded tool calls of one flow; every query names that flow.
type recallTool struct {
	flowID int64
	db     database.Querier
}

func NewRecallTool(flowID int64, db database.Querier) Tool {
	return &recallTool{flowID: flowID, db: db}
}

func (t *recallTool) IsAvailable() bool { return t.db != nil }

func (t *recallTool) Handle(ctx context.Context, name string, args json.RawMessage) (string, error) {
	switch name {
	case SearchToolCallsToolName:
		var action SearchToolCallsAction
		if err := json.Unmarshal(args, &action); err != nil {
			return fmt.Sprintf("invalid arguments: %v", err), nil
		}
		return t.search(ctx, action)
	case ReadToolCallToolName:
		var action ReadToolCallAction
		if err := json.Unmarshal(args, &action); err != nil {
			return fmt.Sprintf("invalid arguments: %v", err), nil
		}
		return t.read(ctx, action)
	}
	return "", fmt.Errorf("unknown tool %s", name)
}

func (t *recallTool) search(ctx context.Context, action SearchToolCallsAction) (string, error) {
	words := searchWords(action.Query)
	params := database.SearchFlowToolcallsParams{
		FlowID:  t.flowID,
		Tool:    strings.TrimSpace(action.Tool),
		MaxRows: recallDefaultCalls,
	}
	if action.SubtaskID != nil {
		params.SubtaskID = action.SubtaskID.Int64()
	}
	if action.BeforeID != nil {
		params.BeforeID = action.BeforeID.Int64()
	}
	if limit := action.Limit.Int(); limit > 0 {
		params.MaxRows = int64(min(limit, recallMaxCalls))
	}
	var err error
	if params.Since, err = searchTime(action.Since); err != nil {
		return fmt.Sprintf("invalid since: %v", err), nil
	}
	if params.Until, err = searchTime(action.Until); err != nil {
		return fmt.Sprintf("invalid until: %v", err), nil
	}
	patterns := []*string{&params.Word1, &params.Word2, &params.Word3, &params.Word4, &params.Word5}
	for i, pattern := range patterns {
		*pattern = "%"
		if i < len(words) {
			*pattern = "%" + likeEscaper.Replace(words[i]) + "%"
		}
	}

	calls, err := t.db.SearchFlowToolcalls(ctx, params)
	if err != nil {
		return "", fmt.Errorf("failed to search tool calls: %w", err)
	}
	if len(calls) == 0 {
		return "No recorded tool call of this flow matches. Try fewer or other words, or drop a filter.", nil
	}

	var out strings.Builder
	fmt.Fprintf(&out, "Matching tool calls, newest first. Open one with %s.\n", ReadToolCallToolName)
	shown := 0
	for _, call := range calls {
		entry := searchEntry(call, words)
		if shown > 0 && out.Len()+len(entry) > recallMaxSearch {
			break
		}
		out.WriteString(entry)
		shown++
	}
	if shown < len(calls) || len(calls) == int(params.MaxRows) {
		fmt.Fprintf(&out, "\nThere may be older matches: search again with before_id=%d.\n", calls[shown-1].ID)
	}
	return out.String(), nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// searchWords keeps the longest words, which narrow a search the most.
func searchWords(query string) []string {
	words := strings.Fields(query)
	slices.SortStableFunc(words, func(a, b string) int { return len(b) - len(a) })
	return words[:min(len(words), recallWords)]
}

func searchTime(value string) (sql.NullTime, error) {
	if strings.TrimSpace(value) == "" {
		return sql.NullTime{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return sql.NullTime{}, fmt.Errorf("want an RFC 3339 time such as 2026-01-31T15:04:05Z: %w", err)
	}
	return sql.NullTime{Time: parsed, Valid: true}, nil
}

func callHeader(call database.Toolcall) string {
	var out strings.Builder
	fmt.Fprintf(&out, "#%d %s %s", call.ID, call.Name, call.Status)
	if call.TaskID.Valid {
		fmt.Fprintf(&out, ", task %d", call.TaskID.Int64)
	}
	if call.SubtaskID.Valid {
		fmt.Fprintf(&out, " subtask %d", call.SubtaskID.Int64)
	}
	if call.CreatedAt.Valid {
		fmt.Fprintf(&out, ", %s", call.CreatedAt.Time.UTC().Format(time.RFC3339))
	}
	fmt.Fprintf(&out, ", ran %.0fs, output %d bytes", call.DurationSeconds, len(call.Result))
	if call.Summarized {
		out.WriteString(" (stored as a summary)")
	}
	return out.String()
}

func searchEntry(call database.Toolcall, words []string) string {
	arguments := canonicalArguments(call.Args)
	out := fmt.Sprintf("\n%s\nargs: %s\n", callHeader(call), shorten(arguments, recallArguments))
	for _, excerpt := range excerpts(terminalEscapes.ReplaceAllString(call.Result, ""), words) {
		out += "match: " + excerpt + "\n"
	}
	return out
}

// excerpts returns short pieces of text around the matches of words, or its beginning.
func excerpts(text string, words []string) []string {
	var found []string
	end := 0
	if len(words) > 0 {
		quoted := make([]string, len(words))
		for i, word := range words {
			quoted[i] = regexp.QuoteMeta(word)
		}
		pattern := regexp.MustCompile("(?i)" + strings.Join(quoted, "|"))
		for _, match := range pattern.FindAllStringIndex(text, -1) {
			if len(found) == recallExcerpts {
				break
			}
			if match[0] < end {
				continue
			}
			start := runeStart(text, max(match[0]-recallContext, 0))
			end = runeStart(text, min(match[1]+recallContext, len(text)))
			found = append(found, oneLine(text[start:end]))
		}
	}
	if len(found) == 0 && text != "" {
		found = []string{shorten(oneLine(text), 2*recallContext)}
	}
	return found
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

func runeStart(text string, at int) int {
	for at > 0 && at < len(text) && !utf8.RuneStart(text[at]) {
		at--
	}
	return at
}

func shorten(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:runeStart(text, limit)] + "…"
}

func (t *recallTool) read(ctx context.Context, action ReadToolCallAction) (string, error) {
	call, err := t.db.GetFlowToolcall(ctx, database.GetFlowToolcallParams{ID: action.ID.Int64(), FlowID: t.flowID})
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Sprintf("This flow has no tool call #%d.", action.ID.Int64()), nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get tool call: %w", err)
	}

	document := fmt.Sprintf("Arguments:\n%s\n\nOutput:\n%s",
		canonicalArguments(call.Args), terminalEscapes.ReplaceAllString(call.Result, ""))
	page := recallDefaultPage
	if limit := action.Limit.Int(); limit > 0 {
		page = min(max(limit, utf8.UTFMax), recallMaxPage)
	}
	offset := 0
	if action.Offset != nil {
		offset = min(max(action.Offset.Int(), 0), len(document))
	}
	offset = runeStart(document, offset)
	end := runeStart(document, min(offset+page, len(document)))

	out := fmt.Sprintf("%s\nbytes %d-%d of %d\n\n%s", callHeader(call), offset, end, len(document), document[offset:end])
	if end < len(document) {
		out += fmt.Sprintf("\n\n[more: call again with offset=%d]", end)
	}
	return out, nil
}
