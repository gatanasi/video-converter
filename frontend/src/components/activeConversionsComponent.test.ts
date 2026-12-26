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

function answerLater<T = ConversionStatus | null>() {
    let resolve!: (answer: T) => void;
    const promise = new Promise<T>(resolvePromise => { resolve = resolvePromise; });
    return { promise, resolve };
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
        expect(item.dataset.state).toBe('failed');
        expect([...item.querySelectorAll('.multi-progress-error')].map(error => error.textContent))
            .toEqual(['ffmpeg exploded']);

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

    it.each(['done', 'failed', 'aborted', 'forgotten'] as const)('ignores what arrives after the end (%s)', state => {
        const end = runningStatus({
            state: state === 'forgotten' ? 'done' : state,
            error: 'ffmpeg exploded',
            downloadUrl: '/download/movie.mp4',
        });
        callbacks.onStatus(runningStatus());
        if (state === 'forgotten') callbacks.onRemoval('conv-1');
        else callbacks.onStatus(end);
        const row = container.querySelector<HTMLElement>('.multi-progress-item')!;
        const before = row.outerHTML;
        onConversionComplete.mockClear();

        callbacks.onStatus(runningStatus());
        callbacks.onStatus(end);
        callbacks.onRemoval('conv-1');

        expect(row.outerHTML).toBe(before);
        expect(onConversionComplete).not.toHaveBeenCalled();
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

    it('says nothing when the server forgets a conversion that the page never showed', () => {
        callbacks.onRemoval('unknown');
        expect(messageContainer.textContent).toBe('');
        expect(container.classList.contains('hidden')).toBe(true);
        expect(onConversionComplete).not.toHaveBeenCalled();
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

        it('asks again if the answer may be older than the end', async () => {
            const [first, second] = [answerLater(), answerLater()];
            server.getConversionStatus.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
            component.track('conv-1');
            component.track('fast'); // Has no row yet
            callbacks.onConnected([]);

            server.getConversionStatus.mockImplementation(async id => runningStatus({ id, state: 'done' }));
            first.resolve(runningStatus());
            second.resolve(runningStatus({ id: 'fast' }));
            await vi.advanceTimersByTimeAsync(0);
            expect(item('conv-1')?.dataset.state).toBe('done');
            expect(item('fast')?.dataset.state).toBe('done');
            expect(server.getConversionStatus).toHaveBeenCalledTimes(4);
            expect(onConversionComplete).toHaveBeenCalledTimes(2);
        });

        it('shows a new conversion even if the stream does not report it', async () => {
            server.getConversionStatus.mockResolvedValue(runningStatus({ id: 'new', state: 'queued' }));
            component.track('new');
            await vi.advanceTimersByTimeAsync(0);
            expect(item('new')?.dataset.state).toBe('queued');
        });

        it('says so when the server restarts before it tells anything about a new conversion', async () => {
            server.getConversionStatus.mockRejectedValueOnce(new Error('Bad Gateway')).mockResolvedValue(null);
            component.track('new');
            await vi.advanceTimersByTimeAsync(0);
            expect(messageContainer.textContent).toBe('');
            await vi.advanceTimersByTimeAsync(2000);
            expect(item('new')).toBeNull();
            expect(messageContainer.querySelector('.warning')?.textContent).toContain('Library');
            expect(onConversionComplete).toHaveBeenCalledOnce();
        });

        it('does not replace what the stream says by an older answer', async () => {
            const answer = answerLater();
            server.getConversionStatus.mockReturnValue(answer.promise);
            component.track('new');
            callbacks.onStatus(runningStatus({ id: 'new', state: 'downloading' }));
            answer.resolve(runningStatus({ id: 'new', state: 'queued' }));
            await vi.advanceTimersByTimeAsync(0);
            expect(item('new')?.dataset.state).toBe('downloading');
        });

        it('does not bring back a dismissed conversion', async () => {
            const failed = runningStatus({ state: 'failed', error: 'it broke' });
            const list = answerLater<ConversionStatus[]>();
            server.listActiveConversions.mockReturnValue(list.promise);
            server.getConversionStatus.mockRejectedValueOnce(new Error('Bad Gateway')).mockResolvedValue(failed);
            callbacks.onError!(new Event('error'));
            component.track('conv-1'); // Fails, and is repeated later
            await vi.advanceTimersByTimeAsync(0);

            callbacks.onStatus(failed);
            item('conv-1')!.querySelector('button')!.click();
            list.resolve([runningStatus()]);
            await vi.advanceTimersByTimeAsync(10000);
            expect(item('conv-1')).toBeNull();
            expect(server.getConversionStatus).toHaveBeenCalledOnce();
        });

        // The page may take a while to notice that the connection is gone
        it('shows a conversion that ended while nobody listened', async () => {
            server.listActiveConversions.mockResolvedValue([]);
            server.getConversionStatus.mockImplementation(async id =>
                runningStatus({ id, state: 'failed', error: 'File not found' }));
            component.track('fast');
            await vi.advanceTimersByTimeAsync(0);
            expect(item('fast')?.textContent).toContain('File not found');
        });

        it('asks for nothing after it is destroyed', async () => {
            const answer = answerLater();
            server.getConversionStatus.mockRejectedValueOnce(new Error('Bad Gateway')).mockReturnValue(answer.promise);
            component.track('conv-1'); // Fails, and is repeated later
            component.track('new');
            await vi.advanceTimersByTimeAsync(0);
            component.destroy();
            answer.resolve(runningStatus({ id: 'new' }));
            await vi.advanceTimersByTimeAsync(60000);
            expect(server.getConversionStatus).toHaveBeenCalledTimes(2);
            expect(item('new')).toBeNull();
        });

        it('ignores a list from before the last connection', async () => {
            const old = answerLater<ConversionStatus[]>();
            server.listActiveConversions.mockReturnValueOnce(old.promise);
            callbacks.onError!(new Event('error'));
            callbacks.onConnected(['conv-1']);
            callbacks.onError!(new Event('error')); // The connection is lost again
            await vi.advanceTimersByTimeAsync(0);
            expect(item('conv-1')?.querySelector('.multi-progress-percent')?.textContent).toBe('50%');

            old.resolve([runningStatus({ id: 'ended-meanwhile' })]);
            await vi.advanceTimersByTimeAsync(0);
            expect(item('ended-meanwhile')).toBeNull();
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
        vi.mocked(apiService.abortConversion).mockResolvedValue();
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
                .mockReturnValue(new Promise(resolve => { answer = resolve; }));
            button.click();
            callbacks.onStatus(aborted);
            answer();
            await vi.advanceTimersByTimeAsync(0);
            expectAborted();
        });

        it('shows no error when the event arrives after the answer', async () => {
            vi.mocked(apiService.abortConversion).mockResolvedValue();
            vi.mocked(apiService.getConversionStatus).mockReset().mockReturnValue(new Promise(() => {}));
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
            vi.mocked(apiService.getConversionStatus).mockReset().mockResolvedValue(runningStatus());
            button.click();
            button.click();
            expect(apiService.abortConversion).toHaveBeenCalledOnce();
            await vi.advanceTimersByTimeAsync(0);
            expect(messageContainer.textContent).toContain('Server busy');
            expect(item.dataset.state).toBe('running');
            expect(button.disabled).toBe(false);
        });

        it('shows no error if the conversion ended before the request failed', async () => {
            vi.spyOn(console, 'error').mockImplementation(() => {});
            vi.mocked(apiService.abortConversion).mockRejectedValue(new Error('Server busy'));
            button.click();
            callbacks.onStatus(runningStatus({ state: 'done' }));
            await vi.advanceTimersByTimeAsync(0);
            expect(item.dataset.state).toBe('done');
            expect(messageContainer.textContent).toBe('');
        });

        it('shows no error on a page that is being left', async () => {
            vi.spyOn(console, 'error').mockImplementation(() => {});
            vi.mocked(apiService.abortConversion).mockRejectedValue(new Error('Failed to fetch'));
            button.click();
            component.destroy();
            await vi.advanceTimersByTimeAsync(0);
            expect(messageContainer.textContent).toBe('');
        });

        // The stream may be lost without the browser knowing, so the page has to ask
        describe('shows how the conversion ended', () => {
            const server = vi.mocked(apiService);
            const done = runningStatus({ state: 'done' });

            beforeEach(() => {
                vi.spyOn(console, 'error').mockImplementation(() => {});
                server.abortConversion.mockResolvedValue();
                server.getConversionStatus.mockReset();
            });

            async function abort() {
                button.click();
                await vi.advanceTimersByTimeAsync(0);
            }

            function expectDone() {
                expect(item.dataset.state).toBe('done');
                expect(messageContainer.textContent).toBe('');
            }

            it('without another request', async () => {
                server.getConversionStatus.mockResolvedValue(done);
                await abort();
                expectDone();
            });

            it.each([
                ['the conversion is not active any more', () => callbacks.onConnected([])],
                ['the page has just started it', () => component.track('conv-1')],
            ])('while a status request is running because %s', async (_, ask) => {
                const old = answerLater();
                server.getConversionStatus.mockReturnValueOnce(old.promise).mockResolvedValue(done);
                ask();
                await abort();
                expect(button.disabled).toBe(false);
                old.resolve(runningStatus());
                await vi.advanceTimersByTimeAsync(0);
                expectDone();
            });

            it('while a status request waits to be repeated', async () => {
                server.getConversionStatus.mockRejectedValueOnce(new Error('Bad Gateway')).mockResolvedValue(done);
                callbacks.onConnected([]);
                await vi.advanceTimersByTimeAsync(0);
                await abort();
                expect(button.disabled).toBe(false);
                await vi.advanceTimersByTimeAsync(2000);
                expectDone();
            });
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

    it('waits for the answer before it asks again', async () => {
        const list = answerLater<ConversionStatus[]>();
        server.listActiveConversions.mockClear().mockReturnValueOnce(list.promise);
        await vi.advanceTimersByTimeAsync(20000);
        expect(server.listActiveConversions).toHaveBeenCalledOnce();
        list.resolve([]);
        await vi.advanceTimersByTimeAsync(2000);
        expect(server.listActiveConversions).toHaveBeenCalledTimes(2);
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
