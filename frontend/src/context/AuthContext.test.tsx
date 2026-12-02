import { act, cleanup, render } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthProvider, useAuth } from './AuthContext';

const mocks = vi.hoisted(() => ({
  login: vi.fn(),
  register: vi.fn(),
  logout: vi.fn(),
  getAuthToken: vi.fn(),
  setAuthToken: vi.fn(),
}));

vi.mock('../api/auth', () => ({
  login: mocks.login,
  register: mocks.register,
  logout: mocks.logout,
}));

vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>();
  return {
    ...actual,
    getAuthToken: mocks.getAuthToken,
    setAuthToken: mocks.setAuthToken,
  };
});

const USER_EMAIL_KEY = 'nsp_user_email';

const base64Url = (value: string): string =>
  btoa(value).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');

const makeJwt = (payload: Record<string, unknown>): string => {
  const header = base64Url(JSON.stringify({ alg: 'HS256', typ: 'JWT' }));
  return `${header}.${base64Url(JSON.stringify(payload))}.signature`;
};

const futureExp = (): number => Math.floor(Date.now() / 1000) + 3600;

const sessionFor = (accessToken: string) => ({
  access_token: accessToken,
  refresh_token: 'refresh-token',
  token_type: 'Bearer',
  access_expires_at: '2027-01-01T00:00:00Z',
  refresh_expires_at: '2027-01-08T00:00:00Z',
});

let currentAuth: ReturnType<typeof useAuth> | null = null;

const Consumer = () => {
  currentAuth = useAuth();
  return <span data-testid="auth-state">{currentAuth.isAuthenticated ? 'authenticated' : 'anonymous'}</span>;
};

const authContext = (): ReturnType<typeof useAuth> => {
  if (!currentAuth) throw new Error('the AuthProvider consumer did not render');
  return currentAuth;
};

const renderProvider = () => render(<AuthProvider><Consumer /></AuthProvider>);

beforeEach(() => {
  currentAuth = null;
  localStorage.clear();
  mocks.login.mockReset();
  mocks.register.mockReset();
  mocks.logout.mockReset();
  mocks.getAuthToken.mockReset();
  mocks.setAuthToken.mockReset();
  mocks.getAuthToken.mockReturnValue(null);
  mocks.logout.mockResolvedValue(undefined);
});

afterEach(cleanup);

