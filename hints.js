(function() {
    if (window.__wimgoClearHints) {
        window.__wimgoClearHints();
    }

    const selector = [
        'a[href]',
        'button',
        'input:not([type="hidden"])',
        'textarea',
        'select',
        'summary',
        '[role="button"]',
        '[role="link"]',
        '[role="tab"]',
        '[role="menuitem"]',
        '[role="checkbox"]',
        '[role="option"]',
        '[onclick]',
        '[jsaction]',
        '[tabindex]:not([tabindex="-1"])',
        '[contenteditable="true"]'
    ].join(', ');

    // Очищаем старые метки с прошлого раза
    document.querySelectorAll('[data-wimgo-id]').forEach(el => el.removeAttribute('data-wimgo-id'));

    const elements = Array.from(document.querySelectorAll(selector));
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const result = [];
    let idCounter = 0;

    for (let el of elements) {
        const rect = el.getBoundingClientRect();
        if (rect.width <= 2 || rect.height <= 2 ||
            rect.bottom < 0 || rect.top > vh ||
            rect.right < 0 || rect.left > vw) {
            continue;
        }

        const style = window.getComputedStyle(el);
        if (style.visibility === 'hidden' || style.display === 'none' || style.opacity === '0') {
            continue;
        }

        const id = idCounter++;
        el.setAttribute('data-wimgo-id', String(id));

        const link = el.closest ? el.closest('a[href]') : null;
        const href = (link && link.href && !link.href.startsWith('javascript:')) ? link.href : '';
        const tag = el.tagName.toLowerCase();
        const isInput = tag === 'input' || tag === 'textarea' || el.isContentEditable;

        result.push({
            id: id,
            x: Math.max(0, Math.round(rect.left)),
            y: Math.max(0, Math.round(rect.top)),
            href: href,
            isInput: isInput
        });
    }

    window.__wimgoRenderHints = function(items) {
        window.__wimgoClearHints();
        const container = document.createElement('div');
        container.id = 'wimgo-hints-container';
        container.style.cssText = 'position:fixed;top:0;left:0;width:100%;height:100%;z-index:2147483647;pointer-events:none;';

        for (let item of items) {
            const badge = document.createElement('span');
            badge.className = 'wimgo-hint-badge';
            badge.dataset.key = item.key;
            badge.style.cssText = `
                position: fixed;
                left: ${item.x}px;
                top: ${item.y}px;
                background: rgba(254, 240, 138, 0.9);
                color: #0f172a;
                font-family: monospace;
                font-size: 11px;
                font-weight: 700;
                line-height: 12px;
                padding: 2px 4px;
                border: 1px solid rgba(15, 23, 42, 0.3);
                border-radius: 3px;
                box-shadow: 0 2px 4px rgba(0,0,0,0.3);
                pointer-events: none;
                user-select: none;
            `;
            badge.textContent = item.key;
            container.appendChild(badge);
        }
        (document.body || document.documentElement).appendChild(container);
    };

    window.__wimgoFilterBadges = function(prefix) {
        document.querySelectorAll('.wimgo-hint-badge').forEach(badge => {
            const key = badge.dataset.key || '';
            if (key.startsWith(prefix)) {
                badge.style.display = 'inline-block';
                badge.innerHTML = `<span style="color:#64748b;font-weight:normal">${prefix}</span><span>${key.slice(prefix.length)}</span>`;
            } else {
                badge.style.display = 'none';
            }
        });
    };

    window.__wimgoClearHints = function() {
        const c = document.getElementById('wimgo-hints-container');
        if (c && c.parentNode) c.parentNode.removeChild(c);
    };

    return JSON.stringify(result);
})();
