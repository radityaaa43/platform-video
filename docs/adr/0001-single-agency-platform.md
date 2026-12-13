# A platform for one Agency, not a multi-agency SaaS

**Status:** Accepted · 13 December 2026

**Context.** The platform is built for one marketing agency that serves many Clients and Brands (pilot: 2 Clients, 3 Brands). Offering the platform to other agencies is a separate business decision (Blueprint §1).

**Decision.** One installation serves exactly one Agency. Data and access separation happens at the Client and Brand level through assignments and roles, not through tenants above the Agency.

**Alternatives considered.**
- Multi-agency SaaS from the start (tenant_id in every table, per-agency billing, self-service onboarding): adds load the pilot does not need.
- One installation per Client: breaks the cross-Client dashboards, calendars and cost reports that are the core of agency work.

**Rationale.** The hard and risky access boundary is at the Brand, for example a Brand Approver sees only their Brand and a Character does not leak to competitors. That boundary is done correctly first.

**Trade-offs.** If it later becomes a multi-agency SaaS, a migration is needed: adding Agency ownership to root data, scoping global queries, and separating storage per Agency.

**Consequences.** The data model still stores Agency as an explicit entity at the root of the hierarchy (Agency → Client → Brand), so the path to multi-agency is not closed. Not built now: isolation between Agencies, billing, and self-service onboarding.
