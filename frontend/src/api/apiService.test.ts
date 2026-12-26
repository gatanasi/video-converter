import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import apiService from './apiService';
import { ConversionOptions } from '../types';

const options: ConversionOptions = { targetFormat: 'mp4', quality: 'default', reverseVideo: false, removeSound: true };
const clip = new File(['clip'], 'ocean.mp4', { type: 'video/mp4' });

/** A request whose transfer and answer are controlled by the test. */
class FakeRequest extends EventTarget {
    static last: FakeRequest;
    upload = new EventTarget();
    status = 0;
    statusText = '';
    responseText = '';
    timeout = 0;
    open = vi.fn();
    send = vi.fn();
    abort = vi.fn(() => { this.end('abort'); });

    constructor() {
        super();
        FakeRequest.last = this;
    }

    transfer(loaded: number, total: number) {
        this.upload.dispatchEvent(new ProgressEvent('progress', { lengthComputable: true, loaded, total }));
    }

    answer(status: number, body: string, statusText = '') {
        Object.assign(this, { status, statusText, responseText: body });
        this.end('load');
    }

    end(outcome: 'load' | 'error' | 'abort') {
        this.dispatchEvent(new Event(outcome));
        this.dispatchEvent(new Event('loadend'));
    }
}

afterEach(() => {
    vi.unstubAllGlobals();
});

describe('error responses', () => {
    // Uploads need XMLHttpRequest for their progress. Everything else uses fetch.
    const transports: Record<string, (status: number, body: string, statusText: string) => Promise<unknown>> = {
        fetch: (status, body, statusText) => {
            vi.spyOn(console, 'error').mockImplementation(() => {});
            vi.stubGlobal('fetch', async () => new Response(body, { status, statusText }));
            return apiService.listFiles();
        },
        upload: (status, body, statusText) => {
            vi.stubGlobal('XMLHttpRequest', FakeRequest);
            const upload = apiService.uploadAndConvert(clip, options);
            FakeRequest.last.answer(status, body, statusText);
            return upload;
        },
    };

    describe.each(Object.keys(transports))('of %s', transport => {
        it.each([
            ['the message of the server', 413, '{"success":false,"error":"Upload failed: Too large"}', 'Content Too Large', 'Upload failed: Too large'],
            ['the status text without one', 502, '<html>Bad Gateway</html>', 'Bad Gateway', 'Bad Gateway'],
            ['the status text for other JSON', 502, 'null', 'Bad Gateway', 'Bad Gateway'],
            ['the status code if there is nothing else', 502, '', '', 'HTTP error 502'],
        ])('show %s', async (_, status, body, statusText, message) => {
            await expect(transports[transport](status, body, statusText)).rejects.toHaveProperty('message', message);
        });
    });
});

describe('uploads', () => {
    beforeEach(() => {
        vi.stubGlobal('XMLHttpRequest', FakeRequest);
    });

    it('sends the video with its options and returns the answer', async () => {
        const upload = apiService.uploadAndConvert(clip, options);
        const request = FakeRequest.last;
        expect(request.open).toHaveBeenCalledWith('POST', '/api/convert/upload');
        const form: FormData = request.send.mock.calls[0][0];
        expect((form.get('videoFile') as File).name).toBe('ocean.mp4');
        expect(form.get('targetFormat')).toBe('mp4');
        expect(form.get('removeSound')).toBe('true');
        request.answer(202, '{"success":true,"conversionId":"a"}');
        await expect(upload).resolves.toEqual({ success: true, conversionId: 'a' });
    });

    it('reports how much of the video has been sent', () => {
        const onProgress = vi.fn();
        void apiService.uploadAndConvert(clip, options, onProgress);
        FakeRequest.last.transfer(1, 3);
        expect(onProgress).toHaveBeenCalledWith(33);
    });

    describe('on a slow line', () => {
        const minutes = (count: number) => vi.advanceTimersByTime(count * 60 * 1000);

        beforeEach(() => {
            vi.useFakeTimers();
        });

        afterEach(() => {
            vi.useRealTimers();
        });

        it('may take as long as they need while data is moving', async () => {
            const upload = apiService.uploadAndConvert(clip, options);
            for (let sent = 1; sent <= 100; sent++) {
                minutes(5);
                FakeRequest.last.transfer(sent, 100);
            }
            minutes(5); // The server stores the video
            expect(FakeRequest.last.timeout).toBe(0);
            FakeRequest.last.answer(202, '{"success":true}');
            await expect(upload).resolves.toEqual({ success: true });
            minutes(60);
            expect(FakeRequest.last.abort).not.toHaveBeenCalled();
        });

        // The server stops waiting for data after 5 minutes, but a lost connection may not tell the browser.
        it.each([0, 50, 100])('end when nothing moves any more after %i%%', async sent => {
            const upload = apiService.uploadAndConvert(clip, options);
            const failure = expect(upload).rejects.toThrow('stalled');
            if (sent) FakeRequest.last.transfer(sent, 100);
            minutes(5);
            expect(FakeRequest.last.abort).not.toHaveBeenCalled();
            minutes(1);
            await failure;
        });
    });

    // Firefox does not show the answer of a busy server that does not read the whole video
    it('says what may be wrong when the connection breaks', async () => {
        const upload = apiService.uploadAndConvert(clip, options);
        FakeRequest.last.end('error');
        await expect(upload).rejects.toThrow('busy or unreachable');
    });
});

