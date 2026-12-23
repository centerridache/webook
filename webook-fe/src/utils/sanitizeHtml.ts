// 客户端 HTML 二次白名单清洗（与后端 html_sanitize.go 形成纵深防御），无需额外第三方包即可在 Next.js 客户端安全运行。

const ALLOWED_TAGS = new Set([
    'p', 'br', 'hr',
    'h1', 'h2', 'h3', 'h4', 'h5', 'h6',
    'strong', 'b', 'em', 'i', 'u', 's', 'del', 'strike', 'sub', 'sup', 'mark',
    'blockquote', 'pre', 'code',
    'ul', 'ol', 'li',
    'table', 'thead', 'tbody', 'tfoot', 'tr', 'th', 'td',
    'a', 'img', 'span', 'div',
]);

const DROP_SUBTREE_TAGS = new Set([
    'script', 'style', 'iframe', 'object', 'embed', 'svg', 'math', 'form', 'meta', 'link', 'base', 'template',
]);

const ALLOWED_ATTRS: Record<string, Set<string>> = {
    '*': new Set(['class', 'align', 'style']),
    a: new Set(['href', 'title', 'target', 'rel']),
    img: new Set(['src', 'alt', 'title', 'width', 'height']),
    th: new Set(['colspan', 'rowspan', 'width']),
    td: new Set(['colspan', 'rowspan', 'width']),
};

const SAFE_DATA_IMAGE_PREFIXES = [
    'data:image/png;base64,',
    'data:image/jpeg;base64,',
    'data:image/jpg;base64,',
    'data:image/gif;base64,',
    'data:image/webp;base64,',
];

function isSafeHref(raw: string): boolean {
    const val = raw.trim().replace(/\s+/g, '').toLowerCase();
    return (
        val.startsWith('http://') ||
        val.startsWith('https://') ||
        val.startsWith('mailto:') ||
        val.startsWith('/') ||
        val.startsWith('#')
    );
}

function isSafeImgSrc(raw: string): boolean {
    const val = raw.trim().toLowerCase();
    if (val.startsWith('http://') || val.startsWith('https://') || val.startsWith('/')) {
        return true;
    }
    return SAFE_DATA_IMAGE_PREFIXES.some((p) => val.startsWith(p));
}

function cleanStyle(raw: string): string {
    const lower = raw.toLowerCase();
    if (lower.includes('expression') || lower.includes('javascript:') || lower.includes('url(')) {
        return '';
    }
    return raw;
}

export function sanitizeRichHtml(dirty?: string | null): string {
    if (!dirty) return '';
    if (typeof window === 'undefined' || typeof DOMParser === 'undefined') {
        // SSR 阶段兜底转义，客户端挂载后由 DOMParser 精细清洗
        return dirty
            .replace(/<script[\s\S]*?>[\s\S]*?<\/script>/gi, '')
            .replace(/on\w+\s*=\s*(['"]).*?\1/gi, '')
            .replace(/javascript\s*:/gi, '');
    }

    const parser = new DOMParser();
    const doc = parser.parseFromString(dirty, 'text/html');

    const walk = (node: Node) => {
        const children = Array.from(node.childNodes);
        for (const child of children) {
            if (child.nodeType === Node.ELEMENT_NODE) {
                const el = child as Element;
                const tag = el.tagName.toLowerCase();
                if (DROP_SUBTREE_TAGS.has(tag)) {
                    el.remove();
                    continue;
                }
                if (!ALLOWED_TAGS.has(tag)) {
                    walk(el);
                    const parent = el.parentNode;
                    if (parent) {
                        while (el.firstChild) {
                            parent.insertBefore(el.firstChild, el);
                        }
                        parent.removeChild(el);
                    }
                    continue;
                }

                const globalAllowed = ALLOWED_ATTRS['*'];
                const tagAllowed = ALLOWED_ATTRS[tag];
                for (const attr of Array.from(el.attributes)) {
                    const name = attr.name.toLowerCase();
                    const val = attr.value;
                    if (name.startsWith('on') || (!globalAllowed.has(name) && !tagAllowed?.has(name))) {
                        el.removeAttribute(attr.name);
                        continue;
                    }
                    if (name === 'style') {
                        const cs = cleanStyle(val);
                        if (!cs) el.removeAttribute('style');
                        else el.setAttribute('style', cs);
                    } else if (tag === 'a' && name === 'href' && !isSafeHref(val)) {
                        el.removeAttribute('href');
                    } else if (tag === 'img' && name === 'src' && !isSafeImgSrc(val)) {
                        el.removeAttribute('src');
                    }
                }
                if (tag === 'a' && el.getAttribute('target') === '_blank') {
                    el.setAttribute('rel', 'noopener noreferrer');
                }
                walk(el);
            } else if (child.nodeType === Node.COMMENT_NODE) {
                child.parentNode?.removeChild(child);
            }
        }
    };

    walk(doc.body);
    return doc.body.innerHTML;
}

export function stripHtmlToText(html?: string | null): string {
    if (!html) return '';
    return html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
}
