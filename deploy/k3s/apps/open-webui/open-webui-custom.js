/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1.6.2 (Unified Status Dock)
 */

(function() {
    const UX_VERSION = 'v1.6.2';
    const INGEST_API_URL = '/api/ingest/status';
    const MODELS_API_URL = '/api/models';
    const TOOLS_API_URL = '/api/v1/tools/';
    const COLD_START_HINT_KEY = 'fluxibri_cold_start_hint_v1';
    const POLL_INTERVAL_MS = 10000;

    const state = {
        ingestActive: 0,
        ingestFiles: [],
        toolsOnline: false,
        modelsOnline: false,
        modelAliases: [],
        lastSync: null,
    };

    const lastStatusMap = new Map();

    const log = (...args) => console.log('[Fluxibri]', ...args);
    const warn = (...args) => console.warn('[Fluxibri]', ...args);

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
        const icons = { info: 'ℹ️', success: '✅', warning: '⚠️', error: '❌', loading: '⏳' };
        toast.className = `fluxibri-toast fluxibri-toast-${type}`;
        toast.innerHTML = `
            <span class="fluxibri-toast-icon">${icons[type] || icons.info}</span>
            <span class="fluxibri-toast-text">${message}</span>
        `;

        container.appendChild(toast);
        requestAnimationFrame(() => toast.classList.add('visible'));

        if (duration > 0) {
            setTimeout(() => {
                toast.classList.remove('visible');
                setTimeout(() => toast.remove(), 320);
            }, duration);
        }

        return toast;
    };

    const safeFetchJson = async (url, timeout = 8000) => {
        const controller = new AbortController();
        const id = window.setTimeout(() => controller.abort(), timeout);
        try {
            const response = await fetch(url, {
                method: 'GET',
                credentials: 'same-origin',
                signal: controller.signal,
                headers: { Accept: 'application/json' },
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
        dock.className = 'fluxibri-status-dock minimized'; // Start minimized to improve usability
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
        // Expose toggle manually
        setTimeout(() => {
            const btn = document.getElementById('fluxibri-dock-toggle');
            if (btn) {
                btn.addEventListener('click', () => { toggleDock() });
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
            note.textContent = `Node Sync: ${timestamp}`;
        }

        if (ingestPill) {
            ingestPill.textContent = ingestLabel;
            ingestPill.classList.toggle('is-busy', state.ingestActive > 0);
        }
    };

    const pollModels = async () => {
        try {
            const payload = await safeFetchJson(MODELS_API_URL);
            const ids = (payload.data || []).map((item) => item.id).filter(Boolean);
            state.modelsOnline = ids.length > 0;
            state.modelAliases = ids;
        } catch (error) { state.modelsOnline = false; warn('Models fetch failed', error); }
    };

    const pollTools = async () => {
        try {
            const payload = await safeFetchJson(TOOLS_API_URL);
            state.toolsOnline = Array.isArray(payload) ? payload.length >= 0 : true;
        } catch (error) { state.toolsOnline = false; warn('Tools fetch failed', error); }
    };

    const pollIngestionStatus = async () => {
        try {
            const payload = await safeFetchJson(INGEST_API_URL);
            const files = Array.isArray(payload.files) ? payload.files : [];
            state.ingestFiles = files;
            state.ingestActive = files.filter((file) => file.is_live || file.status === 'processing' || file.status === 'cancelling').length;
            
            files.forEach((file) => {
                const previous = lastStatusMap.get(file.filename);
                const current = file.status;
                const visibleName = file.display_name || file.filename;
                if (previous !== current) {
                    if (current === 'processing' && previous !== 'processing') {
                        showToast(`⏳ Ingest: ${visibleName}`, 'loading', 7000);
                    } else if (current === 'ingested') {
                        showToast(`✅ Memory updated: ${visibleName}`, 'success', 9000);
                    } else if (current === 'failed') {
                        showToast(`❌ Ingest failed: ${visibleName}`, 'error', 12000);
                    }
                    lastStatusMap.set(file.filename, current);
                }
            });
        } catch (error) { state.ingestActive = 0; warn('Ingest poll failed'); }
    };

    const maybeShowColdStartHint = () => {
        if (window.localStorage.getItem(COLD_START_HINT_KEY)) return;
        window.localStorage.setItem(COLD_START_HINT_KEY, 'shown');
        showToast('⚠️ Wait ~15s for the first token if a GPU Tier is cold.', 'warning', 9000);
    };

    const sync = async () => {
        removeOldBrainNode();
        ensureStatusDock();

        await Promise.allSettled([pollModels(), pollTools(), pollIngestionStatus()]);

        state.lastSync = Date.now();
        renderStatusDock();
    };

    const observer = new MutationObserver(() => {
        removeOldBrainNode();
        ensureStatusDock();
    });

    const bootstrap = () => {
        log(`Loading Custom UX ${UX_VERSION}...`);
        removeOldBrainNode();
        ensureStatusDock();
        maybeShowColdStartHint();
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
