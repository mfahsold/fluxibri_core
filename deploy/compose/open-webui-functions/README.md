# Open WebUI Native Functions & Tools

In accordance with the **Hybrid Customization Strategy (Pattern B)**, any feature requiring interaction within the chat stream itself must use official Open WebUI Python "Functions" or "Tools".

We **do not** use JavaScript `MutationObserver` hacks to alter the Svelte Chat DOM.

## How to use these scripts

1. Copy the raw Python code from the files in this directory.
2. Open your Open WebUI instance as an Admin.
3. Navigate to **Workspace -> Tools** or **Workspace -> Functions**.
4. Click the **+** icon and paste the code.
5. Save and bind the Tool/Function to the desired Models.

For automated setup, prefer the idempotent scripts in [setup_openwebui.py](/home/codeai/fluxibri_core/deploy/compose/setup_openwebui.py) and [install_tools.py](/home/codeai/fluxibri_core/deploy/compose/install_tools.py), which now upsert Tools, Functions, and curated Model Presets.

## Available Examples
- `cognee_visualization_tool.py`: Native Cognee access tool. Opens a real MCP SSE session through `cognee-mcp-user-proxy`, lists stored knowledge, automatically previews the most relevant dataset for the active user, runs live searches, and returns a direct graph link.
- `cognee_graph_panel_action.py`: Native Open WebUI Action bundle with two deterministic user actions: `Knowledge Snapshot` for a direct Cognee inventory/preview card and `Knowledge Graph` for the inline graph visualizer panel.

## Recommended Fluxibri Pattern

- Use a native Tool when the model should decide when to fetch or search knowledge.
- Use a native Action when the user should explicitly open a graph, dashboard, or deterministic knowledge snapshot without relying on LLM tool-choice.
- Use a curated custom Model preset to bind the right Tool and Action by default, plus prompt suggestions for onboarding.
