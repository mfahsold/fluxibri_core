import { getMarkdownTheme, type ExtensionAPI, type ExtensionContext } from "@earendil-works/pi-coding-agent";
import { Markdown, Text } from "@earendil-works/pi-tui";
import { closeSync, constants, fstatSync, openSync, readFileSync, readSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { basename, join } from "node:path";

const noteType = "fluxibri-saved-note";
const previewType = "fluxibri-note-preview";
const previewBytes = 24 * 1024;
type Note = { file: string; title: string };

function copy(text: string, ctx: ExtensionContext, confirmation: string) {
  const { FLUXIBRI_CHAT_PYTHON: python, FLUXIBRI_CHAT_ROOT: cwd } = process.env;
  const result = python && cwd && spawnSync(python, ["-m", "fluxibri.terminal"], {
    cwd, input: text, stdio: ["pipe", "inherit", "ignore"], timeout: 20000,
  });
  if (result && result.status === 0) {
    ctx.ui.notify(confirmation);
  } else {
    ctx.ui.notify("Clipboard unavailable. You can select the text in the terminal.", "error");
  }
}

export default function fluxibriChat(pi: ExtensionAPI) {
  function registerCommands(names: string[], options: Parameters<ExtensionAPI["registerCommand"]>[1]) {
    for (const name of names) pi.registerCommand(name, options);
  }

  pi.on("session_start", (_event, ctx) => {
    ctx.ui.setTitle("Fluxibri · View conversation");
    ctx.ui.setStatus("fluxibri", "Read-only · /copy-message · /results · /back");
  });
  pi.on("input", (_event, ctx) => {
    ctx.ui.notify("Continue this conversation from the Fluxibri menu.");
    return { action: "handled" };
  });

  pi.registerEntryRenderer(noteType, (entry, _options, theme) => {
    const note = entry.data as Note;
    return new Text(`${theme.bold(note.title)} · Saved note · /results`, 1, 0);
  });
  pi.registerEntryRenderer(previewType, (entry) =>
    new Markdown(String(entry.data), 1, 0, getMarkdownTheme()));

  registerCommands(["back", "zurueck"], {
    description: "Return to the Fluxibri menu",
    handler: async (_args, ctx) => ctx.shutdown(),
  });

  if (process.platform === "darwin") {
    registerCommands(["cheese"], {
      description: "Say cheese. Open the local Photo Booth",
      handler: async (args, ctx) => {
        if (args.trim()) return;
        const { FLUXIBRI_CHAT_PYTHON: python, FLUXIBRI_CHAT_ROOT: root, FLUXIBRI_CHAT_CWD: cwd } = process.env;
        if (!python || !root) return;
        await ctx.ui.custom<void>((tui, _theme, _keys, done) => {
          setImmediate(() => {
            tui.stop();
            try {
              spawnSync(python, [join(root, "bin", "fluxibri.py"), "photo"], { cwd: cwd ?? root, stdio: "inherit" });
            } finally {
              tui.start();
              done();
              tui.requestRender(true);
            }
          });
          return new Text("", 0, 0);
        });
      },
    });
  }

  registerCommands(["copy-message", "kopieren"], {
    description: "Copy a message from this conversation",
    handler: async (_args, ctx) => {
      const messages = ctx.sessionManager.getBranch().flatMap((entry) => {
        if (entry.type !== "message") return [];
        const { role, content } = entry.message;
        if (role !== "user" && role !== "assistant") return [];
        const text = typeof content === "string" ? content
          : content.filter((part) => part.type === "text").map((part) => part.text).join("\n");
        return text ? [{ role, text }] : [];
      });
      if (!messages.length) return;
      const options = new Map(messages.map(({ role, text }, index) => {
        const excerpt = text.replace(/\s+/gu, " ").slice(0, 72).trim();
        return [`${index + 1}. ${role === "user" ? "You" : "Answer"} · ${excerpt}`, text];
      }));
      const selected = await ctx.ui.select("Which message?", [...options.keys()]);
      if (selected) copy(options.get(selected)!, ctx, "Message copied to clipboard.");
    },
  });

  registerCommands(["results", "ergebnisse"], {
    description: "Read or open notes from this conversation",
    handler: async (_args, ctx) => {
      const notes = new Map<string, Note>();
      for (const entry of ctx.sessionManager.getBranch()) {
        if (entry.type === "custom" && entry.customType === noteType) {
          const note = entry.data as Note;
          notes.set(note.file, note);
        }
      }
      if (!notes.size) {
        ctx.ui.notify("This conversation has no saved notes.");
        return;
      }

      const choices = new Map([...notes.values()].map((note, index) =>
        [`${index + 1}. ${note.title}`, note]));
      const selected = await ctx.ui.select("Results from this conversation", [...choices.keys()]);
      const note = selected && choices.get(selected);
      if (!note) return;
      const action = await ctx.ui.select(note.title, ["Read here", "Copy", "Open in default app"]);
      if (!action) return;

      const root = process.env.FLUXIBRI_CHAT_NOTES;
      if (!root || note.file !== basename(note.file) || /[\\\x00]/.test(note.file)
          || !note.file.endsWith(".md")) {
        ctx.ui.notify("Invalid note location.", "error");
        return;
      }
      const path = join(root, note.file);
      try {
        const fd = openSync(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
        try {
          if (!fstatSync(fd).isFile()) throw new Error("Not a file");
          if (action === "Copy") {
            copy(readFileSync(fd, "utf8").replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, ""),
              ctx, "Note copied to clipboard.");
            return;
          }
          if (action === "Read here") {
            const buffer = Buffer.alloc(previewBytes + 1);
            const size = readSync(fd, buffer, 0, buffer.length, 0);
            const body = buffer.subarray(0, Math.min(size, previewBytes)).toString("utf8")
              .replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, "");
            const tail = size > previewBytes ? "\n\nOpen the note for the full text." : "";
            pi.appendEntry(previewType, body + tail);
            return;
          }
        } finally {
          closeSync(fd);
        }
        const app = process.platform === "darwin" ? "open" : "xdg-open";
        const result = await pi.exec(app, [path], { timeout: 5000 });
        if (result.code !== 0) ctx.ui.notify(`Could not open the file. ${path}`, "error");
      } catch {
        ctx.ui.notify(`The note is unavailable. ${path}`, "error");
      }
    },
  });
}
