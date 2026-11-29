# TripMind — Global UI Design

## Design Intent

TripMind helps people discover places in Ho Chi Minh City, build itineraries and coordinate trips. Use a route-inspired identity and a consistent visual language across traveler, business and administrative workflows.

- Make each page's purpose clear and give it a descriptive browser title. Use a visible heading where it helps users orient themselves, and make the primary content or action easy to find.
- Use route lines and numbered markers where they explain order or location. Provide an equivalent text view for information conveyed visually.
- Use place photography to support recognition. Use approved images, retain required attribution and provide a consistent fallback when an image is unavailable.

## Brand and Iconography

- Use the [route mark](assets/mark.svg) for compact branding and browser tabs. Use the [wordmark](assets/logo.svg) for the full brand name and render it inline in both themes so its lettering inherits the active theme's foreground color.
- Preserve artwork proportions and clear space. Verify the compact mark at 16 and 32 CSS px on both themes.
- Use Lucide outline icons, with 20 CSS px as the default glyph size for controls. Center icons within their targets and use visible labels for unfamiliar actions.
- Give icon-only controls accessible names. Make supplemental tooltips available on hover and keyboard focus, keep them visible while the pointer moves onto them, and support Escape to dismiss them.

## Visual Foundations

- Use the semantic roles and values in [styles.css](styles.css) for color, typography, spacing, radii and motion. Use page and surface colors to group content, and keep elevation restrained.
- In Light, use teal for identity, links and selection, and terracotta for primary actions. In Dark, use charcoal surfaces with a teal tint, bright mint for identity, links and selection, and amber for primary actions. Use a dedicated focus token and pair status colors with clear labels.
- Use a system sans-serif stack with Vietnamese glyph support. Use a 1 rem body size and 1.55 line height, keep prose near 65 characters per line and scale headings to their role and available space.
- Align related content and controls with the spacing scale. Keep heights consistent for controls of the same size and let multi-line labels grow.
- Keep hover treatments within the control's color family and preserve foreground contrast in both themes. Use visible focus independently of hover.
- Use brief motion to explain state changes and respect reduced-motion preferences.
- Reserve space for media to limit layout shifts. Serve images sized for the rendered layout and defer offscreen images while prioritizing key images in the initial view.

## Theme and Localization

- Offer System, Light and Dark. Default to System, follow operating-system changes in that mode and persist the user's choice. Apply the active theme on the first render and use a matching color scheme for browser-rendered controls.
- Offer Vietnamese and English, with Vietnamese as the default. Persist the selected locale, set the document language and localize visible text, accessible names and feedback.
- Show an icon for each header preference on narrow layouts and add its current value when the header has room. Give each trigger an accessible name, center the dropdown under its trigger when space permits and mark the current option.
- Preserve Vietnamese diacritics and place names. Use natural Vietnamese, plain English, sentence case and consistent action verbs. Allow translated labels to wrap.
- Format dates, times and numbers for the active locale. Preserve the underlying currency and distinguish per-person amounts from group totals.

## Responsive Layout and Navigation

- Design and implement mobile first. Put narrow-screen layout rules in the base CSS and add minimum-width enhancements where content and controls have room.
- Use flexible widths and allow text and controls to wrap. Choose breakpoints where the layout needs to change and preserve a meaningful reading and keyboard focus order across widths.
- Keep the current destination visible and programmatically identifiable. Use links for destinations and buttons for actions. Choose a compact navigation pattern that fits the available space and preserves access to key destinations.
- Reveal secondary controls when they become useful and keep active filters, selections and requirements visible. Preserve the user's context when returning from a detail view.
- Keep headers in flow on short viewports and keep footers at the bottom of short pages through normal layout flow. Keep sticky controls clear of focused elements and anchor targets.
- Preserve table headings and their association with data. Stack fields with visible labels when records can be read individually, and use a named, keyboard-scrollable region when users need to compare columns.
- Keep related views synchronized when they share data or selection. Place view switches near the content they control and preserve selection across views.

## Controls and Overlays

- Use one prominent primary action per task area. Label actions by their outcome and distinguish default, hover, focus, pressed, selected and disabled states as applicable. Size standalone controls to at least 44 by 44 CSS px.
- Give form controls visible labels, mark required fields before submission and explain input formats where needed. Use input types and autocomplete hints that match the requested data.
- Associate validation messages with their fields, preserve entries after errors and explain how to correct them. When submission fails on several fields, show a summary that helps users reach each affected field. [W3C Form Notifications](https://www.w3.org/WAI/tutorials/forms/notifications/)
- Use a shared, styled Select component for dropdown selection in place of the browser's native dropdown. Show a visible label, a downward indicator and the current value when collapsed, and distinguish selected options from focused options.
- Support pointer, touch and keyboard input in Select. Follow standard keyboard behavior for opening, navigating, committing and dismissing options. Use an editable combobox when filtering choices by typing helps users find a value. [WAI-ARIA Combobox Pattern](https://www.w3.org/WAI/ARIA/apg/patterns/combobox/)
- Anchor popovers to their triggers, keep them within the viewport and expose expanded state. Give dialogs an accessible name and a visible dismissal control, and support Escape for dismissible overlays. Move focus into a modal on open, contain it while open and restore it to the trigger or the next logical control on dismissal.
- Keep overlay content and actions reachable on short screens and with the on-screen keyboard open. Confirm actions with serious consequences that are hard to undo and state what will change.
- Provide a single-pointer and keyboard alternative for every drag action, such as labeled move buttons. Keep all essential actions accessible without hover.

## Feedback and Status

Use the same names and visual treatment for equivalent states.

- **Status chips.** Use compact, pill-shaped labels with a thin contrasting border and a subtle tinted fill. Use a short, readable status name and preserve text and border contrast in both themes. Present status chips as read-only text and use a separate control for actions that change status.
- **Loading.** Identify the operation or affected area. Show measured progress when available and show an indeterminate indicator otherwise. Keep relevant content visible during refresh and prevent duplicate submissions while a request is pending.
- **Empty.** Distinguish first use, no data and no matching results. Explain the state and offer a relevant next action, such as adding an item or clearing filters.
- **Error.** Explain what failed and what the user can do next. Preserve work and provide retry or correction where available. When a long-running task is interrupted, show its latest known state and any available recovery action.
- **Success.** Confirm the completed outcome and show the next step when there is one. Keep important results visible in context.
- Announce meaningful changes to assistive technology without moving focus for routine updates. Keep feedback available while users need it to understand or recover from a state.

## Accessibility and Verification

- Target WCAG 2.2 AA. Check at least 4.5:1 for normal text and 3:1 for large text, essential control boundaries and informative graphics. Pair color with text, shape or icons. [WCAG 2.2](https://www.w3.org/TR/WCAG22/)
- Use semantic landmarks, headings, descriptive labels, a skip link and visible keyboard focus. Provide text alternatives for informative images and mark decorative images appropriately.
- Check reflow at 320 CSS px and text enlargement to 200% without losing content or functionality. Keep horizontal scrolling inside content that needs two-dimensional layout.
- Verify layouts at 320, 390, 768, 1024 and 1440 CSS px. Also check immediately below and above each breakpoint that changes the layout. Test both themes and languages, short viewports, touch and reduced motion.
- Combine automated accessibility checks with manual keyboard and screen-reader checks for critical flows. Verify focus order, focus visibility, control names and status announcements.

## Demonstration and Replay

Run `python -m http.server 4180 --bind 127.0.0.1 --directory docs/blueprint/ui-design` from the repository root and open `http://127.0.0.1:4180/`. Select a scene from the navigation and select it again to reset it.
