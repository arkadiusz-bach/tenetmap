// Formatting for the assistant usage view (GET /api/assistant/history), in the language of the interface.
import { language, t } from './i18n.mjs';

export function formatTokens(n, lang = language) {
  const value = Number(n) || 0;
  if (value < 1000) return String(value);
  const digits = value < 10_000 || value >= 1_000_000 ? 1 : 0;
  return new Intl.NumberFormat(lang, { notation: 'compact', maximumFractionDigits: digits }).format(value);
}

export function formatDuration(seconds) {
  const s = Math.max(0, Math.round(Number(seconds) || 0));
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ${String(s % 60).padStart(2, '0')} s`;
  return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, '0')} min`;
}

export function formatCost(usd, lang = language) {
  if (usd === null || usd === undefined) return '';
  const amount = new Intl.NumberFormat(lang, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  return `${usd < 0.01 && usd > 0 ? '<' + amount.format(0.01) : amount.format(usd)} USD`;
}

export function whenText(seconds, now = Date.now(), lang = language) {
  const date = new Date(seconds * 1000);
  const today = new Date(now);
  const clock = `${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`;
  const startOfToday = new Date(today.getFullYear(), today.getMonth(), today.getDate()).getTime();
  if (date.getTime() >= startOfToday) return t('today {time}', { time: clock });
  if (date.getTime() >= startOfToday - 86_400_000) return t('yesterday {time}', { time: clock });
  return `${new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'short' }).format(date)} ${clock}`;
}

export const RUN_STATE = {
  running: { tone: 'warn', label: t('In progress') },
  done: { tone: 'ok', label: t('Finished') },
  failed: { tone: 'bad', label: t('Error') },
  cancelled: { tone: 'off', label: t('Stopped') },
};

export function runState(state) {
  return RUN_STATE[state] || { tone: 'off', label: state || '?' };
}
