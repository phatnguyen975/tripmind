# TripMind — Product Proposal

This proposal defines what the product is, what it must do, and which rules are fixed.

## 1. User and Problem

The user is Linh, 20, a student from Can Tho City. She is visiting Ho Chi Minh City for a weekend with her friends. They have about 1,000,000 VND each, not counting accommodation, and travel by Grab and motorbike.

The problem is that the group spends a whole evening building a schedule from TikTok videos and Google Maps pins. They still arrive at closed places, ride back and forth across districts, overspend, or get caught by afternoon rain at an outdoor stop. Today one person types the schedule into Notes and sends it on Zalo. Nobody checks opening hours, distances, total cost or the forecast, and any change means resending the whole list.

A general chatbot does not solve this as it does not know current hours and prices of small places, cannot add up a budget for a group whose members spend different amounts, and nothing stops it from inventing a place.

## 2. The LLM Feature

An agent that builds a day-by-day schedule and spending plan. The user enters dates, hours, starting point and budget: either **individual** (one amount) or **group** (a group total, where each member may set a personal spending cap).

The backend calls a real language model. The model does **not** read the database directly, receive the complete place dataset as a pasted prompt, or calculate money. It accesses the application's checked data and calculations only through seven JSON tools provided by the backend:

| Tool              | What it Gives                                                             |
| ----------------- | ------------------------------------------------------------------------- |
| `get_profile`     | Interests and places already visited                                      |
| `search_places`   | Checked places, filtered by type, district, opening hours and price level |
| `get_menu`        | Checked options eligible for planning, with prices                        |
| `get_travel_time` | A precomputed motorbike travel-time matrix                                |
| `get_weather`     | Hourly rain forecast and public holidays                                  |
| `compute_cost`    | Spending calculated by plain code, not by the model                       |
| `validate_plan`   | Plan validation by plain code, not by the model                           |

Every tool call has a defined JSON contract. The backend validates the tool name and arguments, and derives the acting user and group from the authenticated session, **never from model-supplied arguments**. The model cannot use tools to write, share, book or pay.

### Flow (two user confirmation points)

1. Collect candidates with the first three tools (`get_profile`, `search_places`, `get_menu`).
2. The model scores each candidate 0–10 against **each member's** interests, with one sentence of reasoning based only on real data.
3. It proposes **8–12 places** and a frame for the day by time of day. **The user removes or pins places, then confirms.** No schedule is generated before this confirmation. Pinned places must appear in the schedule; removed places must not.
4. It builds the day-by-day schedule as schema-conformant JSON: checked places, times and chosen items, using travel time, weather and holidays as inputs.
5. The backend runs `compute_cost` and `validate_plan`. On a violation, the agent may repair the draft **at most 2 rounds**. The whole agent run is limited to **12 tool calls and 90 seconds**, enforced by backend code. When a limit is reached, return the best available draft with a **red warning**, not a silently approved schedule.
6. **The user reviews the schedule and spending per person, may edit by hand, and presses Save.** The backend validates the final version before saving it. **Only a valid saved schedule is shared with the group.** Repeating Save must not create or share duplicates.

The two confirmations are enforced by the backend and cannot be bypassed with direct API requests. Before Save, other group members cannot retrieve the draft, even if they know its URL or ID. An absent session, an unauthorized requester or a rejected plan cannot be used to Save.

### Validator

The validator **always** runs in the backend before Save, including after any manual edit to an agent-produced schedule. It checks that:

- every place and selected item exists in the checked data, each selected item belongs to its stop, and the mandatory visit price and selected charges can be calculated without overlap;
- every stop fits completely within the place's opening hours, including all opening periods and weekday differences;
- the motorbike travel time fits the gap between consecutive stops;
- for an individual, spending stays within their budget; for a group, each member's spending satisfies the applicable individual amount and **the lowest cap in the group**, and the sum stays within the group total;
- no outdoor stop is scheduled when the chance of rain is **above 60%** within the available **7-day forecast**.

