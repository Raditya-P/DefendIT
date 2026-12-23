import { expect, test } from '../../fixtures/test.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { makeBranding, settingsReportsCassette } from '../../mocks/cassettes/reports.ts';
import { settingsPromptsCassette } from '../../mocks/cassettes/settings-prompts.ts';

const PNG = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==';

const branding = {
    accent: '#0F766E',
    company: 'E2E Security',
    footer: 'E2E new footer',
    logo: `data:image/png;base64,${PNG}`,
};

test.describe('report branding', { tag: '@settings' }, () => {
    test.use({
        cassette: settingsReportsCassette({
            mutations: {
                updateReportBranding: [
                    { data: { updateReportBranding: makeBranding(branding) }, variables: { input: branding } },
                ],
            },
            queries: settingsPromptsCassette().queries,
        }),
    });

    test('is reached from the menu and saved with a logo', async ({ page, pageErrorLog }) => {
        await page.goto('/settings/prompts');
        await page.locator('[data-sidebar="menu-button"]', { hasText: 'Report branding' }).click();
        await expect(page.getByRole('textbox', { name: 'Company' })).toHaveValue('E2E Security');

        await page
            .getByLabel('Logo file')
            .setInputFiles({ buffer: Buffer.from(PNG, 'base64'), mimeType: 'image/png', name: 'logo.png' });
        await expect(page.getByRole('img', { name: 'Report logo' })).toBeVisible();
        await page.getByRole('textbox', { name: 'Footer' }).fill('E2E new footer');
        await page.getByRole('button', { name: 'Save branding' }).click();

        await expect(page.getByText('Branding saved')).toBeVisible();

        expectCleanPage(pageErrorLog);
    });
});
