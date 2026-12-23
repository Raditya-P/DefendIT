import type { PropsWithChildren } from 'react';

import { ApolloClient, ApolloLink, Observable } from '@apollo/client';
import { ApolloProvider } from '@apollo/client/react';
import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { createCache } from '@/lib/apollo';
import { api } from '@/lib/axios';
import { plugin } from '@/test-utils/mcp';

import { usePlugins } from './use-plugins';

const setup = (answers: Array<Error | object[]>) => {
    const link = new ApolloLink(
        () =>
            new Observable((observer) => {
                const answer = answers.shift();

                if (answer instanceof Error) {
                    observer.error(answer);
                } else {
                    observer.next({ data: { plugins: answer } });
                    observer.complete();
                }
            }),
    );
    const client = new ApolloClient({ cache: createCache(), link });
    const wrapper = ({ children }: PropsWithChildren) => <ApolloProvider client={client}>{children}</ApolloProvider>;

    return renderHook(() => usePlugins(), { wrapper }).result;
};

const row = { __typename: 'Plugin', ...plugin() };
const imported = { id: 9, name: 'recon-kit', skills: ['scan'], version: '1.2.0', warnings: [] };

beforeEach(() => {
    vi.restoreAllMocks();
});

describe('usePlugins', () => {
    it('lists an imported plugin at once', async () => {
        const post = vi.spyOn(api, 'post').mockResolvedValue({ data: imported, status: 'success' });
        const hook = setup([[], [row]]);
        await waitFor(() => expect(hook.current.plugins).toEqual([]));

        await act(async () => expect(await hook.current.importPlugin(new File(['zip'], 'a.zip'))).toEqual(imported));

        expect(post.mock.calls[0]?.[0]).toBe('/plugins/');
        expect((post.mock.calls[0]?.[1] as FormData).get('file')).toBeInstanceOf(File);
        expect(post.mock.calls[0]?.[2]?.headers, 'the browser names the boundary of the form').toEqual({
            'Content-Type': undefined,
        });
        expect(hook.current.plugins).toHaveLength(1);
    });

    it('does not call an import failed because the list did not load', async () => {
        vi.spyOn(api, 'post').mockResolvedValue({ data: imported, status: 'success' });
        const hook = setup([[], new Error('no connection')]);
        await waitFor(() => expect(hook.current.plugins).toEqual([]));

        await act(async () => expect(await hook.current.importPlugin(new File(['zip'], 'a.zip'))).toEqual(imported));
    });
});
