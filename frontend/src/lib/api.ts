import { useAuthStore } from "@/stores/auth";
import type {
  AccessRequest,
  Analytics,
  CreateRequestInput,
  DashboardStats,
  ListRequestsResponse,
  ListServicesResponse,
  ListUsersResponse,
  LoginResponse,
  UpsertUserInput,
  UpsertUserResponse,
  User,
} from "@/types";

const API_BASE = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? "/api/v1";

export class ApiError extends Error {
  status: number;
  code: string;
  details?: Record<string, unknown>;

  constructor(message: string, status: number, code = "ERROR", details?: Record<string, unknown>) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

interface RequestOptions extends RequestInit {
  auth?: boolean;
  idempotencyKey?: string;
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { auth = true, idempotencyKey, headers, ...rest } = options;
  const token = useAuthStore.getState().token;
  const finalHeaders = new Headers(headers);
  if (!finalHeaders.has("Content-Type") && rest.body) {
    finalHeaders.set("Content-Type", "application/json");
  }
  if (auth && token) {
    finalHeaders.set("Authorization", `Bearer ${token}`);
  }
  if (idempotencyKey) {
    finalHeaders.set("Idempotency-Key", idempotencyKey);
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE}${path}`, { ...rest, headers: finalHeaders });
  } catch {
    throw new ApiError("Сервис недоступен. Проверьте подключение и повторите попытку.", 0, "NETWORK");
  }

  const raw = await response.text();
  let body: unknown = null;
  if (raw) {
    try {
      body = JSON.parse(raw);
    } catch {
      body = null;
    }
  }

  if (!response.ok) {
    const payload = body as
      | { error?: { code?: string; message?: string; details?: Record<string, unknown> }; message?: string }
      | null;
    const message =
      payload?.error?.message ??
      payload?.message ??
      (response.status === 401
        ? "Сессия истекла. Войдите снова."
        : "Не удалось выполнить запрос. Попробуйте ещё раз.");
    if (response.status === 401) {
      useAuthStore.getState().clear();
      window.dispatchEvent(new CustomEvent("accessflow:unauthorized"));
    }
    throw new ApiError(message, response.status, payload?.error?.code ?? "ERROR", payload?.error?.details);
  }
  return body as T;
}

export const api = {
  login(username: string, password: string) {
    return request<LoginResponse>("/auth/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
      auth: false,
    });
  },

  logout() {
    return request<void>("/auth/logout", { method: "POST" }).catch(() => undefined);
  },

  me() {
    return request<{ name: string; email: string; full_name: string; roles: string[] }>("/auth/me");
  },

  listRequests(params: {
    status?: string;
    search?: string;
    page?: number;
    page_size?: number;
    sort_by?: string;
    sort_dir?: string;
    employee?: string;
    approver?: string;
  }) {
    return request<ListRequestsResponse>(`/requests${toQuery(params)}`);
  },

  getRequest(id: string, refresh = false) {
    return request<AccessRequest>(`/requests/${encodeURIComponent(id)}${refresh ? "?refresh=true" : ""}`);
  },

  createRequest(input: CreateRequestInput, idempotencyKey: string) {
    return request<{ request: AccessRequest; telegram_linked: boolean; idempotent_replay: boolean }>("/requests", {
      method: "POST",
      body: JSON.stringify(input),
      idempotencyKey,
    });
  },

  syncRequest(id: string) {
    return request<{ request: AccessRequest; created: boolean; changed: boolean }>(
      `/requests/${encodeURIComponent(id)}/sync`,
      { method: "POST" },
    );
  },

  syncAll() {
    return request<{ fetched: number; created: number; updated: number; unchanged: number; synced_at: string }>(
      "/requests/sync",
      { method: "POST" },
    );
  },

  dashboard() {
    return request<DashboardStats>("/dashboard");
  },

  analytics(days = 30) {
    return request<Analytics>(`/analytics?days=${days}`);
  },

  users(params: { search?: string; role?: string; page?: number; page_size?: number } = {}) {
    return request<ListUsersResponse>(`/users${toQuery(params)}`);
  },

  directoryUsers() {
    return request<ListUsersResponse>("/directory/users");
  },

  upsertUser(input: UpsertUserInput) {
    return request<UpsertUserResponse>("/users", {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  services() {
    return request<ListServicesResponse>("/services");
  },
};

export function userDisplay(user: Pick<User, "full_name" | "email" | "name">): string {
  return user.full_name || user.email || user.name;
}

function toQuery(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== "" && value !== null) {
      search.set(key, String(value));
    }
  }
  const query = search.toString();
  return query ? `?${query}` : "";
}

export function newIdempotencyKey(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return `${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) return error.message;
  if (error instanceof Error) return error.message;
  return "Неизвестная ошибка";
}
