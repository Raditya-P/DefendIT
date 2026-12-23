package profiles

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltin_Builtins_ShipTheUniversalProfileAndALibraryOfSpecialists(t *testing.T) {
	list := Builtins()

	require.GreaterOrEqual(t, len(list), 25)
	var keys []string
	for _, p := range list {
		keys = append(keys, p.Key)
	}
	assert.Equal(t, []string{"universal", "pentester", "coder", "installer", "researcher", "recon"}, keys[:6])

	universal := list[0]
	assert.Empty(t, universal.Role, "the universal profile is today's primary agent, so it adds no role")
	assert.Equal(t, "primary_agent", universal.Model)
	assert.Equal(t, []string{"advice", "coder", "maintenance", "memorist", "pentester", "search", "record_finding",
		"record_attack_facts", "search_attack_chain", "run_subagents"}, universal.Tools)

	for _, p := range list[1:] {
		assert.Contains(t, p.Role, "Work only on the targets and actions the task puts in scope.", p.Key)
		for _, part := range []string{"**Start.**", "**Proof.**", "**Stop.**"} {
			assert.True(t, strings.Contains(p.Role, part), "%s lacks %s", p.Key, part)
		}
	}
}
