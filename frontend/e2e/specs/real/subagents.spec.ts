import { expect, test } from '@playwright/test';

import { readTerminalBuffer } from '../../helpers/terminal.ts';

test.describe('real backend sub-agents', { tag: '@real' }, () => {
    test('a subtask splits its work between sub-agents, as many at once as the flow allows', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/flows/new');
        await page.getByRole('button', { name: 'Run settings' }).click();
        await expect(page.getByRole('dialog').getByText('Default')).toHaveCount(5, { timeout: 30_000 });
        await page.getByRole('spinbutton', { name: 'Concurrent sub-agents' }).fill('2');
        await page.keyboard.press('Escape');

        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Take turns in the sandbox E2E_SUBAGENTS');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';

        await page.getByRole('tab', { name: 'Tasks' }).click();
        await expect(page.getByText('100% completed (1 of 1)')).toBeVisible({ timeout: 240_000 });

        await page.getByRole('tab', { name: 'Agents' }).click();

        const agents = page.getByRole('tabpanel', { name: 'Agents' });

        for (const name of ['alpha', 'broken', 'gamma']) {
            await expect(agents.getByText(`Take the turn of ${name}`)).toBeVisible();
        }

        await page.getByRole('tab', { name: 'Terminal' }).click();
        await expect(async () => {
            const terminal = await readTerminalBuffer(page);

            expect(terminal).toMatch(/E2E_END_gamma_\d/);
            expect(terminal).toContain('[alpha] /work $');
        }).toPass({ timeout: 30_000 });

        // When every command began and ended, by the clock of the sandbox.
        const terminal = (await readTerminalBuffer(page)).replaceAll('\n', ' ');
        const moment = (edge: string, name: string) =>
            Number(terminal.match(new RegExp(`E2E_${edge}_${name}_(\\d+)`))?.[1]);
        const turns = ['alpha', 'broken', 'gamma'].map((name) => ({
            end: moment('END', name),
            start: moment('BEGIN', name),
        }));
        const running = turns.map(
            ({ start }) => turns.filter((turn) => turn.start <= start && start < turn.end).length,
        );

        expect(running.every(Number.isFinite) && turns.every(({ end, start }) => start < end)).toBe(true);
        expect(Math.max(...running), 'two at once, never three').toBe(2);

        const record = await page.evaluate(async (id) => {
            const query = encodeURI(`filters[]={"field":"flow_id","value":${id}}&page=1&pageSize=-1&type=init`);
            const reply = await fetch(`/api/v1/flows/${id}/toolcalls/?${query}`, { credentials: 'include' });
            const { data } = (await reply.json()) as {
                data: { toolcalls: Array<{ name: string; result: string; status: string }> };
            };

            return data.toolcalls.find(({ name }) => name === 'run_subagents');
        }, flowId);

        expect(record?.status).toBe('finished');
        expect(record?.result).toContain('## alpha (pentester): succeeded');
        expect(record?.result).toContain('## broken (pentester): failed');
        expect(record?.result).toContain('## gamma (pentester): succeeded');
        expect(pageErrors, 'uncaught errors during the journey').toEqual([]);
    });
});
