const vi = {
  nav: "Bạn đồng hành",
  pageTitle: "Bạn đồng hành",
  pageSubtitle:
    "Bật chia sẻ để khám phá thành viên có sở thích tương đồng cùng điểm phù hợp từ AI.",
  access: {
    signInTitle: "Vui lòng đăng nhập",
    signInBody:
      "Bạn cần đăng nhập bằng tài khoản thành viên đang hoạt động để sử dụng tính năng tìm bạn đồng hành.",
    signInAction: "Đăng nhập",
    forbiddenTitle: "Không có quyền truy cập",
    forbiddenBody:
      "Tính năng tìm bạn đồng hành chỉ dành cho tài khoản thành viên đang hoạt động.",
  },
  consent: {
    heading: "Trạng thái tham gia",
    loading: "Đang kiểm tra trạng thái tham gia...",
    optedIn: "Đã tham gia",
    optedOut: "Chưa tham gia",
    optedInSince: "Đã tham gia từ {time}",
    optedOutDescription:
      "Bạn hiện đang ẩn khỏi danh sách ứng viên. Tham gia để xem điểm phù hợp từ AI.",
    optInAction: "Tham gia tìm bạn đồng hành",
    optOutAction: "Ngừng tham gia",
    optingIn: "Đang cập nhật...",
    optingOut: "Đang hủy tham gia...",
    missingInterests:
      "Bạn cần thêm ít nhất một thẻ sở thích trước khi tham gia hoặc xem điểm phù hợp.",
    updateInterests: "Cập nhật sở thích",
    loadError: "Không thể tải trạng thái tham gia. Vui lòng thử lại.",
    updateError: "Không thể cập nhật trạng thái tham gia. Vui lòng thử lại.",
    retry: "Thử lại",
    announcedOptIn: "Đã bật tham gia tìm bạn đồng hành.",
    announcedOptOut:
      "Đã ngừng tham gia tìm bạn đồng hành. Danh sách đã chặn của bạn vẫn được giữ nguyên.",
    optOutBlocksNote:
      "Các thành viên bạn đã chặn vẫn được giữ nguyên khi bạn ngừng và tham gia lại.",
  },
  tabs: {
    label: "Danh mục bạn đồng hành",
    candidates: "Ứng viên phù hợp",
    blocked: "Đã chặn",
  },
  candidates: {
    loading: "Đang tính điểm phù hợp bằng AI...",
    emptyTitle: "Chưa có ứng viên phù hợp",
    emptyBody:
      "Hiện chưa có thành viên nào khác đủ điều kiện hiển thị. Hãy thử làm mới sau.",
    refresh: "Làm mới",
    loadMore: "Tải thêm",
    loadingMore: "Đang tải thêm...",
    matchChip: "{score}% phù hợp",
    viewProfile: "Xem hồ sơ",
    block: "Chặn",
    report: "Báo cáo",
    unavailableTitle: "Tạm thời không thể tính điểm phù hợp",
    unavailableBody:
      "Dịch vụ chấm điểm đang tạm gián đoạn. Vui lòng thử lại sau ít phút.",
    loadMoreUnavailable:
      "Không thể tải thêm ứng viên lúc này. Các ứng viên đã tải vẫn được giữ nguyên.",
    tryAgain: "Thử lại",
    recheckDropped:
      "Một số ứng viên đã thay đổi trạng thái trong lúc chấm điểm và đã được ẩn khỏi trang này.",
    genericError: "Không thể tải danh sách ứng viên. Vui lòng thử lại.",
    consentRequired:
      "Bạn cần bật tham gia tìm bạn đồng hành để xem danh sách ứng viên.",
    interestsRequired:
      "Bạn cần có ít nhất một thẻ sở thích để xem điểm phù hợp.",
  },
  profile: {
    title: "Hồ sơ ứng viên",
    close: "Đóng",
    emailLabel: "Email liên hệ",
    interestsLabel: "Sở thích",
  },
  blocked: {
    loading: "Đang tải danh sách đã chặn...",
    emptyTitle: "Chưa chặn thành viên nào",
    emptyBody: "Những thành viên bạn chặn sẽ xuất hiện tại đây.",
    blockedAt: "Đã chặn lúc {time}",
    unblock: "Bỏ chặn",
    unblocking: "Đang bỏ chặn...",
    loadError: "Không thể tải danh sách đã chặn. Vui lòng thử lại.",
    unblockError: "Không thể bỏ chặn thành viên này. Vui lòng thử lại.",
    retry: "Thử lại",
    announcedUnblock: "Đã bỏ chặn {name}.",
  },
  blockDialog: {
    title: "Chặn {name}?",
    description:
      "Hai bạn sẽ bị ẩn khỏi danh sách ứng viên của nhau. Thao tác này riêng tư (không gửi thông báo), được giữ nguyên khi ngừng/tham gia lại và không ảnh hưởng nhóm, lịch trình hay bài viết.",
    confirm: "Xác nhận chặn",
    confirming: "Đang chặn...",
    cancel: "Hủy",
    error: "Không thể chặn thành viên này. Vui lòng thử lại.",
    notFound: "Không tìm thấy thành viên này.",
    announcedBlock: "Đã chặn {name}.",
  },
  reportDialog: {
    title: "Báo cáo {name}",
    description:
      "Báo cáo được lưu trữ để quản trị viên xem xét. Thành viên bị báo cáo sẽ không bị chặn, không bị tạm khóa và không nhận thông báo.",
    reasonLabel: "Lý do báo cáo",
    reasonPlaceholder: "Mô tả ngắn gọn vấn đề bạn gặp phải...",
    counter: "{count} / {max}",
    submit: "Gửi báo cáo",
    submitting: "Đang gửi...",
    retry: "Thử lại gửi báo cáo",
    cancel: "Hủy",
    close: "Đóng",
    validationRequired: "Vui lòng nhập lý do báo cáo.",
    validationTooLong: "Lý do báo cáo tối đa 500 ký tự.",
    networkError:
      "Mất kết nối mạng. Nội dung và mã chống trùng đã được giữ nguyên để bạn thử lại an toàn.",
    keyReused:
      "Mã yêu cầu đã được dùng cho nội dung khác. Vui lòng mở lại hộp thoại.",
    notFound: "Không tìm thấy thành viên này.",
    genericError: "Không thể gửi báo cáo. Vui lòng thử lại.",
    success: "Đã gửi báo cáo (mã: {reportId}).",
  },
  interestsTouchpoint: {
    message:
      "Thẻ sở thích được dùng để bật tính năng tìm bạn đồng hành. Nếu xóa hết thẻ, việc chấm điểm ứng viên sẽ tạm dừng.",
    link: "Mở Bạn đồng hành",
  },
  adminReports: {
    navLabel: "Báo cáo thành viên",
    title: "Báo cáo thành viên",
    subtitle:
      "Danh sách chỉ đọc các báo cáo thành viên đã gửi, sắp xếp mới nhất trước.",
    readOnlyChip: "Chế độ chỉ đọc",
    accessSignInBody:
      "Đăng nhập bằng tài khoản quản trị viên đang hoạt động để xem báo cáo thành viên.",
    accessForbiddenBody:
      "Chỉ quản trị viên đang hoạt động mới có quyền xem danh sách báo cáo thành viên.",
    filterHeading: "Lọc báo cáo",
    reporterIdLabel: "Mã người báo cáo (UUID)",
    reporterIdPlaceholder: "Ví dụ: 4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
    reportedMemberIdLabel: "Mã thành viên bị báo cáo (UUID)",
    reportedMemberIdPlaceholder: "Ví dụ: 9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
    applyFilters: "Áp dụng bộ lọc",
    clearFilters: "Xóa bộ lọc",
    invalidQueryError:
      "Bộ lọc hoặc tham số phân trang không hợp lệ. Vui lòng nhập đúng định dạng UUID.",
    loadError: "Không thể tải danh sách báo cáo thành viên.",
    tryAgain: "Thử lại",
    loading: "Đang tải danh sách báo cáo...",
    emptyTitle: "Chưa có báo cáo thành viên nào",
    emptyBody: "Không tìm thấy báo cáo nào khớp với bộ lọc hiện tại.",
    loadMore: "Tải thêm",
    loadingMore: "Đang tải thêm...",
    reportIdLabel: "Mã báo cáo",
    reportedAtLabel: "Thời gian báo cáo",
    reporterLabel: "Người báo cáo",
    reportedMemberLabel: "Thành viên bị báo cáo",
    reasonLabel: "Lý do báo cáo",
    accountIdLabel: "Mã tài khoản",
    loadedAnnouncement: "Đã tải {count} báo cáo thành viên.",
    filtersClearedAnnouncement: "Đã xóa bộ lọc báo cáo thành viên.",
  },
};

