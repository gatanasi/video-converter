import { ConversionOptions, DriveConversionRequest, ConversionResponse, ConversionStatus, ServerConfig, FileInfo, Video } from '../types';

type ActiveConversionStreamCallbacks = {
    /** The stream works from now on. It sends the status of each active conversion next. */
    onConnected: (activeIds: string[]) => void;
    onStatus: (status: ConversionStatus) => void;
    onRemoval: (conversionId: string) => void;
    onError?: (error: Event | Error) => void;
};

/**
 * How long an upload may stand still before the page gives up, in ms. There is no limit for the
 * whole upload. The server stops waiting after 5 minutes, but a lost connection may hide that.
 */
const UPLOAD_STALL_LIMIT = 6 * 60 * 1000;

/**
 * How long the page waits for the state of conversions, in ms. It asks again after a failure, but
 * a request on a lost connection may not fail by itself for minutes.
 */
const STATUS_TIMEOUT = 10 * 1000;

/** An answer that says that the request failed. */
class ResponseError extends Error {
    constructor(message: string, readonly status: number) {
        super(message);
    }
}

/** Describe a failed request with the server's own message, if the response has one. */
function responseError(status: number, statusText: string, body: string): ResponseError {
    let message: string | undefined;
    try {
        message = JSON.parse(body)?.error;
    } catch {
        // Not from our server, for example the error page of a proxy
    }
    return new ResponseError(message || statusText || `HTTP error ${status}`, status);
}

/**
 * API Service - Handles all communication with the backend API.
 */
class ApiService {
    private readonly supportsEventSource: boolean;
    private readonly activeConversionStreamEndpoint = '/api/conversions/stream';
    private readonly activeConversionReconnectDelay = 15000;
    private activeConversionEventSource: EventSource | null;
    private activeConversionCallbacks: Set<ActiveConversionStreamCallbacks>;
    private activeConversionReconnectTimer: number | null;

    constructor() {
        this.supportsEventSource = typeof window !== 'undefined' && 'EventSource' in window;
        this.activeConversionEventSource = null;
        this.activeConversionReconnectTimer = null;
        this.activeConversionCallbacks = new Set();
    }

    /**
     * Helper method to make API requests and handle common errors.
     * @param endpoint - API endpoint path (e.g., '/api/users').
     * @param options - Fetch options (method, headers, body, etc.).
     * @param errorContext - Context for error logging.
     * @returns The JSON response data.
     * @throws Throws an error if the request fails or response is not ok.
     */
    private async apiRequest<T = any>(endpoint: string, options: RequestInit = {}, errorContext: string = 'API call'): Promise<T> {
        try {
            const response = await fetch(endpoint, options);

            if (!response.ok) {
                throw responseError(response.status, response.statusText, await response.text());
            }

            // Handle cases where response might be empty (e.g., 204 No Content)
            if (response.status === 204) {
                // Return an empty object or null based on expected T, casting to T
                // For simplicity, returning {} as any might suffice if T allows it.
                // A more robust solution might require checking T or specific handling.
                return {} as T;
            }

            // Assuming response is JSON for all other successful statuses
            return await response.json() as T;
        } catch (error: unknown) {
            const message = error instanceof Error ? error.message : String(error);
            console.error(`API error in ${errorContext}:`, message);
            // Re-throw the original error or a new error with context
            // Throwing the original error preserves stack trace if it's an Error instance
            if (error instanceof Error) {
                throw error;
            } else {
                throw new Error(`API request failed in ${errorContext}: ${message}`);
            }
        }
    }

    /**
     * Fetch videos from a Google Drive folder.
     * @param folderId - Google Drive folder ID.
     * @returns Array of video file objects.
     */
    async listVideos(folderId: string): Promise<Video[]> {
        return this.apiRequest<Video[]>(
            `/api/videos/drive?folderId=${encodeURIComponent(folderId)}`,
            {},
            'listVideos'
        );
    }

    /**
     * Start video conversion for a file from Google Drive.
     * @param conversionData - Data required for conversion (fileId, fileName, etc.).
     * @returns Conversion initiation response.
     */
    async convertFromDrive(conversionData: DriveConversionRequest): Promise<ConversionResponse> {
        return this.apiRequest<ConversionResponse>(
            `/api/convert/drive`,
            {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(conversionData)
            },
            'convertFromDrive'
        );
    }

