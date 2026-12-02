import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { cleanup, render, screen, fireEvent, waitFor } from '@testing-library/react';
import { PortfolioPage } from './PortfolioPage';
import * as AuthContextModule from '../../context/AuthContext';
import * as portfolioApi from '../../api/portfolio';
import * as ordersApi from '../../api/orders';

function mockAuth() {
  vi.spyOn(AuthContextModule, 'useAuth').mockReturnValue({
    user: { id: 1, email: 'tester@example.com' },
    token: 'un-token',
    isAuthenticated: true,
    login: vi.fn(),
    registerAndLogin: vi.fn(),
    logout: vi.fn(),
  });
}

function aPortfolio(
  overrides: Partial<portfolioApi.PortfolioResponseDTO> = {}
): portfolioApi.PortfolioResponseDTO {
  return {
    userId: 1,
    availableCash: 950,
    reservedCash: 50,
    tokensValuation: 100,
    totalValue: 1100,
    unrealizedResult: 20,
    positions: [],
    ...overrides,
  };
}

function anOrder(overrides: Partial<ordersApi.OpenOrderDTO> = {}): ordersApi.OpenOrderDTO {
  return {
    id: 3,
    side: 'BUY',
    playerId: 7,
    price: '1.5000',
    quantity: 10,
    executedQuantity: 4,
    remainingQuantity: 6,
    timeInForce: 'GTC',
    status: 'PARTIALLY_FILLED',
    createdAt: '2026-11-20T15:00:00Z',
    ...overrides,
  };
}

function aTransaction(
  overrides: Partial<portfolioApi.TransactionDTO> = {}
): portfolioApi.TransactionDTO {
  return {
    id: 9,
    side: 'BUY',
    playerId: 7,
    playerName: 'Jugador',
    quantity: 2,
    price: '1.5000',
    totalAmount: '3.0000',
    executedAt: '2026-11-20T15:00:00Z',
    ...overrides,
  };
}

function aTransactionPage(
  overrides: Partial<portfolioApi.TransactionPageDTO> = {}
): portfolioApi.TransactionPageDTO {
  return {
    items: [],
    total: 0,
    page: 1,
    limit: 10,
    totalPages: 0,
    ...overrides,
  };
}

function mockData(data: {
  portfolio?: portfolioApi.PortfolioResponseDTO;
  orders?: ordersApi.OpenOrderDTO[];
  transactions?: portfolioApi.TransactionPageDTO;
} = {}) {
  const portfolioSpy = vi
    .spyOn(portfolioApi, 'getUserPortfolio')
    .mockResolvedValue(data.portfolio ?? aPortfolio());
  const ordersSpy = vi
    .spyOn(ordersApi, 'getOpenOrders')
    .mockResolvedValue(data.orders ?? []);
  const transactionsSpy = vi
    .spyOn(portfolioApi, 'getUserTransactions')
    .mockResolvedValue(data.transactions ?? aTransactionPage());

  return { portfolioSpy, ordersSpy, transactionsSpy };
}

async function renderLoaded(onSelectPlayer = vi.fn()) {
  const onBackToCatalog = vi.fn();
  const view = render(
    <PortfolioPage onSelectPlayer={onSelectPlayer} onBackToCatalog={onBackToCatalog} />
  );

  await waitFor(() => {
    expect(screen.queryByRole('status')).toBeNull();
  });

  return { ...view, onSelectPlayer, onBackToCatalog };
}

function openOrdersTab() {
  fireEvent.click(screen.getByRole('button', { name: /órdenes abiertas/i }));
}

function openTransactionsTab() {
  fireEvent.click(screen.getByRole('button', { name: 'Historial de Operaciones' }));
}

