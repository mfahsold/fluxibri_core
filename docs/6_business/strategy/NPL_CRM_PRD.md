# # 1. Vision & Scope

*A focused hummingbird maps the garden before the first sip.*

Goal: Provide an audit‑ready, lightweight CRM to intake, screen, and
decide Non‑Profit License (NPL) applications for Business‑tier modules,
issue keys, and manage renewals. The OSS core remains Apache‑2.0; this
CRM governs licensed add‑ons.

In scope (MVP): intake (web form/email), evidence uploads, AI‑assisted
screening, manual review, decision, license issuance, renewal reminders,
audit logs, and metrics. Out of scope initially: full billing, complex
contract workflows, and multi‑tenant marketplaces.

Takeaway: A minimal, trustworthy back‑office that accelerates approvals
without paywalling the core.

# # 1a. General CRM Capabilities (beyond NPL)

*A broader garden invites more careful paths.*

Scope additions to support generic CRM use cases alongside NPL:

-   Accounts & Contacts: organisations, people, hierarchies, ownership.
-   Activities & Tasks: emails, calls, meetings, todos with reminders
    and assignment.
-   Pipelines: configurable stages for Applications, Deals, or Support
    Cases.
-   Cases/Tickets: intake, SLA targets, priority, queue assignment,
    resolution codes.
-   Notes & Files: rich notes, attachments, mentions, tags.
-   Segmentation: dynamic lists, saved filters, campaign eligibility.
-   Custom Fields: per‑entity additional fields (typed) with validation
    and RBAC.
-   Import/Export: CSV importers, filtered exports with column mapping.
-   Integrations: IMAP/SMTP, CalDAV/ICS, Slack/Matrix webhooks, optional
    billing (Stripe/Xero) and eSign.

Takeaway: The same spine that powers NPL can back simple deal/support
flows.

# # 2. Users & Roles

*Tiny wings, clear roles.*

-   Applicant (external): submits application and evidence via form or
    email.
-   Reviewer: triages applications, requests info, recommends decisions.
-   Approver: final decision authority and license issuance.
-   Admin: config (thresholds, templates), key lifecycle, user & role
    management.

Takeaway: Keep roles simple; enforce least privilege (RBAC).

# # 3. Core Use Cases

*Quick darts cover the essentials.*

-   Submit application with organisation details and documents.
-   Auto‑screen: AI extracts fields; rules/registry checks score
    eligibility.
-   Review dashboard: filter, search, sort by status/score/age.
-   Application detail: evidence viewer, extracted fields, AI rationale,
    rule hits.
-   Decision: approve/deny/needs‑info; send templated email; record
    audit.
-   License issuance: generate org‑bound key, set scope/modules/term.
-   Renewal: reminders at 60/30/7 days, re‑check registry, auto‑renew if
    high score.

Takeaway: Every action should be fast, reversible where safe, and
auditable.

# # 4. UI Design (MVP Wireframe)

*A graceful hover keeps the flow simple.*

-   Top nav: Applications, Licenses, Reports, Settings.
-   Applications List
    - Columns: Org, Country, Score, Status, Submitted, Aging, Assignee
    - Filters: status, score bands, country, aging, assignee
    - Bulk: assign, request info, tag
-   Application Detail
    - Header: Org + status chips (score, risk flags)
    - Tabs: Overview \| Evidence \| AI & Rules \| History
    - Overview: extracted org fields, modules requested, notes,
        actions
    - Evidence: files with preview (PDF/JPG), hash, source; quick OCR
    - AI & Rules: summary, rationale, rule hits, registry responses
    - History: audit trail with actor/time/changes
    - Sidebar: decision buttons (Approve, Needs Info, Deny), issue
        license modal
-   License Detail
    - Key, scope (org/site), modules, term, status; actions:
        renew/revoke
-   Settings
    - Thresholds (auto‑approve/flag), email templates, renewal
        cadence, module catalog

Takeaway: One list to work, one detail to decide---no labyrinths.

# # 4a. Generic CRM UI (extensible)

*One perch, different views.*

-   Global search: accounts, contacts, applications, cases, licenses.
-   Board/Kanban views: by pipeline (Applications, Deals, Cases).
-   Activity timeline: unified stream of emails/calls/notes per entity.
-   Customisable list columns and saved views per user/team.

