/**
 * Video Converter - Main Application Entry Point
 */
// CSS is processed separately via Tailwind CLI - see package.json build:css
import apiService from './api/apiService.js';
import configManager from './config/configManager.js';
// Import components from their individual files
import { ActiveConversionsComponent } from './components/activeConversionsComponent.js';
import { ConversionFormComponent } from './components/conversionFormComponent.js';
import { FileListComponent } from './components/fileListComponent.js';
import { VideoListComponent } from './components/videoListComponent.js';
import { UploadSourceComponent } from './components/uploadSourceComponent.js';
import { showMessage, clearMessages, setLiveText } from './utils/utils.js';
import { ThemeController } from './theme.js';
import { Video, ConversionOptions } from './types';

export class App {
    // DOM Element References
    private messageArea: HTMLElement;
    private sourceMessages: HTMLElement;
    private librarySubmission: HTMLElement;
    private activeConversionsContainer: HTMLElement;
    private tabButtons: NodeListOf<HTMLButtonElement>;
    private tabPanels: NodeListOf<HTMLElement>;
    private fileListContainer: HTMLElement;

    // Source Selection
    private switchSourceBtn: HTMLButtonElement;
    private driveSourceSection: HTMLElement;
    private uploadSourceSection: HTMLElement;
    private driveVideoListSection: HTMLElement;

    // Drive elements
    private folderIdInput: HTMLInputElement;
    private loadVideosBtn: HTMLButtonElement;
    private resetFolderIdBtn: HTMLButtonElement;
    private videoListContainer: HTMLElement;

    // Upload progress
    private uploadProgressContainer: HTMLElement;
    private uploadProgressBar: HTMLElement;
    private uploadProgressPercent: HTMLElement;

    // Theme toggle
    private themeController: ThemeController;

    // Component Instances
    private activeConversionsComponent!: ActiveConversionsComponent;
    private fileListComponent!: FileListComponent;
    private uploadSource!: UploadSourceComponent;
    private conversionFormComponent!: ConversionFormComponent;
    private videoListComponent!: VideoListComponent;

    // State
    private selectedDriveVideos: Video[] = [];
    private driveRequest = 0;
    private currentVideoSource: 'drive' | 'upload' = 'upload';
    private currentTab: string | null = null;
    private appAbortController: AbortController = new AbortController();

    constructor() {
        this.sourceMessages = document.getElementById('source-messages')!;
        this.librarySubmission = document.getElementById('library-submission')!;
        this.messageArea = document.getElementById('message-area')!;
        this.activeConversionsContainer = document.getElementById('active-conversions')!;
        this.tabButtons = document.querySelectorAll('.tab-button');
        this.tabPanels = document.querySelectorAll('.tab-panel');
        this.fileListContainer = document.getElementById('file-list')!;

        // Source Selection
        this.switchSourceBtn = document.querySelector<HTMLButtonElement>('#switch-source')!;
        this.driveSourceSection = document.getElementById('drive-source-section')!;
        this.uploadSourceSection = document.getElementById('upload-source-section')!;
        this.driveVideoListSection = document.getElementById('drive-video-list-section')!;

        // Drive elements
        this.folderIdInput = document.getElementById('folder-id') as HTMLInputElement;
        this.loadVideosBtn = document.getElementById('load-videos-btn') as HTMLButtonElement;
        this.resetFolderIdBtn = document.getElementById('reset-folder-id-btn') as HTMLButtonElement;
        this.videoListContainer = document.getElementById('video-list')!;

        this.uploadProgressContainer = document.getElementById('upload-progress-container')!;
        this.uploadProgressBar = document.getElementById('upload-progress-bar')!;
        this.uploadProgressPercent = document.getElementById('upload-progress-percent')!;

        this.initComponents();
        this.setupEventListeners();
        this.loadDefaultFolder('startup');

        // Initialize tab based on URL hash, defaulting to 'convert'
        const initialHash = window.location.hash.slice(1);
        this.activateTab(this.getTabFromHash(initialHash));

        this.themeController = new ThemeController(
            document.getElementById('theme-toggle') as HTMLButtonElement | null
        );
    }

