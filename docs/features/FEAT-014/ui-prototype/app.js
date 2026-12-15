import {
  initialStops,
  newStop,
  places,
  scenarios,
  travelers,
  tripDays,
} from "./data/fixtures.js";
import { availableOptions, evaluate } from "./data/service.js";
import {
  action,
  clock,
  comparison,
  escape,
  figures,
  humanDay,
  icon,
  issueText,
  itinerary,
  locale,
  money,
  name,
  notice,
  reviewSummary,
  setLocale,
  t,
} from "./views.js";

const saved = "#saved";
const detail = "#/schedules/saigon-weekend";
const editor = detail + "/edit";
const main = document.querySelector("main");
const dialog = document.querySelector("dialog");
const announcement = document.querySelector("#announcement");

let route = saved;
let sequence = 0;
let scenario = "normal";
let state;
let triggeringControl;
let epoch = 0;
let openOptions = new Set();
const copy = (value) => structuredClone(value);
const tripName = () => t("Cuối tuần Sài Gòn", "Saigon Weekend");
const tripDates = () =>
  scenario === "past"
    ? t("1–2 tháng 12, 2026", "1–2 December 2026")
    : t("1–2 tháng 1, 2027", "1–2 January 2027");
const dirty = () =>
  state.draft && JSON.stringify(state.draft) !== JSON.stringify(state.accepted);
const permitted = () =>
  ![
    "past",
    "individual",
    "legacy",
    "missing",
    "signed-out",
    "loading",
    "load-error",
  ].includes(scenario) && !state.revoked;
const group = () => scenario !== "individual";
const mode = () => (scenario === "agent" ? "agent" : "manual");
const evaluation = (
  stops,
  priceShift = state.priceShift,
  withFaults = true,
) => {
  const result = evaluate(stops, {
    budget: state.budget,
    mode: mode(),
    scenario: withFaults ? scenario : "normal",
    priceShift,
  });
  if (!group()) {
    result.estimates = result.estimates.slice(0, 1);
    result.total = result.estimates[0].cost;
  }
  return result;
};

