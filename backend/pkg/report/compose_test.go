package report

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type exchange struct{ system, user string }

// scriptedModel answers in order and fails the test's expectations once its script runs out.
func scriptedModel(calls *[]exchange, answers ...any) Completer {
	return func(ctx context.Context, system, user string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		index := len(*calls)
		*calls = append(*calls, exchange{system, user})
		if index >= len(answers) {
			return "", errors.New("unexpected call")
		}
		if err, failed := answers[index].(error); failed {
			return "", err
		}
		return answers[index].(string), nil
	}
}

func TestCompose_Compose_AsksForEachSectionOverTheWholeRecord(t *testing.T) {
	var calls []exchange
	in := engagement(TemplateClient)
	in.Language = "Indonesian"

	got, err := Compose(t.Context(), scriptedModel(&calls,
		"<think>hmm</think>\n## Executive Summary\n\nOne problem.", "```markdown\nOnly the shop.\n```", "Fix it."), in)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"summary": "One problem.", "approach": "Only the shop.", "recommendations": "Fix it."}, got)
	require.Len(t, calls, 3)
	for i, title := range []string{"Executive Summary", "Scope and Approach", "Recommendations"} {
		assert.Contains(t, calls[i].system, "Write in Indonesian.")
		assert.Contains(t, calls[i].user, "Section: "+title+"\n")
		assert.Contains(t, calls[i].user, "Findings: 3 in total, 2 critical, 1 low")
		assert.Contains(t, calls[i].user, "Full read of the database.")
		assert.Contains(t, calls[i].user, "## Subtask: Try injections [failed]\nResult: One hit")
	}
}

func TestCompose_Compose_KeepsTheOtherSectionsWhenOneFails(t *testing.T) {
	var calls []exchange

	got, err := Compose(t.Context(), scriptedModel(&calls, "One problem.", errors.New("rate limited"), "  "), engagement(TemplateClient))

	assert.Equal(t, map[string]string{"summary": "One problem."}, got)
	require.ErrorContains(t, err, `section "Scope and Approach": rate limited`)
	require.ErrorContains(t, err, `section "Recommendations": the model returned no text`)
}

func TestCompose_Compose_StopsAskingOnceCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	asked := 0

	_, err := Compose(ctx, func(context.Context, string, string) (string, error) {
		asked++
		cancel()
		return "", context.Canceled
	}, engagement(TemplateClient))

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, asked)
}

func TestCompose_Compose_CutsAHugeRecordOnACharacterBoundary(t *testing.T) {
	var calls []exchange
	in := engagement(TemplateExecutive)
	for range 400 {
		in.Work = append(in.Work, Work{Title: "Fuzz", Status: "finished", Result: strings.Repeat("é", 4000), Subtask: true})
	}

	_, err := Compose(t.Context(), scriptedModel(&calls, "a", "b", "c"), in)

	require.NoError(t, err)
	assert.Less(t, len(calls[0].user), 61_000)
	assert.Contains(t, calls[0].user, "SQL injection in | search")
	assert.NotContains(t, calls[0].user, "\uFFFD")
	assert.True(t, strings.Contains(calls[0].user, "é\n[cut]"))
}

func TestCompose_Revise_ChangesOnlyTheSectionsTheModelReturns(t *testing.T) {
	var calls []exchange
	in := engagement(TemplateClient)

	got, err := Revise(t.Context(), scriptedModel(&calls,
		"Here:\n<section key=\"summary\">\nCalmer text.\n\nTwo paragraphs.\n</section>\n<section key=\"findings\">\nNo findings.\n</section>"), in, "Make it calmer")

	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"summary": "Calmer text.\n\nTwo paragraphs.", "approach": "Only the shop was tested.", "recommendations": "1. Fix the search\n2. Patch TLS",
	}, got)
	assert.Contains(t, calls[0].user, "<instruction>\nMake it calmer\n</instruction>")
	assert.Equal(t, "The shop has **one** serious problem.", in.Narrative["summary"], "the stored narrative stays until the new one is saved")
}

