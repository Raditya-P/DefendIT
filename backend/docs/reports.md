# Findings and Reports

A **finding** is one weakness an agent has verified, stored as a record with its own rating. A **report** is a document built from the findings of a flow. Both belong to a flow, are shown on its **Findings** and **Reports** tabs, and are deleted with it.

The **Report** menu in the header of a flow is something else: it prints the transcript of the flow, task by task, and knows nothing about findings.

## How a finding is recorded

The agents that verify weaknesses have a `record_finding` tool. It takes a title, the affected target, a rating, a description, a proof of concept, the impact and the remediation, and it works with or without a CVSS 3.1 vector: a vector that can be scored decides both the score and the severity, otherwise the severity the agent named stands.

Recording the same title and target again updates the record. Once a user has edited a finding, agents no longer change it.

A new finding is open. Where results are checked (see [Checked results](result_checks.md)), the check of the subtask that recorded it may set it to confirmed or to false positive and adds its reason to the proof of concept; a user can set any status.

A finding marked as a false positive stays on the tab and is left out of every report made or refreshed from then on.

## How a report is made

A template says which sections a report has, in what order, and what the model is asked to write in each. Three templates ship with DefendIT; users make their own (see **Templates of your own**).

| Template | Narrative the model writes | What is generated from the records |
|---|---|---|
| Client | Executive summary, scope and approach, recommendations | Overview, one chapter per finding, what was not tested, severity scale, work performed |
| Technical | Technical summary, attack narrative | The same, and a remediation plan |
| Executive | Summary for leadership, business risk, priorities | Overview, what was not tested |

Only the narrative comes from a model, one call per written section (and one per finding of a repeated section), through the provider of the flow and the settings of its `reporter` agent. Ratings, tables and finding chapters are generated without a model, so it can neither change a score nor lose a finding. Their headings are in English, or in Indonesian when the language of the report is Indonesian; the narrative is written in the language of the report, which is the language of the flow unless another is given.

With **Look for missed findings** on, the model first reads the results of the flow for weaknesses no agent recorded and adds them to the findings. This is how a flow that ran before findings existed gets them.

A flow has one report in the making at a time. A section the model fails to write is left out and the reason is shown beside the report. A report interrupted by a restart of the server is marked as failed.

**Change the text** sends an instruction in plain words to the model, which may rewrite the narrative sections and nothing else. To correct a finding, edit it and use **Refresh from findings**, which rebuilds the document around the narrative it already has, without a model.

## Templates of your own

**Settings → Report templates** lists the shipped templates and your own, at most 100 per user. A shipped one can be copied but not changed. A template is a list of sections, ordered with the move buttons; written and fixed text sections may hold subsections one level deep.

| Section type | What it is |
|---|---|
| Written by the model | A heading, a prompt, a length, and what the model is shown: findings, results of the tasks, scope, statistics |
| Repeated per finding | The model writes it once for each finding of the chosen severity or higher, worst first |
| Fixed text | A heading and Markdown of your own with the variables `{{company}}`, `{{client}}`, `{{flow}}`, `{{title}}`, `{{date}}`, `{{language}}`, `{{findings.total}}`, `{{findings.critical}}`, `{{findings.high}}`, `{{findings.medium}}`, `{{findings.low}}` and `{{findings.info}}`. An unknown variable is refused on save; a variable inside code is left as typed |
| Generated block | A table of contents, the overview, a list of all findings, the finding chapters, what was not tested, the remediation plan, the severity scale, the work performed, or an appendix of evidence, built from the records |

A section can be included always, only when there are findings, or only with a finding of a severity or higher. A template may also set the cover title, and override the accent color and the footer of the branding.

A template has at most 40 sections and a report asks the model at most 40 times; the written sections are served first, and the findings of a repeated section left over are named beside the report. A section with nothing under it is left out of the document.

A report stores a copy of the template it was made from, so editing or deleting a template changes no report, and **Refresh from findings** and **Change the text** keep working on the copy. Reports made before templates were editable use the shipped one of their name.

