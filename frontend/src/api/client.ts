import * as WailsApp from '../../wailsjs/go/main/App';
import { Account, Asset, Holding, Transaction, Dividend, SignalRule, SignalRulesResponse, SignalReport, SignalEvent, SignalEventsResponse, NotificationSetting, SignalProfile, SignalProfilesResponse, CreateProfileRequest, UpdateProfileRequest, ProfileAssignment, ProfileCandidate, DailyAssetSeries, DailyCaptureResult, AccumulationPlanView, AccumulationPlanRequest, AccumulationFill, AccumulationRunResult, CashBalance, CashSummary, CashEntryRequest, BuyCashRequest, BuyCashCheck, CashExchangeRequest, CashReconcileRequest, DivScoreRanking, DivScoreDetail, DivScoreWeights, ContributionPlanView, ContributionPlanRequest, ContributionRound, ContributionRunResult, FundPrice, ContributionCashSync, ContributionBuyRequest, TodayPicks, PriceZoneList, PriceZoneDetail } from '../types/models';
import { NO_FX_RULE, type FxRuleInput } from '../utils/fxFee';

// Wails 환경(데스크톱 앱)인지 웹 브라우저(모바일 등)인지 판별
// Wails 환경에서는 window.go 객체가 존재합니다.
const isWeb = !(window as any).go;

// API 서버 주소: 환경변수 VITE_API_URL이 설정되면 사용, 아니면 로컬 기본값
const API_BASE_URL = import.meta.env.VITE_API_URL || 'http://localhost:8080/api';
const API_KEY = (import.meta.env.VITE_API_KEY as string | undefined)?.trim();

/**
 * HTTP 요청 헬퍼 함수
 */
