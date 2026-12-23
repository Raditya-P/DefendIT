package graph

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"defendit/pkg/database"
	"defendit/pkg/graph/model"
	"defendit/pkg/profiles"

	"github.com/lib/pq"
)

var errNoAgentProfile = errors.New("there is no such agent profile")

// ownProfile checks a profile a user wants to keep as their own.
func ownProfile(p profiles.Profile) (profiles.Profile, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return p, err
	}
	if _, ok := profiles.Builtin(p.Key); ok {
		return p, fmt.Errorf("DefendIT ships a profile with the key %q; choose another one", p.Key)
	}
	return p, nil
}

func profileFromInput(input model.AgentProfileInput) profiles.Profile {
	p := profiles.Profile{
		Key: input.Key, Title: input.Title, Description: input.Description, Role: input.Role,
		Model: string(input.Model), Tools: input.Tools, Subagents: input.Subagents,
	}
	if input.MaxToolCalls != nil {
		p.MaxToolCalls = *input.MaxToolCalls
		// Zero means "no limit" in a profile, but a person who writes 0 did not ask for that.
		if p.MaxToolCalls == 0 {
			p.MaxToolCalls = -1
		}
	}
	return p
}

// profileColumns is the part of a row that an edit can change.
func profileColumns(p profiles.Profile) (tools, subagents json.RawMessage, maxToolCalls sql.NullInt32, err error) {
	if tools, err = json.Marshal(p.Tools); err != nil {
		return
	}
	if subagents, err = json.Marshal(append([]string{}, p.Subagents...)); err != nil {
		return
	}
	maxToolCalls = sql.NullInt32{Int32: int32(p.MaxToolCalls), Valid: p.MaxToolCalls > 0}
	return
}

func (r *mutationResolver) addAgentProfile(ctx context.Context, uid int64, p profiles.Profile) (*model.AgentProfile, error) {
	p, err := ownProfile(p)
	if err != nil {
		return nil, err
	}
	count, err := r.DB.CountUserAgentProfiles(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("failed to count the agent profiles: %w", err)
	}
	if count >= profiles.MaxUserProfiles {
		return nil, fmt.Errorf("you can have at most %d agent profiles", profiles.MaxUserProfiles)
	}
	tools, subagents, maxToolCalls, err := profileColumns(p)
	if err != nil {
		return nil, fmt.Errorf("failed to encode the agent profile: %w", err)
	}
	_, err = r.DB.CreateAgentProfile(ctx, database.CreateAgentProfileParams{
		Key: p.Key, Title: p.Title, Description: p.Description, Role: p.Role, Model: p.Model,
		Tools: tools, MaxToolCalls: maxToolCalls, Subagents: subagents, UserID: uid,
	})
	var stored *pq.Error
	if errors.As(err, &stored) && stored.Code.Name() == "unique_violation" {
		return nil, fmt.Errorf("you already have an agent profile with the key %q", p.Key)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to add the agent profile: %w", err)
	}
	return r.agentProfile(ctx, uid, p.Key)
}

// agentProfile returns the profile an agent would run with under the key.
func (r *mutationResolver) agentProfile(ctx context.Context, uid int64, key string) (*model.AgentProfile, error) {
	library, err := profiles.Load(ctx, r.DB, uid)
	if err != nil {
		return nil, err
	}
	entry, _ := library.Get(key)
	if entry.Key == "" {
		return nil, errNoAgentProfile
	}
	return convertAgentProfile(entry), nil
}

func (r *mutationResolver) switchAgentProfile(ctx context.Context, uid int64, key string, enabled bool) (*model.AgentProfile, error) {
	if key == profiles.Universal && !enabled {
		return nil, errors.New("the universal profile cannot be switched off")
	}
	library, err := profiles.Load(ctx, r.DB, uid)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(library, func(e profiles.Entry) bool { return e.Key == key && !e.Overridden })
	if i < 0 {
		return nil, errNoAgentProfile
	}
	if library[i].Source == profiles.SourceUser {
		_, err = r.DB.SetAgentProfileEnabled(ctx, database.SetAgentProfileEnabledParams{Enabled: enabled, UserID: uid, Key: key})
	} else {
		err = r.DB.SetAgentProfileState(ctx, database.SetAgentProfileStateParams{UserID: uid, Key: key, Enabled: enabled})
	}
	if err != nil {
		return nil, fmt.Errorf("failed to switch the agent profile: %w", err)
	}
	return r.agentProfile(ctx, uid, key)
}

func convertAgentProfile(e profiles.Entry) *model.AgentProfile {
	converted := &model.AgentProfile{
		Key: e.Key, Title: e.Title, Description: e.Description, Role: e.Role, Model: model.AgentProfileModel(e.Model),
		Tools: append([]string{}, e.Tools...), Subagents: append([]string{}, e.Subagents...),
		Source: model.AgentProfileSource(e.Source), Enabled: e.Enabled, Overridden: e.Overridden, UpdatedAt: e.UpdatedAt,
	}
	if e.MaxToolCalls > 0 {
		converted.MaxToolCalls = &e.MaxToolCalls
	}
	if e.Plugin != "" {
		converted.Plugin = &e.Plugin
	}
	return converted
}

// profileFile writes the file of a profile: the one of the named plugin, or else the one in use.
func profileFile(library profiles.Library, key string, plugin *string) (string, error) {
	for _, e := range library {
		if e.Key != key {
			continue
		}
		if plugin == nil && e.Overridden || plugin != nil && e.Plugin != *plugin {
			continue
		}
		file, err := e.File()
		return string(file), err
	}
	return "", errNoAgentProfile
}
