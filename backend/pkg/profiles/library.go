package profiles

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"defendit/pkg/database"

	"github.com/sirupsen/logrus"
)

type Source string

const (
	SourceBuiltin Source = "built_in"
	SourcePlugin  Source = "plugin"
	SourceUser    Source = "user"
)

// Entry is a profile as one user sees it.
type Entry struct {
	Profile
	Source Source
	// Plugin names the plugin of a profile from one.
	Plugin  string
	Enabled bool
	// Overridden means that another profile with the key is used instead of this one.
	Overridden bool
	UpdatedAt  *time.Time
}

// Store is what a Library is read from.
type Store interface {
	GetUserAgentProfiles(ctx context.Context, userID int64) ([]database.AgentProfile, error)
	GetUserAgentProfileStates(ctx context.Context, userID int64) ([]database.AgentProfileState, error)
	GetUserPluginProfiles(ctx context.Context, userID int64) ([]database.GetUserPluginProfilesRow, error)
}

// Library holds every profile of one user: the built-in ones, their own and those of their plugins.
// Built-in keys are reserved, and an own profile takes precedence over one of a plugin.
type Library []Entry

// Load reads the profiles of a user. A stored one that is not valid any more is left out.
func Load(ctx context.Context, store Store, userID int64) (Library, error) {
	own, err := store.GetUserAgentProfiles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the agent profiles: %w", err)
	}
	states, err := store.GetUserAgentProfileStates(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the switches of the agent profiles: %w", err)
	}
	fromPlugins, err := store.GetUserPluginProfiles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the agent profiles of the plugins: %w", err)
	}
	enabled := func(key string) bool {
		i := slices.IndexFunc(states, func(s database.AgentProfileState) bool { return s.Key == key })
		return i < 0 || states[i].Enabled || key == Universal
	}

	var library Library
	taken := map[string]bool{}
	for _, p := range Builtins() {
		library = append(library, Entry{Profile: p, Source: SourceBuiltin, Enabled: enabled(p.Key)})
		taken[p.Key] = true
	}
	for _, row := range own {
		p, err := FromRow(row)
		if err != nil {
			logrus.WithContext(ctx).WithError(err).WithField("key", row.Key).Warn("an agent profile is broken, leaving it out")
			continue
		}
		entry := Entry{Profile: p, Source: SourceUser, Enabled: row.Enabled, Overridden: taken[p.Key]}
		if row.UpdatedAt.Valid {
			entry.UpdatedAt = &row.UpdatedAt.Time
		}
		library = append(library, entry)
		taken[p.Key] = true
	}
	for _, row := range fromPlugins {
		p, err := Decode(row.Content)
		if err != nil || p.Key != row.Key {
			logrus.WithContext(ctx).WithError(err).WithField("key", row.Key).Warn("an agent profile of a plugin is broken, leaving it out")
			continue
		}
		library = append(library, Entry{
			Profile: p, Source: SourcePlugin, Plugin: row.PluginName,
			Enabled: row.PluginEnabled && enabled(p.Key), Overridden: taken[p.Key],
		})
		taken[p.Key] = true
	}
	return library, nil
}

// Get returns the profile with the key that an agent would run with, if there is one.
func (l Library) Get(key string) (Entry, bool) {
	for _, e := range l {
		if e.Key == key && !e.Overridden {
			return e, e.Enabled
		}
	}
	return Entry{}, false
}

// Resolve returns the key to store for a subtask that asked for the given one.
func (l Library) Resolve(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	if _, ok := l.Get(key); ok {
		return key
	}
	return Universal
}

// Offered returns what a planner chooses from: the universal profile, then the own ones, those of
// plugins and the built-in ones.
func (l Library) Offered() []Entry {
	var offered []Entry
	for _, source := range []Source{SourceUser, SourcePlugin, SourceBuiltin} {
		for _, e := range l {
			if e.Source == source && e.Enabled && !e.Overridden && e.Key != Universal {
				offered = append(offered, e)
			}
		}
	}
	if universal, ok := l.Get(Universal); ok {
		offered = slices.Insert(offered, 0, universal)
	}
	return offered
}

// FromRow reads an own profile.
func FromRow(row database.AgentProfile) (Profile, error) {
	p := Profile{
		Key: row.Key, Title: row.Title, Description: row.Description, Role: row.Role, Model: row.Model,
		MaxToolCalls: int(row.MaxToolCalls.Int32),
	}
	if err := json.Unmarshal(row.Tools, &p.Tools); err != nil {
		return Profile{}, fmt.Errorf("failed to read the tools: %w", err)
	}
	if err := json.Unmarshal(row.Subagents, &p.Subagents); err != nil {
		return Profile{}, fmt.Errorf("failed to read the sub-agents: %w", err)
	}
	return p, p.Validate()
}

// Decode reads a profile stored as JSON.
func Decode(content []byte) (Profile, error) {
	var p Profile
	if err := json.Unmarshal(content, &p); err != nil {
		return Profile{}, fmt.Errorf("failed to read the profile: %w", err)
	}
	return p, p.Validate()
}