    /**
     * Upload a video file and start conversion.
     * @param file - The video file to upload.
     * @param options - Conversion options (targetFormat, reverseVideo, removeSound).
     * @param onProgress - Optional callback to track upload progress (0 to 100).
     * @returns Promise that resolves to the conversion initiation response.
     */
    async uploadAndConvert(
        file: File, 
        options: ConversionOptions, 
        onProgress?: (percent: number) => void
    ): Promise<ConversionResponse> {
        return new Promise((resolve, reject) => {
            const xhr = new XMLHttpRequest();
            const formData = new FormData();
            
            formData.append('videoFile', file);
            formData.append('targetFormat', options.targetFormat);
            formData.append('quality', options.quality);
            formData.append('reverseVideo', String(options.reverseVideo));
            formData.append('removeSound', String(options.removeSound));
            
            let stallTimer: number;
            const restartStallTimer = () => {
                window.clearTimeout(stallTimer);
                stallTimer = window.setTimeout(() => xhr.abort(), UPLOAD_STALL_LIMIT);
            };
            restartStallTimer();
            xhr.addEventListener('loadend', () => window.clearTimeout(stallTimer));

            xhr.upload.addEventListener('progress', (event) => {
                restartStallTimer();
                if (event.lengthComputable) {
                    onProgress?.(Math.round((event.loaded / event.total) * 100));
                }
            });
            
            // Handle response
            xhr.addEventListener('load', () => {
                if (xhr.status >= 200 && xhr.status < 300) {
                    try {
                        const response = JSON.parse(xhr.responseText);
                        resolve(response);
                    } catch (error) {
                        reject(new Error(`Failed to parse server response: ${xhr.responseText}`));
                    }
                } else {
                    reject(responseError(xhr.status, xhr.statusText, xhr.responseText));
                }
            });
            
            // The server may also have refused the video before it was sent. Some browsers do not
            // show the answer then.
            xhr.addEventListener('error', () => {
                reject(new Error('The connection was lost. The server may be busy or unreachable. Try again later.'));
            });
            
            // Only the stall timer aborts an upload
            xhr.addEventListener('abort', () => {
                reject(new Error('The upload stalled. Check your connection and try again.'));
            });
            
            // Open and send the request
            xhr.open('POST', '/api/convert/upload');
            xhr.send(formData);
        });
    }

    /**
     * Get the status of a specific conversion.
     * @param conversionId - ID of the conversion.
     * @returns Conversion status object, or null if the server does not know the conversion. It
     * forgets a conversion an hour after its end, and all of them when it restarts.
     */
    async getConversionStatus(conversionId: string): Promise<ConversionStatus | null> {
        try {
            return await this.apiRequest<ConversionStatus>(
                `/api/conversion/status/${encodeURIComponent(conversionId)}`,
                { signal: AbortSignal.timeout(STATUS_TIMEOUT) },
                'getConversionStatus'
            );
        } catch (error: unknown) {
            if (error instanceof ResponseError && error.status === 404) return null;
            throw error;
        }
    }

    /**
     * Get server configuration relevant to the frontend.
     * @returns Server configuration object.
     */
    async getServerConfig(): Promise<ServerConfig> {
        try {
            return await this.apiRequest<ServerConfig>('/api/config', {}, 'getServerConfig');
        } catch (error: unknown) {
            // Provide a more user-friendly error for this specific case
            throw new Error('Failed to load server configuration. Please check the connection or server status.');
        }
    }

    /**
     * List previously converted files available for download.
     * @returns Array of converted file objects.
     */
    async listFiles(): Promise<FileInfo[]> {
        return this.apiRequest<FileInfo[]>('/api/files', {}, 'listFiles');
    }

    /**
     * Delete a converted file from the server.
     * @param fileName - Name of the file to delete.
     * @returns Deletion confirmation response.
     */
    async deleteFile(fileName: string): Promise<{ success: boolean; message: string }> {
        return this.apiRequest<{ success: boolean; message: string }>(
            `/api/file/delete/${encodeURIComponent(fileName)}`,
            { method: 'DELETE' },
            'deleteFile'
        );
    }

    /**
     * Abort a conversion. There is nothing to do if it has already ended (409), or if the server
     * does not know it (404).
     * @param conversionId - ID of the conversion to abort.
     */
    async abortConversion(conversionId: string): Promise<void> {
        try {
            await this.apiRequest(
                `/api/conversion/abort/${encodeURIComponent(conversionId)}`,
                { method: 'POST' }, // Using POST as it changes server state
                'abortConversion'
            );
        } catch (error: unknown) {
            if (error instanceof ResponseError && (error.status === 409 || error.status === 404)) return;
            throw error;
        }
    }

