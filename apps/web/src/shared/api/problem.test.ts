import { describe, expect, it } from "vitest";
import { parseProblemResponse } from "./problem";

function problemResponse(body: unknown, status: number) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/problem+json" },
  });
}

describe("problem decoding", () => {
  it("keeps extension members that the contract adds to a problem", async () => {
    const error = await parseProblemResponse(
      problemResponse(
        {
          type: "urn:tripmind:problem:invalid-place-query",
          title: "Search filters could not be accepted",
          status: 400,
          detail: "Correct the listed filters and try again.",
          invalidParameters: [
            { name: "type", code: "unknownValue", message: "Unknown." },
          ],
        },
        400,
      ),
    );

    expect(error.problem.type).toBe("urn:tripmind:problem:invalid-place-query");
    expect(error.problem.invalidParameters).toEqual([
      { name: "type", code: "unknownValue", message: "Unknown." },
    ]);
  });

  it("still decodes account field errors", async () => {
    const error = await parseProblemResponse(
      problemResponse(
        {
          type: "urn:tripmind:problem:invalid-input",
          title: "Request fields could not be accepted",
          status: 422,
          detail: "Check the highlighted fields.",
          errors: [
            { pointer: "/password", code: "weakPassword", message: "Weak." },
          ],
        },
        422,
      ),
    );

    expect(error.status).toBe(422);
    expect(error.problem.errors).toEqual([
      { pointer: "/password", code: "weakPassword", message: "Weak." },
    ]);
  });

  it("still falls back to a generic problem for a body that is not a problem", async () => {
    const error = await parseProblemResponse(
      new Response("oops", { status: 502, statusText: "Bad Gateway" }),
    );

    expect(error.problem.type).toBe("about:blank");
    expect(error.status).toBe(502);
  });
});