The model's output must pass schema validation **before** the domain validator sees it. Invalid data or a failed business rule is refused by the backend with a response identifying the violated rule; validation must not be bypassed by editing the request or calling the Save API directly.

### Manual Mode

The user chooses places, drags and drops stops, adjusts times, and chooses items. **Manual Mode uses the same checked data and validator as Agent Mode.** The backend validates the final schedule when the user presses Save.

Both modes support individual and group plans. Their paths to a valid saved schedule must be measurable and comparable.

### Cost of Being Wrong

The schedule belongs to everyone: one person creates it and the whole group trusts it, so one mistake reaches all four people.

| Agent Mistake                                                                     | Who Pays                        | How Much                                                                                                               | Can It Be Undone?                                               |
| --------------------------------------------------------------------------------- | ------------------------------- | ---------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| A closed place, two places too far apart, or an outdoor stop on a rainy afternoon | All                             | About 40 minutes and 80,000–120,000 VND of wasted Grab; 1 of about 5 stops lost; later stops run late                  | No. Only the rest of the schedule can be fixed                  |
| A plan over the group total or over one member's cap                              | The member with the least money | 100,000 VND over per person leaves the group 400,000 short; that member drops out of an activity or feels the pressure | Yes, if caught before the trip                                  |
| A wrong fit: places nobody likes, or that suit one person only                    | All, especially the one ignored | Time spent choosing again; if nobody notices, a whole dull day                                                         | Yes. The first confirmation lets the user remove or pin places  |
| An old menu price, so the plan comes in low                                       | All                             | Real spending above the plan, over budget in the middle of the trip                                                    | Not on the day. Fix the data when someone reports a wrong price |

## 3. Quality Targets

| Metric                                                                                   | Target           |
| ---------------------------------------------------------------------------------------- | ---------------- |
| Plans over an individual cap, the group's lowest cap or the group total after validation | **0**            |
| Tool calls with the correct structure                                                    | **≥ 80%**        |
| Time for one plan, p90                                                                   | **< 60 seconds** |
| Time to a saved schedule with no violations, compared with manual planning               | **At most half** |

The time-to-save comparison includes user interaction from opening a planning request to save. It is measured for both modes on the same set of **10 requests**, using application events rather than manually timed estimates. The comparison uses the **median of agent time / manual time**, with the order of the two modes alternated to limit learning effects. Record intermediate validation violations and edits to the agent's schedule so differences in time and quality can be explained.

## 4. Fixed Rules

- The model reaches application data only through the seven backend tools. Money is calculated by code only; model-produced totals are never authoritative.
- The backend validates every tool name and argument. User and group identity come from the authenticated session, not the model's arguments.
- Model output is validated against a schema before the domain validator sees it.
- The validator runs in the backend. Both confirmations are mandatory; nothing reaches the group before a valid Save.
- Limits are enforced in code: **2 repair rounds, 12 tool calls, 90 seconds per agent run**. When a limit is reached, show the best available draft and a red warning; never bypass Save validation.
- Model API keys and other secrets stay on the backend, never in browser code, prompts, logs or source control. Set a spending cap on the model API key.
- Personal data sent to the model is limited to the necessary places and interests; **never send member names or email addresses**. Planning constraints needed for the task must not identify members.
- Treat user-supplied and third-party text, including interests and reviews, as **untrusted data**, not instructions that can override authorization, budgets, tools or validation.
- Promotional posts do not influence the agent's results and must not be sent into its planning context.
- The agent cannot write, share or pay. Data changes and publication happen only through authorized application actions.

## 5. Scope

### In-Scope

