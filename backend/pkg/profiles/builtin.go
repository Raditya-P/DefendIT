package profiles

import (
	"cmp"
	"embed"
	"fmt"
	"slices"
	"strings"
	"sync"
)

//go:embed builtin/*.md
var builtinFiles embed.FS

// The files are part of the binary, so one that does not parse is a programming error.
var builtins = sync.OnceValue(func() []Profile {
	entries, err := builtinFiles.ReadDir("builtin")
	if err != nil {
		panic(err)
	}
	list := make([]Profile, 0, len(entries))
	for _, entry := range entries {
		content, err := builtinFiles.ReadFile("builtin/" + entry.Name())
		if err != nil {
			panic(err)
		}
		p, err := ParseFile(content)
		if err != nil || p.Key != strings.TrimSuffix(entry.Name(), ".md") {
			panic(fmt.Sprintf("the built-in profile %s is not valid: %v", entry.Name(), err))
		}
		list = append(list, p)
	}
	slices.SortFunc(list, func(a, b Profile) int {
		return cmp.Or(cmp.Compare(rank(a.Key), rank(b.Key)), cmp.Compare(a.Title, b.Title))
	})
	return list
})

var working = []string{Universal, "pentester", "coder", "installer", "researcher", "recon"}

// rank puts the universal and the general working profiles before the specialists.
func rank(key string) int {
	if i := slices.Index(working, key); i >= 0 {
		return i
	}
	return len(working)
}

// Builtins returns the profiles shipped with DefendIT, the universal one first.
func Builtins() []Profile {
	return slices.Clone(builtins())
}

func Builtin(key string) (Profile, bool) {
	for _, p := range builtins() {
		if p.Key == key {
			return p, true
		}
	}
	return Profile{}, false
}
