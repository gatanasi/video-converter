import { loadPage } from '../test/loadPage';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { UploadSourceComponent } from './uploadSourceComponent';

const revoke = vi.fn();

describe('UploadSourceComponent', () => {
    let source: UploadSourceComponent;
    let container: HTMLElement;
    let input: HTMLInputElement;
    const onChange = vi.fn();

    beforeEach(() => {
        loadPage();
        container = document.getElementById('upload-source-section')!;
        input = container.querySelector('input[type=file]')!;
        vi.stubGlobal('URL', class extends URL {
            static createObjectURL = vi.fn(() => 'blob:clip');
            static revokeObjectURL = revoke;
        });
        source = new UploadSourceComponent(container, document.getElementById('message-area')!, onChange);
    });

    afterEach(() => {
        vi.unstubAllGlobals();
        vi.clearAllMocks();
    });

    function choose(file: File) {
        Object.defineProperty(input, 'files', { configurable: true, value: [file] });
        input.dispatchEvent(new Event('change'));
    }

    function drop(file: File) {
        const event = Object.assign(new Event('drop', { bubbles: true }), { dataTransfer: { files: [file] } });
        container.dispatchEvent(event);
    }

    it('rejects non-video input from the picker without replacing the current preview', () => {
        const original = new File(['clip'], 'ocean.mp4', { type: 'video/mp4' });
        choose(original);
        Object.defineProperty(input, 'value', { writable: true, value: 'document.mp4' });
        choose(new File(['not a video'], 'document.mp4', { type: 'text/html' }));

        expect(input.value).toBe('');
        expect(source.file).toBe(original);
        expect(document.getElementById('message-area')?.textContent).toContain('document.mp4');
        expect(URL.createObjectURL).toHaveBeenCalledTimes(1);
        expect(revoke).not.toHaveBeenCalled();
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
        expect(preview.src).toBe('blob:clip');
        container.querySelector('button')!.click();
        expect(revoke).toHaveBeenCalledWith('blob:clip');
        expect(container.querySelector('video')).toBeNull();
        expect(source.file).toBeNull();
        expect(document.activeElement).toBe(input);
        expect(onChange).toHaveBeenCalledTimes(2);
    });

    it('can convert a dropped file even if the browser cannot show a frame', () => {
        const file = new File([], 'clip.mkv', { type: 'video/x-matroska' });
        drop(file);
        container.querySelector('video')!.dispatchEvent(new Event('error'));
        expect(source.file).toBe(file);
        expect(container.querySelector('#source-format')?.textContent).toBe('MKV');
        expect(container.querySelector('video')).toBeNull();
        source.clear();
        expect(revoke).toHaveBeenCalledTimes(1);
    });

    it('keeps the current file on invalid drops and handles replacements and long extensions', () => {
        const file = new File([], 'video.webm', { type: 'video/webm' });
        choose(file);
        drop(new File([], 'bad.txt', { type: 'text/plain' }));
        expect(source.file).toBe(file);
        expect(document.getElementById('message-area')?.textContent).toContain('bad.txt');
        drop(new File([], 'video.unusuallylong', { type: 'video/mp4' }));
        expect(revoke).toHaveBeenCalledTimes(1);
        expect(container.querySelector('#source-format')?.textContent).toBe('Video');
        source.clear();
        expect(revoke).toHaveBeenCalledTimes(2);
    });
});
