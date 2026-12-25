# Comparing Two Flows

Testing the same target again raises the question of what is different now. **Compare with an earlier flow** on the **Findings** tab of a flow answers it from the records of both flows: choose an earlier flow, and DefendIT lists which findings and which hosts, ports, services, web apps and endpoints are new, changed, or not found this time. No model takes part, nothing is stored, and neither flow is changed.

## What "not found this time" means

It means that the later flow has no record of it, and nothing more. The later flow may have had another task, a smaller scope or less time, so it may never have looked. Whether something is fixed is for a new test of that very thing to show.

## What is compared

| Record | The same in both flows when | Changed when |
|---|---|---|
| Finding | title and target are equal, whatever their case | severity or status differs |
| Host, port, service, web app, endpoint | kind and key of the [attack chain](attack_chain.md) are equal | state, name, product or version differs, whatever its case |

An agent that words the title of a weakness differently the second time makes it one new finding and one that was not found this time, so read the two lists side by side.

**False positives.** A finding is left out when every flow that has it calls it a false positive. One that a flow reports and the other calls a false positive is listed as changed, because that verdict is the news.

**Properties only one flow recorded** do not count as a change: a scan without version detection says nothing about the version.

**What the attack chain holds beyond that** (credentials, accounts, access, attempts) tells how a flow went and not what the target is, so it is not compared. Weaknesses are compared as findings.

Every list ends after 200 entries. Its total counts the rest too, and what did not change is given only as a number.

## API

The GraphQL query `flowComparison(flowId, earlierFlowId)` returns both comparisons. The caller needs the right to view both flows, as for their findings and attack chains, so a flow of another user is refused unless the caller is an administrator. A flow cannot be compared with itself. The server does not check which flow is older: `earlierFlowId` is simply the one that the other is compared with.
