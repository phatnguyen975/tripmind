import type { SupportedLocale } from "@/shared/i18n";

/** Text whose wording depends on a count. */
export interface CountForms {
  one: string;
  other: string;
}

const vi = {
  nav: "Khoảnh khắc",
  loading: "Đang tải…",
  tryAgain: "Thử lại",
  close: "Đóng",
  withdraw: "Gỡ khoảnh khắc",

  feedTitle: "Khoảnh khắc",
  feedIntro: "Những khoảnh khắc du lịch mới nhất ở Thành phố Hồ Chí Minh.",
  feedLabel: "Khoảnh khắc",
  showMore: "Xem thêm",
  allShown: "Đã hiển thị tất cả.",
  emptyTitle: "Chưa có khoảnh khắc nào",
  emptyBody: "Hãy là người đầu tiên chia sẻ một khoảnh khắc du lịch.",
  errorTitle: "Không tải được khoảnh khắc",
  errorBody: "Đã có lỗi khi kết nối. Hãy thử lại.",
  edited: "Đã sửa {time}",
  promoted: "Quảng bá",
  galleryImageLabel: "Ảnh {index} / {total} của {name}",
  lightboxTitle: "Xem ảnh của {name}",
  lightboxPrevious: "Ảnh trước",
  lightboxNext: "Ảnh tiếp theo",

  like: "Thích",
  comment: "Bình luận",
  likeLabel: {
    one: "Thích khoảnh khắc của {name}, {count} lượt thích",
    other: "Thích khoảnh khắc của {name}, {count} lượt thích",
  } satisfies CountForms,
  promotionLikeLabel: {
    one: "Thích bài quảng bá của {name}, {count} lượt thích",
    other: "Thích bài quảng bá của {name}, {count} lượt thích",
  } satisfies CountForms,
  commentLabel: {
    one: "Bình luận về khoảnh khắc của {name}, {count} bình luận",
    other: "Bình luận về khoảnh khắc của {name}, {count} bình luận",
  } satisfies CountForms,
  promotionCommentLabel: {
    one: "Bình luận về bài quảng bá của {name}, {count} bình luận",
    other: "Bình luận về bài quảng bá của {name}, {count} bình luận",
  } satisfies CountForms,
  toComments: {
    one: "Đến phần bình luận, {count} bình luận",
    other: "Đến phần bình luận, {count} bình luận",
  } satisfies CountForms,
  liked: "Đã thích.",
  unliked: "Đã bỏ thích.",
  actionFailed: "Không thực hiện được. Hãy thử lại.",
  ineligible: "Tài khoản của bạn không thể thực hiện thao tác này.",

  back: "Khoảnh khắc",
  commentsTitle: "Bình luận",
  noComments: "Chưa có bình luận nào.",
  commentsError: "Không tải được bình luận.",
  commentField: "Viết bình luận",
  commentInvalid: "Nhập từ 1 đến 1.000 ký tự.",
  send: "Gửi",
  sending: "Đang gửi…",
  commentSent: "Đã gửi bình luận.",
  deleteComment: "Xóa",
  yourComment: "bình luận của bạn",
  deleteCommentTitle: "Xóa bình luận này?",
  deleteCommentDescription: "Bình luận sẽ bị xóa vĩnh viễn.",
  commentDeleted: "Đã xóa bình luận.",
  cancelCommentDelete: "Hủy",
  postDocumentTitle: "{name} · Khoảnh khắc",
  notFoundTitle: "Không tìm thấy khoảnh khắc",
  notFoundBody: "Khoảnh khắc này không còn hiển thị.",

  signInPromptTitle: "Đăng nhập để tiếp tục",
  signInPromptBody:
    "Bạn cần đăng nhập để thích, bình luận hoặc chia sẻ khoảnh khắc. Bạn vẫn có thể xem khoảnh khắc mà không cần đăng nhập.",
  signIn: "Đăng nhập",
  notNow: "Để sau",
  promotionsNav: "Quảng bá",
  promotions: {
    pageTitle: "Quản lý bài quảng bá",
    pageSubtitle:
      "Tạo, chỉnh sửa và theo dõi trạng thái duyệt các bài quảng bá của doanh nghiệp.",
    accessDeniedTitle: "Không có quyền truy cập",
    accessDeniedBody:
      "Trang quản lý bài quảng bá chỉ khả dụng cho tài khoản doanh nghiệp đang hoạt động.",
    signInPromptBody:
      "Đăng nhập bằng tài khoản doanh nghiệp đang hoạt động để quản lý bài quảng bá.",
    filterLabel: "Lọc theo trạng thái",
    filters: {
      all: "Tất cả",
      pending_review: "Chờ duyệt",
      published: "Đã đăng",
      rejected: "Bị từ chối",
      withdrawn: "Đã rút lại",
      removed: "Đã gỡ",
    },
    states: {
      pending_review: "Chờ duyệt",
      published: "Đã đăng",
      rejected: "Bị từ chối",
      withdrawn: "Đã rút lại",
      removed: "Đã gỡ",
    },
    decisions: {
      approve: "Đã duyệt",
      reject: "Từ chối",
      remove: "Đã gỡ",
    },
    revisionLabel: "Phiên bản {revision}",
    submittedAt: "Gửi lúc {time}",
    publishedAt: "Đăng lúc {time}",
    latestDecisionLabel: "Quyết định gần nhất: {decision}",
    viewDetails: "Xem chi tiết",
    emptyTitle: "Chưa có bài quảng bá nào",
    emptyBody: "Hãy tạo bài quảng bá đầu tiên để gửi kiểm duyệt.",
    emptyFilteredTitle: "Không có bài quảng bá phù hợp",
    emptyFilteredBody: "Không tìm thấy bài quảng bá nào ở trạng thái đã chọn.",
    clearFilter: "Xóa bộ lọc",
    loadMore: "Tải thêm",
    loadingMore: "Đang tải thêm…",
    loadError: "Không thể tải danh sách bài quảng bá.",
    retry: "Thử lại",
  },
};

