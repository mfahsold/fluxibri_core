import { spawn } from "node:child_process";
import { lookup } from "node:dns/promises";
import { readFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { BlockList, isIP } from "node:net";
import { join } from "node:path";
import { setTimeout as delay } from "node:timers/promises";

const blockedV4 = new BlockList();
for (const [address, bits] of [
    ["0.0.0.0", 8], ["10.0.0.0", 8], ["100.64.0.0", 10], ["127.0.0.0", 8],
    ["169.254.0.0", 16], ["172.16.0.0", 12], ["192.0.0.0", 24], ["192.0.2.0", 24],
    ["192.88.99.0", 24], ["192.168.0.0", 16], ["198.18.0.0", 15],
    ["198.51.100.0", 24], ["203.0.113.0", 24], ["224.0.0.0", 3],
]) {
    blockedV4.addSubnet(address, bits, "ipv4");
}
const globalV6 = new BlockList();
globalV6.addSubnet("2000::", 3, "ipv6");
const blockedV6 = new BlockList();
for (const [address, bits] of [["2001::", 23], ["2001:db8::", 32], ["2002::", 16], ["3fff::", 20]]) {
    blockedV6.addSubnet(address, bits, "ipv6");
}

function publicAddress(address) {
    if (isIP(address) === 4) return !blockedV4.check(address, "ipv4");
    if (isIP(address) !== 6) return false;
    return globalV6.check(address, "ipv6") && !blockedV6.check(address, "ipv6");
}

async function publicURL(value) {
    const url = new URL(value);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password) {
        throw new Error("only public HTTP(S) addresses are supported");
    }
    const hostname = url.hostname.replace(/^\[|\]$/g, "");
    const candidates = isIP(hostname) ? [{ address: hostname }] : await lookup(hostname, { all: true });
    if (!candidates.length || !candidates.every(({ address }) => publicAddress(address))) {
        throw new Error("the page address is not public");
    }
    return url.href;
}

async function debuggerAddress(profile) {
    try {
        const [port, path] = (await readFile(join(profile, "DevToolsActivePort"), "utf8")).trim().split(/\r?\n/);
        if (!/^\d{1,5}$/.test(port) || !/^\/devtools\/browser\/[0-9a-f-]{36}$/i.test(path)) return null;
        const base = `127.0.0.1:${port}`;
        const response = await fetch(`http://${base}/json/version`, {
            redirect: "error", signal: AbortSignal.timeout(600),
        });
        if (!response.ok) return null;
        const version = await response.json();
        const advertised = new URL(version.webSocketDebuggerUrl);
        if (advertised.pathname === path && advertised.port === port) return `ws://${base}${path}`;
    } catch {
        // A stopped browser may leave a stale marker.
    }
    return null;
}

async function startBrowser(binary, profile) {
    const existing = await debuggerAddress(profile);
    if (existing) return existing;
    const child = spawn(binary, [
        `--user-data-dir=${profile}`, "--remote-debugging-port=0",
        "--remote-debugging-address=127.0.0.1", "--no-startup-window",
        "--no-first-run", "--no-default-browser-check",
    ], { detached: true, stdio: "ignore" });
    let launchError;
    child.once("error", (error) => { launchError = error; });
    child.unref();
    for (let attempt = 0; attempt < 45; attempt++) {
        if (launchError) throw launchError;
        if (child.exitCode !== null && child.exitCode !== 0) throw new Error("Chromium failed to start");
        const address = await debuggerAddress(profile);
        if (address) return address;
        await delay(200);
    }
    throw new Error("the dedicated Chromium profile did not start or is already open without readback");
}

async function connect(address) {
    const socket = new WebSocket(address);
    const requests = new Map();
    const listeners = new Set();
    let lastID = 0;
    socket.addEventListener("message", ({ data }) => {
        const message = JSON.parse(data);
        if (message.id !== undefined) {
            const request = requests.get(message.id);
            if (!request) return;
            requests.delete(message.id);
            if (message.error) request.reject(new Error(message.error.message));
            else request.resolve(message.result ?? {});
        } else {
            for (const listener of listeners) listener(message);
        }
    });
    socket.addEventListener("close", () => {
        for (const request of requests.values()) request.reject(new Error("Chromium disconnected"));
        requests.clear();
    });
    await new Promise((resolve, reject) => {
        socket.addEventListener("open", resolve, { once: true });
        socket.addEventListener("error", () => reject(new Error("could not connect to Chromium")), { once: true });
    });
    return {
        listeners,
        close: () => socket.close(),
        call(method, params = {}, sessionId) {
            return new Promise((resolve, reject) => {
                const id = ++lastID;
                requests.set(id, { resolve, reject });
                socket.send(JSON.stringify({ id, method, params, sessionId }));
            });
        },
    };
}

