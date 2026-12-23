import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { describe, expect, it } from 'vitest';

import { serverTexts } from '../src/lib/i18n/id-server.ts';
import { id } from '../src/lib/i18n/id.ts';

const filesUnder = (directory: string): string[] =>
    readdirSync(directory, { recursive: true, withFileTypes: true })
        .filter((entry) => entry.isFile())
        .map((entry) => path.join(entry.parentPath, entry.name));

describe('the Indonesian translations', () => {
    it('cover every error of the REST API, built-in agent profile and bundled MCP server', () => {
        const backend = path.resolve(import.meta.dirname, '../../backend/pkg');
        const errors = readFileSync(path.join(backend, 'server/response/errors.go'), 'utf8');
        const texts = [...errors.matchAll(/NewHttpError\(\d+, "[^"]+", "([^"]+)"/g)].map(([, text]) => text!);
        const profiles = filesUnder(path.join(backend, 'profiles/builtin')).map((file) => readFileSync(file, 'utf8'));

        for (const profile of profiles) {
            texts.push(
                ...[...profile.matchAll(/^(?:title|description): "?(.+?)"?$/gm)].slice(0, 2).map(([, text]) => text!),
            );
        }

        const gateway = readFileSync(path.join(backend, 'mcp/gateway.go'), 'utf8');
        const bundled = [...gateway.matchAll(/Description: "(.+?)",$/gm)].map(([, text]) => text!);

        texts.push(...bundled);

        expect(bundled).toHaveLength(4);
        expect(profiles.length).toBeGreaterThan(20);
        expect(texts.length).toBeGreaterThan(150);
        expect(texts.filter((text) => !(text in serverTexts))).toEqual([]);
    });

    it('have no message that the interface does not use', () => {
        const source = filesUnder(path.resolve(import.meta.dirname, '../src'))
            .filter((file) => /\.tsx?$/.test(file) && !file.includes('i18n') && !file.includes('.test.'))
            .map((file) => readFileSync(file, 'utf8'))
            .join('\n');
        const unused = Object.keys(id).filter((message) => {
            const escaped = message.replaceAll('\\', '\\\\').replaceAll('\n', '\\n');

            return !source.includes(`'${escaped.replaceAll("'", "\\'")}'`) && !source.includes(`"${escaped}"`);
        });

        expect(unused).toEqual([]);
    });
});
