import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { cleanup, render, screen, fireEvent, waitFor } from '@testing-library/react';
import { PlayerTrade } from './PlayerTrade';
import * as AuthContextModule from '../../context/AuthContext';
import * as ordersApi from '../../api/orders';
import * as portfolioApi from '../../api/portfolio';

type OrderResponse = Awaited<ReturnType<typeof ordersApi.placeBuyOrder>>;

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function mockAuth(authenticated = true) {
  vi.spyOn(AuthContextModule, 'useAuth').mockReturnValue({
    user: authenticated ? { id: 1, email: 'tester@example.com' } : null,
    token: authenticated ? 'un-token' : null,
    isAuthenticated: authenticated,
    login: vi.fn(),
    registerAndLogin: vi.fn(),
    logout: vi.fn(),
  });
}

function aPortfolio(
  overrides: Partial<portfolioApi.PortfolioResponseDTO> = {},
  position: Partial<portfolioApi.PortfolioPositionDTO> | null = null
): portfolioApi.PortfolioResponseDTO {
  return {
    userId: 1,
    availableCash: 1000,
    reservedCash: 0,
    tokensValuation: 0,
    totalValue: 1000,
    unrealizedResult: 0,
    positions: position
      ? [
          {
            playerId: 7,
            playerName: 'Jugador',
            clubName: 'Club',
            position: 'Delantero',
            quantity: 10,
            averagePrice: 1,
            currentPrice: 1,
            currentValuation: 10,
            unrealizedResult: 0,
            ...position,
          },
        ]
      : [],
    ...overrides,
  };
}

function anOrder(overrides: Partial<ordersApi.OpenOrderDTO> = {}): ordersApi.OpenOrderDTO {
  return {
    id: 1,
    side: 'BUY',
    playerId: 7,
    price: '1.5000',
    quantity: 5,
    executedQuantity: 0,
    remainingQuantity: 5,
    timeInForce: 'GTC',
    status: 'PENDING',
    createdAt: '2026-11-20T15:00:00Z',
    ...overrides,
  };
}

function anOrderResponse(overrides: Partial<OrderResponse> = {}): OrderResponse {
  return {
    id: 1,
    side: 'BUY',
    playerId: 7,
    price: '1.0000',
    quantity: 1,
    executedQuantity: 1,
    remainingQuantity: 0,
    timeInForce: 'FOK',
    status: 'FILLED',
    createdAt: '2026-11-20T15:00:00Z',
    ...overrides,
  };
}

function renderTrade(props: {
  onOpenAuth?: (tab?: 'login' | 'register') => void;
  onTradeExecuted?: () => void;
} = {}) {
  return render(<PlayerTrade playerId={7} playerName="Jugador" {...props} />);
}

function quantityInput(): HTMLInputElement {
  return screen.getByLabelText(/cantidad de tokens/i) as HTMLInputElement;
}

function priceInput(): HTMLInputElement {
  return screen.getByLabelText(/precio límite \(en créditos\)/i) as HTMLInputElement;
}

