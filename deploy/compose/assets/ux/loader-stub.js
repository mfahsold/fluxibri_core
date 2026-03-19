/**
 * Fluxibri Shadow Asset Stub: loader.js
 * Version: v1.3.3 (Asset cache-bust)
 * 
 * This file is mounted to /app/backend/open_webui/static/loader.js
 * and dynamically imports the protected Fluxibri assets.
 */

(function() {
    const ASSET_VERSION = '1.8.2';
    console.log('[Fluxibri] SOTA Protection active. Loading Shadow Assets...');
    
    // Inject custom CSS via shadow path
    const link = document.createElement('link');
    link.rel = 'stylesheet';
    link.href = `/static/fluxibri/open-webui-custom.css?v=${ASSET_VERSION}`;
    document.head.appendChild(link);

    // Load actual JS payload
    const script = document.createElement('script');
    script.src = `/static/fluxibri/open-webui-custom.js?v=${ASSET_VERSION}`;
    script.defer = true;
    document.head.appendChild(script);
})();
