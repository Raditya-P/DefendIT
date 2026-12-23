# Sub-agents

The agent that runs a subtask can start several sub-agents that work at the same time, and goes on when all of them have answered.

## The tool

`run_subagents` takes 1 to 8 assignments, each with a `name` (up to 32 lowercase letters, digits and hyphens, unique in the call), a `profile` key and a `task`. The call blocks. As many run at once as the run setting `concurrent_subagents` of the flow allows (`AGENT_CONCURRENT_SUBAGENTS`, 0 to 8), read when the call starts; the others wait for a free place and start in the order asked for. With the setting at 0 the tool is not offered.

A call with a bad name, an empty task, or a profile that does not exist, is switched off or is not allowed starts nothing and says why.

The answer has one section per sub-agent in the order asked for, saying whether it succeeded, did not reach its objective or failed, and its result. The whole answer stays below the size at which tool results are summarized: the room is shared so that short results are whole, and a cut section says so and how to read the rest.

A sub-agent that fails (the model, the limit of tool calls, a database error) gets a section saying so and the others carry on. Only a stopped flow makes the call itself fail, after every sub-agent has returned.

## Who gets it

`run_subagents` is a tool of the profile catalogue, group "Agents". The built-in profiles `universal`, `pentester`, `recon`, `researcher`, `web-application`, `network-services`, `active-directory`, `api`, `cloud-aws`, `cloud-azure`, `cloud-gcp` and `containers-kubernetes` have it. The `subagents` list of the calling profile limits which profiles it can start; an empty list allows every profile that is switched on for the owner of the flow. A profile cannot list its own key. The profiles are named in the description of the tool, which is the same for the whole subtask.

## A sub-agent

It has its own message chain of type `subagent`, and the model settings, role, tools and limit of tool calls of its profile. It never gets the live browser, `run_subagents`, a question to the user or the end of the subtask, and neither do the specialists it delegates to get the live browser. A specialist working for it starts a new chain and does not continue the last one of the task. It ends by calling `subagent_result`. Its prompts, `subagent` and `question_subagent`, can be edited in the prompt settings like every other.

All sub-agents share the container of the flow. The prompt tells each to write only under `/work/subagents/<subtask id>/<name>` and to leave the services and processes of others alone. That is an instruction to the model, not an enforced boundary.

## What you see

Each sub-agent writes an entry to the agent log when it ends, with its name, profile, task and result. Messages and terminal output it makes are marked `[name]`.

The time budget of a task counts wall-clock time, so sub-agents working side by side use it once; each is told about the budget like any agent.

## Stopping and restarting

Stopping the flow, or restarting the server, ends every sub-agent. The call of the subtask's agent is left without an answer and gets the one every interrupted call gets, asking to try again. Findings and files of the sub-agents up to then are kept; their chains are not continued.
