# Open WebUI Native Functions & Tools

In accordance with the **Hybrid Customization Strategy (Pattern B)**, any feature requiring interaction within the chat stream itself must use official Open WebUI Python "Functions" or "Tools".

We **do not** use JavaScript `MutationObserver` hacks to alter the Svelte Chat DOM.

## How to use these scripts

1. Copy the raw Python code from the files in this directory.
2. Open your Open WebUI instance as an Admin.
3. Navigate to **Workspace -> Tools** (or **Workspace -> Functions** for generic event pipes).
4. Click the **+** icon and paste the code.
5. Save and assign the tool to your desired Models.

## Available Examples
- `cognee_visualization_tool.py`: Demonstrates how an LLM can trigger a Python function that fetches graph data and natively returns a styled HTML widget directly back into the user's chat bubble.
