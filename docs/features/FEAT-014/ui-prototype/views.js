import { places, travelers, tripDays } from "./data/fixtures.js";
import { availableOptions, describeChanges } from "./data/service.js";

export let locale = "vi";
export function setLocale(value) {
  locale = value;
}
export const t = (vi, en) => (locale === "vi" ? vi : en);
export const money = (value) =>
  new Intl.NumberFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    style: "currency",
    currency: "VND",
  }).format(value);
export const humanDay = (date) =>
  new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    dateStyle: "full",
    timeZone: "UTC",
  }).format(new Date(date + "T00:00:00Z"));
export const name = (id) => places[id][locale];
export const clock = (minutes) =>
  [Math.floor(minutes / 60), minutes % 60]
    .map((part) => String(part).padStart(2, "0"))
    .join(":");
export const escape = (value) =>
  String(value).replace(
    /[&<>"']/g,
    (character) =>
      ({
        "&": "&amp;",
        "<": "&lt;",
        ">": "&gt;",
        '"': "&quot;",
        "'": "&#39;",
      })[character],
  );

const iconPaths = {
  back: '<path d="m12 19-7-7 7-7M5 12h14"/>',
  edit: '<path d="m16 3 5 5-12 12-5 1 1-5ZM13 6l5 5"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  globe:
    '<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><ellipse cx="12" cy="12" rx="4" ry="10"/>',
  theme:
    '<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8m-4-4v4"/>',
  calendar:
    '<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M16 3v4M8 3v4M3 10h18"/>',
  check: '<path d="m20 6-11 11-5-5"/>',
};
export function icon(key) {
  return (
    '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true">' +
    iconPaths[key] +
    "</svg>"
  );
}
export function action(key, label, options = {}) {
  const { id, tone, disabled, glyph, extra = "" } = options;
  return `<button type="button" ${tone ? 'class="' + tone + '"' : ""} data-action="${key}" ${id ? 'data-id="' + escape(id) + '"' : ""} ${disabled ? "disabled" : ""} ${extra}>${glyph ? icon(glyph) : ""}${escape(label)}</button>`;
}
export function notice(title, body, options = {}) {
  const { tone = "", controls = "", id = "notice", live = false } = options;
  return `<section class="notice ${tone}" id="${id}" ${live ? 'role="status"' : ""} tabindex="-1" aria-labelledby="${id}-title"><h2 id="${id}-title">${escape(title)}</h2><p>${escape(body)}</p>${controls ? '<div class="inline">' + controls + "</div>" : ""}</section>`;
}
export function issueText(issue) {
  switch (issue.code) {
    case "empty":
      return t("Thêm ít nhất một điểm dừng.", "Add at least one stop.");
    case "hours":
      return t(
        "Điểm dừng phải nằm trong khung giờ 08:00–19:00.",
        "Keep the stop within 08:00–19:00.",
      );
    case "gap":
      return t(
        "Chừa ít nhất 15 phút di chuyển từ điểm trước.",
        "Leave at least 15 minutes to travel from the previous stop.",
      );
    case "rain":
      return t(
        "Điểm ngoài trời trùng khung giờ có xác suất mưa 61%. Đổi giờ hoặc chọn điểm trong nhà.",
        "This outdoor stop overlaps a 61% rain forecast. Change the time or choose an indoor stop.",
      );
    case "holiday":
      return t(
        "Chưa xác minh giờ lễ của bảo tàng. Đang dùng giờ mở cửa thường lệ.",
        "Holiday hours for the museum are unverified. Regular hours were used.",
      );
    case "missingOption":
      return (
        t(
          "Chọn vé hoặc mục vào cửa miễn phí cho ",
          "Select admission or a free-entry option for ",
        ) +
        issue.person +
        "."
      );
    case "budget":
      return t(
        "Tổng chi phí vượt ngân sách nhóm. Kiểm tra lại các lựa chọn.",
        "The group total exceeds the budget. Review your selections.",
      );
    default:
      return "";
  }
}
function optionsView(stop, mode) {
  const choices = availableOptions(stop, mode);
  if (!choices.length) return "";
  const selected = Object.values(stop.selections).flatMap(Object.keys).length;
  return `<details class="stop-options" data-options="${stop.id}"><summary>${t("Lựa chọn theo người", "Options by traveler")} (${selected})</summary>
  ${travelers
    .map(
      (traveler) =>
        `<fieldset><legend>${traveler.name}</legend>${choices
          .map((option) => {
            const quantity = stop.selections[traveler.id]?.[option.id] || 0;
            const description = option[locale] + " · " + money(option.price);
            return `<div class="option-row"><label><input type="checkbox" data-stop="${stop.id}" data-person="${traveler.id}" data-option="${option.id}" ${quantity ? "checked" : ""} /> ${escape(description)}</label>${mode === "agent" && quantity && !option.covers ? `<label>${t("Số lượng", "Quantity")} <input type="number" min="1" step="1" value="${quantity}" data-stop="${stop.id}" data-person="${traveler.id}" data-quantity="${option.id}" /></label>` : ""}</div>`;
          })
          .join("")}</fieldset>`,
    )
    .join("")}</details>`;
}
function savedSelections(stop, mode, attempted = false) {
  const choices = availableOptions(stop, mode);
  const rows = travelers.flatMap((person) => {
    const options = choices.filter(
      (option) => stop.selections[person.id]?.[option.id],
    );
    if (!options.length) return [];
    return [
      `<li>${person.name}: ${options.map((option) => escape(option[locale]) + (stop.selections[person.id][option.id] > 1 ? " × " + stop.selections[person.id][option.id] : "")).join(", ")}</li>`,
    ];
  });
  return rows.length
    ? `<details class="stop-options"><summary>${attempted ? t("Lựa chọn bạn đã sửa", "Your proposed selections") : t("Lựa chọn đã lưu", "Saved selections")}</summary><ul>${rows.join("")}</ul></details>`
    : "";
}
function stopView(stop, index, count, rules) {
  const { editing, mode, checks, locked } = rules;
  const title = name(stop.place);
  const id = stop.id;
  const opts = { id, disabled: locked };
  const notes = checks?.issues.filter((issue) => issue.stopId === id) || [];
  const costs = checks?.costs.get(id) || [];
  return `<li class="${editing ? "edit-stop" : ""}" id="stop-${id}" tabindex="-1" aria-label="${escape(t("Điểm ", "Stop ") + (index + 1) + ": " + title)}">
  <div class="route-marker" aria-hidden="true"><span>${index + 1}</span></div><div class="stop-body">
    <div class="stop-head"><h3>${escape(title)}</h3>${!editing ? `<span class="time">${clock(stop.start)}–${clock(stop.start + stop.duration)}</span>` : ""}</div>
    <p class="meta">${escape(t(places[stop.place].area, places[stop.place].areaEn))} · ${places[stop.place].indoor ? t("Trong nhà", "Indoor") : t("Ngoài trời", "Outdoor")}</p>
    ${
      editing
        ? `<div class="stop-form">
      <label>${t("Giờ đến", "Arrival time")}<input type="time" required value="${clock(stop.start)}" data-time="${id}" ${locked ? "disabled" : ""} /></label>
      <label>${t("Thời lượng (phút)", "Duration (minutes)")}<input type="number" required min="1" max="1440" value="${stop.duration}" data-duration="${id}" ${locked ? "disabled" : ""} /></label>
    </div><p class="meta">${t("Kết thúc lúc ", "Ends at ")}<strong>${clock(stop.start + stop.duration)}</strong></p>
    ${locked ? savedSelections(stop, mode) : optionsView(stop, mode)}
    ${notes.length ? '<ul class="issue-list"><li>' + notes.map(issueText).map(escape).join("</li><li>") + "</li></ul>" : ""}
    ${costs.length ? `<details class="stop-costs"><summary>${t("Chi phí tại điểm dừng", "Spending at this stop")}</summary><dl>${costs.map((row) => `<div class="figure-row"><dt>${row.name}</dt><dd>${money(row.cost)}</dd></div>`).join("")}</dl></details>` : ""}
    <div class="stop-actions">
      ${action("up", t("Lên", "Up"), { ...opts, disabled: locked || index === 0, extra: 'aria-label="' + escape(t("Đưa lên: ", "Move up: ") + title) + '"' })}
      ${action("down", t("Xuống", "Down"), { ...opts, disabled: locked || index + 1 === count, extra: 'aria-label="' + escape(t("Đưa xuống: ", "Move down: ") + title) + '"' })}
      ${action("move-day", t("Đổi ngày", "Move day"), { ...opts, extra: 'aria-label="' + escape(t("Đổi ngày: ", "Move day: ") + title) + '"' })}
      ${action("replace", t("Đổi địa điểm", "Replace place"), { ...opts, extra: 'aria-label="' + escape(t("Đổi địa điểm: ", "Replace place: ") + title) + '"' })}
      ${action("remove", t("Xóa", "Remove"), { ...opts, extra: 'aria-label="' + escape(t("Xóa: ", "Remove: ") + title) + '"' })}
    </div>`
        : savedSelections(stop, mode)
    }
  </div></li>`;
}
export function itinerary(stops, rules) {
  const heading = rules.editing
    ? t("Điểm dừng", "Stops")
    : t("Lộ trình", "Itinerary");
  return `<section class="panel surface" aria-labelledby="itinerary-heading">
    <div class="section-head"><h2 id="itinerary-heading">${heading}</h2><span class="meta">${stops.length} ${t("điểm dừng", "stops")}</span></div>
    <div class="days">${tripDays
      .map((date) => {
        const rows = stops.filter((stop) => stop.date === date);
        const dayLabel = rules.past ? "2026-12-" + date.slice(-2) : date;
        return `<section class="day" aria-labelledby="day-${date}"><div class="day-head"><div><h3 id="day-${date}">${escape(humanDay(dayLabel))}</h3><p class="meta">08:00–19:00${rules.editing && rows.length >= 12 ? " · " + t("Đã đủ 12 điểm", "12-stop limit reached") : ""}</p></div>${rules.editing ? action("add", t("Thêm điểm", "Add a stop"), { id: date, disabled: rules.locked || rows.length >= 12, glyph: "plus" }) : ""}</div>
      ${rows.length ? '<ol class="timeline">' + rows.map((row, index) => stopView(row, index, rows.length, rules)).join("") + "</ol>" : `<p class="empty">${t("Chưa có điểm dừng trong ngày này.", "There are no stops on this day.")}</p>`}</section>`;
      })
      .join("")}</div></section>`;
}
export function figures(
  evaluation,
  title,
  editing,
  button = "",
  { over = false, individual = false, headingId = "spend-title" } = {},
) {
  const points = evaluation
    ? Math.min(100, Math.round((evaluation.total / evaluation.budget) * 100))
    : 0;
  return `<section class="surface panel bill" aria-labelledby="${headingId}"><h2 id="${headingId}">${title}</h2>
    ${
      evaluation
        ? `<div>
      ${editing || individual ? "" : `<span class="chip ${over ? "bad" : "ok"}">${over ? t("Vượt ngân sách", "Over budget") : t("Trong ngân sách", "Within budget")}</span>`}
      <p class="meta">${individual ? t("Chi phí ước tính", "Estimated spending") : t("Tổng chi phí nhóm", "Group total")}</p><p class="total">${money(evaluation.total)}</p>
      <p class="meta">${individual ? t("Ngân sách", "Budget") : editing ? t("Ngân sách nhóm", "Group budget") : t("Ngân sách nhóm hiện tại", "Current group budget")} ${money(evaluation.budget)}</p>
    </div><div class="meter ${over ? "over" : ""}" aria-hidden="true"><span style="width:${Math.max(0, points)}%"></span></div>
    <dl>${evaluation.estimates.map((estimate) => `<div class="figure-row"><dt>${estimate.name}</dt><dd>${money(estimate.cost)}${estimate.complete ? "" : " · " + t("Chưa đủ", "Incomplete")}</dd></div>`).join("")}</dl>`
        : `<p class="meta">${t("Kiểm tra các thay đổi để xem chi phí mới và điều kiện của lịch.", "Check the changes to see current spending and itinerary rules.")}</p>`
    }
    ${button}
  </section>`;
}
export function comparison(latest, attempted, selectedDay, mode) {
  const differences = new Set(
    describeChanges(latest, attempted).map(({ stop }) => stop.id),
  );
  const cards = [
    [latest, t("Lịch đã lưu mới nhất", "Latest saved itinerary"), false],
    [attempted, t("Phần sửa của bạn", "Your attempted changes"), true],
  ];
  return `<section class="surface panel" aria-labelledby="comparison-title"><h2 id="comparison-title">${t("Đối chiếu lịch theo ngày", "Compare itineraries by day")}</h2>
    <div class="day-links" role="group" aria-label="${t("Ngày đối chiếu", "Day to compare")}">${tripDays.map((date, index) => action("compare-day", t("Ngày ", "Day ") + (index + 1), { id: date, extra: 'aria-pressed="' + (date === selectedDay) + '"' })).join("")}</div>
    <div class="compare-grid">${cards
      .map(([stops, title, proposed]) => {
        const rows = stops.filter((stop) => stop.date === selectedDay);
        return `<div class="surface panel"><h3>${title}</h3><p class="meta">${escape(humanDay(selectedDay))}</p>${rows.length ? "<ol>" + rows.map((stop) => `<li ${differences.has(stop.id) ? 'class="different"' : ""}><strong>${escape(name(stop.place))}</strong>${differences.has(stop.id) ? ` <span class="sr-only">${t("Khác giữa hai bản", "Differs between versions")}</span>` : ""}<br /><span class="time">${clock(stop.start)}–${clock(stop.start + stop.duration)}</span>${savedSelections(stop, mode, proposed)}</li>`).join("") + "</ol>" : `<p class="meta">${t("Không có điểm dừng.", "No stops.")}</p>`}</div>`;
      })
      .join("")}</div></section>`;
}
export function reviewSummary(before, after) {
  const changes = describeChanges(before, after);
  if (!changes.length) return "";
  return `<ul class="review-changes">${changes
    .map(({ kind, stop }) => {
      const label = {
        added: t("Thêm", "Added"),
        removed: t("Xóa", "Removed"),
        changed: t("Thay đổi", "Changed"),
      }[kind];
      const previous = before.find((candidate) => candidate.id === stop.id);
      const time = `${clock(stop.start)}–${clock(stop.start + stop.duration)}`;
      const previousTime =
        previous &&
        `${clock(previous.start)}–${clock(previous.start + previous.duration)}`;
      const changedTime = previousTime && previousTime !== time;
      const changedDate = previous && previous.date !== stop.date;
      const changedOptions =
        previous &&
        JSON.stringify(previous.selections) !== JSON.stringify(stop.selections);
      return `<li><strong>${escape(label)}</strong> · ${escape(name(stop.place))}
      <span class="meta">(${changedTime ? `<s>${previousTime}</s> → ` : ""}${time})</span>
      ${changedDate ? `<br><span class="meta">${escape(humanDay(stop.date))}</span>` : ""}
      ${changedOptions ? `<br><span class="meta">${t("Đã đổi lựa chọn theo người", "Traveler selections changed")}</span>` : ""}</li>`;
    })
    .join("")}</ul>`;
}
