export const adminAccountsMessages = {
  vi: {
    navLabel: "Quản lý tài khoản",
    pageTitle: "Quản lý tài khoản",
    documentTitle: "Quản lý tài khoản · TripMind",
    pageSubtitle:
      "Tìm kiếm, lọc và quản lý trạng thái hoạt động của tài khoản thành viên và doanh nghiệp.",
    filtersLabel: "Bộ lọc tài khoản",
    searchLabel: "Tìm kiếm",
    searchPlaceholder: "Tên hiển thị hoặc email…",
    roleLabel: "Vai trò",
    statusLabel: "Trạng thái",
    allOption: "Tất cả",
    clearFilters: "Xóa bộ lọc",
    showMore: "Xem thêm",
    loadingMore: "Đang tải thêm…",
    loadingList: "Đang tải danh sách tài khoản…",
    retry: "Thử lại",
    tableRegionLabel: "Bảng danh sách tài khoản được quản lý",
    columns: {
      account: "Tài khoản",
      role: "Vai trò",
      status: "Trạng thái",
      createdAt: "Ngày tạo",
      actions: "Thao tác",
    },
    roles: {
      member: "Thành viên",
      business: "Doanh nghiệp",
    },
    statuses: {
      pending_activation: "Chờ kích hoạt",
      active: "Đang hoạt động",
      suspended: "Tạm khóa",
    },
    inspectButton: "Chi tiết",
    suspendButton: "Tạm khóa",
    reactivateButton: "Mở khóa",
    emptyFirstUseTitle: "Chưa có tài khoản nào",
    emptyFirstUseBody:
      "Hiện chưa có tài khoản thành viên hoặc doanh nghiệp nào trong hệ thống.",
    emptyFilteredTitle: "Không có kết quả phù hợp",
    emptyFilteredBody:
      "Thử thay đổi từ khóa hoặc xóa bộ lọc để xem các tài khoản khác.",
    loadErrorTitle: "Không thể tải danh sách tài khoản",
    loadErrorBody:
      "Đã xảy ra lỗi khi tải danh sách tài khoản. Vui lòng thử lại.",
    invalidQueryError:
      "Tham số tìm kiếm hoặc bộ lọc không hợp lệ. Đã đặt lại hoặc vui lòng kiểm tra lại.",
    unauthenticatedTitle: "Yêu cầu đăng nhập",
    unauthenticatedBody:
      "Bạn cần đăng nhập bằng tài khoản quản trị viên để truy cập trang này.",
    signInLink: "Đăng nhập",
    forbiddenTitle: "Không có quyền truy cập",
    forbiddenBody:
      "Chỉ quản trị viên đang hoạt động mới có thể quản lý tài khoản.",
    backHomeLink: "Quay về tài khoản",
    modal: {
      closeLabel: "Đóng hộp thoại",
      cancel: "Hủy",
      suspendTitle: (name: string) => `Tạm khóa tài khoản ${name}`,
      suspendDescription:
        "Tài khoản sẽ bị khóa ngay lập tức, toàn bộ phiên đăng nhập bị thu hồi và email thông báo sẽ được gửi.",
      suspendReasonLabel: "Lý do tạm khóa",
      suspendReasonPlaceholder:
        "Nhập lý do tạm khóa (bắt buộc, tối đa 500 ký tự)…",
      suspendConfirm: "Xác nhận tạm khóa",
      suspending: "Đang tạm khóa…",
      reactivateTitle: (name: string) => `Mở khóa tài khoản ${name}`,
      reactivateDescription:
        "Khôi phục quyền truy cập của tài khoản và gửi email thông báo.",
      reactivateReasonLabel: "Lý do mở khóa (tùy chọn)",
      reactivateReasonPlaceholder:
        "Nhập ghi chú mở khóa (tùy chọn, tối đa 500 ký tự)…",
      reactivateConfirm: "Xác nhận mở khóa",
      reactivating: "Đang mở khóa…",
      reasonRequired: "Vui lòng nhập lý do tạm khóa.",
      reasonTooLong: "Lý do không được vượt quá 500 ký tự.",
    },
    feedback: {
      suspendSuccess: (name: string) => `Đã tạm khóa tài khoản ${name}.`,
      reactivateSuccess: (name: string) => `Đã mở khóa tài khoản ${name}.`,
      deliveryFailedSuffix: (code: string) =>
        ` Tuy nhiên gửi email thông báo thất bại (mã: ${code}).`,
      conflictAlreadySuspended:
        "Tài khoản này đã bị tạm khóa trước đó. Đã cập nhật lại trạng thái mới nhất.",
      conflictNotSuspended:
        "Tài khoản này hiện không ở trạng thái tạm khóa. Đã cập nhật lại trạng thái mới nhất.",
      actionFailed:
        "Không thể cập nhật trạng thái tài khoản. Vui lòng thử lại.",
    },
    detail: {
      documentTitle: (name: string) => `${name} · Quản lý tài khoản · TripMind`,
      backToList: "Quay lại danh sách tài khoản",
      loading: "Đang tải thông tin tài khoản…",
      loadError: "Không thể tải thông tin tài khoản. Vui lòng thử lại.",
      notFoundTitle: "Không tìm thấy tài khoản",
      notFoundBody:
        "Tài khoản này không tồn tại hoặc không thuộc phạm vi quản lý.",
      suspendAccount: "Tạm khóa tài khoản",
      reactivateAccount: "Mở khóa tài khoản",
      metadataTitle: "Thông tin quản trị",
      displayNameLabel: "Tên hiển thị",
      emailLabel: "Email",
      roleLabel: "Vai trò",
      statusLabel: "Trạng thái",
      createdAtLabel: "Ngày tạo",
      activatedAtLabel: "Ngày kích hoạt",
      notActivated: "Chưa kích hoạt",
      signInMethodsLabel: "Phương thức đăng nhập",
      localPassword: "Mật khẩu cục bộ",
      noSignInMethods: "Chưa thiết lập",
      activeSessionsLabel: "Phiên đang hoạt động",
      openBusinessInvitations: "Mở lời mời doanh nghiệp",
      historyTitle: "Lịch sử tạm khóa & mở khóa",
      historyEmpty: "Chưa có lịch sử tạm khóa hoặc mở khóa nào.",
      actionLabels: {
        suspend: "Tạm khóa",
        reactivate: "Mở khóa",
      },
      reasonLabel: "Lý do",
      noReason: "Không có lý do",
      actedByLabel: "Thực hiện bởi",
      actedAtLabel: "Thời gian",
      deliveryStates: {
        sent: "Đã gửi email",
        pending: "Đang gửi email",
        failed: "Gửi email thất bại",
      },
      deliveryErrorCodeLabel: "Mã lỗi gửi email",
    },
  },
  en: {
    navLabel: "Account administration",
    pageTitle: "Account administration",
    documentTitle: "Account administration · TripMind",
    pageSubtitle:
      "Search, filter, and manage access for member and business accounts.",
    filtersLabel: "Account filters",
    searchLabel: "Search",
    searchPlaceholder: "Display name or email…",
    roleLabel: "Role",
    statusLabel: "Status",
    allOption: "All",
    clearFilters: "Clear filters",
    showMore: "Show more",
    loadingMore: "Loading more…",
    loadingList: "Loading managed accounts…",
    retry: "Retry",
    tableRegionLabel: "Managed accounts table",
    columns: {
      account: "Account",
      role: "Role",
      status: "Status",
      createdAt: "Created",
      actions: "Actions",
    },
    roles: {
      member: "Member",
      business: "Business",
    },
    statuses: {
      pending_activation: "Pending activation",
      active: "Active",
      suspended: "Suspended",
    },
    inspectButton: "Inspect",
    suspendButton: "Suspend",
    reactivateButton: "Reactivate",
    emptyFirstUseTitle: "No managed accounts yet",
    emptyFirstUseBody:
      "There are no member or business accounts in the system yet.",
    emptyFilteredTitle: "No matching accounts",
    emptyFilteredBody:
      "Try adjusting your search or clearing the filters to see other accounts.",
    loadErrorTitle: "Could not load accounts",
    loadErrorBody:
      "An error occurred while loading managed accounts. Please try again.",
    invalidQueryError:
      "The search or filter parameters could not be accepted. Please adjust and try again.",
    unauthenticatedTitle: "Sign in required",
    unauthenticatedBody:
      "You need to sign in with an administrator account to access this page.",
    signInLink: "Sign in",
    forbiddenTitle: "Access denied",
    forbiddenBody:
      "Only active administrators can manage member and business accounts.",
    backHomeLink: "Back to account",
    modal: {
      closeLabel: "Close dialog",
      cancel: "Cancel",
      suspendTitle: (name: string) => `Suspend ${name}`,
      suspendDescription:
        "This immediately suspends the account, revokes active sessions, and sends a notification email.",
      suspendReasonLabel: "Suspension reason",
      suspendReasonPlaceholder:
        "Enter suspension reason (required, up to 500 characters)…",
      suspendConfirm: "Confirm suspend",
      suspending: "Suspending…",
      reactivateTitle: (name: string) => `Reactivate ${name}`,
      reactivateDescription:
        "Restore account access eligibility and send a notification email.",
      reactivateReasonLabel: "Reactivation reason (optional)",
      reactivateReasonPlaceholder:
        "Enter reactivation note (optional, up to 500 characters)…",
      reactivateConfirm: "Confirm reactivate",
      reactivating: "Reactivating…",
      reasonRequired: "Please enter a suspension reason.",
      reasonTooLong: "Reason must be 500 characters or fewer.",
    },
    feedback: {
      suspendSuccess: (name: string) => `Suspended ${name}.`,
      reactivateSuccess: (name: string) => `Reactivated ${name}.`,
      deliveryFailedSuffix: (code: string) =>
        ` Notification email delivery failed (code: ${code}).`,
      conflictAlreadySuspended:
        "This account is already suspended. Refreshed with the latest state.",
      conflictNotSuspended:
        "This account is no longer suspended. Refreshed with the latest state.",
      actionFailed: "Could not update account status. Please try again.",
    },
    detail: {
      documentTitle: (name: string) =>
        `${name} · Account administration · TripMind`,
      backToList: "Back to managed accounts",
      loading: "Loading account details…",
      loadError: "Could not load account details. Please try again.",
      notFoundTitle: "Account not found",
      notFoundBody:
        "This account does not exist or is outside the managed scope.",
      suspendAccount: "Suspend account",
      reactivateAccount: "Reactivate account",
      metadataTitle: "Administrative Metadata",
      displayNameLabel: "Display name",
      emailLabel: "Email",
      roleLabel: "Role",
      statusLabel: "Status",
      createdAtLabel: "Created at",
      activatedAtLabel: "Activated at",
      notActivated: "Not activated",
      signInMethodsLabel: "Sign-in methods",
      localPassword: "Local password",
      noSignInMethods: "None configured",
      activeSessionsLabel: "Active sessions",
      openBusinessInvitations: "Open Business invitations",
      historyTitle: "Suspension & Reactivation History",
      historyEmpty: "No suspension or reactivation history yet.",
      actionLabels: {
        suspend: "Suspended",
        reactivate: "Reactivated",
      },
      reasonLabel: "Reason",
      noReason: "No reason provided",
      actedByLabel: "Acted by",
      actedAtLabel: "Acted at",
      deliveryStates: {
        sent: "Email sent",
        pending: "Email pending",
        failed: "Email failed",
      },
      deliveryErrorCodeLabel: "Delivery error code",
    },
  },
} as const;
