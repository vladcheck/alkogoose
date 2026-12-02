import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/client";
import { friendlyError, GENERIC_ERROR } from "@/api/errors";

describe("friendlyError (R1: never render raw server/DB text)", () => {
  it("maps a Postgres leak to the generic message", () => {
    const err = new ApiError(
      400,
      "bad_request",
      'ERROR: column "shop_id" does not exist (SQLSTATE 42703)',
    );
    expect(friendlyError(err)).toBe(GENERIC_ERROR);
  });

  it("maps unknown codes to the generic message", () => {
    expect(friendlyError(new ApiError(500, "internal", "вайб сломался"))).toBe(GENERIC_ERROR);
    expect(friendlyError(new ApiError(400, "weird_new_code", "something new"))).toBe(GENERIC_ERROR);
  });

  it("keeps known user-facing codes mapped to Russian text", () => {
    expect(friendlyError(new ApiError(422, "underage", "age check"))).toMatch(/18 лет/);
    expect(friendlyError(new ApiError(401, "unauthorized", "nope"))).toMatch(
      /Неверный email или пароль/,
    );
    expect(friendlyError(new ApiError(401, "expired", "nope"))).toMatch(/Войдите/);
  });

  it("R3-N1: surfaces a clear bad_request message instead of the generic fallback", () => {
    const err = new ApiError(400, "bad_request", "price.amount_minor must be > 0");
    expect(friendlyError(err)).toBe("price.amount_minor must be > 0");
  });

  it("R3-N1: keeps the generic fallback for bad_request leaks and empty messages", () => {
    expect(
      friendlyError(new ApiError(400, "bad_request", 'ERROR: column "x" does not exist')),
    ).toBe(GENERIC_ERROR);
    expect(friendlyError(new ApiError(400, "bad_request", ""))).toBe(GENERIC_ERROR);
    expect(friendlyError(new ApiError(400, "bad_request", "HTTP 400"))).toBe(GENERIC_ERROR);
  });

  it("maps fetch failures to a network message", () => {
    expect(friendlyError(new TypeError("Failed to fetch"))).toMatch(/соединение|интернет/i);
  });
});