describe('requests for the state of conversions', () => {
    it.each([
        ['one', () => apiService.getConversionStatus('a')],
        ['all', () => apiService.listActiveConversions()],
    ])('end if the server does not answer (%s)', async (_, request) => {
        vi.spyOn(console, 'error').mockImplementation(() => {});
        const limit = new AbortController();
        const timeout = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(limit.signal);
        vi.stubGlobal('fetch', (_path: string, { signal }: RequestInit) => new Promise((_resolve, reject) => {
            signal?.addEventListener('abort', () => reject(signal.reason));
        }));
        const failure = expect(request()).rejects.toThrow('too slow');
        expect(timeout).toHaveBeenCalledWith(10_000);
        limit.abort(new Error('too slow'));
        await failure;
        timeout.mockRestore();
    });
});

describe('getConversionStatus', () => {
    it('returns null for a conversion that the server does not know', async () => {
        vi.stubGlobal('fetch', async () => new Response('{"error":"Conversion not found or expired"}', { status: 404 }));
        await expect(apiService.getConversionStatus('old')).resolves.toBeNull();
    });

    it('fails when the server cannot tell', async () => {
        vi.stubGlobal('fetch', async () => new Response('', { status: 500 }));
        await expect(apiService.getConversionStatus('a')).rejects.toThrow('HTTP error 500');
    });
});

describe('abortConversion', () => {
    beforeEach(() => {
        vi.spyOn(console, 'error').mockImplementation(() => {});
    });

    it.each([
        ['has already ended', 409, 'Conversion already complete or aborted'],
        ['is not known to the server', 404, 'Conversion not found'],
    ])('has nothing to do for a conversion that %s', async (_, status, error) => {
        vi.stubGlobal('fetch', async () => new Response(JSON.stringify({ error }), { status }));
        await expect(apiService.abortConversion('a')).resolves.toBeUndefined();
    });

    it('fails when the server cannot do it', async () => {
        vi.stubGlobal('fetch', async () => new Response('', { status: 500 }));
        await expect(apiService.abortConversion('a')).rejects.toThrow('HTTP error 500');
    });
});

describe('the stream of active conversions', () => {
    class FakeSource extends EventTarget {
        static opened: FakeSource[] = [];
        close = vi.fn();
        onerror?: (event: Event) => void;

        constructor(readonly url: string) {
            super();
            FakeSource.opened.push(this);
        }

        send(type: string, data: string) {
            this.dispatchEvent(new MessageEvent(type, { data }));
        }
    }

    const callbacks = { onConnected: vi.fn(), onStatus: vi.fn(), onRemoval: vi.fn(), onError: vi.fn() };
    let disconnect: () => void;

    beforeEach(async () => {
        vi.useFakeTimers();
        vi.spyOn(console, 'error').mockImplementation(() => {});
        FakeSource.opened = [];
        vi.stubGlobal('EventSource', FakeSource);
        vi.resetModules(); // The service looks for EventSource when it is created
        const { default: service } = await import('./apiService');
        disconnect = service.connectActiveConversionsStream(callbacks);
    });

    afterEach(() => {
        disconnect();
        vi.useRealTimers();
        vi.clearAllMocks();
    });

    it('passes on which conversions are active, and every change', () => {
        const [source] = FakeSource.opened;
        expect(source.url).toBe('/api/conversions/stream');
        source.send('connection_established', '{"activeIds":["a","b"]}');
        expect(callbacks.onConnected).toHaveBeenCalledWith(['a', 'b']);
        source.send('status', '{"type":"status","conversionId":"a","status":{"id":"a","state":"running"}}');
        expect(callbacks.onStatus).toHaveBeenCalledWith({ id: 'a', state: 'running' });
        source.send('removed', '{"type":"removed","conversionId":"a"}');
        expect(callbacks.onRemoval).toHaveBeenCalledWith('a');
        expect(callbacks.onError).not.toHaveBeenCalled();
    });

    // After an event that cannot be read, only a new connection is sure to know the state of everything.
    it.each([
        ['breaks', (source: FakeSource) => source.onerror!(new Event('error'))],
        ['sends something unreadable', (source: FakeSource) => source.send('status', '{"type":')],
    ])('connects again after it %s', (_, fail) => {
        const [first] = FakeSource.opened;
        first.send('connection_established', '{"activeIds":["a"]}');
        fail(first);
        expect(callbacks.onError).toHaveBeenCalledOnce();
        expect(first.close).toHaveBeenCalled();
        vi.advanceTimersByTime(15000);
        expect(FakeSource.opened).toHaveLength(2);
        FakeSource.opened[1].send('connection_established', '{"activeIds":[]}');
        expect(callbacks.onConnected).toHaveBeenLastCalledWith([]);
    });

    it('stays closed once nobody listens', () => {
        const [source] = FakeSource.opened;
        source.onerror!(new Event('error'));
        disconnect();
        vi.advanceTimersByTime(60000);
        expect(FakeSource.opened).toHaveLength(1);
    });
});
