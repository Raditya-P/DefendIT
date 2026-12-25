# Attack Chain

The **attack chain** of a flow is a graph of what was found out about its target: what runs where, what is affected by what, which weakness or credential gave which access, on what host and as whom, and what each privilege escalation started from and led to. It lives in PostgreSQL and needs neither Neo4j nor Graphiti. It belongs to its flow and is deleted with it.

## What fills it

**The agents.** The primary agent, the pentester, the installer, the searcher and the assistant have `record_attack_facts`, which takes a batch of entities and relations, and `search_attack_chain`, which lists the latest facts, the inventory of one kind, or what is linked to one entity.

**Findings.** Recording a finding creates or updates its vulnerability and the host, port or endpoint its target names. Editing a finding is reflected, a false positive is kept and marked, and deleting a finding removes its vulnerability unless another finding describes the same one.

**Scans.** Output of the terminal that holds an nmap report (normal, grepable or XML) is parsed without a model for hosts, open ports, services and versions. This happens beside the command and never delays or fails it.

**Read the results so far.** For a flow that ran without the attack chain, this button rebuilds what it can: findings, scans in the stored output, and then what the flow's model extracts from the record of the work, the output of the terminal and the browser included. The newest part of a very long record is read and the panel says how much was left out. One reading per flow runs at a time; a restart of the server ends it, and what was stored stays.

## Model

| Kind | Identified by |
|---|---|
| `host` | address or name |
| `port`, `service` | host, port and protocol (a service without a port: host and name) |
| `web_app`, `endpoint` | origin, and path for an endpoint |
| `vulnerability`, `misconfiguration` | name and where it is |
| `credential` | type, account and host |
| `account`, `access` | account and host |
| `privilege_change`, `attempt`, `artifact` | name and where it happened |

Every relation points the way an attack moves: `has_port`, `runs_service`, `hosts_app`, `has_endpoint`, `has_vulnerability`, `has_misconfiguration`, `exposes`, `authenticates_as`, `yields_access`, `has_account`, `has_access`, `as_account`, `enables`, `escalates_from`, `escalates_to`, `pivots_to`, `targeted_by` and `produced`.

Recording the same fact again updates it, and the states a node went through are kept for the timeline: sixteen at most, the first among them. A flow holds at most 5000 nodes and 20000 relations; what goes beyond is refused and the agent is told.

## Secrets

The chain says that a credential exists, whose it is, where it came from and whether it was confirmed, never its value. Properties named like a secret are dropped, and values that look like one (private keys, tokens, hashes, passwords in addresses and command lines) are masked, including wherever else the same batch repeats them. Text is free-form, so a secret written as ordinary prose in a name can pass these checks.

## The panel

The **Attack chain** tab of a flow updates while the flow works. It offers five views of the same graph (main attack chain, all actions, infrastructure, access and privilege escalation), folds large sets of equal nodes into one card, and has tables of open ports, weaknesses and credentials and a timeline that replays the graph as it was. The node list and the tables carry the same information as the drawing.

## API

GraphQL has the query `attackChain`, the mutation `readAttackChain`, and the subscription `attackChainChanged`, which signals at most once a second that the chain is to be asked for again. All three follow the owner of the flow, as findings do.

What two flows recorded differently about their target is described in [Comparing Two Flows](flow_comparison.md).
