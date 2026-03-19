/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1.8.2 (user-scoped knowledge dashboard)
 */

(function() {
    const UX_VERSION = 'v1.8.2';
    const INGEST_API_URL = '/api/ingest/status';
    const MODELS_API_URL = '/api/models';
    const TOOLS_API_URL = '/api/v1/tools/';
    const ME_API_URL = '/api/v1/auths/';
    const COLD_START_HINT_KEY = 'fluxibri_cold_start_hint_v2';
    const EVENT_LOG_KEY = 'fluxibri_ui_event_log_v1';
    const IDENTITY_CACHE_KEY = 'fluxibri_identity_ctx_v1';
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
        lastKnownFileId: null,
        identity: {
            id: null,
            name: null,
            email: null,
            role: 'user',
            groups: [],
            source: 'unknown',
            lastSync: null,
        },
    };

    const FILE_ID_PATTERN = /\/api\/v1\/files\/([0-9a-fA-F-]{36})(?=\/|$)/;
    const NULL_FILE_PATTERN = /\/api\/v1\/files\/null(?=\/|$)/;
    const LAST_FILE_ID_STORAGE_KEY = 'fluxibri_last_file_id';
    const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

    const rememberFileIdFromUrl = (url) => {
        if (!url) return;
        const match = String(url).match(FILE_ID_PATTERN);
        if (match && match[1]) {
            state.lastKnownFileId = match[1];
            try { localStorage.setItem(LAST_FILE_ID_STORAGE_KEY, match[1]); } catch (_) {}
        }
    };

    const rewriteNullFileUrl = (url) => {
        const raw = String(url || '');
        if (!NULL_FILE_PATTERN.test(raw)) return raw;
        if (!state.lastKnownFileId) {
            reportFault('file.null_request_no_context', 'Detected /api/v1/files/null request without known file id', { url: raw }, 10000);
            return raw;
        }
        const rewritten = raw.replace('/api/v1/files/null', `/api/v1/files/${state.lastKnownFileId}`);
        warn('Rewrote null file request to last known file id', { from: raw, to: rewritten, fileId: state.lastKnownFileId }, 'file.null_request_rewritten');
        return rewritten;
    };

    const installFileRequestGuards = () => {
        if (window.__fluxibriFileGuardInstalled) return;
        window.__fluxibriFileGuardInstalled = true;

        const nativeFetch = window.fetch.bind(window);
        window.fetch = async (input, init) => {
            let url = typeof input === 'string' ? input : input?.url;
            let headers = init?.headers;
            if (url) {
                rememberFileIdFromUrl(url);
                const rewritten = rewriteNullFileUrl(url);
                if (rewritten !== url) {
                    if (typeof input === 'string') {
                        input = rewritten;
                    } else if (input instanceof Request) {
                        input = new Request(rewritten, input);
                    }
                    url = rewritten;
                }

                const isApiPath = url.startsWith('/api/') || url.startsWith(window.location.origin + '/api/');
                if (isApiPath) {
                    headers = {
                        ...(headers || {}),
                        ...getIdentityHeaders(),
                    };
                    init = {
                        ...(init || {}),
                        headers,
                    };
                }
            }
            return nativeFetch(input, init);
        };

        const nativeOpen = XMLHttpRequest.prototype.open;
        XMLHttpRequest.prototype.open = function(method, url, async, user, password) {
            rememberFileIdFromUrl(url);
            const rewritten = rewriteNullFileUrl(url);
            return nativeOpen.call(this, method, rewritten, async, user, password);
        };
    };

    const safeString = (value) => {
        if (typeof value === 'string') return value;
        if (value instanceof Error) return value.message;
        try { return JSON.stringify(value); } catch (_) { return String(value); }
    };

    const createRequestId = () => {
        if (window.crypto && typeof window.crypto.randomUUID === 'function') {
            return window.crypto.randomUUID();
        }
        return `ui-${Date.now()}-${Math.random().toString(16).slice(2, 10)}`;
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
            getIdentity: () => ({ ...state.identity }),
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

    const decodeJwtPayload = (token) => {
        if (!token || typeof token !== 'string') return null;
        const parts = token.split('.');
        if (parts.length < 2) return null;
        try {
            const payload = parts[1].replace(/-/g, '+').replace(/_/g, '/');
            const padLen = payload.length % 4;
            const padded = padLen ? payload + '='.repeat(4 - padLen) : payload;
            return JSON.parse(atob(padded));
        } catch (_) {
            return null;
        }
    };

    const normalizeGroups = (groups) => {
        if (Array.isArray(groups)) {
            return groups.map((g) => (typeof g === 'string' ? g.trim() : String(g || '').trim())).filter(Boolean);
        }
        if (typeof groups === 'string') {
            return groups.split(/[;,\s]+/).map((g) => g.trim()).filter(Boolean);
        }
        return [];
    };

    const buildIdentityFromJwt = () => {
        const payload = decodeJwtPayload(getAuthToken());
        if (!payload) return null;
        const userId = payload.id || payload.user_id || payload.sub || null;
        if (!userId) return null;
        return {
            id: userId,
            name: payload.name || payload.username || null,
            email: payload.email || null,
            role: payload.role || 'user',
            groups: normalizeGroups(payload.groups || payload.group || payload.teams || payload.org_roles),
            source: 'jwt',
            lastSync: Date.now(),
        };
    };

    const persistIdentity = (identity) => {
        if (!identity || !identity.id) return;
        state.identity = {
            ...state.identity,
            ...identity,
        };
        try {
            localStorage.setItem(IDENTITY_CACHE_KEY, JSON.stringify(state.identity));
        } catch (_) {}
    };

    const restoreIdentity = () => {
        try {
            const raw = localStorage.getItem(IDENTITY_CACHE_KEY);
            if (raw) {
                const cached = JSON.parse(raw);
                if (cached && cached.id) {
                    state.identity = {
                        ...state.identity,
                        ...cached,
                        source: cached.source || 'cache',
                    };
                }
            }
        } catch (_) {}

        const fromJwt = buildIdentityFromJwt();
        if (fromJwt) {
            persistIdentity(fromJwt);
        }
    };

    const getIdentityHeaders = () => {
        const headers = {};
        if (state.identity.id) headers['X-User-ID'] = String(state.identity.id);
        if (state.identity.role) headers['X-User-Role'] = String(state.identity.role);
        if (Array.isArray(state.identity.groups) && state.identity.groups.length > 0) {
            headers['X-User-Groups'] = state.identity.groups.join(',');
        }
        return headers;
    };

    const graphDashboardUrl = () => {
        const userId = state.identity.id ? encodeURIComponent(String(state.identity.id)) : 'anonymous';
        return `https://cognee.fluxibri.lan/graphs/${userId}`;
    };

    const pollIdentity = async () => {
        const token = getAuthToken();
        if (!token) return;
        try {
            const payload = await safeFetchJson(ME_API_URL, 5000, true);
            if (payload === null) return;
            const data = payload.data || payload;
            if (data && (data.id || data.user_id)) {
                persistIdentity({
                    id: data.id || data.user_id,
                    name: data.name || data.username || null,
                    email: data.email || null,
                    role: data.role || state.identity.role || 'user',
                    groups: normalizeGroups(data.groups || data.group_ids || data.group_names),
                    source: 'api',
                    lastSync: Date.now(),
                });
            }
        } catch (err) {
            const fromJwt = buildIdentityFromJwt();
            if (fromJwt) {
                persistIdentity(fromJwt);
            }
            reportFault('poll.identity.error', err, { url: ME_API_URL }, 30000);
        }
    };

    const safeFetchJson = async (url, timeout = 8000, requireAuth = true) => {
        const token = getAuthToken();
        // Skip silently when the user hasn't logged in yet to avoid 401 floods.
        if (requireAuth && !token) return null;

        const requestId = createRequestId();
        const startedAt = performance.now();
        const controller = new AbortController();
        const id = window.setTimeout(() => controller.abort(), timeout);
        try {
            const headers = { Accept: 'application/json' };
            if (token) headers['Authorization'] = `Bearer ${token}`;
            headers['X-Request-Id'] = requestId;
            headers['X-Fluxibri-Client'] = 'open-webui-custom';
            const response = await fetch(url, {
                method: 'GET',
                credentials: 'same-origin',
                signal: controller.signal,
                headers: headers,
            });
            const latencyMs = Math.round(performance.now() - startedAt);
            if (!response.ok) {
                throw new Error(`HTTP ${response.status} (request_id=${requestId}, latency_ms=${latencyMs})`);
            }
            const payload = await response.json();
            if (payload && typeof payload === 'object') {
                payload.__fluxibri = {
                    requestId,
                    latencyMs,
                    path: url,
                    status: response.status,
                };
            }
            return payload;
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
                        <a id="fluxibri-brain-link" href="https://cognee.fluxibri.lan/graphs/anonymous" target="_blank" rel="noreferrer" class="fluxibri-sidebar-link">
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
        const activeFiles = state.ingestFiles.filter((file) => file.is_live || file.status === 'processing' || file.status === 'cancelling');
        const primaryActive = activeFiles[0] || null;
        
        setPillState('models', state.modelsOnline ? 'online' : 'offline', state.modelsOnline ? 'LiteLLM online' : 'LiteLLM offline');
        setPillState('tools', state.toolsOnline ? 'online' : 'warning', state.toolsOnline ? 'MCP reachable' : 'MCP pending');
        setPillState('ingest', state.ingestActive > 0 ? 'warning' : 'online', `Ingest ${ingestLabel}`);
        setPillState('tiers', tierAliases.length === 3 ? 'online' : 'warning', tierAliases.length ? `${tierAliases.join(', ')}` : 'Wait tiers');

        const note = document.getElementById('fluxibri-status-note');
        const ingestPill = document.getElementById('fluxibri-sidebar-ingest-pill');
        const brainLink = document.getElementById('fluxibri-brain-link');

        if (brainLink) {
            brainLink.href = graphDashboardUrl();
        }

        if (note) {
            const timestamp = state.lastSync ? new Date(state.lastSync).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '—';
            if (primaryActive) {
                const label = (primaryActive.display_name || primaryActive.filename || 'job').slice(0, 28);
                const pct = typeof primaryActive.percentage === 'number' ? `${primaryActive.percentage}%` : null;
                const step = primaryActive.current_step || primaryActive.status || 'processing';
                const taskStatus = primaryActive.details?.docling_task_status;
                const historyMessage = primaryActive.latest_history_message;
                const parts = [`Node Sync: ${timestamp}`, `Ingest: ${label}`, `${step}${pct ? ` ${pct}` : ''}`];
                if (taskStatus) parts.push(`Docling ${taskStatus}`);
                if (historyMessage) parts.push(historyMessage.slice(0, 72));
                if (state.identity.id) parts.push(`Identity ${state.identity.role || 'user'}:${String(state.identity.id).slice(0, 12)}`);
                note.textContent = parts.join(' | ');
            } else {
                note.textContent = state.lastWarningText
                    ? `Node Sync: ${timestamp} | Last warn: ${state.lastWarningText.slice(0, 90)}`
                    : `Node Sync: ${timestamp}`;
                if (state.identity.id && !state.lastWarningText) {
                    note.textContent += ` | Identity ${state.identity.role || 'user'}:${String(state.identity.id).slice(0, 12)}`;
                }
            }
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
            if (payload.__fluxibri && payload.__fluxibri.latencyMs > 1500) {
                warn('Slow models API response detected', payload.__fluxibri, 'poll.models.slow');
            }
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
            if (payload.__fluxibri && payload.__fluxibri.latencyMs > 1500) {
                warn('Slow tools API response detected', payload.__fluxibri, 'poll.tools.slow');
            }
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
            if (payload.__fluxibri && payload.__fluxibri.latencyMs > 1500) {
                warn('Slow ingest API response detected', payload.__fluxibri, 'poll.ingest.slow');
            }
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

        await Promise.allSettled([pollIdentity(), pollModels(), pollTools(), pollIngestionStatus()]);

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
        restoreIdentity();

        // Restore file ID context from previous session so the very first
        // /api/v1/files/null request can be rewritten without a 404.
        if (!state.lastKnownFileId) {
            try {
                const storedId = localStorage.getItem(LAST_FILE_ID_STORAGE_KEY);
                if (storedId && UUID_PATTERN.test(storedId)) {
                    state.lastKnownFileId = storedId;
                    log('Restored file ID context from storage', { fileId: storedId }, 'file.restore_context');
                }
            } catch (_) {}
        }

        installFileRequestGuards();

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
