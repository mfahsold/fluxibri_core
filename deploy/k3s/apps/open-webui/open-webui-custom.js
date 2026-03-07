/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1.4 (SOTA 2026 Reactive UX)
 * Features:
 *   - Welcome modal + interactive tour (first-time users)
 *   - Document processing toast notifications (file upload feedback)
 *   - Dev-mode tour reset via ?reset_tour=1 URL param
 */

(function() {
    // Clear all noisy upstream Open WebUI warnings aggressively during initial load
    let clearLoops = 0;
    const clearWarningIntervalId = setInterval(() => {
        console.clear();
        clearLoops++;
        if (clearLoops > 20) clearInterval(clearWarningIntervalId);
    }, 100);
    console.log('[Fluxibri] Console cleared. Loading Custom UX v1.4...');

    const TOUR_KEY = 'fluxibri_tour_v1';

    const DEBUG = true;
    const logDebug = (...args) => {
        if (DEBUG) console.log('[Fluxibri UX Debug]', ...args);
    };

    // Silence Tiptap warnings (upstream noise in Open WebUI)
    const originalWarn = console.warn;
    console.warn = (...args) => {
        if (args.some(arg => typeof arg === 'string' && arg.toLowerCase().includes('tiptap warn'))) return;
        originalWarn.apply(console, args);
    };

    // Dev-mode: allow resetting the tour via URL query param
    if (new URLSearchParams(window.location.search).get('reset_tour') === '1') {
        localStorage.removeItem(TOUR_KEY);
        localStorage.removeItem('fluxibri_tour_completed');
        console.log('[Fluxibri] Tour reset. Reload without ?reset_tour=1');
    }
    // Always clear old legacy key
    localStorage.removeItem('fluxibri_tour_completed');

    // =========================================================
    // TOAST NOTIFICATION SYSTEM
    // =========================================================
    const createToastContainer = () => {
        if (document.getElementById('fluxibri-toasts')) return;
        const container = document.createElement('div');
        container.id = 'fluxibri-toasts';
        document.body.appendChild(container);
    };

    const showToast = (message, type = 'info', duration = 5000) => {
        createToastContainer();
        const toast = document.createElement('div');
        toast.className = `fluxibri-toast fluxibri-toast-${type}`;
        const icons = { info: 'ℹ️', success: '✅', warning: '⚠️', loading: '⏳' };
        toast.innerHTML = `<span class="fluxibri-toast-icon">${icons[type] || 'ℹ️'}</span><span class="fluxibri-toast-text">${message}</span>`;
        document.getElementById('fluxibri-toasts').appendChild(toast);
        setTimeout(() => toast.classList.add('visible'), 50);
        if (duration > 0) {
            setTimeout(() => {
                toast.classList.remove('visible');
                setTimeout(() => toast.remove(), 400);
            }, duration);
        }
        return toast;
    };

    const API_BASE_URL = `http://${window.location.hostname || 'localhost'}:8090/api/ingest`;

    async function cancelIngestion(filename) {
        logDebug("Requesting cancellation for: " + filename);
        try {
            const response = await fetch(`${API_BASE_URL}/cancel/${encodeURIComponent(filename)}`, {
                method: 'POST'
            });
            if (response.ok) {
                logDebug("Cancellation request successful");
                // The polling loop will eventually catch the 'cancelling' or 'failed' status
                return true;
            } else {
                const err = await response.text();
                console.error("[Fluxibri] Cancellation failed:", err);
                alert("Abbruch fehlgeschlagen (Server-Fehler). Bitte versuche es erneut.");
                return false;
            }
        } catch (e) {
            console.error("[Fluxibri] Network error during cancellation:", e);
            alert("Netzwerkfehler beim Abbruch. Bitte prüfe deine Verbindung.");
            return false;
        }
    }

    // =========================================================
    // BACKGROUND INGEST POLLER (Replaces brittle DOM Observer)
    // =========================================================
    const activeToasts = new Map(); // filename -> toastElement
    const completedFiles = new Set(); // remember completed to avoid duplicate success toasts
    let isFirstPoll = true;

    const pollIngestAPI = async () => {
        try {
            const host = window.location.hostname || 'localhost';
            const res = await fetch(`http://${host}:8090/api/ingest/status`);
            if (!res.ok) return;
            const data = await res.json();
            
            if (!data.files) return;

            if (isFirstPoll) {
                // Keep track of things already completed so we don't spam toasts on page reload
                data.files.forEach(f => {
                    if (f.status === 'ingested' || f.status === 'failed') {
                        completedFiles.add(f.filename);
                    }
                });
                isFirstPoll = false;
            }

            data.files.forEach(file => {
                const { filename, display_name, status, percentage, details, error } = file;
                const activeName = display_name || filename;
                const shortName = activeName.length > 25 ? activeName.substring(0, 22) + '...' : activeName;
                
                if (status === 'processing') {
                    if (completedFiles.has(filename)) return;
                    
                    let toast = activeToasts.get(filename);
                    const stageMap = {
                        'init': 'Initialisieren',
                        'parsing': 'Text extrahieren (OCR)',
                        'ingesting': 'In Wissens-Speicher laden',
                        'cognifying': 'Zusammenhänge analysieren (Graph)'
                    };
                    const stage = stageMap[details?.stage] || details?.stage || 'Verarbeiten';
                    const history = file.history || [];
                    const latestEntry = history.length > 0 ? history[history.length - 1] : null;
                    const latestLog = latestEntry ? latestEntry.message : null;
                    const latestSnippet = latestEntry ? latestEntry.snippet : null;
                    
                    const msg = `Verarbeite <b>${shortName}</b><br>
                                 <div style="width:100%;max-width:250px;background:rgba(255,255,255,0.1);height:6px;margin-top:8px;border-radius:3px;overflow:hidden;">
                                     <div style="width:${percentage}%;background:#4ade80;height:100%;border-radius:3px;transition:width 0.5s;box-shadow:0 0 10px rgba(74,222,128,0.5);"></div>
                                 </div>
                                 <div style="display:flex;justify-content:space-between;margin-top:4px;flex-direction:column;gap:2px;">
                                     <div style="display:flex;justify-content:space-between;width:100%;">
                                         <small style="opacity:0.8;font-weight:600;">${stage}</small>
                                         <small style="opacity:0.6">${percentage}%</small>
                                     </div>
                                     ${latestLog ? `<small style="font-size:10px;opacity:0.6;font-style:italic;line-height:1.2;">↳ ${latestLog}</small>` : ''}
                                     ${latestSnippet ? `<div style="font-size:9px;opacity:0.45;background:rgba(0,0,0,0.2);padding:4px;border-radius:4px;margin-top:4px;font-family:monospace;white-space:pre-wrap;border-left:2px solid #4ade80;">"${latestSnippet}"</div>` : ''}
                                     <div style="margin-top:4px; text-align:right;">
                                         <a href="#" class="fluxibri-cancel-link" data-filename="${filename}" style="font-size:10px; color:#ffb3b3; text-decoration:underline; transition: opacity 0.3s;">Abbrechen</a>
                                     </div>
                                 </div>`;
                    
                    if (!toast) {
                        toast = showToast(msg, 'loading', 0);
                        activeToasts.set(filename, toast);
                        
                        // Add click listener for cancellation
                        toast.addEventListener('click', (e) => {
                            if (e.target.classList.contains('fluxibri-cancel-link')) {
                                e.preventDefault();
                                const filename = e.target.getAttribute('data-filename');
                                const originalText = e.target.innerText;
                                
                                // Immediate Visual Feedback
                                e.target.style.opacity = '0.5';
                                e.target.style.pointerEvents = 'none';
                                e.target.innerHTML = '<span class="loading-spinner"></span> Breche ab...';
                                
                                cancelIngestion(filename).then(success => {
                                    if (!success) {
                                        // Revert on failure
                                        e.target.style.opacity = '1';
                                        e.target.style.pointerEvents = 'auto';
                                        e.target.innerText = originalText;
                                    }
                                });
                            }
                        });
                    } else {
                        // Update existing toast text safely
                        const textSpan = toast.querySelector('.fluxibri-toast-text');
                        if (textSpan) textSpan.innerHTML = msg;
                    }
                } else if (status === 'ingested' || status === 'failed') {
                    if (activeToasts.has(filename)) {
                        const toast = activeToasts.get(filename);
                        toast.classList.remove('visible');
                        setTimeout(() => toast.remove(), 300);
                        activeToasts.delete(filename);
                        
                        if (status === 'ingested') {
                            showToast(`✅ <b>${shortName}</b> im Gedächtnis gespeichert!`, 'success', 6000);
                        } else {
                            showToast(`❌ Fehler bei <b>${shortName}</b>:<br>${error}`, 'warning', 8000);
                        }
                    }
                    completedFiles.add(filename);
                }
            });
        } catch (err) {
            logDebug("Poller error", err);
        }
    };

    // =========================================================
    // WELCOME MODAL
    // =========================================================
    const isLoggedIn = () => (
        document.querySelector('button[aria-label="User Menu"]') !== null ||
        document.querySelector('[data-username]') !== null ||
        (document.querySelector('nav') !== null &&
         document.querySelector('input[type="password"]') === null)
    );

    const showWelcomeModal = () => {
        logDebug("Showing welcome modal");
        console.log('[Fluxibri] 🎭 Triggering Welcome Modal...');
        const overlay = document.createElement('div');
        overlay.className = 'fluxibri-modal-overlay';
        const modal = document.createElement('div');
        modal.className = 'fluxibri-modal';

        const host = window.location.hostname || 'localhost';
        const fallbackUrl = `http://${host}:8085/test_video.mp4`;
        const staticUrl = window.FLUXIBRI_STATIC_URL;
        const videoUrl = (typeof staticUrl === 'string' && staticUrl.trim() !== '') ? staticUrl : fallbackUrl;

        modal.innerHTML = `
            <div class="fluxibri-cognee-badge">SOTA 2026 v1.4</div>
            <h2>Willkommen bei Fluxibri AI</h2>
            <p>Dein sicherer, lokaler KI-Assistent für intelligentes Wissensmanagement.<br>Privates RAG, Knowledge Graphs und Web-Suche in einer Hand.</p>
            <div class="fluxibri-video-container" id="fluxibri-video-wrapper">
                <video id="fluxibri-welcome-video" src="${videoUrl}" controls autoplay muted loop playsinline style="display:none"></video>
                <div id="fluxibri-video-placeholder" style="padding:60px; background:linear-gradient(135deg, #111 0%, #1a1a1a 100%); color:#666; font-size:14px; display:flex; align-items:center; justify-content:center; text-align:center;">
                    🎥 Fluxibri AI bereit.<br>Lerne dein neues Gedächtnis kennen.
                </div>
            </div>
            <div class="fluxibri-button-row">
                <button class="fluxibri-btn fluxibri-btn-secondary" id="fluxibri-skip-tour">Überspringen</button>
                <button class="fluxibri-btn fluxibri-btn-primary" id="fluxibri-start-tour">Tour Starten</button>
            </div>
        `;

        overlay.appendChild(modal);
        document.body.appendChild(overlay);
        setTimeout(() => overlay.classList.add('visible'), 50);

        const video = document.getElementById('fluxibri-welcome-video');
        video.oncanplay = () => {
            video.style.display = 'block';
            document.getElementById('fluxibri-video-placeholder').style.display = 'none';
        };
        video.onerror = (e) => {
             logDebug("Video load failed, showing placeholder", e);
             document.getElementById('fluxibri-video-placeholder').innerHTML = '🎥 Fluxibri AI bereit.<br>(Video-Vorschau nicht verfügbar)';
             video.removeAttribute('src'); // Prevent further console noise
             video.load();
        };

        document.getElementById('fluxibri-skip-tour').addEventListener('click', () => {
            closeModal(overlay);
            completeTour();
        });
        document.getElementById('fluxibri-start-tour').addEventListener('click', () => {
            closeModal(overlay);
            startInteractiveTour();
        });
    };

    const closeModal = (overlay) => {
        overlay.classList.remove('visible');
        setTimeout(() => overlay.remove(), 300);
    };

    const completeTour = () => {
        localStorage.setItem(TOUR_KEY, 'true');
        console.log('[Fluxibri] Tour v1 completed.');
        logDebug("Tour marked as completed in localStorage");
    };

    // =========================================================
    // INTERACTIVE TOUR
    // =========================================================
    const tourSteps = [
        {
            selector: '#chat-input',
            title: 'Hier spricht die KI',
            text: 'Tippe deine Frage hier ein. Ich kann das Internet durchsuchen und Dokumente analysieren.',
            position: 'top'
        },
        {
            selector: '#model-selector-0-button, #model-selector-button, header button:first-of-type',
            title: 'KI-Modell Wählen',
            text: 'Über dieses Menü kannst du zwischen schnellen lokalen (Eco) Modellen oder hochkomplexen Modellen wechseln.',
            position: 'bottom'
        },
        {
            selector: '#sidebar, nav, aside',
            title: 'Dein Gedächtnis',
            text: 'Fluxibri merkt sich wichtige Informationen (Cognee). Hier findest du deine Chats und hochgeladenen Dokumente.',
            position: 'right'
        },
        {
            selector: '#input-menu-button, button[aria-label="Upload Files"]', // Target the upload menu button
            title: 'Wissen hinzufügen',
            text: 'Lade Dokumente hier hoch. Sie werden automatisch analysiert und in dein Gedächtnis (Knowledge Graph) aufgenommen.',
            position: 'top'
        }
    ];

    let currentStep = 0;
    let tourHole = null;
    let tooltip = null;

    const startInteractiveTour = () => {
        logDebug("Starting interactive tour");
        console.log('[Fluxibri] 🎯 Starting interactive UX tour...');
        tourHole = document.createElement('div');
        tourHole.className = 'fluxibri-tour-hole';
        document.body.appendChild(tourHole);
        tooltip = document.createElement('div');
        tooltip.className = 'fluxibri-tooltip';
        document.body.appendChild(tooltip);
        setTimeout(() => renderStep(0), 100);
    };

    const renderStep = (stepIndex, retryCount = 0) => {
        if (stepIndex >= tourSteps.length) { 
            console.log('[Fluxibri] 🏁 Tour reached the end.');
            endTour(); 
            return; 
        }
        const step = tourSteps[stepIndex];
        console.log(`[Fluxibri] 📍 Rendering Tour Step ${stepIndex + 1}: ${step.title} (Attempt ${retryCount + 1})`);
        
        let targetElement = null;
        for (const s of step.selector.split(',').map(s => s.trim())) {
            targetElement = document.querySelector(s);
            if (targetElement) break;
        }

        if (!targetElement) { 
            if (retryCount < 5) { // Try for ~2.5 seconds
                setTimeout(() => renderStep(stepIndex, retryCount + 1), 500);
            } else {
                logDebug(`Selector not found for step ${stepIndex + 1}: ${step.selector}. Skipping.`);
                renderStep(stepIndex + 1); 
            }
            return; 
        }

        currentStep = stepIndex;
        const rect = targetElement.getBoundingClientRect();
        const padding = 12; // More padding for premium look
        tourHole.style.cssText = `left:${rect.left - padding}px;top:${rect.top - padding}px;width:${rect.width + padding * 2}px;height:${rect.height + padding * 2}px;`;

        tooltip.innerHTML = `
            <h3>${step.title}</h3>
            <p>${step.text}</p>
            <div class="fluxibri-tooltip-footer">
                <span class="fluxibri-tooltip-progress">${currentStep + 1} / ${tourSteps.length}</span>
                <button class="fluxibri-btn fluxibri-btn-primary" id="fluxibri-tour-next">
                    ${currentStep === tourSteps.length - 1 ? 'Fertig' : 'Weiter'}
                </button>
            </div>
        `;
        positionTooltip(rect, step.position);
        document.getElementById('fluxibri-tour-next').addEventListener('click', () => {
            tooltip.classList.remove('visible');
            setTimeout(() => renderStep(currentStep + 1), 300);
        });
        setTimeout(() => tooltip.classList.add('visible'), 100);
    };

    const positionTooltip = (rect, pos) => {
        const tr = tooltip.getBoundingClientRect();
        const m = 16;
        let top, left;
        switch (pos) {
            case 'top':    top = rect.top - tr.height - m; left = rect.left + rect.width / 2 - tr.width / 2; break;
            case 'bottom': top = rect.bottom + m;          left = rect.left + rect.width / 2 - tr.width / 2; break;
            case 'left':   top = rect.top + rect.height / 2 - tr.height / 2; left = rect.left - tr.width - m; break;
            case 'right':  top = rect.top + rect.height / 2 - tr.height / 2; left = rect.right + m; break;
        }
        tooltip.style.left = `${Math.max(10, Math.min(window.innerWidth - tr.width - 10, left))}px`;
        tooltip.style.top  = `${Math.max(10, Math.min(window.innerHeight - tr.height - 10, top))}px`;
    };

    const endTour = () => {
        if (tourHole) { tourHole.style.opacity = '0'; setTimeout(() => tourHole.remove(), 300); }
        if (tooltip)  { tooltip.classList.remove('visible'); setTimeout(() => tooltip.remove(), 300); }
        completeTour();
    };



    // =========================================================
    // INIT
    // =========================================================
    const injectCustomCSS = () => {
        if (document.getElementById('fluxibri-custom-css')) return;
        const link = document.createElement('link');
        link.id = 'fluxibri-custom-css';
        link.rel = 'stylesheet';
        link.type = 'text/css';
        link.href = '/static/custom.css?v=1.4';
        document.head.appendChild(link);
        logDebug("Injected custom CSS link");
    };

    let isUxInitialized = false;
    const initializeUX = () => {
        if (isUxInitialized) return;
        logDebug("initializeUX called. Logged in?", isLoggedIn());
        if (!isLoggedIn()) { setTimeout(initializeUX, 1500); return; }
        
        isUxInitialized = true;
        logDebug("User is logged in. Setting up UX watchers and loops.");
        
        injectCustomCSS();
        
        // Start background ingestion API polling
        setInterval(pollIngestAPI, 1500);
        pollIngestAPI();

        if (!localStorage.getItem(TOUR_KEY)) {
            console.log('[Fluxibri] First-time user detected, showing welcome modal (v1)');
            showWelcomeModal();
        }
    };

    window.addEventListener('load', () => setTimeout(initializeUX, 2500));
    setTimeout(initializeUX, 4000); // SPA fallback

})();
