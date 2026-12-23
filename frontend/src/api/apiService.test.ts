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
            await expect(transports[transport](status, body, statusText)).rejects.toThrow(new Error(message));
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

    it('fails when the connection breaks', async () => {
        const upload = apiService.uploadAndConvert(clip, options);
        FakeRequest.last.end('error');
        await expect(upload).rejects.toThrow('Network error');
    });
});
