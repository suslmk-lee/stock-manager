import { useState, useEffect } from 'react';
import { apiClient } from '../api/client';
import { ccyOfTicker, loadFxRates, toKRW } from '../utils/fx';
import { costAtFor, costTimeline, type CostState } from '../utils/costBasis';
import { dividendMonths } from '../utils/dividendAnalysis';
import { Account, Dividend, Holding, RealizedPnL, Transaction } from '../types/models';
import { useThemeColors } from '../appearance/AppearanceContext';
import CardIcon from './ui/CardIcon';
import RingGauge from './ui/RingGauge';
import { IconCalendar, IconCoin, IconPercent, IconPie, IconTrend } from './ui/appIcons';

interface DividendQuickStatsProps {
  accountId: number;
  children?: React.ReactNode;
  refreshTrigger?: number;
}

interface MonthlyStats {
  month: string;
  total: number;
  count: number;
}

interface AssetDividendStats {
  assetName: string;
  ticker: string;
  total: number; // 이 계좌에서 받은 누적 배당금 (원화)
  count: number;
  invested: number; // 지금 보유분의 매입 원가 (원화, 외화는 현재 환율). 0 = 보유 없음
  avgInvested: number; // 배당을 받던 때마다 들고 있던 원금의 평균 (배당 가중) — 0 이면 알 수 없음
  yield: number; // 회차마다 (받은 배당 ÷ 그때 원금)을 더한 값 (%) — 중간 매수·매도 반영
}

// 보유 단가의 통화: 국내 상장(.KS/.KQ)은 원화, 그 밖은 달러 (다른 화면과 같은 기준)
// 종목 통화는 거래소 꼬리표로 (.KS·.KQ 원화, .T 엔화 …) — utils/fx

