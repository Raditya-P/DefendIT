# Exact Values and Recall

An engagement turns on exact strings: an address with one digit missing is another host, and a hash with one character changed is no hash at all. A language model copies such strings by producing them again, and now and then gets one wrong. Two features work against that: a check of what agents are about to do, and a way for them to read back what was really printed.

## The check

It is on unless `DATA_INTEGRITY_ENABLED=false`.

The **known values** of a flow are the IPv4 and IPv6 addresses, networks, domains, URLs, e-mail addresses, hashes, tokens, user and password pairs and CVE ids that appear in what the user wrote and in raw tool output: the terminal, files, the browser, the live browser and MCP functions. Text a model wrote, a summarized result included, adds nothing to them.

Before a command runs, a file is written, a browser opens an address or runs a script, an MCP function is called, or a finding or a fact of the attack chain is recorded, the values in the arguments are compared with the known ones. A value that is not known but looks like a damaged copy of one (a character or two off, a dropped or swapped digit, a missing label, cut short, or a placeholder such as `<ip>` or `10.0.0.x`) stops the call. The agent gets both values and is told to check. The flow's messages show `Not run: ... looks wrong`.

Repeating the identical call runs it, and the value is not questioned again in that flow. Two hosts may well differ by one digit, so the check asks once and never changes a value itself. New values that resemble nothing known pass, and the rules leave alone what testing does all the time: ranges, host and subdomain enumeration, counting identifiers and generated payloads.

What one agent hands to another (the question, the result) and the result of a subtask are not refused; a note naming the doubtful and the known value is added to them.

When a long conversation is summarized, exact values of the replaced part that the summary lost or changed are appended to it, the newest first and at most 40 of them.

Known values are kept in memory, a bounded number per flow, and read again from the stored records after a restart. The record is then slightly narrower: summarized results are left out, and terminal output comes from the terminal log.

## Recall

The `memorist` and the assistant have two tools over the recorded tool calls of their own flow:

| Tool | What it does |
|---|---|
| `search_tool_calls` | Finds calls by words, tool, subtask and time, newest first, with a short excerpt of each |
| `read_tool_call` | Returns the arguments and the whole output of one call, in pages |

Both read what the flow log stores, so a secret that is masked there stays masked. The search uses a trigram index over the arguments and the output.

## Follow-up tasks

The plan of a task after the first one is given what the flow already has: the earlier tasks and their results (shortened when there are many), the recorded findings, the tool calls that ran the longest with their ids, and the files that were written. It is assembled from the database without a model call and has a fixed size limit.
