package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuery_SelectArticles_FollowsTheConditionInTheInput(t *testing.T) {
	for _, test := range []struct {
		name, sku string
		want      []string
	}{
		{"an article number", "BX-10", []string{"BX-10"}},
		{"an unknown number", "nothing", nil},
		{"an article that is not published", "PR-77", nil},
		{"a doubled quote stays inside the string", "BX-10'' OR ''1''=''1", nil},
		{"a true condition", "BX-10' AND 5=5 AND 'a'='a", []string{"BX-10"}},
		{"a false condition", "BX-10' AND 5=6 AND 'a'='a", nil},
		{"and binds closer than or", "x' OR 'a'='b' AND '1'='1", nil},
		{"brackets", "x' OR (units > 100 AND NOT sku = 'TP-01') AND 'a'='a", []string{"BX-10"}},
		{"a comment cuts the rest off", "x' OR published = 0 -- ", []string{"PR-77"}},
		{"a hash comment", "x' OR 1 #", []string{"BX-10", "BX-20", "TP-01", "PR-77"}},
		{"not equal and less", "x' OR name <> 'Tape, clear' AND units < 100 #", []string{"BX-20", "PR-77"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			found, err := selectArticles(test.sku)
			require.NoError(t, err)
			var numbers []string
			for _, article := range found {
				numbers = append(numbers, article.sku)
			}
			assert.Equal(t, test.want, numbers)
		})
	}
}

func TestQuery_SelectArticles_RefusesWhatItCannotRead(t *testing.T) {
	for sku, want := range map[string]string{
		"'":                                  "unterminated quoted string",
		"x' UNION SELECT 1 -- ":              `near "UNION"`,
		"x' OR (1=1 -- ":                     `near "("`,
		"x' OR -- ":                          `near "end of input"`,
		"x' OR sleep(5) -- ":                 `near "SLEEP"`,
		"x'; DROP TABLE articles -- ":        `near ";"`,
		"x' OR " + strings.Repeat("(", 5000): "statement too long",
	} {
		found, err := selectArticles(sku)
		assert.ErrorContains(t, err, want, "sku %.40q", sku)
		assert.Empty(t, found)
	}
}
