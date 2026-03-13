/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1.7.0 (Persistent diagnostics + resilient logging)
 */

(function() {
    const UX_VERSION = 'v1.7.0';
    const INGEST_API_URL = '/api/ingest/status';
    const MODELS_API_URL = '/api/models';
    const TOOLS_API_URL = '/api/v1/tools/';
    const COLD_START_HINT_KEY = 'fluxibri_cold_start_hint_v2';
    const EVENT_LOG_KEY = 'fluxibri_ui_event_log_v1';
    const EVENT_LOG_MAX = 300;
    const POLL_INTERVAL_MS = 10000;

    const state = {
        ingestActive: 0,
        ingestFiles: [],
        toolsOnline: false,
        modelsOnline: false,
        modelAliases: [],
        lastSync: null,
        eventLog: [],
        syncCount: 0,
        lastErrorByCode: {},
        lastWarningText: '',
    };

    const safeString = (value) => {
        if (typeof value === 'string') return value;
        if (value instanceof Error) return value.message;
        try { return JSON.stringify(value); } catch (_) { return String(value); }
    };

    const loadEventLog = () => {
        try {
            const raw = localStorage.getItem(EVENT_LOG_KEY);
            const parsed = raw ? JSON.parse(raw) : [];
            state.eventLog = Array.isArray(parsed) ? parsed.slice(-EVENT_LOG_MAX) : [];
        } catch (_) {
            state.eventLog = [];
        }
    };

    const persistEventLog = () => {
        try {
            localStorage.setItem(EVENT_LOG_KEY, JSON.stringify(state.eventLog.slice(-EVENT_LOG_MAX)));
        } catch (_) {
            // Best-effort only; do not block UX on storage quota/privacy mode.
        }
    };

    const pushEvent = (level, code, message, meta = {}) => {
        const entry = {
            ts: new Date().toISOString(),
            level,
            code,
            message,
            path: window.location.pathname,
            meta,
        };
        state.eventLog.push(entry);
        if (state.eventLog.length > EVENT_LOG_MAX) state.eventLog = state.eventLog.slice(-EVENT_LOG_MAX);
        persistEventLog();

        if (level === 'warn' || level === 'error') {
            state.lastWarningText = message;
        }

        const printer = level === 'error' ? console.error : level === 'warn' ? console.warn : console.log;
        printer('[Fluxibri]', code, message, meta);
        return entry;
    };

    const log = (message, meta = {}, code = 'ui.info') => pushEvent('info', code, safeString(message), meta);
    const warn = (message, meta = {}, code = 'ui.warn') => pushEvent('warn', code, safeString(message), meta);
    const errorLog = (message, meta = {}, code = 'ui.error') => pushEvent('error', code, safeString(message), meta);

    const reportFault = (code, err, context = {}, cooldownMs = 45000) => {
        const message = safeString(err);
        const now = Date.now();
        const prev = state.lastErrorByCode[code];
        const isDuplicate = prev && prev.message === message && (now - prev.at) < cooldownMs;
        if (isDuplicate) return;
        state.lastErrorByCode[code] = { message, at: now };
        warn(message, context, code);
    };

    const exposeDiagnostics = () => {
        window.fluxibriDiagnostics = {
            version: UX_VERSION,
            getLogs: () => [...state.eventLog],
            clearLogs: () => {
                state.eventLog = [];
                persistEventLog();
            },
            downloadLogs: () => {
                const blob = new Blob([JSON.stringify(state.eventLog, null, 2)], { type: 'application/json' });
                const a = document.createElement('a');
                a.href = URL.createObjectURL(blob);
                a.download = `fluxibri-ui-log-${Date.now()}.json`;
                document.body.appendChild(a);
                a.click();
                a.remove();
                URL.revokeObjectURL(a.href);
            },
        };
    };

    const ensureToastContainer = () => {
        let container = document.getElementById('fluxibri-toasts');
        if (!container) {
            container = document.createElement('div');
            container.id = 'fluxibri-toasts';
            document.body.appendChild(container);
        }
        return container;
    };

    const showToast = (message, type = 'info', duration = 5000) => {
        const container = ensureToastContainer();
        const toast = document.createElement('div');
        const resolvedDuration = duration === undefined || duration === null
            ? (type === 'error' ? 0 : type === 'warning' ? 12000 : 5000)
            : duration;
        
        // Use clean SVG icons to prevent OS emoji rendering issues (no double X)
        const svgIcons = {
            info: `<svg width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"></circle><path d="M12 16v-4M12 8h.01"></path></svg>`,
            success: `<svg width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24"><path d="M20 6L9 17l-5-5"></path></svg>`,
            warning: `<svg width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24"><path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0zM12 9v4M12 17h.01"></path></svg>`,
            error: `<svg width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"></circle><path d="M15 9l-6 6M9 9l6 6"></path></svg>`
        };
        
        toast.className = `fluxibri-toast fluxibri-toast-${type}`;
        toast.innerHTML = `
            <span class="fluxibri-toast-icon">${svgIcons[type] || svgIcons.info}</span>
            <span class="fluxibri-toast-text">${message}</span>
        `;

        pushEvent(type === 'error' ? 'error' : type === 'warning' ? 'warn' : 'info', 'ui.toast', safeString(message), {
            type,
            duration: resolvedDuration,
        });

        container.appendChild(toast);
        requestAnimationFrame(() => toast.classList.add('visible'));

        if (resolvedDuration > 0) {
            setTimeout(() => {
                toast.classList.remove('visible');
                setTimeout(() => toast.remove(), 300);
            }, resolvedDuration);
        }
        return toast;
    };

    const getAuthToken = () => {
        const raw = localStorage.getItem('token');
        if (!raw) return null;
        return raw.startsWith('"') ? JSON.parse(raw) : raw;
    };

    const safeFetchJson = async (url, timeout = 8000, requireAuth = true) => {
        const token = getAuthToken();
        // Skip silently when the user hasn't logged in yet to avoid 401 floods.
        if (requireAuth && !token) return null;

        const controller = new AbortController();
        const id = window.setTimeout(() => controller.abort(), timeout);
        try {
            const headers = { Accept: 'application/json' };
            if (token) headers['Authorization'] = `Bearer ${token}`;
            const response = await fetch(url, {
                method: 'GET',
                credentials: 'same-origin',
                signal: controller.signal,
                headers: headers,
            });
            if (!response.ok) throw new Error(`HTTP ${response.status}`);
            return await response.json();
        } finally {
            clearTimeout(id);
        }
    };

    const removeOldBrainNode = () => {
        const oldBrain = document.getElementById('fluxibri-sidebar-brain');
        if (oldBrain) oldBrain.remove();
    };

    const toggleDock = () => {
        const dock = document.getElementById('fluxibri-status-dock');
        if (dock) {
            dock.classList.toggle('minimized');
            const btn = document.getElementById('fluxibri-dock-toggle');
            if (btn) btn.textContent = dock.classList.contains('minimized') ? '▲ Status' : '▼ Mini';
        }
    };

    const ensureStatusDock = () => {
        let dock = document.getElementById('fluxibri-status-dock');
        if (dock) return dock;

        dock = document.createElement('section');
        dock.id = 'fluxibri-status-dock';
        dock.className = 'fluxibri-status-dock minimized';
        dock.innerHTML = `
            <div class="fluxibri-status-card">
                <div class="fluxibri-status-header">
                    <div>
                        <p class="fluxibri-eyebrow">Fluxibri System</p>
                        <h3>Cluster Status</h3>
                    </div>
                    <div>
                        <span class="fluxibri-version-pill">${UX_VERSION}</span>
                        <button id="fluxibri-dock-toggle" class="fluxibri-toggle-btn">▲ Status</button>
                    </div>
                </div>
                
                <div class="fluxibri-dock-content">
                    <div class="fluxibri-sidebar-card">
                        <a href="https://cognee.fluxibri.lan" target="_blank" rel="noreferrer" class="fluxibri-sidebar-link">
                            <span class="fluxibri-sidebar-icon">🧠</span>
                            <span class="fluxibri-sidebar-copy">
                                <strong>The Brain Dashboard</strong>
                                <small>Graph view & memory workspace</small>
                            </span>
                            <span id="fluxibri-sidebar-ingest-pill" class="fluxibri-inline-pill">idle</span>
                        </a>
                    </div>
                    <div class="fluxibri-status-grid mt-2">
                        <div class="fluxibri-status-pill" data-status-key="models">
                            <span class="fluxibri-status-dot"></span>
                            <span>LiteLLM models</span>
                        </div>
                        <div class="fluxibri-status-pill" data-status-key="tools">
                            <span class="fluxibri-status-dot"></span>
                            <span>MCP tools</span>
                        </div>
                        <div class="fluxibri-status-pill" data-status-key="ingest">
                            <span class="fluxibri-status-dot"></span>
                            <span>Ingest loop</span>
                        </div>
                        <div class="fluxibri-status-pill" data-status-key="tiers">
                            <span class="fluxibri-status-dot"></span>
                            <span>Tier aliases</span>
                        </div>
                    </div>
                    <div class="fluxibri-status-body mt-2">
                        <p id="fluxibri-status-note" class="fluxibri-status-note"></p>
                    </div>
                </div>
            </div>
        `;

        document.body.appendChild(dock);
        setTimeout(() => {
            const btn = document.getElementById('fluxibri-dock-toggle');
            if (btn) {
                btn.addEventListener('click', toggleDock);
                btn.style.pointerEvents = 'auto';
            }
        }, 100);
        return dock;
    };

    const setPillState = (key, mode, label) => {
        const pill = document.querySelector(`[data-status-key="${key}"]`);
        if (!pill) return;
        pill.classList.remove('is-online', 'is-warning', 'is-offline');
        pill.classList.add(`is-${mode}`);
        const span = pill.querySelector('span:last-child');
        if (span) span.textContent = label;
    };

    const renderStatusDock = () => {
        ensureStatusDock();

        const ingestLabel = state.ingestActive > 0 ? `${state.ingestActive} active` : 'idle';
        const tierAliases = ['eco', 'perf', 'heavy'].filter((alias) => state.modelAliases.includes(alias));
        
        setPillState('models', state.modelsOnline ? 'online' : 'offline', state.modelsOnline ? 'LiteLLM online' : 'LiteLLM offline');
        setPillState('tools', state.toolsOnline ? 'online' : 'warning', state.toolsOnline ? 'MCP reachable' : 'MCP pending');
        setPillState('ingest', state.ingestActive > 0 ? 'warning' : 'online', `Ingest ${ingestLabel}`);
        setPillState('tiers', tierAliases.length === 3 ? 'online' : 'warning', tierAliases.length ? `${tierAliases.join(', ')}` : 'Wait tiers');

        const note = document.getElementById('fluxibri-status-note');
        const ingestPill = document.getElementById('fluxibri-sidebar-ingest-pill');

        if (note) {
            const timestamp = state.lastSync ? new Date(state.lastSync).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '—';
            note.textContent = state.lastWarningText
                ? `Node Sync: ${timestamp} | Last warn: ${state.lastWarningText.slice(0, 90)}`
                : `Node Sync: ${timestamp}`;
        }

        if (ingestPill) {
            ingestPill.textContent = ingestLabel;
            ingestPill.classList.toggle('is-busy', state.ingestActive > 0);
        }
    };

    const pollModels = async () => {
        try {
            const wasOnline = state.modelsOnline;
            const payload = await safeFetchJson(MODELS_API_URL);
            if (payload === null) return; // unauthenticated — try again next cycle
            const ids = (payload.data || []).map((item) => item.id).filter(Boolean);
            state.modelsOnline = ids.length > 0;
            state.modelAliases = ids;
            if (wasOnline !== state.modelsOnline) {
                log(`Models state changed: ${state.modelsOnline ? 'online' : 'offline'}`, { count: ids.length }, 'poll.models.state');
            }
        } catch (error) {
            state.modelsOnline = false;
            reportFault('poll.models.error', error, { url: MODELS_API_URL });
        }
    };

    const pollTools = async () => {
        try {
            const wasOnline = state.toolsOnline;
            const payload = await safeFetchJson(TOOLS_API_URL);
            if (payload === null) return; // unauthenticated — try again next cycle
            state.toolsOnline = Array.isArray(payload) ? payload.length >= 0 : true;
            if (wasOnline !== state.toolsOnline) {
                log(`Tools state changed: ${state.toolsOnline ? 'online' : 'offline'}`, { array: Array.isArray(payload) }, 'poll.tools.state');
            }
        } catch (error) {
            state.toolsOnline = false;
            reportFault('poll.tools.error', error, { url: TOOLS_API_URL });
        }
    };

    const pollIngestionStatus = async () => {
        try {
            const payload = await safeFetchJson(INGEST_API_URL);
            const files = Array.isArray(payload.files) ? payload.files : [];
            state.ingestFiles = files;
            const newActive = files.filter((f) => f.is_live || f.status === 'processing' || f.status === 'cancelling').length;
            
            // SOTA Calm AI: Only toast on major state changes, don't spam per file.
            if (state.ingestActive > 0 && newActive === 0) {
                showToast('Knowledge graph ingestion fully completed.', 'success', 4000);
            }
            
            const failedCount = files.filter(f => f.status === 'failed').length;
            if (failedCount > (state._lastFailedCount || 0)) {
                // If a new failure occurs, show ONE grouped toast
                showToast(`There are ${failedCount} failed ingestion tasks. Check dashboard.`, 'error', 6000);
            }
            state._lastFailedCount = failedCount;
            
            state.ingestActive = newActive;
        } catch (error) {
            state.ingestActive = 0;
            reportFault('poll.ingest.error', error, { url: INGEST_API_URL });
        }
    };

    const sync = async () => {
        removeOldBrainNode();
        ensureStatusDock();

        await Promise.allSettled([pollModels(), pollTools(), pollIngestionStatus()]);

        state.lastSync = Date.now();
        state.syncCount += 1;
        if (state.syncCount % 6 === 0) {
            log('UI sync heartbeat', {
                modelsOnline: state.modelsOnline,
                toolsOnline: state.toolsOnline,
                ingestActive: state.ingestActive,
            }, 'ui.heartbeat');
        }
        renderStatusDock();
    };

    const observer = new MutationObserver(() => {
        removeOldBrainNode();
        ensureStatusDock();
    });

    const bootstrap = () => {
        loadEventLog();
        exposeDiagnostics();

        window.addEventListener('error', (event) => {
            errorLog(event.message || 'Unhandled window error', {
                filename: event.filename,
                line: event.lineno,
                column: event.colno,
            }, 'browser.error');
        });

        window.addEventListener('unhandledrejection', (event) => {
            errorLog('Unhandled promise rejection', {
                reason: safeString(event.reason),
            }, 'browser.unhandledrejection');
        });

        log(`Loading Custom UX ${UX_VERSION}...`, {}, 'ui.bootstrap');
        removeOldBrainNode();
        ensureStatusDock();
        
        // Show silent cold start hint once per session
        if (!window.sessionStorage.getItem(COLD_START_HINT_KEY)) {
            window.sessionStorage.setItem(COLD_START_HINT_KEY, 'shown');
            showToast('Cluster ready. GPU tiers may need ~15s to wake from sleep.', 'info', 7000);
        }
        
        sync();

        observer.observe(document.body, { childList: true, subtree: true });
        window.setInterval(sync, POLL_INTERVAL_MS);
    };

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', bootstrap, { once: true });
    } else {
        bootstrap();
    }
})();
