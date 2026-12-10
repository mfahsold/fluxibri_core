import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { Type } from "typebox";
import { writeFileSync } from "node:fs";
import { connect } from "node:net";

const MAX_TOOL_BYTES = 1024 * 1024;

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
    try {
      writeFileSync(responseFile, JSON.stringify({
        status: Number(event.status ?? 0),
        retry_after: String(headers["retry-after"] ?? headers["Retry-After"] ?? ""),
      }) + "\n", { mode: 0o600 });
    } catch { /* telemetry must not break a model request */ }
  });

  const socketPath = process.env.FLUXIBRI_PI_TOOLS_SOCKET;
  if (!socketPath) return;

  // One tool round is a voice-latency budget, not a law of the harness.
  // `ask` sets a larger budget for multi-step work; managed voice keeps 1.
  const configuredToolRounds = Math.max(
    1, Math.floor(Number(process.env.FLUXIBRI_PI_TOOL_ROUNDS) || 1));
  let maxToolRounds = configuredToolRounds;
  let toolRounds = 0;
  let forcedTool = "";
  let disableTools = false;
  let toolRoundComplete = false;
  pi.on("input", (event) => {
    const marker = /^\[fluxibri-required-tool:([a-z_]+)\]\n/.exec(event.text);
    const noToolsMarker = /^\[fluxibri-no-tools\]\n/.exec(event.text);
    toolRounds = 0;
    // A released forced turn grants a round for that turn only; the next
    // prompt starts again from the configured budget.
    maxToolRounds = configuredToolRounds;
    toolRoundComplete = false;
    forcedTool = marker?.[1] ?? "";
    disableTools = Boolean(noToolsMarker);
    const hiddenMarker = marker ?? noToolsMarker;
    return hiddenMarker
      ? { action: "transform", text: event.text.slice(hiddenMarker[0].length) }
      : { action: "continue" };
  });
  pi.on("tool_execution_end", (event) => {
    toolRounds += 1;
    // The hard demand is satisfied once the forced tool ran successfully.
    // Release the narrowing and grant exactly one follow-up round, so a
    // voice turn can search AND write the note instead of choosing one.
    // A failed forced tool keeps the demand: the model has not done it yet.
    if (forcedTool && event.toolName === forcedTool && !event.isError) {
      forcedTool = "";
      maxToolRounds = Math.max(maxToolRounds, toolRounds + 1);
    }
    toolRoundComplete = toolRounds >= maxToolRounds;
  });
  pi.on("before_provider_request", (event) => {
    const payload = { ...(event.payload as Record<string, unknown>) };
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

  const tool = (name: string, description: string, parameters: any) => ({
    name,
    label: name,
    description,
    parameters,
    async execute(_id: string, args: unknown, _signal: AbortSignal,
                  _onUpdate: (result: any) => void, ctx: any) {
      const result = await pythonTool(socketPath, name, args, ctx);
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
