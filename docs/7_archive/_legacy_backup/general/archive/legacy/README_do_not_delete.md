# Documentation Archive

**Purpose**: Historical documentation preservation for compliance and
reference

**Policy**: - Archives are read-only after 30 days (do not modify or
delete) - Contents automatically archived 90+ days old - Monthly cleanup
compresses archives older than 1 year - Searchable via git history if
needed

# # Current Archive Structure

# ## status_october_2025/ - October 2025 Implementation Details

-   `PHASE_3_COT_EXTRACTION_COMPLETE.md` - CoT vector extraction results
-   `IMPLEMENTATION_SUMMARY_chat_template.md` - Chat template fix
    details

# ## status_logs_july_2025/ - Q2 2025 Development Logs

-   `developer_log_2025-07-18.md` - July development activities
-   `developer_log_2025-07-19.md`
-   `developer_log_2025-07-21.md`
-   `status_update_2025-06-05.md` - June status updates
-   `status_update_2025-06-29.md`

# # Archive Process

Automated monthly archival maintains git history while reducing clutter:

``` bash
# Files >90 days in status/ automatically moved to archive/YYYY_MM/
# Implementation summaries archived after completion +30 days
# Phase docs archived after next phase starts
```

# # Restoration

If archived content is needed:

``` bash
# Quick check if archived
find docs/archive -name "*PATTERN*" | head -5

# Full search
git log --grep="PATTERN" -- docs/
```

------------------------------------------------------------------------

*Managed by documentation consolidation process - October 2025*
