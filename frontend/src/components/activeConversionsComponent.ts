import { showMessage, createProgressItem, getErrorMessage, setLiveText } from '../utils/utils.js';
import apiService from '../api/apiService.js';
import { ConversionState, ConversionStatus, ActiveConversionsContainer, ConversionQuality } from '../types';

const REMOVAL_DELAY = 10000; // Delay before removing completed/failed items (ms)
const ABORT_REMOVAL_DELAY = 5000; // Shorter delay for aborted items

/** What a row says about its conversion. A running conversion shows its percentage instead. */
const STATE_LABELS: Record<Exclude<ConversionState, 'running'>, string> = {
    queued: 'Queued',
    downloading: 'Downloading…',
    finalizing: 'Finishing…',
    done: 'Done',
    failed: 'Failed',
    aborted: 'Aborted',
};

const isFinal = (state: ConversionState) => ['done', 'failed', 'aborted'].includes(state);

interface TrackedConversion {
    element: HTMLElement;
    abortButton: HTMLButtonElement;
    ended: boolean;
    timeoutId?: number;
}

/**
 * Active Conversions Component - Displays and manages ongoing conversions.
 * The section is only visible while at least one conversion is tracked.
 */
export class ActiveConversionsComponent {
    private container: HTMLElement;
    private messageContainer: HTMLElement;
    private onConversionComplete?: () => void;
    private activeConversions: Map<string, TrackedConversion>;
    private progressInterval: number | null;
    private pollingInterval: number | null;
    private isPolling: boolean;
    private updateMode: 'sse' | 'polling';
    private readonly supportsStream: boolean;
    private streamUnsubscribe: (() => void) | null;
    private progressContainer!: HTMLElement;

    private handleStreamStatus = (status: ConversionStatus): void => {
        const conversionId = status.id;
        if (!conversionId) {
            return;
        }

        if (this.updateMode === 'polling') {
            this.stopPolling();
            this.updateMode = 'sse';
        }

        if (!this.activeConversions.has(conversionId) && isFinal(status.state)) {
            return;
        }
        this.showStatus(status);
    };

    private handleStreamRemoval = (conversionId: string): void => {
        this.removeConversionItem(conversionId);
    };

    private handleStreamError = (): void => {
        console.warn('Active conversions stream encountered an issue; falling back to polling.');
        this.fallbackToPolling();
    };

    private fallbackToPolling(): void {
        if (this.updateMode === 'polling') {
            return;
        }

        this.startPolling();
    }

    constructor(options: ActiveConversionsContainer) {
        this.container = options.container;
        this.messageContainer = options.messageContainer;
        this.onConversionComplete = options.onConversionComplete;
        this.activeConversions = new Map<string, TrackedConversion>();
        this.progressInterval = null;
        this.pollingInterval = null;
        this.isPolling = false;
        this.supportsStream = apiService.isActiveConversionStreamSupported();
        this.updateMode = this.supportsStream ? 'sse' : 'polling';
        this.streamUnsubscribe = null;

        this.createElements();
        if (this.supportsStream) {
            this.streamUnsubscribe = apiService.connectActiveConversionsStream({
                onStatus: this.handleStreamStatus,
                onRemoval: this.handleStreamRemoval,
                onError: () => this.handleStreamError()
            });
        } else {
            this.startPolling();
        }
    }

    startPolling(prime: boolean = true): void {
        if (this.pollingInterval) clearInterval(this.pollingInterval);
        this.updateMode = 'polling';

        if (prime) {
            void this.loadActiveConversions();
        }

        this.pollingInterval = window.setInterval(() => this.loadActiveConversions(), 5000);
        console.info('Polling active conversions every 5 seconds.');
    }

    stopPolling(): void {
        if (this.pollingInterval) {
            clearInterval(this.pollingInterval);
            this.pollingInterval = null;
        }
        if (this.progressInterval) {
            clearInterval(this.progressInterval);
            this.progressInterval = null;
        }
    }

    createElements(): void {
        this.container.innerHTML = '';

        const header = document.createElement('h2');
        header.className = 'section-title';
        header.textContent = 'Running conversions';
        this.container.appendChild(header);

        this.progressContainer = document.createElement('div');
        this.progressContainer.className = 'multi-progress';
        this.container.appendChild(this.progressContainer);

        this.updateVisibility();
    }

    /** Show the section only while conversions are tracked. */
    private updateVisibility(): void {
        this.container.classList.toggle('hidden', this.activeConversions.size === 0);
    }

    async loadActiveConversions(): Promise<void> {
        if (this.updateMode !== 'polling') {
            return;
        }

        if (this.isPolling) return; // Prevent concurrent polls
        this.isPolling = true;

        try {
            const serverConversions: ConversionStatus[] = await apiService.listActiveConversions();
            const serverIds = new Set(serverConversions.map(conv => conv.id));
            serverConversions.forEach(status => this.showStatus(status));

            // Remove conversions from client that are no longer active on the server
            Array.from(this.activeConversions.keys()).forEach(id => {
                if (!serverIds.has(id)) {
                    this.removeConversionItem(id);
                }
            });

            // Update polling for progress updates
            if (this.activeConversions.size > 0) {
                if (this.updateMode === 'polling' && !this.progressInterval) {
                    // Start progress updates only if there are active items
                    this.progressInterval = window.setInterval(() => this.updateAllProgressBars(), 2000);
                }
            } else if (this.progressInterval) {
                clearInterval(this.progressInterval);
                this.progressInterval = null;
            }
        } catch (error: unknown) {
            console.error('Error loading active conversions:', error);
        } finally {
            this.isPolling = false;
        }
    }

