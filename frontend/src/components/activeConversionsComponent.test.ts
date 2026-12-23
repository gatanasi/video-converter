import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ActiveConversionsComponent } from './activeConversionsComponent';
import apiService from '../api/apiService.js';
import { ConversionStatus } from '../types';

vi.mock('../api/apiService.js', () => ({
    default: {
        isActiveConversionStreamSupported: vi.fn(),
        connectActiveConversionsStream: vi.fn(),
        listActiveConversions: vi.fn(),
        getConversionStatus: vi.fn(),
        abortConversion: vi.fn(),
    },
}));

type StreamCallbacks = {
    onConnected: (activeIds: string[]) => void;
    onStatus: (status: ConversionStatus) => void;
    onRemoval: (conversionId: string) => void;
    onError?: (error: Event | Error) => void;
};

function runningStatus(overrides: Partial<ConversionStatus> = {}): ConversionStatus {
    return {
        id: 'conv-1',
        state: 'running',
        progress: 40,
        format: 'mp4',
        quality: 'default',
        fileName: 'movie.avi',
        ...overrides,
    };
}

describe('ActiveConversionsComponent (SSE mode)', () => {
    let container: HTMLElement;
    let messageContainer: HTMLElement;
    let callbacks: StreamCallbacks;
    let unsubscribe: ReturnType<typeof vi.fn<() => void>>;
    let onConversionComplete: ReturnType<typeof vi.fn<() => void>>;
    let component: ActiveConversionsComponent;

    beforeEach(() => {
        vi.useFakeTimers();
        document.body.innerHTML = '';
        container = document.createElement('div');
        container.classList.add('hidden');
        messageContainer = document.createElement('div');
        document.body.append(container, messageContainer);

        unsubscribe = vi.fn<() => void>();
        vi.mocked(apiService.isActiveConversionStreamSupported).mockReturnValue(true);
        vi.mocked(apiService.connectActiveConversionsStream).mockImplementation((cb) => {
            callbacks = cb;
            return unsubscribe;
        });

        onConversionComplete = vi.fn<() => void>();
        component = new ActiveConversionsComponent({
            container,
            messageContainer,
            onConversionComplete,
        });
    });

    afterEach(() => {
        component.destroy();
        vi.useRealTimers();
    });

    it('stays hidden while there are no conversions', () => {
        expect(container.classList.contains('hidden')).toBe(true);
    });

    it('shows a progress item when a conversion status arrives', () => {
        callbacks.onStatus(runningStatus());

        expect(container.classList.contains('hidden')).toBe(false);
        const item = container.querySelector<HTMLElement>('.multi-progress-item')!;
        expect(item.dataset.id).toBe('conv-1');
        expect(item.querySelector('.multi-progress-label')?.textContent).toBe('movie → MP4 · Default Quality');
        expect(item.querySelector('.multi-progress-percent')?.textContent).toBe('40%');
        expect(item.querySelector('.abort-button')).not.toBeNull();
    });

    it('updates progress for subsequent statuses', () => {
        callbacks.onStatus(runningStatus());
        callbacks.onStatus(runningStatus({ progress: 80 }));

        const bar = container.querySelector<HTMLElement>('.multi-progress-bar')!;
        expect(bar.style.width).toBe('80%');
        expect(container.querySelectorAll('.multi-progress-item')).toHaveLength(1);
    });

    it('adds a download link on completion and removes the item after the delay', () => {
        callbacks.onStatus(runningStatus());
        callbacks.onStatus(runningStatus({
            state: 'done',
            progress: 100,
            downloadUrl: '/download/movie.mp4',
        }));

        const item = container.querySelector<HTMLElement>('.multi-progress-item')!;
        expect(item.dataset.state).toBe('done');
        expect(item.querySelector('.abort-button')).toBeNull();
        const link = item.querySelector<HTMLAnchorElement>('.multi-progress-download')!;
        expect(link.getAttribute('href')).toBe('/download/movie.mp4');
        expect(onConversionComplete).toHaveBeenCalled();

        vi.advanceTimersByTime(10000);
        expect(container.querySelector('.multi-progress-item')).toBeNull();
        expect(container.classList.contains('hidden')).toBe(true);
    });

    it('shows why a conversion failed until the user dismisses it', () => {
        callbacks.onStatus(runningStatus());
        callbacks.onStatus(runningStatus({
            state: 'failed',
            error: 'ffmpeg exploded',
        }));

        const item = container.querySelector<HTMLElement>('.multi-progress-item')!;
        expect(item.dataset.state).toBe('failed');
        expect(item.querySelector('.multi-progress-error')?.textContent).toBe('ffmpeg exploded');

        vi.advanceTimersByTime(3600000);
        callbacks.onRemoval('conv-1'); // The server forgets it after an hour
        expect(item.querySelector('.multi-progress-error')?.textContent).toBe('ffmpeg exploded');

        const dismiss = item.querySelector('button')!;
        expect(dismiss.getAttribute('aria-label')).toBe('Dismiss movie.avi');
        vi.mocked(apiService.abortConversion).mockClear();
        dismiss.click();
        expect(apiService.abortConversion).not.toHaveBeenCalled();
        expect(container.classList.contains('hidden')).toBe(true);
    });

    it('can dismiss a conversion that failed while the user tried to abort it', async () => {
        vi.spyOn(console, 'error').mockImplementation(() => {});
        vi.mocked(apiService.abortConversion).mockReturnValue(new Promise(() => {}));
        callbacks.onStatus(runningStatus());
        const button = container.querySelector<HTMLButtonElement>('.abort-button')!;
        button.click();
        callbacks.onStatus(runningStatus({ state: 'failed', error: 'ffmpeg exploded' }));
        button.click();
        expect(container.querySelector('.multi-progress-item')).toBeNull();
    });

    // The stream merges events that a client has not read yet, so the first one may be the last.
    it('shows how a conversion ended that it did not see before', () => {
        callbacks.onStatus(runningStatus({ state: 'failed', error: 'File not found' }));
        expect(container.querySelector('.multi-progress-error')?.textContent).toBe('File not found');
        callbacks.onStatus(runningStatus({ id: 'conv-2', state: 'done', progress: 100 }));
        expect(container.querySelectorAll('.multi-progress-item')).toHaveLength(2);
        expect(onConversionComplete).toHaveBeenCalledOnce();
    });

    it('says so when the server has forgotten a conversion that seemed active', () => {
        callbacks.onStatus(runningStatus());
        callbacks.onRemoval('conv-1');
        expect(container.querySelector('.multi-progress-item')?.textContent).toContain('Library');
    });

    describe('after the connection was lost', () => {
        const server = vi.mocked(apiService);
        const item = (id: string) => container.querySelector<HTMLElement>(`[data-id=${id}]`);

        beforeEach(() => {
            vi.spyOn(console, 'warn').mockImplementation(() => {});
            vi.spyOn(console, 'error').mockImplementation(() => {});
            server.listActiveConversions.mockReset().mockResolvedValue([runningStatus({ progress: 50 })]);
            server.getConversionStatus.mockReset();
            callbacks.onConnected([]);
            callbacks.onStatus(runningStatus());
        });

        it('polls until the stream is back', async () => {
            callbacks.onError!(new Event('error'));
            await vi.advanceTimersByTimeAsync(0);
            expect(container.querySelector('.multi-progress-percent')?.textContent).toBe('50%');
            await vi.advanceTimersByTimeAsync(10000);
            const requests = server.listActiveConversions.mock.calls.length;
            expect(requests).toBeGreaterThan(3);

            callbacks.onError!(new Event('error')); // Another failed attempt changes nothing
            await vi.advanceTimersByTimeAsync(0);
            expect(server.listActiveConversions).toHaveBeenCalledTimes(requests);

            callbacks.onConnected(['conv-1']);
            await vi.advanceTimersByTimeAsync(60000);
            expect(server.listActiveConversions).toHaveBeenCalledTimes(requests);
            expect(server.getConversionStatus).not.toHaveBeenCalled();
            expect(item('conv-1')?.dataset.state).toBe('running');
        });

        it('asks how the conversions ended that are not active any more', async () => {
            callbacks.onStatus(runningStatus({ id: 'conv-2' }));
            server.getConversionStatus.mockImplementation(async id => runningStatus({
                id, state: 'done', progress: 100, downloadUrl: '/download/movie.mp4',
            }));
            callbacks.onConnected(['conv-1']);
            await vi.advanceTimersByTimeAsync(0);
            expect(server.getConversionStatus.mock.calls).toEqual([['conv-2']]);
            expect(item('conv-1')?.dataset.state).toBe('running');
            expect(item('conv-2')?.dataset.state).toBe('done');
            expect(item('conv-2')?.querySelector('.multi-progress-download')).not.toBeNull();
            expect(onConversionComplete).toHaveBeenCalledOnce();
        });

        it('refreshes the files if the server has already forgotten the conversion', async () => {
            server.getConversionStatus.mockResolvedValue(null);
            callbacks.onConnected([]);
            await vi.advanceTimersByTimeAsync(0);
            expect(item('conv-1')?.textContent).toContain('Library');
            expect(item('conv-1')?.querySelector('button')?.title).toBe('Dismiss');
            expect(onConversionComplete).toHaveBeenCalledOnce();
        });

        it('keeps asking until it gets an answer', async () => {
            server.getConversionStatus.mockRejectedValueOnce(new Error('Bad Gateway'))
                .mockResolvedValue(runningStatus({ state: 'failed', error: 'it broke' }));
            callbacks.onConnected([]);
            await vi.advanceTimersByTimeAsync(0);
            expect(item('conv-1')?.dataset.state).toBe('running');
            await vi.advanceTimersByTimeAsync(2000);
            expect(item('conv-1')?.dataset.state).toBe('failed');
            await vi.advanceTimersByTimeAsync(5000);
            expect(server.getConversionStatus).toHaveBeenCalledTimes(2);
        });

        it('does not ask about conversions whose end it has seen', async () => {
            callbacks.onStatus(runningStatus({ state: 'aborted' }));
            callbacks.onConnected([]);
            await vi.advanceTimersByTimeAsync(0);
            expect(server.getConversionStatus).not.toHaveBeenCalled();
        });

        it('ignores a list that is older than the new connection', async () => {
            let answer!: (list: ConversionStatus[]) => void;
            server.listActiveConversions.mockReturnValue(new Promise(resolve => { answer = resolve; }));
            callbacks.onError!(new Event('error'));
            callbacks.onConnected(['conv-1']);
            answer([runningStatus({ id: 'ended-meanwhile' })]);
            await vi.advanceTimersByTimeAsync(0);
            expect(item('ended-meanwhile')).toBeNull();
            expect(item('conv-1')?.dataset.state).toBe('running');
        });
    });

    it.each([
        ['queued', 'Queued'],
        ['downloading', 'Downloading…'],
        ['finalizing', 'Finishing…'],
    ] as const)('says that a conversion is %s and lets the user abort it', async (state, label) => {
        vi.mocked(apiService.abortConversion).mockResolvedValue({ success: true });
        callbacks.onStatus(runningStatus({ state, progress: 0 }));

        expect(container.querySelector('.multi-progress-percent')?.textContent).toBe(label);
        container.querySelector<HTMLButtonElement>('.abort-button')!.click();
        expect(apiService.abortConversion).toHaveBeenCalledWith('conv-1');
    });

    it('shows the percentage again once the conversion runs', () => {
        callbacks.onStatus(runningStatus({ state: 'queued', progress: 0 }));
        callbacks.onStatus(runningStatus({ progress: 3 }));
        expect(container.querySelector('.multi-progress-percent')?.textContent).toBe('3%');
        expect(container.querySelectorAll('.multi-progress-item')).toHaveLength(1);
    });

    describe('aborting', () => {
        const aborted = runningStatus({ state: 'aborted', progress: 0, error: 'Conversion aborted by user' });
        let item: HTMLElement;
        let button: HTMLButtonElement;

        beforeEach(() => {
            callbacks.onStatus(runningStatus());
            item = container.querySelector('.multi-progress-item')!;
            button = item.querySelector('.abort-button')!;
        });

        function expectAborted() {
            expect(item.dataset.state).toBe('aborted');
            expect(item.querySelector('.multi-progress-percent')?.textContent).toBe('Aborted');
            expect(item.querySelector('.multi-progress-error')).toBeNull();
            expect(item.querySelector('.abort-button')).toBeNull();
            expect(onConversionComplete).not.toHaveBeenCalled();
            vi.advanceTimersByTime(5000);
            expect(item.isConnected).toBe(false);
        }

        it('shows no error when the event arrives before the answer', async () => {
            let answer!: () => void;
            vi.mocked(apiService.abortConversion)
                .mockReturnValue(new Promise(resolve => { answer = () => resolve({ success: true }); }));
            button.click();
            callbacks.onStatus(aborted);
            answer();
            await vi.advanceTimersByTimeAsync(0);
            expectAborted();
        });

        it('shows no error when the event arrives after the answer', async () => {
            vi.mocked(apiService.abortConversion).mockResolvedValue({ success: true });
            button.click();
            await vi.advanceTimersByTimeAsync(0);
            callbacks.onStatus(aborted);
            expectAborted();
        });

        it('shows no error when somebody else aborts the conversion', () => {
            callbacks.onStatus(aborted);
            expectAborted();
        });

        it('asks the server only once and can be repeated if it fails', async () => {
            vi.spyOn(console, 'error').mockImplementation(() => {});
            vi.mocked(apiService.abortConversion).mockClear().mockRejectedValue(new Error('Server busy'));
            button.click();
            button.click();
            expect(apiService.abortConversion).toHaveBeenCalledOnce();
            await vi.advanceTimersByTimeAsync(0);
            expect(messageContainer.textContent).toContain('Server busy');
            expect(item.dataset.state).toBe('running');
            expect(button.disabled).toBe(false);
        });
    });

    it('unsubscribes from the stream on destroy', () => {
        component.destroy();
        expect(unsubscribe).toHaveBeenCalled();
    });
});

