import { copyToClipboard, getMarkdownTheme, type ExtensionAPI, type ExtensionContext } from "@earendil-works/pi-coding-agent";
import { Markdown, Text } from "@earendil-works/pi-tui";
import { closeSync, constants, fstatSync, openSync, readFileSync, readSync } from "node:fs";
import { basename, join } from "node:path";

const noteType = "fluxibri-saved-note";
const previewType = "fluxibri-note-preview";
const previewBytes = 24 * 1024;
type Note = { file: string; title: string };

async function copy(text: string, ctx: ExtensionContext) {
  try {
    await copyToClipboard(text);
    ctx.ui.notify("In die Zwischenablage kopiert.");
  } catch {
    ctx.ui.notify("Zwischenablage nicht erreichbar. Du kannst den Text im Terminal markieren.", "error");
  }
}

export default function fluxibriChat(pi: ExtensionAPI) {
  pi.on("session_start", (_event, ctx) => {
    ctx.ui.setTitle("Fluxibri · Unterhaltung ansehen");
    ctx.ui.setStatus("fluxibri", "Lesemodus · /kopieren · /ergebnisse · /zurueck");
  });
  pi.on("input", (_event, ctx) => {
    ctx.ui.notify("Diese Ansicht dient zum Lesen. Setze das Gespräch im Fluxibri-Menü fort.");
    return { action: "handled" };
  });

  pi.registerEntryRenderer(noteType, (entry, _options, theme) => {
    const note = entry.data as Note;
    return new Text(`${theme.bold(note.title)} · Gespeicherte Notiz · /ergebnisse`, 1, 0);
  });
  pi.registerEntryRenderer(previewType, (entry) =>
    new Markdown(String(entry.data), 1, 0, getMarkdownTheme()));

  pi.registerCommand("zurueck", {
    description: "Zum Fluxibri-Menü zurückkehren",
    handler: async (_args, ctx) => ctx.shutdown(),
  });

  pi.registerCommand("kopieren", {
    description: "Eine Nachricht aus dieser Unterhaltung kopieren",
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
        return [`${index + 1}. ${role === "user" ? "Du" : "Antwort"} · ${excerpt}`, text];
      }));
      const selected = await ctx.ui.select("Welche Nachricht?", [...options.keys()]);
      if (selected) await copy(options.get(selected)!, ctx);
    },
  });

  pi.registerCommand("ergebnisse", {
    description: "Notizen aus dieser Unterhaltung lesen oder öffnen",
    handler: async (_args, ctx) => {
      const notes = new Map<string, Note>();
      for (const entry of ctx.sessionManager.getBranch()) {
        if (entry.type === "custom" && entry.customType === noteType) {
          const note = entry.data as Note;
          notes.set(note.file, note);
        }
      }
      if (!notes.size) {
        ctx.ui.notify("In dieser Unterhaltung gibt es keine gespeicherten Notizen.");
        return;
      }

      const choices = new Map([...notes.values()].map((note, index) =>
        [`${index + 1}. ${note.title}`, note]));
      const selected = await ctx.ui.select("Ergebnisse dieser Unterhaltung", [...choices.keys()]);
      const note = selected && choices.get(selected);
      if (!note) return;
      const action = await ctx.ui.select(note.title, ["Hier lesen", "Kopieren", "In Standard-App öffnen"]);
      if (!action) return;

      const root = process.env.FLUXIBRI_CHAT_NOTES;
      if (!root || note.file !== basename(note.file) || /[\\\x00]/.test(note.file)
          || !note.file.endsWith(".md")) {
        ctx.ui.notify("Der Speicherort dieser Notiz ist ungültig.", "error");
        return;
      }
      const path = join(root, note.file);
      try {
        const fd = openSync(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
        try {
          if (!fstatSync(fd).isFile()) throw new Error("Not a file");
          if (action === "Kopieren") {
            await copy(readFileSync(fd, "utf8").replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, ""), ctx);
            return;
          }
          if (action === "Hier lesen") {
            const buffer = Buffer.alloc(previewBytes + 1);
            const size = readSync(fd, buffer, 0, buffer.length, 0);
            const body = buffer.subarray(0, Math.min(size, previewBytes)).toString("utf8")
              .replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, "");
            const tail = size > previewBytes ? "\n\nFür den vollständigen Text die Notiz öffnen." : "";
            pi.appendEntry(previewType, body + tail);
            return;
          }
        } finally {
          closeSync(fd);
        }
        const app = process.platform === "darwin" ? "open" : "xdg-open";
        const result = await pi.exec(app, [path], { timeout: 5000 });
        if (result.code !== 0) ctx.ui.notify(`Datei öffnen fehlgeschlagen. ${path}`, "error");
      } catch {
        ctx.ui.notify(`Die Notiz ist gerade nicht zugänglich. ${path}`, "error");
      }
    },
  });
}
