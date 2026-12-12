/// <reference types="node" />
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const html = readFileSync(resolve(import.meta.dirname, '../../public/index.html'), 'utf8');

/** Exercise the shipped markup without running the startup scripts in jsdom. */
export function loadPage(): void {
    const page = new DOMParser().parseFromString(html, 'text/html');
    document.body.replaceChildren(...page.body.children);
}
