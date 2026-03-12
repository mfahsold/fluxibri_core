/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1.5.5 (Selector & Proxy Fix)
 * Features:
 *   - Welcome modal + interactive tour (Robust selector fix)
 *   - Document processing toast notifications (polling same-origin /api/ingest)
 *   - Sidebar Knowledge Graph link
 *   - Console noise suppression
 */

(function() {
    const originalWarn = console.warn;
    console.warn = (...args) => {
        if (args.some(arg => typeof arg === 'string' && arg.toLowerCase().includes('tiptap warn'))) return;
        originalWarn.apply(console, args);
    };
    
    console.log('[Fluxibri] Loading Custom UX v1.5.5 (Selector Fix)...');

    const TOUR_KEY = 'fluxibri_tour_v2';
    const INGEST_API_URL = '/api/ingest/status';
    const VIDEO_URL = '/media/test_video.mp4';

    console.debug('[Fluxibri] App Origin:', window.location.origin);
    console.debug('[Fluxibri] Ingest Endpoint:', INGEST_API_URL);
    console.debug('[Fluxibri] Video Endpoint:', VIDEO_URL);

    const showToast = (message, type = 'info', duration = 5000) => {
        let container = document.getElementById('fluxibri-toasts');
        if (!container) {
            container = document.createElement('div');
            container.id = 'fluxibri-toasts';
            document.body.appendChild(container);
        }
        const toast = document.createElement('div');
        toast.className = `fluxibri-toast fluxibri-toast-${type}`;
        const icons = { info: 'ℹ️', success: '✅', warning: '⚠️', loading: '⏳' };
        toast.innerHTML = `<span class="fluxibri-toast-icon">${icons[type] || 'ℹ️'}</span><span class="fluxibri-toast-text">${message}</span>`;
        container.appendChild(toast);
        setTimeout(() => toast.classList.add('visible'), 50);
        if (duration > 0) {
            setTimeout(() => {
                toast.classList.remove('visible');
                setTimeout(() => toast.remove(), 400);
            }, duration);
        }
        return toast;
    };

    const activeToasts = new Map();
    const pollIngest = async () => {
        try {
            const res = await fetch(INGEST_API_URL);
            if (!res.ok) {
                console.error(`[Fluxibri] Poller failed with status: ${res.status}`);
                return;
            }
            const data = await res.json();
            if (!data.files) return;

            data.files.forEach(file => {
                const { filename, display_name, status, percentage } = file;
                const activeName = display_name || filename;
                const shortName = activeName.length > 25 ? activeName.substring(0, 22) + '...' : activeName;
                
                if (status === 'processing' || status === 'cognifying') {
                    let toast = activeToasts.get(filename);
                    const msg = `Verarbeite <b>${shortName}</b> (${percentage}%)`;
                    if (!toast) {
                        toast = showToast(msg, 'loading', 0);
                        activeToasts.set(filename, toast);
                    } else {
                        const span = toast.querySelector('.fluxibri-toast-text');
                        if (span) span.innerHTML = msg;
                    }
                } else if (status === 'ingested') {
                    if (activeToasts.has(filename)) {
                        activeToasts.get(filename).remove();
                        activeToasts.delete(filename);
                        showToast(`✅ <b>${shortName}</b> im Gedächtnis gespeichert!`, 'success', 6000);
                    }
                }
            });
        } catch (e) { console.debug('[Fluxibri] Poller network error', e); }
    };

    const injectSidebar = () => {
        if (document.getElementById('fluxibri-sidebar-brain')) return;
        // Try multiple selectors for the navigation container
        const nav = document.querySelector('nav .flex-1.overflow-y-auto') || 
                    document.querySelector('aside nav') || 
                    document.querySelector('.sidebar-content') ||
                    document.querySelector('nav');
        if (nav) {
            const item = document.createElement('div');
            item.id = 'fluxibri-sidebar-brain';
            item.innerHTML = `
                <a href="https://cognee.fluxibri.lan" target="_blank" style="display:flex; gap:12px; padding:8px 12px; margin:4px 12px; border-radius:8px; background:rgba(59,130,246,0.1); border:1px solid rgba(59,130,246,0.3); text-decoration:none; color:inherit;">
                    <span>🧠</span> <span style="font-weight:600;">The Brain (Graph)</span>
                </a>
            `;
            nav.appendChild(item);
        }
    };

    const showModal = () => {
        if (localStorage.getItem(TOUR_KEY)) return;
        const overlay = document.createElement('div');
        overlay.className = 'fluxibri-modal-overlay visible';
        overlay.innerHTML = `
            <div class="fluxibri-modal">
                <h2>Willkommen bei Fluxibri AI</h2>
                <div class="fluxibri-video-container" style="margin: 20px 0; border-radius: 12px; overflow: hidden; background: #000; min-height: 200px; display: flex; align-items: center; justify-content: center;">
                    <video id="fluxibri-welcome-video" src="${VIDEO_URL}" autoplay muted loop playsinline style="width: 100%; display: none;"></video>
                    <div id="fluxibri-video-status" style="color: #666; font-size: 12px;">🎥 Lade Medien...</div>
                </div>
                <p>Dein Gedächtnis (Cognee) ist bereit. Alle Dokumente werden automatisch vernetzt.</p>
                <div style="display:flex; gap:12px; justify-content:center; margin-top: 20px;">
                   <button class="fluxibri-btn fluxibri-btn-primary" id="close-modal">Tour Starten</button>
                </div>
            </div>
        `;
        document.body.appendChild(overlay);
        
        const video = document.getElementById('fluxibri-welcome-video');
        const status = document.getElementById('fluxibri-video-status');
        
        video.oncanplay = () => {
            video.style.display = 'block';
            status.style.display = 'none';
            console.log('[Fluxibri] Video loaded successfully');
        };
        
        video.onerror = (e) => {
            console.error('[Fluxibri] Video load error:', e);
            status.innerHTML = '❌ Video konnte nicht geladen werden.';
        };

        document.getElementById('close-modal').onclick = () => {
            overlay.remove();
            localStorage.setItem(TOUR_KEY, 'true');
        };
    };

    const init = () => {
        if (document.getElementById('fluxibri-sidebar-brain')) return;
        injectSidebar();
        showModal();
        setInterval(pollIngest, 3000);
        console.log('[Fluxibri] Initialization complete.');
    };

    if (document.readyState === 'complete') init();
    else window.addEventListener('load', init);
    
    // SPA fallback
    setTimeout(init, 3000);
})();