describe('ActiveConversionsComponent (polling)', () => {
    const server = vi.mocked(apiService);
    let container: HTMLElement;
    let onConversionComplete: ReturnType<typeof vi.fn<() => void>>;
    let component: ActiveConversionsComponent;
    const row = () => container.querySelector<HTMLElement>('.multi-progress-item');

    beforeEach(async () => {
        vi.useFakeTimers();
        vi.spyOn(console, 'error').mockImplementation(() => {});
        container = document.createElement('div');
        server.isActiveConversionStreamSupported.mockReturnValue(false);
        server.listActiveConversions.mockReset().mockResolvedValue([runningStatus({ progress: 10 })]);
        server.getConversionStatus.mockReset();
        onConversionComplete = vi.fn<() => void>();
        component = new ActiveConversionsComponent({
            container,
            messageContainer: document.createElement('div'),
            onConversionComplete,
        });
        await vi.advanceTimersByTimeAsync(0);
    });

    afterEach(() => {
        component.destroy();
        vi.useRealTimers();
    });

    it('takes the progress of all conversions from the list', async () => {
        expect(container.classList.contains('hidden')).toBe(false);
        expect(row()?.querySelector('.multi-progress-percent')?.textContent).toBe('10%');
        server.listActiveConversions.mockResolvedValue([runningStatus({ progress: 55 })]);
        await vi.advanceTimersByTimeAsync(2000);
        expect(row()?.querySelector('.multi-progress-percent')?.textContent).toBe('55%');
        expect(server.getConversionStatus).not.toHaveBeenCalled();
    });

    it('shows how a conversion ended once it is not in the list any more', async () => {
        server.listActiveConversions.mockResolvedValue([]);
        server.getConversionStatus.mockResolvedValue(
            runningStatus({ state: 'done', progress: 100, downloadUrl: '/download/movie.mp4' }));
        await vi.advanceTimersByTimeAsync(2000);
        expect(row()?.dataset.state).toBe('done');
        expect(row()?.querySelector('.multi-progress-download')).not.toBeNull();
        expect(onConversionComplete).toHaveBeenCalledOnce();

        await vi.advanceTimersByTimeAsync(9000);
        expect(row()).not.toBeNull();
        await vi.advanceTimersByTimeAsync(1000);
        expect(row()).toBeNull();
        expect(server.getConversionStatus).toHaveBeenCalledOnce();
        expect(onConversionComplete).toHaveBeenCalledOnce();
    });

    it('keeps the rows while the server does not answer', async () => {
        server.listActiveConversions.mockRejectedValue(new Error('Failed to fetch'));
        await vi.advanceTimersByTimeAsync(20000);
        expect(row()?.dataset.state).toBe('running');
    });

    it('shows a new conversion even if it ends before the next list', async () => {
        server.getConversionStatus.mockImplementation(async id =>
            runningStatus({ id, state: 'failed', error: 'File not found' }));
        component.track('fast');
        await vi.advanceTimersByTimeAsync(0);
        expect(container.querySelector('[data-id=fast]')?.textContent).toContain('File not found');
    });

    it('stops when it is destroyed', async () => {
        component.destroy();
        const requests = server.listActiveConversions.mock.calls.length;
        await vi.advanceTimersByTimeAsync(10000);
        expect(server.listActiveConversions).toHaveBeenCalledTimes(requests);
    });
});
