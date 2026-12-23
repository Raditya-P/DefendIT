import { describe, expect, it } from 'vitest';

import { arrowSequence, reconnectDelay, terminalSocketUrl, withControl } from './shell-protocol';

describe('shell protocol', () => {
    it('opens a secure socket on a secure page', () => {
        expect(terminalSocketUrl({ host: 'x.test:8443', protocol: 'https:' }, '4', 'ab')).toBe(
            'wss://x.test:8443/api/v1/flows/4/terminals/ab/ws',
        );
        expect(terminalSocketUrl({ host: 'x.test', protocol: 'http:' }, '4', 'ab')).toBe(
            'ws://x.test/api/v1/flows/4/terminals/ab/ws',
        );
    });

    it.each([
        ['c', '\x03'],
        ['D', '\x04'],
        ['[', '\x1b'],
        [' ', '\x00'],
        ['1', '1'],
        ['paste', 'paste'],
    ])('turns %j after Ctrl into the control character', (typed, sent) => {
        expect(withControl(typed)).toBe(sent);
    });

    it('sends the arrows in the form the program asked for', () => {
        expect(arrowSequence('up', false)).toBe('\x1b[A');
        expect(arrowSequence('left', true)).toBe('\x1bOD');
    });

    it('waits longer after each failed connection, up to ten seconds', () => {
        expect([0, 1, 2, 10].map(reconnectDelay)).toEqual([500, 1000, 2000, 10_000]);
    });
});
