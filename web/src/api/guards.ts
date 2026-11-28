/** Narrow `unknown` to a plain object map; fields remain `unknown` for per-field checks. */
export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