function reset(which, target = detail) {
  epoch++;
  if (dialog.open) closeDialog(false);
  scenario = which;
  sequence = 0;
  let stops = initialStops();
  if (mode() === "agent") {
    for (const stop of stops) {
      const admission = availableOptions(stop, "agent").find(
        (option) => option.covers,
      );
      for (const person of travelers) {
        stop.selections[person.id] = {
          ...stop.selections[person.id],
          [admission.id]: 1,
        };
      }
    }
  }
  if (!group()) stops = stops.slice(0, 2);
  state = {
    accepted: stops,
    acceptedFigures: null,
    revision: 3,
    draft: null,
    evaluated: null,
    review: null,
    attempted: null,
    compareDay: tripDays[0],
    conflict: false,
    success: false,
    revoked: false,
    busy: "",
    outcome: "",
    priceShift: 0,
    budget: 500000,
    scenarioUsed: false,
  };
  state.acceptedFigures = evaluation(stops, 0, false);
  openOptions = new Set();
  go(target, true);
  if (which === "loading") {
    const requestEpoch = epoch;
    setTimeout(() => {
      if (epoch !== requestEpoch) return;
      scenario = "normal";
      go(route, true);
      renderTools();
    }, 900);
  }
}
function announce(message) {
  announcement.textContent = "";
  requestAnimationFrame(() => {
    announcement.textContent = message;
  });
}
function focusHeading() {
  document.querySelector("h1")?.focus();
}
function preserveFocus(element = document.activeElement) {
  if (!element || !main.contains(element)) return () => {};
  const key = [
    "action",
    "id",
    "time",
    "duration",
    "stop",
    "person",
    "option",
    "quantity",
  ].filter((part) => element.dataset[part] !== undefined);
  if (!key.length) return () => {};
  return () =>
    Array.from(main.querySelectorAll("button,input"))
      .find(
        (node) =>
          key.every((part) => node.dataset[part] === element.dataset[part]) &&
          !node.disabled,
      )
      ?.focus({ preventScroll: true });
}
function go(target, replace = false) {
  if (dialog.open) closeDialog(false);
  if (target !== editor) {
    state.draft = state.evaluated = state.review = state.attempted = null;
    state.conflict = false;
    state.outcome = "";
    openOptions.clear();
  } else if (!state.draft && permitted()) {
    state.draft = copy(state.accepted);
    state.success = false;
  }
  route = target;
  if (location.hash !== target)
    history[replace ? "replaceState" : "pushState"](null, "", target);
  render();
  window.scrollTo(0, 0);
  focusHeading();
}
function heading(title, context = "", details = "", extra = "", back = saved) {
  const backLabel =
    back === detail
      ? t("Về lịch đã lưu", "Back to saved itinerary")
      : t("Về kế hoạch đã lưu", "Back to saved plans");
  return `${route === saved ? "" : `<a class="plain-link" href="${back}">${icon("back")}${backLabel}</a>`}
  <div class="heading"><div>${context ? '<p class="context">' + escape(context) + "</p>" : ""}<h1 tabindex="-1">${escape(title)}</h1>${details ? '<p class="secondary">' + escape(details) + "</p>" : ""}</div>${extra ? '<div class="heading-actions">' + extra + "</div>" : ""}</div>`;
}
function listView() {
  const title = heading(
    t("Kế hoạch của tôi", "My plans"),
    "",
    t("Đã lưu", "Saved"),
  );
  if (state.revoked || ["missing", "signed-out"].includes(scenario)) {
    return (
      title +
      `<p class="empty">${t("Không có lịch đã lưu để hiển thị.", "There are no saved itineraries to display.")}</p>`
    );
  }
  const over = state.acceptedFigures.total > state.budget;
  return (
    title +
    `<article class="saved-card surface panel"><p class="context">${group() ? tripName() : t("Chuyến đi cá nhân", "Individual trip")}</p><h2><a href="${detail}">${tripDates()}</a></h2><p class="secondary">${t("Lịch trình đã lưu", "Saved itinerary")}</p>${group() ? `<div class="inline"><span class="chip ${over ? "bad" : "ok"}">${over ? t("Vượt ngân sách", "Over budget") : t("Trong ngân sách", "Within budget")}</span></div>` : ""}</article>`
  );
}
function accessView() {
  if (scenario === "loading")
    return (
      heading(t("Lịch đã lưu", "Saved itinerary")) +
      notice(
        t("Đang tải lịch", "Loading itinerary"),
        t(
          "Đang lấy phiên bản mới nhất của lịch đã lưu.",
          "Retrieving the latest accepted itinerary.",
        ),
        { live: true },
      )
    );
  if (state.revoked)
    return (
      heading(t("Bạn không còn quyền truy cập", "You no longer have access")) +
      notice(
        t("Phiên sửa đã kết thúc", "Editing session ended"),
        t(
          "Lịch và phần sửa đã được đóng. Quay lại Kế hoạch để xem những lịch bạn còn quyền truy cập.",
          "The itinerary and your edits have been closed. Return to Plans to see the itineraries you can still access.",
        ),
        { tone: "error" },
      )
    );
  if (scenario === "signed-out")
    return (
      heading(t("Đăng nhập để xem lịch", "Sign in to view the itinerary")) +
      notice(
        t("Cần đăng nhập", "Sign-in required"),
        t(
          "Mở lại lịch sau khi đăng nhập với tài khoản thành viên.",
          "Reopen the itinerary after signing in with a member account.",
        ),
      )
    );
  if (scenario === "missing")
    return (
      heading(t("Không tìm thấy lịch", "Itinerary not found")) +
      notice(
        t("Không thể mở lịch này", "This itinerary cannot be opened"),
        t(
          "Lịch không tồn tại hoặc tài khoản của bạn không có quyền xem.",
          "The itinerary is missing or your account cannot access it.",
        ),
      )
    );
  if (scenario === "load-error")
    return (
      heading(t("Chưa tải được lịch", "Could not load itinerary")) +
      notice(
        t("Không thể kết nối", "Connection unavailable"),
        t("Thử tải lại lịch đã lưu.", "Try loading the saved itinerary again."),
        {
          tone: "error",
          controls: action("retry-load", t("Thử lại", "Try again")),
        },
      )
    );
  return "";
}
function readOnlyNotice() {
  if (scenario === "past")
    return notice(
      t("Lịch đã qua ngày khởi hành", "The departure date has passed"),
      t(
        "Bạn vẫn có thể xem lịch đã lưu.",
        "You can still view the saved itinerary.",
      ),
    );
  if (scenario === "individual")
    return notice(
      t("Lịch cá nhân", "Individual itinerary"),
      t(
        "Chỉnh sửa lịch đã lưu chỉ khả dụng cho lịch nhóm.",
        "Shared editing is available for group itineraries.",
      ),
    );
  if (scenario === "legacy")
    return notice(
      t("Lịch chỉ đọc", "Read-only itinerary"),
      t(
        "Phiên bản hiện tại chưa hỗ trợ chỉnh sửa lịch này.",
        "This version does not support editing this itinerary.",
      ),
    );
  return "";
}
function detailView() {
  const more = permitted()
    ? `<a class="button-link primary" href="${editor}">${icon("edit")}${t("Sửa lịch trình", "Edit itinerary")}</a>`
    : "";
  const context = group()
    ? tripName()
    : t("Chuyến đi cá nhân", "Individual trip");
  return (
    heading(
      tripDates(),
      context,
      group()
        ? t("An đã lưu lịch · 3 người", "Saved by An · 3 travelers")
        : t("An đã lưu lịch · 1 người", "Saved by An · 1 traveler"),
      more,
    ) +
    (state.success
      ? notice(
          t("Đã cập nhật lịch", "Itinerary updated"),
          t(
            "Thành viên nhóm sẽ thấy lịch này khi mở lại.",
            "Group members will see this itinerary when they reopen it.",
          ),
          { tone: "success", live: true },
        )
      : "") +
    readOnlyNotice() +
    `<div class="workspace">${itinerary(state.accepted, { mode: mode(), past: scenario === "past" })}
    <aside class="stack">${figures({ ...state.acceptedFigures, budget: state.budget }, t("Chi phí đã lưu", "Saved spending"), false, "", { individual: !group(), over: state.acceptedFigures.total > state.budget })}
    ${state.acceptedFigures.warnings.length ? warningPanel(state.acceptedFigures.warnings) : ""}</aside></div>`
  );
}
function warningPanel(warnings, id = "evidence-warnings") {
  return notice(
    t("Lưu ý về dữ liệu", "Evidence warnings"),
    warnings.map(issueText).join(" "),
    { id },
  );
}
function editChecks() {
  const result = state.evaluated;
  if (!result) return "";
  if (result.issues.length)
    return `<section class="notice error" id="issues" tabindex="-1" aria-labelledby="issues-heading"><h2 id="issues-heading">${t("Cần sửa trước khi cập nhật", "Fix these issues before updating")}</h2><ul class="issue-list">${result.issues.map((issue) => `<li>${escape(issueText(issue))}${issue.stopId ? "<br>" + action("jump", t("Đến điểm dừng", "Go to stop"), { id: issue.stopId }) : ""}</li>`).join("")}</ul></section>`;
  return result.warnings.length ? warningPanel(result.warnings) : "";
}
function editorFeedback() {
  if (state.conflict)
    return notice(
      t(
        "Lịch vừa được thành viên khác cập nhật",
        "Another member updated this itinerary",
      ),
      t(
        "Bản sửa của bạn vẫn ở đây. Xem bản mới nhất theo từng ngày rồi chọn những thay đổi cần áp dụng lại.",
        "Your edits are still here. Compare by day, then choose which changes to reapply.",
      ),
      {
        id: "conflict",
        controls: action(
          "rebase",
          t("Sửa từ lịch mới nhất", "Edit from the latest itinerary"),
          { tone: "primary" },
        ),
      },
    );
  if (state.outcome === "rebased")
    return notice(
      t("Đang sửa từ lịch mới nhất", "Editing the latest itinerary"),
      t(
        "Phần sửa trước vẫn hiển thị để bạn đối chiếu và áp dụng lại thủ công.",
        "Your earlier edits remain available for comparison and manual reapplication.",
      ),
      { id: "recovery" },
    );
  if (state.outcome === "unavailable")
    return notice(
      t("Chưa kiểm tra được lịch", "Cannot check this itinerary yet"),
      t(
        "Dữ liệu địa điểm tạm thời chưa có. Phần sửa vẫn ở đây. Thử kiểm tra lại sau.",
        "Checked place data is temporarily unavailable. Your edits are still here. Try checking again.",
      ),
      { id: "retry", tone: "error" },
    );
  if (state.outcome === "lost")
    return notice(
      t("Chưa nhận được kết quả cập nhật", "The update response was lost"),
      t(
        "Tải lịch mới nhất để kiểm tra kết quả trước khi gửi lại.",
        "Load the latest itinerary to check the result before submitting again.",
      ),
      {
        id: "recover",
        controls: action(
          "recover",
          t("Tải lịch mới nhất", "Load latest itinerary"),
          { tone: "primary" },
        ),
      },
    );
  return "";
}
function editView() {
  if (!permitted()) return detailView();
  const waiting = state.busy || state.conflict || state.outcome === "lost";
  const reviewLabel =
    state.busy === "preview"
      ? t("Đang kiểm tra…", "Checking…")
      : t("Kiểm tra và xem lại", "Check and review");
  return (
    heading(
      t("Sửa lịch trình", "Edit itinerary"),
      tripName(),
      tripDates() + " · " + t("Giờ TP.HCM", "Ho Chi Minh City time"),
      "",
      detail,
    ) +
    editorFeedback() +
    (state.attempted
      ? comparison(state.accepted, state.attempted, state.compareDay, mode())
      : "") +
    (state.conflict || state.outcome === "lost"
      ? ""
      : `<div class="workspace">
      ${itinerary(state.draft, { editing: true, locked: Boolean(waiting), checks: state.evaluated, mode: mode() })}
      <aside class="stack" id="review-panel">${editChecks()}${figures(state.evaluated, t("Chi phí và kiểm tra", "Spending and checks"), true, action("preview", reviewLabel, { tone: "primary desktop-review", disabled: Boolean(waiting) || !dirty() }))}</aside>
    </div><div class="mobile-review surface">${action("preview", reviewLabel, { tone: "primary", disabled: Boolean(waiting) || !dirty() })}</div>`)
  );
}
function render() {
  const restore = preserveFocus();
  for (const details of main.querySelectorAll("details[data-options]")) {
    if (details.open) openOptions.add(details.dataset.options);
    else openOptions.delete(details.dataset.options);
  }
  document.documentElement.lang = locale;
  document.querySelector(".skip").textContent = t(
    "Đến nội dung chính",
    "Skip to main content",
  );
  document
    .querySelector(".product-nav")
    .setAttribute("aria-label", t("Điều hướng chính", "Main navigation"));
  document.querySelector("#plans-link").textContent = t("Kế hoạch", "Plans");
  document.title =
    (route === editor
      ? t("Sửa lịch trình", "Edit itinerary")
      : route === detail
        ? tripName()
        : t("Kế hoạch đã lưu", "Saved plans")) + " | TripMind";
  main.innerHTML =
    route === saved
      ? listView()
      : accessView() || (route === editor ? editView() : detailView());
  for (const details of main.querySelectorAll("details[data-options]")) {
    details.open = openOptions.has(details.dataset.options);
  }
  restore();
}

