package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerification_Validate_TakesARefusalOnlyWithAProblem(t *testing.T) {
	for name, tc := range map[string]struct {
		args     string
		wantErr  string
		problems Strings
	}{
		"accepted":                   {args: `{"accepted":true,"summary":"ok"}`, problems: Strings{}},
		"refused with a problem":     {args: `{"accepted":false,"summary":"no","problems":[" ","no scan"]}`, problems: Strings{"no scan"}},
		"refused without one":        {args: `{"accepted":false,"summary":"no"}`, wantErr: "problems must say"},
		"refused with blank ones":    {args: `{"accepted":false,"summary":"no","problems":["  "]}`, wantErr: "problems must say"},
		"without a verdict":          {args: `{"summary":"ok"}`, wantErr: "accepted is required"},
		"without a summary":          {args: `{"accepted":true,"summary":" "}`, wantErr: "summary is required"},
		"a problem as a single text": {args: `{"accepted":false,"summary":"no","problems":"no scan"}`, problems: Strings{"no scan"}},
	} {
		t.Run(name, func(t *testing.T) {
			var verdict VerificationResult
			require.NoError(t, json.Unmarshal([]byte(tc.args), &verdict))

			err := verdict.Validate()

			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.problems, verdict.Problems)
		})
	}
}

func reviewArgs(verdict, reason string) json.RawMessage {
	return mustJSON(map[string]any{"finding_id": 12, "verdict": verdict, "reason": reason, "message": "m"})
}

func TestVerification_Handle_GivesAFindingItsVerdictWithTheReason(t *testing.T) {
	subtask := int64(4)
	for name, tc := range map[string]struct {
		verdict string
		want    []reviewedFinding
		answer  string
	}{
		"confirmed": {
			verdict: "confirmed", answer: "finding #12 is now confirmed",
			want: []reviewedFinding{{12, 4, "confirmed", "**Result check: confirmed.** The output shows it."}},
		},
		"false positive": {
			verdict: "false_positive", answer: "finding #12 is now confirmed",
			want: []reviewedFinding{{12, 4, "false_positive", "**Result check: false positive.** The output shows it."}},
		},
		"unsure changes nothing": {verdict: "unsure", answer: "finding #12 is left as it is"},
		"an unknown verdict":     {verdict: "maybe", answer: "the verdict was not stored"},
	} {
		t.Run(name, func(t *testing.T) {
			provider := &fakeFindingProvider{stored: database.Finding{ID: 12, Status: database.FindingStatusConfirmed}}

			answer, err := NewFindingReviewTool(1, nil, &subtask, provider).
				Handle(t.Context(), ReviewFindingToolName, reviewArgs(tc.verdict, " The output shows it. "))

			require.NoError(t, err)
			assert.Contains(t, answer, tc.answer)
			assert.Equal(t, tc.want, provider.reviewed)
		})
	}
}

func TestVerification_Handle_SaysWhyAVerdictWasNotStored(t *testing.T) {
	subtask := int64(4)
	for name, tc := range map[string]struct {
		provider *fakeFindingProvider
		reason   string
		answer   string
	}{
		"no reason":          {provider: &fakeFindingProvider{}, reason: "  ", answer: "fill in reason"},
		"another subtask":    {provider: &fakeFindingProvider{err: ErrNotOfSubtask}, reason: "r", answer: "is not one this subtask recorded"},
		"edited by a person": {provider: &fakeFindingProvider{unchanged: true, stored: database.Finding{ID: 12, Status: database.FindingStatusOpen}}, reason: "r", answer: "left as it is"},
		"a very long reason": {provider: &fakeFindingProvider{stored: database.Finding{ID: 12}}, reason: strings.Repeat("ы", 1500), answer: "is now"},
	} {
		t.Run(name, func(t *testing.T) {
			answer, err := NewFindingReviewTool(1, nil, &subtask, tc.provider).
				Handle(t.Context(), ReviewFindingToolName, reviewArgs("confirmed", tc.reason))

			require.NoError(t, err)
			assert.Contains(t, answer, tc.answer)
			if name == "a very long reason" {
				assert.Equal(t, "**Result check: confirmed.** "+strings.Repeat("ы", 1000)+"…", tc.provider.reviewed[0].note)
			}
		})
	}

	lost := errors.New("connection lost")
	_, err := NewFindingReviewTool(1, nil, &subtask, &fakeFindingProvider{err: lost}).
		Handle(t.Context(), ReviewFindingToolName, reviewArgs("confirmed", "r"))
	assert.ErrorIs(t, err, lost)
}

func TestVerification_GetVerifierExecutor_OffersOnlyWhatReadsAndJudges(t *testing.T) {
	handler := ExecutorHandler(func(context.Context, string, json.RawMessage) (string, error) { return "", nil })
	db := &fakeContainerDB{row: &database.Container{ID: 1, LocalID: sql.NullString{String: "primary", Valid: true}}}
	fte := profileExecutor(t, db)
	fte.cfg.ScraperPrivateURL = "https://scraper"
	fte.fp, fte.ap = &fakeFindingProvider{}, &fakeAttackProvider{}

	executor, err := fte.GetVerifierExecutor(VerifierExecutorConfig{TaskID: 1, SubtaskID: 2, Result: handler})
	require.NoError(t, err)

	var offered []string
	for _, tool := range executor.Tools() {
		offered = append(offered, tool.Function.Name)
	}
	assert.ElementsMatch(t, []string{
		"verification_result", "search_tool_calls", "read_tool_call", "search_attack_chain",
		"terminal", "file", "browser", "review_finding", "recheck_finding",
	}, offered)
	assert.Equal(t, []string{"verification_result"}, executor.GetBarrierToolNames())
}
