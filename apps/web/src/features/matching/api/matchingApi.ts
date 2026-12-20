import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import {
  blockedMemberPageSchema,
  blockedMemberSchema,
  matchingCandidatePageSchema,
  matchingConsentSchema,
  memberReportSchema,
  type BlockedMember,
  type BlockedMemberPage,
  type MatchingCandidatePage,
  type MatchingConsent,
  type MemberReport,
} from "./matchingSchemas";

export interface MatchingRequestOptions {
  locale: SupportedLocale;
  signal?: AbortSignal;
}

export interface ListMatchingOptions extends MatchingRequestOptions {
  limit?: number | null;
  cursor?: string | null;
}

export interface SubmitMemberReportInput {
  reportedMemberId: string;
  reason: string;
  idempotencyKey: string;
}

export const matchingQueryKeys = {
  all: (accountId: string) => ["matching", accountId] as const,
  consent: (accountId: string) => ["matching", accountId, "consent"] as const,
  candidates: (accountId: string) =>
    ["matching", accountId, "candidates"] as const,
  blocks: (accountId: string) => ["matching", accountId, "blocks"] as const,
};

function buildQueryPath(
  path: string,
  parameters: Record<string, string | number | null | undefined>,
): string {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(parameters)) {
    if (value !== null && value !== undefined && value !== "") {
      query.set(name, String(value));
    }
  }
  return query.size > 0 ? `${path}?${query}` : path;
}

export async function getMyMatchingConsent(
  client: HttpClient,
  { locale, signal }: MatchingRequestOptions,
): Promise<MatchingConsent> {
  return matchingConsentSchema.parse(
    await client.request<unknown>("/matching/consent", {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

export async function optInToMatching(
  client: HttpClient,
  { locale }: Pick<MatchingRequestOptions, "locale">,
): Promise<MatchingConsent> {
  return matchingConsentSchema.parse(
    await client.request<unknown>("/matching/consent", {
      method: "PUT",
      auth: true,
      headers: { "Accept-Language": locale },
    }),
  );
}

export async function optOutOfMatching(
  client: HttpClient,
  { locale }: Pick<MatchingRequestOptions, "locale">,
): Promise<MatchingConsent> {
  return matchingConsentSchema.parse(
    await client.request<unknown>("/matching/consent", {
      method: "DELETE",
      auth: true,
      headers: { "Accept-Language": locale },
    }),
  );
}

export async function listMatchingCandidates(
  client: HttpClient,
  { limit, cursor, locale, signal }: ListMatchingOptions,
): Promise<MatchingCandidatePage> {
  const path = buildQueryPath("/matching/candidates", { limit, cursor });
  return matchingCandidatePageSchema.parse(
    await client.request<unknown>(path, {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

export async function listMyMatchingBlocks(
  client: HttpClient,
  { limit, cursor, locale, signal }: ListMatchingOptions,
): Promise<BlockedMemberPage> {
  const path = buildQueryPath("/matching/blocks", { limit, cursor });
  return blockedMemberPageSchema.parse(
    await client.request<unknown>(path, {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

export async function blockMatchingMember(
  client: HttpClient,
  memberId: string,
  { locale }: Pick<MatchingRequestOptions, "locale">,
): Promise<BlockedMember> {
  return blockedMemberSchema.parse(
    await client.request<unknown>(
      `/matching/blocks/${encodeURIComponent(memberId)}`,
      {
        method: "PUT",
        auth: true,
        headers: { "Accept-Language": locale },
      },
    ),
  );
}

export async function unblockMatchingMember(
  client: HttpClient,
  memberId: string,
  { locale }: Pick<MatchingRequestOptions, "locale">,
): Promise<void> {
  await client.request<unknown>(
    `/matching/blocks/${encodeURIComponent(memberId)}`,
    {
      method: "DELETE",
      auth: true,
      headers: { "Accept-Language": locale },
    },
  );
}

export async function submitMemberReport(
  client: HttpClient,
  { reportedMemberId, reason, idempotencyKey }: SubmitMemberReportInput,
  { locale }: Pick<MatchingRequestOptions, "locale">,
): Promise<MemberReport> {
  return memberReportSchema.parse(
    await client.request<unknown>("/matching/reports", {
      method: "POST",
      auth: true,
      headers: {
        "Accept-Language": locale,
        "Idempotency-Key": idempotencyKey,
      },
      body: { reportedMemberId, reason },
    }),
  );
}
