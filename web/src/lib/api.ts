import type {
  APIKeyInfo,
  AdminUser,
  FavoriteItem,
  OAuthAccount,
  OAuthProvidersResponse,
  Session,
  SettingField,
  SetupStatus,
  SyncResult,
  User,
} from "../types";

export const TOKEN_STORAGE_KEY = "hitokotogo_token";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(message: string, status: number, code = "request_failed") {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

interface ErrorPayload {
  message?: string;
  error?: { code?: string; message?: string };
}

async function request<T>(path: string, init: RequestInit = {}, token?: string | null): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  if (token) headers.set("Authorization", `Bearer ${token}`);
  let response: Response;
  try {
    response = await fetch(path, { ...init, headers });
  } catch {
    throw new ApiError("无法连接服务器，请稍后重试", 0, "network_error");
  }
  if (response.status === 204) return undefined as T;
  const body = (await response.json().catch(() => null)) as T | ErrorPayload | null;
  if (!response.ok) {
    const payload = body as ErrorPayload | null;
    throw new ApiError(payload?.error?.message ?? payload?.message ?? `请求失败（${response.status}）`, response.status, payload?.error?.code);
  }
  return body as T;
}

export async function fetchSetupStatus(): Promise<SetupStatus> {
  return request<SetupStatus>("/api/v1/setup/status");
}

export async function setup(input: { username: string; email: string; password: string }): Promise<Session> {
  return request<Session>("/api/v1/setup", { method: "POST", body: JSON.stringify(input) });
}

export async function register(input: { username: string; email: string; password: string }): Promise<Session> {
  return request<Session>("/api/v1/auth/register", { method: "POST", body: JSON.stringify(input) });
}

export async function login(input: { email: string; password: string }): Promise<Session> {
  return request<Session>("/api/v1/auth/login", { method: "POST", body: JSON.stringify(input) });
}

export async function fetchMe(token: string): Promise<User> {
  const response = await request<{ user: User }>("/api/v1/auth/me", {}, token);
  return response.user;
}

export async function fetchOAuthProviders(): Promise<OAuthProvidersResponse> {
  return request<OAuthProvidersResponse>("/api/v1/auth/oauth/providers");
}

export async function fetchOAuthAccounts(token: string): Promise<OAuthAccount[]> {
  const response = await request<{ data: OAuthAccount[] }>("/api/v1/auth/oauth/accounts", {}, token);
  return response.data;
}

export async function unbindOAuthAccount(token: string, provider: string): Promise<void> {
  await request(`/api/v1/auth/oauth/accounts/${encodeURIComponent(provider)}`, { method: "DELETE" }, token);
}

export async function startOAuthBinding(token: string, provider: string): Promise<string> {
  const response = await request<{ url: string }>(`/api/v1/auth/oauth/bind/${encodeURIComponent(provider)}`, { method: "POST" }, token);
  return response.url;
}

export async function fetchFavorites(token: string): Promise<FavoriteItem[]> {
  const response = await request<{ data: FavoriteItem[] }>("/api/v1/favorites", {}, token);
  return response.data;
}

export async function createFavorite(token: string, uuid: string): Promise<void> {
  await request("/api/v1/favorites", { method: "POST", body: JSON.stringify({ uuid }) }, token);
}

export async function deleteFavorite(token: string, uuid: string): Promise<void> {
  await request(`/api/v1/favorites/${encodeURIComponent(uuid)}`, { method: "DELETE" }, token);
}

export async function fetchAPIKeyInfo(token: string): Promise<APIKeyInfo> {
  const response = await request<{ data: APIKeyInfo }>("/api/v1/auth/api-key", {}, token);
  return response.data;
}

export async function generateAPIKey(token: string): Promise<APIKeyInfo> {
  const response = await request<{ data: APIKeyInfo }>("/api/v1/auth/api-key", { method: "POST" }, token);
  return response.data;
}

export async function revokeAPIKey(token: string): Promise<void> {
  await request("/api/v1/auth/api-key", { method: "DELETE" }, token);
}

export async function fetchAdminSettings(token: string): Promise<SettingField[]> {
  const response = await request<{ data: { settings: SettingField[] } }>("/api/v1/admin/settings", {}, token);
  return response.data.settings;
}

export async function updateAdminSettings(token: string, values: Record<string, string>): Promise<SettingField[]> {
  const response = await request<{ data: { settings: SettingField[] } }>(
    "/api/v1/admin/settings",
    { method: "PUT", body: JSON.stringify({ values }) },
    token,
  );
  return response.data.settings;
}

export async function fetchAdminUsers(token: string): Promise<AdminUser[]> {
  const response = await request<{ data: AdminUser[] }>("/api/v1/admin/users", {}, token);
  return response.data;
}

export async function syncQuotes(token: string): Promise<SyncResult> {
  const response = await request<{ data: SyncResult }>("/api/v1/admin/quotes/sync", { method: "POST" }, token);
  return response.data;
}
