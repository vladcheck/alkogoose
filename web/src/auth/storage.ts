import { isRecord } from "../api/guards";

export interface StoredTokens {
  access_token: string;
  refresh_token: string;
}

const STORAGE_KEY = "alkogoose.session.v1";

export function loadTokens(): StoredTokens | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed: unknown = JSON.parse(raw);
    if (
      isRecord(parsed) &&
      typeof parsed["access_token"] === "string" &&
      typeof parsed["refresh_token"] === "string"
    ) {
      return {
        access_token: parsed["access_token"],
        refresh_token: parsed["refresh_token"],
      };
    }
    return null;
  } catch {
    return null;
  }
}

export function saveTokens(tokens: StoredTokens): void {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(tokens));
}

export function clearTokens(): void {
  localStorage.removeItem(STORAGE_KEY);
}
