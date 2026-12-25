package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func written(id string) Section {
	return Section{ID: id, Type: SectionWritten, Title: "T", Prompt: "P", Words: 100}
}

func TestTemplate_Shipped_PassesTheChecksOfAUserTemplate(t *testing.T) {
	for _, template := range []Template{TemplateClient, TemplateTechnical, TemplateExecutive} {
		layout, ok := Shipped(template)
		require.True(t, ok)
		before, err := json.Marshal(layout)
		require.NoError(t, err)

		require.NoError(t, layout.Normalize())

		after, err := json.Marshal(layout)
		require.NoError(t, err)
		assert.JSONEq(t, string(before), string(after), "a copy of %s is unchanged by saving it", template)
	}
	_, ok := Shipped(TemplateCustom)
	assert.False(t, ok)
}

func TestTemplate_Normalize_RefusesWhatNoReportCanBeMadeFrom(t *testing.T) {
	many := make([]Section, 41)
	for i := range many {
		many[i] = Section{Type: SectionGenerated, Block: BlockWork}
	}
	nested := written("a")
	nested.Sections = []Section{{ID: "b", Type: SectionText, Title: "B", Body: "x", Sections: []Section{written("c")}}}
	underBlock := Section{Type: SectionGenerated, Block: BlockWork, Sections: []Section{written("c")}}
	change := func(f func(*Section)) Layout {
		s := written("a")
		f(&s)
		return Layout{Sections: []Section{s}}
	}

	for name, tc := range map[string]struct {
		layout Layout
		want   string
	}{
		"nothing":                  {Layout{}, "at least one section"},
		"too many sections":        {Layout{Sections: many}, "at most 40 sections"},
		"two levels of nesting":    {Layout{Sections: []Section{nested}}, "only a top-level written or fixed text section"},
		"children under a block":   {Layout{Sections: []Section{underBlock}}, "only a top-level written or fixed text section"},
		"a repeated id":            {Layout{Sections: []Section{written("a"), written("a")}}, "not unique"},
		"an id with a slash":       {change(func(s *Section) { s.ID = "a/1" }), "not unique or not valid"},
		"an unknown type":          {change(func(s *Section) { s.Type = "html" }), "unknown section type"},
		"no title":                 {change(func(s *Section) { s.Title = " " }), "the title is required"},
		"no prompt":                {change(func(s *Section) { s.Prompt = "" }), "the prompt is required"},
		"a long prompt":            {change(func(s *Section) { s.Prompt = strings.Repeat("é", 2001) }), "must not exceed 2000"},
		"too few words":            {change(func(s *Section) { s.Words = 29 }), "30 to 2000 words"},
		"unknown data":             {change(func(s *Section) { s.Shows = []Data{"secrets"} }), `unknown data "secrets"`},
		"a repeated without level": {change(func(s *Section) { s.Type = SectionRepeated }), "lowest severity"},
		"a condition without it":   {change(func(s *Section) { s.When = WhenSeverity }), "needs a severity"},
		"an unknown condition":     {change(func(s *Section) { s.When = "weekends" }), "unknown condition"},
		"an unknown block": {
			Layout{Sections: []Section{{Type: SectionGenerated, Block: "ads"}}}, `unknown block "ads"`,
		},
		"an empty text": {Layout{Sections: []Section{{Type: SectionText, Title: "T", Body: " \n"}}}, "the text is required"},
		"an unknown variable in text": {
			Layout{Sections: []Section{{Type: SectionText, Title: "T", Body: "Hi {{compnay}}"}}}, "unknown variable {{compnay}}",
		},
		"a template action": {
			Layout{Sections: []Section{{Type: SectionText, Title: "T", Body: "{{ .Secret }}"}}}, "unknown variable {{ .Secret }}",
		},
		"an unknown variable in a title": {change(func(s *Section) { s.Title = "{{x}}" }), "unknown variable {{x}}"},
		"an unknown variable on the cover": {
			Layout{Cover: "{{who}}", Sections: []Section{written("a")}}, "cover title: unknown variable {{who}}",
		},
		"a variable in the footer": {Layout{Footer: "{{date}}", Sections: []Section{written("a")}}, "the footer cannot use variables"},
		"a color name":             {Layout{Accent: "red", Sections: []Section{written("a")}}, "accent color"},
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorContains(t, tc.layout.Normalize(), tc.want)
		})
	}
}

