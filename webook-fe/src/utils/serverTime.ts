/**
 * 将接口返回的时间字符串格式化为页面展示用文案。
 * 兼容 RFC3339（含 Z / +08:00，与后端 timex.FormatAPIDateTime 一致）及常见无时区写法。
 */
export function formatServerDateTimeForDisplay(
    raw: string | undefined | null,
): string {
    if (raw == null) return '';
    const s = String(raw).trim();
    if (!s) return '';

    let d = new Date(s);
    if (Number.isNaN(d.getTime())) {
        const normalized = s.includes('T') ? s : s.replace(' ', 'T');
        d = new Date(normalized);
    }
    if (Number.isNaN(d.getTime())) return s;

    return d.toLocaleString('zh-CN', {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hour12: false,
    });
}
