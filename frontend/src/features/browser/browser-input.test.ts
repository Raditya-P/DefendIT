import { describe, expect, it } from 'vitest';

import { keyEventOf, modifiersOf, pagePoint } from './browser-input';

const key = (overrides: Partial<Parameters<typeof keyEventOf>[0]> = {}) => ({
    altKey: false,
    code: 'KeyA',
    ctrlKey: false,
    isComposing: false,
    key: 'a',
    keyCode: 65,
    metaKey: false,
    shiftKey: false,
    ...overrides,
});

describe('browser input', () => {
    it('packs the modifiers into the bits of the DevTools protocol', () => {
        expect(modifiersOf({ altKey: true, ctrlKey: false, metaKey: false, shiftKey: false })).toBe(1);
        expect(modifiersOf({ altKey: false, ctrlKey: true, metaKey: false, shiftKey: true })).toBe(10);
        expect(modifiersOf({ altKey: false, ctrlKey: false, metaKey: true, shiftKey: false })).toBe(4);
    });

    it('passes a named key on', () => {
        expect(keyEventOf(key({ code: 'Enter', key: 'Enter', keyCode: 13 }))).toEqual({
            code: 'Enter',
            key: 'Enter',
            keyCode: 13,
            modifiers: 0,
            type: 'key',
        });
    });

    it.each([
        ['composed text', { isComposing: true }],
        ['a key a virtual keyboard does not name', { key: 'Unidentified' }],
        ['a lone modifier', { key: 'Shift' }],
        ['the paste shortcut', { ctrlKey: true, key: 'v' }],
        ['the paste shortcut of a Mac', { key: 'V', metaKey: true }],
    ])('leaves %s to the local field', (_, overrides) => {
        expect(keyEventOf(key(overrides))).toBeNull();
    });

    it('scales a point of the shown picture to the page and keeps it inside', () => {
        const box = { height: 200, left: 10, top: 20, width: 320 };
        const page = { height: 800, width: 1280 };

        expect(pagePoint({ clientX: 90, clientY: 70 }, box, page)).toEqual({ x: 320, y: 200 });
        expect(pagePoint({ clientX: 0, clientY: 900 }, box, page)).toEqual({ x: 0, y: 800 });
    });
});
