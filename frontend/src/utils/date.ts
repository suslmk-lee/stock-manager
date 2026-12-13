const pad = (n: number) => String(n).padStart(2, '0');

/** 한국 시각 기준 날짜 YYYY-MM-DD */
export function kstDate(d = new Date(), addDays = 0): string {
  const t = new Date(d.getTime() + 9 * 3600_000 + addDays * 86400_000);
  return `${t.getUTCFullYear()}-${pad(t.getUTCMonth() + 1)}-${pad(t.getUTCDate())}`;
}

/** Date 의 (이 컴퓨터 시간대) 날짜 YYYY-MM-DD */
export const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