const en: typeof vi = {
  nav: "Companions",
  pageTitle: "Companions",
  pageSubtitle:
    "Opt in to discover fellow members with shared interests and on-demand AI match scores.",
  access: {
    signInTitle: "Sign in required",
    signInBody:
      "Sign in with an active member account to use companion matching.",
    signInAction: "Sign in",
    forbiddenTitle: "Access denied",
    forbiddenBody:
      "Companion matching is available only to active member accounts.",
  },
  consent: {
    heading: "Matching status",
    loading: "Checking matching status...",
    optedIn: "Opted in",
    optedOut: "Opted out",
    optedInSince: "Opted in since {time}",
    optedOutDescription:
      "You are currently hidden from candidate lists. Opt in to view AI match scores.",
    optInAction: "Opt in to matching",
    optOutAction: "Opt out",
    optingIn: "Updating...",
    optingOut: "Opting out...",
    missingInterests:
      "Add at least one interest tag before opting in or viewing match scores.",
    updateInterests: "Update interests",
    loadError: "Could not load matching status. Please try again.",
    updateError: "Could not update matching status. Please try again.",
    retry: "Try again",
    announcedOptIn: "Opted in to companion matching.",
    announcedOptOut:
      "Opted out of companion matching. Your outgoing blocks remain intact.",
    optOutBlocksNote:
      "Existing outgoing blocks remain intact when you opt out and opt back in.",
  },
  tabs: {
    label: "Companion matching sections",
    candidates: "Candidates",
    blocked: "Blocked",
  },
  candidates: {
    loading: "Calculating AI match scores...",
    emptyTitle: "No eligible candidates",
    emptyBody:
      "There are no other eligible members to show right now. Try refreshing later.",
    refresh: "Refresh",
    loadMore: "Load more",
    loadingMore: "Loading more...",
    matchChip: "{score}% match",
    viewProfile: "View profile",
    block: "Block",
    report: "Report",
    unavailableTitle: "Scoring is temporarily unavailable",
    unavailableBody:
      "The scoring service is temporarily unavailable. Please try again shortly.",
    loadMoreUnavailable:
      "Could not load more candidates right now. Previously loaded candidates are preserved.",
    tryAgain: "Try again",
    recheckDropped:
      "Some candidates changed eligibility during scoring and were omitted from this page.",
    genericError: "Could not load candidates. Please try again.",
    consentRequired: "Opt in to companion matching to view candidates.",
    interestsRequired: "Add at least one interest tag to view match scores.",
  },
  profile: {
    title: "Candidate profile",
    close: "Close",
    emailLabel: "Contact email",
    interestsLabel: "Interests",
  },
  blocked: {
    loading: "Loading blocked members...",
    emptyTitle: "No blocked members",
    emptyBody: "Members you block will appear here.",
    blockedAt: "Blocked {time}",
    unblock: "Unblock",
    unblocking: "Unblocking...",
    loadError: "Could not load blocked members. Please try again.",
    unblockError: "Could not unblock this member. Please try again.",
    retry: "Try again",
    announcedUnblock: "Unblocked {name}.",
  },
  blockDialog: {
    title: "Block {name}?",
    description:
      "You will both be excluded from each other's candidate lists. This is private (no notification), survives opt-out/opt-in, and does not affect groups, planning, or posts.",
    confirm: "Confirm block",
    confirming: "Blocking...",
    cancel: "Cancel",
    error: "Could not block this member. Please try again.",
    notFound: "This member could not be found.",
    announcedBlock: "Blocked {name}.",
  },
  reportDialog: {
    title: "Report {name}",
    description:
      "Reports are stored for administrator review. The reported member is not blocked, suspended, or notified.",
    reasonLabel: "Report reason",
    reasonPlaceholder: "Briefly describe the issue...",
    counter: "{count} / {max}",
    submit: "Submit report",
    submitting: "Submitting...",
    retry: "Retry submission",
    cancel: "Cancel",
    close: "Close",
    validationRequired: "Enter a report reason.",
    validationTooLong: "Report reason must be at most 500 characters.",
    networkError:
      "Network connection lost. Your draft and retry key are preserved for safe retry.",
    keyReused:
      "This request key was already used for different content. Please reopen the dialog.",
    notFound: "This member could not be found.",
    genericError: "Could not submit report. Please try again.",
    success: "Report submitted (ID: {reportId}).",
  },
  interestsTouchpoint: {
    message:
      "Interest tags power companion matching. Clearing all tags pauses candidate scoring.",
    link: "Open Companions",
  },
  adminReports: {
    navLabel: "Member reports",
    title: "Member reports",
    subtitle:
      "Read-only list of submitted member reports, ordered newest first.",
    readOnlyChip: "Read-only view",
    accessSignInBody:
      "Sign in with an active administrator account to inspect member reports.",
    accessForbiddenBody:
      "Only active administrators can inspect member reports.",
    filterHeading: "Filter reports",
    reporterIdLabel: "Reporter ID (UUID)",
    reporterIdPlaceholder: "Example: 4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
    reportedMemberIdLabel: "Reported member ID (UUID)",
    reportedMemberIdPlaceholder:
      "Example: 9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
    applyFilters: "Apply filters",
    clearFilters: "Clear filters",
    invalidQueryError:
      "Invalid filter or pagination parameter. Provide valid UUID values.",
    loadError: "Could not load member reports.",
    tryAgain: "Try again",
    loading: "Loading member reports...",
    emptyTitle: "No member reports found",
    emptyBody: "No reports match the current filters.",
    loadMore: "Load more",
    loadingMore: "Loading more...",
    reportIdLabel: "Report ID",
    reportedAtLabel: "Reported at",
    reporterLabel: "Reporter",
    reportedMemberLabel: "Reported member",
    reasonLabel: "Reason",
    accountIdLabel: "Account ID",
    loadedAnnouncement: "Loaded {count} member reports.",
    filtersClearedAnnouncement: "Cleared member report filters.",
  },
};

export const matchingMessages = { vi, en } as const;

export function formatMatchingMessage(
  template: string,
  values: Record<string, string | number>,
): string {
  return template.replace(/\{(\w+)\}/g, (_, key: string) =>
    String(values[key] ?? `{${key}}`),
  );
}