    /**
     * List all currently active (running or queued) conversions.
     * @returns Array of active conversion info objects.
     */
    async listActiveConversions(): Promise<ConversionStatus[]> {
        // Assuming the backend returns the same structure as ConversionStatus for active ones
        return this.apiRequest<ConversionStatus[]>(
            '/api/conversions/active',
            { signal: AbortSignal.timeout(STATUS_TIMEOUT) },
            'listActiveConversions'
        );
    }

    /**
     * Returns true when the environment supports Server-Sent Events for active conversions.
     */
    isActiveConversionStreamSupported(): boolean {
        return this.supportsEventSource;
    }

    /**
     * Subscribes to the active conversions SSE stream. Returns an unsubscribe function.
     */
    connectActiveConversionsStream(callbacks: ActiveConversionStreamCallbacks): () => void {
        if (!this.supportsEventSource) {
            callbacks.onError?.(new Error('Server-sent events are not supported in this environment.'));
            return () => undefined;
        }

        this.activeConversionCallbacks.add(callbacks);
        this.ensureActiveConversionStream();

        return () => {
            this.activeConversionCallbacks.delete(callbacks);
            if (this.activeConversionCallbacks.size === 0) {
                this.teardownActiveConversionStream();
            }
        };
    }

    private ensureActiveConversionStream(): void {
        if (!this.supportsEventSource || this.activeConversionEventSource) {
            return;
        }

        // Cancel pending reconnect timers since we're about to establish a new connection.
        if (this.activeConversionReconnectTimer !== null) {
            window.clearTimeout(this.activeConversionReconnectTimer);
            this.activeConversionReconnectTimer = null;
        }

        try {
            const eventSource = new EventSource(this.activeConversionStreamEndpoint);
            this.activeConversionEventSource = eventSource;

            this.listen(eventSource, 'connection_established', ({ activeIds }: { activeIds: string[] }) => {
                this.activeConversionCallbacks.forEach(callbacks => callbacks.onConnected(activeIds));
            });
            this.listen(eventSource, 'status', ({ status }: { status: ConversionStatus }) => {
                this.activeConversionCallbacks.forEach(callbacks => callbacks.onStatus(status));
            });
            this.listen(eventSource, 'removed', ({ conversionId }: { conversionId: string }) => {
                this.activeConversionCallbacks.forEach(callbacks => callbacks.onRemoval(conversionId));
            });
            eventSource.onopen = () => {
                if (this.activeConversionReconnectTimer !== null) {
                    window.clearTimeout(this.activeConversionReconnectTimer);
                    this.activeConversionReconnectTimer = null;
                }
            };
            eventSource.onerror = (event: Event) => this.failActiveConversionStream(event);
        } catch (error: unknown) {
            this.failActiveConversionStream(error instanceof Error ? error : new Error(String(error)));
        }
    }

    private listen<T>(source: EventSource, type: string, handle: (data: T) => void): void {
        source.addEventListener(type, (event: MessageEvent) => {
            let data: T;
            try {
                data = JSON.parse(event.data);
            } catch (error: unknown) {
                // The page may have missed something. A new connection starts with the current state.
                this.failActiveConversionStream(error as Error);
                return;
            }
            handle(data);
        });
    }

    private failActiveConversionStream(error: Event | Error): void {
        this.activeConversionCallbacks.forEach(callbacks => callbacks.onError?.(error));
        this.restartActiveConversionStream();
    }

    private restartActiveConversionStream(): void {
        this.teardownActiveConversionStream();

        if (this.activeConversionCallbacks.size === 0 || !this.supportsEventSource) {
            return;
        }

        if (this.activeConversionReconnectTimer !== null) {
            return;
        }

        this.activeConversionReconnectTimer = window.setTimeout(() => {
            this.activeConversionReconnectTimer = null;
            this.ensureActiveConversionStream();
        }, this.activeConversionReconnectDelay);
    }

    private teardownActiveConversionStream(): void {
        if (this.activeConversionEventSource) {
            this.activeConversionEventSource.onerror = null;
            this.activeConversionEventSource.onopen = null;
            this.activeConversionEventSource.close();
            this.activeConversionEventSource = null;
        }

        if (this.activeConversionReconnectTimer !== null) {
            window.clearTimeout(this.activeConversionReconnectTimer);
            this.activeConversionReconnectTimer = null;
        }
    }
}

// Export a single instance (singleton pattern)
export default new ApiService();
