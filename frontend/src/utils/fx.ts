import { apiClient } from '../api/client';
import type { PriceHistory } from '../types/models';

/**
 * 여러 통화 → 원화. 달러는 앱 환율(GetUSDToKRW)을 그대로 쓰고, 엔화 등 그 밖의 통화는 {통화}KRW=X 시세로 바꾼다.
 * (예전에는 원화가 아니면 모두 달러로 봐서, 도쿄 상장 2621.T 같은 엔화 종목이 크게 틀렸다)
 */

/** 거래소 꼬리표로 짐작한 종목 통화 (.KS·.KQ 원화, .T 엔화 … 모르면 달러) — 서버 currencyFor 와 같은 규칙 */
const SUFFIX_CCY: [string, string][] = [
  ['.KS', 'KRW'],
  ['.KQ', 'KRW'],
  ['.T', 'JPY'],
  ['.HK', 'HKD'],
  ['.SS', 'CNY'],
  ['.SZ', 'CNY'],
  ['.TWO', 'TWD'],
  ['.TW', 'TWD'],
  ['.L', 'GBp'],
  ['.TO', 'CAD'],
  ['.AX', 'AUD'],
  ['.SI', 'SGD'],
  ['.DE', 'EUR'],
  ['.PA', 'EUR'],
];
export function ccyOfTicker(ticker?: string | null): string {
  const u = (ticker ?? '').trim().toUpperCase();
  if (u.startsWith('FUND:')) return 'KRW'; // 국내 펀드
  for (const [suf, ccy] of SUFFIX_CCY) if (u.endsWith(suf)) return ccy;
  return 'USD';
}

/** 배당 기록 통화: 달러 종목만 달러, 그 밖(원화·엔화 …)은 원화 — 엔화 배당은 원화로 바꿔 기록한다 */
export const dividendCcyOfTicker = (ticker?: string | null) => (ccyOfTicker(ticker) === 'USD' ? 'USD' : 'KRW');

/** 통화 이름 정리 — 원화·달러·엔화는 대문자로, 펜스(GBp) 같은 1/100 단위는 그대로 */
export function normCcy(ccy?: string | null): string {
  const c = (ccy ?? '').trim();
  if (!c) return '';
  if (c === 'GBp' || c === 'GBX' || c === 'ILA' || c === 'ZAc') return c;
  return c.toUpperCase();
}

/** 통화 1단위의 원화 값을 주는 시세 티커와 배수 */
function fxSymbol(ccy: string): [string, number] {
  switch (ccy) {
    case 'GBp':
    case 'GBX':
      return ['GBPKRW=X', 0.01];
    case 'ILA':
      return ['ILSKRW=X', 0.01];
    case 'ZAc':
      return ['ZARKRW=X', 0.01];
    default:
      return [`${ccy}KRW=X`, 1];
  }
}

export type FxRates = Record<string, number>;

// 이번 실행 동안 10분 기억
const cache = new Map<string, { v: number; at: number }>();
const TTL = 10 * 60 * 1000;

/** 통화별 원화 환율 (원화 1, 달러는 usdKrw). 못 구한 통화는 빠진다 → toKRW 가 0 으로 본다 */
export async function loadFxRates(currencies: (string | null | undefined)[], usdKrw: number): Promise<FxRates> {
  const out: FxRates = { KRW: 1 };
  if (usdKrw > 0) out.USD = usdKrw;
  const need: string[] = [];
  for (const raw of new Set(currencies.map(normCcy))) {
    if (!raw || raw === 'KRW' || raw === 'USD') continue;
    const hit = cache.get(raw);
    if (hit && Date.now() - hit.at < TTL) out[raw] = hit.v;
    else need.push(raw);
  }
  if (need.length > 0) {
    try {
      const syms = need.map((c) => fxSymbol(c)[0]);
      const prices = ((await apiClient.GetCurrentPrices(syms)) ?? {}) as Record<string, { price?: number } | undefined>;
      for (const c of need) {
        const [sym, mult] = fxSymbol(c);
        const p = Number(prices[sym]?.price ?? prices[sym.toUpperCase()]?.price ?? 0);
        if (p > 0) {
          out[c] = p * mult;
          cache.set(c, { v: p * mult, at: Date.now() });
        }
      }
    } catch (e) {
      console.warn('환율을 불러오지 못했습니다:', need, e);
    }
  }
  return out;
}

/** 원화로 — 환율을 모르는 통화는 0 (원화로 잘못 읽지 않게) */
export function toKRW(v: number, ccy: string | null | undefined, rates: FxRates): number {
  const c = normCcy(ccy);
  if (!c || c === 'KRW') return v;
  const r = rates[c];
  return r > 0 ? v * r : 0;
}

/** 배당 한 건의 세후 원화 (기록 금액 − 세금, 오늘 환율) — 배당 화면·연간 현황·종목 상세 합계가 함께 쓴다 */
export const netDividendKRW = (d: { amount: number; tax?: number | null; currency?: string | null }, rates: FxRates) =>
  toKRW(d.amount - (d.tax || 0), d.currency, rates);

