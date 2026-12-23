import { describe, expect, it } from 'vitest';

import { readLogoFile } from './logo-file';

const file = (bytes: number, type: string) => new File([new Uint8Array(bytes)], 'logo', { type });

describe('readLogoFile', () => {
    it('reads an image as a data URL', async () => {
        await expect(readLogoFile(file(3, 'image/png'))).resolves.toBe('data:image/png;base64,AAAA');
    });

    it('takes a file of exactly the largest size', async () => {
        await expect(readLogoFile(file(524_288, 'image/jpeg'))).resolves.toMatch(/^data:image\/jpeg;base64,/);
    });

    it('refuses a larger file', async () => {
        await expect(readLogoFile(file(524_289, 'image/png'))).rejects.toThrow('The logo must not exceed 512 KB');
    });

    it('refuses a type the documents cannot hold', async () => {
        await expect(readLogoFile(file(3, 'image/svg+xml'))).rejects.toThrow('The logo must be a PNG or JPEG image');
    });
});
