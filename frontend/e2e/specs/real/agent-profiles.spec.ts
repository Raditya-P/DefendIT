import { expect, test } from '@playwright/test';
import { readFile } from 'node:fs/promises';

import { readTerminalBuffer } from '../../helpers/terminal.ts';

test.describe('real backend agent profiles', { tag: '@real' }, () => {
    test('the planner gives a subtask to an own profile, whose agent runs with its role and tools', async ({
        page,
    }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/settings/agent-profiles');
        await expect(page.getByRole('switch', { name: 'Use Universal agent' })).toBeDisabled();

        await page.getByRole('button', { name: 'New profile' }).click();

        const dialog = page.getByRole('dialog');

        await dialog.getByLabel('Title').fill('E2E Kernel checker');
        await dialog.getByLabel('Key').fill('e2e-kernel');
        await dialog.getByLabel('Description').fill('Checks the kernel of the sandbox.');
        await dialog.getByLabel('Role').fill('E2E_PROFILE_ROLE: check the kernel and stay in scope.');
        await dialog.getByRole('checkbox', { exact: true, name: 'terminal' }).click();
        await dialog.getByRole('button', { name: 'Add profile' }).click();
        await expect(dialog).toBeHidden();
        await expect(page.getByRole('switch', { name: 'Use E2E Kernel checker' })).toBeChecked();

        await page.goto('/flows/new');
        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Check the kernel E2E_PROFILE_TASK');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });

        await expect(async () => {
            expect(await readTerminalBuffer(page)).toContain('E2E_PROFILE_RAN');
        }).toPass({ timeout: 120_000 });

        await page.getByRole('tab', { name: 'Tasks' }).click();
        await expect(page.getByTitle('Agent profile')).toHaveText('e2e-kernel');
        await expect(page.getByText('100% completed (1 of 1)')).toBeVisible({ timeout: 90_000 });

        await page.goto('/settings/agent-profiles');
        await page.getByRole('button', { name: /^E2E Kernel checker/ }).click();

        const download = page.waitForEvent('download');

        await page.getByRole('button', { name: 'Export' }).click();

        const exported = await (await download).path();

        await page.getByRole('button', { name: 'Delete' }).click();
        await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
        await expect(page.getByRole('switch', { name: 'Use E2E Kernel checker' })).toBeHidden();

        await page.getByLabel('Agent profile file').setInputFiles({
            buffer: await readFile(exported),
            mimeType: 'text/markdown',
            name: 'e2e-kernel.md',
        });
        await expect(page.getByText('Imported E2E Kernel checker')).toBeVisible();
        await page.getByRole('button', { name: /^E2E Kernel checker/ }).click();
        await expect(page.getByText('E2E_PROFILE_ROLE: check the kernel and stay in scope.')).toBeVisible();
        await page.getByRole('button', { name: 'Delete' }).click();
        await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
        await expect(page.getByRole('switch', { name: 'Use E2E Kernel checker' })).toBeHidden();

        expect(pageErrors, 'uncaught errors during the journey').toEqual([]);
    });
});
