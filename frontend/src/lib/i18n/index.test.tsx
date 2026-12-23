import { render } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { id } from './id';

const load = async (stored?: string) => {
    vi.resetModules();

    if (stored) {
        localStorage.setItem('language', stored);
    }

    return import('.');
};

const placeholders = (text: string) => [...text.matchAll(/\{(\w+)\}/g)].map(([, name]) => name).sort();

beforeEach(() => {
    localStorage.clear();
});

afterEach(() => {
    vi.unstubAllEnvs();
});

describe('language', () => {
    it('is Indonesian when nothing was chosen', async () => {
        vi.stubEnv('VITE_DEFAULT_LANGUAGE', '');

        const { language, t } = await load();

        expect(language).toBe('id');
        expect(document.documentElement.lang).toBe('id');
        expect(t('Settings')).toBe('Pengaturan');
    });

    it('is the one the user chose, over the default of the build', async () => {
        vi.stubEnv('VITE_DEFAULT_LANGUAGE', 'id');

        const { t } = await load('en');

        expect(t('Settings')).toBe('Settings');
    });

    it('ignores a stored language that does not exist', async () => {
        vi.stubEnv('VITE_DEFAULT_LANGUAGE', 'en');

        const { language } = await load('xx');

        expect(language).toBe('en');
    });

    it('is stored and applied by a reload when it changes', async () => {
        const reload = vi.fn();

        vi.stubGlobal('location', { ...window.location, reload });

        const { changeLanguage } = await load('en');

        changeLanguage('en');
        expect(reload).not.toHaveBeenCalled();

        changeLanguage('id');
        expect(localStorage.getItem('language')).toBe('id');
        expect(reload).toHaveBeenCalledOnce();

        vi.unstubAllGlobals();
    });
});

describe('t', () => {
    it('puts the values into the sentence of either language', async () => {
        const english = await load('en');

        expect(english.t('Page {safePageIndex} of {pageCount}', { pageCount: 9, safePageIndex: 2 })).toBe(
            'Page 2 of 9',
        );

        const indonesian = await load('id');

        expect(indonesian.t('Page {safePageIndex} of {pageCount}', { pageCount: 9, safePageIndex: 2 })).toBe(
            'Halaman 2 dari 9',
        );
    });

    it('does not show the part that tells two meanings apart', async () => {
        const english = await load('en');

        expect(english.t('Open|finding status')).toBe('Open');

        const indonesian = await load('id');

        expect(indonesian.t('Open|finding status')).toBe('Terbuka');
        expect(indonesian.t('Open')).toBe('Buka');
    });

    it('leaves a value that looks like a placeholder alone', async () => {
        const { t } = await load('id');

        expect(t('Remove {name}', { name: '{count} $& items' })).toBe('Hapus {count} $& items');
    });
});

describe('tNodes', () => {
    it('keeps elements in the place the sentence has for them', async () => {
        const { tNodes } = await load('id');
        const { container } = render(
            <p>{tNodes('Are you sure you want to delete {name} {type}?', { name: <b>Alpha</b>, type: 'flow' })}</p>,
        );

        expect(container.innerHTML).toBe('<p>Yakin ingin menghapus flow <b>Alpha</b>?</p>');
    });
});

describe('translateKnown', () => {
    it('translates a text of the server and passes any other through', async () => {
        const indonesian = await load('id');

        expect(indonesian.translateKnown('flow not found')).toBe('flow tidak ditemukan');
        expect(indonesian.translateKnown('constructor')).toBe('constructor');

        const english = await load('en');

        expect(english.translateKnown('flow not found')).toBe('flow not found');
    });
});

describe('the Indonesian catalogue', () => {
    it('has the placeholders of every message', () => {
        const wrong = Object.entries(id).filter(
            ([message, text]) => placeholders(message).join() !== placeholders(text).join(),
        );

        expect(wrong).toEqual([]);
    });
});
