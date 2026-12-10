import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { Type } from "typebox";
import { writeFileSync } from "node:fs";
import { connect } from "node:net";

const MAX_TOOL_BYTES = 1024 * 1024;
const PREPARATION_TOOLS = new Set([
  "web_search", "web_fetch", "memory_search", "note_list", "note_read",
  "current_time", "power_status",
]);

function pythonTool(socketPath: string, name: string, args: unknown, ctx: any) {
  const branch = ctx.sessionManager.getBranch();
  const lastUser = [...branch].reverse().find((entry: any) =>
    entry.type === "message" && entry.message?.role === "user");
  const content = lastUser?.message?.content;
  const heard = typeof content === "string" ? content : Array.isArray(content)
    ? content.filter((part: any) => part?.type === "text").map((part: any) => part.text).join(" ")
    : "";
  const payload = JSON.stringify({ name, args, heard }) + "\n";

  return new Promise<{ result: string; isError: boolean }>((resolve, reject) => {
    const socket = connect(socketPath);
    let output = "";
    let settled = false;
    const finish = (error?: Error, value?: { result: string; isError: boolean }) => {
      if (settled) return;
      settled = true;
      socket.destroy();
      if (error) reject(error);
      else resolve(value!);
    };
    socket.setTimeout(30000, () => finish(new Error("Fluxibri tool bridge timed out")));
    socket.on("connect", () => socket.write(payload));
    socket.on("data", (chunk) => {
      output += chunk.toString("utf8");
      if (output.length > MAX_TOOL_BYTES) return finish(new Error("Fluxibri tool result exceeded limit"));
      const end = output.indexOf("\n");
      if (end < 0) return;
      try {
        const record = JSON.parse(output.slice(0, end));
        finish(undefined, { result: String(record.result ?? ""), isError: Boolean(record.is_error) });
      } catch (error) {
        finish(error as Error);
      }
    });
    socket.on("error", (error) => finish(error));
    socket.on("end", () => {
      if (!settled) finish(new Error("Fluxibri tool bridge closed without a result"));
    });
  });
}

