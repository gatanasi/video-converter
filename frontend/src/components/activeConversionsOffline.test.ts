import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ActiveConversionsComponent } from './activeConversionsComponent';
import { ConversionStatus } from '../types';

// Unlike the other tests of this component, this one uses the real API service, because both of
// them could log a failed request. Without EventSource, which jsdom does not have, they poll.

const POLL_INTERVAL = 2000;
const running: ConversionStatus = { id: 'conv-1', state: 'running', progress: 40, format: 'mp4' };

let component: ActiveConversionsComponent;
let answers: Record<string, unknown>; // By path. A request for any other path fails.
let logged: ReturnType<typeof vi.spyOn>;

beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(console, 'info').mockImplementation(() => {});
    logged = vi.spyOn(console, 'error').mockImplementation(() => {});
    vi.stubGlobal('fetch', vi.fn(async (path: string) => {
        if (!(path in answers)) throw new TypeError('Failed to fetch');
        return new Response(JSON.stringify(answers[path]));
    }));
});

afterEach(() => {
    component.destroy();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
});

async function start() {
    const container = document.createElement('div');
    component = new ActiveConversionsComponent({ container, messageContainer: document.createElement('div') });
    await vi.advanceTimersByTimeAsync(0);
}

it('logs a failed poll once', async () => {
    answers = {};
    await start();
    expect(logged).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(POLL_INTERVAL);
    expect(logged).toHaveBeenCalledTimes(2);
});

it('logs a failed request for the status of a conversion once', async () => {
    answers = { '/api/conversions/active': [running] };
    await start();
    expect(logged).not.toHaveBeenCalled();

    answers = { '/api/conversions/active': [] }; // It ended, but nobody can say how
    await vi.advanceTimersByTimeAsync(POLL_INTERVAL);
    expect(logged).toHaveBeenCalledTimes(1);
});