export default function DividendQuickStats({ accountId, children, refreshTrigger = 0 }: DividendQuickStatsProps) {
  const tc = useThemeColors();
  const [loading, setLoading] = useState(true);
  const [totalDividend, setTotalDividend] = useState(0);
  const [monthlyStats, setMonthlyStats] = useState<MonthlyStats[]>([]);
  const [yearlyTotal, setYearlyTotal] = useState(0);
  const [expectedAnnualDividend, setExpectedAnnualDividend] = useState(0);
  const [totalInvestment, setTotalInvestment] = useState(0);
  const [annualYield, setAnnualYield] = useState(0);
  const [expectedAnnualYield, setExpectedAnnualYield] = useState(0);
  const [investmentBasisLabel, setInvestmentBasisLabel] = useState('보유원가');
  const [topAssets, setTopAssets] = useState<AssetDividendStats[]>([]);
  const [avgPeriod, setAvgPeriod] = useState({ first: 0, months: 1 });

  useEffect(() => {
    if (accountId > 0) {
      loadStats();
    }
  }, [accountId, refreshTrigger]);

  const loadStats = async () => {
    try {
      setLoading(true);
      const [dividendsData, rate, holdingsData, accountData, transactionsData, pnlData] = await Promise.all([
        apiClient.GetDividendsByAccount(accountId),
        apiClient.GetUSDToKRW(),
        apiClient.GetHoldingsByAccount(accountId),
        apiClient.GetAccount(accountId),
        apiClient.GetTransactionsByAccount(accountId),
        apiClient.GetRealizedPnLByAccount(accountId).catch(() => []),
      ]);

      const dividends = dividendsData as Dividend[];
      const exchangeRateValue = rate as number;
      const holdings = holdingsData as Holding[];
      const account = accountData as Account;
      const transactions = transactionsData as Transaction[];
      const pnls = ((pnlData ?? []) as RealizedPnL[]) || [];

      // 총 배당금 계산
      const total = dividends.reduce((sum, div) => {
        const amountInKRW = div.currency === 'USD' 
          ? div.amount * exchangeRateValue 
          : div.amount;
        return sum + amountInKRW;
      }, 0);
      setTotalDividend(total);

      // 월별 통계 계산 (최근 6개월)
      const monthlyMap = new Map<string, { total: number; count: number }>();
      const now = new Date();
      
      dividends.forEach(div => {
        const divDate = new Date(div.date);
        const monthKey = `${divDate.getFullYear()}-${String(divDate.getMonth() + 1).padStart(2, '0')}`;
        const amountInKRW = div.currency === 'USD' 
          ? div.amount * exchangeRateValue 
          : div.amount;
        
        const existing = monthlyMap.get(monthKey) || { total: 0, count: 0 };
        monthlyMap.set(monthKey, {
          total: existing.total + amountInKRW,
          count: existing.count + 1,
        });
      });

      // 최근 6개월 데이터 정렬
      const sortedMonthly = Array.from(monthlyMap.entries())
        .map(([month, data]) => ({
          month,
          total: data.total,
          count: data.count,
        }))
        .sort((a, b) => b.month.localeCompare(a.month))
        .slice(0, 6);
      
      setMonthlyStats(sortedMonthly);

      // 올해 배당금 계산
      const currentYear = now.getFullYear();
      const yearlyTotal = dividends
        .filter(div => new Date(div.date).getFullYear() === currentYear)
        .reduce((sum, div) => {
          const amountInKRW = div.currency === 'USD' 
            ? div.amount * exchangeRateValue 
            : div.amount;
          return sum + amountInKRW;
        }, 0);
      setYearlyTotal(yearlyTotal);

      // 월평균·예상 연배당금(일할 연환산)은 1월부터 — 배당을 올해 처음 받기 시작했으면 그 달 1일부터
      const period = dividendMonths(currentYear, dividends.map((d) => d.date), now);
      setAvgPeriod(period);
      const daysInYear = new Date(currentYear, 11, 31).getDate() === 31
        ? (new Date(currentYear, 1, 29).getMonth() === 1 ? 366 : 365)
        : 365;
      const periodStart = new Date(currentYear, period.first, 1);
      // 한 달이 안 됐으면 한 달로 본다 — 며칠 만에 연환산하면 수십 배로 부푼다
      const elapsedDays = Math.max(
        daysInYear / 12,
        Math.floor((now.getTime() - periodStart.getTime()) / (1000 * 60 * 60 * 24)) + 1
      );
      const annualizedDividend = yearlyTotal > 0 ? (yearlyTotal / elapsedDays) * daysInYear : 0;
      setExpectedAnnualDividend(annualizedDividend);

      // 총 투자금 (보유수량 × 평단) — 종목마다 그 통화 환율로 원화 환산 (원화 계좌에 미국·일본 종목이 있어도 맞게)
      const tickerOfHolding = (h: any): string | undefined => h.ticker || h.asset?.ticker;
      const ccyOfHolding = (h: any) => (tickerOfHolding(h) ? ccyOfTicker(tickerOfHolding(h)) : account.currency);
      const ccyOfTx = (tx: Transaction) => (tx.asset?.ticker ? ccyOfTicker(tx.asset.ticker) : account.currency);
      const rates = await loadFxRates([...holdings.map(ccyOfHolding), ...transactions.map(ccyOfTx)], exchangeRateValue);
      const investmentInKRW = holdings.reduce((sum, holding: any) => {
        const cost = typeof holding.total_cost === 'number' ? holding.total_cost : (holding.quantity || 0) * (holding.average_price || 0);
        return sum + toKRW(cost, ccyOfHolding(holding), rates);
      }, 0);

      // 보유원가가 0일 경우 누적 매수금(거래내역 기준)으로 대체
      const buyInvestmentInKRW = transactions
        .filter(tx => tx.type === 'Buy')
        .reduce((sum, tx) => sum + toKRW((tx.price * tx.quantity) + (tx.fee || 0), ccyOfTx(tx), rates), 0);

      // 자산별 배당금 Top10 (배당률은 시세 도착 후 갱신)
      const assetMap = new Map<number, { name: string; ticker: string; total: number; count: number }>();
      dividends.forEach(div => {
        if (div.asset) {
          const amountInKRW = div.currency === 'USD'
            ? div.amount * exchangeRateValue
            : div.amount;
          const existing = assetMap.get(div.asset_id) || {
            name: div.asset.name,
            ticker: div.asset.ticker,
            total: 0,
            count: 0,
          };
          assetMap.set(div.asset_id, {
            name: div.asset.name,
            ticker: div.asset.ticker,
            total: existing.total + amountInKRW,
            count: existing.count + 1,
          });
        }
      });
      const sortedAssets = Array.from(assetMap.values())
        .sort((a, b) => b.total - a.total)
        .slice(0, 10);

      // 배당을 받던 때의 원금: 종목마다 지금 보유에서 거래를 되돌려 그날 수량 × 평단 (중간 매수·매도 반영)
      const sellAvg = new Map<number, number>(pnls.filter((p) => p.transaction_id && p.buy_avg_price > 0).map((p) => [p.transaction_id, p.buy_avg_price]));
      const tickerOf = new Map<number, string>();
      holdings.forEach((h) => h.asset?.ticker && tickerOf.set(h.asset_id, h.asset.ticker));
      transactions.forEach((t) => t.asset?.ticker && !tickerOf.has(t.asset_id) && tickerOf.set(t.asset_id, t.asset.ticker));
      const timelines = new Map<number, (at: number) => CostState>();
      for (const assetId of new Set([...holdings.map((h) => h.asset_id), ...transactions.map((t) => t.asset_id)])) {
        const h = holdings.find((x) => x.asset_id === assetId);
        timelines.set(assetId, costTimeline(h?.quantity || 0, h?.average_price || 0, transactions.filter((t) => t.asset_id === assetId), sellAvg));
      }
      const costKRW = (assetId: number, at: number) => {
        const tl = timelines.get(assetId);
        const tk = tickerOf.get(assetId);
        if (!tl || !tk) return 0;
        const st = tl(at);
        return toKRW(st.qty * st.avg, ccyOfTicker(tk), rates);
      };
      const divKRW = (div: Dividend) => (div.currency === 'USD' ? div.amount * exchangeRateValue : div.amount);

      // 종목별: 회차마다 (배당 ÷ 그때 원금)을 더한 배당률, 그 평균 원금 — 시세 없이 바로 계산된다
      const topWithInvested: AssetDividendStats[] = sortedAssets.map(asset => {
        const holding = holdings.find(h => h.asset?.ticker === asset.ticker);
        const cost = (holding?.quantity || 0) * (holding?.average_price || 0);
        const invested = toKRW(cost, ccyOfTicker(asset.ticker), rates);
        let ratio = 0;
        let counted = 0;
        dividends
          .filter((d) => d.asset?.ticker === asset.ticker)
          .forEach((d) => {
            const c = costKRW(d.asset_id, costAtFor(d.date));
            if (c > 0) {
              ratio += divKRW(d) / c;
              counted += divKRW(d);
            }
          });
        return {
          assetName: asset.name,
          ticker: asset.ticker,
          total: asset.total,
          count: asset.count,
          invested,
          avgInvested: ratio > 0 ? counted / ratio : 0,
          yield: ratio > 0 ? ratio * 100 : invested > 0 ? (asset.total / invested) * 100 : 0,
        };
      });

      // 계좌: 올해 배당마다 (배당 ÷ 그때 계좌 전체 원금)을 더한 값 — 중간에 팔아 원금이 줄어도 부풀지 않는다
      const assetIds = [...timelines.keys()];
      let yearRatio = 0;
      let yearCounted = 0;
      dividends
        .filter((d) => new Date(d.date).getFullYear() === currentYear)
        .forEach((d) => {
          const at = costAtFor(d.date);
          const c = assetIds.reduce((sum, id) => sum + costKRW(id, at), 0);
          if (c > 0) {
            yearRatio += divKRW(d) / c;
            yearCounted += divKRW(d);
          }
        });

      setTopAssets(topWithInvested);
      if (yearRatio > 0) {
        // 그때 원금 기준 (시세와 상관없어 바로 확정)
        setInvestmentBasisLabel('올해 평균 원금');
        setTotalInvestment(yearCounted / yearRatio);
        setAnnualYield(yearRatio * 100);
        setExpectedAnnualYield(yearRatio * (daysInYear / elapsedDays) * 100); // 지금까지를 일할로 연환산 (예상 연배당금과 같은 방식)
        setLoading(false);
        return;
      }

      // 1) 시세 비의존 값 + 원가 기반 잠정 배당률을 먼저 표시 (패널 즉시 렌더)
      const fallbackBase = Math.max(investmentInKRW, buyInvestmentInKRW);
      const fallbackLabel = buyInvestmentInKRW >= investmentInKRW ? '누적매수(대체)' : '보유원가(대체)';
      setInvestmentBasisLabel(fallbackLabel);
      setTotalInvestment(fallbackBase);
      setAnnualYield(fallbackBase > 0 ? (yearlyTotal / fallbackBase) * 100 : 0);
      setExpectedAnnualYield(fallbackBase > 0 ? (annualizedDividend / fallbackBase) * 100 : 0);
      setLoading(false);

      // 2) 시세는 비차단으로 받아 계좌 전체의 평가금액 기반 값(총 투자금/연배당률)만 갱신
      const tickers = Array.from(
        new Set(
          holdings
            .filter(h => (h.quantity || 0) > 0 && h.asset?.ticker)
            .map(h => h.asset!.ticker)
        )
      );
      if (tickers.length === 0) return;

      apiClient
        .GetCurrentPrices(tickers)
        .then((batchPrices) => {
          const prices = (batchPrices || {}) as Record<string, any>;
          const priceMap = new Map<string, number>(
            tickers.map(ticker => {
              const priceData = prices[ticker.toUpperCase()] || prices[ticker];
              const rawPrice = Number(priceData?.price || 0);
              const priceInKRW = toKRW(rawPrice, priceData?.currency || ccyOfTicker(ticker), rates);
              return [ticker, priceInKRW] as const;
            })
          );

          const marketValueInKRW = holdings.reduce((sum, h) => {
            const qty = h.quantity || 0;
            const ticker = h.asset?.ticker;
            if (!ticker || qty <= 0) return sum;
            return sum + qty * (priceMap.get(ticker) || 0);
          }, 0);

          // 평가금액이 산출되면 총평가금액 기준으로 교체
          if (marketValueInKRW > 0) {
            setInvestmentBasisLabel('총평가금액');
            setTotalInvestment(marketValueInKRW);
            setAnnualYield((yearlyTotal / marketValueInKRW) * 100);
            setExpectedAnnualYield((annualizedDividend / marketValueInKRW) * 100);
          }
        })
        .catch((err) => {
          console.error('Failed to load prices for dividend stats:', err);
        });
    } catch (err) {
      console.error('Failed to load dividend stats:', err);
      setLoading(false);
    }
  };

  const formatCurrency = (value: number) => {
    return `₩${value.toLocaleString('ko-KR', { maximumFractionDigits: 0 })}`;
  };

  const formatMonth = (monthStr: string) => {
    const [year, month] = monthStr.split('-');
    return `${year}년 ${month}월`;
  };

  const sixMonthTotal = monthlyStats.reduce((sum, stat) => sum + stat.total, 0);
  const maxMonthlyTotal = monthlyStats.reduce((max, stat) => Math.max(max, stat.total), 0);

  if (loading) {
    return (
      <div className="surface p-6">
        <div className="text-center py-8 text-zinc-400">통계 로딩 중...</div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* 주요 통계 카드 */}
      <div className="surface p-5 sm:p-6">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:flex lg:items-stretch gap-5 lg:gap-0">
          {/* 총 배당금 */}
          <div className="lg:flex-1 lg:pr-6">
            <div className="flex items-center gap-3 mb-3">
              <CardIcon icon={IconCoin} tone="mint" size="sm" />
              <p className="stat-label">총 배당금</p>
            </div>
            <p className="num text-2xl sm:text-3xl font-light tracking-tight text-white">{formatCurrency(totalDividend)}</p>
          </div>
          <div className="divider-v hidden lg:block" />

          {/* 올해 배당금 */}
          <div className="lg:flex-1 lg:px-6">
            <div className="flex items-center gap-3 mb-3">
              <CardIcon icon={IconCalendar} tone="sky" size="sm" />
              <p className="stat-label">{new Date().getFullYear()}년 배당금</p>
            </div>
            <p className="num text-2xl sm:text-3xl font-light tracking-tight text-white">{formatCurrency(yearlyTotal)}</p>
            <p className="label-mono mt-1.5">
              예상 연배당금 {formatCurrency(expectedAnnualDividend)}
            </p>
          </div>
          <div className="divider-v hidden lg:block" />

          {/* 평균 배당금 */}
          <div className="lg:flex-1 lg:px-6">
            <div className="flex items-center gap-3 mb-3">
              <CardIcon icon={IconTrend} size="sm" />
              <p className="stat-label">월평균 배당금</p>
            </div>
            <p className="num text-2xl sm:text-3xl font-light tracking-tight text-white">
              {formatCurrency(yearlyTotal / avgPeriod.months)}
            </p>
            {yearlyTotal > 0 && (
              <p className="label-mono mt-1.5">
                {avgPeriod.first + 1}월부터 {avgPeriod.months}개월
              </p>
            )}
          </div>
          <div className="divider-v hidden lg:block" />

          {/* 연배당률 */}
          <div className="lg:flex-1 lg:pl-6">
            <div className="flex items-center gap-3 mb-3">
              <CardIcon icon={IconPercent} tone="amber" size="sm" />
              <p className="stat-label">올해 누적 연배당률</p>
            </div>
            <div className="flex items-center gap-4">
              <RingGauge
                size={72}
                value={totalInvestment > 0 && expectedAnnualYield > 0 ? (annualYield / expectedAnnualYield) * 100 : 0}
                label="예상 대비"
              >
                <span className="text-sm">{totalInvestment > 0 ? `${annualYield.toFixed(1)}%` : '-'}</span>
              </RingGauge>
              <div>
                <p className="num text-2xl sm:text-3xl font-light tracking-tight text-white">
                  {totalInvestment > 0 ? `${annualYield.toFixed(2)}%` : '-'}
                </p>
                <p className="text-xs text-amber-300/90 mt-0.5">
                  {totalInvestment > 0 ? `예상 ${expectedAnnualYield.toFixed(2)}%` : ''}
                </p>
              </div>
            </div>
            <p className="label-mono mt-2">
              투자금({investmentBasisLabel}) {formatCurrency(totalInvestment)}
            </p>
          </div>
        </div>
      </div>

      {children}

      {/* 월별 배당금 통계 */}
      <div className="relative overflow-hidden surface p-6">
                <div className="relative flex items-center justify-between gap-3 mb-5">
          <div className="flex items-center gap-3">
            <CardIcon icon={IconPie} tone="mint" />
            <div>
              <h3 className="section-title leading-none">월별 배당금</h3>
              <p className="label-mono mt-1">최근 6개월 흐름</p>
            </div>
          </div>
          <div className="text-right">
            <p className="label-mono">6개월 합계</p>
            <p className="num text-sm font-medium text-mint-300">{formatCurrency(sixMonthTotal)}</p>
          </div>
        </div>
        {monthlyStats.length === 0 ? (
          <p className="text-center py-8 text-zinc-400">배당금 기록이 없습니다.</p>
        ) : (
          <div className="space-y-3">
            {monthlyStats.map((stat) => {
              const widthByMax = maxMonthlyTotal > 0 ? (stat.total / maxMonthlyTotal) * 100 : 0;
              const sharePercent = totalDividend > 0 ? (stat.total / totalDividend) * 100 : 0;

              return (
              <div
                key={stat.month}
                className="group surface-inset px-4 py-3 hover:border-mint-400/30 transition-all"
              >
                <div className="flex justify-between items-center mb-2.5">
                  <div className="flex items-center gap-2">
                    <p className="text-sm font-medium text-white">{formatMonth(stat.month)}</p>
                    <span className="text-[11px] px-2 py-0.5 rounded-full bg-white/[0.08] text-zinc-300">
                      {stat.count}건
                    </span>
                  </div>
                  <div className="text-right">
                    <p className="num text-lg font-medium text-mint-300">{formatCurrency(stat.total)}</p>
                    <p className="label-mono">{sharePercent.toFixed(1)}%</p>
                  </div>
                </div>
                <div className="w-full bg-white/[0.06] rounded-full h-2.5 overflow-hidden">
                  <div 
                    className="h-2.5 rounded-full transition-all duration-500 bg-gradient-to-r from-mint-400 to-mint-200"
                    style={{ 
                      width: `${Math.max(widthByMax, 4)}%`,
                      boxShadow: '0 0 12px rgb(var(--c-mint-400) / 0.4)',
                    }}
                  />
                </div>
              </div>
            )})}
          </div>
        )}
      </div>

      {/* 배당금 Top10 & 분포 차트 */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        {/* 배당금 Top10 */}
        <div className="surface p-6">
          <div className="flex items-center gap-3 mb-4">
            <CardIcon icon={IconTrend} tone="amber" size="sm" />
            <h3 className="section-title">배당금 Top 10</h3>
          </div>
          {topAssets.length === 0 ? (
            <p className="text-center py-8 text-zinc-400">배당금 기록이 없습니다.</p>
          ) : (
            <div className="space-y-2">
              {topAssets.map((asset, index) => (
                <div key={asset.ticker} className="surface-inset p-4 hover:bg-white/[0.04] transition-colors">
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-3 flex-1">
                      <div className={`w-8 h-8 shrink-0 rounded-full flex items-center justify-center font-mono text-sm ${
                        index === 0 ? 'bg-amber-400/15 text-amber-300' :
                        index === 1 ? 'bg-white/[0.1] text-zinc-200' :
                        index === 2 ? 'bg-orange-400/15 text-orange-300' :
                        'bg-white/[0.08] text-zinc-400'
                      }`}>
                        {index + 1}
                      </div>
                      <div className="min-w-0 flex-1">
                        <p className="line-clamp-2 text-sm font-medium leading-snug text-white" title={asset.assetName}>
                          {asset.ticker.includes('.KS') || asset.ticker.includes('.KQ')
                            ? asset.assetName
                            : asset.ticker}
                        </p>
                        <p className="truncate text-xs text-zinc-400">
                          {asset.ticker.includes('.KS') || asset.ticker.includes('.KQ')
                            ? `${asset.ticker} · ${asset.count}건`
                            : `${asset.assetName} · ${asset.count}건`}
                        </p>
                      </div>
                    </div>
                    <div className="shrink-0 text-right">
                      <p className="num text-lg font-medium text-mint-300">{formatCurrency(asset.total)}</p>
                      {/* 받은 배당금이 얼마의 투자금에서 나왔는지: 배당을 받던 때마다 들고 있던 원금 (중간 매수·매도 반영) */}
                      <p
                        className="num text-xs text-zinc-300"
                        title="평균 투자금 = 배당을 받던 때마다 들고 있던 원금(수량 × 그때 평단)의 평균 · 지금 = 지금 보유한 수량 × 평균 매입가 (외화는 현재 환율로 원화 환산)"
                      >
                        {asset.avgInvested > 0
                          ? `평균 투자금 ${formatCurrency(asset.avgInvested)}`
                          : asset.invested > 0
                            ? `투자금 ${formatCurrency(asset.invested)}`
                            : '보유 없음'}
                      </p>
                      {/* 중간에 사고팔아 지금 원금이 평균과 다르면 함께 */}
                      {asset.avgInvested > 0 && Math.abs(asset.avgInvested - asset.invested) > Math.max(1, asset.avgInvested * 0.02) && (
                        <p className="num text-[11px] text-zinc-500">지금 {asset.invested > 0 ? formatCurrency(asset.invested) : '보유 없음'}</p>
                      )}
                      <div className="mt-0.5 flex items-center gap-2 justify-end">
                        {asset.yield > 0 && (
                          <span className="text-xs font-medium text-amber-300" title="회차마다 받은 배당 ÷ 그때 들고 있던 원금을 더한 값 (중간에 사고판 것까지 반영)">
                            배당률 {asset.yield.toFixed(2)}%
                          </span>
                        )}
                        <span className="text-xs text-zinc-400">
                          {totalDividend > 0 ? `비중 ${((asset.total / totalDividend) * 100).toFixed(1)}%` : '0%'}
                        </span>
                      </div>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* 배당금 분포 원그래프 */}
        <div className="surface p-6">
          <div className="flex items-center gap-3 mb-4">
            <CardIcon icon={IconPie} tone="sky" size="sm" />
            <h3 className="section-title">배당금 분포</h3>
          </div>
          {topAssets.length === 0 ? (
            <p className="text-center py-8 text-zinc-400">배당금 기록이 없습니다.</p>
          ) : (
            <div className="space-y-4">
              {/* SVG 원그래프 */}
              <div className="flex items-center justify-center">
                <svg viewBox="0 0 200 200" className="w-64 h-64">
                  {(() => {
                    const colors = tc.palette;
                    let currentAngle = -90;
                    
                    return topAssets.map((asset, index) => {
                      const percentage = (asset.total / totalDividend) * 100;
                      const angle = (percentage / 100) * 360;
                      const startAngle = currentAngle;
                      const endAngle = currentAngle + angle;
                      
                      const startRad = (startAngle * Math.PI) / 180;
                      const endRad = (endAngle * Math.PI) / 180;
                      
                      const x1 = 100 + 80 * Math.cos(startRad);
                      const y1 = 100 + 80 * Math.sin(startRad);
                      const x2 = 100 + 80 * Math.cos(endRad);
                      const y2 = 100 + 80 * Math.sin(endRad);
                      
                      const largeArc = angle > 180 ? 1 : 0;
                      
                      // 한 종목이 전부(100%)면 호의 시작·끝이 같아 그려지지 않으므로 원 두 반쪽으로 그린다
                      const path =
                        angle >= 359.99
                          ? 'M 100 20 A 80 80 0 1 1 100 180 A 80 80 0 1 1 100 20 Z'
                          : `M 100 100 L ${x1} ${y1} A 80 80 0 ${largeArc} 1 ${x2} ${y2} Z`;
                      
                      currentAngle = endAngle;
                      
                      return (
                        <path
                          key={asset.ticker}
                          d={path}
                          fill={colors[index % colors.length]}
                          opacity="0.8"
                          className="hover:opacity-100 transition-opacity cursor-pointer"
                        >
                          <title>{`${asset.ticker.includes('.KS') || asset.ticker.includes('.KQ') ? asset.assetName : asset.ticker}: ${percentage.toFixed(1)}%`}</title>
                        </path>
                      );
                    });
                  })()}
                </svg>
              </div>
              
              {/* 범례 */}
              <div className="grid grid-cols-2 gap-2">
                {topAssets.map((asset, index) => {
                  const colors = tc.palette;
                  const percentage = (asset.total / totalDividend) * 100;
                  
                  return (
                    <div key={asset.ticker} className="flex items-center gap-2">
                      <div 
                        className="w-3 h-3 rounded-full" 
                        style={{ backgroundColor: colors[index % colors.length] }}
                      />
                      <span className="text-xs text-zinc-300 truncate">
                        {asset.ticker.includes('.KS') || asset.ticker.includes('.KQ') 
                          ? asset.assetName 
                          : asset.ticker} ({percentage.toFixed(1)}%)
                      </span>
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
