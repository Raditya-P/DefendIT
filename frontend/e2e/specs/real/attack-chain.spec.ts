import { expect, test } from '@playwright/test';

const SECRET = 'e2e-never-stored-7731';

test.describe('real backend attack chain', { tag: '@real' }, () => {
    test('a flow fills the chain while it works and the panel follows it', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];
        const replies: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));
        page.on('response', async (response) => {
            if (response.url().endsWith('/graphql')) {
                replies.push(await response.text().catch(() => ''));
            }
        });

        await page.goto('/flows/new');
        await page.getByPlaceholder(/Describe what you would like DefendIT to test/).fill('Scan the proxy E2E_ATTACK');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';

        // Opened before the agent gets there, so only the subscription can bring the rows.
        await page.getByRole('tab', { name: 'Attack chain' }).click();

        const ports = page.getByRole('table', { name: 'Open ports' });
        const weaknesses = page.getByRole('table', { name: 'Vulnerabilities' });
        const credentials = page.getByRole('table', { name: 'Credentials' });

        // The scan is read off the terminal, the finding and the facts come from their tools.
        await expect(ports).toContainText('22/tcp', { timeout: 120_000 });
        await expect(ports).toContainText('OpenSSH 9.6');
        await expect(ports).toContainText('8080/tcp');
        await expect(weaknesses).toContainText('Proxy open to anyone', { timeout: 60_000 });
        await expect(weaknesses).toContainText('Default proxy password');
        await expect(credentials).toContainText('proxyadmin');
        await expect(credentials).toContainText('vendor default');
        await expect(credentials).toContainText('proxyadmin on 10.0.0.9');

        const status = async () =>
            page.evaluate(
                async (url) => (await (await fetch(url, { credentials: 'include' })).json()).data.status as string,
                `/api/v1/flows/${flowId}`,
            );

        await expect.poll(status, { timeout: 90_000 }).toBe('waiting');

        const graph = page.getByRole('group', { name: /^Attack chain graph/ });

        await expect(graph).toContainText('Default proxy password');
        await expect(graph).not.toContainText('22/tcp');

        // A user's verdict on the finding reaches the chain.
        await page.getByRole('tab', { name: 'Findings' }).click();
        await page.getByRole('button', { name: 'Edit finding Proxy open to anyone' }).click();
        await page.getByRole('combobox', { name: 'Status' }).click();
        await page.getByRole('option', { name: 'False positive' }).click();
        await page.getByRole('button', { name: 'Save finding' }).click();
        await expect(page.getByRole('dialog')).toBeHidden();

        await page.getByRole('tab', { name: 'Attack chain' }).click();
        await expect(weaknesses).toContainText('Default proxy password');
        await expect(weaknesses).not.toContainText('Proxy open to anyone');

        await page.getByRole('button', { name: 'Read the results so far' }).click();
        await expect(page.getByRole('button', { name: 'Read the results so far' })).toBeEnabled({ timeout: 90_000 });
        await page.getByRole('searchbox', { name: 'Search the graph' }).fill('e2e-proxy.conf');
        await page.getByRole('combobox', { name: 'View' }).click();
        await page.getByRole('option', { name: 'All actions' }).click();
        await expect(graph).toContainText('/etc/e2e-proxy.conf', { timeout: 30_000 });

        await page.reload();
        await expect(credentials).toContainText('proxyadmin', { timeout: 30_000 });

        expect(replies.join('\n'), 'a secret reached the browser through the API').not.toContain(SECRET);
        expect(pageErrors, 'uncaught errors during the run').toEqual([]);
    });
});