describe('PortfolioPage actions', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    cleanup();
    mockAuth();
  });

  afterEach(cleanup);

  it('shows the orders badge and the open order rows', async () => {
    mockData({
      orders: [
        anOrder({ id: 3, side: 'BUY', playerId: 7 }),
        anOrder({ id: 4, side: 'SELL', playerId: 8, price: '2.2500', timeInForce: 'FOK', status: 'PENDING' }),
      ],
    });

    await renderLoaded();
    openOrdersTab();

    expect(screen.getByRole('button', { name: /órdenes abiertas 2/i })).toBeDefined();
    expect(screen.getByText('#3')).toBeDefined();
    expect(screen.getByText('#4')).toBeDefined();
    expect(screen.getAllByText('COMPRA')).toHaveLength(1);
    expect(screen.getAllByText('VENTA')).toHaveLength(1);

    const buyRow = screen.getByText('#3').closest('tr');
    expect(buyRow?.textContent).toContain('1,5 Créditos');
    expect(buyRow?.textContent).toContain('10');
    expect(buyRow?.textContent).toContain('4');
    expect(buyRow?.textContent).toContain('6');
    expect(buyRow?.textContent).toContain('GTC');
    expect(buyRow?.textContent).toContain('Parcial');

    const sellRow = screen.getByText('#4').closest('tr');
    expect(sellRow?.textContent).toContain('2,25 Créditos');
    expect(sellRow?.textContent).toContain('FOK');
    expect(sellRow?.textContent).toContain('Abierta');
  });

  it('shows the empty orders state with a zero badge', async () => {
    mockData({ orders: [] });

    await renderLoaded();
    openOrdersTab();

    expect(screen.getByRole('button', { name: /órdenes abiertas 0/i })).toBeDefined();
    expect(screen.getByText('No tenés órdenes abiertas activas')).toBeDefined();
  });

  it('cancels an order, reports the released credits and reloads the data', async () => {
    const { ordersSpy } = mockData({ orders: [anOrder({ id: 3 })] });
    const cancelSpy = vi
      .spyOn(ordersApi, 'cancelOrder')
      .mockResolvedValue({ id: 3, status: 'CANCELLED', releasedCredits: 12.5 });

    await renderLoaded();
    openOrdersTab();

    fireEvent.click(screen.getByRole('button', { name: 'Cancelar' }));

    await screen.findByText(
      'Orden #3 cancelada exitosamente. Se liberaron 12,5 créditos al saldo disponible.'
    );

    expect(cancelSpy).toHaveBeenCalledWith(3);
    await waitFor(() => expect(ordersSpy).toHaveBeenCalledTimes(2));
  });

  it('cancels an order and reports the released tokens', async () => {
    const { ordersSpy } = mockData({ orders: [anOrder({ id: 4, side: 'SELL' })] });
    vi.spyOn(ordersApi, 'cancelOrder').mockResolvedValue({
      id: 4,
      status: 'CANCELLED',
      releasedTokens: 7,
    });

    await renderLoaded();
    openOrdersTab();

    fireEvent.click(screen.getByRole('button', { name: 'Cancelar' }));

    await screen.findByText('Orden #4 cancelada exitosamente. Se liberaron 7 tokens a la cartera.');
    expect(ordersSpy).toHaveBeenCalledTimes(2);
  });

  it('cancels an order without released balances and omits the details', async () => {
    mockData({ orders: [anOrder({ id: 5 })] });
    vi.spyOn(ordersApi, 'cancelOrder').mockResolvedValue({ id: 5, status: 'CANCELLED' });

    await renderLoaded();
    openOrdersTab();

    fireEvent.click(screen.getByRole('button', { name: 'Cancelar' }));

    expect(await screen.findByText('Orden #5 cancelada exitosamente.')).toBeDefined();
  });

  it('reports a cancellation failure without reloading the data', async () => {
    const { ordersSpy } = mockData({ orders: [anOrder({ id: 3 })] });
    vi.spyOn(ordersApi, 'cancelOrder').mockRejectedValue(new Error('conflicto'));

    await renderLoaded();
    openOrdersTab();

    fireEvent.click(screen.getByRole('button', { name: 'Cancelar' }));

    await screen.findByText('No se pudo cancelar la orden #3. Quizás ya fue ejecutada.');
    expect(ordersSpy).toHaveBeenCalledTimes(1);
  });

  it('shows the transaction rows with their side badges', async () => {
    mockData({
      transactions: aTransactionPage({
        items: [
          aTransaction({ id: 9, side: 'BUY', playerName: 'Jugador Uno' }),
          aTransaction({
            id: 10,
            side: 'SELL',
            playerName: 'Jugador Dos',
            quantity: 3,
            price: '2.5000',
            totalAmount: '7.5000',
          }),
        ],
        total: 2,
        page: 1,
        limit: 10,
        totalPages: 1,
      }),
    });

    await renderLoaded();
    openTransactionsTab();

    expect(screen.getByRole('columnheader', { name: /fecha y hora/i })).toBeDefined();
    expect(screen.getByText('Jugador Uno')).toBeDefined();
    expect(screen.getByText('Jugador Dos')).toBeDefined();
    expect(screen.getAllByText('COMPRA')).toHaveLength(1);
    expect(screen.getAllByText('VENTA')).toHaveLength(1);

    const firstRow = screen.getByText('Jugador Uno').closest('tr');
    expect(firstRow?.textContent).toContain('1,5 Créditos');
    expect(firstRow?.textContent).toContain('3 Créditos');

    expect(screen.queryByText(/página 1 de/i)).toBeNull();
  });

  it('shows the empty transactions state', async () => {
    mockData({ transactions: aTransactionPage({ items: [] }) });

    await renderLoaded();
    openTransactionsTab();

    expect(screen.getByText('No hay transacciones registradas')).toBeDefined();
  });

  it('paginates the transactions and disables the impossible directions', async () => {
    mockData();
    const transactionsSpy = vi
      .spyOn(portfolioApi, 'getUserTransactions')
      .mockImplementation(async (_userId: number, page = 1) =>
        aTransactionPage({ items: [aTransaction()], total: 25, page, totalPages: 3 })
      );

    await renderLoaded();
    openTransactionsTab();

    const previous = screen.getByRole('button', { name: 'Anterior' }) as HTMLButtonElement;
    const next = screen.getByRole('button', { name: 'Siguiente' }) as HTMLButtonElement;

    expect(screen.getByText('Página 1 de 3 (25 operaciones)')).toBeDefined();
    expect(previous.disabled).toBe(true);
    expect(next.disabled).toBe(false);

    fireEvent.click(next);

    await screen.findByText('Página 2 de 3 (25 operaciones)');
    expect(transactionsSpy).toHaveBeenCalledWith(1, 2, 10);
    expect((screen.getByRole('button', { name: 'Anterior' }) as HTMLButtonElement).disabled).toBe(false);

    fireEvent.click(screen.getByRole('button', { name: 'Siguiente' }));

    await screen.findByText('Página 3 de 3 (25 operaciones)');
    expect(transactionsSpy).toHaveBeenCalledWith(1, 3, 10);
    expect((screen.getByRole('button', { name: 'Siguiente' }) as HTMLButtonElement).disabled).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: 'Anterior' }));

    await screen.findByText('Página 2 de 3 (25 operaciones)');
    expect(transactionsSpy).toHaveBeenLastCalledWith(1, 2, 10);
  });

  it('shows the load failure alert', async () => {
    vi.spyOn(portfolioApi, 'getUserPortfolio').mockRejectedValue(new Error('sin conexión'));
    vi.spyOn(ordersApi, 'getOpenOrders').mockResolvedValue([]);
    vi.spyOn(portfolioApi, 'getUserTransactions').mockResolvedValue(aTransactionPage());

    await renderLoaded();

    expect(screen.getByRole('alert').textContent).toContain('Error al cargar los datos de patrimonio.');
    expect(screen.getByText('Aún no poseés tokens de jugadores')).toBeDefined();
  });

  it('opens the selected player from the positions table', async () => {
    mockData({
      portfolio: aPortfolio({
        positions: [
          {
            playerId: 10,
            playerName: 'Lionel Messi',
            clubName: 'Inter Miami CF',
            position: 'Attacker',
            quantity: 10,
            averagePrice: 1,
            currentPrice: 1.5,
            currentValuation: 15,
            unrealizedResult: 5,
          },
        ],
      }),
    });

    const { onSelectPlayer } = await renderLoaded();

    fireEvent.click(screen.getByRole('button', { name: 'Operar' }));

    expect(onSelectPlayer).toHaveBeenCalledWith(10);
  });

  it('opens the selected player from the open orders table', async () => {
    mockData({ orders: [anOrder({ id: 3, playerId: 7 })] });

    const { onSelectPlayer } = await renderLoaded();
    openOrdersTab();

    fireEvent.click(screen.getByRole('button', { name: 'Jugador #7' }));

    expect(onSelectPlayer).toHaveBeenCalledWith(7);
  });
});