async function fetchApi<T>(endpoint: string, options?: RequestInit): Promise<T> {
  const url = `${API_BASE_URL}${endpoint}`;
  const headers = new Headers(options?.headers);

  if (!headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  // 클라우드 API 인증 키가 설정된 경우 자동으로 Bearer 헤더를 첨부합니다.
  if (API_KEY && !headers.has('Authorization') && !headers.has('X-API-Key')) {
    headers.set('Authorization', `Bearer ${API_KEY}`);
  }

  const response = await fetch(url, {
    ...options,
    headers,
  });

  if (!response.ok) {
    const errorData = await response.json().catch(() => ({}));
    throw new Error(errorData.error || `HTTP error! status: ${response.status}`);
  }

  // 204·빈 본문(삭제 등)은 JSON 이 아니라 response.json() 이 실패한다
  const text = await response.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

/**
 * 프론트엔드 API 클라이언트
 */
export const apiClient = {
  // ==========================================
  // Accounts
  // ==========================================
  GetAllAccounts: async () => {
    if (isWeb) return fetchApi<Account[]>('/accounts');
    return WailsApp.GetAllAccounts();
  },

  GetAccount: async (id: number) => {
    if (isWeb) return fetchApi<Account>(`/accounts/${id}`);
    return WailsApp.GetAccount(id);
  },

  CreateAccount: async (name: string, broker: string, accountNumber: string, marketType: string, currency: string, description: string, accountType: string, foreignSettle = 'USD', fxFeePct = 0, noCash = false, fxRule: FxRuleInput = NO_FX_RULE) => {
    if (isWeb) {
      return fetchApi<Account>('/accounts', {
        method: 'POST',
        body: JSON.stringify({ name, broker, account_number: accountNumber, market_type: marketType, currency, description, account_type: accountType, foreign_settle: foreignSettle, fx_fee_pct: fxFeePct, no_cash: noCash, ...fxRule }),
      });
    }
    return WailsApp.CreateAccount(name, broker, accountNumber, marketType, currency, description, accountType, foreignSettle, fxFeePct, noCash, fxRule.fx_spread_pct, fxRule.fx_day_disc_pct, fxRule.fx_off_disc_pct);
  },

  UpdateAccount: async (id: number, name: string, broker: string, accountNumber: string, marketType: string, currency: string, description: string, accountType: string, foreignSettle = '', fxFeePct = 0, noCash = false, fxRule: FxRuleInput = NO_FX_RULE) => {
    if (isWeb) {
      return fetchApi<Account>(`/accounts/${id}`, {
        method: 'PUT',
        body: JSON.stringify({ name, broker, account_number: accountNumber, market_type: marketType, currency, description, account_type: accountType, foreign_settle: foreignSettle, fx_fee_pct: fxFeePct, no_cash: noCash, ...fxRule }),
      });
    }
    return WailsApp.UpdateAccount(id, name, broker, accountNumber, marketType, currency, description, accountType, foreignSettle, fxFeePct, noCash, fxRule.fx_spread_pct, fxRule.fx_day_disc_pct, fxRule.fx_off_disc_pct);
  },

  DeleteAccount: async (id: number) => {
    if (isWeb) {
      await fetchApi(`/accounts/${id}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteAccount(id);
  },

  // ==========================================
  // Assets
  // ==========================================
  GetAllAssets: async () => {
    if (isWeb) return fetchApi<Asset[]>('/assets');
    return WailsApp.GetAllAssets();
  },

  GetAssetByTicker: async (ticker: string) => {
    if (isWeb) return fetchApi<Asset>(`/assets/ticker/${ticker}`);
    return WailsApp.GetAssetByTicker(ticker);
  },

  CreateAsset: async (ticker: string, name: string, type: string, sector: string, accountID: number, quantity: number, averagePrice: number) => {
    if (isWeb) {
      return fetchApi<Asset>('/assets', {
        method: 'POST',
        body: JSON.stringify({ ticker, name, type, sector, account_id: accountID, quantity, average_price: averagePrice }),
      });
    }
    return WailsApp.CreateAsset(ticker, name, type, sector, accountID, quantity, averagePrice);
  },

  UpdateAsset: async (id: number, name: string, type: string, sector: string) => {
    if (isWeb) {
      return fetchApi<Asset>(`/assets/${id}`, {
        method: 'PUT',
        body: JSON.stringify({ name, type, sector }),
      });
    }
    return WailsApp.UpdateAsset(id, name, type, sector);
  },

  DeleteAsset: async (id: number) => {
    if (isWeb) {
      await fetchApi(`/assets/${id}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteAsset(id);
  },

  // ==========================================
  // Holdings
  // ==========================================
  GetAllHoldings: async () => {
    if (isWeb) return fetchApi<Holding[]>('/holdings');
    return WailsApp.GetAllHoldings();
  },

  GetHoldingsByAccount: async (accountID: number) => {
    if (isWeb) return fetchApi<Holding[]>(`/accounts/${accountID}/holdings`);
    return WailsApp.GetHoldingsByAccount(accountID);
  },

  CreateHolding: async (accountID: number, assetID: number, quantity: number, averagePrice: number) => {
    if (isWeb) {
      return fetchApi<Holding>('/holdings', {
        method: 'POST',
        body: JSON.stringify({ account_id: accountID, asset_id: assetID, quantity, average_price: averagePrice }),
      });
    }
    return WailsApp.CreateHolding(accountID, assetID, quantity, averagePrice);
  },

  UpdateHolding: async (id: number, quantity: number, averagePrice: number) => {
    if (isWeb) {
      return fetchApi<Holding>(`/holdings/${id}`, {
        method: 'PUT',
        body: JSON.stringify({ quantity, average_price: averagePrice }),
      });
    }
    return WailsApp.UpdateHolding(id, quantity, averagePrice);
  },

  DeleteHolding: async (id: number) => {
    if (isWeb) {
      await fetchApi(`/holdings/${id}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteHolding(id);
  },

  // ==========================================
  // Transactions
  // ==========================================
  GetTransactionsByAccount: async (accountID: number) => {
    if (isWeb) return fetchApi<Transaction[]>(`/accounts/${accountID}/transactions`);
    return WailsApp.GetTransactionsByAccount(accountID);
  },

  GetTransactionsByAsset: async (assetID: number) => {
    if (isWeb) return fetchApi<Transaction[]>(`/assets/${assetID}/transactions`);
    return WailsApp.GetTransactionsByAsset(assetID);
  },

  CreateTransaction: async (accountID: number, assetID: number, type: string, date: string, price: number, quantity: number, fee: number, notes: string) => {
    if (isWeb) {
      return fetchApi<Transaction>('/transactions', {
        method: 'POST',
        body: JSON.stringify({ account_id: accountID, asset_id: assetID, type, date, price, quantity, fee, notes }),
      });
    }
    return WailsApp.CreateTransaction(accountID, assetID, type, date, price, quantity, fee, notes);
  },

  UpdateTransaction: async (id: number, type: string, date: string, price: number, quantity: number, fee: number, notes: string) => {
    if (isWeb) {
      return fetchApi<Transaction>(`/transactions/${id}`, {
        method: 'PUT',
        body: JSON.stringify({ type, date, price, quantity, fee, notes }),
      });
    }
    return WailsApp.UpdateTransaction(id, type, date, price, quantity, fee, notes);
  },

  DeleteTransaction: async (id: number) => {
    if (isWeb) return fetchApi<void>(`/transactions/${id}`, { method: 'DELETE' });
    return WailsApp.DeleteTransaction(id);
  },

  // ==========================================
  // Dividends
  // ==========================================
  GetDividendsByAccount: async (accountID: number) => {
    if (isWeb) return fetchApi<Dividend[]>(`/accounts/${accountID}/dividends`);
    return WailsApp.GetDividendsByAccount(accountID);
  },

  GetAllDividends: async () => {
    if (isWeb) return fetchApi<Dividend[]>('/dividends/all');
    return WailsApp.GetAllDividends();
  },

  CreateDividend: async (accountID: number, assetID: number, date: string, amount: number, tax: number, currency: string, isReceived: boolean, notes: string) => {
    if (isWeb) {
      return fetchApi<Dividend>('/dividends', {
        method: 'POST',
        body: JSON.stringify({ account_id: accountID, asset_id: assetID, date, amount, tax, currency, is_received: isReceived, notes }),
      });
    }
    return WailsApp.CreateDividend(accountID, assetID, date, amount, tax, currency, isReceived, notes);
  },

  UpdateDividend: async (id: number, accountID: number, assetID: number, date: string, amount: number, tax: number, currency: string, isReceived: boolean, notes: string) => {
    if (isWeb) {
      return fetchApi<Dividend>(`/dividends/${id}`, {
        method: 'PUT',
        body: JSON.stringify({ account_id: accountID, asset_id: assetID, date, amount, tax, currency, is_received: isReceived, notes }),
      });
    }
    return WailsApp.UpdateDividend(id, accountID, assetID, date, amount, tax, currency, isReceived, notes);
  },

  DeleteDividend: async (id: number) => {
    if (isWeb) {
      await fetchApi(`/dividends/${id}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteDividend(id);
  },

  GetMonthlyDividends: async (startDate: string, endDate: string) => {
    if (isWeb) return fetchApi<any>(`/dividends/monthly?startDate=${startDate}&endDate=${endDate}`);
    return WailsApp.GetMonthlyDividends(startDate, endDate);
  },

  GetMonthlyDividendsByAccount: async (accountID: number, startDate: string, endDate: string) => {
    if (isWeb) return fetchApi<any>(`/dividends/monthly/account/${accountID}?startDate=${startDate}&endDate=${endDate}`);
    return WailsApp.GetMonthlyDividendsByAccount(accountID, startDate, endDate);
  },

  GetDividendStats: async () => {
    if (isWeb) return fetchApi<any>('/dividends/stats');
    return WailsApp.GetDividendStats();
  },

  // ==========================================
  // Utilities & Exchange
  // ==========================================
  GetTickerInfo: async (ticker: string) => {
    if (isWeb) return fetchApi<any>(`/ticker/info?ticker=${ticker}`);
    return WailsApp.GetTickerInfo(ticker);
  },

  SearchTicker: async (query: string) => {
    if (isWeb) return fetchApi<any>(`/ticker/search?query=${query}`);
    return WailsApp.SearchTicker(query);
  },

  GetCurrentPrice: async (ticker: string) => {
    if (isWeb) return fetchApi<number>(`/ticker/price?ticker=${ticker}`);
    return WailsApp.GetCurrentPrice(ticker);
  },

  GetPriceHistory: async (ticker: string, range = '6mo', interval = '1d') => {
    if (isWeb)
      return fetchApi<any>(`/ticker/history?ticker=${ticker}&range=${range}&interval=${interval}`);
    return WailsApp.GetPriceHistory(ticker, range, interval);
  },

  GetCurrentPrices: async (tickers: string[]) => {
    if (isWeb) return fetchApi<Record<string, any>>(`/ticker/prices?tickers=${tickers.join(',')}`);
    // Wails: 서버 측 일괄 조회(동시 5개 제한 + 5분 캐시) 사용
    return (await WailsApp.GetCurrentPrices(tickers)) as Record<string, any>;
  },

  GetUSDToKRW: async () => {
    if (isWeb) return fetchApi<number>('/exchange-rate/usd-krw');
    return WailsApp.GetUSDToKRW();
  },

  ConvertToKRW: async (amount: number, currency: string) => {
    if (isWeb) return fetchApi<number>(`/exchange-rate/convert?amount=${amount}&currency=${currency}`);
    return WailsApp.ConvertToKRW(amount, currency);
  },

  // ==========================================
  // Portfolio Snapshots
  // ==========================================
  EnsureSnapshot: async () => {
    if (isWeb) return fetchApi<any>('/snapshots/ensure', { method: 'POST' });
    return WailsApp.EnsureSnapshot();
  },

  GetSnapshotsByAccount: async (accountID: number) => {
    if (isWeb) return fetchApi<any[]>(`/snapshots/account/${accountID}`);
    return WailsApp.GetSnapshotsByAccount(accountID);
  },

  GetSnapshotsByAsset: async (assetID: number) => {
    if (isWeb) return fetchApi<any[]>(`/snapshots/asset/${assetID}`);
    return WailsApp.GetSnapshotsByAsset(assetID);
  },

  GetMonthlySnapshotByAccount: async (accountID: number) => {
    if (isWeb) return fetchApi<any[]>(`/snapshots/account/${accountID}/monthly`);
    return WailsApp.GetMonthlySnapshotByAccount(accountID);
  },

  GetMonthlySnapshotSummary: async (months: number = 36) => {
    if (isWeb) return fetchApi<any[]>(`/snapshots/monthly-summary?months=${months}`);
    return WailsApp.GetMonthlySnapshotSummary(months);
  },

  GetDailyAssetSeries: async (range: string, interval: string = 'auto'): Promise<DailyAssetSeries> => {
    if (isWeb) return fetchApi<DailyAssetSeries>(`/snapshots/daily?range=${encodeURIComponent(range)}&interval=${encodeURIComponent(interval)}`);
    return WailsApp.GetDailyAssetSeries(range, interval);
  },

  CaptureDailySnapshot: async (): Promise<DailyCaptureResult> => {
    if (isWeb) return fetchApi<DailyCaptureResult>('/snapshots/daily/capture?source=manual', { method: 'POST' });
    return WailsApp.CaptureDailySnapshot();
  },
  // ==========================================
  // Realized P&L
  // ==========================================
  GetAllRealizedPnL: async () => {
    if (isWeb) return fetchApi<any[]>('/realized-pnl');
    return WailsApp.GetAllRealizedPnL();
  },

  GetRealizedPnLByAccount: async (accountID: number) => {
    if (isWeb) return fetchApi<any[]>(`/realized-pnl/account/${accountID}`);
    return WailsApp.GetRealizedPnLByAccount(accountID);
  },

  GetRealizedPnLByAsset: async (assetID: number) => {
    if (isWeb) return fetchApi<any[]>(`/realized-pnl/asset/${assetID}`);
    return WailsApp.GetRealizedPnLByAsset(assetID);
  },

  GetRealizedPnLSummary: async () => {
    if (isWeb) return fetchApi<any>('/realized-pnl/summary');
    return WailsApp.GetRealizedPnLSummary();
  },

  // ==========================================
  // Trade Signals
  // ==========================================
  GetSignals: async (): Promise<SignalReport> => {
    if (isWeb) return fetchApi<SignalReport>('/signals');
    return (await WailsApp.GetSignals()) as SignalReport;
  },

  // 마지막으로 만든 신호 리포트 (없으면 null) — 화면이 먼저 보여 주고 GetSignals 로 새로 계산한다
  GetSignalsLast: async (): Promise<SignalReport | null> => {
    if (isWeb) return fetchApi<SignalReport | null>('/signals/last');
    return ((await WailsApp.GetSignalsLast()) as SignalReport | null) ?? null;
  },

  GetSignalRules: async (): Promise<SignalRulesResponse> => {
    if (isWeb) return fetchApi<SignalRulesResponse>('/signal-rules');
    return (await WailsApp.GetSignalRules()) as SignalRulesResponse;
  },

  SaveDefaultSignalRule: async (rule: SignalRule): Promise<SignalRule> => {
    if (isWeb) {
      return fetchApi<SignalRule>('/signal-rules/default', { method: 'PUT', body: JSON.stringify(rule) });
    }
    // Wails 생성 타입은 convertValues 를 가진 클래스지만 실제 전달은 JSON 이므로 형태만 맞춘다
    return (await WailsApp.SaveDefaultSignalRule(rule as unknown as Parameters<typeof WailsApp.SaveDefaultSignalRule>[0])) as SignalRule;
  },

  SaveAssetSignalRule: async (assetId: number, rule: SignalRule): Promise<SignalRule> => {
    if (isWeb) {
      return fetchApi<SignalRule>(`/signal-rules/asset/${assetId}`, { method: 'PUT', body: JSON.stringify(rule) });
    }
    return (await WailsApp.SaveAssetSignalRule(assetId, rule as unknown as Parameters<typeof WailsApp.SaveAssetSignalRule>[1])) as SignalRule;
  },

  DeleteAssetSignalRule: async (assetId: number) => {
    if (isWeb) {
      await fetchApi(`/signal-rules/asset/${assetId}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteAssetSignalRule(assetId);
  },

  // ==========================================
  // Signal Alerts
  // ==========================================
  GetSignalEvents: async (limit: number, unreadOnly: boolean): Promise<SignalEventsResponse> => {
    if (isWeb) return fetchApi<SignalEventsResponse>(`/signal-events?limit=${limit}&unread_only=${unreadOnly}`);
    return (await WailsApp.GetSignalEvents(limit, unreadOnly)) as SignalEventsResponse;
  },

  MarkSignalEventsRead: async (ids: number[], all: boolean): Promise<{ unread_count: number }> => {
    if (isWeb) {
      return fetchApi<{ unread_count: number }>('/signal-events/read', {
        method: 'POST',
        body: JSON.stringify(all ? { all: true } : { ids }),
      });
    }
    return (await WailsApp.MarkSignalEventsRead(ids, all)) as { unread_count: number };
  },

  GetUnreadSignalCount: async (): Promise<{ unread_count: number }> => {
    if (isWeb) return fetchApi<{ unread_count: number }>('/signal-events/unread-count');
    return (await WailsApp.GetUnreadSignalCount()) as { unread_count: number };
  },

  CheckSignals: async (): Promise<{ new_events: SignalEvent[]; unread_count: number }> => {
    if (isWeb) return fetchApi<{ new_events: SignalEvent[]; unread_count: number }>('/signals/check', { method: 'POST' });
    return (await WailsApp.CheckSignals()) as { new_events: SignalEvent[]; unread_count: number };
  },

  GetNotificationSettings: async (): Promise<NotificationSetting> => {
    if (isWeb) return fetchApi<NotificationSetting>('/notification-settings');
    return (await WailsApp.GetNotificationSettings()) as NotificationSetting;
  },

  SaveNotificationSettings: async (s: NotificationSetting): Promise<NotificationSetting> => {
    if (isWeb) return fetchApi<NotificationSetting>('/notification-settings', { method: 'PUT', body: JSON.stringify(s) });
    return (await WailsApp.SaveNotificationSettings(s as unknown as Parameters<typeof WailsApp.SaveNotificationSettings>[0])) as NotificationSetting;
  },

  // ------------------------------------------
  // Signal Profiles
  // ------------------------------------------
  GetSignalProfiles: async (): Promise<SignalProfilesResponse> => {
    if (isWeb) return fetchApi<SignalProfilesResponse>('/signal-profiles');
    return (await WailsApp.GetSignalProfiles()) as SignalProfilesResponse;
  },

  CreateSignalProfile: async (req: CreateProfileRequest): Promise<SignalProfile> => {
    if (isWeb) return fetchApi<SignalProfile>('/signal-profiles', { method: 'POST', body: JSON.stringify(req) });
    return (await WailsApp.CreateSignalProfile(req as unknown as Parameters<typeof WailsApp.CreateSignalProfile>[0])) as SignalProfile;
  },

  UpdateSignalProfile: async (id: number, req: UpdateProfileRequest): Promise<SignalProfile> => {
    if (isWeb) return fetchApi<SignalProfile>(`/signal-profiles/${id}`, { method: 'PUT', body: JSON.stringify(req) });
    return (await WailsApp.UpdateSignalProfile(id, req as unknown as Parameters<typeof WailsApp.UpdateSignalProfile>[1])) as SignalProfile;
  },

  DeleteSignalProfile: async (id: number): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/signal-profiles/${id}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteSignalProfile(id);
  },

  ResetSignalProfile: async (id: number): Promise<SignalProfile> => {
    if (isWeb) return fetchApi<SignalProfile>(`/signal-profiles/${id}/reset`, { method: 'POST' });
    return (await WailsApp.ResetSignalProfile(id)) as SignalProfile;
  },

  AssignSignalProfile: async (id: number, assetIds: number[]): Promise<{ assignments: ProfileAssignment[] }> => {
    if (isWeb) return fetchApi<{ assignments: ProfileAssignment[] }>(`/signal-profiles/${id}/assets`, { method: 'PUT', body: JSON.stringify({ asset_ids: assetIds }) });
    return (await WailsApp.AssignSignalProfile(id, assetIds)) as { assignments: ProfileAssignment[] };
  },

  GetProfileCandidates: async (): Promise<{ candidates: ProfileCandidate[] }> => {
    if (isWeb) return fetchApi<{ candidates: ProfileCandidate[] }>('/signal-profiles/candidates');
    return (await WailsApp.GetProfileCandidates()) as { candidates: ProfileCandidate[] };
  },

  DismissProfileSuggestion: async (assetId: number): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/signal-profiles/suggestions/${assetId}/dismiss`, { method: 'POST' });
      return;
    }
    return WailsApp.DismissProfileSuggestion(assetId);
  },

  // ==========================================
  // 주식 모으기
  // ==========================================
  GetAccumulationPlans: async (): Promise<{ plans: AccumulationPlanView[] }> => {
    if (isWeb) return fetchApi<{ plans: AccumulationPlanView[] }>('/accumulations');
    return (await WailsApp.GetAccumulationPlans()) as { plans: AccumulationPlanView[] };
  },

  CreateAccumulationPlan: async (req: AccumulationPlanRequest): Promise<AccumulationPlanView> => {
    if (isWeb) return fetchApi<AccumulationPlanView>('/accumulations', { method: 'POST', body: JSON.stringify(req) });
    return (await WailsApp.CreateAccumulationPlan(req as unknown as Parameters<typeof WailsApp.CreateAccumulationPlan>[0])) as AccumulationPlanView;
  },

  UpdateAccumulationPlan: async (id: number, req: AccumulationPlanRequest): Promise<AccumulationPlanView> => {
    if (isWeb) return fetchApi<AccumulationPlanView>(`/accumulations/${id}`, { method: 'PUT', body: JSON.stringify(req) });
    return (await WailsApp.UpdateAccumulationPlan(id, req as unknown as Parameters<typeof WailsApp.UpdateAccumulationPlan>[1])) as AccumulationPlanView;
  },

  DeleteAccumulationPlan: async (id: number): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/accumulations/${id}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteAccumulationPlan(id);
  },

  GetAccumulationFills: async (id: number): Promise<{ fills: AccumulationFill[] }> => {
    if (isWeb) return fetchApi<{ fills: AccumulationFill[] }>(`/accumulations/${id}/fills`);
    return (await WailsApp.GetAccumulationFills(id)) as { fills: AccumulationFill[] };
  },

  UpdateAccumulationFill: async (txId: number, quantity: number, amount: number): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/accumulation-fills/${txId}`, { method: 'PUT', body: JSON.stringify({ quantity, amount }) });
      return;
    }
    return WailsApp.UpdateAccumulationFill(txId, quantity, amount);
  },

  DeleteAccumulationFill: async (txId: number): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/accumulation-fills/${txId}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteAccumulationFill(txId);
  },

  RunAccumulations: async (): Promise<AccumulationRunResult> => {
    if (isWeb) return fetchApi<AccumulationRunResult>('/accumulations/run', { method: 'POST' });
    return (await WailsApp.RunAccumulations()) as AccumulationRunResult;
  },
  // ==========================================
  // 부담금 배분 (퇴직연금) · 펀드
  // ==========================================
  GetContributionPlans: async (): Promise<ContributionPlanView[]> => {
    if (isWeb) return (await fetchApi<{ plans: ContributionPlanView[] }>('/contribution-plans')).plans ?? [];
    return ((await WailsApp.GetContributionPlans()) ?? []) as unknown as ContributionPlanView[];
  },

  CreateContributionPlan: async (req: ContributionPlanRequest) => {
    if (isWeb) return fetchApi<unknown>('/contribution-plans', { method: 'POST', body: JSON.stringify(req) });
    return WailsApp.CreateContributionPlan(req as unknown as Parameters<typeof WailsApp.CreateContributionPlan>[0]);
  },

  UpdateContributionPlan: async (id: number, req: ContributionPlanRequest) => {
    if (isWeb) return fetchApi<unknown>(`/contribution-plans/${id}`, { method: 'PUT', body: JSON.stringify(req) });
    return WailsApp.UpdateContributionPlan(id, req as unknown as Parameters<typeof WailsApp.UpdateContributionPlan>[1]);
  },

  DeleteContributionPlan: async (id: number) => {
    if (isWeb) return fetchApi<unknown>(`/contribution-plans/${id}`, { method: 'DELETE' });
    return WailsApp.DeleteContributionPlan(id);
  },

  GetContributionRounds: async (id: number): Promise<ContributionRound[]> => {
    if (isWeb) return (await fetchApi<{ rounds: ContributionRound[] }>(`/contribution-plans/${id}/rounds`)).rounds ?? [];
    return ((await WailsApp.GetContributionRounds(id)) ?? []) as unknown as ContributionRound[];
  },

  DeleteContributionRound: async (id: number, date: string) => {
    if (isWeb) return fetchApi<unknown>(`/contribution-plans/${id}/rounds/${date}`, { method: 'DELETE' });
    return WailsApp.DeleteContributionRound(id, date);
  },

  RunContributions: async (): Promise<ContributionRunResult> => {
    if (isWeb) return fetchApi<ContributionRunResult>('/contribution-plans/run', { method: 'POST' });
    return (await WailsApp.RunContributions()) as unknown as ContributionRunResult;
  },

  // 오늘 살 종목 Top 3
  GetTodayPicks: async (): Promise<TodayPicks> => {
    if (isWeb) return fetchApi<TodayPicks>('/today-picks');
    return (await WailsApp.GetTodayPicks()) as unknown as TodayPicks;
  },

  // 마지막으로 계산한 결과 (없으면 null) — 화면은 이것부터 보여 주고 새로 계산한다
  GetTodayPicksCached: async (): Promise<TodayPicks | null> => {
    if (isWeb) return fetchApi<TodayPicks | null>('/today-picks/cached');
    return (await WailsApp.GetTodayPicksCached()) as unknown as TodayPicks | null;
  },

  // 사기 좋은 가격 (백그라운드에서 계산해 둔 가장 최근 기록 · 종목별 30일 기록)
  GetPriceZones: async (): Promise<PriceZoneList> => {
    if (isWeb) return fetchApi<PriceZoneList>('/price-zones');
    return (await WailsApp.GetPriceZones()) as unknown as PriceZoneList;
  },

  GetPriceZone: async (assetId: number): Promise<PriceZoneDetail> => {
    if (isWeb) return fetchApi<PriceZoneDetail>(`/price-zones/${assetId}`);
    return (await WailsApp.GetPriceZone(assetId)) as unknown as PriceZoneDetail;
  },

  // 현금성자산 맞추기 — 늘어난 차이는 이자로 (rate 가 음수면 금리는 그대로)
  SyncContributionCash: async (id: number, balance: number, date: string, rate: number): Promise<ContributionCashSync> => {
    if (isWeb) return fetchApi<ContributionCashSync>(`/contribution-plans/${id}/cash`, { method: 'POST', body: JSON.stringify({ balance, date, rate }) });
    return (await WailsApp.SyncContributionCash(id, balance, date, rate)) as unknown as ContributionCashSync;
  },

  // 현금성자산으로 따로 산 상품 (ETF 수량·체결가, 펀드 금액)
  RecordContributionBuy: async (id: number, req: ContributionBuyRequest): Promise<Transaction> => {
    if (isWeb) return fetchApi<Transaction>(`/contribution-plans/${id}/buys`, { method: 'POST', body: JSON.stringify(req) });
    return (await WailsApp.RecordContributionBuy(id, req as unknown as Parameters<typeof WailsApp.RecordContributionBuy>[1])) as unknown as Transaction;
  },

  CreateFund: async (name: string, code: string): Promise<Asset> => {
    if (isWeb) return fetchApi<Asset>('/funds', { method: 'POST', body: JSON.stringify({ name, code }) });
    return (await WailsApp.CreateFund(name, code)) as unknown as Asset;
  },

  GetFundPrices: async (assetId: number): Promise<FundPrice[]> => {
    if (isWeb) return (await fetchApi<{ prices: FundPrice[] }>(`/funds/${assetId}/prices`)).prices ?? [];
    return ((await WailsApp.GetFundPrices(assetId)) ?? []) as unknown as FundPrice[];
  },

  ReconcileFund: async (accountId: number, assetId: number, value: number, date: string): Promise<FundPrice> => {
    if (isWeb) return fetchApi<FundPrice>(`/funds/${assetId}/reconcile`, { method: 'POST', body: JSON.stringify({ account_id: accountId, value, date }) });
    return (await WailsApp.ReconcileFund(accountId, assetId, value, date)) as unknown as FundPrice;
  },

  DeleteFundPrice: async (id: number) => {
    if (isWeb) return fetchApi<unknown>(`/fund-prices/${id}`, { method: 'DELETE' });
    return WailsApp.DeleteFundPrice(id);
  },
  // ==========================================
  // 예수금
  // ==========================================
  GetCashBalances: async (): Promise<{ balances: CashBalance[]; usd_krw: number }> => {
    if (isWeb) return fetchApi<{ balances: CashBalance[]; usd_krw: number }>('/cash/balances');
    return (await WailsApp.GetCashBalances()) as { balances: CashBalance[]; usd_krw: number };
  },

  GetAccountCash: async (accountId: number): Promise<CashSummary> => {
    if (isWeb) return fetchApi<CashSummary>(`/accounts/${accountId}/cash`);
    return (await WailsApp.GetAccountCash(accountId)) as CashSummary;
  },

  CreateCashEntry: async (accountId: number, req: CashEntryRequest): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/accounts/${accountId}/cash`, { method: 'POST', body: JSON.stringify(req) });
      return;
    }
    await WailsApp.CreateCashEntry(accountId, req as unknown as Parameters<typeof WailsApp.CreateCashEntry>[1]);
  },

  // 이 매수를 기록하면 그날 예수금이 모자라는지 (매수 기록 창)
  CheckBuyCash: async (accountId: number, req: BuyCashRequest): Promise<BuyCashCheck> => {
    if (isWeb) return fetchApi<BuyCashCheck>(`/accounts/${accountId}/cash/check-buy`, { method: 'POST', body: JSON.stringify(req) });
    return (await WailsApp.CheckBuyCash(accountId, req as unknown as Parameters<typeof WailsApp.CheckBuyCash>[1])) as unknown as BuyCashCheck;
  },

  CreateCashExchange: async (accountId: number, req: CashExchangeRequest): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/accounts/${accountId}/cash/exchange`, { method: 'POST', body: JSON.stringify(req) });
      return;
    }
    await WailsApp.CreateCashExchange(accountId, req as unknown as Parameters<typeof WailsApp.CreateCashExchange>[1]);
  },

  ReconcileCash: async (accountId: number, req: CashReconcileRequest): Promise<{ entry: unknown | null }> => {
    if (isWeb) return fetchApi<{ entry: unknown | null }>(`/accounts/${accountId}/cash/reconcile`, { method: 'POST', body: JSON.stringify(req) });
    return (await WailsApp.ReconcileCash(accountId, req as unknown as Parameters<typeof WailsApp.ReconcileCash>[1])) as { entry: unknown | null };
  },

  DeleteCashEntry: async (id: number): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/cash-entries/${id}`, { method: 'DELETE' });
      return;
    }
    return WailsApp.DeleteCashEntry(id);
  },
  // ==========================================
  // 배당 점수 · 월별 순위
  // ==========================================
  GetDividendScore: async (month = ''): Promise<DivScoreRanking> => {
    if (isWeb) return fetchApi<DivScoreRanking>(`/dividend-score${month ? `?month=${encodeURIComponent(month)}` : ''}`);
    return (await WailsApp.GetDividendScore(month)) as unknown as DivScoreRanking;
  },

  GetDividendScoreDetail: async (assetId: number): Promise<DivScoreDetail> => {
    if (isWeb) return fetchApi<DivScoreDetail>(`/dividend-score/assets/${assetId}`);
    return (await WailsApp.GetDividendScoreDetail(assetId)) as unknown as DivScoreDetail;
  },

  RecomputeDividendScore: async (month: string): Promise<void> => {
    if (isWeb) {
      await fetchApi(`/dividend-score/recompute`, { method: 'POST', body: JSON.stringify({ month }) });
      return;
    }
    await WailsApp.RecomputeDividendScore(month);
  },

  GetDividendScoreSettings: async (): Promise<DivScoreWeights> => {
    if (isWeb) return fetchApi<DivScoreWeights>('/dividend-score/settings');
    return (await WailsApp.GetDividendScoreSettings()) as unknown as DivScoreWeights;
  },

  UpdateDividendScoreSettings: async (w: DivScoreWeights): Promise<DivScoreWeights> => {
    if (isWeb) return fetchApi<DivScoreWeights>('/dividend-score/settings', { method: 'PUT', body: JSON.stringify(w) });
    return (await WailsApp.UpdateDividendScoreSettings(w as unknown as Parameters<typeof WailsApp.UpdateDividendScoreSettings>[0])) as unknown as DivScoreWeights;
  },
};
