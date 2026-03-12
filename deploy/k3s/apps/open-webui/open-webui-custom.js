/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1.5.9 (Real-Time Ingestion Feedback)
 */

(function() {
    console.log('[Fluxibri] Loading Custom UX v1.5.9...');

    const TOUR_KEY = 'fluxibri_tour_v2';
    const INGEST_API_URL = '/api/ingest/status';
    let lastStatusMap = new Map();

    // 1. Sidebar Injection
    const injectSidebar = () => {
        if (document.getElementById('fluxibri-sidebar-brain')) return;
        
        const nav = document.querySelector('nav .flex-1.overflow-y-auto') || 
                    document.querySelector('aside nav') || 
                    document.querySelector('.relative.flex.flex-col.h-full.w-full') ||
                    document.querySelector('nav');

        if (nav) {
            const item = document.createElement('div');
            item.id = 'fluxibri-sidebar-brain';
            item.className = 'px-3 py-2';
            item.innerHTML = `
                <a href="https://cognee.fluxibri.lan" target="_blank" class="flex items-center gap-3 px-3 py-2 rounded-lg bg-blue-500/10 border border-blue-500/30 hover:bg-blue-500/20 transition-all text-sm font-medium decoration-none text-inherit group relative overflow-hidden">
                    <div id="brain-glow" class="absolute inset-0 bg-blue-500/0 transition-all duration-1000"></div>
                    <span class="text-lg relative z-10">🧠</span>
                    <span class="relative z-10">The Brain (Graph)</span>
                    <div id="brain-spinner" class="hidden relative z-10 ml-auto mr-1">
                         <div class="animate-spin h-3 w-3 border-2 border-blue-500 border-t-transparent rounded-full"></div>
                    </div>
                </a>
            `;
            nav.prepend(item);
            console.log('[Fluxibri] Sidebar injected.');
        }
    };

    // 2. Notification Center
    const showToast = (message, type = 'info', duration = 5000) => {
        let container = document.getElementById('fluxibri-toasts');
        if (!container) {
            container = document.createElement('div');
            container.id = 'fluxibri-toasts';
            document.body.appendChild(container);
        }
        const toast = document.createElement('div');
        toast.className = `fluxibri-toast fluxibri-toast-${type}`;
        const icons = { info: 'ℹ️', success: '✅', warning: '⚠️', error: '❌', loading: '⏳' };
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

    const pollIngestionStatus = async () => {
        try {
            const response = await fetch(INGEST_API_URL);
            if (!response.ok) return;
            const data = await response.json();
            
            let isProcessing = false;
            
            data.files.forEach(file => {
                const prevStatus = lastStatusMap.get(file.filename);
                const currentStatus = file.status;
                
                if (file.is_live) isProcessing = true;

                // Status changes
                if (prevStatus !== currentStatus) {
                    if (currentStatus === 'processing' && prevStatus !== 'processing') {
                         showToast(`⏳ Ingest startet: ${file.filename}`, 'loading', 8000);
                    } else if (currentStatus === 'ingested') {
                         showToast(`✅ Cognee: ${file.filename} erfolgreich vernetzt!`, 'success', 10000);
                    } else if (currentStatus === 'failed') {
                         showToast(`❌ Fehler beim Ingest von ${file.filename}`, 'error', 15000);
                    }
                    lastStatusMap.set(file.filename, currentStatus);
                }
            });

            // Update Sidebar Brain Status
            const glow = document.getElementById('brain-glow');
            const spinner = document.getElementById('brain-spinner');
            if (glow && spinner) {
                if (isProcessing) {
                    glow.classList.add('bg-blue-500/20', 'animate-pulse');
                    spinner.classList.remove('hidden');
                } else {
                    glow.classList.remove('bg-blue-500/20', 'animate-pulse');
                    spinner.classList.add('hidden');
                }
            }

        } catch (e) {
            console.warn('[Fluxibri] Polling failed:', e);
        }
    };

    // 3. Resilience Engine (MutationObserver)
    const observer = new MutationObserver((mutations) => {
        injectSidebar();
    });

    observer.observe(document.body, { childList: true, subtree: true });

    // Initial trigger & Polling
    injectSidebar();
    setInterval(pollIngestionStatus, 8000); // Poll every 8 seconds
    console.log('[Fluxibri] Resilience Engine active.');
})();
