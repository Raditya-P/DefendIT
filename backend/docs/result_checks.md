# Checked results

Before the result of a subtask counts as done, a `verifier` agent compares it with the record of the engagement.

## When a result is checked

The agent of the subtask calls `done` with success true, and "Check results" is on for the flow (`AGENT_VERIFY_RESULTS` sets the value of an installation, the run settings of a flow override it). The check runs before the result is stored and before the subtask counts as finished. A result with success false, a question to the user and the work of the assistant are not checked.

## The verifier

The verifier has a message chain of its own of type `verifier` and uses the model settings of the adviser. Its prompts, `verifier` and `question_verifier`, can be edited in the settings like every other prompt. It is shown the task, the subtask, the claimed result, the findings recorded in the subtask and, on a second check, the problems of the first.

It can read the tool calls of the flow and the attack chain, run a command or read a file in the sandbox, read one page in the browser, have a finding reproduced by fixed rules, and give a verdict on a finding. It cannot delegate, ask the user, record findings or facts, or use the live browser. It may use 15 tool calls.

## The verdict

It answers with `verification_result`: whether it accepts, a summary and, for a refusal, the problems. A refusal without a problem is not valid and is repaired like any malformed answer.

| Outcome | What happens |
|---|---|
| Accepted | The subtask ends with the result of the agent |
| Refused the first time | The agent gets the problems as the answer of its `done` call and works on, with at least 10 more steps |
| Refused the second time | The result is stored with a note at its end that the check did not confirm it, and why, so that the refiner, the reporter and the reader know |

A subtask is checked at most twice. The stored verifier chains are counted, so a restart does not start over; a second `done` in the same answer of the model is not taken, and a check interrupted by a restart or a stop counts as one.

## Findings

`review_finding` takes the number of a finding, a verdict (`confirmed`, `false_positive` or `unsure`) and a reason. It works only on findings that the checked subtask recorded and changes only one that is still open and that no user has edited: the status is set and the reason is added to the proof of concept, where the findings tab and the report show it. `unsure` changes nothing. A verdict of the check does not mark a finding as edited by a user.

## Reproducing a finding without a model

`recheck_finding` tries to reproduce a finding the checked subtask recorded. The verifier names the finding, the address of the page, one query parameter and the check; code builds the requests, sends them and decides.

| Check | What is sent in the parameter | What counts as proof |
|---|---|---|
| `open_redirect` | An address on a made-up host under `.invalid`, with and without `https:` | A redirect whose `Location` leads a browser to that host |
| `script_injection` | A script element that holds a random marker | The page is HTML and, parsed as a browser does, has that script element. Escaped text, a comment, a text field, a download and a page of another type do not count |
| `path_traversal` | Paths to `/etc/passwd` and `win.ini` | The entry of `root` in `/etc/passwd`, or the sections of `win.ini` |
| `sql_error` | The value followed by a single quote | A syntax error of MySQL, PostgreSQL, SQLite, SQL Server or Oracle. A failed conversion of the value does not count |

Each check first sends the same request with a harmless value. A sign that this answer shows as well is no proof.

The requests are GET, at most four per check, follow no redirect, take at most 15 seconds each and read at most 256 KiB of an answer. They are sent with `curl` from the sandbox of the flow and stand in its terminal log. Host and port must be those of the target of the finding, and the page must lie under the one the target names; a target without a port stands for ports 80 and 443. Anything else is refused before a request is sent.

| Outcome | What happens to the finding |
|---|---|
| Reproduced | It becomes confirmed, under the same conditions as with `review_finding`, and its proof of concept gets a note that it was reproduced without AI, by which rule and with which request |
| Not reproduced | Nothing. The verifier is told that this does not settle it: a page may need a login, a cookie or a form, or show the weakness in another way |
| Could not be checked | Nothing. A request failed, `curl` is missing in the image, the page is longer than what is read of it, came back compressed, or has a Content-Security-Policy that may stop the script |

It never marks a finding as a false positive. A rule can still be deceived, for example by a search page that finds a document quoting `/etc/passwd`, so the note names both requests for a person to repeat.

## When the check cannot be made

A check never holds a flow up. If the model fails, the verifier reaches its limit without a verdict, the earlier checks cannot be read or the time budget of the task is used up, the result counts and the message log of the flow says that it was not checked. A stopped flow stores no result.

## What the user sees

Each outcome is a message in the flow: accepted, sent back with the problems, not confirmed, or not done with the reason. The run of the verifier is in the agent log, with the agent of the subtask as its initiator, and its time counts to the time budget of the task.
