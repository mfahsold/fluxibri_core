import { readFileSync, realpathSync, writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const [binary, action, prompt, resultPath] = process.argv.slice(2);
const entry = pathToFileURL(realpathSync(binary)).href;
const fromPi = (name) => import(import.meta.resolve(name, entry));

if (action === "copy") {
  const { copyToClipboard } = await fromPi("@earendil-works/pi-coding-agent");
  await copyToClipboard(readFileSync(0, "utf8"));
} else if (action === "compose") {
  const { Editor, ProcessTerminal, Text, TuiMainScreen, matchesKey } =
    await fromPi("@earendil-works/pi-tui");
  const same = (text) => text;
  const tui = new TuiMainScreen(new ProcessTerminal(), true);
  const editor = new Editor(tui, {
    borderColor: (border) => border.replace(/─+$/u, "").trimEnd(),
    selectList: {
      selectedPrefix: same, selectedText: same, description: same,
      scrollInfo: same, noMatch: same,
    },
  });
  tui.addChild(new Text(prompt));
  tui.addChild(editor);
  tui.setFocus(editor);

  const outcome = await new Promise((resolve) => {
    editor.onSubmit = (text) => resolve({ text });
    tui.addInputListener((data) => {
      if (matchesKey(data, "ctrl+c")) {
        resolve({ code: 130 });
        return { consume: true };
      }
      if (matchesKey(data, "ctrl+d") && !editor.getText()) {
        resolve({ code: 3 });
        return { consume: true };
      }
    });
    tui.start();
  }).finally(() => tui.stop());
  if ("text" in outcome) {
    writeFileSync(resultPath, outcome.text, { mode: 0o600 });
  } else {
    process.exitCode = outcome.code;
  }
}