type PublishingMessages = typeof vi;

const en: PublishingMessages = {
  nav: "Moments",
  loading: "Loading…",
  tryAgain: "Try again",
  close: "Close",
  withdraw: "Withdraw moment",

  feedTitle: "Moments",
  feedIntro: "The latest travel moments from Ho Chi Minh City.",
  feedLabel: "Moments",
  showMore: "Show more",
  allShown: "Everything is shown.",
  emptyTitle: "No moments yet",
  emptyBody: "Be the first to share a travel moment.",
  errorTitle: "Moments could not be loaded",
  errorBody: "Something went wrong with the connection. Try again.",
  edited: "Edited {time}",
  promoted: "Promoted",
  galleryImageLabel: "Photo {index} of {total} by {name}",
  lightboxTitle: "Photos by {name}",
  lightboxPrevious: "Previous",
  lightboxNext: "Next",

  like: "Like",
  comment: "Comment",
  likeLabel: {
    one: "Like {name}'s moment, {count} like",
    other: "Like {name}'s moment, {count} likes",
  },
  promotionLikeLabel: {
    one: "Like {name}'s promotion, {count} like",
    other: "Like {name}'s promotion, {count} likes",
  },
  commentLabel: {
    one: "Comment on {name}'s moment, {count} comment",
    other: "Comment on {name}'s moment, {count} comments",
  },
  promotionCommentLabel: {
    one: "Comment on {name}'s promotion, {count} comment",
    other: "Comment on {name}'s promotion, {count} comments",
  },
  toComments: {
    one: "Go to comments, {count} comment",
    other: "Go to comments, {count} comments",
  },
  liked: "Liked.",
  unliked: "Like removed.",
  actionFailed: "That did not work. Try again.",
  ineligible: "Your account cannot do this.",

  back: "Moments",
  commentsTitle: "Comments",
  noComments: "No comments yet.",
  commentsError: "Comments could not be loaded.",
  commentField: "Write a comment",
  commentInvalid: "Enter between 1 and 1,000 characters.",
  send: "Send",
  sending: "Sending…",
  commentSent: "Comment sent.",
  deleteComment: "Delete",
  yourComment: "your comment",
  deleteCommentTitle: "Delete this comment?",
  deleteCommentDescription: "This comment will be permanently deleted.",
  commentDeleted: "Comment deleted.",
  cancelCommentDelete: "Cancel",
  postDocumentTitle: "{name} · Moments",
  notFoundTitle: "Moment not found",
  notFoundBody: "This moment is no longer shown.",

  signInPromptTitle: "Sign in to continue",
  signInPromptBody:
    "Sign in to like, comment on or share moments. You can keep reading moments without signing in.",
  signIn: "Sign in",
  notNow: "Not now",
  promotionsNav: "Promotions",
  promotions: {
    pageTitle: "Business promotions",
    pageSubtitle:
      "Create, edit, and track moderation status for your business promotional posts.",
    accessDeniedTitle: "Access denied",
    accessDeniedBody:
      "The promotional workspace is only available to active business accounts.",
    signInPromptBody:
      "Sign in with an active business account to manage promotional posts.",
    filterLabel: "Filter by status",
    filters: {
      all: "All",
      pending_review: "Pending review",
      published: "Published",
      rejected: "Rejected",
      withdrawn: "Withdrawn",
      removed: "Removed",
    },
    states: {
      pending_review: "Pending review",
      published: "Published",
      rejected: "Rejected",
      withdrawn: "Withdrawn",
      removed: "Removed",
    },
    decisions: {
      approve: "Approved",
      reject: "Rejected",
      remove: "Removed",
    },
    revisionLabel: "Revision {revision}",
    submittedAt: "Submitted {time}",
    publishedAt: "Published {time}",
    latestDecisionLabel: "Latest decision: {decision}",
    viewDetails: "View details",
    emptyTitle: "No promotions yet",
    emptyBody: "Create your first promotional post to submit for review.",
    emptyFilteredTitle: "No matching promotions",
    emptyFilteredBody: "No promotions match the selected status filter.",
    clearFilter: "Clear filter",
    loadMore: "Load more",
    loadingMore: "Loading more…",
    loadError: "Could not load promotions.",
    retry: "Try again",
  },
};

export const publishingMessages: Record<SupportedLocale, PublishingMessages> = {
  vi,
  en,
};
