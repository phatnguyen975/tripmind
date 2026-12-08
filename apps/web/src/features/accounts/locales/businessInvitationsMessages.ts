export const businessInvitationMessages = {
  vi: {
    navLabel: "Lời mời doanh nghiệp",
    pageTitle: "Lời mời doanh nghiệp",
    documentTitle: "Lời mời doanh nghiệp — TripMind",
    pageSubtitle:
      "Tạo tài khoản doanh nghiệp và theo dõi trạng thái kích hoạt, gửi email.",
    inviteButton: "Mời doanh nghiệp",
    filtersLabel: "Bộ lọc danh sách",
    accountStatusLabel: "Trạng thái tài khoản",
    invitationStatusLabel: "Trạng thái lời mời",
    deliveryStateLabel: "Trạng thái gửi email",
    allOption: "Tất cả",
    clearFilters: "Xóa bộ lọc",
    showMore: "Xem thêm",
    loadingMore: "Đang tải thêm…",
    loadingList: "Đang tải danh sách lời mời doanh nghiệp…",
    retry: "Thử lại",
    tableRegionLabel: "Bảng danh sách lời mời doanh nghiệp",
    columns: {
      business: "Doanh nghiệp",
      accountStatus: "Tài khoản",
      invitationStatus: "Lời mời",
      deliveryState: "Gửi email",
      expiresAt: "Hết hạn",
      actions: "Thao tác",
    },
    accountStatuses: {
      pending_activation: "Chờ kích hoạt",
      active: "Đang hoạt động",
      suspended: "Tạm khóa",
    },
    invitationStatuses: {
      open: "Đang mở",
      expired: "Đã hết hạn",
      revoked: "Đã thu hồi",
      consumed: "Đã sử dụng",
    },
    deliveryStates: {
      pending: "Đang chờ gửi",
      sent: "Đã gửi",
      failed: "Gửi thất bại",
    },
    deliveryErrors: {
      provider_unavailable: "Dịch vụ email tạm thời không khả dụng",
      recipient_rejected: "Email người nhận bị từ chối",
      delivery_failed: "Không thể gửi email kích hoạt",
    } as Record<string, string>,
    reissueButton: "Gửi lại",
    reissuing: "Đang gửi lại…",
    revokeButton: "Thu hồi",
    revoking: "Đang thu hồi…",
    cooldownHint: (time: string) => `Có thể gửi lại sau ${time}`,
    emptyFirstUseTitle: "Chưa có tài khoản doanh nghiệp nào",
    emptyFirstUseBody:
      "Tạo tài khoản doanh nghiệp đầu tiên để gửi liên kết kích hoạt qua email.",
    emptyFilteredTitle: "Không có kết quả phù hợp",
    emptyFilteredBody:
      "Thử thay đổi hoặc xóa bộ lọc để xem các lời mời doanh nghiệp khác.",
    loadErrorTitle: "Không thể tải danh sách lời mời",
    loadErrorBody: "Đã xảy ra lỗi khi tải dữ liệu. Vui lòng thử lại.",
    queryResetNotice:
      "Tham số truy vấn không hợp lệ. Danh sách đã được đặt lại về trang đầu.",
    unauthenticatedTitle: "Cần đăng nhập",
    unauthenticatedBody:
      "Bạn cần đăng nhập bằng tài khoản quản trị viên đang hoạt động để quản lý lời mời doanh nghiệp.",
    signInAction: "Đăng nhập",
    forbiddenTitle: "Không có quyền truy cập",
    forbiddenBody:
      "Chỉ quản trị viên đang hoạt động mới có quyền truy cập khu vực quản lý lời mời doanh nghiệp.",
    goToAccountAction: "Về trang tài khoản",
    inviteModalTitle: "Mời doanh nghiệp",
    inviteModalClose: "Đóng hộp thoại",
    displayNameLabel: "Tên hiển thị",
    displayNamePlaceholder: "Ví dụ: Saigon Craft Coffee",
    emailLabel: "Email doanh nghiệp",
    emailPlaceholder: "hello@doanhnghiep.vn",
    cancelButton: "Hủy",
    submitInviteButton: "Tạo & gửi lời mời",
    submittingInvite: "Đang tạo…",
    requiredIndicator: "*",
    fieldErrors: {
      displayName: {
        required: "Vui lòng nhập tên hiển thị.",
        tooLong: "Tên hiển thị tối đa 120 ký tự.",
        invalid: "Tên hiển thị không hợp lệ.",
      },
      email: {
        required: "Vui lòng nhập địa chỉ email.",
        tooLong: "Email tối đa 254 ký tự.",
        invalid: "Vui lòng nhập địa chỉ email hợp lệ.",
      },
    },
    emailInUseError:
      "Email này đã được sử dụng bởi một tài khoản TripMind khác.",
    genericSubmitError: "Không thể tạo lời mời. Vui lòng thử lại.",
    inviteCreatedSent: (name: string, email: string) =>
      `Đã tạo tài khoản cho ${name} và gửi lời mời kích hoạt đến ${email}.`,
    inviteCreatedFailed: (name: string, reason: string) =>
      `Đã tạo tài khoản chờ kích hoạt cho ${name}, nhưng gửi email thất bại (${reason}). Bạn có thể dùng nút Gửi lại khi hết thời gian chờ.`,
    reissueSent: (name: string) =>
      `Đã gửi lại lời mời kích hoạt mới cho ${name}. Liên kết cũ đã bị vô hiệu hóa.`,
    reissueFailed: (name: string, reason: string) =>
      `Đã tạo lời mời mới cho ${name}, nhưng gửi email thất bại (${reason}).`,
    reissueRateLimited: (time?: string) =>
      time
        ? `Bạn vừa gửi lại quá nhanh hoặc vượt giới hạn 24 giờ. Vui lòng thử lại sau ${time}.`
        : "Bạn vừa gửi lại quá nhanh hoặc vượt giới hạn 24 giờ. Vui lòng thử lại sau.",
    reissueNotPending:
      "Chỉ có thể gửi lại lời mời cho tài khoản đang ở trạng thái chờ kích hoạt.",
    revokeModalTitle: "Xác nhận thu hồi lời mời",
    revokeModalBody: (name: string) =>
      `Thu hồi lời mời đang mở của ${name}? Liên kết kích hoạt hiện tại sẽ ngừng hoạt động ngay lập tức, nhưng tài khoản vẫn ở trạng thái chờ kích hoạt để bạn có thể gửi lại lời mời mới sau.`,
    confirmRevokeButton: "Xác nhận thu hồi",
    revokeSuccess: (name: string) => `Đã thu hồi lời mời đang mở của ${name}.`,
    revokeNotOpen: "Lời mời này không còn ở trạng thái đang mở để thu hồi.",
    accountNotFound: "Không tìm thấy tài khoản doanh nghiệp.",
  },
  en: {
    navLabel: "Business invitations",
    pageTitle: "Business invitations",
    documentTitle: "Business invitations — TripMind",
    pageSubtitle:
      "Provision business accounts and monitor activation and email delivery status.",
    inviteButton: "Invite business",
    filtersLabel: "List filters",
    accountStatusLabel: "Account status",
    invitationStatusLabel: "Invitation status",
    deliveryStateLabel: "Delivery state",
    allOption: "All",
    clearFilters: "Clear filters",
    showMore: "Show more",
    loadingMore: "Loading more…",
    loadingList: "Loading business invitations…",
    retry: "Retry",
    tableRegionLabel: "Business invitations table",
    columns: {
      business: "Business",
      accountStatus: "Account",
      invitationStatus: "Invitation",
      deliveryState: "Delivery",
      expiresAt: "Expires",
      actions: "Actions",
    },
    accountStatuses: {
      pending_activation: "Pending activation",
      active: "Active",
      suspended: "Suspended",
    },
    invitationStatuses: {
      open: "Open",
      expired: "Expired",
      revoked: "Revoked",
      consumed: "Consumed",
    },
    deliveryStates: {
      pending: "Pending",
      sent: "Sent",
      failed: "Failed",
    },
    deliveryErrors: {
      provider_unavailable: "Email provider temporarily unavailable",
      recipient_rejected: "Recipient email was rejected",
      delivery_failed: "Could not deliver activation email",
    } as Record<string, string>,
    reissueButton: "Reissue",
    reissuing: "Reissuing…",
    revokeButton: "Revoke",
    revoking: "Revoking…",
    cooldownHint: (time: string) => `Reissue available at ${time}`,
    emptyFirstUseTitle: "No business accounts yet",
    emptyFirstUseBody:
      "Create your first business account to send an activation link by email.",
    emptyFilteredTitle: "No matching invitations",
    emptyFilteredBody:
      "Try adjusting or clearing the filters to see other business invitations.",
    loadErrorTitle: "Could not load business invitations",
    loadErrorBody:
      "An error occurred while loading the list. Please try again.",
    queryResetNotice:
      "Query parameters were invalid. The list has been reset to the first page.",
    unauthenticatedTitle: "Sign in required",
    unauthenticatedBody:
      "Sign in with an active administrator account to manage business invitations.",
    signInAction: "Sign in",
    forbiddenTitle: "Access denied",
    forbiddenBody:
      "Only active administrators can access the business invitations workspace.",
    goToAccountAction: "Go to account",
    inviteModalTitle: "Invite business",
    inviteModalClose: "Close dialog",
    displayNameLabel: "Display name",
    displayNamePlaceholder: "e.g. Saigon Craft Coffee",
    emailLabel: "Business email",
    emailPlaceholder: "hello@business.example",
    cancelButton: "Cancel",
    submitInviteButton: "Create & send invitation",
    submittingInvite: "Creating…",
    requiredIndicator: "*",
    fieldErrors: {
      displayName: {
        required: "Please enter a display name.",
        tooLong: "Display name must be at most 120 characters.",
        invalid: "Display name is invalid.",
      },
      email: {
        required: "Please enter an email address.",
        tooLong: "Email must be at most 254 characters.",
        invalid: "Please enter a valid email address.",
      },
    },
    emailInUseError:
      "This email address is already used by another TripMind account.",
    genericSubmitError: "Could not create invitation. Please try again.",
    inviteCreatedSent: (name: string, email: string) =>
      `Created account for ${name} and sent activation invitation to ${email}.`,
    inviteCreatedFailed: (name: string, reason: string) =>
      `Created pending account for ${name}, but email delivery failed (${reason}). Use Reissue once the cooldown ends.`,
    reissueSent: (name: string) =>
      `Reissued a new activation invitation for ${name}. The prior link is now unusable.`,
    reissueFailed: (name: string, reason: string) =>
      `Created a replacement invitation for ${name}, but email delivery failed (${reason}).`,
    reissueRateLimited: (time?: string) =>
      time
        ? `Reissue rate limit reached. Please wait until ${time} before trying again.`
        : "Reissue rate limit reached. Please wait before trying again.",
    reissueNotPending:
      "Invitations can only be reissued for pending business accounts.",
    revokeModalTitle: "Confirm invitation revocation",
    revokeModalBody: (name: string) =>
      `Revoke the open invitation for ${name}? The current activation link will stop working immediately, while the account remains pending activation for future reissuance.`,
    confirmRevokeButton: "Confirm revocation",
    revokeSuccess: (name: string) => `Revoked the open invitation for ${name}.`,
    revokeNotOpen: "This invitation is no longer open to revoke.",
    accountNotFound: "Business account not found.",
  },
} as const;
