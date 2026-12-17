import {
  ACCOUNTS,
  INITIAL_REPORTS,
  INITIAL_SCHEDULES,
  RUN_EVIDENCE_BY_ID,
} from "./data/fixtures.js";

const COPY = {
  vi: {
    brand: "TripMind",
    skip: "Bỏ qua đến nội dung chính",
    navSchedule: "Lịch trình",
    navMyReports: "Báo cáo của tôi",
    navAdminReports: "Báo cáo điểm dừng",
    langLabel: "Ngôn ngữ",
    themeLabel: "Giao diện",
    signedOut: "Chưa đăng nhập",
    protoSummary: "Kịch bản mẫu / Prototype Controls",
    leaveGroup: "Rời nhóm Saigon Weekend",
    rejoinGroup: "Tham gia lại Saigon Weekend",
    resetData: "Đặt lại dữ liệu mẫu",
    scheduleHeading: "Lịch trình đã lưu",
    revisionLabel: "Phiên bản",
    reportBtn: "Báo cáo",
    reportedBadge: "Đã báo cáo",
    reportDialogTitle: "Báo cáo điểm dừng",
    chooseReason: "Chọn một lý do phù hợp nhất",
    submitReport: "Gửi báo cáo",
    cancel: "Hủy",
    close: "Đóng",
    reloadLatest: "Tải lại phiên bản mới nhất",
    reportSuccess: "Đã ghi nhận báo cáo điểm dừng.",
    staleError:
      "Lịch trình vừa được cập nhật lên phiên bản mới hơn. Hãy tải lại phiên bản mới nhất trước khi báo cáo.",
    duplicateError:
      "Bạn đã gửi báo cáo với lý do này cho điểm dừng trên phiên bản hiện tại.",
    invalidQueryError:
      "Tham số lọc không hợp lệ (400 invalid-stop-report-query). Vui lòng kiểm tra lại bộ lọc.",
    scheduleReportsTitle: "Báo cáo trên lịch trình này",
    myReportsTitle: "Báo cáo điểm dừng của tôi",
    myReportsSub: "Các báo cáo bạn đã gửi trên những lịch trình hiện còn quyền truy cập.",
    adminReportsTitle: "Quản trị báo cáo điểm dừng",
    adminReportsSub: "Theo dõi toàn bộ báo cáo và truy vết bằng chứng Agent Mode.",
    adminDetailTitle: "Chi tiết báo cáo & Bằng chứng chạy Agent",
    backToList: "Quay lại danh sách",
    backToSchedule: "Quay lại lịch trình",
    filterReason: "Lý do",
    filterStop: "Điểm dừng",
    filterMode: "Chế độ",
    filterRunId: "Mã chạy (runId)",
    all: "Tất cả",
    clearFilter: "Xóa bộ lọc",
    emptyReports: "Chưa có báo cáo nào phù hợp.",
    showMore: "Xem thêm",
    currentRevBadge: "Phiên bản hiện tại",
    priorRevBadge: "Phiên bản cũ",
    ownBadge: "Của bạn",
    viewRunEvidence: "Xem bằng chứng chạy",
    viewReportDetail: "Xem chi tiết",
    manualNoEvidence:
      "Lịch trình Manual Mode — không có bằng chứng chạy Agent (originatingRunId: null).",
    agentProvenanceTitle: "Bằng chứng chạy Agent (Đã lọc dữ liệu nhạy cảm)",
    runIdLabel: "Run ID",
    statusLabel: "Trạng thái",
    toolAttemptsLabel: "Lượt gọi công cụ",
    repairRoundsLabel: "Vòng sửa lỗi",
    processingMsLabel: "Thời gian xử lý",
    blockedViolationsTitle: "Vi phạm bị chặn (Blocked Violations)",
    repairsTitle: "Các vòng sửa lỗi (Repair Rounds)",
    toolCallsTitle: "Lịch sử gọi công cụ (Tool Calls)",
    noViolations: "Không ghi nhận vi phạm bị chặn.",
    noRepairs: "Không có vòng sửa lỗi nào.",
    accessDeniedTitle: "Không có quyền truy cập (403)",
    accessDeniedBody:
      "Tài khoản hiện tại không có quyền thực hiện thao tác hoặc xem tài nguyên này.",
    signInRequiredTitle: "Yêu cầu đăng nhập (401)",
    signInRequiredBody: "Vui lòng đăng nhập bằng tài khoản thành viên hoặc quản trị viên.",
    notFoundTitle: "Không tìm thấy lịch trình hoặc báo cáo (404)",
    notFoundBody:
      "Tài nguyên không tồn tại hoặc bạn không còn quyền truy cập.",
    reasons: {
      closed: {
        label: "Đã đóng cửa",
        desc: "Địa điểm ngừng hoạt động hoặc đóng cửa vào khung giờ đã lên lịch.",
      },
      wrong_price: {
        label: "Sai giá",
        desc: "Giá thực tế tại điểm dừng khác với mức giá đã kiểm chứng.",
      },
      too_far: {
        label: "Quá xa",
        desc: "Khoảng cách hoặc thời gian di chuyển thực tế bất hợp lý.",
      },
      poor_fit: {
        label: "Không phù hợp",
        desc: "Trải nghiệm thực tế không phù hợp với sở thích hoặc ngữ cảnh chuyến đi.",
      },
    },
  },
  en: {
    brand: "TripMind",
    skip: "Skip to main content",
    navSchedule: "Schedule",
    navMyReports: "My reports",
    navAdminReports: "Stop reports",
    langLabel: "Language",
    themeLabel: "Theme",
    signedOut: "Signed out",
    protoSummary: "Prototype Controls",
    leaveGroup: "Leave Saigon Weekend group",
    rejoinGroup: "Rejoin Saigon Weekend group",
    resetData: "Reset sample data",
    scheduleHeading: "Saved itinerary",
    revisionLabel: "Revision",
    reportBtn: "Report",
    reportedBadge: "Reported",
    reportDialogTitle: "Report scheduled stop",
    chooseReason: "Select the reason that best describes the issue",
    submitReport: "Submit report",
    cancel: "Cancel",
    close: "Close",
    reloadLatest: "Reload latest schedule",
    reportSuccess: "Stop report recorded.",
    staleError:
      "This itinerary has a newer revision. Reload the latest revision before reporting this stop.",
    duplicateError:
      "You already submitted this reason for the selected stop on this revision.",
    invalidQueryError:
      "Invalid list query parameter (400 invalid-stop-report-query). Check your filters.",
    scheduleReportsTitle: "Reports on this schedule",
    myReportsTitle: "My stop reports",
    myReportsSub: "Reports you submitted on schedules you can currently access.",
    adminReportsTitle: "Stop report administration",
    adminReportsSub: "Review all traveler stop reports and trace Agent Mode run evidence.",
    adminDetailTitle: "Report detail & Agent run evidence",
    backToList: "Back to list",
    backToSchedule: "Back to schedule",
    filterReason: "Reason",
    filterStop: "Stop",
    filterMode: "Mode",
    filterRunId: "Run ID",
    all: "All",
    clearFilter: "Clear filters",
    emptyReports: "No matching stop reports found.",
    showMore: "Show more",
    currentRevBadge: "Current revision",
    priorRevBadge: "Prior revision",
    ownBadge: "Yours",
    viewRunEvidence: "Inspect run evidence",
    viewReportDetail: "Inspect detail",
    manualNoEvidence:
      "Manual Mode schedule — no Agent run provenance applies (originatingRunId: null).",
    agentProvenanceTitle: "Sanitized Agent Run Evidence",
    runIdLabel: "Run ID",
    statusLabel: "Status",
    toolAttemptsLabel: "Tool attempts",
    repairRoundsLabel: "Repair rounds",
    processingMsLabel: "Processing time",
    blockedViolationsTitle: "Blocked Violations",
    repairsTitle: "Repair Rounds",
    toolCallsTitle: "Tool Calls",
    noViolations: "No blocked violations recorded.",
    noRepairs: "No repair rounds executed.",
    accessDeniedTitle: "Access denied (403)",
    accessDeniedBody: "Your current account role cannot access this resource.",
    signInRequiredTitle: "Sign-in required (401)",
    signInRequiredBody: "Sign in with an active member or administrator account.",
    notFoundTitle: "Schedule or report not found (404)",
    notFoundBody: "The resource does not exist or you no longer have read access.",
    reasons: {
      closed: {
        label: "Closed",
        desc: "The place was closed or unavailable during the scheduled time.",
      },
      wrong_price: {
        label: "Wrong price",
        desc: "Actual prices differed from the checked price shown in the schedule.",
      },
      too_far: {
        label: "Too far away",
        desc: "Actual travel distance or motorbike time was impractical.",
      },
      poor_fit: {
        label: "Poor fit",
        desc: "The stop did not fit the trip preferences or context.",
      },
    },
  },
};