    initComponents(): void {
        // Active conversions component (visible across tabs)
        this.activeConversionsComponent = new ActiveConversionsComponent({
            container: this.activeConversionsContainer,
            messageContainer: this.messageArea,
            onConversionComplete: () => {
                // Refresh file list when a conversion finishes successfully
                if (this.currentTab === 'files') {
                    this.fileListComponent.loadFiles();
                }
            }
        });

        // File list component (for 'files' tab)
        this.fileListComponent = new FileListComponent({
            container: this.fileListContainer,
            messageContainer: this.messageArea
        });

        this.conversionFormComponent = new ConversionFormComponent(
            document.querySelector<HTMLFieldSetElement>('#conversion-options-section')!
        );
        this.uploadSource = new UploadSourceComponent(this.uploadSourceSection, this.sourceMessages, () => {
            if (this.uploadSource.file) clearMessages(this.messageArea);
            this.updateSelection();
        });

        // Video list component (for 'convert' tab)
        this.videoListComponent = new VideoListComponent({
            container: this.videoListContainer,
            messageContainer: this.messageArea,
            onSelectVideos: (selectedVideos: Video[]) => {
                this.selectedDriveVideos = selectedVideos;
                this.updateSelection();
            }
        });
    }

    setupEventListeners(): void {
        this.loadVideosBtn.addEventListener('click', () => this.loadVideosFromDrive());
        this.resetFolderIdBtn.addEventListener('click', () => this.handleResetFolderId());

        this.folderIdInput.addEventListener('keydown', (e: KeyboardEvent) => {
            if (e.key === 'Enter') {
                e.preventDefault();
                this.loadVideosFromDrive();
            }
        });

        this.tabButtons.forEach(button => {
            button.addEventListener('click', () => {
                const tabId = button.dataset.tab;
                if (tabId) {
                    // Update the URL hash to trigger the tab change via hashchange event
                    window.location.hash = tabId;
                }
            });
        });

        // Listen for back/forward navigation or manual hash changes
        window.addEventListener('hashchange', () => {
            const hash = window.location.hash.slice(1);
            this.activateTab(this.getTabFromHash(hash));
        }, { signal: this.appAbortController.signal });

        this.switchSourceBtn.addEventListener('click', () => this.switchSource());
        const convert = document.querySelector<HTMLButtonElement>('#convert-btn')!;
        convert.addEventListener('click', () => this.submitConversion(convert));
    }

    private getTabFromHash(hash: string): string {
        return hash === 'files' ? 'files' : 'convert';
    }

    private switchSource(): void {
        this.currentVideoSource = this.currentVideoSource === 'upload' ? 'drive' : 'upload';
        if (this.currentVideoSource === 'drive') {
            this.uploadSource.clear();
        } else {
            this.clearDriveSelection();
        }
        clearMessages(this.messageArea);
        this.updateSourceVisibility();
        if (this.currentVideoSource === 'drive') this.folderIdInput.focus();
    }

    private finishDriveLoad(): void {
        // A reset, invalid folder or submission supersedes any pending folder response.
        this.driveRequest++;
        this.loadVideosBtn.disabled = false;
        setLiveText(this.loadVideosBtn, 'Load videos');
    }

    private clearDriveSelection(): void {
        this.finishDriveLoad();
        clearMessages(this.sourceMessages);
        this.videoListComponent.clear();
        this.selectedDriveVideos = [];
        this.updateSelection();
    }

    private updateSourceVisibility(): void {
        const isDrive = this.currentVideoSource === 'drive';
        this.driveSourceSection.classList.toggle('hidden', !isDrive);
        this.driveVideoListSection.classList.toggle('hidden', !isDrive);
        this.uploadSourceSection.classList.toggle('hidden', isDrive);
        this.switchSourceBtn.setAttribute('aria-pressed', String(isDrive));
    }

    private updateSelection(): void {
        const count = this.currentVideoSource === 'drive'
            ? this.selectedDriveVideos.length
            : Number(this.uploadSource.file !== null);
        this.conversionFormComponent.setSelectionCount(count);
    }