describe('PlayerTrade', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    cleanup();
  });

  afterEach(cleanup);

  it('shows the login prompt and forwards the auth callbacks when unauthenticated', () => {
    mockAuth(false);
    const portfolioSpy = vi.spyOn(portfolioApi, 'getUserPortfolio');
    const onOpenAuth = vi.fn();

    renderTrade({ onOpenAuth });

    expect(screen.getByText(/iniciá sesión o registrate/i)).toBeDefined();
    expect(screen.getByText('Jugador')).toBeDefined();

    fireEvent.click(screen.getByRole('button', { name: 'Iniciar Sesión / Registrarse' }));
    expect(onOpenAuth).toHaveBeenLastCalledWith('login');

    fireEvent.click(screen.getByRole('button', { name: 'Crear Cuenta (1,000 CR)' }));
    expect(onOpenAuth).toHaveBeenLastCalledWith('register');

    expect(portfolioSpy).not.toHaveBeenCalled();
  });

  it('hides the auth buttons when no callback is provided', () => {
    mockAuth(false);

    renderTrade();

    expect(screen.getByText(/iniciá sesión o registrate/i)).toBeDefined();
    expect(screen.queryByRole('button', { name: 'Iniciar Sesión / Registrarse' })).toBeNull();
  });

  it('shows the cash, the tokens and the reserved breakdown from the portfolio', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 500 }, { quantity: 10, availableQuantity: 7, reservedQuantity: 3, currentPrice: 2.5 })
    );

    renderTrade();

    await screen.findByText('500 Créditos');

    const tokens = screen.getByText(/tokens en cartera/i).parentElement;
    expect(tokens?.textContent).toContain('10');
    expect(tokens?.textContent).toContain('(7 disp. / 3 en orden)');

    const quote = screen.getByText('Cotización oficial:').parentElement;
    expect(quote?.textContent).toContain('2,5 Créditos');
  });

  it('falls back to a zero balance and the unit quote when the portfolio fails', async () => {
    mockAuth();
    const portfolioSpy = vi
      .spyOn(portfolioApi, 'getUserPortfolio')
      .mockRejectedValue(new Error('sin conexión'));

    renderTrade();

    await waitFor(() => expect(portfolioSpy).toHaveBeenCalledTimes(1));

    const cash = screen.getByText(/saldo disponible/i).parentElement;
    expect(cash?.textContent).toContain('0 Créditos');

    const tokens = screen.getByText(/tokens en cartera/i).parentElement;
    expect(tokens?.textContent).toContain('0');

    const quote = screen.getByText('Cotización oficial:').parentElement;
    expect(quote?.textContent).toContain('1 Créditos');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('resets the quantity and clears the feedback when switching tabs', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 500 }, { quantity: 10, availableQuantity: 7, reservedQuantity: 3, currentPrice: 2.5 })
    );
    const buySpy = vi.spyOn(ordersApi, 'placeBuyOrder');

    renderTrade();

    await screen.findByText('500 Créditos');

    fireEvent.change(quantityInput(), { target: { value: '0' } });
    fireEvent.click(screen.getByRole('button', { name: /^Comprar \d+ tokens?/ }));

    expect(screen.getByRole('alert').textContent).toContain('La cantidad de tokens debe ser mayor a 0.');
    expect(quantityInput().value).toBe('0');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));

    expect(quantityInput().value).toBe('1');
    expect(screen.queryByRole('alert')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Comprar' }));

    expect(quantityInput().value).toBe('1');
    expect(buySpy).not.toHaveBeenCalled();
  });

  it('ignores non-numeric quantities, accepts empty input and clamps to the buy cap', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.change(quantityInput(), { target: { value: 'abc' } });
    expect(quantityInput().value).toBe('1');

    fireEvent.change(quantityInput(), { target: { value: '12a' } });
    expect(quantityInput().value).toBe('1');

    fireEvent.change(quantityInput(), { target: { value: '' } });
    expect(quantityInput().value).toBe('');

    fireEvent.change(quantityInput(), { target: { value: '150' } });
    expect(quantityInput().value).toBe('100');
  });

  it('fills the quantity from the max buttons of both sides', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 100 }, { quantity: 10, availableQuantity: 7, reservedQuantity: 3, currentPrice: 2.5 })
    );

    renderTrade();

    await screen.findByText('100 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Máx (40)' }));
    expect(quantityInput().value).toBe('40');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.click(screen.getByRole('button', { name: 'Máx (7)' }));
    expect(quantityInput().value).toBe('7');
  });

  it('normalizes commas, caps the limit price at four decimals and accepts an empty value', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByLabelText(/precio límite \(gtc\)/i));
    expect(priceInput().value).toBe('1.0000');

    fireEvent.change(priceInput(), { target: { value: '1,5' } });
    expect(priceInput().value).toBe('1.5');

    fireEvent.change(priceInput(), { target: { value: '1.23456' } });
    expect(priceInput().value).toBe('1.5');

    fireEvent.change(priceInput(), { target: { value: '0.1234' } });
    expect(priceInput().value).toBe('0.1234');

    fireEvent.change(priceInput(), { target: { value: '' } });
    expect(priceInput().value).toBe('');
  });

  it('rejects a quantity above the player supply', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 150, availableQuantity: 150, reservedQuantity: 0, currentPrice: 1 })
    );
    const sellSpy = vi.spyOn(ordersApi, 'placeSellOrder');

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.change(quantityInput(), { target: { value: '150' } });
    fireEvent.click(screen.getByRole('button', { name: /^Vender \d+ tokens?/ }));

    expect(screen.getByRole('alert').textContent).toContain('suministro total emitido');
    expect(sellSpy).not.toHaveBeenCalled();
  });

  it('rejects a buy above the available cash', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 10 }, { quantity: 10, availableQuantity: 10, reservedQuantity: 0, currentPrice: 2.5 })
    );
    const buySpy = vi.spyOn(ordersApi, 'placeBuyOrder');

    renderTrade();

    await screen.findByText('10 Créditos');

    fireEvent.change(quantityInput(), { target: { value: '5' } });
    fireEvent.click(screen.getByRole('button', { name: /^Comprar \d+ tokens?/ }));

    const alert = screen.getByRole('alert').textContent;
    expect(alert).toContain('Saldo insuficiente');
    expect(alert).toContain('10 Créditos');
    expect(alert).toContain('12,5 Créditos');
    expect(buySpy).not.toHaveBeenCalled();
  });

  it('rejects a limit order with an empty price', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    const buySpy = vi.spyOn(ordersApi, 'placeBuyOrder');

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByLabelText(/precio límite \(gtc\)/i));
    fireEvent.change(priceInput(), { target: { value: '' } });
    fireEvent.submit(quantityInput().closest('form') as HTMLFormElement);

    expect(screen.getByRole('alert').textContent).toContain('El precio límite debe ser mayor a 0.');
    expect(buySpy).not.toHaveBeenCalled();
  });

  it('sends a market buy as FOK without a price', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    const buySpy = vi.spyOn(ordersApi, 'placeBuyOrder').mockResolvedValue(anOrderResponse());

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    await waitFor(() => {
      expect(buySpy).toHaveBeenCalledWith({ playerId: 7, quantity: 1, timeInForce: 'FOK' });
    });
  });

  it('sends a limit buy as GTC with a four-decimal price', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    const buySpy = vi
      .spyOn(ordersApi, 'placeBuyOrder')
      .mockResolvedValue(anOrderResponse({ status: 'PENDING', executedQuantity: 0, remainingQuantity: 1 }));

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByLabelText(/precio límite \(gtc\)/i));
    fireEvent.change(priceInput(), { target: { value: '1,5' } });
    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    await waitFor(() => {
      expect(buySpy).toHaveBeenCalledWith({
        playerId: 7,
        quantity: 1,
        price: '1.5000',
        timeInForce: 'GTC',
      });
    });
  });

  it('sends a limit sell as GTC with a four-decimal price', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 10, availableQuantity: 10, reservedQuantity: 0, currentPrice: 2.5 })
    );
    const sellSpy = vi
      .spyOn(ordersApi, 'placeSellOrder')
      .mockResolvedValue(anOrderResponse({ side: 'SELL', status: 'PENDING', executedQuantity: 0, remainingQuantity: 1 }));

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.click(screen.getByLabelText(/precio límite \(gtc\)/i));
    fireEvent.change(priceInput(), { target: { value: '2.3456' } });
    fireEvent.click(screen.getByRole('button', { name: 'Vender 1 token' }));

    await waitFor(() => {
      expect(sellSpy).toHaveBeenCalledWith({
        playerId: 7,
        quantity: 1,
        price: '2.3456',
        timeInForce: 'GTC',
      });
    });
  });

  it('reports a filled buy, resets the form, reloads the portfolio and notifies the trade', async () => {
    mockAuth();
    const portfolioSpy = vi
      .spyOn(portfolioApi, 'getUserPortfolio')
      .mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockResolvedValue(anOrderResponse());
    const bookSpy = vi.spyOn(ordersApi, 'getOpenOrders');
    const onTradeExecuted = vi.fn();

    renderTrade({ onTradeExecuted });

    await screen.findByText('1000 Créditos');

    fireEvent.change(quantityInput(), { target: { value: '5' } });
    fireEvent.click(screen.getByRole('button', { name: 'Comprar 5 tokens' }));

    await screen.findByText('¡Compra exitosa! Compraste 1 token de Jugador.');

    expect(quantityInput().value).toBe('1');
    expect(portfolioSpy).toHaveBeenCalledTimes(2);
    expect(onTradeExecuted).toHaveBeenCalledTimes(1);
    expect(bookSpy).not.toHaveBeenCalled();
  });

  it('reports a partially filled buy with the resting quantity', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockResolvedValue(
      anOrderResponse({ status: 'PARTIALLY_FILLED', quantity: 10, executedQuantity: 4, remainingQuantity: 6 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.change(quantityInput(), { target: { value: '10' } });
    fireEvent.click(screen.getByRole('button', { name: 'Comprar 10 tokens' }));

    const feedback = await screen.findByText(
      'Compra parcial: Compraste 4 de 10 tokens. Los 6 restantes quedaron esperando en el mercado.'
    );
    expect(feedback).toBeDefined();
  });

  it('reports a pending buy order', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockResolvedValue(
      anOrderResponse({ status: 'PENDING', executedQuantity: 0, remainingQuantity: 1 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    expect(await screen.findByText(/tu orden límite fue publicada con éxito/i)).toBeDefined();
  });

  it('reports an unexpected buy status with the generic message', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockResolvedValue(
      anOrderResponse({ status: 'CANCELLED', executedQuantity: 0, remainingQuantity: 1 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    expect(await screen.findByText('Orden procesada correctamente.')).toBeDefined();
  });

  it('reports a filled sell', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 10, availableQuantity: 10, reservedQuantity: 0, currentPrice: 2.5 })
    );
    vi.spyOn(ordersApi, 'placeSellOrder').mockResolvedValue(
      anOrderResponse({ side: 'SELL', executedQuantity: 1, quantity: 1 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.click(screen.getByRole('button', { name: 'Vender 1 token' }));

    expect(await screen.findByText('¡Venta exitosa! Vendiste 1 token de Jugador.')).toBeDefined();
  });

  it('reports a partially filled sell with the published quantity', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 10, availableQuantity: 10, reservedQuantity: 0, currentPrice: 2.5 })
    );
    vi.spyOn(ordersApi, 'placeSellOrder').mockResolvedValue(
      anOrderResponse({ side: 'SELL', status: 'PARTIALLY_FILLED', quantity: 4, executedQuantity: 2, remainingQuantity: 2 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.change(quantityInput(), { target: { value: '4' } });
    fireEvent.click(screen.getByRole('button', { name: 'Vender 4 tokens' }));

    const feedback = await screen.findByText(
      'Venta parcial: Vendiste 2 de 4 tokens. Los 2 restantes quedaron publicados en el mercado.'
    );
    expect(feedback).toBeDefined();
  });

  it('reports a pending sell order', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 10, availableQuantity: 10, reservedQuantity: 0, currentPrice: 2.5 })
    );
    vi.spyOn(ordersApi, 'placeSellOrder').mockResolvedValue(
      anOrderResponse({ side: 'SELL', status: 'PENDING', executedQuantity: 0, remainingQuantity: 1 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.click(screen.getByRole('button', { name: 'Vender 1 token' }));

    expect(await screen.findByText(/tu orden de venta fue publicada con éxito/i)).toBeDefined();
  });

  it('reports an unexpected sell status with the generic sell message', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 10, availableQuantity: 10, reservedQuantity: 0, currentPrice: 2.5 })
    );
    vi.spyOn(ordersApi, 'placeSellOrder').mockResolvedValue(
      anOrderResponse({ side: 'SELL', status: 'CANCELLED', executedQuantity: 0, remainingQuantity: 1 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.click(screen.getByRole('button', { name: 'Vender 1 token' }));

    expect(await screen.findByText('Orden de venta procesada correctamente.')).toBeDefined();
  });

  it('opens auth and explains an expired session on 401', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockRejectedValue({ response: { status: 401, data: {} } });
    const onOpenAuth = vi.fn();

    renderTrade({ onOpenAuth });

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    await screen.findByText('Tu sesión ha expirado. Por favor volvé a iniciar sesión.');
    expect(onOpenAuth).toHaveBeenCalledTimes(1);
  });

  it('explains a 409 with the side-specific message', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 10, availableQuantity: 10, reservedQuantity: 0, currentPrice: 2.5 })
    );
    vi.spyOn(ordersApi, 'placeBuyOrder').mockRejectedValue({ response: { status: 409, data: {} } });
    vi.spyOn(ordersApi, 'placeSellOrder').mockRejectedValue({ response: { status: 409, data: {} } });

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    expect(await screen.findByText(/no hay órdenes de venta en este momento/i)).toBeDefined();

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.click(screen.getByRole('button', { name: 'Vender 1 token' }));

    expect(await screen.findByText(/no hay órdenes de compra en este momento/i)).toBeDefined();
  });

  it('shows the API error message', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockRejectedValue({
      response: { status: 422, data: { error: 'Saldo insuficiente para operar' } },
    });

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    expect(await screen.findByText('Saldo insuficiente para operar')).toBeDefined();
  });

  it('shows the generic message for an error response without details', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockRejectedValue({ response: { status: 500, data: {} } });

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    expect(await screen.findByText('Error al enviar la orden al mercado.')).toBeDefined();
  });

  it('shows the connection message when the request never reached the server', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockRejectedValue(new Error('network down'));

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    expect(await screen.findByText('Error de conexión con el servidor.')).toBeDefined();
  });

  it('toggles the order book, shows its loading state and lists both sides', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    const request = deferred<ordersApi.OpenOrderDTO[]>();
    const bookSpy = vi.spyOn(ordersApi, 'getOpenOrders').mockReturnValue(request.promise);

    renderTrade();

    await screen.findByText('1000 Créditos');

    expect(screen.queryByText(/cola de órdenes del mercado/i)).toBeDefined();

    fireEvent.click(screen.getByRole('button', { name: /cola de órdenes del mercado/i }));

    expect(screen.getByText('Cargando cola de órdenes...')).toBeDefined();
    expect(bookSpy).toHaveBeenCalledWith(7, true);

    request.resolve([
      anOrder({ id: 1, side: 'BUY', userId: 2, price: '1.5000', remainingQuantity: 5 }),
      anOrder({ id: 2, side: 'BUY', userId: 1, price: '2.0000', remainingQuantity: 3 }),
      anOrder({ id: 3, side: 'SELL', userId: 3, price: '2.2500', remainingQuantity: 4 }),
    ]);

    await screen.findByText('Compras (2)');
    expect(screen.getByText('Ventas (1)')).toBeDefined();
    expect(screen.getAllByText('Tu orden')).toHaveLength(1);

    const ownRow = screen.getByText('Tu orden').closest('li');
    expect(ownRow?.className).toContain('player-trade__book-item--mine');
    expect(ownRow?.textContent).toContain('2 cr. × 3');

    fireEvent.click(screen.getByRole('button', { name: /cola de órdenes del mercado/i }));

    expect(screen.queryByText('Compras (2)')).toBeNull();
  });

  it('shows the empty book when there are no orders', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'getOpenOrders').mockResolvedValue([]);

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: /cola de órdenes del mercado/i }));

    await screen.findByText('Sin órdenes de compra');
    expect(screen.getByText('Sin órdenes de venta')).toBeDefined();
    expect(screen.getByText('Compras (0)')).toBeDefined();
    expect(screen.getByText('Ventas (0)')).toBeDefined();
  });

  it('shows the empty book when loading the orders fails', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'getOpenOrders').mockRejectedValue(new Error('sin conexión'));

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: /cola de órdenes del mercado/i }));

    await screen.findByText('Sin órdenes de compra');
    expect(screen.getByText('Sin órdenes de venta')).toBeDefined();
  });

  it('reloads a visible order book after a trade', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));
    vi.spyOn(ordersApi, 'placeBuyOrder').mockResolvedValue(anOrderResponse());
    const bookSpy = vi.spyOn(ordersApi, 'getOpenOrders').mockResolvedValue([]);

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: /cola de órdenes del mercado/i }));
    await screen.findByText('Sin órdenes de compra');

    const beforeTrade = bookSpy.mock.calls.length;

    fireEvent.click(screen.getByRole('button', { name: 'Comprar 1 token' }));

    await screen.findByText('¡Compra exitosa! Compraste 1 token de Jugador.');

    expect(bookSpy.mock.calls.length).toBeGreaterThan(beforeTrade);
  });

  it('disables the sell action and shows the reserved label when every token is reserved', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 5, availableQuantity: 0, reservedQuantity: 5, currentPrice: 2.5 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));

    const button = screen.getByRole('button', { name: 'Tokens en órdenes abiertas' }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    expect(quantityInput().value).toBe('0');
    expect(screen.getByText(/podés vender hasta 0 tokens \(5 reservados en órdenes abiertas\)/i)).toBeDefined();
  });

  it('disables the sell action and explains that there are no tokens', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(aPortfolio({ availableCash: 1000 }));

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));

    const button = screen.getByRole('button', { name: 'No poseés tokens para vender' }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    expect(screen.getByText(/podés vender hasta 0 tokens/i)).toBeDefined();
  });

  it('enables the sell action and counts the chosen quantity when tokens are available', async () => {
    mockAuth();
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockResolvedValue(
      aPortfolio({ availableCash: 1000 }, { quantity: 10, availableQuantity: 7, reservedQuantity: 3, currentPrice: 2.5 })
    );

    renderTrade();

    await screen.findByText('1000 Créditos');

    fireEvent.click(screen.getByRole('button', { name: 'Vender' }));
    fireEvent.change(quantityInput(), { target: { value: '3' } });

    const button = screen.getByRole('button', { name: 'Vender 3 tokens' }) as HTMLButtonElement;
    expect(button.disabled).toBe(false);
  });
});
