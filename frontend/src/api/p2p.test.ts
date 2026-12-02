import { beforeEach, describe, expect, it, vi } from 'vitest';
import client from './client';
import {
  acceptP2PSession,
  cancelP2PSession,
  createP2PSession,
  getP2PSession,
  P2PSessionDTO,
  P2PTradeResponseDTO,
} from './p2p';

const session: P2PSessionDTO = {
  id: 10,
  token: 'token-p2p',
  sessionUrl: 'http://localhost:5180/?token=token-p2p',
  seller: { id: 1, email: 'vendedor@test.com' },
  buyer: null,
  player: { id: 7, name: 'Jugador Prueba', clubName: 'Club Prueba' },
  quantity: 3,
  pricePerToken: '2.5000',
  totalAmount: '7.5000',
  status: 'PENDING',
  createdAt: '2026-11-16T12:00:00Z',
  expiresAt: '2026-11-16T12:05:00Z',
  completedAt: null,
};

const trade: P2PTradeResponseDTO = {
  tradeId: 55,
  sessionToken: 'token-p2p',
  buyerId: 2,
  sellerId: 1,
  playerId: 7,
  quantity: 3,
  pricePerToken: '2.5000',
  totalAmount: '7.5000',
  executedAt: '2026-11-16T12:01:00Z',
};

describe('p2p API', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('createP2PSession posts the request body to /p2p/sessions', async () => {
    const post = vi.spyOn(client, 'post').mockResolvedValueOnce({ data: session });

    const payload = { playerId: 7, quantity: 3, pricePerToken: '2.5' };
    const result = await createP2PSession(payload);

    expect(post).toHaveBeenCalledWith('/p2p/sessions', payload);
    expect(result).toEqual(session);
  });

  it('getP2PSession fetches /p2p/sessions/<token>', async () => {
    const get = vi.spyOn(client, 'get').mockResolvedValueOnce({ data: session });

    const result = await getP2PSession('token-p2p');

    expect(get).toHaveBeenCalledWith('/p2p/sessions/token-p2p');
    expect(result).toEqual(session);
  });

  it('acceptP2PSession posts an empty body to /p2p/sessions/<token>/accept', async () => {
    const post = vi.spyOn(client, 'post').mockResolvedValueOnce({ data: trade });

    const result = await acceptP2PSession('token-p2p');

    expect(post).toHaveBeenCalledWith('/p2p/sessions/token-p2p/accept', {});
    expect(result).toEqual(trade);
  });

  it('cancelP2PSession posts an empty body to /p2p/sessions/<token>/cancel', async () => {
    const post = vi.spyOn(client, 'post').mockResolvedValueOnce({ data: undefined });

    await cancelP2PSession('token-p2p');

    expect(post).toHaveBeenCalledWith('/p2p/sessions/token-p2p/cancel', {});
  });

  it('propagates a create rejection', async () => {
    vi.spyOn(client, 'post').mockRejectedValueOnce(new Error('create failed'));

    await expect(
      createP2PSession({ playerId: 7, quantity: 3, pricePerToken: '2.5' })
    ).rejects.toThrow('create failed');
  });

  it('propagates a get rejection', async () => {
    vi.spyOn(client, 'get').mockRejectedValueOnce(new Error('get failed'));

    await expect(getP2PSession('token-p2p')).rejects.toThrow('get failed');
  });

  it('propagates an accept rejection', async () => {
    vi.spyOn(client, 'post').mockRejectedValueOnce(new Error('accept failed'));

    await expect(acceptP2PSession('token-p2p')).rejects.toThrow('accept failed');
  });

  it('propagates a cancel rejection', async () => {
    vi.spyOn(client, 'post').mockRejectedValueOnce(new Error('cancel failed'));

    await expect(cancelP2PSession('token-p2p')).rejects.toThrow('cancel failed');
  });
});
