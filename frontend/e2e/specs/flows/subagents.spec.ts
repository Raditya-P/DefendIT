import { expect, test } from '../../fixtures/test.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { subagentLogsCassette } from '../../mocks/cassettes/flows.ts';

test.describe('sub-agents of a flow', { tag: '@flows' }, () => {
    test.use({ cassette: subagentLogsCassette() });

    test('the Agents tab tells who worked on what and how it ended', async ({ page, pageErrorLog }) => {
        await page.goto('/flows/5');
        await page.getByRole('tab', { name: 'Agents' }).click();

        const panel = page.getByRole('tabpanel', { name: 'Agents' });

        await expect(panel.getByText('web-recon', { exact: true })).toBeVisible();
        await expect(panel.getByText('E2E assignment of mail-recon')).toBeVisible();

        await panel.getByText('Show details').last().click();
        await expect(panel.getByText('E2E the model refused')).toBeVisible();

        await panel.locator('svg.lucide-split').first().hover();
        await expect(page.getByRole('tooltip')).toHaveText('Sub-agent');

        expectCleanPage(pageErrorLog);
    });
});
