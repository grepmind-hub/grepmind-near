import axios, { AxiosInstance } from 'axios';

// Same-origin API routing through the Next.js rewrite (see next.config.js),
// mirroring merchant-web/admin-web: the browser only ever talks to
// /api/v1 on its own origin. Auth tokens live in sessionStorage
// (customer_access_token) and are attached per-request; refresh mirrors
// the admin-web interceptor pattern.
const baseURL =
  typeof window !== 'undefined'
    ? '/api/v1'
    : (process.env.NEXT_PUBLIC_API_BASE_URL ?? 'http://api:8080/api/v1');

export const api: AxiosInstance = axios.create({
  baseURL,
  headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
});

const ACCESS_KEY = 'customer_access_token';
const REFRESH_KEY = 'customer_refresh_token';

export function getAccessToken(): string | null {
  if (typeof window === 'undefined') return null;
  return window.sessionStorage.getItem(ACCESS_KEY);
}

export function setAuthToken(token: string | null, refreshToken?: string | null) {
  if (typeof window === 'undefined') return;
  if (token) {
    window.sessionStorage.setItem(ACCESS_KEY, token);
    api.defaults.headers.common.Authorization = `Bearer ${token}`;
  } else {
    window.sessionStorage.removeItem(ACCESS_KEY);
    delete api.defaults.headers.common.Authorization;
  }
  if (refreshToken) {
    window.sessionStorage.setItem(REFRESH_KEY, refreshToken);
  } else if (!token) {
    window.sessionStorage.removeItem(REFRESH_KEY);
  }
}

export function clearAuthToken() {
  setAuthToken(null);
}

api.interceptors.request.use((config) => {
  if (typeof window !== 'undefined') {
    const token = window.sessionStorage.getItem(ACCESS_KEY);
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
  }
  return config;
});

let refreshInFlight: Promise<string | null> | null = null;

api.interceptors.response.use(
  (response) => response,
  async (error) => {
    const original = error.config as
      | (typeof error.config & { _retried?: boolean })
      | undefined;
    if (
      typeof window === 'undefined' ||
      error.response?.status !== 401 ||
      !original ||
      original._retried ||
      original.url?.includes('/auth/')
    ) {
      return Promise.reject(error);
    }
    original._retried = true;
    const refreshToken = window.sessionStorage.getItem(REFRESH_KEY);
    if (!refreshToken) {
      clearAuthToken();
      return Promise.reject(error);
    }
    refreshInFlight ??= axios
      .post(`${baseURL}/auth/refresh`, { refresh_token: refreshToken })
      .then((res) => {
        const nextAccess = res.data?.data?.access_token as string | undefined;
        const nextRefresh = res.data?.data?.refresh_token as string | undefined;
        if (!nextAccess || !nextRefresh) throw new Error('Session refresh response was incomplete.');
        setAuthToken(nextAccess, nextRefresh);
        return nextAccess;
      })
      .catch(() => {
        clearAuthToken();
        return null;
      })
      .finally(() => {
        refreshInFlight = null;
      });
    const token = await refreshInFlight;
    if (!token) return Promise.reject(error);
    original.headers = original.headers ?? {};
    original.headers.Authorization = `Bearer ${token}`;
    return api(original);
  },
);

export function apiErrorMessage(err: unknown, fallback: string): string {
  const e = err as {
    response?: { data?: { error?: { message?: string }; message?: string } };
  };
  return e?.response?.data?.error?.message ?? e?.response?.data?.message ?? fallback;
}

/** Unwraps the standard `{data, meta}` envelope. */
export function envelopeData<T>(res: { data: { data: T } }): T {
  return res.data.data;
}
