---
title: "# Key obligations"
updated: 2026-01-09
---

*A considerate hummingbird keeps every wingbeat accountable.*

Fluxibri ships under the **GNU Affero General Public License
v3.0-or-later**. This primer summarises what that means when you run,
modify, or redistribute the project.

# # Key obligations

-   **Share source changes**: If you modify Fluxibri and make it
    available over a network (including self-hosted deployments for
    others), you must provide the complete corresponding source code
    under the AGPL.
-   **Preserve notices**: Keep copyright headers, license files, and
    relevant attribution in place across code and documentation.
-   **Document local patches**: Make it clear which parts you changed,
    ideally via a public git repository or a download link offered
    alongside your running service.
-   **Supporting scripts**: Include any build/deploy scripts required to
    reproduce the modified binaries (the "Corresponding Source" clause).

# # Typical deployment checklist

1.  **Unmodified Fluxibri** -- running upstream binaries or docker
    images requires no extra steps beyond including the existing
    `LICENSE` file.
2.  **Local customisations** -- publish a fork (or tarball) containing
    your edits and note the URL in your service footer, CLI banner, or
    admin docs.
3.  **Bundled dependencies** -- ensure third-party libraries retain
    their original licenses; add a `NOTICE` file if required.
4.  **Private use** -- purely internal experimentation where no users
    outside your organisation access the service does not trigger
    network distribution, but publishing derivatives later still
    requires disclosure.

# # Commercial & dual licensing

Fluxibri maintains a commercial licensing path for organisations that
cannot release modifications publicly (for example, when integrating
proprietary connectors). Contact the maintainers to discuss commercial
terms before deploying a closed-source fork.

# # Contributor tips

-   Reference `AGENTS.md` and follow commit hygiene so downstream
    operators can track provenance.
-   When submitting PRs, note any bundled third-party code and confirm
    its license compatibility.
-   Prefer upstreaming improvements instead of maintaining long-lived
    private patches---this keeps compliance simple and strengthens the
    project.

# # Helpful references

-   AGPLv3 license text: `LICENSE`
-   FSF FAQ: <https://www.gnu.org/licenses/agpl-3.0-faq.html>
-   Fluxibri governance and licensing notes:
    `docs/Product_Requirements_Document.md`

*Need more detail or a commercial quote? Reach out via the Fluxibri
issue tracker or the maintainer contact listed in the repository.*
