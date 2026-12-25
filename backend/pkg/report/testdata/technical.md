# Assessment of shop.example.com

**Prepared for:** Example Ltd  
**Prepared by:** Acme Security  
**Date:** 5 March 2026

## Technical Summary

The shop has **one** serious problem.

## Attack Narrative

First a scan.

## Results at a Glance

| Critical | High | Medium | Low | Informational | Total |
| --- | --- | --- | --- | --- | --- |
| 2 | 0 | 0 | 1 | 0 | 3 |

| # | Finding | Severity | Affected | Status |
| --- | --- | --- | --- | --- |
| 1 | SQL injection in \| search | Critical (9.8) | https://shop.example.com/search | Confirmed |
| 2 | Outdated TLS | Critical (9.1) | 10.0.0.5:443 | Resolved |
| 3 | Directory listing on /static | Low | shop.example.com | Open |

## Findings

### 1. SQL injection in | search

| Property | Value |
| --- | --- |
| Severity | Critical (9.8) |
| Affected | https://shop.example.com/search |
| Status | Confirmed |
| CVSS vector | CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H |
| CWE | CWE-89 |

#### Description

##### Overview
The `q` parameter reaches the query.

###### Detail
It is not **escaped**.

#### Impact

Full read of the database.

#### Proof of Concept

```
$ curl 'https://shop.example.com/search?q=1%27'
SQL syntax error	near <q>
```

#### Remediation

Use bound parameters. Then review the other queries.

### 2. Outdated TLS

| Property | Value |
| --- | --- |
| Severity | Critical (9.1) |
| Affected | 10.0.0.5:443 |
| Status | Resolved |

#### Description

TLS 1.0 is offered.

#### Remediation

Require TLS 1.2.

### 3. Directory listing on /static

| Property | Value |
| --- | --- |
| Severity | Low |
| Affected | shop.example.com |
| Status | Open |

#### Description

The web server lists the directory.

#### Remediation

Disable autoindex.

## What Was Not Tested

Hosts, ports, services and pages on record: 6, of which 3 with a finding, 1 with a recorded test but no finding, and 2 with no recorded test.

"No recorded test" does not mean safe or vulnerable: the record holds nothing that tested the item. Whatever was never discovered is not counted.

| Type | No recorded test | Details |
| --- | --- | --- |
| Endpoint | https://shop.example.com/cart\|new | Noted but not confirmed: Verbose errors |
| Service | 10.0.0.5:22/tcp | ssh, OpenSSH 9.2p1 |

Planned work that failed or was not finished:

| Activity | Status |
| --- | --- |
| Try injections | Failed |
| Collect evidence | Created |

## Remediation Plan

| Order | Finding | Severity | Action |
| --- | --- | --- | --- |
| 1 | 1. SQL injection in \| search | Critical | Use bound parameters. |
| 2 | 3. Directory listing on /static | Low | Disable autoindex. |

## Appendix A. Severity Scale

| Severity | CVSS 3.1 score | Meaning |
| --- | --- | --- |
| Critical | 9.0 - 10.0 | Exploitable now with severe consequences. Fix immediately. |
| High | 7.0 - 8.9 | Exploitable with serious consequences. Fix as a priority. |
| Medium | 4.0 - 6.9 | Exploitable under conditions, or with limited consequences. Schedule a fix. |
| Low | 0.1 - 3.9 | Hard to exploit or of little consequence. Fix when convenient. |
| Informational | 0.0 | No direct risk. Worth knowing. |

## Appendix B. Work Performed

| # | Activity | Status |
| --- | --- | --- |
| 1 | Test the shop | Finished |
| 1.1 | Scan ports | Finished |
| 1.2 | Try injections | Failed |
| 2 | Write up | Waiting |
| 2.1 | Collect evidence | Created |
