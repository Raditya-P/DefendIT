export const LANGUAGE_NAMES = { en: 'English', id: 'Bahasa Indonesia' } as const;

export type Language = keyof typeof LANGUAGE_NAMES;

export const LANGUAGES = Object.keys(LANGUAGE_NAMES) as Language[];

const STORAGE_KEY = 'language';

const isLanguage = (value: unknown): value is Language => LANGUAGES.includes(value as Language);

const readLanguage = (): Language => {
    const fallback = isLanguage(import.meta.env.VITE_DEFAULT_LANGUAGE) ? import.meta.env.VITE_DEFAULT_LANGUAGE : 'id';

    try {
        const stored = localStorage.getItem(STORAGE_KEY);

        return isLanguage(stored) ? stored : fallback;
    } catch {
        return fallback;
    }
};

/** Fixed for the life of the page, so labels and form rules built at module level can be translated too. */
export const language = readLanguage();

document.documentElement.lang = language;

export const changeLanguage = (next: Language) => {
    if (next === language) {
        return;
    }

    localStorage.setItem(STORAGE_KEY, next);
    window.location.reload();
};
