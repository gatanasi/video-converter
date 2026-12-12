/// <reference types="node" />
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { vi } from 'vitest';

const html = readFileSync(resolve(import.meta.dirname, '../../public/index.html'), 'utf8');

/** jsdom has neither object URLs nor a media decoder. */
export function stubPreview() {
    vi.stubGlobal('URL', class extends URL {
        static createObjectURL = vi.fn(() => 'blob:clip');
        static revokeObjectURL = vi.fn();
    });
    vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(() => {});
}

/** Exercise the shipped markup without running the startup scripts in jsdom. */
export function loadPage(): void {
    const page = new DOMParser().parseFromString(html, 'text/html');
    document.body.replaceChildren(...page.body.children);
}
