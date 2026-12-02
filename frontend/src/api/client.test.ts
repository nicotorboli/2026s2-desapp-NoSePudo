import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import axios, { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios';
import client, { getAuthToken, setAuthToken } from './client';

const ACCESS_TOKEN_KEY = 'nsp_access_token';
const REFRESH_TOKEN_KEY = 'nsp_refresh_token';

interface RecordedRequest {
  url: string;
  authorization: string | null;
}

type Responder = (
  config: InternalAxiosRequestConfig,
  attempt: number
) => Promise<AxiosResponse> | AxiosResponse;

const originalAdapter = client.defaults.adapter;
const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

const okResponse = (
  config: InternalAxiosRequestConfig,
  data: unknown,
  status = 200
): AxiosResponse => ({
  data,
  status,
  statusText: status === 200 ? 'OK' : 'Unauthorized',
  headers: {},
  config,
});

const unauthorized = (config: InternalAxiosRequestConfig): Promise<never> =>
  Promise.reject(
    new AxiosError(
      'Request failed with status code 401',
      AxiosError.ERR_BAD_REQUEST,
      config,
      undefined,
      okResponse(config, { message: 'unauthorized' }, 401)
    )
  );

const refreshResponse = (accessToken: string, refreshToken: string): AxiosResponse => ({
  data: { access_token: accessToken, refresh_token: refreshToken },
  status: 200,
  statusText: 'OK',
  headers: {},
  config: {} as InternalAxiosRequestConfig,
});

const readAuthorization = (config: InternalAxiosRequestConfig): string | null => {
  const header = config.headers.get('Authorization');
  if (header === undefined || header === null) return null;
  return Array.isArray(header) ? header.join(', ') : String(header);
};

let recorded: RecordedRequest[] = [];
let respond: Responder = (config) => okResponse(config, {});

const installAdapter = (): void => {
  const attempts = new Map<string, number>();
  client.defaults.adapter = (config) => {
    const url = config.url ?? '';
    const attempt = (attempts.get(url) ?? 0) + 1;
    attempts.set(url, attempt);
    recorded.push({ url, authorization: readAuthorization(config) });
    return Promise.resolve(respond(config, attempt));
  };
};

beforeEach(() => {
  vi.restoreAllMocks();
  setAuthToken(null, null);
  localStorage.clear();
  recorded = [];
  respond = (config) => okResponse(config, {});
  installAdapter();
});

afterEach(() => {
  client.defaults.adapter = originalAdapter;
  setAuthToken(null, null);
  localStorage.clear();
  vi.restoreAllMocks();
});

describe('setAuthToken', () => {
  it('stores the access and refresh tokens and sets the default Authorization header', () => {
    setAuthToken('access-token', 'refresh-token');

    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBe('access-token');
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBe('refresh-token');
    expect(client.defaults.headers.common.Authorization).toBe('Bearer access-token');
    expect(getAuthToken()).toBe('access-token');
  });

  it('removes both stored tokens and the default Authorization header', () => {
    setAuthToken('access-token', 'refresh-token');

    setAuthToken(null, null);

    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBeNull();
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBeNull();
    expect(client.defaults.headers.common.Authorization).toBeUndefined();
    expect(getAuthToken()).toBeNull();
  });

  it('leaves the stored refresh token untouched when only the access token is updated', () => {
    setAuthToken('access-token', 'refresh-token');

    setAuthToken('new-access-token');

    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBe('new-access-token');
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBe('refresh-token');
    expect(client.defaults.headers.common.Authorization).toBe('Bearer new-access-token');
  });
});

describe('request interceptor', () => {
  it('attaches the current access token as a Bearer header', async () => {
    setAuthToken('current-token', 'refresh-token');

    await client.get('/players');

    expect(recorded).toEqual([{ url: '/players', authorization: 'Bearer current-token' }]);
  });

  it('omits the Authorization header when no token is stored', async () => {
    await client.get('/players');

    expect(recorded).toEqual([{ url: '/players', authorization: null }]);
  });
});

describe('401 response handling', () => {
  it('refreshes the session and retries the original request', async () => {
    setAuthToken('old-access', 'old-refresh');
    respond = (config, attempt) =>
      attempt === 1 ? unauthorized(config) : okResponse(config, { items: [] });
    const post = vi.spyOn(axios, 'post').mockResolvedValue(refreshResponse('new-access', 'new-refresh'));

    const result = await client.get('/players');

    expect(result.data).toEqual({ items: [] });
    expect(post).toHaveBeenCalledTimes(1);
    expect(post).toHaveBeenCalledWith(
      expect.stringMatching(/\/auth\/refresh$/),
      {},
      { headers: { Authorization: 'Bearer old-refresh' } }
    );
    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBe('new-access');
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBe('new-refresh');
    expect(client.defaults.headers.common.Authorization).toBe('Bearer new-access');
    expect(recorded).toEqual([
      { url: '/players', authorization: 'Bearer old-access' },
      { url: '/players', authorization: 'Bearer new-access' },
    ]);
  });

  it('rejects and clears the session when no refresh token is available', async () => {
    setAuthToken('access-only', null);
    respond = (config) => unauthorized(config);
    const post = vi.spyOn(axios, 'post');

    await expect(client.get('/players')).rejects.toMatchObject({ response: { status: 401 } });

    expect(post).not.toHaveBeenCalled();
    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBeNull();
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBeNull();
    expect(client.defaults.headers.common.Authorization).toBeUndefined();
  });

  it('does not try to refresh when /auth/login fails with 401', async () => {
    setAuthToken('old-access', 'old-refresh');
    respond = (config) => unauthorized(config);
    const post = vi.spyOn(axios, 'post');

    await expect(
      client.post('/auth/login', { email: 'user@test.local', password: 'secret' })
    ).rejects.toMatchObject({ response: { status: 401 } });

    expect(post).not.toHaveBeenCalled();
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBe('old-refresh');
  });

  it('does not try to refresh when /auth/refresh fails with 401', async () => {
    setAuthToken('old-access', 'old-refresh');
    respond = (config) => unauthorized(config);
    const post = vi.spyOn(axios, 'post');

    await expect(client.post('/auth/refresh', {})).rejects.toMatchObject({
      response: { status: 401 },
    });

    expect(post).not.toHaveBeenCalled();
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBe('old-refresh');
  });

  it('does not refresh a second time for the same request', async () => {
    setAuthToken('old-access', 'old-refresh');
    respond = (config) => unauthorized(config);
    const post = vi.spyOn(axios, 'post').mockResolvedValue(refreshResponse('new-access', 'new-refresh'));

    await expect(client.get('/secure')).rejects.toMatchObject({ response: { status: 401 } });

    expect(post).toHaveBeenCalledTimes(1);
    expect(recorded.map((request) => request.authorization)).toEqual([
      'Bearer old-access',
      'Bearer new-access',
    ]);
  });

  it('clears the session and rejects when the refresh call fails', async () => {
    setAuthToken('old-access', 'old-refresh');
    respond = (config) => unauthorized(config);
    const refreshError = new Error('refresh failed');
    vi.spyOn(axios, 'post').mockRejectedValue(refreshError);

    await expect(client.get('/players')).rejects.toBe(refreshError);

    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBeNull();
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBeNull();
    expect(client.defaults.headers.common.Authorization).toBeUndefined();
    expect(recorded).toEqual([{ url: '/players', authorization: 'Bearer old-access' }]);
  });

  it('refreshes once for two concurrent 401 responses and retries both requests', async () => {
    setAuthToken('old-access', 'old-refresh');
    respond = (config, attempt) =>
      attempt === 1 ? unauthorized(config) : okResponse(config, { ok: true });

    let resolveRefresh: (value: AxiosResponse) => void = () => {};
    const refreshPromise = new Promise<AxiosResponse>((resolve) => {
      resolveRefresh = resolve;
    });
    const post = vi.spyOn(axios, 'post').mockReturnValue(refreshPromise);

    const first = client.get('/alpha');
    const second = client.get('/beta');

    await flush();

    expect(recorded.filter((request) => request.url === '/alpha')).toHaveLength(1);
    expect(recorded.filter((request) => request.url === '/beta')).toHaveLength(1);
    expect(post).toHaveBeenCalledTimes(1);

    resolveRefresh(refreshResponse('new-access', 'new-refresh'));

    const [firstResult, secondResult] = await Promise.all([first, second]);

    expect(firstResult.data).toEqual({ ok: true });
    expect(secondResult.data).toEqual({ ok: true });
    expect(post).toHaveBeenCalledTimes(1);
    expect(recorded.filter((request) => request.url === '/alpha')).toEqual([
      { url: '/alpha', authorization: 'Bearer old-access' },
      { url: '/alpha', authorization: 'Bearer new-access' },
    ]);
    expect(recorded.filter((request) => request.url === '/beta')).toEqual([
      { url: '/beta', authorization: 'Bearer old-access' },
      { url: '/beta', authorization: 'Bearer new-access' },
    ]);
    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBe('new-access');
  });
});
