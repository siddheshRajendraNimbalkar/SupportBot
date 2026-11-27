export const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080";

export class ApiError extends Error {
  constructor(public status: number, public code: string) {
    super(API_ERROR_MESSAGES[code] ?? (status === 401
      ? "Your session has expired. Please sign in again."
      : status >= 500
        ? "Something went wrong on the server. Please try again."
        : "The request could not be completed. Check your input and try again."));
    this.name = "ApiError";
  }
}

const API_ERROR_MESSAGES: Record<string, string> = {
  unauthorized: "Your session has expired. Please sign in again.",
  internal_error: "Something went wrong on the server. Please try again.",
  invalid_request: "The request could not be completed. Check your input and try again.",
  bot_not_found: "This bot could not be found.",
  bot_not_ready: "This bot is still getting ready. Try again shortly.",
  conversation_not_found: "This conversation could not be found.",
  document_not_found: "This document could not be found.",
  file_too_large: "The file is too large to upload.",
  rate_limited: "Too many requests. Wait a moment and try again.",
  service_unavailable: "The service is temporarily unavailable. Please try again.",
  llm_unavailable: "The language model is temporarily unavailable. Please try again.",
  origin_not_allowed: "This website origin is not allowed for the API key.",
};

export async function apiRequest<T>(
  path: string,
  token: string,
  init?: RequestInit,
): Promise<T> {
  const headers = new Headers(init?.headers);
  if (token && token !== "__cookie__") {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (init?.body && !(init.body instanceof FormData)) {
    headers.set("Content-Type", "application/json");
  }
  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers,
    credentials: "include",
  });
  if (!response.ok) {
    let code = "internal_error";
    try {
      const payload = (await response.json()) as { error?: { code?: string } };
      code = payload.error?.code ?? code;
    } catch {}
    throw new ApiError(response.status, code);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}