    private async submitConversion(convert: HTMLButtonElement): Promise<void> {
        const restoreFocus = convert.matches(':focus-visible');
        const isDrive = this.currentVideoSource === 'drive';
        if (isDrive && this.loadVideosBtn.disabled) this.finishDriveLoad();
        clearMessages(this.sourceMessages);
        clearMessages(this.messageArea);
        this.switchSourceBtn.disabled = true;
        this.conversionFormComponent.setBusy(isDrive ? 'Starting…' : 'Uploading…');
        const clearPending = showMessage(this.librarySubmission,
            isDrive ? 'Starting Drive conversions…' : 'Uploading video…', 'info', 0);
        try {
            if (isDrive) await this.submitDriveConversion();
            else await this.submitUploadConversion();
        } finally {
            clearPending();
            this.switchSourceBtn.disabled = false;
            this.conversionFormComponent.setBusy(null);
            // Disabling the fieldset drops keyboard focus. Respect navigation during the request.
            if (restoreFocus && this.currentTab === 'convert' && document.activeElement === document.body) {
                if (!convert.disabled) convert.focus();
                else if (isDrive) this.folderIdInput.focus();
                else this.uploadSource.focusPicker();
            }
        }
    }

    private showSubmissionFailure(detail: string, summary: string, type: 'warning' | 'error' = 'error'): void {
        showMessage(this.sourceMessages, detail, type);
        if (this.currentTab === 'files') {
            showMessage(this.librarySubmission, `${summary} Open Convert to retry.`, type);
        }
    }

    async loadVideosFromDrive(): Promise<void> {
        // Only proceed if Drive is the selected source
        if (this.currentVideoSource !== 'drive') return;

        clearMessages(this.messageArea);
        const folderId = configManager.extractFolderId(this.folderIdInput.value);
        if (!folderId) {
            this.finishDriveLoad();
            this.folderIdInput.focus();
            showMessage(this.sourceMessages, 'Please enter a valid Google Drive folder ID or URL.', 'error');
            return;
        }

        const request = ++this.driveRequest;
        this.loadVideosBtn.disabled = true;
        setLiveText(this.loadVideosBtn, 'Loading…');
        clearMessages(this.sourceMessages);

        try {
            const videos: Video[] = await apiService.listVideos(folderId);
            if (request !== this.driveRequest) return;
            this.videoListComponent.displayVideos(videos);
            this.selectedDriveVideos = []; // Reset selection when loading new videos
            this.updateSelection();
        } catch (error: unknown) {
            if (request !== this.driveRequest) return;
            console.error('Error loading videos:', error);
            const errorMessage = error instanceof Error ? error.message : 'Unknown error';
            showMessage(this.sourceMessages, `Failed to load videos: ${errorMessage}`, 'error');
        } finally {
            if (request === this.driveRequest) this.finishDriveLoad();
        }
    }

    async submitDriveConversion(): Promise<void> {
        // Only proceed if Drive is the selected source
        if (this.currentVideoSource !== 'drive') return;

        if (this.selectedDriveVideos.length === 0) {
            showMessage(this.sourceMessages, 'Please select at least one video from Google Drive first.', 'error');
            return;
        }

        const options: ConversionOptions = this.conversionFormComponent.getConversionOptions();

        const videoCount = this.selectedDriveVideos.length;
        const results = await Promise.all(this.selectedDriveVideos.map(async video => {
            const conversionData = {
                fileId: video.id,
                fileName: video.name,
                mimeType: video.mimeType || '',
                targetFormat: options.targetFormat,
                quality: options.quality,
                reverseVideo: options.reverseVideo,
                removeSound: options.removeSound
            };
            try {
                const response = await apiService.convertFromDrive(conversionData);
                return response.success ? null : { video, reason: response.error || 'Unknown error' };
            } catch (error: unknown) {
                const message = error instanceof Error ? error.message : 'Unknown error';
                console.error(`Drive conversion start error for ${video.name}:`, error);
                return { video, reason: message };
            }
        }));

        const failures = results.filter(result => result !== null);
        const started = videoCount - failures.length;
        const summary = `Started ${started} Drive conversion${started === 1 ? '' : 's'}.`;
        if (failures.length) {
            const { video, reason } = failures[0];
            const result = `${summary} ${failures.length} failed.`;
            this.showSubmissionFailure(`${result} ${video.name}: ${reason}`, result, started ? 'warning' : 'error');
        } else {
            showMessage(this.messageArea, `${summary} Track progress below.`, 'success');
        }

        // Trigger active conversions refresh
        this.activeConversionsComponent.loadActiveConversions();

        this.videoListComponent.setSelection(failures.map(failure => failure.video));
    }

