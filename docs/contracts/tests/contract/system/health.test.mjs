import test from "node:test";
import { assertResponse, liveRequest } from "../openapi-response.mjs";

test("GET /health conforms to OpenAPI", async () => {
  const response = await liveRequest("/health");
  await assertResponse("/health", "GET", response, 204);
});
