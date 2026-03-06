/**
 * Fluxibri Open WebUI Custom UX Payload
 * Injected automatically on page load to deliver Welcome Message + Interactive Tour.
 * Version: v1 — version-based localStorage key ensures re-display on updates.
 */

(function() {
    const TOUR_KEY = 'fluxibri_tour_v1';
    // Clear legacy boolean key from previous versions
    localStorage.removeItem('fluxibri_tour_completed');

    const isLoggedIn = () => {
        // OWU shows user avatar or nav when authenticated; login page has password input
        return (
            document.querySelector('button[aria-label="User Menu"]') !== null ||
            document.querySelector('[data-username]') !== null ||
            (document.querySelector('nav') !== null &&
             document.querySelector('input[type="password"]') === null)
        );
    };

    const initializeUX = () => {
        if (!isLoggedIn()) {
            setTimeout(initializeUX, 1500);
            return;
        }
        if (localStorage.getItem(TOUR_KEY)) return;

        console.log("[Fluxibri] Initializing first-time UX (v1)...");
        showWelcomeModal();
    };

    const showWelcomeModal = () => {
        const overlay = document.createElement('div');
        overlay.className = 'fluxibri-modal-overlay';
        
        const modal = document.createElement('div');
        modal.className = 'fluxibri-modal';
        
        // Video URL points to our local static-assets container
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

        // Trigger animation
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
        console.log("[Fluxibri] Tour v1 completed.");
    };

    // --- Interactive Tour Engine ---
    
    // We target generic layout structures in Open WebUI since IDs might change.
    const tourSteps = [
        {
            selector: 'textarea', // The chat input
            title: 'Hier spricht die KI',
            text: 'Tippe deine Frage hier ein. Ich kann das Internet durchsuchen und Dokumente analysieren.',
            position: 'top'
        },
        {
            selector: 'div.flex.items-center.justify-between.w-full.px-2.py-2, header', // Roughly the top bar where models are selected
            title: 'KI-Modell Wählen',
            text: 'Über dieses Menü kannst du zwischen schnellen lokalen (Eco) Modellen oder hochkomplexen Modellen wechseln.',
            position: 'bottom'
        },
        {
            selector: 'div.flex.flex-col.h-full.w-64, nav, aside', // Roughly the sidebar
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

        // Force a small reflow to ensure the DOM updates before rendering the first step
        setTimeout(() => renderStep(0), 100);
    };

    const renderStep = (stepIndex) => {
        if (stepIndex >= tourSteps.length) {
            endTour();
            return;
        }

        const step = tourSteps[stepIndex];
        // Try to find the element based on comma-separated selectors (fallback chain)
        let targetElement = null;
        const selectors = step.selector.split(',').map(s => s.trim());
        for (let s of selectors) {
            targetElement = document.querySelector(s);
            if (targetElement) break;
        }

        if (!targetElement) {
            console.warn("[Fluxibri] Tour target not found: " + step.selector);
            // Skip this step if element isn't found
            renderStep(stepIndex + 1);
            return;
        }

        currentStep = stepIndex;
        const rect = targetElement.getBoundingClientRect();
        
        // Position the dark hole over the element
        const padding = 8;
        tourHole.style.left = \`\${rect.left - padding}px\`;
        tourHole.style.top = \`\${rect.top - padding}px\`;
        tourHole.style.width = \`\${rect.width + padding * 2}px\`;
        tourHole.style.height = \`\${rect.height + padding * 2}px\`;
        
        // Update Tooltip Content
        tooltip.innerHTML = \`
            <h3>\${step.title}</h3>
            <p>\${step.text}</p>
            <div class="fluxibri-tooltip-footer">
                <span class="fluxibri-tooltip-progress">\${currentStep + 1} / \${tourSteps.length}</span>
                <button class="fluxibri-btn fluxibri-btn-primary" id="fluxibri-tour-next">
                    \${currentStep === tourSteps.length - 1 ? 'Fertig' : 'Weiter'}
                </button>
            </div>
        \`;

        // Position the Tooltip based on target's position
        positionTooltip(rect, step.position);

        document.getElementById('fluxibri-tour-next').addEventListener('click', () => {
            renderStep(currentStep + 1);
        });

        // Show elements if they are hidden
        setTimeout(() => {
            tooltip.classList.add('visible');
        }, 50);
    };

    const positionTooltip = (rect, preferredPos) => {
        const tooltipRect = tooltip.getBoundingClientRect();
        const margin = 16;
        
        let top, left;

        // Default to placing it in the center if we can't figure it out well
        switch (preferredPos) {
            case 'top':
                top = rect.top - tooltipRect.height - margin;
                left = rect.left + (rect.width / 2) - (tooltipRect.width / 2);
                break;
            case 'bottom':
                top = rect.bottom + margin;
                left = rect.left + (rect.width / 2) - (tooltipRect.width / 2);
                break;
            case 'left':
                top = rect.top + (rect.height / 2) - (tooltipRect.height / 2);
                left = rect.left - tooltipRect.width - margin;
                break;
            case 'right':
                top = rect.top + (rect.height / 2) - (tooltipRect.height / 2);
                left = rect.right + margin;
                break;
        }

        // Boundary checks to ensure tooltip stays on screen
        tooltip.style.left = \`\${Math.max(10, Math.min(window.innerWidth - tooltipRect.width - 10, left))}px\`;
        tooltip.style.top = \`\${Math.max(10, Math.min(window.innerHeight - tooltipRect.height - 10, top))}px\`;
    };

    const endTour = () => {
        if (tourHole) {
            tourHole.style.opacity = '0';
            setTimeout(() => tourHole.remove(), 300);
        }
        if (tooltip) {
            tooltip.classList.remove('visible');
            setTimeout(() => tooltip.remove(), 300);
        }
        completeTour();
    };

    // Fire on load — for SPA also retry once after a short delay
    window.addEventListener('load', () => setTimeout(initializeUX, 2500));
    // SPA fallback: also try after navigation settles
    setTimeout(initializeUX, 4000);

})();
