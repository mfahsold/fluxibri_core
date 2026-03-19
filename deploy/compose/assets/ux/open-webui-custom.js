/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1.8.2 (user-scoped knowledge dashboard)
 * Features:
 *   - Welcome modal + interactive tour (first-time users)
 *   - Document processing toast notifications (file upload feedback)
 *   - Dev-mode tour reset via ?reset_tour=1 URL param
 *   - Improved identity error handling
 *   - Failed task dashboard link
 */

(function() {
    // Clear all noisy upstream Open WebUI warnings aggressively during initial load
    let clearLoops = 0;
    const clearWarningIntervalId = setInterval(() => {
        console.clear();
        clearLoops++;
        if (clearLoops > 20) clearInterval(clearWarningIntervalId);
    }, 100);
    console.log('[Fluxibri] Console cleared. Loading Custom UX v1.8.2...');

    const TOUR_KEY = 'fluxibri_tour_v2'; // Bump version for changes

    // =========================================================
    // ROBUST LOGGING SYSTEM
    // =========================================================
    const FluxibriLogger = {
        level: 'DEBUG',
        log: (level, ...args) => {
            const colors = { DEBUG: '#7f8c8d', INFO: '#3498db', WARN: '#f39c12', ERROR: '#e74c3c' };
            console.log(
                `%c[Fluxibri ${level}]`, 
                `color: white; background: ${colors[level] || 'grey'}; padding: 2px 5px; border-radius: 3px; font-weight: bold;`,
                ...args
            );
        },
        debug: (...args) => FluxibriLogger.log('DEBUG', ...args),
        info:  (...args) => FluxibriLogger.log('INFO', ...args),
        warn:  (...args) => FluxibriLogger.log('WARN', ...args),
        error: (...args) => FluxibriLogger.log('ERROR', ...args),
        
        // Logic check helper
        audit: () => {
            FluxibriLogger.info("Starting Logic Sanity Check...");
            FluxibriLogger.debug("Current Status:", {
                url: window.location.href,
                pathname: window.location.pathname,
                hash: window.location.hash,
                tour_v2_completed: localStorage.getItem(TOUR_KEY),
                screen_size: `${window.innerWidth}x${window.innerHeight}`,
                sidebar_visible: !!document.querySelector('aside, nav, #sidebar')
            });
        }
    };

    const logDebug = FluxibriLogger.debug;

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

    const cancelIngestion = async (filename) => {
        const host = window.location.hostname || 'localhost';
        logDebug(`🛑 Requesting cancellation for: ${filename}`);
        
        // Immediate UI feedback
        const toast = activeToasts.get(filename);
        let cancelLink = null;
        if (toast) {
            cancelLink = toast.querySelector('.fluxibri-cancel-link');
            if (cancelLink) {
                cancelLink.innerHTML = '<span class="loading-spinner"></span> Breche ab...';
                cancelLink.style.opacity = '0.5';
                cancelLink.style.pointerEvents = 'none';
            }
        }

        const controller = new AbortController();
        const timeoutId = setTimeout(() => controller.abort(), 8000);

        try {
            const res = await fetch(`http://${host}:8090/api/ingest/cancel/${encodeURIComponent(filename)}`, {
                method: 'POST',
                signal: controller.signal
            });
            clearTimeout(timeoutId);

            if (res.ok) {
                logDebug(`Cancellation signaled for ${filename}`);
            } else {
                const errorText = await res.text();
                throw new Error(errorText || `Server returned ${res.status}`);
            }
        } catch (err) {
            clearTimeout(timeoutId);
            logDebug("Cancellation error", err);
            
            // Revert UI on error
            if (cancelLink) {
                cancelLink.innerHTML = 'Abbrechen';
                cancelLink.style.opacity = '1';
                cancelLink.style.pointerEvents = 'auto';
            }

            if (err.name === 'AbortError') {
                showToast(`Abbruch-Timeout: Der Server antwortet nicht rechtzeitig.`, 'warning');
            } else {
                showToast(`Fehler beim Abbruch: ${err.message}`, 'warning');
            }
        }
    };

    // =========================================================
    // BACKGROUND INGEST POLLER (Replaces brittle DOM Observer)
    // =========================================================
    const activeToasts = new Map(); // filename -> toastElement
    const completedFiles = new Set(); // remember completed to avoid duplicate success toasts
    let isFirstPoll = true;
    let lastFailedCount = 0;
    let identityErrorCount = 0;
    let currentUserId = null;

    const brainGraphUrl = () => {
        const host = window.location.hostname || 'localhost';
        const userId = currentUserId ? encodeURIComponent(String(currentUserId)) : 'anonymous';
        return `http://${host}:8002/graphs/${userId}`;
    };

    // Poll identity API for error handling
    const pollIdentity = async () => {
        try {
            const res = await fetch(`/api/v1/auths/`, {
                credentials: 'include'
            });
            if (!res.ok && res.status === 400) {
                identityErrorCount++;
                if (identityErrorCount === 1) {
                    FluxibriLogger.warn('Identity API returned 400 - possible session issue');
                }
                return false;
            }
            const payload = await res.json().catch(() => null);
            const data = payload?.data || payload || {};
            if (data && (data.id || data.user_id)) {
                currentUserId = String(data.id || data.user_id);
                const liveBrainLink = document.querySelector('#fluxibri-sidebar-brain a');
                if (liveBrainLink) {
                    liveBrainLink.href = brainGraphUrl();
                }
            }
            identityErrorCount = 0;
            return true;
        } catch (err) {
            FluxibriLogger.debug('Identity poll error:', err);
            return false;
        }
    };

    const pollIngestAPI = async () => {
        try {
            const host = window.location.hostname || 'localhost';
            const res = await fetch(`http://${host}:8090/api/ingest/status`);
            if (!res.ok) return;
            const data = await res.json();
            
            if (!data.files) return;

            // Check for failed tasks and show notification
            const failedCount = data.files.filter(f => f.status === 'failed').length;
            if (failedCount > 0 && failedCount !== lastFailedCount) {
                lastFailedCount = failedCount;
                FluxibriLogger.warn(`Detected ${failedCount} failed ingestion tasks`);
                // Only show toast once per new failure count
                if (failedCount > 0) {
                    showToast(`⚠️ ${failedCount} fehlgeschlagene Aufgaben. <a href="/workspace/knowledge" style="color:#60a5fa;text-decoration:underline;">Bibliothek anzeigen</a>`, 'warning', 10000);
                }
            }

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
                
                if (status === 'processing' || status === 'cancelling') {
                    if (completedFiles.has(filename)) return;
                    
                    let toast = activeToasts.get(filename);
                    const stageMap = {
                        'init': 'Initialisieren',
                        'parsing': 'Text extrahieren (OCR)',
                        'ingesting': 'In Wissens-Speicher laden',
                        'cognifying': 'Zusammenhänge analysieren (Graph)'
                    };
                    const isCancelling = status === 'cancelling';
                    const stage = isCancelling ? '<span style="color:#ffb3b3;">Abbruch läuft...</span>' : (stageMap[details?.stage] || details?.stage || 'Verarbeiten');
                    const history = file.history || [];
                    const latestEntry = history.length > 0 ? history[history.length - 1] : null;
                    const latestLog = latestEntry ? latestEntry.message : null;
                    const latestSnippet = latestEntry ? latestEntry.snippet : null;
                    
                    const msg = `Verarbeite <b>${shortName}</b><br>
                                 <div style="width:100%;max-width:250px;background:rgba(255,255,255,0.1);height:6px;margin-top:8px;border-radius:3px;overflow:hidden;">
                                     <div style="width:${percentage}%;background:${isCancelling ? '#ffb3b3' : '#4ade80'};height:100%;border-radius:3px;transition:width 0.5s;box-shadow:0 0 10px ${isCancelling ? 'rgba(255,179,179,0.5)' : 'rgba(74,222,128,0.5)'};"></div>
                                 </div>
                                 <div style="display:flex;justify-content:space-between;margin-top:4px;flex-direction:column;gap:2px;">
                                     <div style="display:flex;justify-content:space-between;width:100%;">
                                         <small style="opacity:0.8;font-weight:600;">${stage}</small>
                                         <small style="opacity:0.6">${percentage}%</small>
                                     </div>
                                     ${latestLog ? `<small style="font-size:10px;opacity:0.6;font-style:italic;line-height:1.2;">↳ ${latestLog}</small>` : ''}
                                     ${latestSnippet ? `<div style="font-size:9px;opacity:0.45;background:rgba(0,0,0,0.2);padding:4px;border-radius:4px;margin-top:4px;font-family:monospace;white-space:pre-wrap;border-left:2px solid ${isCancelling ? '#ffb3b3' : '#4ade80'};">"${latestSnippet}"</div>` : ''}
                                     <div style="margin-top:4px; text-align:right;">
                                         ${isCancelling ? '' : `<a href="#" class="fluxibri-cancel-link" data-filename="${filename}" style="font-size:10px; color:#ffb3b3; text-decoration:underline;">Abbrechen</a>`}
                                     </div>
                                 </div>`;
                    
                    if (!toast) {
                        toast = showToast(msg, 'loading', 0);
                        activeToasts.set(filename, toast);
                        
                        // Add click listener for cancellation
                        toast.addEventListener('click', (e) => {
                            if (e.target.classList.contains('fluxibri-cancel-link')) {
                                e.preventDefault();
                                cancelIngestion(e.target.dataset.filename);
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
                            if (error && error.includes('Abgebrochen')) {
                                showToast(`🟡 Vorgang für <b>${shortName}</b> abgebrochen.`, 'info', 5000);
                            } else {
                                showToast(`❌ Fehler bei <b>${shortName}</b>:<br>${error}`, 'warning', 8000);
                            }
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
            <div class="fluxibri-cognee-badge">Fluxibri v1.8.0</div>
            <h2>Willkommen bei Fluxibri AI</h2>
            <p>Dein Gedächtnis ist bereit. Was möchtest du heute entdecken?</p>
            <div class="fluxibri-cognee-card">
                <div class="fluxibri-cognee-header">
                    <span class="fluxibri-cognee-icon">🧠</span>
                    <div class="fluxibri-cognee-title-group">
                        <h4>Eternal Memory (Cognee)</h4>
                        <div class="fluxibri-cognee-status">Einsatzbereit</div>
                    </div>
                </div>
                <p>Alle hochgeladenen Dokumente wurden analysiert und in deinem Knowledge Graph vernetzt.</p>
                <div class="fluxibri-cognee-actions">
                    <button class="fluxibri-btn fluxibri-btn-secondary" id="fluxibri-view-library" style="flex:1">📚 Bibliothek</button>
                    <button class="fluxibri-btn fluxibri-btn-secondary" id="fluxibri-view-graph" style="flex:1">🕸️ Graph-Ansicht</button>
                </div>
            </div>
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
        document.getElementById('fluxibri-view-library').addEventListener('click', () => {
            closeModal(overlay);
            // v0.8.9 SPA routing fallback
            window.location.href = '/workspace/knowledge';
            setTimeout(() => {
                if (window.location.pathname !== '/workspace/knowledge') {
                    window.location.hash = '#/workspace/knowledge';
                }
            }, 100);
        });
        document.getElementById('fluxibri-view-graph').addEventListener('click', () => {
             window.open(brainGraphUrl(), '_blank');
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
        link.href = '/static/fluxibri/open-webui-custom.css?v=1.8.0';
        document.head.appendChild(link);
        logDebug("Injected custom CSS link");
    };

    const injectSidebarBrainLink = () => {
        if (document.getElementById('fluxibri-sidebar-brain')) return;

        const tryInject = () => {
            if (document.getElementById('fluxibri-sidebar-brain')) return true;
            
            // Refined Selectors for Open WebUI v0.8.9 Sidebar
            // We favor containers that are part of the sidebar (aside/nav/sidebar)
            const sideContainers = [
                'nav .flex-1.overflow-y-auto',
                'aside nav',
                '#sidebar nav',
                '.flex-col.h-full.pb-4',
                'div[role="navigation"]'
            ];

            let navArea = null;
            for (const selector of sideContainers) {
                const found = document.querySelector(selector);
                if (found) {
                    // CRITICAL: Verify this is NOT the top-center chat container
                    // The chat header often has 'mx-2' and 'justify-center'
                    const isHeader = found.closest('.top-0') || found.closest('.justify-center') || found.classList.contains('justify-center');
                    if (!isHeader) {
                        navArea = found;
                        FluxibriLogger.debug(`Found suitable sidebar container with selector: "${selector}"`);
                        break;
                    }
                }
            }

            if (navArea) {
                const listContainer = navArea.querySelector('ul') || navArea;
                
                const brainLink = document.createElement(listContainer.tagName === 'UL' ? 'li' : 'div');
                brainLink.id = 'fluxibri-sidebar-brain';
                brainLink.className = 'fluxibri-sidebar-item'; 
                
                brainLink.innerHTML = `
                    <a href="${brainGraphUrl()}" target="_blank" class="flex gap-3 px-3 py-2 rounded-lg text-gray-700 dark:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-800 transition shadow-sm" style="margin: 4px 12px; border: 1px solid rgba(59,130,246,0.3); background: rgba(59,130,246,0.08); text-decoration: none !important;">
                        <span class="flex-shrink-0 text-lg">🧠</span>
                        <span class="flex-grow truncate font-semibold" style="font-size: 13px;">The Brain (Graph)</span>
                    </a>
                `;
                
                listContainer.appendChild(brainLink);
                FluxibriLogger.info("Sidebar Brain Link Injected Successfully into:", navArea.tagName);
                return true;
            }
            return false;
        };

        if (!tryInject()) {
            const observer = new MutationObserver((mutations, obs) => {
                if (tryInject()) obs.disconnect();
            });
            observer.observe(document.body, { childList: true, subtree: true });
            setTimeout(() => observer.disconnect(), 20000);
        }
    };

    let isUxInitialized = false;
    const initializeUX = () => {
        if (isUxInitialized) return;
        if (!isLoggedIn()) { 
            FluxibriLogger.debug("Not logged in, waiting...");
            setTimeout(initializeUX, 1500); 
            return; 
        }
        
        isUxInitialized = true;
        FluxibriLogger.info("Fluxibri UX Initializing...");
        FluxibriLogger.audit();
        
        injectCustomCSS();
        injectSidebarBrainLink();
        
        setInterval(pollIngestAPI, 2000);
        pollIngestAPI();
        
        if (!localStorage.getItem(TOUR_KEY)) {
            showWelcomeModal();
        }
    };

    window.addEventListener('load', () => setTimeout(initializeUX, 2500));
    setTimeout(initializeUX, 4000); // SPA fallback

})();