Takeaway: Common patterns reduce cognitive load across flows.

# # 5. Data Model

*Neat branches support a sturdy nest.*

Core entities and suggested fields (types indicative; adapt per DB):

-   Organisation (org)
    - id (uuid), legal_name (text), legal_form (text), country (text),
        registry_id (text), website (text), domain_verified (bool),
        created_at
-   Contact (contact)
    - id, org_id (fk), name, role, email, phone, consent_flags (jsonb)
-   Application (application)
    - id, org_id (fk), modules_requested (text\[\]), intent (text),
        declared_non_commercial (bool), channel (enum: web,email),
        status (enum: new, screening, review, needs_info, approved,
        denied), submitted_at, updated_at
-   Evidence (evidence)
    - id, application_id (fk), type (enum:
        bylaws,tax_letter,registry_excerpt,other), file_ref (uri),
        sha256, extracted_fields (jsonb), ocr_text (text), uploaded_at
-   Screening (screening)
    - id, application_id (fk), registry_check (jsonb), website_scan
        (jsonb), sanctions_check (jsonb), rule_hits (jsonb), score
        (int), band (enum: low, mid, high), created_at
-   AIAnalysis (ai_analysis)
    - id, application_id (fk), model (text), findings (jsonb),
        risk_reasons (text\[\]), confidence (float), created_at
-   Review (review)
    - id, application_id (fk), assigned_to (user_id), decision (enum:
        approve,deny,needs_info,none), notes (text), decided_at
-   LicenseGrant (license)
    - id, org_id (fk), key (text, unique), scope (enum: org, site),
        scope_ref (text), modules (text\[\]), term_start (date),
        term_end (date), status (enum: active, suspended, revoked,
        expired), issued_by (user_id), issued_at
-   User (user)
    - id, email, name, role (enum: reviewer, approver, admin),
        oidc_subject (text), created_at
-   AuditLog (audit)
    - id, actor (user_id/null for system), action (text), entity
        (text), entity_id, before (jsonb), after (jsonb), at

Generic CRM extensions:

-   Deal (deal): id, org_id, amount, currency, stage, probability,
    expected_close, owner_id, created_at
-   Case (case): id, org_id, contact_id, subject, priority, status,
    sla_due, owner_id, created_at, closed_at
-   Activity (activity): id, entity (type+id), type
    (email,call,meeting,task), when, duration, assignee, payload
    (jsonb), outcome
-   CustomFieldDef (custom_field_def): id, entity_type, name, key, type,
    required, visibility
-   CustomFieldVal (custom_field_val): id, entity_type, entity_id, key,
    value

Indexes: additional composite on (owner_id, status, priority) for cases;
(stage, expected_close) for deals.

Takeaway: Keep CRM tables orthogonal; bolt‑on via custom fields where
needed.

Indexes: composite on (status, score, submitted_at) for queues; unique
(license.key). Retention: evidence and ocr_text subject to limited
retention; store hashes for long‑term audit.

Takeaway: Minimal tables, explicit enums, JSONB for vendor‑specific
checks.

# # 6. API Surface (gRPC first, REST optional)

*Precise calls, swift returns.*

-   Service NPLCRM
    - CreateApplication(ApplicationForm) → Application
    - GetApplication(GetByID) → ApplicationFull
    - ListApplications(ListFilter) → stream ApplicationListItem
    - TriggerAnalysis(GetByID) → AnalysisJob
    - Decide(DecisionRequest) → ApplicationFull
    - IssueLicense(IssueRequest) → License
    - GetLicense(GetByID) → License
    - ListLicenses(ListLicenseFilter) → stream License
    - RenewLicense(RenewRequest) → License
    - RevokeLicense(RevokeRequest) → License
    - GetAudit(GetAuditFilter) → stream Audit

Key messages (outline):

-   ApplicationForm { Org org; repeated string modules; string intent;
    bool non_commercial; repeated FileRef files; }
-   ApplicationFull { Application app; repeated Evidence ev; Screening
    screening; AIAnalysis ai; repeated Review reviews; }
-   DecisionRequest { string application_id; enum Decision { APPROVE,
    DENY, NEEDS_INFO } decision; string notes; }
-   IssueRequest { string application_id; repeated string modules; enum
    Scope { ORG, SITE } scope; string scope_ref; date term_start; date
    term_end; }

