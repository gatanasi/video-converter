import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './app';
import apiService from './api/apiService';
import { loadPage } from './test/loadPage';

vi.mock('./api/apiService.js', () => ({
    default: {
        getServerConfig: vi.fn().mockResolvedValue({ defaultDriveFolderId: '' }),
        isActiveConversionStreamSupported: () => true,
        connectActiveConversionsStream: () => vi.fn(),
        listActiveConversions: vi.fn().mockResolvedValue([]),
        listFiles: vi.fn().mockResolvedValue([]),
        listVideos: vi.fn(),
        convertFromDrive: vi.fn().mockResolvedValue({ success: true }),
        uploadAndConvert: vi.fn(),
    },
}));

describe('Video conversion page', () => {
    let app: App;
    let convert: HTMLButtonElement;
    let switchSource: HTMLButtonElement;
    const file = new File(['clip'], 'ocean.mp4', { type: 'video/mp4' });

    function chooseFile() {
        const input = document.querySelector<HTMLInputElement>('#file-upload')!;
        Object.defineProperty(input, 'files', { value: [file] });
        input.dispatchEvent(new Event('change'));
    }

    beforeEach(() => {
        loadPage();
        vi.spyOn(window, 'scrollTo').mockImplementation(() => {});
        app = new App();
        convert = document.querySelector('#convert-btn')!;
        switchSource = document.querySelector('#switch-source')!;
    });

    afterEach(() => {
        app.destroy();
        vi.clearAllMocks();
    });

    it('locks the source while uploading, allows a retry, then clears the local file', async () => {
        vi.mocked(apiService.uploadAndConvert)
            .mockResolvedValueOnce({ success: false, error: 'Try again' })
            .mockResolvedValueOnce({ success: true });
        chooseFile();
        const format = document.querySelector<HTMLSelectElement>('#target-format')!;
        format.value = 'mp4';
        format.dispatchEvent(new Event('change'));
        expect(apiService.uploadAndConvert).not.toHaveBeenCalled();
        convert.click();
        expect(switchSource.disabled).toBe(true);
        expect(convert.matches(':disabled')).toBe(true);
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(convert.textContent).toContain('Convert to MP4');
        expect(convert.disabled).toBe(false);
        expect(document.querySelector('#message-area')?.textContent).toContain('Try again');
        convert.click();
        await vi.waitFor(() => expect(convert.disabled).toBe(true));
        expect(apiService.uploadAndConvert).toHaveBeenLastCalledWith(file,
            expect.objectContaining({ targetFormat: 'mp4', removeSound: true }), expect.any(Function));
        expect(document.querySelector<HTMLElement>('#upload-file-info')?.hidden).toBe(true);
    });

    it('switches to a Drive batch, submits both videos and returns to an empty device picker', async () => {
        vi.mocked(apiService.listVideos).mockResolvedValue([
            { id: 'first', name: 'one.mp4' }, { id: 'second', name: 'two.webm' },
        ]);
        chooseFile();
        switchSource.click();
        expect(convert.disabled).toBe(true);
        document.querySelector<HTMLInputElement>('#folder-id')!.value = 'abcdefghijklmnopqrstuv';
        await app.loadVideosFromDrive();
        document.querySelector<HTMLButtonElement>('#select-all-btn')!.click();
        expect(convert.textContent).toContain('Convert 2 to MOV');
        convert.click();
        document.querySelector<HTMLElement>('#video-list tbody tr')!.dispatchEvent(new MouseEvent('click'));
        expect(document.querySelectorAll('.video-checkbox:checked')).toHaveLength(2);
        await vi.waitFor(() => expect(convert.disabled).toBe(true));
        expect(apiService.convertFromDrive).toHaveBeenCalledTimes(2);
        switchSource.click();
        expect(document.querySelector<HTMLElement>('#upload-dropzone')?.hidden).toBe(false);
        expect(document.querySelector('#video-list')?.childElementCount).toBe(0);
    });

    it('preserves the current clip on a round trip through the Library', () => {
        chooseFile();
        app.activateTab('files');
        expect(switchSource.hidden).toBe(true);
        expect(apiService.listFiles).toHaveBeenCalledOnce();
        app.activateTab('convert');
        expect(switchSource.hidden).toBe(false);
        expect(convert.disabled).toBe(false);
        expect(document.querySelector('#upload-file-name')?.textContent).toBe(file.name);
    });

    it('ignores a Drive folder response after the user resets the source', async () => {
        switchSource.click();
        document.querySelector<HTMLInputElement>('#folder-id')!.value = 'abcdefghijk';
        vi.mocked(apiService.listVideos).mockResolvedValue([{ id: 'old', name: 'old.mp4' }]);
        const loading = app.loadVideosFromDrive();
        switchSource.click();
        switchSource.click();
        await loading;
        expect(document.querySelector('#video-list')?.textContent).toBe('');
        expect(convert.disabled).toBe(true);
    });
});
