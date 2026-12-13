import { z } from "zod";

// The publishing feature reads only the fields its screens use. Objects are
// not strict, so other fields of a real body never cause a rejection.

/**
 * Moment content as stored. It is checked here only as a document object:
 * the renderer keeps the supported subset and shows everything else inert,
 * so one unsupported node never fails a whole feed page.
 */
export const richTextDocumentSchema = z.looseObject({
  type: z.string(),
});

const authorSchema = z.object({
  displayName: z.string().min(1),
  // An avatar that is not an http(s) address falls back to the default one.
  avatarUrl: z
    .url({ protocol: /^https?$/ })
    .nullable()
    .catch(null),
});

const postViewerSchema = z.object({
  likedByMe: z.boolean(),
  canEdit: z.boolean(),
  canWithdraw: z.boolean(),
});

export const promotionImageSchema = z.object({
  imageId: z.uuid(),
  url: z.url({ protocol: /^https?$/ }),
});

export const postSchema = z.object({
  postId: z.uuid(),
  kind: z.enum(["moment", "promotion"]),
  revision: z.number().int().min(1),
  author: authorSchema,
  content: richTextDocumentSchema,
  images: z.array(promotionImageSchema).max(4).optional(),
  publishedAt: z.iso.datetime({ offset: true }),
  editedAt: z.iso.datetime({ offset: true }).nullable(),
  likeCount: z.number().int().min(0),
  commentCount: z.number().int().min(0),
  viewer: postViewerSchema.nullable(),
});

export const postPageSchema = z.object({
  items: z.array(postSchema).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export const likeStateSchema = z.object({
  postId: z.uuid(),
  likeCount: z.number().int().min(0),
  likedByMe: z.boolean(),
});

export const commentSchema = z.object({
  commentId: z.uuid(),
  text: z.string(),
  author: authorSchema,
  createdAt: z.iso.datetime({ offset: true }),
  viewer: z.object({ canDelete: z.boolean() }).nullable(),
});

export const commentPageSchema = z.object({
  items: z.array(commentSchema).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export const commentWriteSchema = commentSchema;

export const promotionStateSchema = z.enum([
  "pending_review",
  "published",
  "rejected",
  "withdrawn",
  "removed",
]);

export const moderationDecisionSchema = z.enum(["approve", "reject", "remove"]);

export const businessModerationEventSchema = z.object({
  id: z.uuid(),
  revision: z.number().int().min(1),
  decision: moderationDecisionSchema,
  recordedAt: z.iso.datetime({ offset: true }),
  reason: z.string().nullable().optional(),
});

export const businessPromotionSummarySchema = z.object({
  postId: z.uuid(),
  revision: z.number().int().min(1),
  state: promotionStateSchema,
  content: richTextDocumentSchema,
  images: z.array(promotionImageSchema).max(4),
  createdAt: z.iso.datetime({ offset: true }),
  submittedAt: z.iso.datetime({ offset: true }),
  publishedAt: z.iso.datetime({ offset: true }).nullable(),
  latestDecision: businessModerationEventSchema.nullable(),
});

export const businessPromotionPageSchema = z.object({
  items: z.array(businessPromotionSummarySchema).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export const businessPromotionDetailSchema = z.object({
  postId: z.uuid(),
  revision: z.number().int().min(1),
  state: promotionStateSchema,
  content: richTextDocumentSchema,
  images: z.array(promotionImageSchema).max(4),
  createdAt: z.iso.datetime({ offset: true }),
  submittedAt: z.iso.datetime({ offset: true }),
  publishedAt: z.iso.datetime({ offset: true }).nullable(),
  moderationHistory: z.array(businessModerationEventSchema),
});

export const promotionAuthorSchema = z.object({
  accountId: z.uuid(),
  displayName: z.string().min(1),
  avatarUrl: z.string().nullable().optional(),
  status: z.enum(["active", "suspended"]),
});

export const adminModerationActorSchema = z.looseObject({
  accountId: z.uuid(),
  displayName: z.string().min(1),
});

export const adminModerationEventSchema = z.object({
  id: z.uuid(),
  revision: z.number().int().min(1),
  decision: moderationDecisionSchema,
  recordedAt: z.iso.datetime({ offset: true }),
  reason: z.string().nullable().optional(),
  actedBy: adminModerationActorSchema,
});

export const promotionRevisionItemSchema = z.object({
  revision: z.number().int().min(1),
  content: richTextDocumentSchema,
  images: z.array(promotionImageSchema).max(4),
  submittedAt: z.iso.datetime({ offset: true }),
});

export const adminPromotionSummarySchema = z.object({
  postId: z.uuid(),
  revision: z.number().int().min(1),
  state: promotionStateSchema,
  author: promotionAuthorSchema,
  content: richTextDocumentSchema,
  images: z.array(promotionImageSchema).max(4),
  createdAt: z.iso.datetime({ offset: true }),
  submittedAt: z.iso.datetime({ offset: true }),
  publishedAt: z.iso.datetime({ offset: true }).nullable(),
  latestDecision: adminModerationEventSchema.nullable(),
});

export const adminPromotionPageSchema = z.object({
  items: z.array(adminPromotionSummarySchema).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export const adminPromotionDetailSchema = z.object({
  postId: z.uuid(),
  revision: z.number().int().min(1),
  state: promotionStateSchema,
  author: promotionAuthorSchema,
  createdAt: z.iso.datetime({ offset: true }),
  submittedAt: z.iso.datetime({ offset: true }),
  publishedAt: z.iso.datetime({ offset: true }).nullable(),
  revisions: z.array(promotionRevisionItemSchema).min(1),
  moderationHistory: z.array(adminModerationEventSchema),
});

export type RichTextDocument = z.infer<typeof richTextDocumentSchema>;
export type PromotionImage = z.infer<typeof promotionImageSchema>;
export type PromotionState = z.infer<typeof promotionStateSchema>;
export type ModerationDecision = z.infer<typeof moderationDecisionSchema>;
export type BusinessModerationEvent = z.infer<
  typeof businessModerationEventSchema
>;
export type BusinessPromotionSummary = z.infer<
  typeof businessPromotionSummarySchema
>;
export type BusinessPromotionPage = z.infer<typeof businessPromotionPageSchema>;
export type BusinessPromotionDetail = z.infer<
  typeof businessPromotionDetailSchema
>;
export type PromotionAuthor = z.infer<typeof promotionAuthorSchema>;
export type AdminModerationActor = z.infer<typeof adminModerationActorSchema>;
export type AdminModerationEvent = z.infer<typeof adminModerationEventSchema>;
export type PromotionRevisionItem = z.infer<typeof promotionRevisionItemSchema>;
export type AdminPromotionSummary = z.infer<typeof adminPromotionSummarySchema>;
export type AdminPromotionPage = z.infer<typeof adminPromotionPageSchema>;
export type AdminPromotionDetail = z.infer<typeof adminPromotionDetailSchema>;
export type Post = z.infer<typeof postSchema>;
export type PostPage = z.infer<typeof postPageSchema>;
export type LikeState = z.infer<typeof likeStateSchema>;
export type Comment = z.infer<typeof commentSchema>;
export type CommentPage = z.infer<typeof commentPageSchema>;