const state = {
  locale: "vi",
  theme: "system",
  actorKey: "linh",
  serverMode: "normal",
  linhInGroup: true,
  schedules: structuredClone(INITIAL_SCHEDULES),
  reports: structuredClone(INITIAL_REPORTS),
  filters: {
    scheduleReason: "",
    scheduleStopId: "",
    myReason: "",
    adminReason: "",
    adminMode: "",
    adminRunId: "",
  },
  banner: null,
  lastTrigger: null,
};

function t() {
  return COPY[state.locale];
}

function getActor() {
  const actor = ACCOUNTS[state.actorKey];
  if (!actor) return null;
  if (state.actorKey === "linh") {
    return {
      ...actor,
      groupIds: state.linhInGroup ? ["group-saigon"] : [],
    };
  }
  return actor;
}

function canMemberReadSchedule(actor, schedule) {
  if (!actor || actor.role !== "member" || actor.status !== "active") return false;
  if (schedule.scope === "individual") {
    return schedule.creatorId === actor.id;
  }
  return actor.groupIds.includes(schedule.group?.groupId);
}

function formatMinutes(min) {
  const hh = String(Math.floor(min / 60) % 24).padStart(2, "0");
  const mm = String(min % 60).padStart(2, "0");
  return `${hh}:${mm}`;
}