function showDialog(title, body, controls = "", focus = "") {
  if (!dialog.open) triggeringControl = document.activeElement;
  dialog.innerHTML = `<div class="dialog-content"><h2 id="overlay-title" tabindex="-1">${escape(title)}</h2>${body}${controls ? '<div class="dialog-actions">' + controls + "</div>" : ""}</div>`;
  if (!dialog.open) dialog.showModal();
  (
    dialog.querySelector(focus || "#overlay-title") ||
    dialog.querySelector("#overlay-title")
  ).focus();
}
function closeDialog(restore = true) {
  if (dialog.open) dialog.close();
  if (restore && triggeringControl?.isConnected) triggeringControl.focus();
}
const closeButton = () => action("close", t("Đóng", "Close"));
function confirmLeave(target) {
  showDialog(
    t("Rời trang chỉnh sửa?", "Leave the editor?"),
    `<p>${t("Các thay đổi chưa cập nhật sẽ mất khi bạn rời trang.", "Unpublished changes will be lost when you leave this page.")}</p>`,
    action("close", t("Tiếp tục sửa", "Keep editing")) +
      action("leave", t("Rời trang", "Leave editor"), {
        id: target,
        tone: "primary",
      }),
  );
}
function openReview(reason = "") {
  const result = state.review;
  const title =
    reason === "estimate"
      ? t("Chi phí vừa thay đổi", "Spending has changed")
      : t("Xem lại thay đổi", "Review changes");
  const description =
    reason === "estimate"
      ? t(
          "Giá dữ liệu đã thay đổi. Kiểm tra chi phí mới trước khi cập nhật lịch nhóm.",
          "Checked prices changed. Review the new amounts before updating the group itinerary.",
        )
      : t(
          "Lịch mới sẽ hiển thị cho các thành viên nhóm sau khi bạn xác nhận.",
          "The revised itinerary will be visible to group members after you confirm.",
        );
  const previous =
    reason === "estimate" && state.previousReview
      ? `<p class="meta">${t("Tổng trước đó", "Previous total")} ${money(state.previousReview.total)} · ${t("Tổng mới", "New total")} ${money(result.total)}</p>`
      : "";
  showDialog(
    title,
    `<p>${description}</p>${previous}${reviewSummary(state.accepted, state.draft)}${figures(result, t("Chi phí sau khi sửa", "Proposed spending"), true, "", { headingId: "review-spending" })}${result.warnings.length ? warningPanel(result.warnings, "review-warnings") : ""}${reason === "error" ? notice(t("Cập nhật chưa thành công", "Update failed"), t("Lịch đã lưu vẫn giữ nguyên. Bạn có thể thử gửi lại.", "The saved itinerary is unchanged. You can submit again."), { tone: "error" }) : ""}`,
    action("close", t("Quay lại sửa", "Back to editing"), {
      disabled: Boolean(state.busy),
    }) +
      action(
        "submit",
        state.busy
          ? t("Đang cập nhật…", "Updating…")
          : t("Cập nhật lịch nhóm", "Update group itinerary"),
        { tone: "primary", disabled: Boolean(state.busy) },
      ),
  );
}
function openPlacePicker(id, replacing) {
  const title = replacing
    ? t("Đổi địa điểm", "Replace place")
    : t("Thêm điểm dừng", "Add a stop");
  const label = t("Tìm địa điểm", "Search places");
  showDialog(
    title,
    `<label for="place-query" class="field">${label}</label><input id="place-query" class="picker-query" role="combobox" aria-autocomplete="list" aria-controls="place-results" aria-expanded="true" autocomplete="off"><div id="place-results" class="place-results" role="listbox" aria-label="${label}"></div>`,
    closeButton(),
    "#place-query",
  );
  const input = dialog.querySelector("input");
  const results = dialog.querySelector("#place-results");
  let active = -1;
  function setActive(index) {
    const items = Array.from(results.querySelectorAll("button"));
    active = items.length ? (index + items.length) % items.length : -1;
    items.forEach((item, itemIndex) =>
      item.setAttribute("aria-selected", String(itemIndex === active)),
    );
    if (active >= 0)
      input.setAttribute("aria-activedescendant", items[active].id);
    else input.removeAttribute("aria-activedescendant");
  }
  function filter() {
    const query = input.value.trim().toLocaleLowerCase(locale);
    const options = Object.entries(places).filter(
      ([key, place]) =>
        name(key).toLocaleLowerCase(locale).includes(query) ||
        place.vi.toLocaleLowerCase("vi").includes(query),
    );
    results.innerHTML = options
      .map(
        ([key, place]) =>
          `<button type="button" class="place-result" id="place-${key}" tabindex="-1" role="option" aria-selected="false" data-action="${replacing ? "choose-replacement" : "choose-add"}" data-id="${id}" data-place="${key}"><strong>${escape(name(key))}</strong><span class="meta">${escape(t(place.area, place.areaEn))}</span></button>`,
      )
      .join("");
    input.setAttribute("aria-expanded", String(options.length > 0));
    results.hidden = !options.length;
    dialog.querySelector("#picker-empty")?.remove();
    if (!options.length)
      results.insertAdjacentHTML(
        "afterend",
        `<p id="picker-empty" role="status">${t("Không tìm thấy địa điểm phù hợp.", "No matching places.")}</p>`,
      );
    setActive(0);
  }
  input.addEventListener("input", filter);
  input.addEventListener("keydown", (event) => {
    if (["ArrowDown", "ArrowUp"].includes(event.key)) {
      event.preventDefault();
      setActive(active + (event.key === "ArrowDown" ? 1 : -1));
      results
        .querySelector('[aria-selected="true"]')
        ?.scrollIntoView({ block: "nearest" });
    } else if (event.key === "Enter") {
      event.preventDefault();
      results.querySelector('[aria-selected="true"]')?.click();
    }
  });
  filter();
}
function moveDialog(id) {
  const stop = state.draft.find((item) => item.id === id);
  showDialog(
    t("Đổi ngày của điểm dừng", "Move stop to another day"),
    `<p>${escape(name(stop.place))}</p><div class="stack">${tripDays
      .filter((day) => day !== stop.date)
      .map((day) => {
        const full =
          state.draft.filter((item) => item.date === day).length >= 12;
        return `<button type="button" data-action="move-target" data-id="${id}" data-date="${day}" ${full ? "disabled" : ""}>${escape(humanDay(day))}${full ? " · " + t("Đã đủ 12 điểm", "12-stop limit reached") : ""}</button>`;
      })
      .join("")}</div>`,
    closeButton(),
  );
}
function invalidate({ redraw = true } = {}) {
  state.evaluated = state.review = null;
  if (state.outcome !== "rebased") state.outcome = "";
  if (redraw) render();
  else {
    const panel = main.querySelector("#review-panel");
    if (panel)
      panel.innerHTML = figures(
        null,
        t("Chi phí và kiểm tra", "Spending and checks"),
        true,
        action("preview", t("Kiểm tra và xem lại", "Check and review"), {
          tone: "primary desktop-review",
          disabled: !dirty(),
        }),
      );
    for (const button of main.querySelectorAll('[data-action="preview"]'))
      button.disabled = !dirty();
    for (const node of main.querySelectorAll(
      "#issues, .edit-stop .issue-list, .edit-stop .stop-costs, .bill dl, .bill .meter, .bill .meter + p, .bill .total",
    ))
      node.hidden = true;
    const oldFigures = main.querySelector(".bill .total")?.parentElement;
    if (oldFigures) oldFigures.hidden = true;
    const editedStop = document.activeElement.closest(".edit-stop");
    const stop = state.draft.find(
      (item) => "stop-" + item.id === editedStop?.id,
    );
    if (stop)
      editedStop.querySelector(".stop-form + p strong").textContent = clock(
        stop.start + stop.duration,
      );
  }
}
function editStop(key, id, node) {
  const stops = state.draft;
  const stop = stops.find((item) => item.id === id);
  if (key === "choose-add" || key === "choose-replacement") {
    const last = stops.filter((item) => item.date === id).at(-1);
    const newId = "local-" + ++sequence;
    if (key === "choose-add")
      stops.push(
        newStop(
          newId,
          id,
          node.dataset.place,
          last ? last.start + last.duration + 15 : 540,
          60,
        ),
      );
    else if (stop.place !== node.dataset.place) {
      stops.splice(
        stops.indexOf(stop),
        1,
        newStop(
          newId,
          stop.date,
          node.dataset.place,
          stop.start,
          stop.duration,
        ),
      );
    } else {
      closeDialog();
      return;
    }
    closeDialog(false);
    invalidate();
    main.querySelector("#stop-" + newId)?.focus();
    announce(t("Đã sửa điểm dừng.", "Stop updated."));
    return;
  }
  if (!stop) return;
  if (key === "remove") {
    const next = stops.filter(
      (item) => item.date === stop.date && item.id !== id,
    )[0];
    stops.splice(stops.indexOf(stop), 1);
    invalidate();
    (next
      ? main.querySelector("#stop-" + next.id)
      : main.querySelector(`[data-action="add"][data-id="${stop.date}"]`)
    )?.focus();
  } else if (key === "move-target") {
    const date = node.dataset.date;
    stop.date = date;
    stops.splice(stops.indexOf(stop), 1);
    stops.push(stop);
    closeDialog(false);
    invalidate();
    main.querySelector("#stop-" + id)?.focus();
  } else {
    const rows = stops.filter((item) => item.date === stop.date);
    const next = rows[rows.indexOf(stop) + (key === "up" ? -1 : 1)];
    if (!next) return;
    const a = stops.indexOf(stop);
    const b = stops.indexOf(next);
    [stops[a], stops[b]] = [stops[b], stops[a]];
    invalidate();
    if (!main.contains(document.activeElement))
      main.querySelector("#stop-" + id)?.focus();
  }
  announce(t("Đã thay đổi lộ trình.", "Itinerary order changed."));
}
function delay(work) {
  const requestEpoch = epoch;
  setTimeout(() => {
    if (epoch === requestEpoch) work();
  }, 260);
}
function preview() {
  if (state.busy || !dirty()) return;
  const invalidField = main.querySelector(".stop-form input:invalid");
  if (invalidField) {
    invalidField.reportValidity();
    return;
  }
  state.busy = "preview";
  render();
  announce(t("Đang kiểm tra lịch.", "Checking itinerary."));
  delay(() => {
    state.busy = "";
    if (scenario === "unavailable" && !state.scenarioUsed) {
      state.scenarioUsed = true;
      state.outcome = "unavailable";
      render();
      main.querySelector("#retry").focus();
      return;
    }
    state.evaluated = evaluation(state.draft);
    if (state.outcome !== "rebased") state.outcome = "";
    render();
    if (state.evaluated.issues.length) {
      main.querySelector("#issues").focus();
      return;
    }
    state.review = state.evaluated;
    Array.from(main.querySelectorAll('[data-action="preview"]'))
      .find((button) => button.getClientRects().length)
      ?.focus();
    openReview();
  });
}
function commit() {
  state.revision++;
  state.accepted = copy(state.draft);
  state.acceptedFigures = evaluation(state.accepted);
  state.success = true;
}
function submit() {
  if (state.busy || !state.review) return;
  state.busy = "submit";
  openReview();
  announce(t("Đang cập nhật lịch nhóm.", "Updating the group itinerary."));
  delay(() => {
    state.busy = "";
    if (!state.scenarioUsed && scenario === "conflict") {
      state.scenarioUsed = true;
      state.attempted = copy(state.draft);
      state.accepted[0].start += 15;
      state.revision++;
      state.conflict = true;
      state.review = state.evaluated = null;
      closeDialog(false);
      render();
      main.querySelector("#conflict").focus();
    } else if (!state.scenarioUsed && scenario === "estimate") {
      state.scenarioUsed = true;
      state.previousReview = state.review;
      state.priceShift = 5000;
      state.review = state.evaluated = evaluation(state.draft);
      openReview("estimate");
    } else if (!state.scenarioUsed && scenario === "update-invalid") {
      state.scenarioUsed = true;
      state.budget = 200000;
      state.evaluated = evaluation(state.draft);
      state.review = null;
      closeDialog(false);
      render();
      main.querySelector("#issues")?.focus();
    } else if (!state.scenarioUsed && scenario === "update-unavailable") {
      state.scenarioUsed = true;
      state.outcome = "unavailable";
      state.review = state.evaluated = null;
      closeDialog(false);
      render();
      main.querySelector("#retry").focus();
    } else if (!state.scenarioUsed && scenario === "revoked") {
      state.revoked = true;
      state.draft = state.review = state.evaluated = state.attempted = null;
      go(detail, true);
    } else if (!state.scenarioUsed && scenario === "lost") {
      state.scenarioUsed = true;
      commit();
      state.outcome = "lost";
      closeDialog(false);
      render();
      main.querySelector("#recover").focus();
    } else if (!state.scenarioUsed && scenario === "save-error") {
      state.scenarioUsed = true;
      openReview("error");
    } else {
      commit();
      go(detail, true);
      announce(t("Đã cập nhật lịch nhóm.", "Group itinerary updated."));
    }
  });
}

