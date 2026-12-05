// Translations of the interface. The code holds English text, locales/pl.json holds its Polish translation,
// and the server translates its messages with the same catalog (internal/i18n):
//
//   t('Delete {name}?', { name })
//   tn('{count} draft waits for review.', '{count} drafts wait for review.', count)
//
// The language comes from the cookie of the language switch, then from the browser's languages, and it holds
// until the page reloads. internal/i18n/catalog_test.go checks that pl.json translates every literal passed to t() and tn().
import pl from '../locales/pl.json' with { type: 'json' };

export const LANGUAGES = ['en', 'pl'];
// Each language under its own name, for the language switch.
export const LANGUAGE_NAMES = { en: 'English', pl: 'Polski' };
export const COOKIE = 'tenetmap_lang';
const CATALOGS = { pl };
const PLACEHOLDER = /\{(\w+)\}/g;

// The language a cookie string chose, or else the first supported language of the browser, or else English.
export function pickLanguage(cookie = '', preferred = []) {
  for (const part of cookie.split(';')) {
    const [name, value] = part.trim().split('=');
    if (name === COOKIE && LANGUAGES.includes(value)) return value;
  }
  for (const tag of preferred) {
    const language = String(tag).toLowerCase().split('-')[0];
    if (LANGUAGES.includes(language)) return language;
  }
  return 'en';
}

// The CLDR plural category of a whole number: one or other in English, one, few or many in Polish.
export function pluralForm(language, count) {
  if (language === 'pl') {
    if (count === 1) return 'one';
    return [2, 3, 4].includes(count % 10) && ![12, 13, 14].includes(count % 100) ? 'few' : 'many';
  }
  return count === 1 ? 'one' : 'other';
}

function fill(text, params = {}) {
  return text.replace(PLACEHOLDER, (whole, name) => (name in params ? String(params[name]) : whole));
}

export function translator(language) {
  const catalog = CATALOGS[language] ?? {};
  return {
    t(text, params) {
      const translated = catalog[text];
      return fill(typeof translated === 'string' ? translated : text, params);
    },
    tn(one, other, count, params = {}) {
      const forms = catalog[one];
      const text = forms && typeof forms === 'object' ? forms[pluralForm(language, count)] : count === 1 ? one : other;
      return fill(text, { count, ...params });
    },
  };
}

const browser = typeof document !== 'undefined';
export const language = browser ? pickLanguage(document.cookie, navigator.languages ?? [navigator.language]) : 'en';
export const { t, tn } = translator(language);

// Remembers the choice of the language switch for a year; the caller reloads the page.
export function chooseLanguage(choice) {
  document.cookie = `${COOKIE}=${choice}; Path=/; Max-Age=31536000; SameSite=Strict`;
}

// Without a saved choice the browser's languages decide. A cookie for this browser session tells the server the
// same language, because Accept-Language can differ from navigator.languages.
if (browser && !document.cookie.split(';').some((part) => part.trim().startsWith(`${COOKIE}=`))) {
  document.cookie = `${COOKIE}=${language}; Path=/; SameSite=Strict`;
}
