import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest';
import {
    clearMessages, copyTextToClipboard, createProgressItem, escapeHtml, formatBytes, formatDate, getErrorMessage, showMessage,
} from './utils';

describe('formatBytes', () => {
    it('formats zero and invalid input as 0 Bytes', () => {
        expect(formatBytes(0)).toBe('0 Bytes');
        expect(formatBytes(NaN)).toBe('0 Bytes');
    });

    it('formats sizes with binary units', () => {
        expect(formatBytes(1024)).toBe('1 KB');
        expect(formatBytes(1536)).toBe('1.5 KB');
        expect(formatBytes(1048576)).toBe('1 MB');
        expect(formatBytes(1073741824)).toBe('1 GB');
    });

    it('respects the decimals argument', () => {
        expect(formatBytes(1536, 0)).toBe('2 KB');
        expect(formatBytes(1234567, 1)).toBe('1.2 MB');
    });
});

describe('formatDate', () => {
    it('shows the local date and the time without seconds', () => {
        const time = new Date(2026, 0, 31, 9, 5, 59);
        const text = formatDate(time.toISOString());
        expect(text).toContain(time.toLocaleDateString());
        expect(text).toContain('05');
        expect(text).not.toContain('59');
    });

    it.each([undefined, '', 'yesterday'])('shows N/A for %j', value => {
        expect(formatDate(value)).toBe('N/A');
    });
});

describe('getErrorMessage', () => {
    it('uses the message of an error', () => {
        expect(getErrorMessage(new TypeError('Failed to fetch'))).toBe('Failed to fetch');
    });

    it('does not trust anything else to be readable', () => {
        expect(getErrorMessage({ code: 7 })).toBe('Unknown error');
    });
});

describe('escapeHtml', () => {
    it('escapes HTML special characters', () => {
        expect(escapeHtml(`<img src="x" onerror='alert(1)'> & more`)).toBe(
            '&lt;img src=&quot;x&quot; onerror=&#039;alert(1)&#039;&gt; &amp; more'
        );
    });

    it('leaves plain text untouched', () => {
        expect(escapeHtml('plain text')).toBe('plain text');
    });
});

