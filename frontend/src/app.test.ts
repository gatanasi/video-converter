import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './app';
import apiService from './api/apiService';
import { ActiveConversionsComponent } from './components/activeConversionsComponent';
import { loadPage, stubPreview } from './test/loadPage';

vi.mock('./api/apiService.js', () => ({
    default: {
        getServerConfig: vi.fn().mockResolvedValue({ defaultDriveFolderId: '', maxUploadSizeBytes: 1000 }),
        isActiveConversionStreamSupported: () => true,
        connectActiveConversionsStream: () => vi.fn(),
        listFiles: vi.fn().mockResolvedValue([]),
        listVideos: vi.fn(),
        convertFromDrive: vi.fn().mockResolvedValue({ success: true }),
        uploadAndConvert: vi.fn(),
    },
}));

it('loads the page again if the Back button shows it after it was left', () => {
    loadPage();
    const reload = vi.fn();
    vi.stubGlobal('location', { hash: '', reload });
    document.dispatchEvent(new Event('DOMContentLoaded'));
    window.dispatchEvent(new Event('pageshow'));
    expect(reload).not.toHaveBeenCalled();

    window.dispatchEvent(new Event('beforeunload'));
    window.dispatchEvent(new Event('pageshow'));
    expect(reload).toHaveBeenCalledOnce();
    vi.unstubAllGlobals();
});

