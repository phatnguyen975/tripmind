import { randomUUID } from "node:crypto";
import { getJourneyEnv } from "./journeyHarness.js";

/**
 * Minimal valid 1x1 PNG image bytes for real multipart promotional uploads
 * through the Go API and isolated R2 media stub.
 */
export const TINY_PNG_BYTES = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a8n8AAAAASUVORK5CYII=",
  "base64",
);

export interface PromotionImage {
  imageId: string;
  url: string;
  mimeType: string;
  sizeBytes: number;
}

export interface PromotionSummary {
  postId: string;
  revision: number;
  state: "pending_review" | "published" | "rejected" | "withdrawn" | "removed";
  content: Record<string, unknown>;
  images: PromotionImage[];
  createdAt: string;
  submittedAt: string;
  publishedAt: string | null;
  latestDecision?: {
    revision: number;
    decision: "approve" | "reject" | "remove";
    reason: string | null;
    decidedAt: string;
    actedBy?: { displayName: string; email?: string };
  } | null;
}

/**
 * Sends a multipart promotion creation request over HTTP for test setup.
 */
export async function createPromotionOverHttp(
  token: string,
  text: string,
  options: { withImage?: boolean; idempotencyKey?: string } = {},
): Promise<PromotionSummary> {
  const { apiUrl } = getJourneyEnv();
  const form = new FormData();
  form.set(
    "content",
    JSON.stringify({
      type: "doc",
      content: [{ type: "paragraph", content: [{ type: "text", text }] }],
    }),
  );
  if (options.withImage) {
    form.append(
      "images",
      new Blob([TINY_PNG_BYTES], { type: "image/png" }),
      "promo.png",
    );
  }
  const res = await fetch(`${apiUrl}/promotions`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
      "Idempotency-Key": options.idempotencyKey ?? randomUUID(),
    },
    body: form,
  });
  if (res.status !== 201) {
    throw new Error(
      `createPromotionOverHttp failed with status ${res.status}: ${await res.text()}`,
    );
  }
  return (await res.json()) as PromotionSummary;
}