function chooseAction(button) {
  const { action: key, id } = button.dataset;
  switch (key) {
    case "scenario":
      reset(id);
      renderTools(true);
      return;
    case "close":
      if (!state.busy) closeDialog();
      return;
    case "leave":
      go(id, true);
      return;
    case "retry-load":
      reset("normal");
      renderTools();
      return;
    case "add":
    case "replace":
      openPlacePicker(id, key === "replace");
      return;
    case "move-day":
      moveDialog(id);
      return;
    case "preview":
      preview();
      return;
    case "submit":
      submit();
      return;
    case "recover":
      go(detail, true);
      return;
    case "rebase":
      state.conflict = false;
      state.draft = copy(state.accepted);
      state.outcome = "rebased";
      render();
      main.querySelector("#recovery").focus();
      return;
    case "compare-day":
      state.compareDay = id;
      render();
      return;
    case "jump":
      main.querySelector("#stop-" + id)?.focus();
      return;
    default:
      if (state.draft && !state.busy && !state.conflict)
        editStop(key, id, button);
  }
}
document.addEventListener("click", (event) => {
  const button = event.target.closest("button[data-action]");
  if (button) {
    chooseAction(button);
    return;
  }
  const link = event.target.closest('a[href^="#"]');
  const to = link?.getAttribute("href");
  if (![saved, detail, editor].includes(to)) return;
  event.preventDefault();
  if (state.busy || to === route) return;
  if (
    route === editor &&
    to !== editor &&
    (dirty() || state.attempted) &&
    state.outcome !== "lost"
  )
    confirmLeave(to);
  else go(to);
});
window.addEventListener("hashchange", () => {
  const target = getRoute();
  if (target === route) return;
  if (
    route === editor &&
    (state.busy || ((dirty() || state.attempted) && state.outcome !== "lost"))
  ) {
    history.replaceState(null, "", route);
    if (!state.busy) confirmLeave(target);
  } else go(target, true);
});
dialog.addEventListener("cancel", (event) => {
  event.preventDefault();
  if (!state.busy) closeDialog();
});
main.addEventListener("input", (event) => {
  const input = event.target;
  const id = input.dataset.time || input.dataset.duration;
  if (!id || !state.draft) return;
  const stop = state.draft.find((item) => item.id === id);
  if (input.validity.valid) {
    if (input.dataset.time) {
      const [hours, minutes] = input.value.split(":").map(Number);
      stop.start = hours * 60 + minutes;
    } else stop.duration = Number(input.value);
  }
  invalidate({ redraw: false });
  if (main.querySelector(".stop-form input:invalid")) {
    for (const button of main.querySelectorAll('[data-action="preview"]'))
      button.disabled = true;
  }
});
main.addEventListener("change", (event) => {
  const input = event.target;
  const { stop: stopId, person, option, quantity } = input.dataset;
  if (!stopId || !state.draft) return;
  const stop = state.draft.find((item) => item.id === stopId);
  const selected = (stop.selections[person] ??= {});
  if (option) {
    if (!input.checked) delete selected[option];
    else {
      const available = availableOptions(stop, mode());
      if (available.find((item) => item.id === option)?.covers) {
        for (const item of available.filter((choice) => choice.covers))
          delete selected[item.id];
      }
      selected[option] = 1;
    }
  } else if (quantity && input.validity.valid && input.valueAsNumber > 0)
    selected[quantity] = input.valueAsNumber;
  if (Object.keys(selected).length === 0) delete stop.selections[person];
  invalidate();
});

