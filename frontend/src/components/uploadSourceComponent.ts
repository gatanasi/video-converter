import { clearMessages, formatBytes, showMessage } from '../utils/utils.js';

// Preview support is narrower than the set of formats FFmpeg can convert.
const PREVIEW_TYPES = [
    'video/mp4', 'video/webm', 'video/ogg', 'video/quicktime', 'video/x-m4v', 'video/x-matroska',
] as const;

/** Owns the local selection and its optional, silent first frame. */
export class UploadSourceComponent {
    private readonly input: HTMLInputElement;
    private readonly picker: HTMLElement;
    private readonly details: HTMLElement;
    private readonly removeButton: HTMLButtonElement;
    private preview?: HTMLVideoElement;
    private selection: File | null = null;

    constructor(
        container: HTMLElement,
        private readonly messages: HTMLElement,
        private readonly onChange: () => void,
    ) {
        this.input = container.querySelector('#file-upload')!;
        this.picker = container.querySelector('#upload-dropzone')!;
        this.details = container.querySelector('#upload-file-info')!;
        this.removeButton = container.querySelector('#upload-clear-btn')!;

        this.input.addEventListener('change', () => {
            const file = this.input.files?.[0];
            if (file) this.select(file);
        });
        this.removeButton.addEventListener('click', () => {
            this.clear();
            this.input.focus();
        });

        container.addEventListener('dragover', event => {
            event.preventDefault();
            if (!this.input.matches(':disabled')) container.classList.add('dragover');
        });
        container.addEventListener('dragleave', () => container.classList.remove('dragover'));
        container.addEventListener('drop', event => {
            event.preventDefault();
            container.classList.remove('dragover');
            const file = event.dataTransfer?.files[0];
            if (file) this.select(file);
        });
    }

    get file(): File | null {
        return this.selection;
    }

    private select(file: File): void {
        if (this.input.matches(':disabled')) return;
        if (file.type && !file.type.startsWith('video/')) {
            this.input.value = '';
            showMessage(this.messages, `"${file.name}" does not look like a video file.`, 'error');
            return;
        }

        this.releasePreview();
        clearMessages(this.messages);
        this.selection = file;
        this.picker.hidden = true;
        this.details.hidden = false;

        const name = this.details.querySelector<HTMLElement>('#upload-file-name')!;
        name.textContent = name.title = file.name;
        this.details.querySelector('#upload-file-size')!.textContent = formatBytes(file.size);
        const extension = /\.([a-z0-9]{1,4})$/i.exec(file.name)?.[1];
        this.details.querySelector('#source-format')!.textContent = extension?.toUpperCase() ?? 'Video';
        this.onChange();

        const previewType = PREVIEW_TYPES.find(type => type === file.type);
        if (previewType && URL.createObjectURL) {
            // Only expose a video-typed blob URL. Keep the original file for upload.
            const previewBlob = new Blob([file], { type: previewType });
            const video = document.createElement('video');
            video.muted = true;
            video.playsInline = true;
            video.preload = 'auto';
            video.setAttribute('aria-hidden', 'true');
            video.onerror = () => this.releasePreview();
            this.preview = video;
            this.details.prepend(video);
            video.src = URL.createObjectURL(previewBlob);
        }
        this.removeButton.focus({ preventScroll: true });
    }

    private releasePreview(): void {
        if (!this.preview) return;
        this.preview.onerror = null;
        URL.revokeObjectURL(this.preview.src);
        this.preview.removeAttribute('src');
        this.preview.remove();
        this.preview = undefined;
    }

    clear(): void {
        this.releasePreview();
        this.selection = null;
        this.input.value = '';
        this.details.hidden = true;
        this.picker.hidden = false;
        this.onChange();
    }
}