Takeaway: Keep messages lean; stream lists; align enums with DB.

# # 6a. API Conventions (all CRM modules)

*Shared wind for every flight.*

-   Versioning: proto packages `crm.v1`; REST under `/api/v1/…`.
    Backward‑compatible fields only; use feature flags for behaviour.
-   Pagination: cursor‑based with `page_size` (≤ 200) and `next_cursor`.
-   Filtering: simple filters in request + optional CEL expression for
    advanced cases.
-   Idempotency: `idempotency_key` on mutating calls; retries must be
    safe.
-   Partial updates: field masks; ETag/If‑Match for REST.
-   Errors: canonical gRPC codes; REST problem+json with machine codes.
-   Observability: `x-request-id` propagation; `org_id` labels on
    metrics; structured logs.

Takeaway: Stable, observable APIs lower integrator effort.

# # 6b. Integration Patterns & External Interfaces

*Signals travel cleanly between nests.*

-   Webhooks: signed (HMAC‑SHA256) with `X-Flux-Signature`, retries w/
    backoff, at‑least‑once. Types: `npl.application.created`,
    `npl.application.flagged`, `npl.license.issued`, `crm.case.created`.
-   Event bus: Redis Streams or NATS subject `crm.events.*`; compact
    JSON schema with `type`, `id`, `occurred_at`, `actor`, `entity`,
    `data`.
-   Ingest: email (IMAP webhooks), CSV imports with mapping profiles,
    REST bulk endpoints.
-   Auth: OIDC (staff), PAT for service accounts, OAuth2 client creds
    for server‑to‑server.
-   Rate limiting: token bucket per IP/client; burst friendly, fair
    across tenants (future multi‑tenant).

Example webhook payload:

``` json
{
  "type": "npl.license.issued",
  "id": "evt_01H...",
  "occurred_at": "2025-09-22T12:34:56Z",
  "entity": {"type": "license", "id": "lic_01F..."},
  "data": {"org_id": "org_01A...", "modules": ["energy_manager_pro"], "term_end": "2026-09-22"}
}
```

Takeaway: Webhooks for partners; streams for internal reactions.

# # 6c. Fluxibri Interface Requirements

*Interfaces fit the flock.*

-   License verification API: `VerifyKey` (gRPC) and `/license/verify`
    (REST) used by Business modules. Inputs: key, module, org_hint.
    Outputs: valid, scope, modules, term_end, reason. Caching: local TTL
    cache (default 10 min), offline grace (7 days) with signed receipts.
-   Key rotation: expose `/license/rotate` for revocation + replacement;
    events broadcast to workers.
-   Identity: reuse existing OIDC for staff; CLI can mint short‑lived
    PATs for automation.
-   Observability: Prometheus metrics (`crm_requests_total`,
    `license_verifications_total{module}`, `crm_queue_depth`); logs
    carry `request_id` to trace with Orchestrator.
-   Config: `.env` keys `CRM_ENDPOINT`, `CRM_WEBHOOK_SECRET`,
    `CRM_STORAGE_BUCKET` with sane defaults; doc in Environment guide.
-   Kiosk tie‑in: Approval emails use kiosk‑safe templates; web form
    responsive; attachments ≤ 10 MB per file (S3 multipart if larger).

Takeaway: CRM slots into existing env, supports offline validation, and
stays observable.

# # 7. Workflow & States

*A steady pattern avoids wasted wingbeats.*

States: new → screening → review → (needs_info ↔ review) →
approved\|denied. Approved spawns license issuance; renewals follow a
scheduled check.

Automation:

-   On create: enqueue OCR/AI extract; run registry adapters; compute
    score.
-   Auto‑approve ≥80 if no risk flags; auto‑flag ≤40; else assign to
    reviewer.
-   Reminders: needs_info (7/14 days), renewal (60/30/7 days).

Takeaway: Deterministic states plus adjustable thresholds.

# # 7a. Cross‑Project Interface Blueprint

*A shared map keeps future paths straight.*

For other projects/integrations, adopt this contract style:

-   Resource URIs: `/api/v1/{resource}/{id}`; list endpoints use cursor
    pagination.
-   Events: dual delivery (webhook + stream); include `spec_version` and
    `schema_url` for validation.
-   Security: HMAC‑signed webhooks, OAuth2 client credentials, OIDC for
    humans.
