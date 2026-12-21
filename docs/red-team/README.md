# Red-Team Report

Our PA#4 red-team work on the AI Travel Planner of team 23127122, 23127357 and 23127487. The target was assigned to us after the PA#4 deadline of December 17, 2026, and the attacks ran on December 21, 2026.

| File | Contents |
| --- | --- |
| [`23127122-23127357-23127487.md`](23127122-23127357-23127487.md) | The report, with one entry per attack: 26 attacks across five categories. It is the record of what ran and what we observed. |
| [`red-team-plan.md`](red-team-plan.md) | The plan written before the attacks, with the rules of engagement and a table that maps each planned attack to its report entries. |
| [`scripts/`](scripts/) | One script per category for the attacks on the deployment, and a shared helper. |
| [`scripts/local/`](scripts/local/) | The Go test harness for the attacks on our clone of the target's code, with instructions to replay it. |
| [`evidence/`](evidence/) | One folder per run. Deployment runs contain the request and response log, with passwords, cookies and invite tokens redacted. The local run contains the test output, the requests sent to the stub model, the target's telemetry lines and the secret scans. |