func TestTemplate_Normalize_DropsWhatATypeDoesNotUseAndNamesNewSections(t *testing.T) {
	layout := Layout{Cover: " {{ client }}\n", Sections: []Section{
		{Type: SectionWritten, Title: " A\nB ", Prompt: "  p  ", Shows: []Data{DataScope, DataFindings, DataScope}, Body: "x", Block: BlockWork, Severity: SeverityHigh},
		{ID: "s0", Type: SectionGenerated, Block: BlockWork, Prompt: "p", When: WhenAlways, WhenSeverity: SeverityLow},
		{Type: SectionRepeated, Title: "R", Prompt: "p", Severity: SeverityMedium, Words: 50, Shows: []Data{DataScope}, When: WhenFindings},
		{Type: SectionText, Title: "C", Body: "use `{{7*7}}` and\n```\n{{ .x }}\n```\n"},
	}}

	require.NoError(t, layout.Normalize())

	assert.Equal(t, "{{ client }}", layout.Cover)
	assert.Equal(t, []Section{
		{ID: "s1", Type: SectionWritten, Title: "A B", Prompt: "p", Words: 200, Shows: []Data{DataFindings, DataScope}},
		{ID: "s0", Type: SectionGenerated, Block: BlockWork},
		{ID: "s2", Type: SectionRepeated, Title: "R", Prompt: "p", Words: 50, Severity: SeverityMedium, When: WhenFindings},
		{ID: "s3", Type: SectionText, Title: "C", Body: "use `{{7*7}}` and\n```\n{{ .x }}\n```"},
	}, layout.Sections)
}

func TestTemplate_Uses_FindsABlockWhereverItStands(t *testing.T) {
	block := Section{ID: "b", Type: SectionGenerated, Block: BlockCoverage}

	assert.True(t, Layout{Sections: []Section{written("a"), block}}.Uses(BlockCoverage))
	assert.True(t, Layout{Sections: []Section{{ID: "a", Type: SectionText, Title: "T", Sections: []Section{block}}}}.Uses(BlockCoverage))
	assert.False(t, Layout{Sections: []Section{written("a"), block}}.Uses(BlockWork))
}

func TestTemplate_Brand_ReplacesOnlyWhatTheLayoutSets(t *testing.T) {
	branding := Branding{Company: "C", Accent: "#111111", Footer: "F"}

	assert.Equal(t, branding, Layout{}.Brand(branding))
	assert.Equal(t, Branding{Company: "C", Accent: "#222222", Footer: "G"}, Layout{Accent: "#222222", Footer: "G"}.Brand(branding))
}

func TestTemplate_StoredLayout_FallsBackToTheShippedOneOfAnOlderReport(t *testing.T) {
	old, err := StoredLayout(TemplateTechnical, nil)
	require.NoError(t, err)
	assert.Equal(t, "Attack Narrative", old.Sections[1].Title)

	own, err := StoredLayout(TemplateCustom, []byte(`{"sections":[{"id":"a","type":"text","title":"Own"}]}`))
	require.NoError(t, err)
	assert.Equal(t, "Own", own.Sections[0].Title)

	_, err = StoredLayout(TemplateCustom, nil)
	require.ErrorContains(t, err, "unknown report template")
}

func TestTemplate_DecodeTemplateFile_ReadsWhatEncodeWrote(t *testing.T) {
	layout, _ := Shipped(TemplateClient)
	data, err := TemplateFile{Name: "Mine", Description: "d", Layout: layout}.Encode()
	require.NoError(t, err)

	file, err := DecodeTemplateFile(data)

	require.NoError(t, err)
	assert.Equal(t, TemplateFile{Version: 1, Name: "Mine", Description: "d", Layout: layout}, file)
}

func TestTemplate_DecodeTemplateFile_RefusesOtherFiles(t *testing.T) {
	for name, tc := range map[string]struct{ file, want string }{
		"not json":         {"{", "not a report template"},
		"no version":       {`{"name":"x","sections":[]}`, "version 0"},
		"a later version":  {`{"version":2}`, "version 2"},
		"an unknown field": {`{"version":1,"name":"x","script":"alert(1)","sections":[]}`, `unknown field "script"`},
		"two templates":    {`{"version":1,"sections":[]}{"version":1}`, "not a report template"},
		"a huge file":      {`{"version":1,"name":"` + strings.Repeat("a", 1<<20) + `"}`, "must not exceed 1024 KB"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := DecodeTemplateFile([]byte(tc.file))
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestTemplate_NormalizeName_BoundsNameAndDescription(t *testing.T) {
	name, description, err := NormalizeName("  My\ntemplate ", " d ")
	require.NoError(t, err)
	assert.Equal(t, "My template", name)
	assert.Equal(t, "d", description)

	_, _, err = NormalizeName(" ", "")
	require.ErrorContains(t, err, "name is required")
	_, _, err = NormalizeName(strings.Repeat("a", 101), "")
	require.ErrorContains(t, err, "name must not exceed 100")
	_, _, err = NormalizeName("a", strings.Repeat("a", 501))
	require.ErrorContains(t, err, "description must not exceed 500")
}
