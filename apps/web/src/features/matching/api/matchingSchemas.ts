import { z } from "zod";

// Objects are not strict, so additive fields from the backend never cause a
// rejection, and nothing outside the contract is retained.
export const matchingConsentSchema = z.object({
  optedIn: z.boolean(),
  optedInAt: z.iso.datetime({ offset: true }).nullable(),
  hasInterests: z.boolean(),
});

export const matchingCandidateSchema = z.object({
  memberId: z.uuid(),
  displayName: z.string().min(1).max(120),
  avatarUrl: z.string().url().max(2048).nullable(),
  email: z.email(),
  interestTags: z.array(z.string()),
  matchScore: z.number().int().min(0).max(100),
});

export const matchingCandidatePageSchema = z.object({
  items: z.array(matchingCandidateSchema).max(10),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export const blockedMemberSchema = z.object({
  memberId: z.uuid(),
  displayName: z.string().min(1).max(120),
  avatarUrl: z.string().url().max(2048).nullable(),
  blockedAt: z.iso.datetime({ offset: true }),
});

export const blockedMemberPageSchema = z.object({
  items: z.array(blockedMemberSchema).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export const memberReportSchema = z.object({
  reportId: z.uuid(),
  reportedMemberId: z.uuid(),
  reason: z.string().min(1).max(500),
  reportedAt: z.iso.datetime({ offset: true }),
});

export const adminMemberReportActorSchema = z.object({
  accountId: z.uuid(),
  displayName: z.string().min(1).max(120),
});

export const adminMemberReportSchema = z.object({
  reportId: z.uuid(),
  reason: z.string().min(1).max(500),
  reportedAt: z.iso.datetime({ offset: true }),
  reporter: adminMemberReportActorSchema,
  reportedMember: adminMemberReportActorSchema,
});

export const adminMemberReportPageSchema = z.object({
  items: z.array(adminMemberReportSchema).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export type MatchingConsent = z.infer<typeof matchingConsentSchema>;
export type MatchingCandidate = z.infer<typeof matchingCandidateSchema>;
export type MatchingCandidatePage = z.infer<typeof matchingCandidatePageSchema>;
export type BlockedMember = z.infer<typeof blockedMemberSchema>;
export type BlockedMemberPage = z.infer<typeof blockedMemberPageSchema>;
export type MemberReport = z.infer<typeof memberReportSchema>;
export type AdminMemberReportActor = z.infer<
  typeof adminMemberReportActorSchema
>;
export type AdminMemberReport = z.infer<typeof adminMemberReportSchema>;
export type AdminMemberReportPage = z.infer<typeof adminMemberReportPageSchema>;
