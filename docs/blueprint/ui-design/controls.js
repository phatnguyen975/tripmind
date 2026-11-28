function positionPopup(popup, trigger) {
  const margin = 8;
  const viewport = window.visualViewport;
  const leftEdge = viewport?.offsetLeft ?? 0;
  const topEdge = viewport?.offsetTop ?? 0;
  const width = viewport?.width ?? window.innerWidth;
  const height = viewport?.height ?? window.innerHeight;
  const rect = trigger.getBoundingClientRect();
  const below = topEdge + height - rect.bottom - margin * 2;
  const above = rect.top - topEdge - margin * 2;
  const openAbove = below < popup.scrollHeight && above > below;
  popup.style.maxWidth = Math.max(0, width - margin * 2) + "px";
  popup.style.maxHeight = Math.max(0, openAbove ? above : below) + "px";
  const alignedLeft = popup.classList.contains("preference-options")
    ? rect.left + (rect.width - popup.offsetWidth) / 2
    : rect.left;
  const left = Math.max(
    leftEdge + margin,
    Math.min(alignedLeft, leftEdge + width - popup.offsetWidth - margin),
  );
  popup.style.left = left + "px";
  popup.style.top =
    (openAbove
      ? rect.top - popup.offsetHeight - margin
      : rect.bottom + margin) + "px";
}

function createSelect(
  container,
  id,
  label,
  options,
  value,
  onChange,
  leadingIcon,
) {
  const compact = Boolean(leadingIcon);
  container.className = compact
    ? "select-field preference-field"
    : "select-field";
  container.innerHTML = `
    <label id="${id}-label" for="${id}"${compact ? ' class="sr-only"' : ""}>${label}</label>
    <button type="button" id="${id}" class="select-trigger" role="combobox"
        aria-labelledby="${id}-label" aria-controls="${id}-options" aria-expanded="false">
      ${leadingIcon ?? ""}
      <span class="select-value"></span>
      ${compact ? "" : '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>'}
    </button>
    <div class="select-options${compact ? " preference-options" : ""}" id="${id}-options" role="listbox"
        aria-labelledby="${id}-label" popover></div>`;

  const trigger = container.querySelector("button");
  const listbox = container.querySelector("[role=listbox]");
  const valueLabel = container.querySelector(".select-value");
  const items = options.map(({ value, label, lang }) => {
    const item = document.createElement("div");
    item.id = id + "-option-" + value;
    item.setAttribute("role", "option");
    if (lang) item.lang = lang;
    item.textContent = label;
    listbox.append(item);
    return item;
  });
  let selected = options.findIndex((option) => option.value === value);
  let active = selected;
  let typed = "";
  let lastTypeTime = 0;

  function setValue(value) {
    selected = options.findIndex((option) => option.value === value);
    valueLabel.textContent = options[selected].label;
    valueLabel.lang = options[selected].lang ?? "";
    items.forEach((item, index) => {
      item.setAttribute("aria-selected", String(index === selected));
    });
  }

  function focusOption(index) {
    active = Math.max(0, Math.min(index, items.length - 1));
    items.forEach((item, index) =>
      item.classList.toggle("is-focused", index === active),
    );
    trigger.setAttribute("aria-activedescendant", items[active].id);
    items[active].scrollIntoView({ block: "nearest" });
  }

  function open(index = selected) {
    listbox.style.minWidth =
      Math.min(trigger.offsetWidth, window.innerWidth - 16) + "px";
    listbox.showPopover();
    trigger.setAttribute("aria-expanded", "true");
    positionPopup(listbox, trigger);
    focusOption(index);
  }

  function close() {
    listbox.hidePopover();
    trigger.setAttribute("aria-expanded", "false");
    trigger.removeAttribute("aria-activedescendant");
    typed = "";
  }

  function commit() {
    const value = options[active].value;
    close();
    trigger.focus();
    if (active === selected) return;
    setValue(value);
    onChange(value);
  }

  trigger.addEventListener("click", () =>
    listbox.matches(":popover-open") ? close() : open(),
  );
  trigger.addEventListener("blur", () => {
    if (listbox.matches(":popover-open")) close();
  });
  listbox.addEventListener("pointerdown", (event) => {
    if (event.target.closest("[role=option]")) event.preventDefault();
  });
  listbox.addEventListener("click", (event) => {
    const index = items.indexOf(event.target.closest("[role=option]"));
    if (index === -1) return;
    active = index;
    commit();
  });
  listbox.addEventListener("toggle", () => {
    if (!listbox.matches(":popover-open")) close();
  });

  trigger.addEventListener("keydown", (event) => {
    const { key } = event;
    const isOpen = listbox.matches(":popover-open");
    if (key === "Tab") {
      if (isOpen) close();
      return;
    }
    if (key === "Escape") {
      if (isOpen) {
        event.preventDefault();
        close();
      }
      return;
    }
    if (["Enter", " "].includes(key)) {
      event.preventDefault();
      if (isOpen) commit();
      else open();
      return;
    }
    if (["ArrowDown", "ArrowUp", "Home", "End"].includes(key)) {
      event.preventDefault();
      const index = {
        ArrowDown: active + 1,
        ArrowUp: active - 1,
        Home: 0,
        End: items.length - 1,
      };
      if (isOpen) focusOption(index[key]);
      else open(key === "Home" || key === "End" ? index[key] : selected);
      return;
    }
    if (key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
      const now = Date.now();
      typed = (now - lastTypeTime < 500 ? typed : "") + key.toLocaleLowerCase();
      lastTypeTime = now;
      const index = options.findIndex((option) =>
        option.label.toLocaleLowerCase().startsWith(typed),
      );
      if (index === -1) return;
      event.preventDefault();
      if (isOpen) focusOption(index);
      else open(index);
    }
  });

  setValue(value);
  return { setValue };
}

