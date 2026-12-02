import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { P2PSessionPage } from './P2PSessionPage';
import * as p2pApi from '../../api/p2p';

const TOKEN = 'token-p2p';
const SELLER = { id: 1, email: 'vendedor@test.com' };
const BUYER = { id: 2, email: 'comprador@test.com' };

const mocks = vi.hoisted(() => ({ useAuth: vi.fn() }));

vi.mock('../../context/AuthContext', () => ({
  useAuth: mocks.useAuth,
}));

const authenticatedAs = (id: number, email: string) => ({
  user: { id, email },
  token: 'jwt-token',
  isAuthenticated: true,
  login: vi.fn(),
  registerAndLogin: vi.fn(),
  logout: vi.fn().mockResolvedValue(undefined),
});

const anonymous = {
  user: null,
  token: null,
  isAuthenticated: false,
  login: vi.fn(),
  registerAndLogin: vi.fn(),
  logout: vi.fn().mockResolvedValue(undefined),
};

const buildSession = (
  overrides: Partial<p2pApi.P2PSessionDTO> = {}
): p2pApi.P2PSessionDTO => ({
  id: 10,
  token: TOKEN,
  sessionUrl: `http://localhost:5180/?token=${TOKEN}`,
  seller: SELLER,
  buyer: null,
  player: { id: 7, name: 'Jugador Prueba', clubName: 'Club Prueba' },
  quantity: 3,
  pricePerToken: '2.5000',
  totalAmount: '7.5000',
  status: 'PENDING',
  createdAt: '2026-11-16T12:00:00Z',
  expiresAt: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
  completedAt: null,
  ...overrides,
});

const buildTrade = (): p2pApi.P2PTradeResponseDTO => ({
  tradeId: 55,
  sessionToken: TOKEN,
  buyerId: BUYER.id,
  sellerId: SELLER.id,
  playerId: 7,
  quantity: 3,
  pricePerToken: '2.5000',
  totalAmount: '7.5000',
  executedAt: '2026-11-16T12:01:00Z',
});

const renderPage = (onGoToPortfolio?: () => void) => {
  const onBack = vi.fn();
  const onOpenAuth = vi.fn();
  const utils = render(
    <P2PSessionPage
      token={TOKEN}
      onBack={onBack}
      onOpenAuth={onOpenAuth}
      onGoToPortfolio={onGoToPortfolio}
    />
  );
  return { ...utils, onBack, onOpenAuth };
};

const flushAsync = async () => {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
};

const deferred = <T,>() => {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
};

