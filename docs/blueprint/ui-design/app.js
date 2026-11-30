async function start() {
  const paths = [
    "data/vi.json",
    "data/en.json",
    "data/places.json",
    "assets/logo.svg",
  ];
  const responses = await Promise.all(paths.map((path) => fetch(path)));
  if (responses.some((response) => !response.ok)) {
    throw new Error("Unable to load demo data");
  }

  const [vi, en, places, wordmark] = await Promise.all(
    responses.map((response, index) =>
      index === 3 ? response.text() : response.json(),
    ),
  );
  const copy = { vi, en };
  const main = document.querySelector("main");
  const dialog = document.querySelector("#menu-dialog");
  const announcement = document.querySelector("#announcement");
  const reviewDialog = document.querySelector("#review-dialog");
  const language = {
    value:
      localStorage.getItem("tripmind-demo-language") === "en" ? "en" : "vi",
  };
  const theme = { value: document.documentElement.dataset.theme || "system" };
  const states = ["ready", "loading", "empty", "error", "success"];
  const screens = ["explore", "plan", "review"];
  const itineraryCost = places.reduce((sum, place) => sum + place.cost, 0);
  const icons = {
    language:
      '<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 0 20 15.3 15.3 0 0 1 0-20Z"/>',
    theme:
      '<circle cx="12" cy="12" r="10"/><path d="M12 2a10 10 0 0 1 0 20Z" fill="currentColor" stroke="none"/>',
    check: '<path d="m20 6-11 11-5-5"/>',
    reject: '<path d="m18 6-12 12M6 6l12 12"/>',
    reset:
      '<path d="M3 12a9 9 0 1 1 9 9 9.75 9.75 0 0 1-6.74-2.74L3 15M3 3v6h6"/>',
    save: '<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2Z"/><path d="M17 21v-8H7v8M7 3v5h8"/>',
  };
  const brand = document.querySelector(".brand");
  brand.innerHTML = wordmark;
  brand.querySelector("svg").setAttribute("aria-hidden", "true");

  let screen = screenFromLocation();
  let selected = 0;
  let showingMap = false;
  let state = "ready";
  let spendingLimit = 550000;
  let query = "";
  let postStatuses = initialPostStatuses();
  let stateSelect;
  let reviewIndex;

  const t = (key) => copy[language.value][key];
  const name = (place) => place[language.value];
  const locale = () => (language.value === "vi" ? "vi-VN" : "en");
  const formatMoney = (value) =>
    new Intl.NumberFormat(locale(), {
      style: "currency",
      currency: "VND",
      currencyDisplay: "code",
    }).format(value);
  const formatTime = (time) =>
    new Intl.DateTimeFormat(locale(), {
      hour: "numeric",
      minute: "2-digit",
      timeZone: "Asia/Ho_Chi_Minh",
    }).format(new Date("2026-01-01T" + time + ":00+07:00"));

  function initialPostStatuses() {
    return ["pending", "approved", "rejected"];
  }

  function screenFromLocation() {
    const hash = location.hash.slice(1);
    return screens.includes(hash) ? hash : "explore";
  }

  function icon(name) {
    return `<svg class="icon" viewBox="0 0 24 24" aria-hidden="true">${icons[name]}</svg>`;
  }

  function tooltip(id, label) {
    return `<span id="${id}" class="tooltip" role="tooltip" popover="manual">${label}</span>`;
  }

  function reviewAction(action, glyph, index) {
    const key = action === "approved" ? "approve" : "reject";
    return `<button type="button" class="icon-button" data-review="${action}" data-row="${index}"
        data-tooltip="${key}-tip-${index}" aria-label="${t(key)}">${icon(glyph)}<span class="action-text" aria-hidden="true">${t(key)}</span></button>
      ${tooltip(key + "-tip-" + index, t(key))}`;
  }

  function matchPlaces() {
    const filter = query.trim().toLocaleLowerCase(locale());
    return places
      .map((place, index) => ({ place, index }))
      .filter(({ place }) =>
        name(place).toLocaleLowerCase(locale()).includes(filter),
      );
  }

  function list(matches) {
    if (!matches.length) {
      return `<p class="empty-message">${t("none")}</p><button id="clear-search">${t("clearSearch")}</button>`;
    }
    return `<ol class="route">
            ${matches
              .map(({ place, index }) => {
                const detail =
                  screen === "plan"
                    ? [
                        formatTime(place.time),
                        formatMoney(place.cost),
                        place.minutes ? ` ${place.minutes} ${t("minute")}` : "",
                      ]
                        .filter(Boolean)
                        .join(" · ")
                    : t("city");
                return `<li><button class="stop" data-stop="${index}" aria-pressed="${index === selected}">
                    <strong>${name(place)}</strong><small>${detail}</small>
                </button></li>`;
              })
              .join("")}
        </ol>`;
  }

  function map(matches) {
    const route =
      screen === "plan" && matches.length > 1
        ? `<polyline class="route-line" points="${matches.map(({ place }) => ` ${place.x},${place.y}`.trim()).join(" ")}" fill="none" stroke-width="1" stroke-dasharray="2 1"/>`
        : "";
    return `<figure class="map ${showingMap ? "" : "map-hidden"}">
            <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
                <path class="river" d="M94 -10C76 8 68 20 82 43S99 76 62 107" fill="none" stroke-width="16"/>
                <path class="street" d="M0 27l100 52M0 64l82-59M13 100L62 0M0 87l100-26M38 100L99 4M0 9l99 37" fill="none" stroke-width="2"/>
                ${route}
            </svg>
            ${matches
              .map(
                ({ place, index }) => `<button class="pin" data-stop="${index}"
                aria-label="${index + 1}. ${name(place)}" aria-pressed="${index === selected}"
                style="left: ${place.x}%; top: ${place.y}%">${index + 1}</button>`,
              )
              .join("")}
            <figcaption>${matches.length ? t("diagram") : t("none")}</figcaption>
        </figure>`;
  }

  function reviewTable() {
    return `<section class="panel table-wrap" role="region" aria-label="${t("review")}" tabindex="0">
            <table role="table">
                <thead role="rowgroup"><tr role="row">${[
                  "post",
                  "status",
                  "code",
                  "actions",
                ]
                  .map(
                    (key) =>
                      `<th role="columnheader" scope="col">${t(key)}</th>`,
                  )
                  .join("")}</tr></thead>
                <tbody role="rowgroup">${postStatuses
                  .map(
                    (status, index) => `<tr role="row">
                    <th role="rowheader" scope="row">${t("post" + (index + 1))}</th>
                    <td role="cell"><span class="cell-label" aria-hidden="true">${t("status")}</span>
                        <span class="chip ${status}">${t(status)}</span>
                    </td>
                    <td role="cell"><span class="cell-label" aria-hidden="true">${t("code")}</span>#TM-10${index + 1}</td>
                    <td class="review-actions-cell" role="cell"><span class="cell-label" aria-hidden="true">${t("actions")}</span>${
                      status === "pending"
                        ? `<div class="row-actions">
                            ${reviewAction("approved", "check", index)}
                            ${reviewAction("rejected", "reject", index)}
                        </div>`
                        : t("noActions")
                    }</td>
                </tr>`,
                  )
                  .join("")}</tbody>
            </table>
        </section>`;
  }

  function renderMain() {
    hideTooltip();
    main.classList.toggle("plan-page", screen === "plan");
    const lead = `<h1>${t(screen + "Title")}</h1><p class="intro">${t(screen + "Intro")}</p>`;
    if (screen === "review") {
      main.innerHTML = lead + reviewTable();
      return;
    }

    const plan = screen === "plan";
    const hasStops = !plan || !["loading", "empty"].includes(state);
    const matches = matchPlaces();
    const controls = plan
      ? `<div id="state-control"></div>
          <button id="reset" class="icon-button" data-tooltip="reset-tip" aria-label="${t("reset")}">${icon("reset")}</button>
          ${tooltip("reset-tip", t("reset"))}`
      : `<label for="search">${t("search")}</label><input type="search" id="search">`;
    const summary =
      plan && hasStops
        ? `<p><strong>${t("budget")}</strong> ${formatMoney(itineraryCost)} / ${formatMoney(spendingLimit)} (${t("cap")})</p>`
        : "";
    const budgetEditor =
      plan && hasStops
        ? `<details class="budget-editor">
          <summary>${t("editLimit")}</summary>
          <form id="budget-form" novalidate>
            <label for="limit">${t("cap")} (VND)</label>
            <p id="limit-hint">${t("limitHint")}</p>
            <input id="limit" type="text" inputmode="numeric" required aria-describedby="limit-hint limit-error" value="${spendingLimit}">
            <p id="limit-error" class="field-error" role="alert"></p>
            <button type="submit">${t("applyLimit")}</button>
          </form>
        </details>`
        : "";
    const feedback = plan && state !== "ready" ? t(state) : "";
    const action =
      plan && hasStops
        ? `<button class="primary icon-label" id="save" ${state === "error" ? "disabled aria-describedby='feedback'" : ""}>${icon("save")}${t("save")}</button>`
        : "";
    main.innerHTML = ` ${lead}
            <div class="tools">${controls}
                ${hasStops ? `<button id="map-toggle" aria-controls="views">${t(showingMap ? "list" : "map")}</button>` : ""}
            </div>
            <div id="views" class="grid ${hasStops ? "split" : ""}">
                <section class="panel list ${showingMap ? "list-hidden" : ""}" ${plan && state === "loading" ? 'aria-busy="true"' : ""}>
                    <h2>${t(plan ? "stops" : "places")}</h2>
                    ${summary}
                    <p id="feedback" class="feedback ${state}">${state === "loading" ? '<span class="spinner" aria-hidden="true"></span>' : ""}${feedback}</p>
                    ${budgetEditor}
                    <div id="results">${hasStops ? list(matches) : ""}</div>
                    ${action}
                    ${plan && state === "empty" ? `<button data-screen="explore">${t("explore")}</button>` : ""}
                </section>
                ${hasStops ? map(matches) : ""}
            </div>`;
    if (!plan) document.querySelector("#search").value = query;
    if (plan) {
      stateSelect = createSelect(
        document.querySelector("#state-control"),
        "state",
        t("scenario"),
        states.map((key) => ({ value: key, label: t(key + "Label") })),
        state,
        (value) => {
          state = value;
          spendingLimit = value === "error" ? 450000 : 550000;
          showingMap = false;
          renderMain();
          document.querySelector("#state").focus();
          announcement.textContent = state === "ready" ? "" : t(state);
        },
      );
    }
  }

  function render() {
    document.documentElement.lang = language.value;
    document.documentElement.dataset.theme = theme.value;
    document.title = t(screen) + " · TripMind";
    for (const [id, preference, options] of [
      [
        "language",
        language,
        [
          { value: "vi", label: "Tiếng Việt", lang: "vi" },
          { value: "en", label: "English", lang: "en" },
        ],
      ],
      [
        "theme",
        theme,
        ["system", "light", "dark"].map((key) => ({
          value: key,
          label: t(key),
        })),
      ],
    ]) {
      createSelect(
        document.querySelector("#" + id + "-control"),
        id,
        t(id),
        options,
        preference.value,
        (value) => {
          preference.value = value;
          localStorage.setItem("tripmind-demo-" + id, value);
          announcement.textContent = "";
          render();
          document.querySelector("#" + id).focus();
        },
        icon(id),
      );
    }
    document.querySelector("#menu-open").setAttribute("aria-label", t("menu"));
    document
      .querySelectorAll("nav")
      .forEach((el) => el.setAttribute("aria-label", t("navigation")));
    document.querySelectorAll("[data-copy]").forEach((el) => {
      el.textContent = t(el.dataset.copy);
    });
    document.querySelectorAll("nav [data-screen]").forEach((el) => {
      if (el.dataset.screen === screen) el.setAttribute("aria-current", "page");
      else el.removeAttribute("aria-current");
    });
    renderMain();
  }

  function reset() {
    selected = 0;
    showingMap = false;
    state = "ready";
    spendingLimit = 550000;
    query = "";
    postStatuses = initialPostStatuses();
    announcement.textContent = "";
  }

  function navigate(destination) {
    screen = destination;
    reset();
    if (dialog.open) dialog.close();
    render();
    window.scrollTo(0, 0);
    main.focus({ preventScroll: true });
  }

  function updateReview(index, value) {
    postStatuses[index] = value;
    renderMain();
    main.querySelector(".table-wrap").focus();
    announcement.textContent = t("post" + (index + 1)) + ". " + t(value) + ".";
  }

  window.addEventListener("hashchange", () => {
    if (screenFromLocation() !== screen) navigate(screenFromLocation());
  });

  reviewDialog.addEventListener("close", () => {
    if (reviewDialog.returnValue === "reject")
      updateReview(reviewIndex, "rejected");
  });

  document.addEventListener("click", (event) => {
    const link = event.target.closest("a[data-screen], a.brand");
    if (
      link &&
      !event.metaKey &&
      !event.ctrlKey &&
      !event.shiftKey &&
      !event.altKey
    ) {
      event.preventDefault();
      const destination = link.dataset.screen || "explore";
      if (location.hash !== "#" + destination)
        history.pushState(null, "", "#" + destination);
      navigate(destination);
      return;
    }
    const button = event.target.closest("button");
    if (!button) return;

    if (button.id === "menu-open") dialog.showModal();
    if (button.id === "menu-close") dialog.close();

    if (button.dataset.screen) {
      history.pushState(null, "", "#" + button.dataset.screen);
      navigate(button.dataset.screen);
    }

    if (button.hasAttribute("data-stop")) {
      selected = Number(button.dataset.stop);
      main.querySelectorAll("[data-stop]").forEach((el) => {
        el.setAttribute(
          "aria-pressed",
          String(Number(el.dataset.stop) === selected),
        );
      });
    }

    if (button.id === "map-toggle") {
      showingMap = !showingMap;
      main.querySelector(".list").classList.toggle("list-hidden", showingMap);
      main.querySelector(".map").classList.toggle("map-hidden", !showingMap);
      button.textContent = t(showingMap ? "list" : "map");
    }

    if (button.id === "reset") {
      reset();
      renderMain();
      document.querySelector("#reset").focus();
    }

    if (button.id === "save") {
      state = "success";
      stateSelect.setValue(state);
      const feedback = document.querySelector("#feedback");
      feedback.className = "feedback success";
      feedback.textContent = t(state);
      announcement.textContent = t(state);
    }

    if (button.dataset.review) {
      const index = Number(button.dataset.row);
      if (button.dataset.review === "approved") {
        updateReview(index, "approved");
      } else {
        reviewIndex = index;
        reviewDialog.returnValue = "";
        document.querySelector("#review-description").textContent = t(
          "rejectDescription",
        ).replace("{post}", t("post" + (index + 1)));
        reviewDialog.showModal();
      }
    }

    if (button.id === "clear-search") {
      const search = document.querySelector("#search");
      search.value = "";
      search.dispatchEvent(new Event("input", { bubbles: true }));
      search.focus();
    }
  });

  document.addEventListener("input", (event) => {
    if (event.target.id !== "search") return;
    query = event.target.value;
    const matches = matchPlaces();
    document.querySelector("#results").innerHTML = list(matches);
    document.querySelector(".map").outerHTML = map(matches);
    announcement.textContent = matches.length
      ? ` ${new Intl.NumberFormat(locale()).format(matches.length)} ${t("searchResults")}`.trim()
      : t("none");
  });

  document.addEventListener("submit", (event) => {
    if (event.target.id !== "budget-form") return;
    event.preventDefault();
    const input = document.querySelector("#limit");
    const value = input.value.trim();
    const limit = Number(value);
    if (!/^\d+$/.test(value) || !Number.isSafeInteger(limit) || limit <= 0) {
      input.setAttribute("aria-invalid", "true");
      document.querySelector("#limit-error").textContent = t("limitError");
      input.focus();
      return;
    }
    spendingLimit = limit;
    state = itineraryCost > limit ? "error" : "ready";
    renderMain();
    document.querySelector(".budget-editor summary").focus();
    announcement.textContent = state === "error" ? t(state) : t("limitUpdated");
  });

  render();
}

start().catch((error) => {
  console.error(error);
  const message = document.createElement("p");
  message.setAttribute("role", "alert");
  message.textContent =
    "Không thể tải dữ liệu minh họa. / Unable to load demo data.";
  document.querySelector("main").replaceChildren(message);
});