const SNAPSHOT = `({
    url: location.href,
    title: document.title.slice(0, 500),
    text: (document.body?.innerText || "").trim().slice(0, 12000),
    ready: document.readyState !== "loading"
})`;

let provisionalTab;

async function closeProvisionalTab() {
    if (!provisionalTab) return;
    const { connection, targetId } = provisionalTab;
    provisionalTab = undefined;
    await Promise.race([
        connection.call("Target.closeTarget", { targetId }).catch(() => {}),
        delay(400),
    ]);
}

async function readTab(binary, profile, requestedURL) {
    const url = await publicURL(requestedURL);
    const connection = await connect(await startBrowser(binary, profile));
    try {
        const { targetId } = await connection.call("Target.createTarget", { url: "about:blank" });
        provisionalTab = { connection, targetId };
        const { sessionId } = await connection.call("Target.attachToTarget", { targetId, flatten: true });
        const call = (method, params) => connection.call(method, params, sessionId);
        const blockedFrames = new Set();
        const responseStatus = new Map();
        connection.listeners.add((event) => {
            if (event.sessionId !== sessionId) return;
            if (event.method === "Network.responseReceived" && event.params.type === "Document") {
                responseStatus.set(event.params.loaderId, event.params.response.status);
            }
            if (event.method !== "Fetch.requestPaused") return;
            const { requestId, request, frameId } = event.params;
            publicURL(request.url).then(
                () => call("Fetch.continueRequest", { requestId }),
                () => {
                    blockedFrames.add(frameId);
                    return call("Fetch.failRequest", { requestId, errorReason: "BlockedByClient" });
                },
            ).catch(() => { /* The tab or the CDP connection closed first. */ });
        });
        await call("Network.enable");
        await call("Network.setBypassServiceWorker", { bypass: true });
        await call("Fetch.enable", { patterns: [{ resourceType: "Document", requestStage: "Request" }] });
        await call("Page.bringToFront");
        const navigation = await call("Page.navigate", { url });
        if (blockedFrames.has(navigation.frameId)) throw new Error("the page redirects to a non-public address");
        if (navigation.errorText || navigation.isDownload) throw new Error("Chromium could not navigate to the page");
        for (let attempt = 0; attempt < 30; attempt++) {
            const { frameTree: { frame } } = await call("Page.getFrameTree");
            if (blockedFrames.has(frame.id)) throw new Error("the page redirects to a non-public address");
            if (frame.unreachableUrl || responseStatus.get(frame.loaderId) >= 400) {
                throw new Error("the page returned an error");
            }
            let result;
            try {
                const { executionContextId } = await call("Page.createIsolatedWorld", {
                    frameId: frame.id, worldName: "Fluxibri page readback",
                });
                ({ result } = await call("Runtime.evaluate", {
                    expression: SNAPSHOT, contextId: executionContextId, returnByValue: true,
                }));
            } catch {
                // Navigation can discard a frame's execution context mid-read.
            }
            const page = result?.value;
            if (page?.ready && page.text && page.url !== "about:blank") {
                await publicURL(page.url);
                await call("Fetch.disable");
                provisionalTab = undefined;
                return { url: page.url, title: page.title, text: page.text };
            }
            await delay(250);
        }
        throw new Error("the page did not render readable text");
    } catch (error) {
        await closeProvisionalTab();
        throw error;
    } finally {
        connection.close();
    }
}

const deadline = setTimeout(async () => {
    await closeProvisionalTab();
    console.error("the browser did not respond in time");
    process.exit(1);
}, 24_500);
try {
    if (typeof WebSocket !== "function") throw new Error("Node.js 22+ is required for browser readback");
    const request = JSON.parse(readFileSync(0, "utf8"));
    console.log(JSON.stringify(await readTab(request.binary, request.profile, request.url)));
} catch (error) {
    console.error(error.message || "the browser could not read the page");
    process.exitCode = 1;
} finally {
    clearTimeout(deadline);
}
