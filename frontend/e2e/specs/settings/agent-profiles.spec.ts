import { readFile } from 'node:fs/promises';

import { expect, test } from '../../fixtures/test.ts';
import { scanA11y } from '../../helpers/a11y.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { makeAgentProfile, settingsAgentProfilesCassette } from '../../mocks/cassettes/agent-profiles.ts';

test.describe('agent profiles', { tag: '@settings' }, () => {
    test.use({
        cassette: settingsAgentProfilesCassette({
            mutations: {
                createAgentProfile: [
                    {
                        data: { createAgentProfile: makeAgentProfile({ key: 'e2e-mainframe-copy' }) },
                        variables: {
                            input: {
                                description: 'E2E tests the mainframe.',
                                key: 'e2e-mainframe-copy',
                                maxToolCalls: 20,
                                model: 'pentester',
                                role: 'E2E **probe** the mainframe first.',
                                subagents: ['recon'],
                                title: 'E2E Mainframe tester (copy)',
                                tools: ['record_finding', 'terminal', 'file'],
                            },
                        },
                    },
                ],
            },
            queries: {
                agentProfileFile: [
                    {
                        data: { agentProfileFile: '---\nkey: e2e-mainframe\n---\n' },
                        variables: { key: 'e2e-mainframe', plugin: null },
                    },
                ],
            },
        }),
    });

    test('copies a profile with its tools reordered, and exports one as a file', async ({ page, pageErrorLog }) => {
        await page.goto('/settings/agent-profiles');
        await expect(page.getByRole('switch', { name: 'Use Universal agent' })).toBeDisabled();
        await page.getByRole('button', { name: /^E2E Mainframe tester/ }).click();
        await scanA11y(page, page.url());

        const download = page.waitForEvent('download');

        await page.getByRole('button', { name: 'Export' }).click();

        const file = await download;

        expect(file.suggestedFilename()).toBe('e2e-mainframe.md');
        expect(await readFile(await file.path(), 'utf8')).toBe('---\nkey: e2e-mainframe\n---\n');

        await page.getByRole('button', { name: 'Copy' }).click();

        const dialog = page.getByRole('dialog');

        await dialog.getByRole('checkbox', { exact: true, name: 'file' }).click();
        await dialog.getByText('Order of the 3 tools').click();
        await dialog.getByRole('button', { name: 'Move record_finding up' }).press('Enter');
        await dialog.getByLabel('Sub-agents').fill('recon');
        await scanA11y(page, page.url());
        await dialog.getByRole('button', { name: 'Add profile' }).click();

        await expect(dialog).toBeHidden();
        expectCleanPage(pageErrorLog);
    });

    test('keeps the form open and names what is missing', async ({ page }) => {
        await page.goto('/settings/agent-profiles');
        await page.getByRole('button', { name: 'New profile' }).click();

        const dialog = page.getByRole('dialog');

        await dialog.getByRole('button', { name: 'Add profile' }).click();

        await expect(dialog.getByText('Title is required')).toBeVisible();
        await expect(dialog.getByText('Choose at least one tool')).toBeVisible();
    });
});