func TestCompose_Revise_ReportsAnAnswerThatChangesNothing(t *testing.T) {
	for name, answer := range map[string]string{
		"a refusal":           "NOCHANGE",
		"the same text":       `<section key="approach">Only the shop was tested.</section>`,
		"an emptied section":  `<section key="summary"></section>`,
		"an unclosed section": `<section key="summary">Half`,
	} {
		t.Run(name, func(t *testing.T) {
			var calls []exchange
			_, err := Revise(t.Context(), scriptedModel(&calls, answer), engagement(TemplateClient), "x")
			require.ErrorIs(t, err, ErrNoChange)
		})
	}
}

func TestCompose_Extract_ReadsFindingsAndRatesThemFromTheVector(t *testing.T) {
	var calls []exchange
	answer := "```json\n[{\"title\":\"Blind\\nSQLi\",\"severity\":\"low\",\"cvss_vector\":\"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H\",\"cve\":null,\"target\":\"10.0.0.5\",\"remediation\":[\"Bind\",\"Retest\"]}," +
		"{\"title\":\"Banner\",\"severity\":\"Informational\",\"cvss_vector\":\"none\"},{\"title\":\" \",\"severity\":\"high\"}]\n```"

	got, err := Extract(t.Context(), scriptedModel(&calls, answer), engagement(TemplateClient))

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, Finding{
		Title: "Blind SQLi", Severity: "critical", Score: scored(9.8), Vector: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
		Target: "10.0.0.5", Remediation: "Bind\nRetest",
	}, got[0])
	assert.Equal(t, Finding{Title: "Banner", Severity: "info"}, got[1])
}

func TestCompose_Extract_RefusesAnAnswerThatIsNoList(t *testing.T) {
	for answer, reason := range map[string]string{
		"Nothing was found.": "returned no list of findings",
		`[{"title": "half`:   "returned no list of findings",
		`["SQL injection"]`:  "malformed list of findings",
	} {
		var calls []exchange
		_, err := Extract(t.Context(), scriptedModel(&calls, answer), engagement(TemplateClient))
		require.ErrorContains(t, err, reason)
	}
}

func TestCompose_Rate_KeepsTheNamedSeverityWithoutAScorableVector(t *testing.T) {
	for named, want := range map[string]string{" High ": "high", "informational": "info", "severe": "info", "": "info"} {
		severity, score, vector := Rate(named, "CVSS:4.0/AV:N")
		assert.Equal(t, want, string(severity))
		assert.Nil(t, score)
		assert.Empty(t, vector)
	}
}

// The files are what the shipped templates asked a model before they became data.
func TestCompose_Compose_AsksTheShippedQuestionsAsBefore(t *testing.T) {
	for _, template := range []Template{TemplateClient, TemplateTechnical, TemplateExecutive} {
		var asked []string
		_, err := Compose(t.Context(), func(_ context.Context, _, user string) (string, error) {
			head, _, _ := strings.Cut(user, "\n\n<engagement_record>")
			asked = append(asked, head)
			return "x", nil
		}, engagement(template))
		require.NoError(t, err)

		want, err := os.ReadFile("testdata/" + string(template) + "-asked.txt")
		require.NoError(t, err)
		assert.Equal(t, string(want), strings.Join(asked, "\n---\n")+"\n")
	}
}

func TestCompose_Compose_ShowsASectionOnlyTheDataItNames(t *testing.T) {
	section := func(id string, shows ...Data) Section {
		return Section{ID: id, Type: SectionWritten, Title: id, Prompt: "p", Words: 50, Shows: shows}
	}
	in := engagement(TemplateClient)
	in.Layout = Layout{Sections: []Section{
		section("none"), section("statistics", DataStatistics), section("findings", DataFindings),
		section("results", DataResults), section("scope", DataScope),
	}}
	records := map[string]string{}

	_, err := Compose(t.Context(), func(_ context.Context, _, user string) (string, error) {
		_, record, _ := strings.Cut(user, "<engagement_record>\n")
		name, _, _ := strings.Cut(strings.TrimPrefix(user, "Section: "), "\n")
		records[name] = record
		return "x", nil
	}, in)

	require.NoError(t, err)
	assert.Equal(t, "Engagement: Assessment of shop.example.com\n\n</engagement_record>", records["none"])
	assert.Equal(t, "Engagement: Assessment of shop.example.com\nFindings: 3 in total, 2 critical, 1 low\n\n</engagement_record>", records["statistics"])
	assert.Contains(t, records["findings"], "Full read of the database.")
	assert.NotContains(t, records["findings"], "Test shop.example.com")
	assert.NotContains(t, records["findings"], "Findings: 3")
	assert.Contains(t, records["results"], "Result: One hit")
	assert.NotContains(t, records["results"], "Test shop.example.com")
	assert.Contains(t, records["scope"], "## Task: Test the shop [finished]\nTest shop.example.com\n")
	assert.NotContains(t, records["scope"], "One hit")
	assert.NotContains(t, records["scope"], "Subtask")
}

