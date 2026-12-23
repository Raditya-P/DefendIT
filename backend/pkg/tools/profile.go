package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"defendit/pkg/profiles"
)

const (
	// The list of profiles is part of every planning request to the model.
	maxProfilesListed  = 150
	maxProfileAbstract = 200
	maxProfilesInFull  = 40
)

// addProfileTools hands an agent the tools of a catalogue in their order. One that the
// installation cannot provide, such as a browser without a scraper, is left out.
func (fte *flowToolsExecutor) addProfileTools(
	ctx context.Context,
	ce *customExecutor,
	names []string,
	delegates map[string]ExecutorHandler,
	summarizer SummarizeHandler,
) error {
	taskID, subtaskID := ce.taskID, ce.subtaskID
	var terminalHandle ExecutorHandler
	add := func(name string, handler ExecutorHandler) {
		ce.definitions = append(ce.definitions, registryDefinitions[name])
		ce.handlers[name] = handler
	}
	addTool := func(name string, tool Tool) {
		if tool.IsAvailable() {
			add(name, tool.Handle)
		}
	}

	for _, name := range names {
		switch name {
		case TerminalToolName, FileToolName:
			if terminalHandle == nil {
				container, err := fte.db.GetFlowPrimaryContainer(ctx, fte.flowID)
				if err != nil {
					return fmt.Errorf("failed to get container %d: %w", fte.flowID, err)
				}
				terminalHandle = NewTerminalTool(
					fte.flowID, taskID, subtaskID, container.ID, container.LocalID.String,
					fte.cfg.TenantPrefix(), fte.docker, fte.tlp,
					time.Duration(fte.cfg.TerminalToolTimeout)*time.Second,
				).Handle
			}
			add(name, terminalHandle)
		case BrowserToolName:
			addTool(name, NewBrowserTool(fte.flowID, taskID, subtaskID, fte.cfg.DataDir,
				fte.cfg.ScraperPrivateURL, fte.cfg.ScraperPublicURL, fte.scp))
		case profiles.ToolLiveBrowser:
			fte.addLiveBrowserTools(ce, taskID, subtaskID)
		case WebSearchToolName:
			if search := buildWebSearch(fte, taskID, subtaskID, summarizer); search.IsAvailable() {
				add(name, search.Handle)
			}
		case SearchInMemoryToolName:
			addTool(name, NewMemoryTool(fte.flowID, fte.replacer, fte.store, fte.vslp))
		case SearchGuideToolName, StoreGuideToolName:
			addTool(name, NewGuideTool(fte.userID, fte.flowID, taskID, subtaskID, fte.replacer, fte.store,
				fte.embedder, fte.db, fte.cfg.EmbeddingMaxTextBytes, fte.vslp, fte.knp))
		case SearchAnswerToolName, StoreAnswerToolName:
			addTool(name, NewSearchTool(fte.userID, fte.flowID, taskID, subtaskID, fte.replacer, fte.store,
				fte.embedder, fte.db, fte.cfg.EmbeddingMaxTextBytes, fte.vslp, fte.knp))
		case SearchCodeToolName, StoreCodeToolName:
			addTool(name, NewCodeTool(fte.userID, fte.flowID, taskID, subtaskID, fte.replacer, fte.store,
				fte.embedder, fte.db, fte.cfg.EmbeddingMaxTextBytes, fte.vslp, fte.knp))
		case GraphitiSearchToolName:
			addTool(name, NewGraphitiSearchTool(fte.flowID, taskID, subtaskID, fte.cfg.GroupID(fte.flowID), fte.graphitiClient))
		case RecordFindingToolName:
			addTool(name, NewFindingTool(fte.flowID, taskID, subtaskID, fte.fp))
		case RecordAttackFactsToolName, SearchAttackChainToolName:
			addTool(name, NewAttackTool(fte.flowID, taskID, subtaskID, fte.db, fte.ap))
		case SearchToolCallsToolName, ReadToolCallToolName:
			addTool(name, NewRecallTool(fte.flowID, fte.db))
		case AdviceToolName, CoderToolName, MaintenanceToolName, MemoristToolName, PentesterToolName, SearchToolName:
			handler := delegates[name]
			if handler == nil {
				return fmt.Errorf("%s handler is required", name)
			}
			add(name, handler)
		case RunSubagentsToolName:
			// Without a handler the flow runs no sub-agents.
			if handler := delegates[name]; handler != nil {
				add(name, handler)
			}
		case profiles.ToolMCP:
			if err := fte.addMCPTools(ctx, ce); err != nil {
				return err
			}
		case profiles.ToolSkills:
			if err := fte.addSkills(ctx, ce); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown tool %q", name)
		}
	}
	return nil
}

// listProfiles tells a planner the agent profiles of the owner of the flow, in the description of
// the function it names them in.
func (fte *flowToolsExecutor) listProfiles(ctx context.Context, ce *customExecutor, function string) error {
	library, err := profiles.Load(ctx, fte.db, fte.userID)
	if err != nil {
		return err
	}
	for i := range ce.definitions {
		if ce.definitions[i].Name == function {
			ce.definitions[i].Description += describeProfiles(library.Offered())
		}
	}
	return nil
}

func describeProfiles(offered []profiles.Entry) string {
	var list strings.Builder
	list.WriteString(" Give each subtask the `profile` of the agent that fits it best; use `" + profiles.Universal +
		"` when none clearly does. The profiles are:")
	writeProfiles(&list, offered)
	return list.String()
}

// writeProfiles lists profiles for a model, keeping the descriptions short when there are many.
func writeProfiles(list *strings.Builder, offered []profiles.Entry) {
	offered = offered[:min(len(offered), maxProfilesListed)]
	for _, p := range offered {
		description := []rune(p.Description)
		if len(offered) > maxProfilesInFull && len(description) > maxProfileAbstract {
			description = append(description[:maxProfileAbstract], '…')
		}
		fmt.Fprintf(list, "\n- %s (%s): %s", p.Key, p.Title, string(description))
	}
}
