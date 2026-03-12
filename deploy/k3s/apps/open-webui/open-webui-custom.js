/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1.5.6 (MutationObserver & SPA Resilience)
 */

(function() {
    console.log('[Fluxibri] Loading Custom UX v1.5.6 (MutationObserver)...');

    const TOUR_KEY = 'fluxibri_tour_v2';
    const INGEST_API_URL = '/api/ingest/status';
    const VIDEO_URL = '/media/test_video.mp4';

    // 1. Sidebar Injection
    const injectSidebar = () => {
        if (document.getElementById('fluxibri-sidebar-brain')) return;
        
        const nav = document.querySelector('nav .flex-1.overflow-y-auto') || 
                    document.querySelector('aside nav') || 
                    document.querySelector('.sidebar-content') ||
                    document.querySelector('nav');

        if (nav) {
            const item = document.createElement('div');
            item.id = 'fluxibri-sidebar-brain';
            item.innerHTML = `
                <a href="https://cognee.fluxibri.lan" target="_blank" style="display:flex; gap:12px; padding:8px 12px; margin:4px 12px; border-radius:8px; background:rgba(59,130,246,0.1); border:1px solid rgba(59,130,246,0.3); text-decoration:none; color:inherit; transition: 0.2s;">
                    <span>🧠</span> <span style="font-weight:600;">The Brain (Graph)</span>
                </a>
            `;
            nav.appendChild(item);
            console.log('[Fluxibri] Sidebar injected.');
        }
    };

    // 2. Welcome Modal
    const showModal = () => {
        if (localStorage.getItem(TOUR_KEY) || document.querySelector('.fluxibri-modal-overlay')) return;
        const overlay = document.createElement('div');
        overlay.className = 'fluxibri-modal-overlay visible';
        overlay.innerHTML = `
            <div class="fluxibri-modal">
                <h2>Willkommen bei Fluxibri AI</h2>
                <div class="fluxibri-video-container">
                    <video id="fluxibri-welcome-video" src="${VIDEO_URL}" autoplay muted loop playsinline style="width: 100%; display: none;"></video>
                    <div id="fluxibri-video-status">🎥 Lade Medien...</div>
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
        };
        
        video.onerror = () => {
            status.innerHTML = '❌ Video konnte nicht geladen werden.';
        };

        document.getElementById('close-modal').onclick = () => {
            overlay.remove();
            localStorage.setItem(TOUR_KEY, 'true');
        };
    };

    // 3. Status Poller
    const activeToasts = new Map();
    const pollIngest = async () => {
        try {
            const res = await fetch(INGEST_API_URL);
            if (!res.ok) return;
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
                        showToast(`✅ <b>${shortName}</b> gespeichert!`, 'success', 6000);
                    }
                }
            });
        } catch (e) {}
    };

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

    // 4. Resilience Engine
    const observer = new MutationObserver((mutations) => {
        injectSidebar();
        showModal();
    });

    observer.observe(document.body, { childList: true, subtree: true });

    // Initial trigger
    injectSidebar();
    showModal();
    setInterval(pollIngest, 3000);
    console.log('[Fluxibri] Resilience Engine active.');
})();
