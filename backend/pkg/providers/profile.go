package providers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"defendit/pkg/database"
	"defendit/pkg/profiles"
	"defendit/pkg/providers/pconfig"

	"github.com/sirupsen/logrus"
)

var agentByPreset = map[string]pconfig.ProviderOptionsType{
	profiles.ModelPrimaryAgent: pconfig.OptionsTypePrimaryAgent,
	profiles.ModelPentester:    pconfig.OptionsTypePentester,
	profiles.ModelCoder:        pconfig.OptionsTypeCoder,
	profiles.ModelInstaller:    pconfig.OptionsTypeInstaller,
	profiles.ModelSearcher:     pconfig.OptionsTypeSearcher,
}

// subtaskProfile returns the profile the agent of a subtask runs with. The first call keeps a copy
// of it, so that the subtask runs on with the same content after the profile was edited or the
// server restarted. A profile that cannot be used is replaced by the universal one, and the log of
// the flow says so.
func (fp *flowProvider) subtaskProfile(ctx context.Context, subtask database.Subtask) (profiles.Profile, error) {
	universal, _ := profiles.Builtin(profiles.Universal)
	if subtask.Profile == "" || subtask.Profile == profiles.Universal {
		return universal, nil
	}

	stored, err := fp.db.GetSubtaskProfile(ctx, subtask.ID)
	switch {
	case err == nil:
		profile, err := profiles.Decode(stored.Content)
		if err != nil {
			return universal, fp.dropProfile(ctx, subtask, err.Error())
		}
		return profile, nil
	case !errors.Is(err, sql.ErrNoRows):
		return universal, fmt.Errorf("failed to get the profile of the subtask: %w", err)
	}

	library, err := profiles.Load(ctx, fp.db, fp.userID)
	if err != nil {
		return universal, err
	}
	entry, ok := library.Get(subtask.Profile)
	if !ok {
		return universal, fp.dropProfile(ctx, subtask, "it was deleted, switched off or is broken")
	}
	content, err := json.Marshal(entry.Profile)
	if err != nil {
		return universal, fmt.Errorf("failed to encode the profile of the subtask: %w", err)
	}
	err = fp.db.CreateSubtaskProfile(ctx, database.CreateSubtaskProfileParams{SubtaskID: subtask.ID, Content: content})
	if err != nil {
		return universal, fmt.Errorf("failed to keep the profile of the subtask: %w", err)
	}
	return entry.Profile, nil
}

func (fp *flowProvider) dropProfile(ctx context.Context, subtask database.Subtask, reason string) error {
	logrus.WithContext(ctx).WithFields(enrichLogrusFields(fp.flowID, &subtask.TaskID, &subtask.ID, logrus.Fields{
		"profile": subtask.Profile,
		"reason":  reason,
	})).Warn("an agent profile is not available, using the universal one")

	_, err := fp.db.UpdateSubtaskProfile(ctx, database.UpdateSubtaskProfileParams{Profile: profiles.Universal, ID: subtask.ID})
	if err != nil {
		return fmt.Errorf("failed to reset the profile of the subtask: %w", err)
	}
	message := fmt.Sprintf("The agent profile `%s` is not available: %s. This subtask runs with the universal profile.",
		subtask.Profile, reason)
	_, err = fp.putMsgLog(ctx, database.MsglogTypeThoughts, &subtask.TaskID, &subtask.ID, 0, "", message)
	if err != nil {
		return fmt.Errorf("failed to report the unavailable profile: %w", err)
	}
	return nil
}

// presetOfSubtask is the model settings the agent chain of a subtask was started with.
func (fp *flowProvider) presetOfSubtask(ctx context.Context, subtaskID int64) pconfig.ProviderOptionsType {
	stored, err := fp.db.GetSubtaskProfile(ctx, subtaskID)
	if err == nil {
		if profile, err := profiles.Decode(stored.Content); err == nil {
			return agentByPreset[profile.Model]
		}
	}
	return pconfig.OptionsTypePrimaryAgent
}

// withRole appends the role to a system prompt a user has edited without the place for it.
func withRole(prompt string, profile profiles.Profile) string {
	if profile.Role == "" || strings.Contains(prompt, profile.Role) {
		return prompt
	}
	return prompt + "\n\n## YOUR ROLE\n\n<role>\n" + profile.Role + "\n</role>"
}

type profileRunKey struct{}

// profileRun marks the agent chain of a subtask. It names the chain because the agents it
// delegates to inherit the context and keep their own limits.
type profileRun struct {
	chainID  int64
	maxCalls int
}

// profileCallLimit is the limit of the agent of a subtask: the one of general agents whatever
// model settings the profile uses, lowered by the profile.
func (fp *flowProvider) profileCallLimit(maxCalls int) int {
	limit := maxGeneralAgentChainIterations
	if fp.maxGACallsLimit > 0 {
		limit = max(fp.maxGACallsLimit, maxAgentShutdownIterations*2)
	}
	if maxCalls > 0 {
		limit = min(limit, max(maxCalls, maxAgentShutdownIterations*2))
	}
	return limit
}
