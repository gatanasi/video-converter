import { loadPage, stubPreview } from '../test/loadPage';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { UploadSourceComponent } from './uploadSourceComponent';
import configManager from '../config/configManager';

describe('UploadSourceComponent', () => {
    let source: UploadSourceComponent;
    let container: HTMLElement;
    let input: HTMLInputElement;
    const onChange = vi.fn();

    beforeEach(() => {
        loadPage();
        container = document.getElementById('upload-source-section')!;
        input = container.querySelector('input[type=file]')!;
        stubPreview();
        source = new UploadSourceComponent(container, document.getElementById('source-messages')!, onChange);
    });

    afterEach(() => {
        vi.unstubAllGlobals();
        vi.clearAllMocks();
    });

    function choose(file: File) {
        Object.defineProperty(input, 'files', { configurable: true, value: [file] });
        input.dispatchEvent(new Event('change'));
    }

    function drop(file: File, items?: Partial<DataTransferItem>[]) {
        const event = Object.assign(new Event('drop', { bubbles: true }), { dataTransfer: { files: [file], items } });
        container.dispatchEvent(event);
    }

    it('keeps the current selection when a folder is dropped alongside text', () => {
        const file = new File(['clip'], 'ocean.mkv');
        choose(file);
        drop(new File([], 'folder'), [
            { kind: 'string' },
            { kind: 'file', webkitGetAsEntry: () => ({ isDirectory: true } as FileSystemDirectoryEntry) },
        ]);
        expect(source.file).toBe(file);
        expect(document.querySelector('#source-messages')?.textContent).toContain('folder');
    });

    it('keeps the replacement highlight until the drag leaves the panel', () => {
        choose(new File(['clip'], 'ocean.mkv'));
        const name = container.querySelector('#upload-file-name')!;
        name.dispatchEvent(new Event('dragover', { bubbles: true }));
        name.dispatchEvent(new MouseEvent('dragleave', { bubbles: true, relatedTarget: container.querySelector('button') }));
        expect(container.classList.contains('dragover')).toBe(true);
        name.dispatchEvent(new MouseEvent('dragleave', { bubbles: true, relatedTarget: document.body }));
        expect(container.classList.contains('dragover')).toBe(false);
    });

    it('rejects non-video input from the picker without replacing the current preview', () => {
        const original = new File(['clip'], 'ocean.mp4', { type: 'video/mp4' });
        choose(original);
        Object.defineProperty(input, 'value', { writable: true, value: 'document.mp4' });
        choose(new File(['not a video'], 'document.mp4', { type: 'text/html' }));

        expect(input.value).toBe('');
        expect(source.file).toBe(original);
        expect(document.getElementById('source-messages')?.textContent).toContain('document.mp4');
        expect(URL.createObjectURL).toHaveBeenCalledTimes(1);
        expect(URL.revokeObjectURL).not.toHaveBeenCalled();
        container.querySelector('button')!.click();
        expect(document.getElementById('source-messages')?.textContent).toBe('');
    });

    it('refuses a file that the server would refuse for its size', () => {
        vi.spyOn(configManager, 'maxUploadSizeBytes', 'get').mockReturnValue(1536);
        const largest = new File(['x'.repeat(1536)], 'largest.mkv');
        choose(largest);
        expect(source.file).toBe(largest);
        for (const add of [choose, drop]) {
            add(new File(['x'.repeat(1537)], 'movie.mkv'));
            expect(source.file).toBe(largest);
            const message = document.querySelector('#source-messages [role=alert]')?.textContent;
            expect(message).toContain('movie.mkv');
            expect(message).toContain('1.5 KB');
        }
    });

    it('keeps unknown formats available for conversion without creating a browser URL', () => {
        const untyped = new File(['clip'], 'ocean.mp4');
        drop(untyped);
        expect(source.file).toBe(untyped);
        const uncommon = new File(['clip'], 'ocean.mxf', { type: 'video/x-mxf' });
        choose(uncommon);
        expect(source.file).toBe(uncommon);
        expect(container.querySelector('video')).toBeNull();
        expect(URL.createObjectURL).not.toHaveBeenCalled();
    });

    it.each([
        ['ocean.mxf', 'application/mxf'],
        ['ocean.mp4', 'application/mp4'],
        ['ocean.ogv', 'application/ogg'],
    ])('accepts %s for conversion from the picker and drop without a preview', (name, type) => {
        const file = new File(['clip'], name, { type });
        choose(file);
        expect(source.file).toBe(file);
        source.clear();
        drop(file);
        expect(source.file).toBe(file);
        expect(URL.createObjectURL).not.toHaveBeenCalled();
        expect(input.accept.split(',')).toContain(type);
    });

    it.each([
        ['recording.ts', 'text/vnd.trolltech.linguist'],
        ['recording.TS', 'application/typescript'],
        ['recording.MTS', 'text/plain'],
        ['recording.m2ts', 'application/octet-stream'],
        ['recording.mts', 'model/vnd.mts'],
    ])('accepts mislabeled %s from both sources without previewing it', (name, type) => {
        const file = new File(['clip'], name, { type });
        choose(file);
        expect(source.file).toBe(file);
        source.clear();
        drop(file);
        expect(source.file).toBe(file);
        expect(input.accept.split(',')).toContain(name.slice(name.lastIndexOf('.')).toLowerCase());
        expect(URL.createObjectURL).not.toHaveBeenCalled();
    });

    it('rejects unrelated MIME types even with a transport stream extension', () => {
        choose(new File(['markup'], 'page.ts', { type: 'text/html' }));
        expect(source.file).toBeNull();
        expect(URL.createObjectURL).not.toHaveBeenCalled();
    });

    it('previews a local video without playing it, then releases it and restores the picker', () => {
        const file = new File(['abcd'], 'trip.final.Mp4', { type: 'video/mp4' });
        choose(file);
        expect(source.file).toBe(file);
        expect(container.querySelector('#upload-file-name')?.textContent).toBe(file.name);
        expect(container.querySelector('#upload-file-size')?.textContent).toBe('4 Bytes');
        expect(container.querySelector('#source-format')?.textContent).toBe('MP4');
        const preview = container.querySelector('video')!;
        const [[blob]] = vi.mocked(URL.createObjectURL).mock.calls;
        expect(blob).not.toBe(file);
        expect(blob).toMatchObject({ type: 'video/mp4', size: file.size });
        expect(preview.muted).toBe(true);
        expect(preview.autoplay).toBe(false);
        expect(preview.preload).toBe('metadata');
        expect(document.activeElement?.getAttribute('aria-describedby')).toBe('upload-file-name');
        expect(preview.src).toBe('blob:clip');
        container.querySelector('button')!.click();
        expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:clip');
        expect(preview.hasAttribute('src')).toBe(false);
        expect(preview.load).toHaveBeenCalledOnce();
        expect(container.querySelector('video')).toBeNull();
        expect(source.file).toBeNull();
        expect(document.activeElement).toBe(input);
        expect(onChange).toHaveBeenCalledTimes(2);
    });

    it.each(['video/matroska', 'video/x-matroska'])('keeps %s convertible after a preview error', type => {
        const file = new File([], 'clip.mkv', { type });
        drop(file);
        expect(input.accept.split(',')).toContain('.mkv');
        expect(vi.mocked(URL.createObjectURL).mock.calls[0][0]).toMatchObject({ type });
        container.querySelector('video')!.dispatchEvent(new Event('error'));
        expect(source.file).toBe(file);
        expect(container.querySelector('#source-format')?.textContent).toBe('MKV');
        expect(container.querySelector('video')).toBeNull();
        source.clear();
        expect(URL.revokeObjectURL).toHaveBeenCalledTimes(1);
    });

    it('keeps the current file on invalid drops and handles replacements and long extensions', () => {
        const file = new File([], 'video.webm', { type: 'video/webm' });
        choose(file);
        drop(new File([], 'bad.txt', { type: 'text/plain' }));
        expect(source.file).toBe(file);
        expect(document.getElementById('source-messages')?.textContent).toContain('bad.txt');
        drop(new File([], 'video.unusuallylong', { type: 'video/mp4' }));
        expect(URL.revokeObjectURL).toHaveBeenCalledTimes(1);
        expect(container.querySelector('#source-format')?.textContent).toBe('Video');
        source.clear();
        expect(URL.revokeObjectURL).toHaveBeenCalledTimes(2);
    });
});
