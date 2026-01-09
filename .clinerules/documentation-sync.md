---
title: ""
updated: 2026-01-09
---

## Brief overview
This set of guidelines focuses on maintaining synchronization between root documentation and the actual codebase, specifically for this complex distributed AI inference project. It emphasizes proactive updates to prevent documentation drift that could confuse developers or users.

## Documentation maintenance
- Regularly audit root documentation (README.md, CHANGELOG.md, core guides) against current codebase implementation to identify discrepancies
- Update documentation immediately after major code changes that affect architecture, APIs, or configuration options
- Maintain phase status markers and implementation timelines accurately in planning documents
- Verify that code examples, file paths, and dependencies referenced in docs match current reality
- Prioritize updating status documents when implementation phases complete to maintain accurate project tracking

## Communication style
- Use concise, technical responses when updating documentation
- Include specific file changes and rationale in update messages
- Reference affected sections clearly without lengthy explanations

## Other guidelines
- Treat documentation as living code that requires regular maintenance alongside feature development
- Flag documentation updates as high priority when they impact team understanding or user onboarding

## Documentation Consolidation (October 2025)

**Context**: Following completion of latent steering Phase 3, documentation has become fragmented with multiple status files and implementation summaries scattered across the repository.

**Immediate Actions Taken**:
- ✅ Completed comprehensive audit of 18+ documentation files
- ✅ Created `docs/general/status/PROJECT_STATUS_CONSOLIDATION_2025-10.md` as master consolidation guide
- ✅ Archived 7+ older status files (July-2025 logs, completed Phase 3 docs)
- ✅ Established archive policy in `docs/archive/README_do_not_delete.md`
- ✅ Reduced status docs from 18→13 files (28% reduction)

**Ongoing Requirements**:
- **Monthly Consolidation**: Review status docs quarterly, archive files >90 days old
- **Phase Completion**: Archive detailed implementation docs after phase completion +30 days
- **Quality Maintenance**: Ensure documentation structure supports rather than hinders development
- **Archive Preservation**: Maintain searchable archives with clear restoration paths

**Week 2 Priority**: Merge overlapping Phase 2 documentation files and implement automated archival process.
- Consider creating checklists or automated checks for documentation freshness during major releases