function renderTools(open = false) {
  const tools = document.querySelector("#demo-tools");
  const wasOpen = open || tools.querySelector("details")?.open;
  tools.innerHTML = `<details ${wasOpen ? "open" : ""}><summary>${t("Kịch bản prototype", "Prototype scenarios")}</summary><div class="demo-menu">${scenarios
    .map(([id, vi, en]) =>
      action("scenario", t(vi, en), {
        id,
        extra: 'aria-pressed="' + (id === scenario) + '"',
      }),
    )
    .join("")}</div></details>`;
}
function renderPreferences() {
  const createSelect = window.createSelect;
  createSelect(
    document.querySelector("#language-picker"),
    "language",
    t("Ngôn ngữ", "Language"),
    [
      { value: "vi", label: "Tiếng Việt", lang: "vi" },
      { value: "en", label: "English", lang: "en" },
    ],
    locale,
    (value) => {
      localStorage.setItem("locale", value);
      setLocale(value);
      render();
      renderTools();
      renderPreferences();
      document.querySelector("#language").focus();
    },
    icon("globe"),
  );
  createSelect(
    document.querySelector("#theme-picker"),
    "theme",
    t("Giao diện", "Theme"),
    [
      { value: "system", label: t("Hệ thống", "System") },
      { value: "light", label: t("Sáng", "Light") },
      { value: "dark", label: t("Tối", "Dark") },
    ],
    document.documentElement.dataset.theme,
    (value) => {
      document.documentElement.dataset.theme = value;
      localStorage.setItem("theme", value);
    },
    icon("theme"),
  );
}
function getRoute() {
  return [detail, editor].includes(location.hash) ? location.hash : saved;
}
setLocale(document.documentElement.lang === "en" ? "en" : "vi");
if (
  !["light", "dark", "system"].includes(document.documentElement.dataset.theme)
)
  document.documentElement.dataset.theme = "system";
const preset = new URLSearchParams(location.search).get("scenario");
reset(scenarios.some(([id]) => id === preset) ? preset : "normal", getRoute());
renderTools();
renderPreferences();
fetch("../../../blueprint/ui-design/assets/logo.svg")
  .then((response) => {
    if (!response.ok) throw new Error("Logo unavailable");
    return response.text();
  })
  .then((logo) => {
    document.querySelector("#brand").innerHTML = logo;
  })
  .catch(() => {});
