import type { FavoriteItem, Session, User } from "../types";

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
