import { parseProblemResponse } from "./problem";
import type { SessionManager } from "./sessionStore";

export interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
  headers?: Record<string, string>;
  credentials?: RequestCredentials;
  cache?: RequestCache;
  auth?: boolean;
  signal?: AbortSignal;
}

export interface HttpClient {
  request: <T>(path: string, options?: RequestOptions) => Promise<T>;
  /** Like `request`, for an operation whose success status carries meaning. */
  requestWithStatus: <T>(
    path: string,
    options?: RequestOptions,
  ) => Promise<{ status: number; body: T }>;
  /**
   * Like `request`, but hands over the successful response with its body
   * unread, for a caller that streams it.
   */
  open: (path: string, options?: RequestOptions) => Promise<Response>;
}

export interface HttpClientConfig {
  baseUrl: string;
  sessionManager: SessionManager;
  fetchImpl?: typeof fetch;
}

/**
 * Shared HTTP client that handles JSON bodies, RFC 9457 errors,
 * in-memory bearer tokens, and single-retry on 401 via coordinated renewal.
 */
export function createHttpClient({
  baseUrl,
  sessionManager,
  fetchImpl = fetch,
}: HttpClientConfig): HttpClient {
  const execute = async (
    path: string,
    options: RequestOptions,
    overrideToken?: string | null,
  ): Promise<Response> => {
    const headers = new Headers(options.headers);
    const isFormData = options.body instanceof FormData;
    if (
      options.body !== undefined &&
      !isFormData &&
      !headers.has("Content-Type")
    ) {
      headers.set("Content-Type", "application/json");
    }

    if (options.auth) {
      const token = overrideToken ?? sessionManager.getSnapshot().accessToken;
      if (token) {
        headers.set("Authorization", `Bearer ${token}`);
      }
    }

    const requestBody =
      options.body === undefined
        ? undefined
        : isFormData
          ? (options.body as FormData)
          : JSON.stringify(options.body);

    return fetchImpl(`${baseUrl}${path}`, {
      method: options.method ?? "GET",
      headers,
      credentials: options.credentials,
      cache: options.cache,
      signal: options.signal,
      body: requestBody,
    });
  };

  const send = async (
    path: string,
    options: RequestOptions,
  ): Promise<Response> => {
    const generation = sessionManager.getSnapshot().generation;
    let response = await execute(path, options);

    if (
      response.status === 401 &&
      options.auth &&
      sessionManager.getSnapshot().generation === generation
    ) {
      const renewed = await sessionManager.renewSession();
      if (renewed && sessionManager.getSnapshot().generation === generation) {
        response = await execute(path, options, renewed.accessToken);
      }
    }

    if (!response.ok) {
      throw await parseProblemResponse(response);
    }
    return response;
  };

  return {
    open: (path: string, options: RequestOptions = {}) => send(path, options),
    async request<T>(path: string, options: RequestOptions = {}): Promise<T> {
      const response = await send(path, options);
      if (response.status === 204) {
        return undefined as T;
      }
      return (await response.json()) as T;
    },
    async requestWithStatus<T>(path: string, options: RequestOptions = {}) {
      const response = await send(path, options);
      return {
        status: response.status,
        body: (await response.json()) as T,
      };
    },
  };
}
