/**
 * Utility functions for the video converter application.
 */

/**
 * Format bytes to a human-readable string (e.g., KB, MB, GB).
 * @param {Number} bytes - Number of bytes.
 * @param {Number} [decimals=2] - Number of decimal places.
 * @returns {String} Formatted string.
 */
export function formatBytes(bytes: number, decimals: number = 2): string {
    if (!+bytes) return '0 Bytes'; // Handles 0, null, undefined, NaN

    const k: number = 1024;
    const dm: number = decimals < 0 ? 0 : decimals;
    const sizes: string[] = ['Bytes', 'KB', 'MB', 'GB', 'TB'];

    const i: number = Math.floor(Math.log(bytes) / Math.log(k));

    return `${parseFloat((bytes / Math.pow(k, i)).toFixed(dm))} ${sizes[i]}`;
}

/** Format an ISO 8601 time as a local date and time. */
export function formatDate(isoTime: string | undefined): string {
    const date = new Date(isoTime ?? '');
    if (isNaN(date.getTime())) return 'N/A';
    return `${date.toLocaleDateString()} ${date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`;
}

/** Get the text to show for something that was thrown. */
export function getErrorMessage(error: unknown): string {
    return error instanceof Error ? error.message : 'Unknown error';
}

/** Replacing even identical text nodes can trigger another live announcement. */
export function setLiveText(element: HTMLElement, text: string): void {
    if (element.textContent !== text) element.textContent = text;
}

export type MessageType = 'info' | 'success' | 'warning' | 'error';

// A message can disappear through dismissal, expiry, replacement or a direct clear.
const messageFocus = new WeakMap<HTMLElement, () => void>();

/**
 * Show a message in the specified container, clearing previous messages.
 * @param {HTMLElement} container - The container element for messages.
 * @param {String} text - The message text.
 * @param {String} [type='info'] - Message type ('info', 'success', 'warning', 'error').
 * @param {Number} [timeout=5000] - Auto-hide delay in ms for 'info' and 'success'. 0 to disable.
 * @returns A function that clears only this message, leaving any replacement intact.
 */
export function showMessage(
    container: HTMLElement,
    text: string,
    type: MessageType = 'info',
    timeout: number = 5000
): () => void {
    clearMessages(container);

    const message: HTMLDivElement = document.createElement('div');
    message.className = `message ${type}`;
    message.textContent = text;
    const role = type === 'error' || type === 'warning' ? 'alert' : 'status';
    // Keep live regions mounted and the dismiss button outside their announced text.
    const target = container.querySelector(`[role="${role}"]`) ?? container;
    if (target === container) message.setAttribute('role', role);

    const dismiss = document.createElement('button');
    dismiss.type = 'button';
    dismiss.className = 'btn-icon';
    dismiss.setAttribute('aria-label', 'Dismiss message');
    dismiss.textContent = '×';
    const panel = container.closest('.tab-panel');
    const active = document.activeElement;
    const inPanel = !panel || (!panel.classList.contains('hidden') && panel.contains(active));
    const origin = inPanel && active instanceof HTMLElement ? active : null;
    let previous: HTMLElement | null = null;
    dismiss.addEventListener('focus', event => {
        // Refocusing the browser window can fire focus again without a related target.
        if (event.relatedTarget instanceof HTMLElement) previous = event.relatedTarget;
        messageFocus.set(container, () => {
            if (origin?.isConnected) origin.focus();
            // The original control may have been removed, hidden or disabled.
            if (document.activeElement === document.body) previous?.focus();
        });
    });
    const clear = () => {
        if (message.parentNode === target) clearMessages(container);
    };
    dismiss.addEventListener('click', clear);
    target.append(message);
    container.append(dismiss);
    container.classList.remove('sr-only');

    // Auto-hide non-error messages
    if ((type === 'success' || type === 'info') && timeout > 0) {
        setTimeout(clear, timeout);
    }
    return clear;
}

/**
 * Clear all messages from the specified container.
 * @param {HTMLElement} container - The container element to clear.
 */
export function clearMessages(container: HTMLElement): void {
    const restore = container.contains(document.activeElement) ? messageFocus.get(container) : undefined;
    messageFocus.delete(container);
    container.querySelector('.message')?.remove();
    container.querySelector('button')?.remove();
    container.classList.add('sr-only');
    restore?.();
}

/**
 * Create a progress item element for multi-progress display.
 * @param {String} label - Label text for the progress item.
 * @returns {HTMLElement} The created progress item element.
 */
export function createProgressItem(label: string): HTMLDivElement {
    const item: HTMLDivElement = document.createElement('div');
    item.className = 'multi-progress-item';

    const info: HTMLDivElement = document.createElement('div');
    info.className = 'multi-progress-info';

    const labelEl: HTMLSpanElement = document.createElement('span');
    labelEl.className = 'multi-progress-label';
    labelEl.textContent = label;

    const percent: HTMLSpanElement = document.createElement('span');
    percent.className = 'multi-progress-percent';
    percent.textContent = '0%';

    info.appendChild(labelEl);
    info.appendChild(percent);

    const barContainer: HTMLDivElement = document.createElement('div');
    barContainer.className = 'multi-progress-bar-container';

    const bar: HTMLDivElement = document.createElement('div');
    bar.className = 'multi-progress-bar';
    bar.style.width = '0%';

    barContainer.appendChild(bar);

    item.appendChild(info);
    item.appendChild(barContainer);

    return item;
}

/**
 * Copy text to the clipboard. Uses the async Clipboard API when available
 * (secure contexts) and falls back to a hidden textarea + execCommand for
 * plain-HTTP deployments where navigator.clipboard does not exist.
 * @param {String} text - The text to copy.
 */
export async function copyTextToClipboard(text: string): Promise<void> {
    if (navigator.clipboard?.writeText) {
        try {
            await navigator.clipboard.writeText(text);
            return;
        } catch {
            // Permission denied or unavailable: fall through to the legacy path
        }
    }

    const textarea = document.createElement('textarea');
    textarea.value = text;
    textarea.setAttribute('readonly', '');
    textarea.style.position = 'fixed';
    textarea.style.opacity = '0';
    document.body.appendChild(textarea);
    textarea.select();
    try {
        if (!document.execCommand('copy')) {
            throw new Error('Copy command was rejected');
        }
    } finally {
        textarea.remove();
    }
}

/**
 * Safely escape HTML characters to prevent XSS.
 * @param {String} unsafe - The unsafe string.
 * @returns {String} The escaped string.
 */
export function escapeHtml(unsafe: string): string {
    return unsafe
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#039;");
}