let currentTooltip;
let tooltipTrigger;
let tooltipTimer;

function hideTooltip() {
  clearTimeout(tooltipTimer);
  currentTooltip?.hidePopover();
  currentTooltip = undefined;
  tooltipTrigger = undefined;
}

function showTooltip(trigger) {
  const tooltip = document.getElementById(trigger.dataset.tooltip);
  if (!tooltip) return;
  if (currentTooltip === tooltip) {
    clearTimeout(tooltipTimer);
    return;
  }
  hideTooltip();
  currentTooltip = tooltip;
  tooltipTrigger = trigger;
  tooltip.showPopover();
  positionPopup(tooltip, trigger);
}

function scheduleTooltipDismissal() {
  clearTimeout(tooltipTimer);
  tooltipTimer = setTimeout(() => {
    if (
      !tooltipTrigger?.matches(":hover, :focus-visible") &&
      !currentTooltip?.matches(":hover")
    ) {
      hideTooltip();
    }
  }, 180);
}

document.addEventListener("pointerover", (event) => {
  if (event.pointerType !== "mouse") return;
  const trigger = event.target.closest("[data-tooltip]");
  if (trigger && !trigger.contains(event.relatedTarget)) showTooltip(trigger);
  if (currentTooltip?.contains(event.target)) clearTimeout(tooltipTimer);
});

document.addEventListener("pointerout", (event) => {
  const trigger = event.target.closest("[data-tooltip]");
  if (
    (trigger && !trigger.contains(event.relatedTarget)) ||
    (currentTooltip?.contains(event.target) &&
      !currentTooltip.contains(event.relatedTarget))
  ) {
    scheduleTooltipDismissal();
  }
});

document.addEventListener("focusin", (event) => {
  if (event.target.matches("[data-tooltip]:focus-visible"))
    showTooltip(event.target);
});

document.addEventListener("focusout", (event) => {
  if (event.target === tooltipTrigger) scheduleTooltipDismissal();
});

document.addEventListener("click", hideTooltip);
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && currentTooltip) {
    event.preventDefault();
    hideTooltip();
  }
});

function repositionPopovers() {
  for (const popup of document.querySelectorAll("[popover]:popover-open")) {
    const trigger = document.querySelector(
      '[aria-controls="' + popup.id + '"], [data-tooltip="' + popup.id + '"]',
    );
    if (trigger) positionPopup(popup, trigger);
  }
}

window.addEventListener("resize", repositionPopovers);
window.addEventListener("scroll", repositionPopovers);
window.visualViewport?.addEventListener("resize", repositionPopovers);
