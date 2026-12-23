import { expect, test } from '../../fixtures/test.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { flowsCassette } from '../../mocks/cassettes/flows.ts';
import { loginJourneyCassette } from '../../mocks/cassettes/smoke.ts';

test.describe('language', { tag: '@cross' }, () => {
    test.use({ cassette: flowsCassette(), storageState: { cookies: [], origins: [] } });

    test('is Indonesian for a first visitor, and an English pick outlives the page', async ({ page, pageErrorLog }) => {
        await page.goto('/flows');

        await expect(page.locator('html')).toHaveAttribute('lang', 'id');
        await expect(page).toHaveTitle(/Flow/);
        await expect(page.getByRole('link', { name: 'Pengaturan' })).toBeVisible();

        await page.getByRole('button', { name: /admin@defendit\.local/ }).click();
        await page.getByRole('radio', { name: 'EN, English' }).click();

        await expect(page.getByRole('link', { name: 'Settings' })).toBeVisible();
        await expect(page.locator('html')).toHaveAttribute('lang', 'en');

        await page.reload();
        await expect(page.getByRole('link', { name: 'Settings' })).toBeVisible();
        expectCleanPage(pageErrorLog);
    });

    test.describe('signed out', () => {
        test.use({ cassette: loginJourneyCassette, isAuthSeeded: false });

        test('is switched on the login page', async ({ page }) => {
            await page.goto('/login');

            await expect(page.getByRole('button', { name: 'Masuk' })).toBeVisible();
            await page.getByRole('radio', { name: 'EN, English' }).click();
            await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible();
        });
    });
});
