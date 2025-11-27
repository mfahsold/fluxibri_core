# Documentation Refactoring Plan

This document outlines the strategy for restructuring the project's documentation to follow KISS (Keep It Simple, Stupid) and DRY (Don't Repeat Yourself) principles. The new structure is based on the [Diátaxis framework](https://diataxis.fr/), which categorizes documentation by user need.

## 1. Analysis of the Current State

- **Problem**: The root directory is cluttered with numerous Markdown files that mix status updates, architectural notes, and user guides.
- **Lack of clear entry point**: The `README.md` is crowded by other files, making it difficult for new contributors to find the right starting point.
- **High risk of redundancy**: Information is scattered, leading to potential duplication and outdated content.

## 2. The New Structure (Diátaxis Framework)

The documentation will be reorganized into four distinct categories within the `/docs` directory:

```text
docs/
├── index.md                # Main documentation landing page
|
├── 1_tutorials/            # Learning-oriented, step-by-step guides for beginners.
│   └── 01_quickstart.md
|
├── 2_how-to/               # Goal-oriented guides to solve specific problems.
│   ├── deploy/
│   ├── setup-vpn.md
│   └── setup-ssh.md
|
├── 3_reference/            # Technical, accurate, and objective descriptions.
│   ├── api.md
│   ├── cli-commands.md
│   └── config.md
|
├── 4_explanation/          # Background and context to deepen understanding.
│   ├── architecture.md
│   └── network-topology.md
|
└── adr/                    # Architecture Decision Records: Log of important decisions.
    ├── YYYY-MM-DD_decision-title.md
```

An `archive/` directory will also be created in the root for outdated or irrelevant files.

## 3. Execution Plan

1. **[✓] Create New Directory Structure**: The new folders (`1_tutorials`, `2_how-to`, `3_reference`, `4_explanation`, `adr`, `archive`) have been created.
2. **[ ] Consolidate & Move Files**:
    - Move existing guides and explanations into the new structure.
    - Migrate log-like files from the root directory into `docs/adr/` with a `YYYY-MM-DD_` prefix.
    - Move outdated files to `archive/`.
3. **[ ] Refactor Root `README.md`**: The main `README.md` will be simplified to a brief project summary, pointing users to `/docs/index.md` for comprehensive information.
4. **[ ] Create `docs/index.md`**: A new landing page will be created to help users navigate the new documentation structure.
5. **[ ] Review and Prune**: Iteratively review the moved content, merge duplicates, and remove unnecessary information.

This structured approach will make the documentation more accessible, maintainable, and useful for all contributors.