func TestCompose_Compose_RunsARepeatedSectionForEachFindingOfItsSeverity(t *testing.T) {
	in := engagement(TemplateClient)
	in.Layout = Layout{Sections: []Section{
		{ID: "each", Type: SectionRepeated, Title: "Advice", Prompt: "How to fix it.", Words: 80, Severity: SeverityHigh},
		{ID: "later", Type: SectionWritten, Title: "Later", Prompt: "p", Words: 50},
		{ID: "off", Type: SectionWritten, Title: "Off", Prompt: "p", Words: 50, When: WhenSeverity, WhenSeverity: SeverityCritical},
	}}
	in.Findings = in.Findings[:2]
	in.Findings[1].Severity = SeverityMedium // the finding that had been critical
	var calls []exchange

	got, err := Compose(t.Context(), scriptedModel(&calls, "w", "advice"), in)

	require.NoError(t, err)
	require.Len(t, calls, 1, "neither finding reaches high, and the condition of Off fails")
	assert.Equal(t, map[string]string{"later": "w"}, got)

	in.Findings[1].Severity = SeverityHigh
	calls = nil
	got, err = Compose(t.Context(), scriptedModel(&calls, "w", "advice"), in)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"later": "w", "each/2": "advice"}, got)
	require.Len(t, calls, 2)
	assert.Contains(t, calls[1].user, "Write about this one finding only: SQL injection in | search\n")
	assert.Contains(t, calls[1].user, "Full read of the database.")
	assert.NotContains(t, calls[1].user, "Disable autoindex.")
	assert.NotContains(t, calls[1].user, "Test shop.example.com")
}

func TestCompose_Compose_AsksAtMostFortyTimesAndSaysWhatGotNoText(t *testing.T) {
	in := engagement(TemplateClient)
	in.Layout = Layout{Sections: []Section{
		{ID: "each", Type: SectionRepeated, Title: "Advice", Prompt: "p", Words: 50, Severity: SeverityInfo},
		{ID: "last", Type: SectionWritten, Title: "Last", Prompt: "p", Words: 50},
	}}
	in.Findings = nil
	for i := range 100 {
		in.Findings = append(in.Findings, Finding{ID: int64(i + 1), Title: "F", Severity: SeverityLow})
	}
	asked := 0

	got, err := Compose(t.Context(), func(context.Context, string, string) (string, error) {
		asked++
		return "x", nil
	}, in)

	assert.Equal(t, 40, asked)
	assert.Equal(t, "x", got["last"], "a written section keeps its call")
	require.ErrorContains(t, err, `section "Advice": 61 findings got no text, a report asks the model at most 40 times`)
}

func TestCompose_Revise_OffersAndKeepsTheTextOfEachRepeatedFinding(t *testing.T) {
	in := engagement(TemplateClient)
	in.Layout = Layout{Sections: []Section{{ID: "each", Type: SectionRepeated, Title: "Advice", Severity: SeverityLow}}}
	in.Narrative = map[string]string{"each/2": "Old.", "each/3": "Keep.", "each/99": "Of a finding now gone."}
	var calls []exchange

	got, err := Revise(t.Context(), scriptedModel(&calls,
		`<section key="each/2">New.</section><section key="each/99">Not offered.</section>`), in, "x")

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"each/2": "New.", "each/3": "Keep.", "each/99": "Of a finding now gone."}, got)
	assert.Contains(t, calls[0].user, "<section key=\"each/3\">\nKeep.\n</section>")
	assert.NotContains(t, calls[0].user, "each/99")
}
