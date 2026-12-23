import type { Page } from '@playwright/test';

import { expect, test } from '@playwright/test';

import { readTerminalBuffer } from '../../helpers/terminal.ts';

const expectInShell = (page: Page, text: string) =>
    expect(async () => {
        expect(await readTerminalBuffer(page)).toContain(text);
    }).toPass({ timeout: 30_000 });

const type = async (page: Page, line: string) => {
    await page.getByRole('group', { name: 'Shell terminal' }).click();
    // Random bytes can hold a query that the terminal answers, and the answer lands on the prompt.
    await page.keyboard.press('Control+u');
    await page.keyboard.type(line);
    await page.keyboard.press('Enter');
};

const openSavedFile = async (page: Page, folder: string, name: string) => {
    await page.getByRole('tab', { exact: true, name: 'Files' }).click();
    await expect(page.getByText('Saved from the sandbox', { exact: true })).toBeVisible();
    await page.getByText(folder, { exact: true }).dblclick({ timeout: 60_000 });
    await page.getByText(name, { exact: true }).hover();
    await page.getByRole('button', { name: 'Row actions' }).last().click();
    await page.getByRole('menuitem', { name: 'View' }).click();
};

test.describe('real backend shell and saved files', { tag: '@real' }, () => {
    test('a user works in the sandbox beside the agents and keeps what was made there', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/flows/new');
        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Write the port list E2E_SAVE_TASK');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });
        await expect(page.getByText('Hello from the e2e mock LLM!').first()).toBeVisible({ timeout: 120_000 });

        await openSavedFile(page, 'e2e-scan', 'ports.txt');
        await expect(page.getByRole('dialog').getByText('E2E_SAVED_CONTENT 22/tcp')).toBeVisible();
        await page.keyboard.press('Escape');

        await page.getByRole('tab', { exact: true, name: 'Shell' }).click();
        await page.getByRole('button', { name: 'New terminal' }).click();
        await expect(page.getByRole('status').filter({ hasText: 'Connected' })).toBeVisible();
        await type(page, 'pwd; cat e2e-scan/ports.txt; echo SHELL_$((40+2))');
        await expectInShell(page, 'SHELL_42');
        expect(await readTerminalBuffer(page)).toContain('E2E_SAVED_CONTENT');

        await page.reload();
        await expect(page.getByRole('status').filter({ hasText: 'Connected' })).toBeVisible({ timeout: 30_000 });
        await expectInShell(page, 'SHELL_42');

        await type(page, 'cat /dev/urandom');
        // The flood pushes what was there out of the scrollback.
        await expect(async () => {
            expect(await readTerminalBuffer(page)).not.toContain('SHELL_42');
        }).toPass({ timeout: 60_000 });
        await page.keyboard.press('Control+c');
        await type(page, 'reset; echo BACK_$((1+1))');
        await expectInShell(page, 'BACK_2');

        await type(page, 'mkdir -p notes && echo E2E_BY_HAND > notes/hand.txt && echo WRITTEN_$((2+1))');
        await expectInShell(page, 'WRITTEN_3');
        await page.getByRole('tab', { exact: true, name: 'Files' }).click();
        await page.getByRole('button', { name: 'Save files now' }).click();
        await expect(page.getByText('notes', { exact: true })).toBeVisible({ timeout: 60_000 });

        await page.getByRole('tab', { exact: true, name: 'Shell' }).click();
        await expectInShell(page, 'WRITTEN_3');
        await page.getByRole('button', { name: 'Close terminal' }).click();
        await page.getByRole('dialog').getByRole('button', { exact: true, name: 'Close' }).click();
        await expect(page.getByText('No open terminals')).toBeVisible();

        // Finishing the flow removes its sandbox; what was saved stays.
        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';

        await page.evaluate(async (id) => {
            await fetch('/api/v1/graphql', {
                body: JSON.stringify({
                    query: 'mutation ($flowId: ID!) { finishFlow(flowId: $flowId) }',
                    variables: { flowId: id },
                }),
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                method: 'POST',
            });
        }, flowId);
        await expect(page.getByText('The sandbox is not running')).toBeVisible({ timeout: 90_000 });
        await openSavedFile(page, 'notes', 'hand.txt');
        await expect(page.getByRole('dialog').getByText('E2E_BY_HAND')).toBeVisible();

        expect(pageErrors, 'uncaught errors during the journey').toEqual([]);
    });
});
