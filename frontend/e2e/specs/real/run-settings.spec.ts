import { expect, type Page, test } from '@playwright/test';

const subtasksPerTask = (page: Page) => page.getByRole('spinbutton', { name: 'Subtasks per task' });

const statusesByTask = (page: Page, flowId: string) =>
    page.evaluate(async (id) => {
        const reply = await fetch(`/api/v1/flows/${id}/subtasks/?page=1&pageSize=-1&type=init`, {
            credentials: 'include',
        });
        const { data } = (await reply.json()) as {
            data: { subtasks: Array<{ status: string; task_id: number }> };
        };
        const tasks = new Map<number, string[]>();

        for (const { status, task_id: taskId } of data.subtasks) {
            tasks.set(taskId, [...(tasks.get(taskId) ?? []), status]);
        }

        return [...tasks.entries()].sort(([left], [right]) => left - right).map(([, statuses]) => statuses);
    }, flowId);

const flowStatus = (page: Page, flowId: string) =>
    page.evaluate(async (id) => {
        const reply = await fetch(`/api/v1/flows/${id}`, { credentials: 'include' });
        const { data } = (await reply.json()) as { data: { status: string } };

        return data.status;
    }, flowId);

test.describe('real backend run settings', { tag: '@real' }, () => {
    test('a flow runs as many subtasks as its owner allows, also after a change', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(500_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/flows/new');
        await page.getByRole('button', { name: 'Run settings' }).click();
        await expect(page.getByRole('dialog').getByText('Default')).toHaveCount(5, { timeout: 30_000 });
        await subtasksPerTask(page).fill('1');
        await page.keyboard.press('Escape');

        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Look at the sandbox E2E_RUN_SETTINGS');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';

        // The plan has two subtasks: the tail past the limit is cut before it is stored.
        await expect.poll(() => flowStatus(page, flowId), { timeout: 180_000 }).toBe('waiting');
        expect(await statusesByTask(page, flowId)).toEqual([['finished']]);

        await page.getByRole('button', { name: 'Run settings' }).click();
        await expect(subtasksPerTask(page)).toHaveValue('1');
        await expect(page.getByRole('button', { name: 'Reset Subtasks per task to default' })).toBeVisible();
        await subtasksPerTask(page).fill('2');
        await page.keyboard.press('Escape');

        await page.getByRole('button', { name: 'Run settings' }).click();
        await expect(subtasksPerTask(page)).toHaveValue('2');
        await page.keyboard.press('Escape');

        const composer = page.getByPlaceholder(/Provide additional context or instructions/);

        await expect(composer).toBeEnabled({ timeout: 60_000 });

        await composer.fill('Look again E2E_RUN_SETTINGS');
        await composer.press('Enter');

        await expect
            .poll(() => statusesByTask(page, flowId), { timeout: 180_000 })
            .toEqual([['finished'], ['finished', 'finished']]);

        const reads = await page.evaluate(async (id) => {
            const query = encodeURI(`filters[]={"field":"flow_id","value":${id}}&page=1&pageSize=-1&type=init`);
            const reply = await fetch(`/api/v1/flows/${id}/toolcalls/?${query}`, { credentials: 'include' });
            const { data } = (await reply.json()) as { data: { toolcalls: Array<{ name: string; status: string }> } };

            return data.toolcalls.filter(({ name }) => name === 'file').map(({ status }) => status);
        }, flowId);

        expect(reads).toEqual(Array(6).fill('finished'));
        expect(pageErrors, 'uncaught errors during the journey').toEqual([]);
    });
});
