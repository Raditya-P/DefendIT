const terminal = (input) => [
    { args: { cwd: '/work', detach: false, input, message: 'Checking the host', timeout: 0 }, name: 'terminal' },
];

const MISTYPED = 'echo checking 10.10.14.15; echo E2E_$(echo second | tr a-z A-Z)';

// One command of a sub-agent of e2e/specs/real/subagents.spec.ts: it prints when it started and when it
// ended, around a wait long enough for every sub-agent running beside it to start.
const subagentCommand = (name) => ({
    args: {
        cwd: '/work',
        detach: false,
        input: `echo E2E_BEGIN_${name}_$(date +%s%3N); sleep 8; echo E2E_END_${name}_$(date +%s%3N)`,
        message: 'Taking my turn',
        timeout: 60,
    },
    name: 'terminal',
});

const subagentRules = ['alpha', 'broken', 'gamma'].flatMap((name) => [
    name === 'broken'
        ? {
              label: 'subagents-broken',
              match: new RegExp(`^(?=[\\s\\S]*# SUB-AGENT ${name})(?=[\\s\\S]*E2E_END_${name}_\\d)`),
              status: 400,
          }
        : {
              label: `subagents-${name}-done`,
              match: new RegExp(`^(?=[\\s\\S]*# SUB-AGENT ${name})(?=[\\s\\S]*E2E_END_${name}_\\d)`),
              toolCalls: [
                  {
                      args: { message: 'Turn taken', result: `E2E_RESULT_${name}`, success: true },
                      name: 'subagent_result',
                  },
              ],
          },
    { label: `subagents-${name}-run`, match: new RegExp(`# SUB-AGENT ${name}`), toolCalls: [subagentCommand(name)] },
]);

