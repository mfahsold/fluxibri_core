/**
 * Fluxibri Shadow Asset Stub: loader.js
 * Version: v1.3.1 (SOTA Protection)
 * 
 * This file is mounted to /app/backend/open_webui/static/loader.js
 * and dynamically imports the protected Fluxibri assets.
 */

(function() {
    console.log('[Fluxibri] SOTA Protection active. Loading Shadow Assets...');
    
    // Inject custom CSS via shadow path
    const link = document.createElement('link');
    link.rel = 'stylesheet';
    link.href = '/static/fluxibri/open-webui-custom.css';
    document.head.appendChild(link);

    // Load actual JS payload
    const script = document.createElement('script');
    script.src = '/static/fluxibri/open-webui-custom.js';
    script.defer = true;
    document.head.appendChild(script);
})();