function formatDateTime(iso) {
  return new Intl.DateTimeFormat(state.locale === "vi" ? "vi-VN" : "en-US", {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: "Asia/Ho_Chi_Minh",
  }).format(new Date(iso));
}

function placeName(place) {
  return state.locale === "vi" ? place.nameVi : place.nameEn || place.nameVi;
}

function announce(msg) {
  const el = document.getElementById("live-region");
  if (el) el.textContent = msg;
}

function esc(str) {
  return String(str)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function parseRoute() {
  const hash = location.hash || "#/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e";
  const path = hash.replace(/^#/, "");
  if (path.startsWith("/schedules/")) {
    return { name: "schedule", scheduleId: path.slice("/schedules/".length) };
  }
  if (path === "/stop-reports") {
    return { name: "myReports" };
  }
  if (path === "/admin/stop-reports") {
    return { name: "adminReports" };
  }
  if (path.startsWith("/admin/stop-reports/")) {
    return { name: "adminDetail", reportId: path.slice("/admin/stop-reports/".length) };
  }
  return { name: "schedule", scheduleId: INITIAL_SCHEDULES[0].scheduleId };
}

function renderChrome(route) {
  document.documentElement.lang = state.locale;
  document.documentElement.dataset.theme = state.theme;
  const copy = t();
  const actor = getActor();

  const nav = document.getElementById("main-nav");
  const links = [];
  if (actor?.role === "member") {
    links.push({
      href: "#/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
      label: copy.navSchedule,
      active: route.name === "schedule",
    });
    links.push({
      href: "#/stop-reports",
      label: copy.navMyReports,
      active: route.name === "myReports",
    });
  } else if (actor?.role === "admin") {
    links.push({
      href: "#/admin/stop-reports",
      label: copy.navAdminReports,
      active: route.name === "adminReports" || route.name === "adminDetail",
    });
  }
  nav.innerHTML = links
    .map(
      (l) =>
        `<a class="nav-link" href="${l.href}" ${l.active ? 'aria-current="page"' : ""}>${esc(l.label)}</a>`,
    )
    .join("");

  const badge = document.getElementById("account-chip");
  badge.textContent = actor ? `${actor.displayName} (${actor.role})` : copy.signedOut;

  const toggleGroupBtn = document.getElementById("proto-toggle-group");
  toggleGroupBtn.textContent = state.linhInGroup ? copy.leaveGroup : copy.rejoinGroup;
  document.getElementById("proto-reset").textContent = copy.resetData;
}

function renderAccessError(kind) {
  const copy = t();
  const title =
    kind === 401
      ? copy.signInRequiredTitle
      : kind === 403
        ? copy.accessDeniedTitle
        : copy.notFoundTitle;
  const body =
    kind === 401
      ? copy.signInRequiredBody
      : kind === 403
        ? copy.accessDeniedBody
        : copy.notFoundBody;
  return `
    <section class="card">
      <h1 class="page-title">${esc(title)}</h1>
      <p class="page-subtitle">${esc(body)}</p>
    </section>
  `;
}

function renderScheduleView(scheduleId) {
  const actor = getActor();
  if (!actor) return renderAccessError(401);
  if (actor.role !== "member") return renderAccessError(403);

  const schedule = state.schedules.find((s) => s.scheduleId === scheduleId);
  if (!schedule || !canMemberReadSchedule(actor, schedule)) {
    return renderAccessError(404);
  }

  const copy = t();
  const scheduleReports = state.reports
    .filter((r) => r.scheduleId === schedule.scheduleId)
    .sort((a, b) => new Date(b.reportedAt) - new Date(a.reportedAt));

  const filteredReports = scheduleReports.filter((r) => {
    if (state.filters.scheduleReason && r.reason !== state.filters.scheduleReason) return false;
    if (state.filters.scheduleStopId && r.stop.stopId !== state.filters.scheduleStopId) return false;
    return true;
  });

  const bannerHtml = state.banner
    ? `<div class="alert ${state.banner.type === "success" ? "alert-success" : "alert-error"}" role="status">${esc(state.banner.text)}</div>`
    : "";

  const otherSchedule = state.schedules.find((s) => s.scheduleId !== scheduleId);
  const switchLink = otherSchedule
    ? `<a class="btn-secondary nav-link" href="#/schedules/${otherSchedule.scheduleId}">${esc(
        state.locale === "vi" ? otherSchedule.titleVi : otherSchedule.titleEn,
      )}</a>`
    : "";

  return `
    ${bannerHtml}
    <div class="page-header">
      <div>
        <h1 class="page-title">${esc(state.locale === "vi" ? schedule.titleVi : schedule.titleEn)}</h1>
        <p class="page-subtitle">${esc(copy.revisionLabel)} ${schedule.revision} · ${esc(schedule.mode.toUpperCase())} · ${esc(schedule.scope)}</p>
      </div>
      <div class="chip-row">
        ${switchLink}
        <a class="btn-secondary nav-link" href="#/stop-reports">${esc(copy.navMyReports)}</a>
      </div>
    </div>

    <section class="card" aria-labelledby="stops-heading">
      <h2 id="stops-heading" class="card-title">${esc(copy.scheduleHeading)}</h2>
      <ol class="stop-timeline">
        ${schedule.stops
          .map((stop, idx) => {
            const ownReasons = scheduleReports
              .filter(
                (r) =>
                  r.revision === schedule.revision &&
                  r.stop.stopId === stop.stopId &&
                  r.reporter.memberId === actor.id,
              )
              .map((r) => copy.reasons[r.reason].label);
            const badges = ownReasons
              .map((lbl) => `<span class="chip chip-warn">${esc(copy.reportedBadge)}: ${esc(lbl)}</span>`)
              .join("");
            return `
              <li class="stop-card">
                <div class="stop-main">
                  <span class="stop-marker" aria-hidden="true">${idx + 1}</span>
                  <div>
                    <h3 class="stop-title">${esc(placeName(stop.place))}</h3>
                    <p class="stop-meta">${esc(stop.dayDate)} · ${formatMinutes(stop.startMinute)}–${formatMinutes(stop.endMinute)}</p>
                    ${badges ? `<div class="chip-row" style="margin-top:0.4rem;margin-bottom:0">${badges}</div>` : ""}
                  </div>
                </div>
                <button type="button" class="btn-secondary" data-report-stop="${esc(stop.stopId)}">${esc(copy.reportBtn)}</button>
              </li>
            `;
          })
          .join("")}
      </ol>
    </section>

    <section class="card" aria-labelledby="sched-reports-heading">
      <h2 id="sched-reports-heading" class="card-title">${esc(copy.scheduleReportsTitle)} (${scheduleReports.length})</h2>
      <div class="filter-bar">
        <div class="field-group">
          <label for="sched-filter-reason">${esc(copy.filterReason)}</label>
          <select id="sched-filter-reason">
            <option value="">${esc(copy.all)}</option>
            ${Object.entries(copy.reasons)
              .map(
                ([k, v]) =>
                  `<option value="${k}" ${state.filters.scheduleReason === k ? "selected" : ""}>${esc(v.label)}</option>`,
              )
              .join("")}
          </select>
        </div>
        <div class="field-group">
          <label for="sched-filter-stop">${esc(copy.filterStop)}</label>
          <select id="sched-filter-stop">
            <option value="">${esc(copy.all)}</option>
            ${schedule.stops
              .map(
                (s) =>
                  `<option value="${s.stopId}" ${state.filters.scheduleStopId === s.stopId ? "selected" : ""}>${esc(placeName(s.place))}</option>`,
              )
              .join("")}
          </select>
        </div>
      </div>
      ${renderReportCards(filteredReports, false)}
    </section>
  `;
}

function renderReportCards(reports, isAdmin) {
  const copy = t();
  if (state.serverMode === "invalidFilter") {
    return `<div class="alert alert-error" role="alert">${esc(copy.invalidQueryError)}</div>`;
  }
  if (!reports.length) {
    return `
      <div class="card">
        <p class="page-subtitle">${esc(copy.emptyReports)}</p>
        <div class="alert-actions">
          <button type="button" class="btn-secondary" data-clear-filters="true">${esc(copy.clearFilter)}</button>
        </div>
      </div>
    `;
  }
  const actor = getActor();
  return `
    <ul class="report-list">
      ${reports
        .map((r) => {
          const sched = state.schedules.find((s) => s.scheduleId === r.scheduleId);
          const isCurrent = sched ? sched.revision === r.revision : false;
          const isOwn = actor && r.reporter.memberId === actor.id;
          return `
            <li class="report-card">
              <div class="report-card-top">
                <div class="chip-row" style="margin:0">
                  <span class="chip chip-danger">${esc(copy.reasons[r.reason].label)}</span>
                  <span class="chip ${isCurrent ? "chip-ok" : "chip-warn"}">${esc(
                    isCurrent ? copy.currentRevBadge : copy.priorRevBadge,
                  )} (v${r.revision})</span>
                  ${!isAdmin && isOwn ? `<span class="chip">${esc(copy.ownBadge)}</span>` : ""}
                  ${isAdmin && r.originatingRunId ? `<span class="chip chip-ok">Agent Run</span>` : ""}
                </div>
                <span class="report-card-meta">${esc(formatDateTime(r.reportedAt))}</span>
              </div>
              <p class="stop-title">${esc(placeName(r.stop.place))}</p>
              <p class="report-card-meta">
                ${esc(r.reporter.displayName)} · ${esc(r.mode.toUpperCase())} · ${esc(
                  r.group ? r.group.name : "Individual",
                )}
              </p>
              <div class="alert-actions">
                ${
                  isAdmin
                    ? `<a class="btn-secondary nav-link" href="#/admin/stop-reports/${r.reportId}">${esc(copy.viewReportDetail)}</a>`
                    : `<a class="btn-secondary nav-link" href="#/schedules/${r.scheduleId}">${esc(copy.backToSchedule)}</a>`
                }
              </div>
            </li>
          `;
        })
        .join("")}
    </ul>
  `;
}

function renderMyReportsView() {
  const actor = getActor();
  if (!actor) return renderAccessError(401);
  if (actor.role !== "member") return renderAccessError(403);

  const copy = t();
  const visible = state.reports
    .filter((r) => {
      if (r.reporter.memberId !== actor.id) return false;
      const sched = state.schedules.find((s) => s.scheduleId === r.scheduleId);
      if (!sched || !canMemberReadSchedule(actor, sched)) return false;
      if (state.filters.myReason && r.reason !== state.filters.myReason) return false;
      return true;
    })
    .sort((a, b) => new Date(b.reportedAt) - new Date(a.reportedAt));

  return `
    <div class="page-header">
      <div>
        <h1 class="page-title">${esc(copy.myReportsTitle)}</h1>
        <p class="page-subtitle">${esc(copy.myReportsSub)}</p>
      </div>
    </div>
    <div class="filter-bar">
      <div class="field-group">
        <label for="my-filter-reason">${esc(copy.filterReason)}</label>
        <select id="my-filter-reason">
          <option value="">${esc(copy.all)}</option>
          ${Object.entries(copy.reasons)
            .map(
              ([k, v]) =>
                `<option value="${k}" ${state.filters.myReason === k ? "selected" : ""}>${esc(v.label)}</option>`,
            )
            .join("")}
        </select>
      </div>
    </div>
    ${renderReportCards(visible, false)}
  `;
}

function renderAdminReportsView() {
  const actor = getActor();
  if (!actor) return renderAccessError(401);
  if (actor.role !== "admin") return renderAccessError(403);

  const copy = t();
  const visible = state.reports
    .filter((r) => {
      if (state.filters.adminReason && r.reason !== state.filters.adminReason) return false;
      if (state.filters.adminMode && r.mode !== state.filters.adminMode) return false;
      if (
        state.filters.adminRunId &&
        !(r.originatingRunId || "").includes(state.filters.adminRunId.trim())
      ) {
        return false;
      }
      return true;
    })
    .sort((a, b) => new Date(b.reportedAt) - new Date(a.reportedAt));

  return `
    <div class="page-header">
      <div>
        <h1 class="page-title">${esc(copy.adminReportsTitle)}</h1>
        <p class="page-subtitle">${esc(copy.adminReportsSub)}</p>
      </div>
    </div>
    <div class="filter-bar admin-filters">
      <div class="field-group">
        <label for="admin-filter-reason">${esc(copy.filterReason)}</label>
        <select id="admin-filter-reason">
          <option value="">${esc(copy.all)}</option>
          ${Object.entries(copy.reasons)
            .map(
              ([k, v]) =>
                `<option value="${k}" ${state.filters.adminReason === k ? "selected" : ""}>${esc(v.label)}</option>`,
            )
            .join("")}
        </select>
      </div>
      <div class="field-group">
        <label for="admin-filter-mode">${esc(copy.filterMode)}</label>
        <select id="admin-filter-mode">
          <option value="">${esc(copy.all)}</option>
          <option value="agent" ${state.filters.adminMode === "agent" ? "selected" : ""}>Agent</option>
          <option value="manual" ${state.filters.adminMode === "manual" ? "selected" : ""}>Manual</option>
        </select>
      </div>
      <div class="field-group">
        <label for="admin-filter-run">${esc(copy.filterRunId)}</label>
        <input id="admin-filter-run" type="text" value="${esc(state.filters.adminRunId)}" placeholder="5a7b9c1d..." />
      </div>
    </div>
    ${renderReportCards(visible, true)}
  `;
}

function renderAdminDetailView(reportId) {
  const actor = getActor();
  if (!actor) return renderAccessError(401);
  if (actor.role !== "admin") return renderAccessError(403);

  const report = state.reports.find((r) => r.reportId === reportId);
  if (!report) return renderAccessError(404);

  const copy = t();
  const evidence = report.originatingRunId ? RUN_EVIDENCE_BY_ID[report.originatingRunId] : null;

  return `
    <a class="back-link" href="#/admin/stop-reports">← ${esc(copy.backToList)}</a>
    <div class="page-header">
      <div>
        <h1 class="page-title">${esc(copy.adminDetailTitle)}</h1>
        <p class="page-subtitle mono">${esc(report.reportId)}</p>
      </div>
    </div>

    <section class="card">
      <div class="chip-row">
        <span class="chip chip-danger">${esc(copy.reasons[report.reason].label)}</span>
        <span class="chip">${esc(report.mode.toUpperCase())}</span>
        <span class="chip">v${report.revision}</span>
      </div>
      <h2 class="stop-title">${esc(placeName(report.stop.place))}</h2>
      <p class="report-card-meta">${esc(report.reporter.displayName)} · ${esc(formatDateTime(report.reportedAt))}</p>
    </section>

    <section class="card" aria-labelledby="provenance-heading">
      <h2 id="provenance-heading" class="card-title">${esc(copy.agentProvenanceTitle)}</h2>
      ${
        !evidence
          ? `<div class="alert alert-warn">${esc(copy.manualNoEvidence)}</div>`
          : `
            <p class="report-card-meta"><strong>${esc(copy.runIdLabel)}:</strong> <span class="mono">${esc(evidence.runId)}</span> · <strong>${esc(copy.statusLabel)}:</strong> ${esc(evidence.status)}</p>
            <div class="metrics-grid">
              <div class="metric-box"><span class="metric-label">${esc(copy.toolAttemptsLabel)}</span><span class="metric-value">${evidence.toolAttemptCount}</span></div>
              <div class="metric-box"><span class="metric-label">${esc(copy.repairRoundsLabel)}</span><span class="metric-value">${evidence.repairRoundsUsed}</span></div>
              <div class="metric-box"><span class="metric-label">${esc(copy.processingMsLabel)}</span><span class="metric-value">${evidence.processingMs} ms</span></div>
            </div>

            <h3>${esc(copy.blockedViolationsTitle)}</h3>
            <div class="chip-row">
              ${
                evidence.blockedViolations.length
                  ? evidence.blockedViolations
                      .map((v) => `<span class="chip chip-danger">${esc(v.code)} (${esc(v.placeId || "-")}, ${esc(v.date || "-")})</span>`)
                      .join("")
                  : `<p class="report-card-meta">${esc(copy.noViolations)}</p>`
              }
            </div>

            <h3>${esc(copy.repairsTitle)}</h3>
            <div class="chip-row">
              ${
                evidence.repairs.length
                  ? evidence.repairs
                      .map((rp) => `<span class="chip chip-ok">#${rp.round} · ${esc(rp.outcome)} (${rp.durationMs} ms)</span>`)
                      .join("")
                  : `<p class="report-card-meta">${esc(copy.noRepairs)}</p>`
              }
            </div>

            <h3>${esc(copy.toolCallsTitle)}</h3>
            <div class="table-scroll" tabindex="0" aria-label="${esc(copy.toolCallsTitle)}">
              <table class="data-table">
                <thead>
                  <tr>
                    <th>#</th>
                    <th>Tool</th>
                    <th>Origin</th>
                    <th>Args Valid</th>
                    <th>Outcome</th>
                    <th>Duration</th>
                  </tr>
                </thead>
                <tbody>
                  ${evidence.toolCalls
                    .map(
                      (tc) => `
                        <tr>
                          <td data-label="#">${tc.eventNo}</td>
                          <td data-label="Tool" class="mono">${esc(tc.tool)}</td>
                          <td data-label="Origin">${esc(tc.origin)}</td>
                          <td data-label="Args Valid">${tc.argumentsValid ? "true" : "false"}</td>
                          <td data-label="Outcome">${esc(tc.outcome)}</td>
                          <td data-label="Duration">${tc.durationMs} ms</td>
                        </tr>
                      `,
                    )
                    .join("")}
                </tbody>
              </table>
            </div>
          `
      }
    </section>
  `;
}

function openReportModal(scheduleId, stopId, triggerEl) {
  const schedule = state.schedules.find((s) => s.scheduleId === scheduleId);
  const stop = schedule?.stops.find((st) => st.stopId === stopId);
  const actor = getActor();
  if (!schedule || !stop || !actor) return;

  state.lastTrigger = triggerEl;
  const copy = t();
  const dialog = document.getElementById("report-dialog");
  const titleEl = document.getElementById("report-dialog-title");
  const bodyEl = document.getElementById("report-dialog-body");
  titleEl.textContent = `${copy.reportDialogTitle}: ${placeName(stop.place)}`;

  const existingReasons = new Set(
    state.reports
      .filter(
        (r) =>
          r.scheduleId === schedule.scheduleId &&
          r.revision === schedule.revision &&
          r.stop.stopId === stop.stopId &&
          r.reporter.memberId === actor.id,
      )
      .map((r) => r.reason),
  );

  const firstAvailable = Object.keys(copy.reasons).find((k) => !existingReasons.has(k)) || "";

  bodyEl.innerHTML = `
    <div id="modal-alert-slot"></div>
    <form id="report-form">
      <fieldset class="reason-list">
        <legend class="sr-only">${esc(copy.chooseReason)}</legend>
        ${Object.entries(copy.reasons)
          .map(([key, info]) => {
            const disabled = existingReasons.has(key);
            return `
              <label class="reason-option ${disabled ? "is-disabled" : ""}">
                <input type="radio" name="reason" value="${key}" ${disabled ? "disabled" : ""} ${
                  key === firstAvailable ? "checked" : ""
                } />
                <span>
                  <span class="reason-label">${esc(info.label)} ${disabled ? `(${esc(copy.reportedBadge)})` : ""}</span>
                  <span class="reason-desc">${esc(info.desc)}</span>
                </span>
              </label>
            `;
          })
          .join("")}
      </fieldset>
      <div class="alert-actions">
        <button type="submit" class="btn-primary" ${!firstAvailable ? "disabled" : ""}>${esc(copy.submitReport)}</button>
        <button type="button" class="btn-secondary" id="modal-cancel-btn">${esc(copy.cancel)}</button>
      </div>
    </form>
  `;

  document.getElementById("modal-cancel-btn").onclick = () => closeReportModal();
  document.getElementById("report-form").onsubmit = (e) => {
    e.preventDefault();
    const formData = new FormData(e.currentTarget);
    const reason = formData.get("reason");
    if (!reason) return;

    const alertSlot = document.getElementById("modal-alert-slot");
    if (state.serverMode === "stale") {
      alertSlot.innerHTML = `
        <div class="alert alert-error" role="alert">
          <div>${esc(copy.staleError)}</div>
          <div class="alert-actions">
            <button type="button" class="btn-secondary" id="modal-reload-btn">${esc(copy.reloadLatest)}</button>
          </div>
        </div>
      `;
      document.getElementById("modal-reload-btn").onclick = () => {
        state.serverMode = "normal";
        document.getElementById("proto-mode").value = "normal";
        schedule.revision += 1;
        closeReportModal();
        render();
      };
      return;
    }

    if (
      state.serverMode === "duplicate" ||
      state.reports.some(
        (r) =>
          r.scheduleId === schedule.scheduleId &&
          r.revision === schedule.revision &&
          r.stop.stopId === stop.stopId &&
          r.reporter.memberId === actor.id &&
          r.reason === reason,
      )
    ) {
      alertSlot.innerHTML = `<div class="alert alert-error" role="alert">${esc(copy.duplicateError)}</div>`;
      return;
    }

    state.reports.unshift({
      reportId: crypto.randomUUID(),
      scheduleId: schedule.scheduleId,
      revision: schedule.revision,
      mode: schedule.mode,
      scope: schedule.scope,
      group: schedule.group,
      stop: structuredClone(stop),
      reason,
      reporter: { memberId: actor.id, displayName: actor.displayName },
      reportedAt: new Date().toISOString(),
      originatingRunId: schedule.originatingRunId,
    });

    state.banner = { type: "success", text: copy.reportSuccess };
    announce(copy.reportSuccess);
    closeReportModal();
    render();
  };

  dialog.showModal();
}

function closeReportModal() {
  const dialog = document.getElementById("report-dialog");
  if (dialog.open) dialog.close();
  if (state.lastTrigger && typeof state.lastTrigger.focus === "function") {
    state.lastTrigger.focus();
  }
}

function bindEvents(route) {
  document.querySelectorAll("[data-report-stop]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      openReportModal(route.scheduleId, e.currentTarget.dataset.reportStop, e.currentTarget);
    });
  });

  document.querySelectorAll("[data-clear-filters]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.filters = {
        scheduleReason: "",
        scheduleStopId: "",
        myReason: "",
        adminReason: "",
        adminMode: "",
        adminRunId: "",
      };
      state.serverMode = "normal";
      document.getElementById("proto-mode").value = "normal";
      render();
    });
  });

  const sReason = document.getElementById("sched-filter-reason");
  if (sReason) sReason.onchange = (e) => ((state.filters.scheduleReason = e.target.value), render());
  const sStop = document.getElementById("sched-filter-stop");
  if (sStop) sStop.onchange = (e) => ((state.filters.scheduleStopId = e.target.value), render());
  const mReason = document.getElementById("my-filter-reason");
  if (mReason) mReason.onchange = (e) => ((state.filters.myReason = e.target.value), render());
  const aReason = document.getElementById("admin-filter-reason");
  if (aReason) aReason.onchange = (e) => ((state.filters.adminReason = e.target.value), render());
  const aMode = document.getElementById("admin-filter-mode");
  if (aMode) aMode.onchange = (e) => ((state.filters.adminMode = e.target.value), render());
  const aRun = document.getElementById("admin-filter-run");
  if (aRun) aRun.onchange = (e) => ((state.filters.adminRunId = e.target.value), render());
}

