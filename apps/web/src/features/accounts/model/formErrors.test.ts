import { describe, expect, it, vi } from "vitest";
import { applyProblemFieldErrors } from "./formErrors";

describe("applyProblemFieldErrors", () => {
  it("maps matching JSON pointers to form errors and focuses the first matched field", () => {
    const setError = vi.fn();
    const setFocus = vi.fn();

    const applied = applyProblemFieldErrors<{
      email: string;
      password: string;
    }>(
      [
        { pointer: "/unknown", code: "invalid", message: "Ignored" },
        { pointer: "/password", code: "invalid", message: "Bad password" },
        { pointer: "/email", code: "invalid", message: "Bad email" },
      ],
      { "/email": "email", "/password": "password" },
      setError,
      setFocus,
    );

    expect(applied).toBe(true);
    expect(setError).toHaveBeenCalledTimes(2);
    expect(setError).toHaveBeenNthCalledWith(1, "password", {
      type: "server",
      message: "Bad password",
    });
    expect(setError).toHaveBeenNthCalledWith(2, "email", {
      type: "server",
      message: "Bad email",
    });
    expect(setFocus).toHaveBeenCalledTimes(1);
    expect(setFocus).toHaveBeenCalledWith("password");
  });

  it("returns false without focusing when no pointer matches", () => {
    const setError = vi.fn();
    const setFocus = vi.fn();

    const applied = applyProblemFieldErrors<{ email: string }>(
      [{ pointer: "/other", code: "invalid", message: "Nope" }],
      { "/email": "email" },
      setError,
      setFocus,
    );

    expect(applied).toBe(false);
    expect(setError).not.toHaveBeenCalled();
    expect(setFocus).not.toHaveBeenCalled();
  });
});