describe('AuthProvider', () => {
  it('starts unauthenticated when no token is stored', () => {
    renderProvider();

    expect(authContext().user).toBeNull();
    expect(authContext().token).toBeNull();
    expect(authContext().isAuthenticated).toBe(false);
    expect(mocks.setAuthToken).not.toHaveBeenCalled();
  });

  it('restores id, privilege and stored email from a valid JWT', () => {
    const jwt = makeJwt({ sub: '42', priv: 'superuser', exp: futureExp() });
    localStorage.setItem(USER_EMAIL_KEY, 'stored@test.local');
    mocks.getAuthToken.mockReturnValue(jwt);

    renderProvider();

    expect(authContext().user).toEqual({
      id: 42,
      email: 'stored@test.local',
      privilege: 'superuser',
    });
    expect(authContext().token).toBe(jwt);
    expect(authContext().isAuthenticated).toBe(true);
    expect(mocks.setAuthToken).not.toHaveBeenCalled();
  });

  it('falls back to a generated email when no stored email exists', () => {
    const jwt = makeJwt({ sub: '42', exp: futureExp() });
    mocks.getAuthToken.mockReturnValue(jwt);

    renderProvider();

    expect(authContext().user?.email).toBe('Usuario #42');
  });

  it('clears an expired JWT and its stored email', () => {
    const jwt = makeJwt({ sub: '7', exp: Math.floor(Date.now() / 1000) - 10 });
    localStorage.setItem(USER_EMAIL_KEY, 'stale@test.local');
    mocks.getAuthToken.mockReturnValue(jwt);

    renderProvider();

    expect(authContext().token).toBeNull();
    expect(authContext().user).toBeNull();
    expect(authContext().isAuthenticated).toBe(false);
    expect(mocks.setAuthToken).toHaveBeenCalledWith(null);
    expect(localStorage.getItem(USER_EMAIL_KEY)).toBeNull();
  });

  it.each(['not-a-jwt', 'header.@@@.signature'])(
    'clears a malformed JWT (%s)',
    (token) => {
      localStorage.setItem(USER_EMAIL_KEY, 'stale@test.local');
      mocks.getAuthToken.mockReturnValue(token);

      renderProvider();

      expect(authContext().token).toBeNull();
      expect(authContext().user).toBeNull();
      expect(authContext().isAuthenticated).toBe(false);
      expect(mocks.setAuthToken).toHaveBeenCalledWith(null);
    }
  );

  it('clears a JWT without a subject', () => {
    const jwt = makeJwt({ priv: 'user', exp: futureExp() });
    mocks.getAuthToken.mockReturnValue(jwt);

    renderProvider();

    expect(authContext().token).toBeNull();
    expect(authContext().user).toBeNull();
    expect(authContext().isAuthenticated).toBe(false);
    expect(mocks.setAuthToken).toHaveBeenCalledWith(null);
  });

  it('logs in through the API and stores token, user and fallback email', async () => {
    const jwt = makeJwt({ sub: '9', priv: 'user', exp: futureExp() });
    mocks.login.mockResolvedValue(sessionFor(jwt));
    renderProvider();

    await act(async () => {
      await authContext().login({ email: 'login@test.local', password: 'secret' });
    });

    expect(mocks.login).toHaveBeenCalledWith({ email: 'login@test.local', password: 'secret' });
    expect(authContext().token).toBe(jwt);
    expect(authContext().user).toEqual({
      id: 9,
      email: 'login@test.local',
      privilege: 'user',
    });
    expect(authContext().isAuthenticated).toBe(true);
    expect(localStorage.getItem(USER_EMAIL_KEY)).toBe('login@test.local');
  });

  it('keeps the current session and propagates when login is rejected', async () => {
    const jwt = makeJwt({ sub: '5', exp: futureExp() });
    localStorage.setItem(USER_EMAIL_KEY, 'existing@test.local');
    mocks.getAuthToken.mockReturnValue(jwt);
    mocks.login.mockRejectedValue(new Error('Credenciales inválidas'));
    renderProvider();

    await act(async () => {
      await expect(
        authContext().login({ email: 'other@test.local', password: 'wrong' })
      ).rejects.toThrow('Credenciales inválidas');
    });

    expect(authContext().token).toBe(jwt);
    expect(authContext().user).toEqual({
      id: 5,
      email: 'existing@test.local',
    });
    expect(authContext().isAuthenticated).toBe(true);
  });

  it('registers and then logs in with the same credentials', async () => {
    const account = { email: 'new@test.local', password: 'secret' };
    const jwt = makeJwt({ sub: '3', exp: futureExp() });
    mocks.register.mockResolvedValue({ id: 3, email: account.email });
    mocks.login.mockResolvedValue(sessionFor(jwt));
    renderProvider();

    await act(async () => {
      await authContext().registerAndLogin(account);
    });

    expect(mocks.register).toHaveBeenCalledWith(account);
    expect(mocks.login).toHaveBeenCalledWith({ email: account.email, password: account.password });
    expect(authContext().token).toBe(jwt);
    expect(authContext().user?.id).toBe(3);
    expect(authContext().isAuthenticated).toBe(true);
  });

  it('skips login and propagates when registration fails', async () => {
    const account = { email: 'taken@test.local', password: 'secret' };
    mocks.register.mockRejectedValue(new Error('email already registered'));
    renderProvider();

    await act(async () => {
      await expect(authContext().registerAndLogin(account)).rejects.toThrow(
        'email already registered'
      );
    });

    expect(mocks.login).not.toHaveBeenCalled();
    expect(authContext().token).toBeNull();
    expect(authContext().user).toBeNull();
    expect(authContext().isAuthenticated).toBe(false);
  });

  it('clears user, token and email when logout succeeds', async () => {
    const jwt = makeJwt({ sub: '11', exp: futureExp() });
    localStorage.setItem(USER_EMAIL_KEY, 'bye@test.local');
    mocks.getAuthToken.mockReturnValue(jwt);
    renderProvider();

    await act(async () => {
      await authContext().logout();
    });

    expect(mocks.logout).toHaveBeenCalledTimes(1);
    expect(authContext().user).toBeNull();
    expect(authContext().token).toBeNull();
    expect(authContext().isAuthenticated).toBe(false);
    expect(localStorage.getItem(USER_EMAIL_KEY)).toBeNull();
  });

  it('clears user, token and email even when logout fails', async () => {
    const jwt = makeJwt({ sub: '12', exp: futureExp() });
    localStorage.setItem(USER_EMAIL_KEY, 'bye@test.local');
    mocks.getAuthToken.mockReturnValue(jwt);
    mocks.logout.mockRejectedValue(new Error('network error'));
    renderProvider();

    await act(async () => {
      await authContext().logout();
    });

    expect(mocks.setAuthToken).toHaveBeenCalledWith(null);
    expect(authContext().user).toBeNull();
    expect(authContext().token).toBeNull();
    expect(authContext().isAuthenticated).toBe(false);
    expect(localStorage.getItem(USER_EMAIL_KEY)).toBeNull();
  });

  it('isAuthenticated is false without a session and true once a token and user exist', () => {
    renderProvider();
    expect(authContext().isAuthenticated).toBe(false);

    cleanup();

    const jwt = makeJwt({ sub: '1', exp: futureExp() });
    mocks.getAuthToken.mockReturnValue(jwt);
    renderProvider();

    expect(authContext().token).toBe(jwt);
    expect(authContext().user).not.toBeNull();
    expect(authContext().isAuthenticated).toBe(true);
  });
});

describe('useAuth outside an AuthProvider', () => {
  it('exposes null values and no-op functions', async () => {
    render(<Consumer />);

    expect(authContext().user).toBeNull();
    expect(authContext().token).toBeNull();
    expect(authContext().isAuthenticated).toBe(false);

    await act(async () => {
      await authContext().login({ email: 'user@test.local', password: 'secret' });
      await authContext().registerAndLogin({ email: 'user@test.local', password: 'secret' });
      await authContext().logout();
    });

    expect(mocks.login).not.toHaveBeenCalled();
    expect(mocks.register).not.toHaveBeenCalled();
    expect(mocks.logout).not.toHaveBeenCalled();
  });
});
