/**
 * Fluxibri Open WebUI Custom UX Payload
 * Version: v1
 * Features:
 *   - Welcome modal + interactive tour (first-time users)
 *   - Document processing toast notifications (file upload feedback)
 *   - Dev-mode tour reset via ?reset_tour=1 URL param
 */

(function() {
    const TOUR_KEY = 'fluxibri_tour_v1';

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
        toast.innerHTML = `<span class="fluxibri-toast-icon">${icons[type] || 'ℹ️'}</span><span>${message}</span>`;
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

    // =========================================================
    // FILE PROCESSING NOTIFICATION
    // Intercepts OWU file uploads to give visual feedback
    // =========================================================
    const watchFileUploads = () => {
        // Watch for file attachment chips appearing in the input area
        const observer = new MutationObserver((mutations) => {
            for (const mutation of mutations) {
                for (const node of mutation.addedNodes) {
                    if (!(node instanceof HTMLElement)) continue;

                    // OWU shows a file chip with a spinner while processing
                    const spinner = node.querySelector && node.querySelector('svg.animate-spin, [class*="animate-spin"]');
                    const fileChip = node.querySelector && (node.querySelector('[class*="file"]') || node.matches?.('[class*="file"]'));

                    if (spinner || (fileChip && node.textContent?.match(/\.(pdf|docx?|txt|csv|md)/i))) {
                        const toast = showToast('Dokument wird verarbeitet... ⏳', 'loading', 0);
                        toast.setAttribute('data-processing', 'true');

                        // Watch for the spinner to disappear (processing done)
                        const doneObserver = new MutationObserver(() => {
                            const stillSpinning = node.querySelector('svg.animate-spin, [class*="animate-spin"]');
                            if (!stillSpinning) {
                                doneObserver.disconnect();
                                toast.classList.remove('visible');
                                setTimeout(() => {
                                    toast.remove();
                                    showToast('✅ Dokument bereit — stelle jetzt deine Fragen!', 'success', 5000);
                                }, 300);
                            }
                        });
                        doneObserver.observe(node, { childList: true, subtree: true, attributes: true });
                    }
                }
            }
        });

        // Watch the whole document for file chips
        observer.observe(document.body, { childList: true, subtree: true });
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
        const overlay = document.createElement('div');
        overlay.className = 'fluxibri-modal-overlay';
        const modal = document.createElement('div');
        modal.className = 'fluxibri-modal';

        const videoUrl = 'http://localhost:8085/test_video.mp4';

        modal.innerHTML = `
            <h2>Willkommen bei Fluxibri AI</h2>
            <p>Dein sicherer, lokaler KI-Assistent mit privatem RAG und Web-Suche.</p>
            <div class="fluxibri-video-container">
                <video src="${videoUrl}" controls autoplay muted loop playsinline></video>
            </div>
            <div class="fluxibri-button-row">
                <button class="fluxibri-btn fluxibri-btn-secondary" id="fluxibri-skip-tour">Überspringen</button>
                <button class="fluxibri-btn fluxibri-btn-primary" id="fluxibri-start-tour">Tour Starten</button>
            </div>
        `;

        overlay.appendChild(modal);
        document.body.appendChild(overlay);
        setTimeout(() => overlay.classList.add('visible'), 50);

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
    };

    // =========================================================
    // INTERACTIVE TOUR
    // =========================================================
    const tourSteps = [
        {
            selector: 'textarea',
            title: 'Hier spricht die KI',
            text: 'Tippe deine Frage hier ein. Ich kann das Internet durchsuchen und Dokumente analysieren.',
            position: 'top'
        },
        {
            selector: 'div.flex.items-center.justify-between.w-full.px-2.py-2, header',
            title: 'KI-Modell Wählen',
            text: 'Über dieses Menü kannst du zwischen schnellen lokalen (Eco) Modellen oder hochkomplexen Modellen wechseln.',
            position: 'bottom'
        },
        {
            selector: 'div.flex.flex-col.h-full.w-64, nav, aside',
            title: 'Dein Gedächtnis',
            text: 'Fluxibri merkt sich wichtige Informationen (Cognee). Hier findest du deine Chats und hochgeladenen Dokumente.',
            position: 'right'
        }
    ];

    let currentStep = 0;
    let tourHole = null;
    let tooltip = null;

    const startInteractiveTour = () => {
        tourHole = document.createElement('div');
        tourHole.className = 'fluxibri-tour-hole';
        document.body.appendChild(tourHole);
        tooltip = document.createElement('div');
        tooltip.className = 'fluxibri-tooltip';
        document.body.appendChild(tooltip);
        setTimeout(() => renderStep(0), 100);
    };

    const renderStep = (stepIndex) => {
        if (stepIndex >= tourSteps.length) { endTour(); return; }
        const step = tourSteps[stepIndex];
        let targetElement = null;
        for (const s of step.selector.split(',').map(s => s.trim())) {
            targetElement = document.querySelector(s);
            if (targetElement) break;
        }
        if (!targetElement) { renderStep(stepIndex + 1); return; }

        currentStep = stepIndex;
        const rect = targetElement.getBoundingClientRect();
        const padding = 8;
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
        document.getElementById('fluxibri-tour-next').addEventListener('click', () => renderStep(currentStep + 1));
        setTimeout(() => tooltip.classList.add('visible'), 50);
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
    const initializeUX = () => {
        if (!isLoggedIn()) { setTimeout(initializeUX, 1500); return; }
        watchFileUploads(); // always active — file upload toasts for all users
        if (!localStorage.getItem(TOUR_KEY)) {
            console.log('[Fluxibri] First-time user detected, showing welcome modal (v1)');
            showWelcomeModal();
        }
    };

    window.addEventListener('load', () => setTimeout(initializeUX, 2500));
    setTimeout(initializeUX, 4000); // SPA fallback

})();