A template exports as a JSON file with a `version` field. An import is validated like input typed in the editor, holds at most 1 MiB, and gets a number after its name if the name is taken.

## What was not tested

The block **What Was Not Tested** compares the hosts, ports, services, web applications and endpoints on the [attack chain](attack_chain.md) of the flow with what was done to them. It opens with the counts, lists what has no recorded test, and then the subtasks that failed or were not finished. Code computes it from the records; no model takes part. Each of the two tables shows at most 50 rows and says how many are left out.

An item has a recorded test when at least one of these is on record:

- a finding on it. One marked as a false positive counts as a test without a finding;
- an attempt an agent recorded against it or against a weakness on it, whether or not it succeeded. An attempt that was a scan or a search, or that says of itself that it never ran, does not count;
- a terminal command that ended with exit code 0 and either aimed a testing tool such as sqlmap, nikto, nuclei, hydra or testssl at it, or sent it a request with an attack payload through curl.

Finding an item is not testing it, so port scanners, crawlers and directory searches count for nothing. In doubt an item is listed as untested: a command inside a loop, a condition or a script, one that runs in the background, one with a list of targets in a file, one whose output was shortened by a model, and a test made with the browser tool leave no test on record here unless the agent recorded an attempt or a finding. "No recorded test" therefore means neither safe nor vulnerable.

A port and its service are one item, and so are a web application and its front page. A host is not listed when an open port, a service or a page on it is on record, because that is counted instead. A closed or filtered port is not listed either. A weakness that was noted without a finding or an attempt is named beside its item, and such items come first.

The counts cover only what was discovered. A host nobody found is missing from them, and a flow without an attack chain says that there is nothing to measure against. **Refresh from findings** measures again. If the attack chain cannot be read, the report is made without the counts and the reason is shown beside it.

## Values to check

Every address, domain, port, path, e-mail address, hash and CVE number in the narrative, the findings and the listed untested items of a report is looked up in what the user wrote and in the raw output of the tools of its flow. The ones found in neither are listed above the report with the section they stand in: the model may have made them up or got them wrong. A listed value can still be right, for example one that you typed into a finding yourself.

The check covers the first 500 distinct values of a report.

## Formats

| Format | Where it is made | Branding |
|---|---|---|
| Markdown | Server | Company name |
| Word (`.docx`) | Server | Logo, accent color, footer, company name |
| PDF | Browser | Logo, accent color, footer, company name |
| Archive (`.zip`) | Server | As for the formats in it |

The archive holds the Markdown and Word documents, `findings.json`, `findings.csv`, the files and the screenshots of the flow as far as the user may download them, and `manifest.json` with the size and the SHA-256 of every file. A finding whose CVE is in [CISA's catalog of known exploited vulnerabilities](known_exploited.md) says so in its chapter, under `known_exploited` in `findings.json` and in the last column of `findings.csv`; one that says nothing is not listed there, which does not mean that nobody exploits it. The archive carries at most 1 GiB of files; what does not fit is named under `skipped` in the manifest.

The branding is set per user under **Settings → Report branding**; a template may override the color and the footer. The logo, the color and the footer are applied when a document is downloaded; the company name is part of the text, so an existing report shows a new one after a refresh.

## API

GraphQL has the queries `findings`, `flowReports` and `reportBranding`, the mutations `updateFinding`, `deleteFinding`, `createFlowReport`, `reviseFlowReport`, `refreshFlowReport`, `deleteFlowReport` and `updateReportBranding`, the query `reportTemplates` and `exportReportTemplate`, the mutations `createReportTemplate`, `updateReportTemplate` (which takes the `revision` that was read), `deleteReportTemplate` and `importReportTemplate` (privileges `settings.report_templates.view` and `.edit`), and an `Added`, `Updated` and `Deleted` subscription for both findings and reports. `createFlowReport` returns at once with the status `generating`; the finished report arrives through `flowReportUpdated`.

The files are served over REST:

```
GET /api/v1/flows/{flowID}/reports/{reportID}/export?format=md|docx|zip
```
