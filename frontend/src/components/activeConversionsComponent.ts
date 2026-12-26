import { showMessage, createProgressItem, getErrorMessage, setLiveText } from '../utils/utils.js';
import apiService from '../api/apiService.js';
import { ConversionState, ConversionStatus, ActiveConversionsContainer } from '../types';

const POLL_INTERVAL = 2000;
const REMOVAL_DELAY = 10000; // Delay before removing completed items (ms)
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
    fileName: string;
    element: HTMLElement;
    button: HTMLButtonElement; // Aborts the conversion, or dismisses its row after the end
}

function isFinal({ state }: ConversionStatus): boolean {
    return state === 'done' || state === 'failed' || state === 'aborted';
}

/**
 * Active Conversions Component - Displays and manages ongoing conversions.
 * The section is only visible while at least one conversion is tracked.
 *
 * The server sends every change through a stream. While that is not connected, the component
 * asks for the list of active conversions instead. Either way, a conversion that is shown but not
 * active any more has ended, and its row stays until it can say how.
 *
 * Answers can arrive late. The end of a conversion is shown once, and nothing changes it. Until
 * then, the answer about a single conversion can only add its row, because the row may be newer.
 */
export class ActiveConversionsComponent {
    private container: HTMLElement;
    private messageContainer: HTMLElement;
    private onConversionComplete?: () => void;
    private activeConversions = new Map<string, TrackedConversion>();
    private pollingInterval: number | null = null; // Only set while the stream is not connected
    private refreshing = new Map<string, boolean>(); // Status requests; true: the answer may be too old
    private ended = new Set<string>(); // Conversions whose end is known. The server never reuses an ID
    private destroyed = false;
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
                onRemoval: conversionId => {
                    // The server also forgets conversions that this page has never shown
                    if (this.activeConversions.has(conversionId)) this.showForgotten(conversionId);
                },
                onError: () => this.startPolling(),
            });
        } else {
            this.startPolling();
        }
    }

    /** Show a conversion that this page has just started. */
    track(conversionId: string): void {
        // It can end before the next list, or while the stream is lost and the browser does not know
        void this.refreshStatus(conversionId);
    }

    private startPolling(): void {
        if (this.pollingInterval !== null) return;
        console.info('No live updates. Polling active conversions.');
        let isWaiting = false;
        const poll = async () => {
            if (isWaiting) return;
            isWaiting = true;
            let conversions: ConversionStatus[];
            try {
                conversions = await apiService.listActiveConversions();
            } catch (error: unknown) {
                console.error('Error loading active conversions:', error);
                return;
            } finally {
                isWaiting = false;
            }
            if (this.pollingInterval !== interval) return; // The stream was connected since the request
            conversions.forEach(status => this.showStatus(status));
            this.settleMissing(conversions.map(status => status.id));
        };
        const interval = window.setInterval(poll, POLL_INTERVAL);
        this.pollingInterval = interval;
        void poll();
    }

    private stopPolling(): void {
        if (this.pollingInterval !== null) clearInterval(this.pollingInterval);
        this.pollingInterval = null;
    }

    /** Find out how the conversions ended that are shown or asked about, but not active any more. */
    private settleMissing(activeIds: string[]): void {
        const active = new Set(activeIds);
        new Set([...this.activeConversions.keys(), ...this.refreshing.keys()]).forEach(id => {
            if (!active.has(id)) void this.refreshStatus(id);
        });
    }

    /** Get the status of one conversion from the server and show it. Tries until it works. */
    private async refreshStatus(conversionId: string): Promise<void> {
        if (this.destroyed || this.ended.has(conversionId)) return;
        if (this.refreshing.has(conversionId)) {
            this.refreshing.set(conversionId, true);
            return;
        }
        this.refreshing.set(conversionId, false);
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
        const mayBeTooOld = this.refreshing.get(conversionId);
        this.refreshing.delete(conversionId);
        if (this.destroyed) return;

        if (!status) {
            this.showForgotten(conversionId);
        } else if (isFinal(status)) {
            this.showStatus(status);
        } else if (mayBeTooOld) {
            void this.refreshStatus(conversionId);
        } else if (!this.activeConversions.has(conversionId)) {
            this.showStatus(status);
        } // Else the stream or the list keeps the row up to date
    }

    createElements(): void {
        this.container.innerHTML = '';

        const header = document.createElement('h2');
        header.className = 'section-title';
        header.textContent = 'Conversions';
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
        if (this.ended.has(status.id)) return;
        if (isFinal(status)) this.ended.add(status.id);
        const conversion = this.activeConversions.get(status.id) ?? this.addConversionItem(status);

        const { element } = conversion;
        const percent = `${Math.max(0, Math.min(100, Math.round(status.progress)))}%`;
        element.dataset.state = status.state;
        element.querySelector<HTMLElement>('.multi-progress-bar')!.style.width = percent;
        setLiveText(element.querySelector<HTMLElement>('.multi-progress-percent')!,
            status.state === 'running' ? percent : STATE_LABELS[status.state]);

        if (status.state === 'done') {
            this.addDownloadLink(element, status);
            this.onConversionComplete?.(); // Notify app (e.g., refresh file list)
            this.removeLater(status.id, REMOVAL_DELAY);
        } else if (status.state === 'failed') {
            this.showProblem(conversion, status.error || 'Unknown error');
        } else if (status.state === 'aborted') {
            this.removeLater(status.id, ABORT_REMOVAL_DELAY);
        }
    }

    /** The server does not know a conversion any more, so nobody can tell how it ended. */
    private showForgotten(conversionId: string): void {
        if (this.ended.has(conversionId)) return;
        this.ended.add(conversionId);
        const conversion = this.activeConversions.get(conversionId);
        if (conversion) {
            const { element } = conversion;
            element.dataset.state = 'forgotten';
            setLiveText(element.querySelector<HTMLElement>('.multi-progress-percent')!, 'Ended');
            this.showProblem(conversion, 'The result is not known any more. If the conversion worked, the video is in the Library.');
        } else {
            // The user has just started it, and there was no answer yet that could add its row
            showMessage(this.messageContainer,
                'The result of a conversion that you started is not known. If it worked, the video is in the Library.', 'warning');
        }
        this.onConversionComplete?.();
    }

    /** The conversion ended as expected, so its row goes away by itself. */
    private removeLater(conversionId: string, delay: number): void {
        this.activeConversions.get(conversionId)!.button.remove();
        window.setTimeout(() => this.removeConversionItem(conversionId), delay);
    }

    /** The user may be away when a conversion fails, so its row stays until it is dismissed. */
    private showProblem(conversion: TrackedConversion, text: string): void {
        const message = document.createElement('div');
        message.className = 'multi-progress-error';
        message.textContent = text;
        conversion.element.appendChild(message);

        conversion.button.title = 'Dismiss';
        conversion.button.setAttribute('aria-label', `Dismiss ${conversion.fileName}`);
        conversion.button.disabled = false;
    }

    private removeConversionItem(conversionId: string): void {
        this.activeConversions.get(conversionId)?.element.remove();
        this.activeConversions.delete(conversionId);
        this.updateVisibility();
    }

    private addConversionItem(status: ConversionStatus): TrackedConversion {
        const fileName = status.fileName || 'Unknown File';
        // Remove file extension for display
        const lastDotIndex = fileName.lastIndexOf('.');
        const nameWithoutExtension = lastDotIndex === -1 ? fileName : fileName.substring(0, lastDotIndex);

        const qualitySuffix = status.quality ? ` · ${status.quality[0].toUpperCase()}${status.quality.slice(1)} Quality` : '';
        const element = createProgressItem(`${nameWithoutExtension} → ${status.format.toUpperCase()}${qualitySuffix}`);
        element.dataset.id = status.id;

        const button = document.createElement('button');
        button.className = 'abort-button';
        button.type = 'button';
        button.innerHTML = '×';
        button.title = 'Abort conversion';
        button.setAttribute('aria-label', `Abort conversion of ${fileName}`);
        element.appendChild(button);
        this.progressContainer.appendChild(element);

        const conversion: TrackedConversion = { fileName, element, button };
        button.addEventListener('click', () => {
            if (this.ended.has(status.id)) this.removeConversionItem(status.id);
            else void this.abortConversion(status.id, button);
        });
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

    /** Only asks the server. The row changes when the new state arrives. */
    private async abortConversion(conversionId: string, button: HTMLButtonElement): Promise<void> {
        button.disabled = true;
        try {
            await apiService.abortConversion(conversionId);
        } catch (error: unknown) {
            console.error('Error aborting conversion:', error);
            if (!this.destroyed && !this.ended.has(conversionId)) {
                showMessage(this.messageContainer, `Failed to abort conversion: ${getErrorMessage(error)}`, 'error');
            }
        }
        button.disabled = false; // Aborting twice does no harm
        void this.refreshStatus(conversionId); // The stream may be lost, and the browser does not know
    }

    destroy(): void {
        this.destroyed = true;
        this.stopPolling();
        if (this.streamUnsubscribe) {
            this.streamUnsubscribe();
            this.streamUnsubscribe = null;
        }
    }
}
