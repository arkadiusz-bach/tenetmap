"""Translations. The code holds English text, locales/pl.json holds its Polish translation.

Mark text where the code writes it:

    _("Project {project} already exists.", project=key)
    _n("{count} draft waits for review.", "{count} drafts wait for review.", count)

_() and _n() return the text in the language of the current request with the {name} placeholders filled in.
English is the default. N_() only marks text that the code translates later, e.g. a module constant passed to
_() at the time of use. The server sets the language of each request with use() and language_of(); the
interface reads the same catalog through src/i18n.mjs, and scripts/tenetmap.py downloads it from the server.
tests/test_i18n.py checks that pl.json translates exactly the marked texts and keeps their placeholders.

The English text is the catalog key, so it has one translation everywhere. When a short text needs different
Polish words in different places, write a longer English text instead.
"""

from contextvars import ContextVar
import json
from pathlib import Path
import re

LANGUAGES = ("en", "pl")
DEFAULT = "en"
COOKIE = "tenetmap_lang"  # set by the interface's language switch
CATALOGS = {"pl": json.loads((Path(__file__).resolve().parent / "locales" / "pl.json").read_text(encoding="utf-8"))}
PLURAL_FORMS = {"en": ("one", "other"), "pl": ("one", "few", "many")}
PLACEHOLDER = re.compile(r"\{(\w+)\}")
_language = ContextVar("language", default=DEFAULT)


def use(language):
    """Make `language` the language of the rest of this request (a thread of the HTTP server)."""
    _language.set(language if language in LANGUAGES else DEFAULT)


def current():
    return _language.get()


def plural_form(language, count):
    """The CLDR plural category of a whole number: one or other in English, one, few or many in Polish."""
    if language == "pl":
        if count == 1:
            return "one"
        return "few" if count % 10 in (2, 3, 4) and count % 100 not in (12, 13, 14) else "many"
    return "one" if count == 1 else "other"


def fill(text, params):
    """Put the parameters into {name} placeholders. A placeholder without a parameter stays as it is."""
    return PLACEHOLDER.sub(lambda match: str(params[match[1]]) if match[1] in params else match[0], text)


def _(text, /, **params):
    """The text in the language of the request. Any placeholder name works, {text} too."""
    translated = CATALOGS.get(_language.get(), {}).get(text)
    return fill(translated if isinstance(translated, str) else text, params)


def _n(one, other, count, /, **params):
    """The form of the text for `count`; the catalog keeps every Polish form under the English `one`."""
    language = _language.get()
    forms = CATALOGS.get(language, {}).get(one)
    if isinstance(forms, dict):
        text = forms[plural_form(language, count)]
    else:
        text = one if count == 1 else other
    return fill(text, {"count": count, **params})


def N_(text):
    """Marks text for the catalog; the code passes it to _() later."""
    return text


def negotiate(header):
    """The supported language that an Accept-Language header prefers most, or None."""
    ranked = []
    for position, part in enumerate((header or "").split(",")):
        tag, *params = part.split(";")
        quality = 1.0
        for param in params:
            name, sep, value = param.strip().partition("=")
            if name == "q":
                try:
                    quality = float(value)
                except ValueError:
                    quality = 0.0
        language = tag.strip().lower().split("-")[0]
        if language in LANGUAGES and quality > 0:
            ranked.append((-quality, position, language))
    return min(ranked)[2] if ranked else None


def language_of(headers):
    """The language of a request: the interface's choice in the cookie, then Accept-Language, then English."""
    for part in (headers.get("Cookie") or "").split(";"):
        name, sep, value = part.strip().partition("=")
        if name == COOKIE and value in LANGUAGES:
            return value
    return negotiate(headers.get("Accept-Language")) or DEFAULT