function render() {
  const route = parseRoute();
  renderChrome(route);
  const root = document.getElementById("app-root");
  if (route.name === "schedule") root.innerHTML = renderScheduleView(route.scheduleId);
  else if (route.name === "myReports") root.innerHTML = renderMyReportsView();
  else if (route.name === "adminReports") root.innerHTML = renderAdminReportsView();
  else if (route.name === "adminDetail") root.innerHTML = renderAdminDetailView(route.reportId);
  bindEvents(route);
}

document.getElementById("lang-select").onchange = (e) => {
  state.locale = e.target.value;
  render();
};
document.getElementById("theme-select").onchange = (e) => {
  state.theme = e.target.value;
  render();
};
document.getElementById("proto-actor").onchange = (e) => {
  state.actorKey = e.target.value;
  state.banner = null;
  if (state.actorKey === "admin" && !location.hash.startsWith("#/admin/")) {
    location.hash = "#/admin/stop-reports";
  } else if (state.actorKey !== "admin" && location.hash.startsWith("#/admin/")) {
    location.hash = "#/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e";
  } else {
    render();
  }
};
document.getElementById("proto-mode").onchange = (e) => {
  state.serverMode = e.target.value;
  render();
};
document.getElementById("proto-toggle-group").onclick = () => {
  state.linhInGroup = !state.linhInGroup;
  render();
};
document.getElementById("proto-reset").onclick = () => {
  state.schedules = structuredClone(INITIAL_SCHEDULES);
  state.reports = structuredClone(INITIAL_REPORTS);
  state.linhInGroup = true;
  state.serverMode = "normal";
  state.banner = null;
  document.getElementById("proto-mode").value = "normal";
  render();
};
document.getElementById("report-dialog-close").onclick = () => closeReportModal();
window.addEventListener("hashchange", render);

render();
