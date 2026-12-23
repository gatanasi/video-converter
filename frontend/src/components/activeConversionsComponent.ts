import { showMessage, createProgressItem, getErrorMessage, setLiveText } from '../utils/utils.js';
import apiService from '../api/apiService.js';
import { ConversionState, ConversionStatus, ActiveConversionsContainer, ConversionQuality } from '../types';

const POLL_INTERVAL = 2000;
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

interface TrackedConversion {
    element: HTMLElement;
    abortButton: HTMLButtonElement;
    ended: boolean;
}

/**
 * Active Conversions Component - Displays and manages ongoing conversions.
 * The section is only visible while at least one conversion is tracked.
 *
 * The server sends every change through a stream. While that is not connected, the component
 * asks for the list of active conversions instead. Either way, a conversion that is shown but not
 * active any more has ended, and its row stays until it can say how.
 */
export class ActiveConversionsComponent {
    private container: HTMLElement;
    private messageContainer: HTMLElement;
    private onConversionComplete?: () => void;
    private activeConversions = new Map<string, TrackedConversion>();
    private pollingInterval: number | null = null; // Only set while the stream is not connected
    private isPolling = false;
    private refreshing = new Set<string>(); // Conversions whose status is being requested
    private streamUnsubscribe: (() => void) | null = null;
    private progressContainer!: HTMLElement;

    constructor(options: ActiveConversionsContainer) {
        this.container = options.container;
        this.messageContainer = options.messageContainer;
        this.onConversionComplete = options.onConversionComplete;

        this.createElements();
        if (apiService.isActiveConversionStreamSupported()) {
            this.streamUnsubscribe = apiService.connectActiveConversionsStream({
                onConnected: activeIds => {
                    this.stopPolling();
                    this.settleMissing(activeIds);
                },
                onStatus: status => this.showStatus(status),
                onRemoval: conversionId => this.showForgotten(conversionId),
                onError: () => this.startPolling(),
            });
        } else {
            this.startPolling();
        }
    }

    /** Show a conversion that this page has just started. */
    track(conversionId: string): void {
        // The stream reports it anyway. The list would not, if it ended before the next request.
        if (this.pollingInterval !== null) void this.refreshStatus(conversionId);
    }

    private startPolling(): void {
        if (this.pollingInterval !== null) return;
        console.info('No live updates. Polling active conversions.');
        this.pollingInterval = window.setInterval(() => this.poll(), POLL_INTERVAL);
        void this.poll();
    }

    private stopPolling(): void {
        if (this.pollingInterval !== null) clearInterval(this.pollingInterval);
        this.pollingInterval = null;
    }

    private async poll(): Promise<void> {
        if (this.isPolling) return; // Prevent concurrent polls
        this.isPolling = true;
        try {
            const conversions = await apiService.listActiveConversions();
            if (this.pollingInterval === null) return; // The stream has newer information
            conversions.forEach(status => this.showStatus(status));
            this.settleMissing(conversions.map(status => status.id));
        } catch (error: unknown) {
            console.error('Error loading active conversions:', error);
        } finally {
            this.isPolling = false;
        }
    }

    /** Find out how the conversions ended that are still shown but not active any more. */
    private settleMissing(activeIds: string[]): void {
        const active = new Set(activeIds);
        this.activeConversions.forEach((conversion, id) => {
            if (!conversion.ended && !active.has(id)) void this.refreshStatus(id);
        });
    }

    /** Get the status of one conversion from the server and show it. Tries until it works. */
    private async refreshStatus(conversionId: string): Promise<void> {
        if (this.refreshing.has(conversionId)) return;
        this.refreshing.add(conversionId);
        let status: ConversionStatus | null;
        try {
            status = await apiService.getConversionStatus(conversionId);
        } catch (error: unknown) {
            console.error(`Error fetching status for ${conversionId}:`, error);
            window.setTimeout(() => {
                this.refreshing.delete(conversionId);
                void this.refreshStatus(conversionId);
            }, POLL_INTERVAL);
            return;
        }
        this.refreshing.delete(conversionId);
        if (status) this.showStatus(status);
        else this.showForgotten(conversionId);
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

    /** Bring the row of a conversion up to date. The state from the server decides what it shows. */
    private showStatus(status: ConversionStatus): void {
        const conversion = this.activeConversions.get(status.id) ?? this.addConversionItem(status);
        if (conversion.ended) return; // This status is older than the one that is shown

        const { element } = conversion;
        const percent = `${Math.max(0, Math.min(100, Math.round(status.progress)))}%`;
        element.dataset.state = status.state;
        element.querySelector<HTMLElement>('.multi-progress-bar')!.style.width = percent;
        setLiveText(element.querySelector<HTMLElement>('.multi-progress-percent')!,
            status.state === 'running' ? percent : STATE_LABELS[status.state]);

        if (status.state === 'done') {
            this.addDownloadLink(element, status);
            this.onConversionComplete?.(); // Notify app (e.g., refresh file list)
            this.endConversion(status.id, REMOVAL_DELAY);
        } else if (status.state === 'failed') {
            this.addNote(element, status.error || 'Unknown error');
            this.endConversion(status.id, REMOVAL_DELAY);
        } else if (status.state === 'aborted') {
            this.endConversion(status.id, ABORT_REMOVAL_DELAY);
        }
    }

    /** The server does not know a conversion any more, so nobody can tell how it ended. */
    private showForgotten(conversionId: string): void {
        const conversion = this.activeConversions.get(conversionId);
        if (!conversion || conversion.ended) return;

        const { element } = conversion;
        element.dataset.state = 'forgotten';
        setLiveText(element.querySelector<HTMLElement>('.multi-progress-percent')!, 'Ended');
        this.addNote(element, 'The result is not known any more. If the conversion worked, the video is in the Library.');
        this.onConversionComplete?.();
        this.endConversion(conversionId, REMOVAL_DELAY);
    }

    /** Nothing about a conversion changes after its end. Its row goes away after a while. */
    private endConversion(conversionId: string, delay: number): void {
        const conversion = this.activeConversions.get(conversionId)!;
        conversion.ended = true;
        conversion.abortButton.remove();
        window.setTimeout(() => this.removeConversionItem(conversionId), delay);
    }

    private removeConversionItem(conversionId: string): void {
        this.activeConversions.get(conversionId)?.element.remove();
        this.activeConversions.delete(conversionId);
        this.updateVisibility();
    }

    private addNote(element: HTMLElement, text: string): void {
        const note = document.createElement('div');
        note.className = 'multi-progress-error';
        note.textContent = text;
        element.appendChild(note);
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

        const conversion = { element, abortButton, ended: false };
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