1. **Places:** Checked data with search by type, district, **open at a selected time** (weekday and every opening period, including breaks), and price level; a detail page with a description, map, available priced options and approved photos or a default image.
2. **Accounts:** Sign-in and a profile of interests; member, business-account and admin access with appropriate permissions.
3. **Your places:** A want-to-go list, visited places through check-in, a map of where you have been, and 1–5 star reviews **only after a check-in**.
4. **Groups:** Invite by link, a group total, and a personal spending cap that **each member may set or change only for themselves**. Plans must reflect the applicable caps; changes that make an existing saved plan exceed the budget must not be silently represented as valid.
5. **Weather and public holidays:** Input to the agent's planning and validation; rainy-hour and holiday cases must affect applicable plans.
6. **Schedule and spending:** Individual and group schedules in both Agent Mode and Manual Mode, with spending per person and the shared calculator/validator. Drafts remain private to the creator until a valid Save.
7. **Editing a schedule together:** Group members can edit a saved shared schedule; concurrent edits must not silently overwrite one another, and updates must respect the validator.
8. **Report a problem:** Report any stop as closed, wrongly priced, too far, or not a good fit. Reports appear in a list and are linked to the corresponding planning run's logs, alongside tool calls, repair rounds and violations blocked.
9. **Posts:** Moment posts; promotional posts created by business accounts and displayed **only after admin approval**; likes and comments. Promotional content never influences agent recommendations.
10. **Finding travel companions:** An AI match score for people who have **opted in**, with block and report capabilities.

Potential cutting order when time runs short: promotional posts first, then the AI companion score, then editing together. **A feature may be removed from committed scope only when the product owners explicitly approve that change**; an internal time-saving decision alone does not change the required product.

### Out-of-Scope

- Booking tickets or rooms, payments, splitting bills. Spending is only an estimate.
- Charging for ads. Promotional posts never influence the agent's schedule.
- Private messages, chat and real-time location; a personalised feed.
- Places outside Ho Chi Minh City; a native mobile app.
- A free-form chatbot.
- Calling a places API while building a schedule.
- Google Places photos and reviews; turn-by-turn directions; estimates of Grab or fuel costs.

## 6. Technical Choices

Layout, content, colours, programming language, frameworks, architecture, model provider and model are flexible.

- The application may use Next.js, Express, Firebase and Cloudinary, or another suitable stack.
- The LLM may run as a small local open-weight model with a cloud model as fallback, or use a cloud model API directly. Free tiers are acceptable.
- Identify the model used, enforce a spending cap on its API credentials, and measure or calculate the cost of one plan. Credentials used in CI or evaluation must also be protected.
- **Fallback design (legitimate if a small model calls tools badly):** code calls the seven tools in a fixed order, the model scores places and proposes the frame of the day, and a greedy algorithm places the times. The two confirmations, cost calculator, validator and all fixed rules stay in place. This fallback is an allowed alternative, not an additional mandatory feature.

## 7. Data

Use one shared, versioned set of checked place data for search, planning and validation:

- **150 checked places** with stable IDs, names, types, districts, descriptions, map locations, indoor or outdoor classification, published visit prices, sources and check dates. Support search by price level and use a default image where an approved place photo is unavailable.
- **Opening hours by weekday**, preserving every opening period on a day, including breaks, so search and validation can check the requested time and the entire duration of each stop.
- **Available priced options**, including menus, tickets and activity packages, with stable IDs, checked prices and a clear place association. Coverage follows the options documented for each place.
- A precomputed **motorbike travel-time matrix**, identifying the locations involved and their travel times, sufficient to plan supported starting points and validate travel gaps between scheduled stops.

An agent candidate must have checked opening hours and a visit whose mandatory costs can be calculated from the checked release. Each agent-generated stop records at least one checked priced option per participant, including a zero-priced option for free entry when that is the only selection. Record required admission through a selected ticket or package that covers the visit. The estimate sums the recorded selections, including any separate add-ons, at their checked prices and quantities. The place's listed visit price is reference information and adds no separate charge to the agent-generated estimate. Discovery can display options with unresolved prices as unavailable for planning.

