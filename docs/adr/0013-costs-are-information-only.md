# Costs are information, not a gate

**Status:** Accepted · 14 December 2026, amended 18 December 2026 to show totals to the Agency Admin only

**Context.** The earlier design limited spend with a Brand Budget, Campaign Budgets carved from it and Budget Overrides approved by an Account Manager or Agency Admin, and held Render Jobs until the budget allowed them. The engine's minimum before paid generation also lists an approved budget. The Agency decided that cost must never slow production: people need to see what each Client, Brand and video costs, not approve it.

**Decision.** Brand Budget, Campaign Budget and Budget Override are removed. Every Render Job still stores its estimate and actual cost (ADR-0003), and each Cost Entry is attributed to Agency Overhead or to one Brand, plus a Campaign and Variant where they apply. Totals are shown per Client, Brand, Campaign and video to the Agency Admin only, never to other Agency staff, Brand Approvers or Client Viewers. Estimates appear before generation as information. A shared Shot is still charged once. The Generation Limit, a count of attempts per Shot, is the only automatic stop, and an Editor can extend it with an audited action.

**Alternatives considered.**
- Keep budgets with approval: cost approval blocks the automatic pipeline the Agency wants.
- Keep budgets as warnings with no block: not requested; can be added later from the same Cost Entries without changing this decision.

**Rationale.** Production speed matters more to the Agency than a hard spending cap, and the Cost Entry ledger still gives an exact, auditable picture after the fact.

**Trade-offs.** Nothing stops a large batch of Variants from spending a lot before anyone looks; visibility and the Generation Limit are the only protections. The development guardrails (`--live`, `--max-cost`, US$5 per run) are unchanged: they protect test runs, not production.

**Consequences.** Never blindly retrying paid operations still holds, because it prevents paying twice, not overspending. The transactional need in ADR-0006 becomes recording and reconciling cost rather than reserving budget. AGENTS.md, ENGINEERING.md and the development plan are updated to drop budget reservation.
