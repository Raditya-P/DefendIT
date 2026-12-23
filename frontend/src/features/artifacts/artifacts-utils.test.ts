import { describe, expect, it } from 'vitest';

import { describeContent, imageType, producerNames } from './artifacts-utils';

describe('artifacts utils', () => {
    it('names a saved file after its subtask, else its task, else nothing', () => {
        const tasks = [{ id: '1', subtasks: [{ id: '5', title: 'Scan ports' }], title: 'Audit' }];
        const file = (path: string, task_id?: number, subtask_id?: number) => ({
            path,
            saved_at: '',
            subtask_id,
            task_id,
        });

        expect(
            Object.fromEntries(producerNames([file('a', 1, 5), file('b', 1, 99), file('c'), file('d', 9, 9)], tasks)),
        ).toEqual({ a: 'Scan ports', b: 'Audit' });
    });

    it('tells text from a binary file', () => {
        expect(describeContent(new TextEncoder().encode('открыт 22/tcp'), false)).toEqual({
            isTruncated: false,
            kind: 'text',
            text: 'открыт 22/tcp',
        });
        expect(describeContent(new Uint8Array([80, 75, 0, 1]), false)).toEqual({ kind: 'binary' });
    });

    it('drops a character cut in half at the limit', () => {
        const cut = new TextEncoder().encode('a€').subarray(0, 2);

        expect(describeContent(cut, true)).toEqual({ isTruncated: true, kind: 'text', text: 'a' });
    });

    it('treats only raster images as images', () => {
        expect(imageType('shot.PNG')).toBe('image/png');
        expect(imageType('page.svg')).toBeUndefined();
        expect(imageType('png')).toBeUndefined();
    });
});
