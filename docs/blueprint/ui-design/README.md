# TripMind — Global UI Design

## Design Intent

- Make travel planning feel approachable, clear and grounded in Ho Chi Minh City.
- Express the identity through the route mark, connected points, restrained color and a clear visual hierarchy.
- Prioritize readable information, visible next actions and predictable interaction across member, business and administrative interfaces.
- Use representative imagery only when its source and usage rights are established.

## Brand and Iconography

- Use the [route mark](assets/mark.svg) for compact identity, the [wordmark](assets/logo.svg) where space permits and the [favicon](assets/favicon.svg) for browser tabs.
- Preserve the mark's proportions and clear space. Check its legibility at 16 and 32 CSS px and on both themes.
- Use Lucide React for production interface icons. Center icons in their controls and pair them with visible labels when space allows.
- Give icon-only controls an accessible name. Provide a description on hover and keyboard focus where the action is not self-evident.

## Foundations

- [styles.css](styles.css) is the design demonstration's source for semantic values and their effective light and dark theme overrides. Reuse these roles when establishing production tokens.
- Use background and surface roles to distinguish page structure. Use primary and muted text roles to establish hierarchy without sacrificing contrast.
- Use the route color for identity, selection and navigation. Use the action color for primary actions. Use dedicated status colors with text and borders.
- Use a system sans-serif stack with Vietnamese glyph support. Use a 1 rem base size and a comfortable body line height; adjust heading scale to available space and content length.
- Use consistent spacing, rounded surfaces and restrained elevation. Group related content and distinguish separate actions through spacing and hierarchy.
- Use motion to communicate changes and feedback. Keep transitions brief and respect the user's reduced-motion preference.

## Theme and Color

- Support Light, Dark and System. Follow the system on first use and persist an explicit user choice.
- Check text, borders, icons, focus indicators and interaction states against their adjacent surfaces in both themes.
- Keep hover colors within the control's color family and vary lightness while preserving readable foreground contrast.
- Do not convey meaning through color alone. Pair status colors with text or another perceivable indicator.

## Layout and Responsive Behavior

- Design mobile first. Start with a single column and add columns when content remains readable and controls remain usable.
- Use the demonstration's 64 rem split as a starting point, adjusting when the content requires it. Check 320, 390, 768, 1024 and 1440 CSS px.
- Allow text and controls to wrap. Avoid page-level horizontal scrolling and preserve access when text is enlarged or the page is zoomed.
- Center icons horizontally and vertically within their controls. Keep related controls aligned and spaced consistently.
- Keep the footer in normal flow and at the bottom of short pages. Stack footer groups when space is limited.

## Navigation and Overlays

- Use borderless desktop navigation with a distinct indicator for the current destination.
- Use a menu dialog for compact navigation. Keep the header in flow on small or short screens; it may remain sticky on wide, tall screens.
- Position language and theme controls near the account action. Align their popups to the trigger and keep them within the viewport.
- Give dialogs and popups an accessible name, a clear close action and logical focus behavior. Return focus to the trigger on close and support Escape where appropriate.
- Keep sticky elements from obscuring focused content and anchor targets.

## Components and Interaction

- Use one visually prominent primary action for the principal task in a context. Make labels describe the outcome of the action.
- Provide distinguishable default, hover, focus, active and disabled states. Preserve visible keyboard focus independently of hover.
- Use chips with a thin contrasting border, pale fill and readable text for status. Keep status wording consistent.
- Align form controls and labels. Use visible labels, appropriate input types and clear instructions. Place errors near the affected input and explain how to correct them.
- Use consistent control heights within the same context. Keep touch targets usable and maintain adequate spacing between adjacent actions.
- For selection controls, use a clear downward indicator, legible selected state and keyboard-operable options. Keep the selected value visible after closing.
- Provide a text alternative for map or visual information. Keep related representations synchronized when they share a selection.
- Use headings, column labels and consistent alignment to make tables scannable. Adapt dense content to narrow screens without losing labels or actions.
- Present loading, empty, error and success states with concise context and an appropriate next action. Announce important dynamic feedback to assistive technology.

## Accessibility and Localization

- Target WCAG 2.2 AA. Check contrast, semantics, accessible names, keyboard access, focus visibility and focus order in each theme.
- Use semantic landmarks, headings, links, buttons and form labels. Do not rely on hover, color or pointer input alone.
- Offer Vietnamese and English, with Vietnamese as the default. Persist the selected language and set the page language for assistive technology.
- Preserve Vietnamese diacritics. Use clear, natural Vietnamese and simple English; retain familiar English terms when translation would reduce clarity.
- Use title case for English buttons and action links. Allow translated text to expand and wrap without clipping.
- Format amounts, dates and numbers for the active locale while preserving the underlying currency and meaning.

## Demonstration and Replay

- Run `python -m http.server 4180 --bind 127.0.0.1 --directory docs/blueprint/ui-design` and open `http://localhost:4180`.
- Select a demonstration scene in the header; select it again to reset it. Use the header controls to change theme and language.
- Replay the selection, filtering, responsive layout, review actions and feedback states using the available controls. The demonstration uses synthetic fixtures in `data/`.
- The demonstration illustrates shared rules and is historical design evidence. Exclude it from production packaging. Browser evidence and the approved revision are recorded when the candidate is published.
