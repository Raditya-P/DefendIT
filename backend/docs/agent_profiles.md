# Agent Profiles

A task is carried out in subtasks. An **agent profile** says which agent carries one out: its instructions, the model settings it uses and the tools it gets. The planner picks a profile for every subtask, and the flow shows it next to the subtask.

## Choosing

The planner, the refiner and the assistant's flow manager see the key, title and description of every profile that is switched on for the owner of the flow. A subtask with no profile or an unknown one gets `universal`, the primary agent without a role, which delegates to the specialists. `universal` cannot be switched off.

With more than 40 profiles switched on, descriptions are cut to 200 characters for the planner, and it sees at most 150 profiles. Switch off what an engagement does not need: every profile costs input tokens in each planning call.

## Running

The agent of a subtask gets the role in its system prompt, the model your provider has for the chosen agent (`primary_agent`, `pentester`, `coder`, `installer` or `searcher`) and the tools of the profile in their order. Finishing the subtask is always possible, and asking the user follows `ASK_USER`. A tool the installation does not have, such as `graphiti_search` without Graphiti, is left out. The maximum of tool calls can only lower `MAX_GENERAL_AGENT_TOOL_CALLS`. The agents it delegates to are not affected by the profile.

A subtask keeps a copy of the profile it started with, so edits, switches and restarts do not change it while it runs or waits for an answer. A profile that was deleted, switched off or became invalid before the subtask started is replaced by `universal`, and the log of the flow says so.

## Where profiles come from

**Built in**: the files in `backend/pkg/profiles/builtin`. They are read-only; copy one to change it.

**Your own**: **Settings → Agent profiles → New profile**, a copy of another profile, or **Import**. Up to 200 per user.

**Plugins**: a plugin can bring profiles as files `profiles/<key>.md`. This is an extension of DefendIT; the Agent Plugins format has no folder for agents. They are read-only, follow the switch of their plugin and go with it.

A built-in key is reserved. Your own profile takes precedence over one of a plugin with the same key.

## The file

The format of export, import, plugins and the built-in profiles:

```markdown
---
key: mainframe-testing
title: Mainframe tester
description: Tests z/OS hosts that are in scope. The planner reads this.
model: pentester
tools: [terminal, file, web_search, record_finding]
max-tool-calls: 40
subagents: [recon]
---

You are a mainframe tester. Work only on the targets and actions the task puts in scope. ...
```

| Field | Rule |
|---|---|
| `key` | 1 to 60 characters: `a` to `z`, `0` to `9`, hyphens inside. Cannot be changed |
| `title`, `description` | Up to 100 and 500 characters |
| body | The role in Markdown, up to 20000 characters |
| `model` | `primary_agent`, `pentester`, `coder`, `installer` or `searcher` |
| `tools` | At least one of the catalogue the settings form shows. `mcp`, `skills` and `live_browser` stand for all allowed MCP functions, all skills and all tools of the live browser |
| `max-tool-calls` | Optional, 6 to 10000 |
| `subagents` | Optional keys of the profiles that sub-agents started by this one can run with; empty allows every one that is switched on. See [Sub-agents](subagents.md) |

A file is at most 100000 bytes, and unknown fields are refused.

## Permissions and API

`settings.profiles.view` shows the profiles, `settings.profiles.edit` changes them; the roles Admin and User have both. GraphQL has the queries `agentProfiles`, `agentProfileTools` and `agentProfileFile` and the mutations `createAgentProfile`, `updateAgentProfile`, `setAgentProfileEnabled`, `deleteAgentProfile` and `importAgentProfile`.
