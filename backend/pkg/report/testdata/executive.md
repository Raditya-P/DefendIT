# Assessment of shop.example.com

**Prepared for:** Example Ltd  
**Prepared by:** Acme Security  
**Date:** 5 March 2026

## Summary for Leadership

The shop has **one** serious problem.

## Business Risk

Customer data.

## Priorities

- Fund the fix

## Results at a Glance

| Critical | High | Medium | Low | Informational | Total |
| --- | --- | --- | --- | --- | --- |
| 2 | 0 | 0 | 1 | 0 | 3 |

| # | Finding | Severity | Affected | Status |
| --- | --- | --- | --- | --- |
| 1 | SQL injection in \| search | Critical (9.8) | https://shop.example.com/search | Confirmed |
| 2 | Outdated TLS | Critical (9.1) | 10.0.0.5:443 | Resolved |
| 3 | Directory listing on /static | Low | shop.example.com | Open |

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
