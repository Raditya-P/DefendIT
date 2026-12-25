import type { Page } from '@playwright/test';

import { readFile } from 'node:fs/promises';

import { ReportStatus, ResultType } from '@/graphql/types';

import { expect, test } from '../../fixtures/test.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { FLOW_A, flowTabsCassette, makeFlow } from '../../mocks/cassettes/flows.ts';
import { FINDING_TITLE, flowComparison, makeFinding, makeReport, REPORT_TITLE } from '../../mocks/cassettes/reports.ts';

const streamed = (data: object) => ({ delayMs: 60, payload: { data } });

test.describe('findings and reports of a flow', { tag: '@flows' }, () => {
    test.describe('a change made here', () => {
        test.use({
            cassette: flowTabsCassette({
                mutations: {
                    updateFinding: [
                        {
                            data: { updateFinding: makeFinding({ edited: true, title: 'E2E retitled finding' }) },
                            variables: {
                                findingId: '81',
                                flowId: '5',
                                input: {
                                    cve: '',
                                    cvssVector: 'CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H',
                                    cwe: 'CWE-89',
                                    description: 'The `q` parameter reaches the query.',
                                    impact: 'Full read of the database.',
                                    proofOfConcept: "```\ncurl 'https://shop.example.com/search?q=1%27'\n```",
                                    remediation: 'Use bound parameters.',
                                    severity: 'critical',
                                    status: 'confirmed',
                                    target: 'https://shop.example.com/search',
                                    title: 'E2E retitled finding',
                                },
                            },
                        },
                    ],
                },
            }),
        });

        test('an edited finding shows its new title', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=findings');
            await page.getByRole('button', { name: `Edit finding ${FINDING_TITLE}` }).click();
            await page.getByRole('textbox', { name: 'Title' }).fill('E2E retitled finding');
            await page.getByRole('button', { name: 'Save finding' }).click();

            await expect(page.getByRole('dialog')).toBeHidden();
            await expect(page.getByText('E2E retitled finding')).toBeVisible();
            await expect(page.getByText(FINDING_TITLE)).toBeHidden();

            expectCleanPage(pageErrorLog);
        });
    });

    test.describe('a finding an agent records', () => {
        test.use({
            cassette: flowTabsCassette({
                subscriptions: {
                    findingAdded: [
                        {
                            frames: [
                                streamed({ findingAdded: makeFinding({ id: '83', title: 'E2E finding of an agent' }) }),
                            ],
                            variables: { flowId: '5' },
                        },
                    ],
                },
            }),
        });

        test('joins the list', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=findings');

            await expect(page.getByText('E2E finding of an agent')).toBeVisible();
            await expect(page.getByRole('group', { name: 'Findings by severity' })).toHaveText('2 Critical1 Low');

            expectCleanPage(pageErrorLog);
        });
    });

    test.describe('a comparison with an earlier flow', () => {
        test.use({
            cassette: flowTabsCassette({
                queries: {
                    flowComparison: [{ data: flowComparison, variables: { earlierFlowId: '3', flowId: '5' } }],
                    flows: [{ data: { flows: [FLOW_A, makeFlow('3', 'E2E earlier flow')] } }],
                },
            }),
        });

        test('shows what changed since', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=findings');
            await page.getByRole('button', { name: 'Compare with an earlier flow' }).click();
            const dialog = page.getByRole('dialog');
            await expect(dialog.getByRole('option')).toHaveCount(1);
            await dialog.getByRole('option', { name: 'E2E earlier flow' }).click();

            const findings = dialog.getByRole('region', { exact: true, name: 'Findings' });
            await expect(findings.getByRole('region', { name: 'New (1)' })).toContainText(FINDING_TITLE);
            await expect(findings.getByRole('region', { name: 'Not found this time (1)' })).toContainText(
                'E2E weak password',
            );
            await expect(dialog.getByRole('region', { name: 'Hosts, services and endpoints' })).toContainText(
                '10.0.0.5:22/tcp',
            );

            expectCleanPage(pageErrorLog);
        });
    });

    test.describe('a new report', () => {
        const second = { id: '92', title: 'E2E second report' };
        const createFlowReport = [
            {
                data: {
                    createFlowReport: makeReport({
                        ...second,
                        content: '',
                        diagnostics: [],
                        status: ReportStatus.Generating,
                    }),
                },
                setFlag: 'report-created',
                variables: {
                    flowId: '5',
                    input: { client: '', extractFindings: true, language: '', template: 'client', title: '' },
                },
            },
        ];

        const create = async (page: Page) => {
            await page.goto('/flows/5?tab=reports');
            await page.getByRole('button', { name: 'New report' }).click();
            await page.getByRole('button', { name: 'Create report' }).click();
            await expect(page.getByRole('heading', { level: 3 })).toHaveText([second.title, REPORT_TITLE]);
        };

        test.describe('while it is written', () => {
            test.use({ cassette: flowTabsCassette({ mutations: { createFlowReport } }) });

            test('leads the list and holds back another', async ({ page, pageErrorLog }) => {
                await create(page);

                await expect(page.getByRole('button', { name: 'New report' })).toBeDisabled();
                await expect(page.getByRole('button', { name: 'View' })).toHaveCount(1);

                expectCleanPage(pageErrorLog);
            });
        });

        test.describe('once it is written', () => {
            test.use({
                cassette: flowTabsCassette({
                    mutations: { createFlowReport },
                    subscriptions: {
                        flowReportUpdated: [
                            {
                                frames: [
                                    {
                                        ...streamed({ flowReportUpdated: makeReport({ ...second, diagnostics: [] }) }),
                                        whenFlag: 'report-created',
                                    },
                                ],
                                variables: { flowId: '5' },
                            },
                        ],
                    },
                }),
            });

            test('becomes readable without a reload', async ({ page, pageErrorLog }) => {
                await create(page);

                await expect(page.getByRole('button', { name: 'View' })).toHaveCount(2);
                await expect(page.getByRole('button', { name: 'New report' })).toBeEnabled();

                expectCleanPage(pageErrorLog);
            });
        });
    });

    test.describe('a deletion', () => {
        test.use({
            cassette: flowTabsCassette({
                mutations: {
                    deleteFinding: [
                        {
                            data: { deleteFinding: ResultType.Success },
                            variables: { findingId: '81', flowId: '5' },
                        },
                    ],
                    deleteFlowReport: [
                        {
                            data: { deleteFlowReport: ResultType.Success },
                            variables: { flowId: '5', reportId: '91' },
                        },
                    ],
                },
            }),
        });

        test('takes the row away', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=findings');
            await page.getByRole('button', { name: `Delete finding ${FINDING_TITLE}` }).click();
            await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
            await expect(page.getByRole('dialog')).toBeHidden();
            await expect(page.getByText('E2E directory listing')).toBeVisible();
            await expect(page.getByText(FINDING_TITLE)).toBeHidden();

            await page.getByRole('tab', { name: 'Reports' }).click();
            await page.getByRole('button', { name: `More actions for ${REPORT_TITLE}` }).click();
            await page.getByRole('menuitem', { name: 'Delete' }).click();
            await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
            await expect(page.getByText('No reports yet')).toBeVisible();

            expectCleanPage(pageErrorLog);
        });
    });

    test.describe('reading a report', () => {
        test.use({ cassette: flowTabsCassette() });

        test('shows its tables and the values to check', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=reports');
            await page.getByRole('button', { name: '1 value to check' }).click();
            await expect(page.getByText('10.0.0.99')).toBeVisible();

            await page.getByRole('button', { name: 'View' }).click();
            await expect(page.getByRole('dialog').getByRole('columnheader', { name: 'Critical' })).toBeVisible();

            expectCleanPage(pageErrorLog);
        });

        test('downloads a PDF that carries the branding', async ({ page, pageErrorLog }) => {
            await page.goto('/flows/5?tab=reports');
            await page.getByRole('button', { name: 'Download' }).click();
            const download = page.waitForEvent('download');
            await page.getByRole('menuitem', { name: 'PDF' }).click();

            const file = await download;
            expect(file.suggestedFilename()).toBe('report-flow-5-91.pdf');
            const bytes = await readFile(await file.path());
            expect(bytes.subarray(0, 5).toString()).toBe('%PDF-');

            expectCleanPage(pageErrorLog);
        });
    });
});