describe('showMessage / clearMessages', () => {
    let container: HTMLElement;
    let origin: HTMLButtonElement;
    let field: HTMLInputElement;

    beforeEach(() => {
        vi.useFakeTimers();
        container = document.createElement('div');
        container.classList.add('sr-only');
        origin = document.createElement('button');
        field = document.createElement('input');
        document.body.append(origin, field, container);
    });

    afterEach(() => {
        vi.useRealTimers();
        origin.remove();
        field.remove();
        container.remove();
    });

    it('renders a message with the right type and reveals the container', () => {
        showMessage(container, 'Hello', 'error');
        const message = container.querySelector('.message');
        expect(message?.textContent).toBe('Hello');
        expect(message?.classList.contains('error')).toBe(true);
        expect(message?.getAttribute('role')).toBe('alert');
        expect(container.classList.contains('sr-only')).toBe(false);
    });

    it('fills mounted live regions without adding another role', () => {
        container.innerHTML = '<div role="status"></div><div role="alert"></div>';
        const [status, alert] = container.children;
        showMessage(container, 'Broken', 'error');
        expect(alert.textContent).toBe('Broken');
        expect(container.querySelectorAll('[role]')).toHaveLength(2);
        showMessage(container, 'Saved', 'success');
        expect(status.textContent).toBe('Saved');
        expect(alert.textContent).toBe('');
        expect(container.querySelectorAll('[role]')).toHaveLength(2);
    });

    it('replaces any previous message', () => {
        showMessage(container, 'First', 'info', 0);
        showMessage(container, 'Second', 'warning');
        expect(container.querySelectorAll('.message')).toHaveLength(1);
        expect(container.querySelector('.message')?.textContent).toBe('Second');
    });

    it('keeps a pending notice until explicitly cleared when timeout is zero', () => {
        const clear = showMessage(container, 'Uploading…', 'info', 0);
        vi.advanceTimersByTime(60000);
        expect(container.querySelector('.message')?.textContent).toBe('Uploading…');
        clear();
        expect(container.querySelector('.message')).toBeNull();
    });

    it('auto-hides info and success messages after the timeout', () => {
        showMessage(container, 'Saved', 'success', 3000);
        expect(container.querySelector('.message')).not.toBeNull();
        vi.advanceTimersByTime(3000);
        expect(container.querySelector('.message')).toBeNull();
        expect(container.classList.contains('sr-only')).toBe(true);
    });

    it('keeps a replacement error when the previous success expires', () => {
        showMessage(container, 'Started', 'success');
        vi.advanceTimersByTime(2000);
        showMessage(container, 'Abort failed', 'error');
        vi.advanceTimersByTime(5000);
        expect(container.querySelector('[role=alert]')?.textContent).toBe('Abort failed');
    });

    it('lets the user dismiss a persistent error', () => {
        showMessage(container, 'Error', 'error');
        container.querySelector<HTMLButtonElement>('button[aria-label="Dismiss message"]')!.click();
        expect(container.classList.contains('sr-only')).toBe(true);
        expect(container.children).toHaveLength(0);
    });

    it.each(['dismiss', 'expiry', 'replacement', 'clear'])('restores focus on %s when dismiss is focused', action => {
        origin.focus();
        showMessage(container, 'Saved', 'success');
        field.focus();
        const dismiss = container.querySelector('button')!;
        dismiss.focus();

        if (action === 'dismiss') dismiss.click();
        if (action === 'expiry') vi.advanceTimersByTime(5000);
        if (action === 'replacement') showMessage(container, 'Next', 'error');
        if (action === 'clear') clearMessages(container);

        expect(document.activeElement).toBe(origin);
    });

    it('leaves focus alone when a message expires while editing elsewhere', () => {
        origin.focus();
        showMessage(container, 'Saved');
        container.querySelector('button')!.focus();
        field.focus();
        vi.advanceTimersByTime(5000);
        expect(document.activeElement).toBe(field);
    });

    it('returns to the previous control if the original one is gone', () => {
        origin.focus();
        showMessage(container, 'Removed', 'success');
        origin.remove();
        field.focus();
        container.querySelector('button')!.focus();
        clearMessages(container);
        expect(document.activeElement).toBe(field);
    });

    it('keeps error messages until cleared', () => {
        showMessage(container, 'Boom', 'error', 3000);
        vi.advanceTimersByTime(10000);
        expect(container.querySelector('.message')).not.toBeNull();
        clearMessages(container);
        expect(container.children).toHaveLength(0);
        expect(container.classList.contains('sr-only')).toBe(true);
    });
});

describe('copyTextToClipboard', () => {
    afterEach(() => {
        vi.unstubAllGlobals();
    });

    it('uses the async Clipboard API when available', async () => {
        const writeText = vi.fn().mockResolvedValue(undefined);
        vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });

        await copyTextToClipboard('https://example.com/file.mp4');
        expect(writeText).toHaveBeenCalledWith('https://example.com/file.mp4');
    });

    it('falls back to execCommand when the Clipboard API is missing', async () => {
        vi.stubGlobal('navigator', { ...navigator, clipboard: undefined });
        const execCommand = vi.fn().mockReturnValue(true);
        document.execCommand = execCommand;

        await copyTextToClipboard('plain-http link');
        expect(execCommand).toHaveBeenCalledWith('copy');
        // The temporary textarea must be cleaned up
        expect(document.querySelector('textarea')).toBeNull();
    });

    it('falls back to execCommand when the Clipboard API rejects', async () => {
        const writeText = vi.fn().mockRejectedValue(new Error('denied'));
        vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });
        const execCommand = vi.fn().mockReturnValue(true);
        document.execCommand = execCommand;

        await expect(copyTextToClipboard('link')).resolves.toBeUndefined();
        expect(execCommand).toHaveBeenCalledWith('copy');
    });

    it('throws when no copy mechanism works', async () => {
        vi.stubGlobal('navigator', { ...navigator, clipboard: undefined });
        document.execCommand = vi.fn().mockReturnValue(false);

        await expect(copyTextToClipboard('link')).rejects.toThrow();
        expect(document.querySelector('textarea')).toBeNull();
    });
});

describe('createProgressItem', () => {
    it('creates a progress item with label, percent and bar', () => {
        const item = createProgressItem('video.mp4 → MP4');
        expect(item.querySelector('.multi-progress-label')?.textContent).toBe('video.mp4 → MP4');
        expect(item.querySelector('.multi-progress-percent')?.textContent).toBe('0%');
        const bar = item.querySelector<HTMLElement>('.multi-progress-bar');
        expect(bar?.style.width).toBe('0%');
    });
});
