async function start() {
  const paths = ["data/vi.json", "data/en.json", "data/places.json"];
  const responses = await Promise.all(paths.map((path) => fetch(path)));
  if (responses.some((response) => !response.ok)) {
    throw new Error("Unable to load demo data");
  }
  const [vi, en, places] = await Promise.all(
    responses.map((response) => response.json()),
  );
  const copy = { vi, en };
  const main = document.querySelector("main");
  const language = { value: "vi" };
  const theme = { value: "system" };
  language.value =
    localStorage.getItem("tripmind-demo-language") === "en" ? "en" : "vi";
  theme.value = localStorage.getItem("tripmind-demo-theme") || "system";
  let screen = "explore",
    selected = 0,
    showingMap = false,
    state = "ready",
    query = "";
  const t = (key) => copy[language.value][key];
  const name = (place) => place[language.value];
  const money = (value) =>
    new Intl.NumberFormat(language.value === "vi" ? "vi-VN" : "en", {
      style: "currency",
      currency: "VND",
      currencyDisplay: "code",
    }).format(value);
  function map() {
    return (
      '<figure class="map ' +
      (showingMap ? "" : "map-hidden") +
      '"><svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path class="river" d="M94 -10C76 8 68 20 82 43S99 76 62 107" fill="none" stroke-width="16"/><path class="street" d="M0 27l100 52M0 64l82-59M13 100L62 0M0 87l100-26M38 100L99 4M0 9l99 37" fill="none" stroke-width="2"/><path class="route-line" d="M24 68L48 33L74 58" fill="none" stroke-width="1" stroke-dasharray="2 1"/></svg>' +
      places
        .map(
          (p, i) =>
            '<button class="pin" data-stop="' +
            i +
            '" aria-label="' +
            name(p) +
            '" aria-pressed="' +
            (selected === i) +
            '" style="left:' +
            p.x +
            "%;top:" +
            p.y +
            '%">' +
            (i + 1) +
            "</button>",
        )
        .join("") +
      "<figcaption>" +
      t("diagram") +
      "</figcaption></figure>"
    );
  }
  function stops() {
    const matches = places
      .map((p, i) => ({ p, i }))
      .filter(({ p }) =>
        name(p)
          .toLocaleLowerCase(language.value)
          .includes(query.toLocaleLowerCase(language.value)),
      );
    return matches.length
      ? '<ol class="route">' +
          matches
            .map(
              ({ p, i }) =>
                '<li><button class="stop" data-stop="' +
                i +
                '" aria-pressed="' +
                (selected === i) +
                '"><strong>' +
                name(p) +
                "</strong><small>" +
                (screen === "plan"
                  ? p.time +
                    " · " +
                    money(p.cost) +
                    (p.minutes ? " · " + p.minutes + " " + t("minute") : "")
                  : "TP. Hồ Chí Minh") +
                "</small></button></li>",
            )
            .join("") +
          "</ol>"
      : "<p>" + t("none") + "</p>";
  }
  function render() {
    document.documentElement.lang = language.value;
    document.querySelector("#language-label").textContent =
      language.value === "vi" ? "Tiếng Việt" : "English";
    document.querySelector("#theme-label").textContent = t(theme.value);
    document
      .querySelector("#language-button")
      .setAttribute(
        "aria-label",
        t("language") +
          ": " +
          document.querySelector("#language-label").textContent,
      );
    document
      .querySelector("#theme-button")
      .setAttribute("aria-label", t("theme") + ": " + t(theme.value));
    document.documentElement.dataset.theme = theme.value;
    document.querySelector("#menu-open").setAttribute("aria-label", t("menu"));
    document
      .querySelector("#menu-close")
      .setAttribute("aria-label", t("close"));
    document
      .querySelectorAll("[data-copy]")
      .forEach((el) => (el.textContent = t(el.dataset.copy)));
    for (const key of ["navigation"])
      document.querySelector("#" + key).setAttribute("aria-label", t(key));
    document
      .querySelectorAll("[data-screen]")
      .forEach((el) =>
        el.setAttribute("aria-pressed", String(el.dataset.screen === screen)),
      );
    const lead =
      '<p class="eyebrow">' +
      t(screen === "plan" ? "day" : "city") +
      "</p><h1>" +
      t(screen + "Title") +
      '</h1><p class="intro muted">' +
      t(screen + "Intro") +
      "</p>";
    main.classList.toggle("review-page", screen === "review");
    if (screen === "review") {
      main.innerHTML =
        lead +
        '<section class="panel table-wrap" aria-label="' +
        t("review") +
        '"><table><thead><tr><th scope="col">' +
        t("post") +
        '</th><th scope="col">' +
        t("status") +
        '</th><th scope="col">' +
        t("code") +
        '</th><th scope="col">' +
        t("actions") +
        "</th></tr></thead><tbody>" +
        ["pending", "approved", "rejected"]
          .map(
            (status, i) =>
              '<tr><td data-label="' +
              t("post") +
              '">' +
              t("post" + (i + 1)) +
              '</td><td data-label="' +
              t("status") +
              '"><span class="chip ' +
              status +
              '">' +
              t(status) +
              '</span></td><td data-label="' +
              t("code") +
              '">#TM-10' +
              (i + 1) +
              '</td><td data-label="' +
              t("actions") +
              '"><div class="row-actions"><button class="icon-action" data-view title="' +
              t("view") +
              '" aria-label="' +
              t("view") +
              '"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/></svg></button><button class="icon-action" title="' +
              t("approve") +
              '" aria-label="' +
              t("approve") +
              '" data-review="approved" ' +
              (status !== "pending" ? "disabled" : "") +
              ">" +
              '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 4 4L19 6"/></svg>' +
              '</button><button class="icon-action" title="' +
              t("reject") +
              '" aria-label="' +
              t("reject") +
              '" data-review="rejected" ' +
              (status !== "pending" ? "disabled" : "") +
              ">" +
              '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"/></svg>' +
              "</button></div></td></tr>",
          )
          .join("") +
        "</tbody></table></section>";
      return;
    }
    const plan = screen === "plan";
    const controls = plan
      ? '<span id="state-label">' +
        t("scenario") +
        '</span><details class="state-select"><summary id="state" aria-labelledby="state-label state-value"><span id="state-value">' +
        t(state) +
        '</span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></summary><div class="state-options">' +
        ["ready", "loading", "empty", "error", "success"]
          .map(
            (key) =>
              '<button type="button" data-state="' +
              key +
              '" aria-pressed="' +
              (key === state) +
              '">' +
              t(key) +
              "</button>",
          )
          .join("") +
        '</div></details><button id="reset">' +
        t("reset") +
        "</button>"
      : '<label for="search">' +
        t("search") +
        '</label><input type="search" id="search">';
    const summary = plan
      ? "<p><strong>" +
        t("budget") +
        "</strong> " +
        money(state === "error" ? 650000 : 500000) +
        " / " +
        money(550000) +
        ' <span class="muted">(' +
        t("cap") +
        ")</span></p>"
      : "";
    main.classList.toggle("review-page", screen === "review");
    const noStops = plan && ["loading", "empty"].includes(state);
    main.innerHTML =
      lead +
      '<div class="tools">' +
      controls +
      "</div>" +
      '<div class="grid ' +
      (!noStops ? "split" : "") +
      '"><section class="panel list ' +
      (showingMap ? "list-hidden" : "") +
      '"><h2>' +
      t(plan ? "stops" : "places") +
      "</h2>" +
      (!noStops ? summary : "") +
      '<p class="feedback ' +
      (state === "error" ? "warn" : "") +
      '" role="status">' +
      (plan && state !== "ready" ? t(state) : "") +
      '</p><div id="results">' +
      (!noStops ? stops() : "") +
      "</div>" +
      (plan && !noStops
        ? '<button class="primary" id="save" ' +
          (state === "error" ? "disabled" : "") +
          ">" +
          t("save") +
          "</button>"
        : "") +
      "</section>" +
      (!noStops ? map() : "") +
      "</div>" +
      (!noStops
        ? '<div class="map-toggle-row"><button id="map-toggle" class="map-toggle">' +
          t(showingMap ? "list" : "map") +
          "</button></div>"
        : "");
    if (!plan) document.querySelector("#search").value = query;
  }
  function reset() {
    selected = 0;
    showingMap = false;
    state = "ready";
    query = "";
  }
  document.addEventListener("click", (e) => {
    const target = e.target.closest("button");
    if (!target) return;
    if (target.id === "language-button" || target.id === "theme-button") {
      const key = target.id.split("-")[0];
      const menu = document.querySelector("#" + key + "-menu");
      const wasHidden = menu.hidden;
      document.querySelectorAll(".popup").forEach((el) => (el.hidden = true));
      document
        .querySelectorAll(".pref-button")
        .forEach((el) => el.setAttribute("aria-expanded", "false"));
      menu.hidden = !wasHidden;
      target.setAttribute("aria-expanded", String(wasHidden));
      if (wasHidden) menu.querySelector("button").focus();
      return;
    }
    if (target.dataset.language || target.dataset.themeChoice) {
      const key = target.dataset.language ? "language" : "theme";
      const value = target.dataset.language || target.dataset.themeChoice;
      (key === "language" ? language : theme).value = value;
      localStorage.setItem("tripmind-demo-" + key, value);
      document.querySelector("#" + key + "-menu").hidden = true;
      document
        .querySelector("#" + key + "-button")
        .setAttribute("aria-expanded", "false");
      render();
      document.querySelector("#" + key + "-button").focus();
      return;
    }
    if (target.dataset.state) {
      showingMap = false;
      state = target.dataset.state;
      render();
      document.querySelector("#state").focus();
      return;
    }
    if (target.id === "menu-open") {
      document.querySelector("#menu-dialog").showModal();
      return;
    }
    if (target.id === "menu-close") {
      document.querySelector("#menu-dialog").close();
      return;
    }
    if (target.dataset.review) {
      const row = target.closest("tr");
      const chip = row.querySelector(".chip");
      chip.className = "chip " + target.dataset.review;
      chip.textContent = t(target.dataset.review);
      row
        .querySelectorAll("[data-review]")
        .forEach((button) => (button.disabled = true));
      return;
    }
    if (target.dataset.screen) {
      screen = target.dataset.screen;
      reset();
      if (document.querySelector("#menu-dialog").open)
        document.querySelector("#menu-dialog").close();
      render();
      main.focus();
      return;
    }
    if (target.hasAttribute("data-stop")) {
      selected = Number(target.dataset.stop);
      main
        .querySelectorAll("[data-stop]")
        .forEach((el) =>
          el.setAttribute(
            "aria-pressed",
            String(Number(el.dataset.stop) === selected),
          ),
        );
    }
    if (target.id === "map-toggle") {
      showingMap = !showingMap;
      render();
      document.querySelector("#map-toggle").focus();
    }
    if (target.id === "reset") {
      reset();
      render();
      document.querySelector("#reset").focus();
    }
    if (target.id === "save") {
      state = "success";
      document.querySelector("#state-value").textContent = t(state);
      document.querySelector(".feedback").textContent = t(state);
    }
  });
  document.addEventListener("click", (e) => {
    if (!e.target.closest(".state-select"))
      document.querySelector(".state-select")?.removeAttribute("open");
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      const picker = document.querySelector(".state-select[open]");
      if (picker) {
        picker.removeAttribute("open");
        picker.querySelector("summary").focus();
      }
    }
    if (e.key === "Escape")
      document.querySelectorAll(".popup:not([hidden])").forEach((menu) => {
        menu.hidden = true;
        const button = document.querySelector(
          "#" + menu.id.replace("-menu", "-button"),
        );
        button.setAttribute("aria-expanded", "false");
        button.focus();
      });
  });
  document.addEventListener("click", (e) => {
    if (!e.target.closest(".pref-menu")) {
      document
        .querySelectorAll(".popup")
        .forEach((menu) => (menu.hidden = true));
      document
        .querySelectorAll(".pref-button")
        .forEach((button) => button.setAttribute("aria-expanded", "false"));
    }
  });
  document.addEventListener("input", (e) => {
    if (e.target.id === "search") {
      query = e.target.value;
      document.querySelector("#results").innerHTML = stops();
    }
  });
  document.addEventListener("change", (e) => {
    if (e.target === language || e.target === theme) {
      localStorage.setItem("tripmind-demo-" + e.target.id, e.target.value);
      render();
    }
  });
  render();
}
start().catch((error) => {
  console.error(error);
  document.querySelector("main").textContent =
    "Không thể tải dữ liệu minh họa. / Unable to load demo data.";
});
