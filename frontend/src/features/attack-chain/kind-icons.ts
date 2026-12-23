import type { LucideIcon } from 'lucide-react';

import {
    ArrowUpFromLine,
    Bug,
    Cog,
    Crosshair,
    FileText,
    Globe,
    KeyRound,
    Link,
    LogIn,
    Plug,
    Server,
    User,
    Wrench,
} from 'lucide-react';

import { AttackNodeKind } from '@/graphql/types';

export const kindIcons: Record<AttackNodeKind, LucideIcon> = {
    [AttackNodeKind.Access]: LogIn,
    [AttackNodeKind.Account]: User,
    [AttackNodeKind.Artifact]: FileText,
    [AttackNodeKind.Attempt]: Crosshair,
    [AttackNodeKind.Credential]: KeyRound,
    [AttackNodeKind.Endpoint]: Link,
    [AttackNodeKind.Host]: Server,
    [AttackNodeKind.Misconfiguration]: Wrench,
    [AttackNodeKind.Port]: Plug,
    [AttackNodeKind.PrivilegeChange]: ArrowUpFromLine,
    [AttackNodeKind.Service]: Cog,
    [AttackNodeKind.Vulnerability]: Bug,
    [AttackNodeKind.WebApp]: Globe,
};
