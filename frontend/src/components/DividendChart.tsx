import { useMemo } from 'react';
import { BarChart, Bar, XAxis, YAxis, Tooltip, Legend, ResponsiveContainer } from 'recharts';
import { Calendar } from 'lucide-react';
import CardIcon from './ui/CardIcon';
import { useThemeColors } from '../appearance/AppearanceContext';
import { IconTrend } from './ui/appIcons';
import type { Dividend } from '../types/models';
import { fmtCcy, netDividendKRW, type FxRates } from '../utils/fx';
import { ymd } from '../utils/date';

interface DividendChartProps {
  /** 계좌 필터(계좌·시장·인출 가능/제한)를 거친 배당 기록 — 위 카드와 같은 목록 */
  dividends: Dividend[];
  rates: FxRates;
  months?: number;
}

export default function DividendChart({ dividends, rates, months = 12 }: DividendChartProps) {
  const tc = useThemeColors();

  // 최근 N개월 받은 배당(세후, 오늘 환율)을 배당이 있던 달별로
  const data = useMemo(() => {
    const now = new Date();
    const from = ymd(new Date(now.getFullYear(), now.getMonth() - months, now.getDate()));
    const to = ymd(now);
    const byMonth = new Map<string, { label: string; total: number; count: number }>();
    for (const d of dividends) {
      const day = d.date.slice(0, 10);
      if (!d.is_received || day < from || day > to) continue;
      const m = byMonth.get(day.slice(0, 7)) ?? { label: day.slice(0, 7), total: 0, count: 0 };
      m.total += netDividendKRW(d, rates);
      m.count += 1;
      byMonth.set(m.label, m);
    }
    return [...byMonth.values()].sort((a, b) => a.label.localeCompare(b.label));
  }, [dividends, rates, months]);
  const totalDividend = data.reduce((sum, item) => sum + item.total, 0);

  const formatCurrency = (value: number) => fmtCcy(value, 'KRW');

  const CustomTooltip = ({ active, payload }: any) => {
    if (active && payload && payload.length) {
      const data = payload[0].payload;
      return (
        <div
          className="p-3 shadow-lg"
          style={{ background: tc.tooltip.contentStyle.background, border: tc.tooltip.contentStyle.border, borderRadius: 12 }}
        >
          <p className="text-white font-medium mb-1 text-sm">{data.label}</p>
          <p className="text-mint-300 text-sm num">배당금: {formatCurrency(data.total)}</p>
          <p className="label-mono mt-0.5">건수: {data.count}건</p>
        </div>
      );
    }
    return null;
  };

  return (
    <div className="surface p-5 sm:p-6">
      <div className="flex flex-wrap items-center justify-between gap-4 mb-6">
        <div className="flex items-center gap-3">
          <CardIcon icon={IconTrend} tone="mint" />
          <div>
            <h2 className="section-title !text-lg">월별 배당금 현황</h2>
            <p className="label-mono mt-0.5">최근 {months}개월</p>
          </div>
        </div>
        <div className="text-right">
          <p className="label-mono">총 배당금</p>
          <p className="num text-2xl sm:text-3xl font-light tracking-tight text-mint-300">{formatCurrency(totalDividend)}</p>
        </div>
      </div>

      {data.length === 0 ? (
        <div className="flex flex-col items-center justify-center h-64 text-zinc-500">
          <Calendar className="w-14 h-14 mb-4 opacity-40" />
          <p className="text-lg">배당금 데이터가 없습니다.</p>
          <p className="text-sm mt-2">배당금을 추가하면 여기에 표시됩니다.</p>
        </div>
      ) : (
        <ResponsiveContainer width="100%" height={360}>
          <BarChart data={data} margin={{ top: 16, right: 16, left: 8, bottom: 5 }}>
            <defs>
              <linearGradient id="colorDividend" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={tc.accent} stopOpacity={0.9}/>
                <stop offset="100%" stopColor={tc.accent} stopOpacity={0.15}/>
              </linearGradient>
            </defs>
            <XAxis
              dataKey="label"
              axisLine={{ stroke: tc.grid }}
              tickLine={false}
              tick={{ fill: tc.axis, fontSize: 11, fontFamily: 'JetBrains Mono, monospace' }}
            />
            <YAxis
              axisLine={false}
              tickLine={false}
              tick={{ fill: tc.axis, fontSize: 11, fontFamily: 'JetBrains Mono, monospace' }}
              tickFormatter={(value) => `₩${value.toLocaleString()}`}
            />
            <Tooltip content={<CustomTooltip />} cursor={{ fill: tc.text, fillOpacity: 0.04 }} />
            <Legend
              wrapperStyle={{ color: tc.muted, fontSize: 11 }}
              iconType="circle"
              iconSize={8}
              formatter={() => '배당금'}
            />
            <Bar
              dataKey="total"
              fill="url(#colorDividend)"
              radius={[10, 10, 2, 2]}
              name="배당금"
            />
          </BarChart>
        </ResponsiveContainer>
      )}

      {data.length > 0 && (
        <div className="mt-6 surface-inset flex flex-col sm:flex-row items-stretch gap-4 sm:gap-0 p-5">
          {[
            { label: '평균 월 배당금', value: formatCurrency(totalDividend / data.length) },
            { label: '최고 월 배당금', value: formatCurrency(Math.max(...data.map(d => d.total || 0))) },
            { label: '총 배당 건수', value: `${data.reduce((sum, d) => sum + d.count, 0)}건` },
            { label: '배당 월 수', value: `${data.length}개월` },
          ].map((s, i) => (
            <div key={s.label} className="contents">
              {i > 0 && <span className="divider-v hidden sm:block" />}
              <div className="flex-1 sm:text-center">
                <p className="num text-lg font-light text-white">{s.value}</p>
                <p className="label-mono mt-1.5">{s.label}</p>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
