import { expect, test } from '@playwright/test';

test.describe('real backend result checks', { tag: '@real' }, () => {
    test('a result that the record does not show is sent back, repaired and accepted', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/flows/new');
        await page.getByRole('button', { name: 'Run settings' }).click();

        const check = page.getByRole('switch', { name: 'Check results' });

        await expect(check).not.toBeChecked({ timeout: 30_000 });
        await check.click();
        await expect(check).toBeChecked();
        await page.keyboard.press('Escape');

        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Prove the kernel disclosure E2E_VERIFY');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });

        await expect(page.getByText('Result check: sent back to the agent.')).toBeVisible({ timeout: 180_000 });
        await expect(page.getByText(/E2E_VERIFY_PROBLEM/).first()).toBeVisible();
        await expect(page.getByText('Result check: accepted.')).toBeVisible({ timeout: 180_000 });

        await page.getByRole('tab', { name: 'Findings' }).click();
        await expect(page.getByText('Kernel release disclosed')).toBeVisible({ timeout: 30_000 });
        await expect(page.getByText('Confirmed', { exact: true })).toBeVisible();

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';
        const stored = await page.evaluate(async (id) => {
            const reply = await fetch(`/api/v1/flows/${id}/subtasks/?page=1&pageSize=-1&type=init`, {
                credentials: 'include',
            });
            const { data } = (await reply.json()) as { data: { subtasks: Array<{ result: string; status: string }> } };

            return data.subtasks.map(({ result, status }) => ({ result, status }));
        }, flowId);

        expect(stored).toEqual([{ result: 'The kernel release is disclosed, see the finding.', status: 'finished' }]);
        expect(pageErrors).toEqual([]);
    });
});