beforeEach(() => {
  vi.restoreAllMocks();
  cleanup();
  mocks.useAuth.mockReturnValue(authenticatedAs(BUYER.id, BUYER.email));
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('P2PSessionPage', () => {
  it('shows a login prompt for anonymous visitors without loading the session', () => {
    mocks.useAuth.mockReturnValue(anonymous);
    const get = vi.spyOn(p2pApi, 'getP2PSession');
    const { onBack, onOpenAuth } = renderPage();

    expect(screen.getByText('Oferta Directa P2P')).toBeTruthy();
    expect(screen.getByText(/Debes iniciar sesión/i)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Iniciar Sesión' }));
    expect(onOpenAuth).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Ir al Inicio' }));
    expect(onBack).toHaveBeenCalledTimes(1);

    expect(get).not.toHaveBeenCalled();
  });

  it('shows the loading message while the offer is being fetched', () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockImplementation(
      () => new Promise(() => undefined)
    );

    renderPage();

    expect(screen.getByText('Cargando detalles de la oferta...')).toBeTruthy();
  });

  it('renders the pending offer with participants, player, amounts and countdown', async () => {
    vi.useFakeTimers({ now: new Date('2026-11-16T12:00:00Z') });
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(
      buildSession({ expiresAt: '2026-11-16T12:05:00Z' })
    );

    renderPage();
    await flushAsync();

    expect(screen.getByText(SELLER.email)).toBeTruthy();
    expect(screen.getByText(BUYER.email)).toBeTruthy();
    expect(screen.getByText('Jugador Prueba (Club Prueba)')).toBeTruthy();
    expect(screen.getByText('3 tokens')).toBeTruthy();
    expect(screen.getByText('2,5 créditos')).toBeTruthy();
    expect(screen.getByText('7,5 créditos')).toBeTruthy();
    expect(screen.getByText('05:00')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Aceptar y Comprar/i })).toBeTruthy();

    act(() => {
      vi.advanceTimersByTime(1000);
    });
    expect(screen.getByText('04:59')).toBeTruthy();

    act(() => {
      vi.advanceTimersByTime(58_000);
    });
    expect(screen.getByText('04:01')).toBeTruthy();
  });

  it('shows the 404 message when the token does not exist', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockRejectedValue({ response: { status: 404 } });

    renderPage();

    expect(
      await screen.findByText('La sesión P2P no existe o el enlace es inválido.')
    ).toBeTruthy();
    expect(screen.getByText('No se pudo cargar la oferta')).toBeTruthy();
  });

  it('shows the 410 message when the offer expired', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockRejectedValue({ response: { status: 410 } });

    renderPage();

    expect(await screen.findByText('Esta oferta ya venció.')).toBeTruthy();
  });

  it('shows the API error message for a generic load failure', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockRejectedValue({
      response: { status: 500, data: { error: 'Fallo del servidor.' } },
    });

    renderPage();

    expect(await screen.findByText('Fallo del servidor.')).toBeTruthy();
  });

  it('falls back to a generic message when the load failure has no body', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockRejectedValue(new Error('network down'));

    renderPage();

    expect(await screen.findByText('Error al cargar la oferta P2P.')).toBeTruthy();
  });

  it('does not cancel the offer when the seller dismisses the confirmation', async () => {
    mocks.useAuth.mockReturnValue(authenticatedAs(SELLER.id, SELLER.email));
    const get = vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(buildSession());
    const cancel = vi.spyOn(p2pApi, 'cancelP2PSession').mockResolvedValue(undefined);
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false);

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Cancelar Mi Oferta' }));

    expect(confirmSpy).toHaveBeenCalledTimes(1);
    expect(cancel).not.toHaveBeenCalled();
    expect(get).toHaveBeenCalledTimes(1);
  });

  it('cancels and reloads when the seller confirms', async () => {
    mocks.useAuth.mockReturnValue(authenticatedAs(SELLER.id, SELLER.email));
    const get = vi
      .spyOn(p2pApi, 'getP2PSession')
      .mockResolvedValueOnce(buildSession())
      .mockResolvedValueOnce(buildSession({ status: 'CANCELLED' }));
    const cancel = vi.spyOn(p2pApi, 'cancelP2PSession').mockResolvedValue(undefined);
    vi.spyOn(window, 'confirm').mockReturnValue(true);

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Cancelar Mi Oferta' }));

    await waitFor(() => expect(cancel).toHaveBeenCalledWith(TOKEN));
    expect(await screen.findByText('Oferta Cancelada')).toBeTruthy();
    expect(get).toHaveBeenCalledTimes(2);
  });

  it('shows the cancel error message returned by the API', async () => {
    mocks.useAuth.mockReturnValue(authenticatedAs(SELLER.id, SELLER.email));
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(buildSession());
    vi.spyOn(p2pApi, 'cancelP2PSession').mockRejectedValue({
      response: { data: { error: 'No se pudo cancelar la oferta.' } },
    });
    vi.spyOn(window, 'confirm').mockReturnValue(true);

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Cancelar Mi Oferta' }));

    expect(await screen.findByText('No se pudo cancelar la oferta.')).toBeTruthy();
  });

  it('shows the trade card after a successful accept and offers the portfolio', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(buildSession());
    vi.spyOn(p2pApi, 'acceptP2PSession').mockResolvedValue(buildTrade());
    const onGoToPortfolio = vi.fn();

    const { onBack } = renderPage(onGoToPortfolio);

    fireEvent.click(await screen.findByRole('button', { name: /Aceptar y Comprar/i }));

    expect(await screen.findByText('¡Transacción Completada!')).toBeTruthy();
    expect(screen.getByText('Compra Exitosa')).toBeTruthy();
    expect(screen.getByText(/Has adquirido/i)).toBeTruthy();
    expect(screen.getByText('#55')).toBeTruthy();
    expect(screen.getByText('Ver Mi Portfolio')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Ver Mi Portfolio' }));
    expect(onGoToPortfolio).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Volver al Catálogo' }));
    expect(onBack).toHaveBeenCalledTimes(1);
  });

  it('hides the portfolio button when no callback is provided', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(buildSession());
    vi.spyOn(p2pApi, 'acceptP2PSession').mockResolvedValue(buildTrade());

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: /Aceptar y Comprar/i }));

    await screen.findByText('¡Transacción Completada!');
    expect(screen.queryByRole('button', { name: 'Ver Mi Portfolio' })).toBeNull();
  });

  it('reloads the session after an accept conflicts with another buyer', async () => {
    const get = vi
      .spyOn(p2pApi, 'getP2PSession')
      .mockResolvedValueOnce(buildSession())
      .mockResolvedValueOnce(
        buildSession({
          status: 'COMPLETED',
          buyer: BUYER,
          completedAt: '2026-11-16T12:01:00Z',
        })
      );
    vi.spyOn(p2pApi, 'acceptP2PSession').mockRejectedValue({ response: { status: 409 } });

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: /Aceptar y Comprar/i }));

    expect(await screen.findByText('Compra Completada')).toBeTruthy();
    expect(get).toHaveBeenCalledTimes(2);
  });

  it('reloads the session after an accept reports the offer expired', async () => {
    const get = vi
      .spyOn(p2pApi, 'getP2PSession')
      .mockResolvedValueOnce(buildSession())
      .mockResolvedValueOnce(buildSession({ status: 'EXPIRED' }));
    vi.spyOn(p2pApi, 'acceptP2PSession').mockRejectedValue({ response: { status: 410 } });

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: /Aceptar y Comprar/i }));

    expect(await screen.findByText('Oferta Vencida')).toBeTruthy();
    expect(get).toHaveBeenCalledTimes(2);
  });

  it('shows the API message when there are not enough credits', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(buildSession());
    vi.spyOn(p2pApi, 'acceptP2PSession').mockRejectedValue({
      response: { status: 422, data: { error: 'Saldo insuficiente.' } },
    });

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: /Aceptar y Comprar/i }));

    expect(await screen.findByText('Saldo insuficiente.')).toBeTruthy();
  });

  it('falls back to a generic message for an unexpected accept failure', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(buildSession());
    vi.spyOn(p2pApi, 'acceptP2PSession').mockRejectedValue(new Error('boom'));

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: /Aceptar y Comprar/i }));

    expect(await screen.findByText('No se pudo completar la transacción.')).toBeTruthy();
  });

  it('renders the expired view for an expired status', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(
      buildSession({ status: 'EXPIRED' })
    );

    renderPage();

    expect(await screen.findByText('Oferta Vencida')).toBeTruthy();
    expect(screen.getByText('Tiempo Agotado')).toBeTruthy();
  });

  it('switches to the expired view when the countdown reaches zero', async () => {
    vi.useFakeTimers({ now: new Date('2026-11-16T12:00:00Z') });
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(
      buildSession({ expiresAt: '2026-11-16T12:00:02Z' })
    );

    renderPage();
    await flushAsync();

    expect(screen.getByText('00:02')).toBeTruthy();
    expect(screen.queryByText('Oferta Vencida')).toBeNull();

    act(() => {
      vi.advanceTimersByTime(2000);
    });

    expect(screen.getByText('Oferta Vencida')).toBeTruthy();
  });

  it('renders the completed view for the buyer', async () => {
    mocks.useAuth.mockReturnValue(authenticatedAs(BUYER.id, BUYER.email));
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(
      buildSession({ status: 'COMPLETED', buyer: BUYER })
    );

    renderPage();

    expect(await screen.findByText('Compra Completada')).toBeTruthy();
    expect(screen.getByText(/Ya completaste esta compra/i)).toBeTruthy();
  });

  it('renders the completed view for the seller', async () => {
    mocks.useAuth.mockReturnValue(authenticatedAs(SELLER.id, SELLER.email));
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(
      buildSession({ status: 'COMPLETED', buyer: BUYER })
    );

    renderPage();

    expect(await screen.findByText('Oferta Completada')).toBeTruthy();
    expect(screen.getByText(/Tu oferta fue aceptada/i)).toBeTruthy();
  });

  it('renders the completed view for a third party', async () => {
    mocks.useAuth.mockReturnValue(authenticatedAs(3, 'tercero@test.com'));
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(
      buildSession({ status: 'COMPLETED', buyer: BUYER })
    );

    renderPage();

    expect(await screen.findByText('Oferta Ya Aceptada')).toBeTruthy();
    expect(screen.getByText(/ya fue completada por otro usuario/i)).toBeTruthy();
  });

  it('renders the cancelled view', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(
      buildSession({ status: 'CANCELLED' })
    );

    renderPage();

    expect(await screen.findByText('Oferta Cancelada')).toBeTruthy();
    expect(screen.getByText(/El vendedor ha cancelado esta oferta/i)).toBeTruthy();
  });

  it('disables the accept action while submitting', async () => {
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(buildSession());
    const pendingTrade = deferred<p2pApi.P2PTradeResponseDTO>();
    vi.spyOn(p2pApi, 'acceptP2PSession').mockReturnValue(pendingTrade.promise);

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: /Aceptar y Comprar/i }));

    const submitting = screen.getByRole('button', { name: 'Procesando...' });
    expect((submitting as HTMLButtonElement).disabled).toBe(true);
    expect(
      (screen.getByRole('button', { name: 'Rechazar y Salir' }) as HTMLButtonElement).disabled
    ).toBe(true);

    await act(async () => {
      pendingTrade.resolve(buildTrade());
      await pendingTrade.promise;
    });

    expect(screen.getByText('¡Transacción Completada!')).toBeTruthy();
  });

  it('disables the cancel action while submitting', async () => {
    mocks.useAuth.mockReturnValue(authenticatedAs(SELLER.id, SELLER.email));
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(buildSession());
    const pendingCancel = deferred<void>();
    vi.spyOn(p2pApi, 'cancelP2PSession').mockReturnValue(pendingCancel.promise);
    vi.spyOn(window, 'confirm').mockReturnValue(true);

    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Cancelar Mi Oferta' }));

    const submitting = screen.getByRole('button', { name: 'Cancelando...' });
    expect((submitting as HTMLButtonElement).disabled).toBe(true);

    await act(async () => {
      pendingCancel.resolve(undefined);
      await pendingCancel.promise;
    });
  });

  it('clears the countdown interval on unmount', async () => {
    vi.useFakeTimers({ now: new Date('2026-11-16T12:00:00Z') });
    vi.spyOn(p2pApi, 'getP2PSession').mockResolvedValue(
      buildSession({ expiresAt: '2026-11-16T12:05:00Z' })
    );

    const { unmount } = renderPage();
    await flushAsync();

    expect(vi.getTimerCount()).toBeGreaterThan(0);
    const clearSpy = vi.spyOn(window, 'clearInterval');

    unmount();

    expect(clearSpy).toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });
});