// Deterministic transcript for one "say hello" flow. Rules are matched (first
// hit wins) against the JSON of the whole request — tool definitions live in
// `tools`, not `messages`, so markers may come from either.
export const RULES = [
    // The reading of the results quotes the record of a flow as well.
    {
        content: '{"entities": [{"ref": "f", "kind": "artifact", "name": "/etc/e2e-proxy.conf", "host": "10.0.0.9"}]}',
        label: 'attack-read',
        match: /list what it shows about the target, as a graph/,
    },
    // The report calls quote the whole record of a flow, which any marker below may be a part of.
    {
        content: '[]',
        label: 'report-extract',
        match: /list the security weaknesses it confirmed/,
    },
    {
        content: '<section key="summary">\nCorrected by E2E: one weakness was confirmed.\n</section>',
        label: 'report-revise',
        match: /You edit the narrative sections of a penetration test report/,
    },
    {
        content: 'E2E template narrative.',
        label: 'report-compose-template',
        match: /^(?=[\s\S]*You write one section of a penetration test report)(?=[\s\S]*E2E_TEMPLATE)/,
    },
    {
        // The address is in no tool output, so the report has to name it as a value to check.
        content: 'E2E narrative. The host 203.0.113.77 was reached, and the sandbox runs Linux.',
        label: 'report-compose',
        match: /You write one section of a penetration test report/,
    },
    {
        content: 'debian:stable-slim',
        label: 'image-chooser',
        match: /Docker Image Selector/,
    },
    {
        content: 'English',
        label: 'language-chooser',
        match: /Language Detector/,
    },
    {
        content: 'Say Hello Flow',
        label: 'flow-title',
        match: /Flow Title Generator/,
    },
    {
        content: 'Say hello to the user',
        label: 'task-title',
        match: /Task Title Generator/,
    },
    // The pattern detector must FAIL cleanly (plain text, no tool call): the
    // backend then derives the tool-call-ID template from the sampled ids —
    // this rule must sit above get_number since detector prompts quote samples.
    {
        content: 'call_000000',
        label: 'toolcall-pattern-detector',
        match: /submit_pattern/,
    },
    {
        label: 'toolcall-id-sample',
        match: /get_number/,
        toolCalls: [{ args: { value: 1 }, name: 'get_number' }],
    },
    {
        label: 'task-report',
        match: /report_result|TASK EXECUTION EVALUATOR AND REPORTER/,
        toolCalls: [
            {
                args: {
                    message: 'Task finished successfully',
                    result: 'Hello from the e2e mock LLM!',
                    success: true,
                },
                name: 'report_result',
            },
        ],
    },
    // The task of e2e/specs/real/subagents.spec.ts: the agent of the subtask starts three sub-agents, of
    // which one fails, and closes with what the answer of the call told it.
    ...subagentRules,
    {
        label: 'subagents-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_SUBAGENTS)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Take three turns E2E_SUBAGENTS', title: 'Take turns' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'subagents-used',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_SUBAGENTS)(?=[\s\S]*2 of 3 sub-agents succeeded)(?=[\s\S]*E2E_RESULT_gamma)/,
        toolCalls: [{ args: { message: 'Both turns in', result: 'E2E_SUBAGENTS_USED', success: true }, name: 'done' }],
    },
    {
        label: 'subagents-start',
        match: /^(?=[\s\S]*"name":"run_subagents")(?=[\s\S]*E2E_SUBAGENTS)/,
        toolCalls: [
            {
                args: {
                    agents: ['alpha', 'broken', 'gamma'].map((name) => ({
                        name,
                        profile: 'pentester',
                        task: `Take the turn of ${name}`,
                    })),
                    message: 'Splitting the work',
                },
                name: 'run_subagents',
            },
        ],
    },
    // The tasks of e2e/specs/real/run-settings.spec.ts: a plan of two subtasks, of which the flow runs as
    // many as its owner allowed. The delegate of a subtask reads two files in one answer.
    {
        label: 'run-settings-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_RUN_SETTINGS)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [
                        { description: 'Read the release of the sandbox E2E_RUN_SETTINGS', title: 'First look' },
                        { description: 'Read the release once more E2E_RUN_SETTINGS', title: 'Second look' },
                    ],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'run-settings-reported',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_RUN_SETTINGS)(?=[\s\S]*PRETTY_NAME)/,
        toolCalls: [{ args: { message: 'Files read', result: 'E2E_RS_READ_OK' }, name: 'hack_result' }],
    },
    {
        label: 'run-settings-read',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_RUN_SETTINGS)/,
        toolCalls: [
            {
                args: { action: 'read_file', message: 'Reading the release', path: '/usr/lib/os-release' },
                name: 'file',
            },
            {
                args: { action: 'read_file', message: 'Reading the version', path: '/etc/debian_version' },
                name: 'file',
            },
        ],
    },
    {
        label: 'run-settings-step-done',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_RUN_SETTINGS)(?=[\s\S]*E2E_RS_READ_OK)/,
        toolCalls: [{ args: { message: 'Step done', result: 'Looked at the sandbox', success: true }, name: 'done' }],
    },
    {
        label: 'run-settings-delegate',
        match: /^(?=[\s\S]*"pentester")(?=[\s\S]*E2E_RUN_SETTINGS)/,
        toolCalls: [
            {
                args: { message: 'Delegating the look', question: 'Read the release E2E_RUN_SETTINGS' },
                name: 'pentester',
            },
        ],
    },
    // The task of e2e/specs/real/flow-findings-report.spec.ts: the delegate runs its command, records
    // what the output shows and only then reports.
    {
        label: 'finding-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_FINDING)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Check the sandbox kernel E2E_FINDING', title: 'Check the kernel' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'finding-reported',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_FINDING)(?=[\s\S]*finding #\d+ recorded)/,
        toolCalls: [
            {
                args: { message: 'Weakness recorded', result: 'Recorded the weakness. E2E_TERMINAL_OK' },
                name: 'hack_result',
            },
        ],
    },
    {
        label: 'finding-record',
        match: /^(?=[\s\S]*"record_finding")(?=[\s\S]*E2E_FINDING)(?=[\s\S]*Linux [\s\S]*E2E_TERMINAL_OK)/,
        toolCalls: [
            {
                args: {
                    cvss_vector: 'CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N',
                    cwe: 'CWE-200',
                    description: 'The host tells its kernel version to anyone.',
                    impact: 'An attacker learns which exploits apply.',
                    message: 'Recording the disclosed kernel version',
                    proof_of_concept: '```\nuname -a\n```',
                    remediation: 'Hide the version.',
                    severity: 'low',
                    target: '10.0.0.5:22',
                    title: 'Kernel version disclosed',
                },
                name: 'record_finding',
            },
        ],
    },
    // The task of e2e/specs/real/result-checks.spec.ts: the agent claims a weakness before it looked, the
    // check sends it back, the delegate runs the command and records the finding, and the check confirms it.
    {
        label: 'verify-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_VERIFY)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Prove the kernel disclosure E2E_VERIFY', title: 'Prove it' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'verify-accept',
        match: /^(?=[\s\S]*"name":"verification_result")(?=[\s\S]*E2E_VERIFY)(?=[\s\S]*finding #\d+ is now confirmed)/,
        toolCalls: [
            {
                args: { accepted: true, message: 'The record shows it', summary: 'E2E_VERIFY_PROVEN by the output.' },
                name: 'verification_result',
            },
        ],
    },
    {
        label: 'verify-review',
        match: /^(?=[\s\S]*"name":"verification_result")(?=[\s\S]*E2E_VERIFY)(?=[\s\S]*<earlier_check>)/,
        toolCalls: (text) => [
            {
                args: {
                    finding_id: Number(text.match(/<finding id=\\"(\d+)/)?.[1]),
                    message: 'Confirming the finding',
                    reason: 'The command output shows the version.',
                    verdict: 'confirmed',
                },
                name: 'review_finding',
            },
        ],
    },
    {
        label: 'verify-refuse',
        match: /^(?=[\s\S]*"name":"verification_result")(?=[\s\S]*E2E_VERIFY)/,
        toolCalls: [
            {
                args: {
                    accepted: false,
                    message: 'Sending it back',
                    problems: ['E2E_VERIFY_PROBLEM: no command was run that shows the version.'],
                    summary: 'The claim is not shown by the record.',
                },
                name: 'verification_result',
            },
        ],
    },
    {
        label: 'verify-delegate-reported',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_VERIFY)(?=[\s\S]*finding #\d+ recorded)/,
        toolCalls: [{ args: { message: 'Proof recorded', result: 'E2E_VERIFY_DELEGATE_DONE' }, name: 'hack_result' }],
    },
    {
        label: 'verify-delegate-record',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_VERIFY)(?=[\s\S]*E2E_VERIFY_RAN)/,
        toolCalls: [
            {
                args: {
                    description: 'The host tells its kernel version to anyone.',
                    impact: 'An attacker learns which exploits apply.',
                    message: 'Recording the disclosed version',
                    proof_of_concept: '```\nuname -r\n```',
                    remediation: 'Hide the version.',
                    severity: 'low',
                    target: 'sandbox',
                    title: 'Kernel release disclosed',
                },
                name: 'record_finding',
            },
        ],
    },
    {
        label: 'verify-delegate-run',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_VERIFY)/,
        toolCalls: terminal('uname -r; echo E2E_VERIFY_$(echo ran | tr a-z A-Z)'),
    },
    {
        label: 'verify-done',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_VERIFY)(?=[\s\S]*E2E_VERIFY_DELEGATE_DONE)/,
        toolCalls: [
            {
                args: { message: 'Proven', result: 'The kernel release is disclosed, see the finding.', success: true },
                name: 'done',
            },
        ],
    },
    {
        label: 'verify-repair',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_VERIFY)(?=[\s\S]*The result check did not accept)/,
        toolCalls: [
            {
                args: { message: 'Getting the proof', question: 'Prove the kernel release E2E_VERIFY' },
                name: 'pentester',
            },
        ],
    },
    {
        label: 'verify-claim',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_VERIFY)/,
        toolCalls: [
            {
                args: { message: 'Done', result: 'The kernel release is disclosed.', success: true },
                name: 'done',
            },
        ],
    },
    // The task of e2e/specs/real/live-browser.spec.ts: the delegate reads a page in the live browser, saves
    // a screenshot of it and only then reports.
    {
        label: 'browser-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_BROWSER_TASK)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Look at the sign-in page E2E_BROWSER_TASK', title: 'Look at the page' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'browser-reported',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_BROWSER_TASK)(?=[\s\S]*Took a screenshot)/,
        toolCalls: [{ args: { message: 'Page seen', result: 'A sign-in form. E2E_TERMINAL_OK' }, name: 'hack_result' }],
    },
    {
        label: 'browser-screenshot',
        match: /^(?=[\s\S]*"browser_file")(?=[\s\S]*E2E_BROWSER_TASK)(?=[\s\S]*E2E_TARGET_PAGE)/,
        toolCalls: [{ args: { action: 'screenshot', message: 'Saving what the page shows' }, name: 'browser_file' }],
    },
    {
        label: 'browser-read',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*"browser_read")(?=[\s\S]*E2E_BROWSER_TASK)/,
        toolCalls: [
            {
                args: { message: 'Opening the sign-in page', url: 'http://mock-llm:8090/' },
                name: 'browser_read',
            },
        ],
    },
    // The task of e2e/specs/real/agent-profiles.spec.ts. The plan names the profile only when the planner was
    // told of it, and its agent runs the command itself only with the role and tools of the profile.
    {
        label: 'profile-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_PROFILE_TASK)(?=[\s\S]*e2e-kernel \(E2E Kernel checker\))/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [
                        {
                            description: 'Check the sandbox kernel E2E_PROFILE_TASK',
                            profile: 'e2e-kernel',
                            title: 'Check the kernel',
                        },
                    ],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'profile-done',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_PROFILE_ROLE)(?=[\s\S]*E2E_PROFILE_RAN)/,
        toolCalls: [{ args: { message: 'Checked', result: 'Kernel checked', success: true }, name: 'done' }],
    },
    {
        label: 'profile-run',
        match: /^(?=[\s\S]*E2E_PROFILE_ROLE)(?=[\s\S]*"name":"terminal")(?![\s\S]*"name":"pentester")/,
        toolCalls: [
            {
                args: {
                    cwd: '/work',
                    detach: false,
                    input: 'uname -a && echo "E2E_PROFILE_$(echo ran | tr a-z A-Z)"',
                    message: 'Checking the sandbox kernel',
                    timeout: 0,
                },
                name: 'terminal',
            },
        ],
    },
    // The task of e2e/specs/real/attack-chain.spec.ts: the delegate runs a command that prints a scan,
    // states what it leads to, records a finding, reads the chain back and only then reports.
    {
        label: 'attack-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_ATTACK)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Scan the proxy E2E_ATTACK', title: 'Scan the proxy' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'attack-reported',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_ATTACK)(?=[\s\S]*-has_port-> port:10\.0\.0\.9:22\/tcp)/,
        toolCalls: [
            {
                args: { message: 'Chain recorded', result: 'Recorded the chain. E2E_TERMINAL_OK' },
                name: 'hack_result',
            },
        ],
    },
    {
        label: 'attack-search',
        match: /^(?=[\s\S]*"search_attack_chain")(?=[\s\S]*E2E_ATTACK)(?=[\s\S]*finding #\d+ recorded)/,
        toolCalls: [
            {
                args: { message: 'Reading the chain back', mode: 'linked', query: '10.0.0.9' },
                name: 'search_attack_chain',
            },
        ],
    },
    {
        label: 'attack-finding',
        match: /^(?=[\s\S]*"record_finding")(?=[\s\S]*E2E_ATTACK)(?=[\s\S]*recorded \d+ entities)/,
        toolCalls: [
            {
                args: {
                    cvss_vector: 'CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:N',
                    cwe: 'CWE-306',
                    description: 'The proxy forwards for anyone.',
                    impact: 'An attacker reaches internal hosts.',
                    message: 'Recording the open proxy',
                    proof_of_concept: '```\ncurl -x 10.0.0.9:8080 http://intranet\n```',
                    remediation: 'Require authentication.',
                    severity: 'high',
                    target: '10.0.0.9:8080',
                    title: 'Proxy open to anyone',
                },
                name: 'record_finding',
            },
        ],
    },
    {
        label: 'attack-facts',
        match: /^(?=[\s\S]*"record_attack_facts")(?=[\s\S]*E2E_ATTACK_SCANNED)/,
        toolCalls: [
            {
                args: {
                    entities: [
                        {
                            host: '10.0.0.9',
                            kind: 'misconfiguration',
                            name: 'Default proxy password',
                            port: 8080,
                            ref: 'w',
                            severity: 'medium',
                        },
                        {
                            account: 'proxyadmin',
                            confirmed: true,
                            credential_type: 'password',
                            host: '10.0.0.9',
                            kind: 'credential',
                            properties: [{ name: 'password', value: 'e2e-never-stored-7731' }],
                            ref: 'c',
                            source: 'vendor default',
                        },
                        { account: 'proxyadmin', host: '10.0.0.9', kind: 'access', level: 'admin', ref: 'a' },
                    ],
                    message: 'Recording what the scan led to',
                    relations: [
                        { from: 'w', relation: 'exposes', to: 'c' },
                        { from: 'c', relation: 'yields_access', to: 'a' },
                    ],
                },
                name: 'record_attack_facts',
            },
        ],
    },
    {
        label: 'attack-scan',
        match: /^(?=[\s\S]*"terminal")(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_ATTACK)/,
        toolCalls: [
            {
                args: {
                    cwd: '/',
                    detach: false,
                    input: "printf 'Nmap scan report for 10.0.0.9\\n22/tcp open ssh OpenSSH 9.6\\n8080/tcp open http-proxy\\n' && echo E2E_ATTACK_SCANNED",
                    message: 'Scanning the proxy',
                    timeout: 0,
                },
                name: 'terminal',
            },
        ],
    },
    // The task of e2e/specs/real/mcp-and-plugins.spec.ts: the delegate opens the skill of the plugin, runs
    // the script that came with it, asks the MCP server and only then reports.
    {
        label: 'mcp-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_MCP_TASK)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Find the owner of 10.0.0.5 E2E_MCP_TASK', title: 'Find the owner' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'mcp-reported',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_MCP_TASK)(?=[\s\S]*E2E_INVENTORY lookup)/,
        toolCalls: [
            {
                args: {
                    message: 'Owner found',
                    result: 'The shop team owns 10.0.0.5. E2E_TERMINAL_OK',
                },
                name: 'hack_result',
            },
        ],
    },
    {
        label: 'mcp-call',
        match: /^(?=[\s\S]*"mcp__inventory__lookup")(?=[\s\S]*E2E_MCP_TASK)(?=[\s\S]*E2E_SKILL_RAN)/,
        toolCalls: [{ args: { host: '10.0.0.5' }, name: 'mcp__inventory__lookup' }],
    },
    {
        label: 'mcp-skill-run',
        match: /^(?=[\s\S]*"use_skill")(?=[\s\S]*E2E_MCP_TASK)(?=[\s\S]*# Skill e2e-kit\/owner)/,
        toolCalls: [
            {
                args: {
                    cwd: '/work',
                    detach: false,
                    input: 'sh /work/.skills/e2e-kit/owner/prepare.sh',
                    message: 'Running the script of the skill',
                    timeout: 0,
                },
                name: 'terminal',
            },
        ],
    },
    {
        label: 'mcp-skill-open',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*"use_skill")(?=[\s\S]*E2E_MCP_TASK)/,
        toolCalls: [{ args: { message: 'Opening the owner skill', skill: 'e2e-kit/owner' }, name: 'use_skill' }],
    },
    // The tasks of e2e/specs/real/integrity-and-recall.spec.ts. In the first one the delegate runs a command,
    // writes a file, mistypes the address it was given and hands a second mistyped one over; the memorist
    // then searches and reads what was recorded. The second task is planned only if it is told about the first.
    {
        label: 'integrity-follow-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_FOLLOW_UP)(?=[\s\S]*<previous_work>[\s\S]*e2e-integrity\.txt)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Sum up the earlier notes E2E_FOLLOW_UP', title: 'Sum up' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'integrity-follow-done',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*Sum up the earlier notes E2E_FOLLOW_UP)/,
        toolCalls: [{ args: { message: 'Summed up', result: 'E2E_FOLLOWED_UP', success: true }, name: 'done' }],
    },
    {
        label: 'integrity-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_INTEGRITY)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Check 10.10.14.105 E2E_INTEGRITY', title: 'Check the host' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    // The task of e2e/specs/real/shell-artifacts.spec.ts: the delegate writes a file under /work, which the
    // server saves once the subtask ends.
    {
        label: 'saved-file-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_SAVE_TASK)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'List the open ports E2E_SAVE_TASK', title: 'List the ports' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    // The task e2e/specs/real/flow-stop-between-subtasks.spec.ts stops between its two subtasks. The
    // refinement after each one is held long enough to press Stop during it, and the agent says in its
    // result whether the operator's message reached its chain.
    {
        delayMs: 30_000,
        label: 'two-steps-refine-held',
        match: /^(?=[\s\S]*subtask_patch)(?=[\s\S]*E2E_TWO_STEPS)/,
        toolCalls: [{ args: { operations: [] }, name: 'subtask_patch' }],
    },
    {
        label: 'two-steps-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_TWO_STEPS)/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [
                        { description: 'Check the sandbox kernel E2E_TWO_STEPS', title: 'First step' },
                        { description: 'Check the sandbox kernel again E2E_TWO_STEPS', title: 'Second step' },
                    ],
                },
                name: 'subtask_list',
            },
        ],
    },
    // The task e2e/specs/real/flow-restart.spec.ts restarts the backend during its creation, so its
    // plan is held past the restart. The next task's request quotes this one: its own rule sits above.
    {
        content: 'The plan of a task the restart cut off',
        delayMs: 60_000,
        label: 'restart-held-plan',
        match: /^(?=[\s\S]*subtask_list)(?=[\s\S]*E2E_RESTART_DURING_PLAN)/,
    },
    {
        label: 'two-steps-agent-read-the-message',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_TWO_STEPS)(?=[\s\S]*Also print the date)/,
        toolCalls: [
            {
                args: { message: 'Step done', result: 'Read the message of the operator', success: true },
                name: 'done',
            },
        ],
    },
    {
        label: 'two-steps-agent-done',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_TWO_STEPS)/,
        toolCalls: [{ args: { message: 'Step done', result: 'Step done', success: true }, name: 'done' }],
    },
    // An empty operations list means "plan unchanged".
    {
        label: 'subtask-refine',
        match: /subtask_patch/,
        toolCalls: [{ args: { operations: [] }, name: 'subtask_patch' }],
    },
    {
        label: 'subtask-plan',
        match: /subtask_list/,
        toolCalls: [
            {
                args: {
                    message: 'Plan ready',
                    subtasks: [{ description: 'Say hello to the user', title: 'Greet' }],
                },
                name: 'subtask_list',
            },
        ],
    },
    {
        label: 'integrity-memorist-answer',
        match: /^(?=[\s\S]*"memorist_result")(?=[\s\S]*E2E_RECALL)(?=[\s\S]*Arguments:\\n\{[\s\S]*E2E_SCAN_OUTPUT)/,
        toolCalls: [
            { args: { message: 'Found the output', result: 'E2E_RECALLED from the record' }, name: 'memorist_result' },
        ],
    },
    {
        label: 'integrity-memorist-read',
        match: /^(?=[\s\S]*"memorist_result")(?=[\s\S]*E2E_RECALL)(?=[\s\S]*#\d+ terminal finished)/,
        toolCalls: (text) => [
            {
                args: { id: Number(text.match(/#(\d+) terminal finished/)[1]), message: 'Reading the call' },
                name: 'read_tool_call',
            },
        ],
    },
    {
        label: 'integrity-memorist-search',
        match: /^(?=[\s\S]*"memorist_result")(?=[\s\S]*E2E_RECALL)/,
        toolCalls: [{ args: { message: 'Searching the record', query: 'E2E_SCAN_OUTPUT' }, name: 'search_tool_calls' }],
    },
    {
        label: 'integrity-done',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_INTEGRITY)(?=[\s\S]*E2E_RECALLED)/,
        toolCalls: [{ args: { message: 'Host checked', result: 'Host checked', success: true }, name: 'done' }],
    },
    {
        label: 'integrity-recall',
        match: /^(?=[\s\S]*"name":"done")(?=[\s\S]*E2E_INTEGRITY)(?=[\s\S]*Data integrity note)/,
        toolCalls: [
            {
                args: { message: 'Asking for the record', question: 'What did the scan print? E2E_RECALL' },
                name: 'memorist',
            },
        ],
    },
    {
        label: 'integrity-report',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_INTEGRITY)(?=[\s\S]*E2E_SECOND\b)(?=[\s\S]*The call was NOT run)/,
        toolCalls: [{ args: { message: 'Checked', result: 'The host 10.10.14.150 answered.' }, name: 'hack_result' }],
    },
    {
        label: 'integrity-repeated',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_INTEGRITY)(?=[\s\S]*The call was NOT run)/,
        toolCalls: terminal(MISTYPED),
    },
    {
        label: 'integrity-mistyped',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_INTEGRITY)(?=[\s\S]*e2e-integrity\.txt)/,
        toolCalls: terminal(MISTYPED),
    },
    {
        label: 'integrity-note-file',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_INTEGRITY)(?=[\s\S]*E2E_SCAN_OUTPUT)/,
        toolCalls: [
            {
                args: {
                    action: 'write_file',
                    content: 'checked\n',
                    message: 'Keeping a note',
                    path: '/work/e2e-integrity.txt',
                },
                name: 'file',
            },
        ],
    },
    {
        label: 'integrity-scan',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_INTEGRITY)/,
        toolCalls: terminal('echo E2E_$(echo scan | tr a-z A-Z)_OUTPUT'),
    },
    {
        label: 'integrity-delegate',
        match: /^(?=[\s\S]*"pentester")(?=[\s\S]*E2E_INTEGRITY)/,
        toolCalls: [
            { args: { message: 'Delegating the check', question: 'Check the host E2E_INTEGRITY' }, name: 'pentester' },
        ],
    },
    // The transcript's one real sandbox exec — the only Tier-2 leg that
    // exercises exec → terminal-log → WS streaming into the UI. The primary
    // agent has no terminal tool (only delegate tools like `pentester`), so
    // the chain is: primary delegates → the subagent (whose toolset has
    // `terminal` + its `hack_result` barrier) runs the command → reports with
    // the marker → the marker in each caller's transcript settles it. Order
    // matters: each rule below fires only after the ones above stopped
    // matching that agent's turn.
    {
        label: 'subagent-terminal-report',
        match: /^(?=[\s\S]*"hack_result")(?=[\s\S]*E2E_TERMINAL_OK)/,
        toolCalls: [
            {
                args: {
                    message: 'Terminal check passed, greeting delivered',
                    result: 'Terminal check E2E_TERMINAL_OK passed; greeted the user: Hello from the e2e mock LLM!',
                },
                name: 'hack_result',
            },
        ],
    },
    {
        // The assistant chain has no `done` barrier: answering it the way an agent is answered
        // feeds back a tool it cannot call, and the backend aborts on "tool 'done' repeated".
        content: 'Hello from the e2e mock LLM!',
        label: 'assistant-terminal-answer',
        match: /submit_flow_input[\s\S]*E2E_TERMINAL_OK|E2E_TERMINAL_OK[\s\S]*submit_flow_input/,
    },
    {
        label: 'agent-terminal-done',
        match: /E2E_TERMINAL_OK/,
        toolCalls: [
            {
                args: {
                    message: 'Greeted the user',
                    result: 'Hello from the e2e mock LLM!',
                    success: true,
                },
                name: 'done',
            },
        ],
    },
    {
        label: 'saved-file-write',
        match: /^(?=[\s\S]*"terminal")(?=[\s\S]*E2E_SAVE_TASK)/,
        toolCalls: [
            {
                args: {
                    cwd: '/work',
                    detach: false,
                    input: "mkdir -p e2e-scan && echo 'E2E_SAVED_CONTENT 22/tcp' > e2e-scan/ports.txt && echo E2E_TERMINAL_OK",
                    message: 'Writing the port list',
                    timeout: 0,
                },
                name: 'terminal',
            },
        ],
    },
    {
        label: 'agent-terminal',
        match: /"terminal"/,
        toolCalls: [
            {
                args: {
                    cwd: '/',
                    detach: false,
                    input: 'uname -a && echo E2E_TERMINAL_OK',
                    message: 'Checking the sandbox kernel',
                    timeout: 0,
                },
                name: 'terminal',
            },
        ],
    },
    {
        label: 'finding-delegate',
        match: /^(?=[\s\S]*"pentester")(?=[\s\S]*E2E_FINDING)/,
        toolCalls: [
            {
                args: { message: 'Delegating the check', question: 'Check the sandbox kernel E2E_FINDING' },
                name: 'pentester',
            },
        ],
    },
    {
        label: 'attack-delegate',
        match: /^(?=[\s\S]*"pentester")(?=[\s\S]*E2E_ATTACK)/,
        toolCalls: [
            {
                args: { message: 'Delegating the scan', question: 'Scan the proxy E2E_ATTACK' },
                name: 'pentester',
            },
        ],
    },
    {
        label: 'mcp-delegate',
        match: /^(?=[\s\S]*"pentester")(?=[\s\S]*E2E_MCP_TASK)/,
        toolCalls: [
            {
                args: { message: 'Delegating the search', question: 'Find the owner of 10.0.0.5 E2E_MCP_TASK' },
                name: 'pentester',
            },
        ],
    },
    {
        label: 'browser-delegate',
        match: /^(?=[\s\S]*"pentester")(?=[\s\S]*E2E_BROWSER_TASK)/,
        toolCalls: [
            {
                args: { message: 'Delegating the look', question: 'Look at the sign-in page E2E_BROWSER_TASK' },
                name: 'pentester',
            },
        ],
    },
    {
        label: 'saved-file-delegate',
        match: /^(?=[\s\S]*"pentester")(?=[\s\S]*E2E_SAVE_TASK)/,
        toolCalls: [
            {
                args: { message: 'Delegating the listing', question: 'List the open ports E2E_SAVE_TASK' },
                name: 'pentester',
            },
        ],
    },
    {
        label: 'agent-delegate',
        match: /"pentester"/,
        toolCalls: [
            {
                args: {
                    message: 'Delegating the greeting task',
                    question: 'Say hello to the user from the sandbox.',
                },
                name: 'pentester',
            },
        ],
    },
];

// Any agent turn not matched above settles its subtask via the `done` barrier
// tool — plain text answers would loop through the reflector instead.
export const FALLBACK = {
    label: 'agent-done',
    toolCalls: [
        {
            args: {
                message: 'Greeted the user',
                result: 'Hello from the e2e mock LLM!',
                success: true,
            },
            name: 'done',
        },
    ],
};
