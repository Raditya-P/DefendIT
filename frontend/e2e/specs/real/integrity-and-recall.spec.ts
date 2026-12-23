import { expect, test } from '@playwright/test';

test.describe('real backend exact values and recall', { tag: '@real' }, () => {
    test('a mistyped address is held once, the record is read back and the next task builds on it', async ({
        page,
    }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/flows/new');
        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Check the host 10.10.14.105 E2E_INTEGRITY');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });
        // The message is markdown, so the address sits in an element of its own.
        await expect(page.getByText(/Not run: .*looks wrong/).first()).toBeVisible({ timeout: 180_000 });

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';
        const toolcalls = () =>
            page.evaluate(async (id) => {
                const query = encodeURI(`filters[]={"field":"flow_id","value":${id}}&page=1&pageSize=-1&type=init`);
                const reply = await fetch(`/api/v1/flows/${id}/toolcalls/?${query}`, { credentials: 'include' });
                const { data } = (await reply.json()) as {
                    data: { toolcalls: Array<{ name: string; result: string; status: string }> };
                };

                return data.toolcalls;
            }, flowId);
        const composer = page.getByPlaceholder(/Provide additional context or instructions/);

        await expect(composer).toBeEnabled({ timeout: 180_000 });

        const first = await toolcalls();
        const checks = first.filter(({ name, result }) => name === 'terminal' && result.includes('10.10.14.15'));

        expect(checks.map(({ status }) => status).sort()).toEqual(['failed', 'finished']);
        expect(checks.find(({ status }) => status === 'failed')?.result).toContain('`10.10.14.105`');
        expect(first.find(({ name }) => name === 'pentester')?.result).toContain('[Data integrity note');
        expect(first.find(({ name }) => name === 'search_tool_calls')?.result).toContain('E2E_SCAN_OUTPUT');
        expect(first.find(({ name }) => name === 'read_tool_call')?.result).toContain('E2E_SCAN_OUTPUT');

        await composer.fill('Now sum it up E2E_FOLLOW_UP');
        await composer.press('Enter');

        await expect(page.getByText('Sum up the earlier notes E2E_FOLLOW_UP').first()).toBeVisible({
            timeout: 90_000,
        });

        expect(pageErrors, 'uncaught errors during the journey').toEqual([]);
    });
});