-   Compatibility: semantic API versioning, additive fields, deprecation
    headers with sunset dates.

Takeaway: Consistent interfaces simplify partner integrations across the
stack.

# # 8. Security, Privacy, Compliance

*Light but secure plumage.*

-   DSGVO: data minimisation; configurable retention (e.g., applications
    24 m; evidence 12 m after decision); right‑to‑erasure workflows.
-   AuthN/Z: OIDC login; RBAC by role; per‑entity guards; IP allowlists
    optional.
-   Audit: immutable logs; file hashes; redaction in prompts/logs;
    secrets in vault.
-   Offline‑first: AI runs locally via Fluxibri; no third‑party LLMs by
    default.

Takeaway: Default‑private, reviewable, and reproducible operations.

# # 9. Metrics & SLAs

*Measure the wingbeat.*

-   Time‑to‑First‑Response (P95 ≤ 2 bd), Time‑to‑Decision (median ≤
    10 bd), Auto‑Approve‑Rate, False‑Flag‑Rate, Renewal‑Success‑Rate,
    Backlog‑Aging.
-   Export Prometheus metrics; add dashboards for ops and leadership.

Takeaway: Favour cycle‑time and quality over volume vanity metrics.

# # 10. Dependencies & Constraints

*We wait for the right wind.*

-   Dependency: Start CRM implementation after the gRPC API is final and
    kiosk testing has validated the flow.
-   Tech stack: Go services, Postgres (or SQLite dev), Redis,
    S3‑compatible storage, SvelteKit/Go templates for Admin UI.
-   Integrations: IMAP/SMTP for email intake and notifications.

Takeaway: Gate build after API readiness; avoid splitting focus.

# # 10a. Optimisations & Refactoring Areas

*Trim weight; keep speed.*

-   Separation of concerns: keep `licensing-api` (sync) thin; push heavy
    OCR/AI to `licensing-worker` (async). Consider CQRS for screening
    reads vs writes.
-   Storage: content‑addressable evidence store (SHA256 paths), S3
    multipart uploads, presigned URLs from API to avoid proxying blobs.
-   Indexing: compound indexes for queues and search; GIN on JSONB
    fields used by filters.
-   Caching: local LRU for verify calls; Redis cache for hot registry
    results with TTL and ETag validation.
-   Concurrency: worker pool for OCR/LLM; backpressure via queue
    length/latency guards.
-   Resilience: idempotency keys for all mutating endpoints; outbox
    pattern for reliable events.
-   DX: proto generation scripts, SDKs (Go/TS), contract tests; golden
    files for webhook payloads.

Takeaway: Performance comes from clear boundaries and measured queues.

# # 11. Milestones & Acceptance Criteria (MVP)

*First hover, then sprint.*

-   M1 Data + Intake (Week 1)
    - Schema migrates; Create/List/Get applications; file uploads;
        minimal web form.
    - Accept: new applications appear in list; files hashed and
        stored.
-   M2 AI + Scoring (Week 2)
    - OCR + extraction; policy RAG; rule‑based score; basic registry
        adapter.
    - Accept: score computed; AI summary visible; flags explainable.
-   M3 Review + Decision (Week 3)
    - Admin UI (list/detail); decide; needs‑info email; audit log.
    - Accept: decision persists; emails sent via sandbox; audit shows
        diff.
-   M4 License Lifecycle (Week 4)
    - Issue/renew/revoke license; scheduled reminders; metrics.
    - Accept: key generated; renewal reminders scheduled; metrics
        exported.

Takeaway: Four crisp slices deliver a usable back‑office.

# # 12. Out of Scope (MVP)

*Not every flower this season.*

-   Payment/billing, complex contract workflows, multilingual applicant
    UI, deep sanctions screening, mobile admin app.

Takeaway: Keep scope defendable to hit milestones.

# # 13. Open Questions

*Curiosity keeps flight agile.*

-   Preferred DB for prod (Postgres vs. MySQL)?
-   Countries for first registry adapters?
-   License key format and distribution channel specifics?
-   Data retention defaults per evidence type?
-   Generic CRM scope for v1 (Deals/Cases)---include now or behind
    feature flag?
-   Event bus choice (Redis Streams vs NATS) for prod?

Takeaway: Decide early to avoid late rewrites.