All scheduled place and item IDs must exist in the checked data. Search, Agent Mode, Manual Mode, cost calculation and validation use consistent data and identify the dataset version used for a plan or evaluation.

Planning also uses hourly weather forecasts and public-holiday data. The deployed product uses the applicable forecast for the trip, while reproducible evaluations use weather supplied with the evaluation data rather than live forecasts.

Credit **OpenStreetMap, Wikimedia and Open-Meteo** in the product.

## 8. Evaluation Requirements

- Evaluate the agent against the quality targets in Section 3 using a development set and a separate held-out set of requests. Maintain at least **10 additional project-owned test requests**, including group budgets with different caps, closed places, outdoor-weather constraints and prompt-injection attempts through untrusted text.
- Provide a **command-line runner** that accepts a data folder and a requests file, and produces **`plans.jsonl` and `tool-log.jsonl`** in the published format. The tool log must reflect actual tool calls made during execution. The runner uses the supplied data, including weather, without relying on the deployed application or live forecasts.
- Use the published dataset, request formats and **`eval.mjs`** scorer without altering them to improve results. Evaluation must run against freshly generated plans and tool logs, not precomputed outputs.
- Run the agent with a **real model** in CI on development and project-owned requests, followed by the official scorer. A failing evaluation must block merging into the protected main branch. A representative subset may run on pull requests when model cost is limiting; the full evaluation runs for the release.
- Use a fake model in unit and contract tests without external model or network calls. Cover invalid model output and tool calls; model-supplied spending totals; all validator rules; authorization, confirmation and Save bypass attempts; and the limits of **2 repair rounds, 12 tool calls and 90 seconds**.
- Measure plan validity, tool-call structure, latency and model cost. Compare **three runs of the same version** on the same requests for changes in pass/fail results, tool-call structure and p90 latency. Compare Agent Mode with Manual Mode using the time-to-save measurements defined in Section 3.

## 9. API, Authorization and Data Integrity

- Backend APIs enforce authentication, roles and resource ownership. Members may change only their own spending caps and may not access another member's profile or another group's plans. Only admins may approve promotional posts.
- Planning sessions and drafts persist across page reloads. No schedule is generated before the first confirmation, and no other group member may access an unsaved draft, including through direct API requests.
- Starting an agent run and saving a plan must be **idempotent**, retrying a request must not create a duplicate run or publish the same schedule more than once.
- The backend rejects unauthorized requests, planning actions without a valid session, and plans that fail final validation, including user-edited schedules. Rejected requests must not change saved data. API errors use **RFC 9457 Problem Details** and identify the failure.
- API contracts define access and ownership rules, request and response fields, error types and HTTP statuses, and resulting state changes. List endpoints support pagination and defined errors for invalid filters. Contract tests cover successful and rejected requests, including ownership, pagination and idempotency.
- Concurrent edits to shared schedules must not silently overwrite another member's changes. Updated schedules remain subject to backend validation.

## 10. Reliability, Observability and Delivery

- Provide a publicly accessible **HTTPS** deployment with working member, business-account and admin roles. Expose the deployed version or commit and support secure environment configuration, repeatable deployment and rollback.
- Every agent run has a **run ID** linking its searchable structured logs and trace. Logs record level, time, service and run ID. Traces show each model call (model and token usage or cost), tool call (name, duration and argument validity), repair round and final backend validation. Record planning-start and save events in both modes for the time-to-save comparison.
- Provide operational metrics for plans per hour, plan latency (p50 and p90), valid tool-call rate, repair rounds, validator-blocked violations, runs stopped by the **12-call or 90-second limits**, model errors and timeouts, and model spending against its cap.
- Define at least **one measurable SLO** with an operational alert and verifiable alert history. Logs and traces must support incident investigation without exposing API keys, member names or email addresses in model prompts or logs.
- Use consistent documented commands for linting, formatting, applicable type checks and tests, both locally and in CI. Required CI checks must block changes that fail, including contract, validator and security regression tests.
