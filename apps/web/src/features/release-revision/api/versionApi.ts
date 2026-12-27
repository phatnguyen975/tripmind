import { z } from "zod";
import type { HttpClient } from "@/shared/api";

// The response schema of GET /version.
const backendBuildSchema = z.strictObject({
  apiVersion: z.string().regex(/^[0-9]+\.[0-9]+\.[0-9]+$/),
  revision: z.string().regex(/^([0-9a-f]{40}|dev)$/),
  shortRevision: z.string().regex(/^([0-9a-f]{8}|dev)$/),
  builtAt: z.iso.datetime().nullable(),
});

export type BackendBuild = z.infer<typeof backendBuildSchema>;

export const releaseRevisionQueryKeys = {
  version: ["release-revision", "version"] as const,
};

/** The build the backend runs now, never from a cache. */
export async function readBackendBuild(
  client: HttpClient,
  { signal }: { signal?: AbortSignal } = {},
): Promise<BackendBuild> {
  return backendBuildSchema.parse(
    await client.request<unknown>("/version", { cache: "no-store", signal }),
  );
}