    /** Bring the row of a conversion up to date. The state from the server decides what it shows. */
    private showStatus(status: ConversionStatus): void {
        const conversion = this.activeConversions.get(status.id) ?? this.addConversionItem(status);
        if (conversion.ended) return; // Its last status is already shown, and removal is scheduled

        const { element } = conversion;
        const percent = `${Math.max(0, Math.min(100, Math.round(status.progress)))}%`;
        element.dataset.state = status.state;
        element.querySelector<HTMLElement>('.multi-progress-bar')!.style.width = percent;
        setLiveText(element.querySelector<HTMLElement>('.multi-progress-percent')!,
            status.state === 'running' ? percent : STATE_LABELS[status.state]);

        if (!isFinal(status.state)) return;
        conversion.ended = true;
        conversion.abortButton.remove();
        if (status.state === 'done') {
            this.addDownloadLink(element, status);
            this.onConversionComplete?.(); // Notify app (e.g., refresh file list)
        } else if (status.state === 'failed') {
            const message = document.createElement('div');
            message.className = 'multi-progress-error';
            message.textContent = status.error || 'Unknown error';
            element.appendChild(message);
        }
        this.removeConversionItem(status.id, status.state === 'aborted' ? ABORT_REMOVAL_DELAY : REMOVAL_DELAY);
    }

    private addConversionItem(status: ConversionStatus): TrackedConversion {
        const fileName = status.fileName || 'Unknown File';
        // Remove file extension for display
        const lastDotIndex = fileName.lastIndexOf('.');
        const nameWithoutExtension = lastDotIndex === -1 ? fileName : fileName.substring(0, lastDotIndex);

        const qualitySuffix = status.quality ? ` · ${this.formatQualityLabel(status.quality)}` : '';
        const element = createProgressItem(`${nameWithoutExtension} → ${status.format.toUpperCase()}${qualitySuffix}`);
        element.dataset.id = status.id;

        const abortButton = document.createElement('button');
        abortButton.className = 'abort-button';
        abortButton.type = 'button';
        abortButton.innerHTML = '×';
        abortButton.title = 'Abort conversion';
        abortButton.setAttribute('aria-label', `Abort conversion of ${fileName}`);
        abortButton.addEventListener('click', () => this.abortConversion(status.id));
        element.appendChild(abortButton);
        this.progressContainer.appendChild(element);

        const conversion: TrackedConversion = { element, abortButton, ended: false };
        this.activeConversions.set(status.id, conversion);
        this.updateVisibility();
        return conversion;
    }

    private addDownloadLink(element: HTMLElement, status: ConversionStatus): void {
        if (!status.downloadUrl) return;
        const link = document.createElement('a');
        link.className = 'multi-progress-download';
        link.href = status.downloadUrl;
        link.textContent = 'Download';
        link.setAttribute('download', status.fileName ?? '');
        element.appendChild(link);
    }

    private formatQualityLabel(quality: ConversionQuality): string {
        switch (quality) {
            case 'high':
                return 'High Quality';
            case 'fast':
                return 'Fast Quality';
            default:
                return 'Default Quality';
        }
    }

    /** Safely removes a conversion item from the UI and map */
    removeConversionItem(conversionId: string, delay: number = 0): void {
        const conversion = this.activeConversions.get(conversionId);
        if (!conversion) return;

        if (conversion.timeoutId) {
            clearTimeout(conversion.timeoutId);
        }

        const performRemoval = () => {
            if (conversion.element) {
                conversion.element.remove();
            }
            this.activeConversions.delete(conversionId);

            if (this.activeConversions.size === 0 && this.progressInterval) {
                clearInterval(this.progressInterval);
                this.progressInterval = null;
            }
            this.updateVisibility();
        };

        if (delay > 0) {
            conversion.timeoutId = window.setTimeout(performRemoval, delay);
        } else {
            performRemoval();
        }
    }

    async updateAllProgressBars(): Promise<void> {
        if (this.activeConversions.size === 0) {
            // Should be handled by loadActiveConversions, but as a safeguard:
            if (this.progressInterval) {
                clearInterval(this.progressInterval);
                this.progressInterval = null;
            }
            this.updateVisibility();
            return;
        }

        if (this.updateMode !== 'polling') {
            return;
        }

        // Create promises for all status requests
        const statusPromises = Array.from(this.activeConversions.keys()).map(id =>
            apiService.getConversionStatus(id).catch((error: unknown) => {
                console.error(`Error fetching status for ${id}:`, error);
                return null; // Return null on error to avoid breaking Promise.all
            })
        );

        const statuses: (ConversionStatus | null)[] = await Promise.all(statusPromises);

        statuses.forEach(status => {
            if (!status) return; // Skip if fetching status failed

            if (!this.activeConversions.has(status.id)) return; // Skip if conversion was removed
            this.showStatus(status);
        });
    }

    /** Only asks the server. The row changes when the new state arrives. */
    private async abortConversion(conversionId: string): Promise<void> {
        const { abortButton } = this.activeConversions.get(conversionId)!;
        abortButton.disabled = true;
        try {
            await apiService.abortConversion(conversionId);
        } catch (error: unknown) {
            console.error('Error aborting conversion:', error);
            showMessage(this.messageContainer, `Failed to abort conversion: ${getErrorMessage(error)}`, 'error');
            abortButton.disabled = false;
        }
    }

    destroy(): void {
        this.stopPolling();
        if (this.streamUnsubscribe) {
            this.streamUnsubscribe();
            this.streamUnsubscribe = null;
        }
    }
}
