---
name: solar-status
description: Report the current Powergate energy source and capability verdicts without a model call.
---

# Solar status

Run `python3 -m harness.solar_status` for a read-only status. Powergate remains
the decision authority. Never infer a grant from battery state or a text verdict.
If the source, age, or verdict is absent or invalid, report that it is unknown.
Simulation is not plant telemetry. The reviewed job model is in `map.json` and
`knowledge.md` in this directory; it cannot execute code. A recorded observation
and candidate are local operator data, not a change to this bundle.

For an explicit local review, use `python3 -m harness.solar_status --review`.
The operator can approve a dated observation through the existing memory review;
no suggested map or executable change is applied automatically.
Use the printed reference with `python3 -m harness.solar_status --review-ref REF`
to review a recorded observation later.
`python3 -m harness.solar_status --evaluate` compares independent vision-verdict
reporting with the existing power-status text on two synthetic fixtures. It is
not a model comparison or a measurement of electricity use.