    async submitUploadConversion(): Promise<void> {
        // Only proceed if Upload is the selected source
        if (this.currentVideoSource !== 'upload') return;

        if (!this.uploadSource.file) {
            showMessage(this.sourceMessages, 'Please select a file to upload first.', 'error');
            return;
        }

        const options: ConversionOptions = this.conversionFormComponent.getConversionOptions();
        const file = this.uploadSource.file;
        const failureSummary = `Upload of ${file.name} failed.`;

        // Show and reset progress bar
        this.uploadProgressContainer.classList.remove('hidden');
        this.uploadProgressBar.style.width = '0%';
        this.uploadProgressPercent.textContent = '0%';

        try {
            // Pass progress callback function to update UI
            const response = await apiService.uploadAndConvert(
                file,
                options,
                (percent) => {
                    this.uploadProgressBar.style.width = `${percent}%`;
                    this.uploadProgressPercent.textContent = `${percent}%`;
                }
            );

            if (response.success) {
                showMessage(
                    this.messageArea,
                    `Converting ${file.name}. Track progress below.`,
                    'success'
                );
                // Trigger active conversions refresh
                this.activeConversionsComponent.loadActiveConversions();
                // Clear file input after successful start
                this.uploadSource.clear();
            } else {
                this.showSubmissionFailure(
                    `Upload/conversion failed for ${file.name}: ${response.error || 'Unknown error'}`,
                    failureSummary
                );
            }
        } catch (error: unknown) {
            const errorMessage = error instanceof Error ? error.message : 'Unknown error';
            this.showSubmissionFailure(
                `Error starting upload/conversion for ${file.name}: ${errorMessage}`,
                failureSummary
            );
            console.error(`Upload/conversion start error for ${file.name}:`, error);
        } finally {
            this.resetUploadProgress();
        }
    }

    private resetUploadProgress(): void {
        this.uploadProgressContainer.classList.add('hidden');
        this.uploadProgressBar.style.width = '0%';
        this.uploadProgressPercent.textContent = '0%';
    }

    async handleResetFolderId(): Promise<void> {
        clearMessages(this.messageArea);
        this.folderIdInput.value = '';
        this.clearDriveSelection();
        await this.loadDefaultFolder('reset');
    }

    async loadDefaultFolder(reason: 'startup' | 'reset'): Promise<void> {
        const request = this.driveRequest;
        const isStale = () => request !== this.driveRequest || this.folderIdInput.value !== '';
        try {
            const { defaultDriveFolderId } = await apiService.getServerConfig();
            if (isStale()) return;
            this.folderIdInput.value = defaultDriveFolderId;
            if (reason === 'reset') {
                showMessage(this.sourceMessages, defaultDriveFolderId
                    ? 'Folder ID input cleared. Server default loaded.'
                    : 'Folder ID input cleared.', 'info');
            }
        } catch (error: unknown) {
            if (isStale()) return;
            console.error('Error loading server configuration:', error);
            if (reason === 'reset') {
                showMessage(this.sourceMessages, 'Folder ID input cleared, but failed to load server default.', 'warning');
            } else {
                const message = error instanceof Error ? error.message : 'Failed to load server configuration.';
                showMessage(this.messageArea, message, 'error');
            }
        }
    }

    activateTab(tabId: string): void {
        this.currentTab = tabId;
        this.switchSourceBtn.hidden = tabId !== 'convert';

        this.tabButtons.forEach(button => {
            const isActive = button.dataset.tab === tabId;
            if (isActive) {
                button.setAttribute('aria-current', 'true');
            } else {
                button.removeAttribute('aria-current');
            }
        });

        this.tabPanels.forEach(panel => {
            panel.classList.toggle('hidden', panel.id !== `${tabId}-panel`);
        });

        // Load data specific to the activated tab
        if (tabId === 'files') {
            this.fileListComponent.loadFiles();
        } else if (tabId === 'convert') {
            // Returning to Convert reveals the detailed failure. Keep any pending notice for a round trip.
            if (!this.switchSourceBtn.disabled) clearMessages(this.librarySubmission);
            // Ensure correct source sections are visible when switching TO convert tab
            this.updateSourceVisibility();
        }
    }

    destroy(): void {
        this.appAbortController.abort();
        this.activeConversionsComponent.destroy();
        this.uploadSource.clear();
    }
}

// Initialize the application once the DOM is fully loaded
document.addEventListener('DOMContentLoaded', () => {
    const app = new App();
    window.addEventListener('beforeunload', () => {
        app.destroy();
    });
});
