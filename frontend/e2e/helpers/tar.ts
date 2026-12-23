import { gzipSync } from 'node:zlib';

const BLOCK = 512;

const header = (name: string, size: number): Buffer => {
    const block = Buffer.alloc(BLOCK);

    block.write(name, 0, 100);
    block.write('0000644\0', 100);
    block.write('0000000\0', 108);
    block.write('0000000\0', 116);
    block.write(`${size.toString(8).padStart(11, '0')}\0`, 124);
    block.write('00000000000\0', 136);
    // The checksum counts its own field as spaces.
    block.write('        ', 148);
    block.write('0', 156);
    block.write('ustar\x0000', 257);

    const sum = block.reduce((total, byte) => total + byte, 0);

    block.write(`${sum.toString(8).padStart(6, '0')}\0 `, 148);

    return block;
};

/** A .tar.gz archive of the given text files. */
export const tarGz = (files: Record<string, string>): Buffer =>
    gzipSync(
        Buffer.concat([
            ...Object.entries(files).flatMap(([name, content]) => {
                const body = Buffer.from(content);

                return [header(name, body.length), body, Buffer.alloc((BLOCK - (body.length % BLOCK)) % BLOCK)];
            }),
            Buffer.alloc(2 * BLOCK),
        ]),
    );
