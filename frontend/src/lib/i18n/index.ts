import type { ReactNode } from 'react';

import { enUS, id as idLocale } from 'date-fns/locale';
import { createElement, Fragment } from 'react';

import { id } from './id';
import { serverTexts } from './id-server';
import { language } from './language';

export { changeLanguage, language, type Language, LANGUAGE_NAMES, LANGUAGES } from './language';

/** An English text that has a translation. A part after `|` tells two meanings of one text apart and is not shown. */
export type Message = keyof typeof id;

type Placeholder<Text extends string> = Text extends `${string}{${infer Name}}${infer Rest}`
    ? Name | Placeholder<Rest>
    : never;

type Values<Text extends string, Value> = [Placeholder<Text>] extends [never]
    ? []
    : [values: Record<Placeholder<Text>, Value>];

const catalogue: Record<string, string> = language === 'id' ? id : {};

const PLACEHOLDER = /\{(\w+)\}/g;

const lookUp = (message: string) => catalogue[message] ?? message.split('|', 1)[0] ?? message;

export const t = <Text extends Message>(message: Text, ...[values]: Values<Text, number | string>): string => {
    const text = lookUp(message);

    return values
        ? text.replace(PLACEHOLDER, (match, name: string) => String((values as Record<string, unknown>)[name] ?? match))
        : text;
};

/** `t` for a sentence with elements in it, such as a path in a `<code>`. */
export const tNodes = <Text extends Message>(message: Text, ...[values]: Values<Text, ReactNode>): ReactNode =>
    lookUp(message)
        .split(PLACEHOLDER)
        .map((part, index) =>
            createElement(
                Fragment,
                { key: index },
                index % 2 ? (values as unknown as Record<string, ReactNode>)[part] : part,
            ),
        );

/** For a text the server sent: translated when it is known, unchanged otherwise. */
export const translateKnown = (text: string): string =>
    language === 'id' && Object.hasOwn(serverTexts, text) ? serverTexts[text]! : text;

export const numberLocale = language === 'id' ? 'id-ID' : 'en-US';

/** For the functions of date-fns. */
export const dateLocale = language === 'id' ? idLocale : enUS;
