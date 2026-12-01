import client from './client';

export interface PlayerDetailDTO {
  id: number;
  externalId: number;
  name: string;
  club: string;
  league: string;
  leagueCode: string;
  position: string;
  dateOfBirth: string | null;
  nationality: string | null;
  shirtNumber: number | null;
  price: string | null;
  active: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface PlayerStatisticsDTO {
  createdAt: string;
  goals: number;
  assists: number;
  shots: number;
  keyPasses: number;
  dribbles: number;
  tackles: number;
  interceptions: number;
  fouls: number;
  clears: number;
  blocks: number;
  wasDribbled: number;
  rating: number;
}

export interface PlayerFilterParams {
  page?: number;
  limit?: number;
  league?: string;
  club?: string;
  position?: string;
  search?: string;
  includeInactive?: boolean;
}

export type RankingSort = 'name' | 'score_asc' | 'score_desc';

export interface PlayerScoreDTO {
  computedAt: string;
  strategyId: number;
  strategyName: string;
  rawScore: number;
  percentile: number;
  score: number;
  leagueCoefficient: number;
  playerId: number;
}

export interface PlayerRankingItemDTO {
  id: number;
  name: string;
  club: string;
  league: string;
  position: string;
  score: number | null;
  price: string | null;
}

export interface PlayerRankingPageDTO {
  items: PlayerRankingItemDTO[];
  offset: number;
  limit: number;
  total: number;
}

export interface PlayerQuoteDTO {
  playerId: number;
  createdAt: string;
  strategy: string;
  strategyVersion: string;
  price: string;
}

export interface PlayerPriceDTO {
  playerId: number;
  computedAt: string;
  strategyName: string;
  price: string;
  score: number;
  leagueCoefficient: number;
}

interface PlayerRankingParams {
  offset?: number;
  limit?: number;
  sort?: RankingSort;
  league?: string;
  club?: string;
  position?: string;
  search?: string;
  includeInactive?: boolean;
}

// Private helper method per Constitution Principle VI
const get = async <T>(url: string, params?: Record<string, unknown>): Promise<T> => {
  const response = await client.get<T>(url, { params });
  return response.data;
};

const playerPath = (id: number, suffix = ''): string => {
  const playerId = Number(id);
  if (!Number.isSafeInteger(playerId) || playerId < 1) {
    throw new Error('Invalid player id');
  }
  return `/players/${playerId}${suffix}`;
};

export const getPlayerById = async (id: number): Promise<PlayerDetailDTO> => {
  return get<PlayerDetailDTO>(playerPath(id));
};

export const getPlayerStatistics = async (id: number): Promise<PlayerStatisticsDTO[]> => {
  return get<PlayerStatisticsDTO[]>(playerPath(id, '/statistics'));
};

export const getPlayerScore = async (id: number): Promise<PlayerScoreDTO> => {
  return get<PlayerScoreDTO>(playerPath(id, '/score'));
};

export const getPlayerScores = async (id: number): Promise<PlayerScoreDTO[]> => {
  return get<PlayerScoreDTO[]>(playerPath(id, '/scores'));
};

export const getPlayersRanking = async (params?: PlayerRankingParams): Promise<PlayerRankingPageDTO> => {
  return get<PlayerRankingPageDTO>('/players/ranking', params as Record<string, unknown>);
};

export const getPlayerQuotes = async (id: number): Promise<PlayerQuoteDTO[]> => {
  return get<PlayerQuoteDTO[]>(playerPath(id, '/quotes'));
};

export const getPlayerPrice = async (id: number, date?: string): Promise<PlayerPriceDTO> => {
  return get<PlayerPriceDTO>(playerPath(id, '/price'), date ? { date } : undefined);
};
