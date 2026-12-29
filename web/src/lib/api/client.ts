import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Fixture = components["schemas"]["Fixture"];
export type Submission = components["schemas"]["Submission"];
export type CreateSubmissionRequest = components["schemas"]["CreateSubmissionRequest"];
export type SharePayload = components["schemas"]["SharePayload"];
export type EvidenceType = components["schemas"]["EvidenceType"];
export type PayloadType = components["schemas"]["PayloadType"];
export type ExtractionResult = components["schemas"]["ExtractionResult"];
export type MapPin = components["schemas"]["MapPin"];
export type PipelineStage = components["schemas"]["PipelineStage"];

export interface ApiClient {
  listFixtures(): Promise<Fixture[]>;
  listSubmissions(): Promise<Submission[]>;
  createSubmission(request: CreateSubmissionRequest): Promise<Submission>;
  clearSubmissions(): Promise<void>;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code?: string;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

function toApiError(status: number, error: unknown): ApiError {
  let code: string | undefined;
  let message = `Request failed (${status})`;
  if (error && typeof error === "object" && "error" in error) {
    const nested = (error as { error?: unknown }).error;
    if (nested && typeof nested === "object") {
      const maybeCode = (nested as { code?: unknown }).code;
      const maybeMessage = (nested as { message?: unknown }).message;
      if (typeof maybeCode === "string") code = maybeCode;
      if (typeof maybeMessage === "string" && maybeMessage.trim() !== "") message = maybeMessage;
    }
  }
  return new ApiError(message, status, code);
}

function resolveBaseUrl(baseUrl: string): string {
  if (/^https?:\/\//i.test(baseUrl)) return baseUrl;
  if (typeof window !== "undefined") {
    return new URL(baseUrl, window.location.origin).toString();
  }
  return baseUrl;
}

export function createApiClient(baseUrl = "/api"): ApiClient {
  const api = createClient<paths>({ baseUrl: resolveBaseUrl(baseUrl) });

  return {
    async listFixtures() {
      const { data, error, response } = await api.GET("/v1/fixtures");
      if (!response.ok || !data) {
        throw toApiError(response.status, error);
      }
      return data.fixtures;
    },

    async listSubmissions() {
      const { data, error, response } = await api.GET("/v1/submissions");
      if (!response.ok || !data) {
        throw toApiError(response.status, error);
      }
      return data.submissions;
    },

    async createSubmission(request) {
      const { data, error, response } = await api.POST("/v1/submissions", {
        body: request,
      });
      if (!response.ok || !data) {
        throw toApiError(response.status, error);
      }
      return data;
    },

    async clearSubmissions() {
      const { error, response } = await api.DELETE("/v1/submissions");
      if (!response.ok) {
        throw toApiError(response.status, error);
      }
    },
  };
}

export const defaultApiClient: ApiClient = createApiClient();

export function publicApiUrl(path: string): string {
  if (!path.startsWith("/")) return path;
  return `/api${path}`;
}
