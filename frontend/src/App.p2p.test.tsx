import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as playersApi from './api/players';
import App from './App';

const mocks = vi.hoisted(() => ({
  useAuth: vi.fn(),
}));

vi.mock('./context/AuthContext', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./context/AuthContext')>();
  return { ...actual, useAuth: mocks.useAuth };
});

vi.mock('./components/PlayerTrade/PlayerTrade', () => ({
  PlayerTrade: () => <div data-testid="trade-widget" />,
}));

vi.mock('./pages/P2PSessionPage/P2PSessionPage', () => ({
  P2PSessionPage: ({ token }: { token: string }) => (
    <div data-testid="p2p-session-page">Sesión P2P {token}</div>
  ),
}));

const anonymousAuth = {
  user: null,
  token: null,
  isAuthenticated: false,
  login: vi.fn(),
  registerAndLogin: vi.fn(),
  logout: vi.fn().mockResolvedValue(undefined),
};

afterEach(() => {
  cleanup();
  window.history.replaceState({}, '', '/');
});

describe('App P2P routing', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    mocks.useAuth.mockReturnValue(anonymousAuth);
    vi.spyOn(playersApi, 'getPlayersRanking').mockResolvedValue({
      items: [],
      offset: 0,
      limit: 25,
      total: 0,
    });
    vi.spyOn(playersApi, 'getPlayerStatistics').mockResolvedValue([]);
    vi.spyOn(playersApi, 'getPlayerScores').mockResolvedValue([]);
    vi.spyOn(playersApi, 'getPlayerQuotes').mockResolvedValue([]);
    vi.spyOn(playersApi, 'getPlayerScore').mockRejectedValue(new Error('not found'));
    window.history.replaceState({}, '', '/');
  });

  it('renders the P2P session page when the URL carries a token', async () => {
    const token = '11111111-1111-4111-8111-111111111111';
    window.history.replaceState({}, '', `/?token=${token}`);

    render(<App />);

    expect(await screen.findByTestId('p2p-session-page')).toBeDefined();
    expect(screen.getByText(`Sesión P2P ${token}`)).toBeDefined();
    expect(screen.queryByText('Catálogo de Jugadores de Fútbol Europeo')).toBeNull();
  });

  it('renders the catalog when the URL has no token', async () => {
    render(<App />);

    expect(screen.getByText('NoSePudo Market')).toBeDefined();
    await waitFor(() => {
      expect(screen.getByText('Catálogo de Jugadores de Fútbol Europeo')).toBeDefined();
    });
    expect(screen.queryByTestId('p2p-session-page')).toBeNull();
  });
});