describe('Video conversion page', () => {
    let app: App;
    let convert: HTMLButtonElement;
    let switchSource: HTMLButtonElement;
    let folder: HTMLInputElement;
    let feedback: HTMLElement;
    let messages: HTMLElement;
    const file = new File(['clip'], 'ocean.mp4', { type: 'video/mp4' });

    function chooseFile(selection = file) {
        const input = document.querySelector<HTMLInputElement>('#file-upload')!;
        Object.defineProperty(input, 'files', { configurable: true, value: [selection] });
        input.dispatchEvent(new Event('change'));
    }

    beforeEach(() => {
        loadPage();
        stubPreview();
        vi.spyOn(window, 'scrollTo').mockImplementation(() => {});
        app = new App();
        convert = document.querySelector('#convert-btn')!;
        switchSource = document.querySelector('#switch-source')!;
        folder = document.querySelector('#folder-id')!;
        feedback = document.querySelector('.format-panels #source-messages')!;
        messages = document.querySelector('#message-area')!;
    });

    afterEach(() => {
        app.destroy();
        vi.unstubAllGlobals();
        vi.clearAllMocks();
    });

    function submitWithFocus() {
        convert.focus();
        convert.click();
        // Browsers blur the focused button when its fieldset is disabled. jsdom doesn't.
        convert.blur();
    }

    it('returns lost focus to retry after failure and to the picker after success', async () => {
        vi.mocked(apiService.uploadAndConvert).mockResolvedValueOnce({ success: false });
        chooseFile();
        submitWithFocus();
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(document.activeElement).toBe(convert);
        vi.mocked(apiService.uploadAndConvert).mockResolvedValueOnce({ success: true });
        submitWithFocus();
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(document.activeElement).toBe(document.querySelector('#file-upload'));
    });

    it('shows the conversion of an uploaded video', async () => {
        const track = vi.spyOn(ActiveConversionsComponent.prototype, 'track').mockImplementation(() => {});
        vi.mocked(apiService.uploadAndConvert).mockResolvedValueOnce({ success: true, conversionId: 'job' });
        chooseFile();
        convert.click();
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(track.mock.calls).toEqual([['job']]);
        track.mockRestore();
    });

    it.each(['files', 'theme'])('leaves focus alone if the user moved to %s during upload', async destination => {
        vi.mocked(apiService.uploadAndConvert).mockResolvedValueOnce({ success: false });
        chooseFile();
        submitWithFocus();
        if (destination === 'files') app.activateTab('files');
        else document.getElementById('theme-toggle')!.focus();
        const active = document.activeElement;
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(document.activeElement).toBe(active);
    });

    it('does not move focus after an unfocused click or carry a Convert failure into Library', async () => {
        vi.mocked(apiService.uploadAndConvert).mockResolvedValueOnce({ success: false, error: 'Rejected' });
        chooseFile();
        document.getElementById('upload-clear-btn')!.blur();
        convert.click();
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(document.activeElement).toBe(document.body);
        expect(feedback.textContent).toContain('Rejected');
        app.activateTab('files');
        const notice = document.getElementById('library-submission')!;
        expect(notice.textContent).toBe('');
        expect(notice.classList.contains('sr-only')).toBe(true);
    });

    it('keeps live text mounted separately from the dismiss control', () => {
        for (const area of [feedback, messages, document.getElementById('library-submission')!]) {
            expect(area.hasAttribute('aria-live')).toBe(false);
            expect(area.classList.contains('hidden')).toBe(false);
            expect(area.querySelector('[role=status]')?.textContent).toBe('');
            expect(area.querySelector('[role=alert]')?.textContent).toBe('');
        }
        const alert = feedback.querySelector('[role=alert]')!;
        chooseFile(new File(['text'], 'bad.txt', { type: 'text/plain' }));
        expect(alert.textContent).toContain('bad.txt');
        const dismiss = feedback.querySelector('button')!;
        expect(dismiss.closest('[role=alert], [role=status]')).toBeNull();
        dismiss.click();
        expect(feedback.querySelector('[role=alert]')).toBe(alert);
        expect(alert.textContent).toBe('');
    });

    it('leaves unchanged live labels intact when selecting, clearing and switching sources', () => {
        const action = convert.querySelector('[aria-live]')!;
        const load = document.querySelector('#load-videos-btn[aria-live]')!;
        const actionText = action.firstChild;
        const loadText = load.firstChild;
        chooseFile();
        document.getElementById('upload-clear-btn')!.click();
        switchSource.click();
        switchSource.click();
        expect(action.firstChild).toBe(actionText);
        expect(load.firstChild).toBe(loadText);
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
        const replacement = new File(['other'], 'replacement.mp4', { type: 'video/mp4' });
        const source = document.querySelector('#upload-source-section')!;
        source.dispatchEvent(new Event('dragover'));
        expect(source.classList.contains('dragover')).toBe(false);
        source.dispatchEvent(
            Object.assign(new Event('drop'), { dataTransfer: { files: [replacement] } })
        );
        expect(document.querySelector('#upload-file-name')?.textContent).toBe(file.name);
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(convert.textContent).toContain('Convert to MP4');
        expect(convert.disabled).toBe(false);
        expect(feedback.textContent).toContain('Try again');
        expect(messages.textContent).toBe('');
        convert.click();
        expect(feedback.textContent).toBe('');
        await vi.waitFor(() => expect(convert.disabled).toBe(true));
        expect(apiService.uploadAndConvert).toHaveBeenLastCalledWith(file,
            expect.objectContaining({ targetFormat: 'mp4', removeSound: true }), expect.any(Function));
        expect(document.querySelector<HTMLElement>('#upload-file-info')?.hidden).toBe(true);
        expect(messages.textContent).toContain('Converting ocean.mp4');
        expect(window.scrollTo).not.toHaveBeenCalled();
        chooseFile();
        expect(messages.textContent).toBe('');
    });

    it('does not upload a video that was chosen before the page knew that it is too large', async () => {
        chooseFile();
        const server = vi.mocked(apiService.getServerConfig);
        server.mockResolvedValueOnce({ defaultDriveFolderId: '', maxUploadSizeBytes: file.size - 1 });
        await app.loadDefaultFolder('startup');
        convert.click();
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(apiService.uploadAndConvert).not.toHaveBeenCalled();
        expect(feedback.querySelector('[role=alert]')?.textContent).toContain('too large');
        expect(document.querySelector('#upload-file-name')?.textContent).toBe(file.name);
    });

    it('clears rejected-file feedback during upload and shows network failures inline until replacement', async () => {
        vi.mocked(apiService.uploadAndConvert).mockRejectedValueOnce(new Error('Network failure'));
        chooseFile();
        chooseFile(new File(['text'], 'bad.txt', { type: 'text/plain' }));
        expect(feedback.textContent).toContain('bad.txt');
        convert.click();
        expect(feedback.textContent).toBe('');
        expect(messages.textContent).toBe('');
        expect(convert.textContent).toContain('Uploading');
        await vi.waitFor(() => expect(feedback.querySelector('[role=alert]')?.textContent).toContain('Network failure'));
        expect(messages.textContent).toBe('');
        chooseFile(new File(['other'], 'another.mp4', { type: 'video/mp4' }));
        expect(feedback.textContent).toBe('');
    });

    it.each(['rejection', 'response'])('shows pending uploads and %s failures in Library', async outcome => {
        const upload = vi.mocked(apiService.uploadAndConvert);
        if (outcome === 'rejection') upload.mockRejectedValueOnce(new Error('Too large'));
        else upload.mockResolvedValueOnce({ success: false, error: 'Too large' });
        chooseFile();
        convert.click();
        app.activateTab('files');
        const library = document.querySelector('#files-panel')!;
        expect(library.querySelector('[role=status]')?.textContent).toContain('Uploading ocean.mp4');
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(library.querySelector('[role=status]')?.textContent).toBe('');
        expect(library.querySelector('[role=alert]')?.textContent).toContain('ocean.mp4');
        expect(library.querySelector('[role=alert]')?.textContent).toContain('Convert');
        app.activateTab('convert');
        expect(library.querySelector('[role=alert]')?.textContent).toBe('');
        expect(feedback.textContent).toContain('Too large');
        expect(messages.textContent).toBe('');
    });

    it.each(['files', 'convert'])('ignores header focus on %s when dismissing a source failure', async tab => {
        vi.mocked(apiService.uploadAndConvert).mockResolvedValueOnce({ success: false });
        chooseFile();
        convert.click();
        app.activateTab(tab);
        document.querySelector<HTMLButtonElement>(`[data-tab=${tab}]`)!.focus();
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        app.activateTab('convert');
        const remove = document.getElementById('upload-clear-btn')!;
        remove.focus();
        const dismiss = feedback.querySelector('button')!;
        dismiss.focus();
        dismiss.dispatchEvent(new FocusEvent('focus', { relatedTarget: null }));
        dismiss.click();
        expect(document.activeElement).toBe(remove);
    });

    it('removes pending Library feedback on success and clears the success on source switch', async () => {
        vi.mocked(apiService.uploadAndConvert).mockResolvedValueOnce({ success: true });
        chooseFile();
        vi.useFakeTimers();
        try {
            convert.click();
            app.activateTab('files');
            app.activateTab('convert');
            app.activateTab('files');
            vi.advanceTimersByTime(60000);
            expect(document.querySelector('#files-panel [role=status]')?.textContent).toContain('Uploading');
        } finally {
            vi.useRealTimers();
        }
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(document.querySelector('#files-panel [role=status]')?.textContent).toBe('');
        expect(messages.textContent).toContain('Converting ocean.mp4');
        app.activateTab('convert');
        switchSource.click();
        expect(messages.textContent).toBe('');
    });

    it('switches to a Drive batch, submits both videos and returns to an empty device picker', async () => {
        vi.mocked(apiService.listVideos).mockResolvedValue([
            { id: 'first', name: 'one.mp4' }, { id: 'second', name: 'two.webm' },
        ]);
        chooseFile();
        expect(switchSource.closest('nav')).toBeNull();
        expect(switchSource.title).toBe('Google Drive');
        expect(switchSource.getAttribute('aria-controls')?.split(' ')).toEqual([
            'upload-source-section', 'drive-source-section', 'drive-video-list-section',
        ]);
        expect(switchSource.getAttribute('aria-pressed')).toBe('false');
        switchSource.click();
        expect(switchSource.getAttribute('aria-pressed')).toBe('true');
        expect(switchSource.textContent?.trim()).toBe('Google Drive');
        expect(document.activeElement).toBe(folder);
        expect(convert.disabled).toBe(true);
        folder.value = 'abcdefghijklmnopqrstuv';
        await app.loadVideosFromDrive();
        document.querySelector<HTMLButtonElement>('#select-all-btn')!.click();
        expect(convert.textContent).toContain('Convert 2 to MOV');
        folder.value = '';
        await app.loadVideosFromDrive();
        expect(feedback.textContent).toContain('valid Google Drive folder');
        submitWithFocus();
        expect(convert.textContent).toContain('Starting');
        expect(feedback.textContent).toBe('');
        expect(messages.textContent).toBe('');
        document.querySelector<HTMLElement>('#video-list tbody tr')!.dispatchEvent(new MouseEvent('click'));
        expect(document.querySelectorAll('.video-checkbox:checked')).toHaveLength(2);
        await vi.waitFor(() => expect(convert.disabled).toBe(true));
        expect(apiService.convertFromDrive).toHaveBeenCalledTimes(2);
        expect(document.activeElement).toBe(folder);
        expect(messages.textContent).toContain('Started 2 Drive conversions');
        expect(feedback.textContent).toBe('');
        expect(window.scrollTo).not.toHaveBeenCalled();
        switchSource.click();
        expect(switchSource.getAttribute('aria-pressed')).toBe('false');
        expect(document.querySelector<HTMLElement>('#upload-dropzone')?.hidden).toBe(false);
        expect(document.querySelector('#video-list')?.childElementCount).toBe(0);
    });

    it('reports a partial batch in Library and retries only the failed Drive videos', async () => {
        switchSource.click();
        folder.value = 'abcdefghijk';
        vi.mocked(apiService.listVideos).mockResolvedValueOnce([
            { id: 'first', name: 'one.mp4' }, { id: 'second', name: 'two.webm' },
            { id: 'third', name: 'three.mov' },
        ]);
        await app.loadVideosFromDrive();
        document.querySelector<HTMLButtonElement>('#select-all-btn')!.click();
        const start = vi.mocked(apiService.convertFromDrive)
            .mockResolvedValueOnce({ success: false, error: 'Access denied' })
            .mockResolvedValueOnce({ success: true, conversionId: 'job-of-second' })
            .mockRejectedValueOnce(new Error('Quota exceeded'));
        const track = vi.spyOn(ActiveConversionsComponent.prototype, 'track').mockImplementation(() => {});
        convert.click();
        app.activateTab('files');
        expect(document.querySelector('#files-panel [role=status]')?.textContent).toContain('Starting Drive');
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(document.querySelector('#files-panel [role=alert]')?.textContent).toContain('2 failed');
        expect(track.mock.calls).toEqual([['job-of-second']]);
        app.activateTab('convert');
        expect(feedback.querySelector('.warning')?.textContent).toContain('one.mp4: Access denied');
        expect(messages.textContent).toBe('');
        expect(convert.textContent).toContain('Convert 2 to MOV');
        expect(document.querySelector('.selection-counter')?.textContent).toBe('2 videos selected');
        expect(document.querySelector<HTMLInputElement>('#header-checkbox')!.indeterminate).toBe(true);
        expect(Array.from(document.querySelectorAll<HTMLElement>('tr.selected .video-checkbox:checked'),
            box => box.dataset.id)).toEqual(['first', 'third']);
        expect(document.querySelectorAll('.video-checkbox:checked')).toHaveLength(2);

        start.mockClear();
        convert.click();
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        expect(start.mock.calls.map(([request]) => request.fileId)).toEqual(['first', 'third']);
        expect(document.querySelectorAll('.video-checkbox:checked')).toHaveLength(0);
        expect(convert.disabled).toBe(true);
        expect(feedback.textContent).toBe('');
    });

    it('keeps a failed batch visible when an earlier folder refresh fails late', async () => {
        switchSource.click();
        folder.value = 'abcdefghijk';
        let failRefresh!: (error: Error) => void;
        vi.mocked(apiService.listVideos)
            .mockResolvedValueOnce([{ id: 'first', name: 'one.mp4' }])
            .mockReturnValueOnce(new Promise((_, reject) => { failRefresh = reject; }));
        await app.loadVideosFromDrive();
        document.querySelector<HTMLButtonElement>('#select-all-btn')!.click();
        const refresh = app.loadVideosFromDrive();
        vi.mocked(apiService.convertFromDrive).mockRejectedValueOnce(new Error('Quota exceeded'));
        const counter = document.querySelector('.selection-counter')!;
        const countText = counter.firstChild;
        submitWithFocus();
        await vi.waitFor(() => expect(switchSource.disabled).toBe(false));
        failRefresh(new Error('Old folder failure'));
        await refresh;
        expect(counter.firstChild).toBe(countText);
        expect(document.activeElement).toBe(convert);
        expect(convert.disabled).toBe(false);
        expect(document.querySelectorAll('.video-checkbox:checked')).toHaveLength(1);
        expect(feedback.querySelector('.error')?.textContent).toContain('one.mp4: Quota exceeded');
        expect(document.querySelector<HTMLButtonElement>('#load-videos-btn')!.disabled).toBe(false);
    });

    it('keeps shared progress after the controls on both pages', () => {
        const progress = document.querySelector('main > #active-conversions')!;
        for (const panel of document.querySelectorAll('.tab-panel')) {
            expect(panel.compareDocumentPosition(progress) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
        }
    });

    it('preserves the current clip on a round trip through the Library', () => {
        chooseFile();
        app.activateTab('files');
        expect(document.querySelector('nav [aria-current]')?.textContent?.trim()).toBe('Library');
        expect(switchSource.hidden).toBe(true);
        expect(apiService.listFiles).toHaveBeenCalledOnce();
        app.activateTab('convert');
        expect(document.querySelector('nav [aria-current]')?.textContent?.trim()).toBe('Convert');
        expect(switchSource.hidden).toBe(false);
        expect(convert.disabled).toBe(false);
        expect(document.querySelector('#upload-file-name')?.textContent).toBe(file.name);
    });

    it('returns focus to the folder field when dismissing a validation error from Load videos', () => {
        switchSource.click();
        const load = document.querySelector<HTMLButtonElement>('#load-videos-btn')!;
        load.focus();
        load.click();
        const dismiss = feedback.querySelector('button')!;
        dismiss.focus();
        dismiss.click();
        expect(document.activeElement).toBe(folder);
    });

    it('clears Drive feedback when returning to the device picker', async () => {
        switchSource.click();
        await app.loadVideosFromDrive();
        expect(feedback.textContent).toContain('valid Google Drive folder');
        switchSource.click();
        expect(feedback.textContent).toBe('');
    });

    it('keeps folder validation and load feedback with the field and clears it on retry', async () => {
        switchSource.click();
        await app.loadVideosFromDrive();
        expect(feedback.textContent).toContain('valid Google Drive folder');
        expect(folder.getAttribute('aria-describedby')).toBe('folder-hint source-message-text');
        expect(document.getElementById('source-message-text')?.textContent)
            .toBe(feedback.querySelector('[role=alert]')?.textContent);
        expect(document.activeElement).toBe(folder);

        folder.value = 'abcdefghijk';
        vi.mocked(apiService.listVideos).mockRejectedValueOnce(new Error('Access denied')).mockResolvedValueOnce([]);
        const pending = app.loadVideosFromDrive();
        expect(feedback.textContent).toBe('');
        expect(document.querySelector('#load-videos-btn')?.textContent).toContain('Loading');
        await pending;
        expect(feedback.querySelector('[role=alert]')?.textContent).toContain('Access denied');
        expect(messages.textContent).toBe('');
        await app.loadVideosFromDrive();
        expect(feedback.textContent).toBe('');
    });

    it('keeps a rejected file beside the picker and clears the error on source change', () => {
        const input = document.querySelector<HTMLInputElement>('#file-upload')!;
        chooseFile(new File(['text'], 'bad.txt', { type: 'text/plain' }));
        expect(feedback.textContent).toContain('bad.txt');
        expect(input.getAttribute('aria-describedby')).toBe('source-message-text');
        expect(document.getElementById('source-message-text')?.textContent)
            .toBe(feedback.querySelector('[role=alert]')?.textContent);
        expect(messages.textContent).toBe('');
        switchSource.click();
        expect(feedback.textContent).toBe('');
    });

    it('ignores a Drive folder response after the user resets the source', async () => {
        switchSource.click();
        folder.value = 'abcdefghijk';
        vi.mocked(apiService.listVideos).mockResolvedValue([{ id: 'old', name: 'old.mp4' }]);
        const loading = app.loadVideosFromDrive();
        switchSource.click();
        switchSource.click();
        await loading;
        expect(document.querySelector('#video-list')?.textContent).toBe('');
        expect(convert.disabled).toBe(true);
    });

    it.each(['success', 'failure'])('ignores a late folder %s after an invalid Enter', async outcome => {
        switchSource.click();
        folder.value = 'first';
        const list = vi.mocked(apiService.listVideos);
        list.mockResolvedValueOnce([{ id: 'keep', name: 'keep.mp4' }]);
        await app.loadVideosFromDrive();
        document.querySelector<HTMLInputElement>('.video-checkbox')!.click();

        folder.value = 'second';
        if (outcome === 'success') list.mockResolvedValueOnce([{ id: 'stale', name: 'stale.mp4' }]);
        else list.mockRejectedValueOnce(new Error('stale failure'));
        const pending = app.loadVideosFromDrive();
        folder.value = '';
        folder.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
        const load = document.querySelector<HTMLButtonElement>('#load-videos-btn')!;
        expect(load.disabled).toBe(false);
        expect(load.textContent).toBe('Load videos');
        await pending;
        expect(feedback.textContent).toContain('valid Google Drive folder');
        expect(document.querySelector<HTMLInputElement>('.video-checkbox:checked')?.dataset.id).toBe('keep');
        expect(convert.disabled).toBe(false);
    });

    it('keeps a newer Drive load busy when an earlier load fails after reset', async () => {
        switchSource.click();
        const load = document.querySelector<HTMLButtonElement>('#load-videos-btn')!;
        let finish!: () => void;
        vi.mocked(apiService.listVideos)
            .mockRejectedValueOnce(new Error('stale failure'))
            .mockReturnValueOnce(new Promise(resolve => { finish = () => resolve([]); }));
        folder.value = 'abcdefghijk';
        const first = app.loadVideosFromDrive();
        const reset = app.handleResetFolderId();
        folder.value = 'lmnopqrstuv';
        const second = app.loadVideosFromDrive();
        await Promise.all([first, reset]);
        expect(load.disabled).toBe(true);
        expect(load.textContent).toContain('Loading');
        expect(feedback.textContent).toBe('');
        finish();
        await second;
        expect(load.disabled).toBe(false);
    });

    it('restores the server default when the reset is still current', async () => {
        switchSource.click();
        folder.value = 'old-folder';
        vi.mocked(apiService.getServerConfig).mockResolvedValueOnce({ defaultDriveFolderId: 'server', maxUploadSizeBytes: 1000 });
        await app.handleResetFolderId();
        expect(folder.value).toBe('server');
    });

    it.each(['initial load', 'reset'])('preserves a typed folder during %s', async action => {
        switchSource.click();
        vi.mocked(apiService.getServerConfig).mockResolvedValueOnce({ defaultDriveFolderId: 'server', maxUploadSizeBytes: 1000 });
        const pending = action === 'reset' ? app.handleResetFolderId() : app.loadDefaultFolder('startup');
        folder.value = 'my-new-folder';
        await pending;
        expect(folder.value).toBe('my-new-folder');
    });

    it.each(['success', 'failure'])('ignores reset %s after leaving Drive', async outcome => {
        switchSource.click();
        const config = vi.mocked(apiService.getServerConfig);
        if (outcome === 'success') config.mockResolvedValueOnce({ defaultDriveFolderId: 'server', maxUploadSizeBytes: 1000 });
        else config.mockRejectedValueOnce(new Error('stale reset'));
        const pending = app.handleResetFolderId();
        switchSource.click();
        await pending;
        expect(folder.value).toBe('');
        expect(feedback.textContent).toBe('');
        expect(messages.textContent).toBe('');
    });
});