export default function fluxibriTools(pi: ExtensionAPI) {
  const responseFile = process.env.FLUXIBRI_PI_RESPONSE_FILE;
  pi.on("after_provider_response", (event) => {
    if (!responseFile) return;
    const headers = event.headers ?? {};
    const header = (name: string) => {
      const wanted = name.toLowerCase();
      const key = Object.keys(headers).find(
        (item) => item.toLowerCase() === wanted);
      return key ? String(headers[key] ?? "") : "";
    };
    try {
      writeFileSync(responseFile, JSON.stringify({
        status: Number(event.status ?? 0),
        retry_after: header("retry-after"),
        // The return channel: what the gate actually served, and which
        // request it was, so a turn can be joined with the gate log exactly.
        model: header("x-power-model"),
        request_id: header("x-fluxibri-request"),
      }) + "\n", { mode: 0o600 });
    } catch { /* telemetry must not break a model request */ }
  });

  // Request shaping (markers, round budget, headers) works without the
  // Python bridge; only the household tools below need its socket.
  const socketPath = process.env.FLUXIBRI_PI_TOOLS_SOCKET;

  // One tool round is a voice-latency budget, not a law of the harness.
  // `ask` sets a larger budget for multi-step work; managed voice keeps 1.
  const configuredToolRounds = Math.max(
    1, Math.floor(Number(process.env.FLUXIBRI_PI_TOOL_ROUNDS) || 1));
  let maxToolRounds = configuredToolRounds;
  let toolRounds = 0;
  let forcedTool = "";
  let requiredTier = "";
  let disableTools = false;
  let toolRoundComplete = false;
  let repairedArguments = false;
  let prepareTool = "";
  let followupTool = "";
  let orderedTurn = false;
  let preferSmall = false;
  const researching = () => !disableTools && !toolRoundComplete &&
    requiredTier === "large" && prepareTool === forcedTool &&
    PREPARATION_TOOLS.has(forcedTool);
  pi.on("input", (event) => {
    // Markers are a small prefix language, parsed in any order: required
    // tier, required tool, no tools. None of them reaches the model.
    let text = event.text;
    let forced = "";
    let tier = "";
    let budget = 0;
    let noTools = false;
    prepareTool = "";
    followupTool = "";
    preferSmall = false;
    for (;;) {
      if (text.startsWith("[fluxibri-end-plan]\n")) {
        text = text.slice("[fluxibri-end-plan]\n".length);
        break;
      }
      const step = /^\[fluxibri-(prepare|followup)-tool:([a-z_]+)\]\n/.exec(text);
      if (step) {
        if (step[1] === "prepare") prepareTool = step[2];
        else followupTool = step[2];
        text = text.slice(step[0].length);
        continue;
      }
      if (text.startsWith("[fluxibri-prefer-small]\n")) {
        preferSmall = true;
        text = text.slice("[fluxibri-prefer-small]\n".length);
        continue;
      }
      const budgetMarker = /^\[fluxibri-tool-budget:(\d+)\]\n/.exec(text);
      if (budgetMarker) {
        budget = Number(budgetMarker[1]);
        text = text.slice(budgetMarker[0].length);
        continue;
      }
      const tierMarker = /^\[fluxibri-required-tier:(small|large)\]\n/.exec(text);
      if (tierMarker) {
        tier = tierMarker[1] ?? "";
        text = text.slice(tierMarker[0].length);
        continue;
      }
      const toolMarker = /^\[fluxibri-required-tool:([a-z_]+)\]\n/.exec(text);
      if (toolMarker) {
        forced = toolMarker[1] ?? "";
        text = text.slice(toolMarker[0].length);
        continue;
      }
      const noToolsMarker = /^\[fluxibri-no-tools\]\n/.exec(text);
      if (noToolsMarker) {
        noTools = true;
        text = text.slice(noToolsMarker[0].length);
        continue;
      }
      break;
    }
    toolRounds = 0;
    // The configured budget is the default; a per-turn marker may raise it
    // (a dossier needs search AND note). A released forced turn grants a
    // round for that turn only; the next prompt starts again from here.
    maxToolRounds = Math.min(8, Math.max(configuredToolRounds, budget));
    toolRoundComplete = false;
    repairedArguments = false;
    forcedTool = forced;
    orderedTurn = Boolean(forcedTool && followupTool);
    requiredTier = tier;
    disableTools = noTools;
    return text === event.text
      ? { action: "continue" }
      : { action: "transform", text };
  });
  pi.on("before_provider_headers", (event) => {
    // Per-turn contract for the gate: the caller's declared floor. The gate
    // refuses rather than silently serving a weaker model below it.
    if (researching()) event.headers["X-Required-Tier"] = "small";
    else if (requiredTier) event.headers["X-Required-Tier"] = requiredTier;
    else delete event.headers["X-Required-Tier"];
  });
  pi.on("tool_execution_end", (event) => {
    // Pi rejected the arguments before running the tool. Let the model
    // correct them once without retrying a possibly completed side effect.
    if (!repairedArguments && event.toolName === forcedTool && event.isError &&
        event.durationMs === undefined && Array.isArray(event.result?.content) &&
        event.result.content.some(
          (part: any) => part.type === "text" &&
            typeof part.text === "string" &&
            part.text.startsWith("Validation failed for tool "))) {
      repairedArguments = true;
      return;
    }
    toolRounds += 1;
    if (orderedTurn && event.toolName === forcedTool && event.isError) {
      toolRoundComplete = true;
      return;
    }
    // The hard demand is satisfied once the forced tool ran successfully.
    // Release the narrowing and grant exactly one follow-up round, so a
    // voice turn can search AND write the note instead of choosing one.
    // A failed forced tool keeps the demand: the model has not done it yet.
    if (forcedTool && event.toolName === forcedTool && !event.isError) {
      forcedTool = followupTool;
      if (followupTool) followupTool = "";
      else if (orderedTurn) {
        toolRoundComplete = true;
        return;
      }
      else if (toolRounds === 1) maxToolRounds = Math.max(maxToolRounds, toolRounds + 1);
    }
    toolRoundComplete = toolRounds >= maxToolRounds;
  });
  pi.on("before_provider_request", (event) => {
    const payload = { ...(event.payload as Record<string, unknown>) };
    if (researching() || (preferSmall && requiredTier === "small")) {
      payload.model = "fluxibri-small";
    }
    if (toolRoundComplete || disableTools) {
      delete payload.tools;
      delete payload.tool_choice;
    } else if (forcedTool) {
      // Hard demand: the model cannot call what is not in the list.
      // tool_choice alone is advisory - measured 2026-12-09: a forced
      // web_search turn called current_time instead, spent the single tool
      // round, and then could only promise an answer.
      if (Array.isArray(payload.tools)) {
        payload.tools = (payload.tools as any[]).filter(
          (item) => (item?.function?.name ?? item?.name) === forcedTool);
      }
      payload.tool_choice = { type: "function", function: { name: forcedTool } };
    }
    return payload;
  });

  if (!socketPath) return;
  const toolsSocket: string = socketPath;

  const tool = (name: string, description: string, parameters: any) => ({
    name,
    label: name,
    description,
    parameters,
    async execute(_id: string, args: unknown, _signal: AbortSignal,
                  _onUpdate: (result: any) => void, ctx: any) {
      const result = await pythonTool(toolsSocket, name, args, ctx);
      return { content: [{ type: "text" as const, text: result.result }],
               details: {}, isError: result.isError };
    },
  });

  pi.registerTool(tool("web_search", "Search public web results for current facts, weather, events, opening hours, or news. Use concise keywords (place + topic); preserve explicit years specified by the user.", Type.Object({
    query: Type.String(), max_results: Type.Optional(Type.Integer({ minimum: 1, maximum: 8 })),
  })));
  pi.registerTool(tool("web_fetch", "Read a public web page as text.", Type.Object({ url: Type.String() })));
  pi.registerTool(tool("current_time", "Read the current local date, weekday, clock time, and time of day.", Type.Object({})));
  pi.registerTool(tool("power_status", "Read actual household energy, Powergate decision, and grant information.", Type.Object({})));
  pi.registerTool(tool("memory_save", "Save a durable household fact or journal episode.", Type.Object({
    text: Type.String(), kind: Type.Optional(Type.Union([Type.Literal("fact"), Type.Literal("episode")])),
  })));
  pi.registerTool(tool("memory_search", "Search the shared household memory.", Type.Object({ query: Type.String() })));
  pi.registerTool(tool("note_list", "List household notes.", Type.Object({})));
  pi.registerTool(tool("note_read", "Read one household note.", Type.Object({ name: Type.String() })));
  pi.registerTool(tool("note_write", "Create or overwrite one household note.", Type.Object({
    name: Type.String(), text: Type.String(),
  })));
}
