import type { ResultOf } from '@graphql-typed-document-node/core';

import { chainReply, engagement } from '@/test-utils/attack-chain';

import type { AttackChainDocument } from '../../../src/graphql/types.ts';
import type { Cassette } from '../cassette.ts';

const attackChain: ResultOf<typeof AttackChainDocument> = { attackChain: chainReply(engagement()) };

export const attackChainQueries = (): NonNullable<Cassette['queries']> => ({
    attackChain: [{ data: attackChain, variables: { flowId: '5' } }],
});