/** 통화 → 통화 (원화를 거쳐). 환율을 모르면 0 */
export function convertCcy(v: number, from: string | null | undefined, to: string | null | undefined, rates: FxRates): number {
  const f = normCcy(from) || 'KRW';
  const t = normCcy(to) || 'KRW';
  if (f === t) return v;
  const krw = toKRW(v, f, rates);
  if (t === 'KRW') return krw;
  const r = rates[t];
  return r > 0 ? krw / r : 0;
}

/** 달별 원/달러 (KRW=X 월봉 종가, 'YYYY-MM' → 환율, 오래된 달부터). 못 받으면 null */
export async function loadMonthlyUsdKrw(): Promise<Map<string, number> | null> {
  try {
    const h = (await apiClient.GetPriceHistory('KRW=X', '5y', '1mo')) as PriceHistory | null;
    // 거래소 UTC 오프셋(gmtoffset)이 있으면 그것으로, 없으면 런던 BST 기준 2시간 보정
    const offset = typeof h?.gmtoffset === 'number' ? h.gmtoffset : 2 * 3600;
    const rows: [string, number][] = [];
    for (const p of h?.points ?? []) {
      if (!p.close || p.close <= 0) continue;
      const d = new Date((p.time + offset) * 1000);
      rows.push([`${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`, p.close]);
    }
    rows.sort((a, b) => a[0].localeCompare(b[0]));
    return rows.length > 0 ? new Map(rows) : null;
  } catch (e) {
    console.error('Failed to load USD/KRW history:', e);
    return null;
  }
}

/**
 * 그 달(YYYY-MM)의 원/달러 — 같은 달은 어느 화면에서나 같은 값.
 * 'start': 월초에 남긴 값(스냅샷)이라 전월 종가(= 그 달 월초 환율)부터, 'during': 그 달 중의 값(배당)이라 그 달 종가부터.
 * 없으면 가까운 앞 달, 그래도 없으면 지금 환율.
 */
export function monthUsdKrw(fx: Map<string, number> | null, key: string, current: number, at: 'start' | 'during'): number {
  if (!fx) return current;
  const exact = fx.get(key);
  if (at === 'during' && exact) return exact;
  let before: number | undefined;
  for (const [k, v] of fx) {
    if (k >= key) break;
    before = v;
  }
  return before ?? exact ?? current;
}

const FLAG: Record<string, string> = { KRW: '🇰🇷', USD: '🇺🇸', JPY: '🇯🇵', CNY: '🇨🇳', HKD: '🇭🇰', TWD: '🇹🇼', EUR: '🇪🇺', GBP: '🇬🇧', GBp: '🇬🇧', CAD: '🇨🇦', AUD: '🇦🇺', SGD: '🇸🇬' };
/** 시장 국기 (원화 🇰🇷 · 달러 🇺🇸 · 엔화 🇯🇵 …) */
export const ccyFlag = (ccy?: string | null) => FLAG[normCcy(ccy)] ?? '🌐';

const SYMBOL: Record<string, string> = { KRW: '₩', USD: '$', JPY: '¥', CNY: 'CN¥', HKD: 'HK$', TWD: 'NT$', EUR: '€', GBP: '£', GBp: 'p', CAD: 'C$', AUD: 'A$', SGD: 'S$' };
/** 소수점 없이 쓰는 통화 */
const NO_DECIMALS = new Set(['KRW', 'JPY', 'TWD', 'GBp']);

/** 통화 기호 */
export const ccySymbol = (ccy?: string | null) => SYMBOL[normCcy(ccy)] ?? `${normCcy(ccy)} `;

/** 그래프 눈금용 짧은 원화 (1.2억 · 1.0억 · 3,400만 · ₩5,000) */
export const fmtKRWShort = (v: number) =>
  v >= 1e8 ? `${(v / 1e8).toFixed(1)}억` : v >= 1e4 ? `${Math.round(v / 1e4).toLocaleString('ko-KR')}만` : fmtCcy(v, 'KRW');

/** 그래프 눈금용 짧은 원화, 기호 없이 (1.2억 · 1억 · 3,400만 · 5,000 · -3만) */
export function fmtKRWCompact(v: number): string {
  const a = Math.abs(v);
  if (a >= 1e8) return `${(v / 1e8).toFixed(1).replace(/\.0$/, '')}억`;
  if (a >= 1e4) return `${Math.round(v / 1e4).toLocaleString('ko-KR')}만`;
  return Math.round(v).toLocaleString('ko-KR');
}

/** 금액 표시 (₩1,234 · $12.34 · ¥961) — 마이너스는 −₩1,234 */
export function fmtCcy(v: number, ccy?: string | null, opts: { decimals?: number } = {}): string {
  const c = normCcy(ccy) || 'KRW';
  const d = opts.decimals ?? (NO_DECIMALS.has(c) ? 0 : 2);
  const a = Math.abs(v);
  const body = c === 'GBp' ? `${a.toLocaleString('en-US', { maximumFractionDigits: 2 })}p` : `${ccySymbol(c)}${a.toLocaleString(c === 'KRW' ? 'ko-KR' : 'en-US', { minimumFractionDigits: d, maximumFractionDigits: d })}`;
  return v < 0 && a >= (d === 0 ? 0.5 : 0.005) ? `−${body}` : body;
}
