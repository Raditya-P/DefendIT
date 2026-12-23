import { expect, type Page, test } from '@playwright/test';

const toolResults = (page: Page, flowId: string) =>
    page.evaluate(async (id) => {
        const query = encodeURI(`filters[]={"field":"flow_id","value":${id}}&page=1&pageSize=-1&type=init`);
        const reply = await fetch(`/api/v1/flows/${id}/toolcalls/?${query}`, { credentials: 'include' });
        const { data } = (await reply.json()) as { data: { toolcalls: Array<{ name: string; result: string }> } };

        return data.toolcalls.filter(({ name }) => name.startsWith('browser_'));
    }, flowId);

test.describe('real backend live browser', { tag: '@real' }, () => {
    test('an agent reads a page and the user signs in to it in the same session', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/flows/new');
        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Look at the sign-in page E2E_BROWSER_TASK');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });
        await expect(page.getByText('Hello from the e2e mock LLM!').first()).toBeVisible({ timeout: 180_000 });

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';
        const results = await toolResults(page, flowId);

        const resultOf = (tool: string) => results.find(({ name }) => name === tool)?.result;

        expect(results.map(({ name }) => name).sort()).toEqual(['browser_file', 'browser_read']);
        expect(resultOf('browser_read')).toContain('<web_page_content');
        expect(resultOf('browser_read')).toContain('E2E_TARGET_PAGE');
        expect(resultOf('browser_file')).toContain('/work/browser/screenshots/');

        await page.goto(`/flows/${flowId}?tab=browser`);
        await expect(page.getByRole('button', { exact: true, name: 'E2E sign in' })).toBeVisible({ timeout: 30_000 });

        const picture = page.getByRole('img', { name: 'Page shown by the live browser' });

        await expect(picture).toBeVisible({ timeout: 30_000 });
        await picture.click();
        await page.keyboard.type('E2e-Secret-41!', { delay: 50 });
        await page.keyboard.press('Enter');
        await expect(page.getByRole('button', { exact: true, name: 'E2E signed in' })).toBeVisible({
            timeout: 30_000,
        });

        const address = page.getByRole('textbox', { name: 'Address' });

        await address.fill('http://localhost:8443/api/v1/info');
        await address.press('Enter');
        await expect(page.locator('[data-sonner-toast]')).toContainText('does not open this address');
        await expect(page.getByRole('button', { exact: true, name: 'E2E signed in' })).toBeVisible();

        await page.goto(`/flows/${flowId}?tab=files`);
        await expect(page.getByText('screenshots', { exact: true }).first()).toBeVisible();

        await page.goto(`/flows/${flowId}?tab=browser`);
        await page.getByRole('button', { name: 'Close session' }).click();
        await page.getByRole('dialog').getByRole('button', { name: 'Close session' }).click();
        await expect(page.getByRole('button', { name: /^Start/ })).toBeVisible({ timeout: 30_000 });

        expect(pageErrors, 'uncaught errors during the journey').toEqual([]);
    });
});
