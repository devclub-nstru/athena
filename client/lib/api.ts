import axios, { AxiosError } from "axios";
import type { ApiErrorBody } from "@/lib/types";

export const api = axios.create({
  baseURL: "",
  withCredentials: true,
  headers: {
    Accept: "application/json",
  },
});

export function getApiErrorMessage(
  error: unknown,
  fallback = "Something went wrong. Please try again."
): string {
  if (axios.isAxiosError<ApiErrorBody>(error)) {
    const apiErr = error.response?.data?.error;
    if (apiErr?.message) return apiErr.message;
    if (error.message === "Network Error") {
      return "Unable to reach the Athena API server.";
    }
    if (error.response?.status === 503) {
      return "Service is currently unavailable.";
    }
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return fallback;
}

export function isUnauthorizedError(error: unknown): boolean {
  return (
    error instanceof AxiosError && error.response?.status === 401
  );
}
