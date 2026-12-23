import configManager from '../config/configManager.js';
import { clearMessages, formatBytes, showMessage } from '../utils/utils.js';

// Some video containers are registered outside video/*.
const CONTAINER_TYPES = ['application/mxf', 'application/mp4', 'application/ogg'];

// OS file associations may identify transport streams as source, translation or 3D model files.
const STREAM_EXTENSIONS = ['.ts', '.mts', '.m2ts'];
const STREAM_ALIASES = [
    'text/plain', 'text/vnd.trolltech.linguist', 'text/typescript', 'application/typescript',
    'application/x-typescript', 'application/octet-stream', 'model/vnd.mts',
];

// Preview support is narrower than the set of formats FFmpeg can convert.
const PREVIEW_TYPES = [
    'video/mp4', 'video/webm', 'video/ogg', 'video/quicktime', 'video/x-m4v', 'video/matroska', 'video/x-matroska',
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
        this.input.accept = ['video/*', '.mxf', '.mkv', ...STREAM_EXTENSIONS, ...CONTAINER_TYPES].join(',');
        this.picker = container.querySelector('#upload-dropzone')!;
        this.details = container.querySelector('#upload-file-info')!;
        this.removeButton = container.querySelector('#upload-clear-btn')!;

        this.input.addEventListener('change', () => {
            const file = this.input.files?.[0];
            if (file) this.select(file);
        });
        this.removeButton.addEventListener('click', () => {
            this.clear();
            this.focusPicker();
        });

        container.addEventListener('dragover', event => {
            event.preventDefault();
            if (!this.input.matches(':disabled')) container.classList.add('dragover');
        });
        container.addEventListener('dragleave', event => {
            if (event.relatedTarget instanceof Node && container.contains(event.relatedTarget)) return;
            container.classList.remove('dragover');
        });
        container.addEventListener('drop', event => {
            event.preventDefault();
            container.classList.remove('dragover');
            const transfer = event.dataTransfer;
            const file = transfer?.files[0];
            if (!file) return;
            // The items list can include text before the first file.
            const item = Array.from(transfer.items ?? []).find(item => item.kind === 'file');
            this.select(file, item?.webkitGetAsEntry?.()?.isDirectory);
        });
    }

    get file(): File | null {
        return this.selection;
    }

    focusPicker(): void {
        this.input.focus();
    }

    /** Returns whether the server would refuse a file for its size, and tells the user if so. */
    refuseTooLarge(file: File): boolean {
        const limit = configManager.maxUploadSizeBytes;
        if (limit === undefined || file.size <= limit) return false;
        showMessage(this.messages,
            `"${file.name}" is too large. The server accepts videos up to ${formatBytes(limit)}.`, 'error');
        return true;
    }

    private select(file: File, isDirectory = false): void {
        if (this.input.matches(':disabled')) return;
        const isStream = STREAM_ALIASES.includes(file.type)
            && STREAM_EXTENSIONS.some(extension => file.name.toLowerCase().endsWith(extension));
        const isVideo = !file.type || file.type.startsWith('video/') || CONTAINER_TYPES.includes(file.type) || isStream;
        if (isDirectory || !isVideo) {
            this.input.value = '';
            showMessage(this.messages, `"${file.name}" does not look like a video file.`, 'error');
            return;
        }
        if (this.refuseTooLarge(file)) {
            this.input.value = '';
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
        if (previewType) {
            // The allowlist gates previews. The separate Blob makes the trusted MIME
            // source explicit to CodeQL (#19) without changing the bytes or upload.
            const previewBlob = new Blob([file], { type: previewType });
            const video = document.createElement('video');
            video.muted = true;
            video.playsInline = true;
            video.preload = 'metadata';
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
        this.preview.load();
        this.preview.remove();
        this.preview = undefined;
    }

    clear(): void {
        clearMessages(this.messages);
        this.releasePreview();
        this.selection = null;
        this.input.value = '';
        this.details.hidden = true;
        this.picker.hidden = false;
        this.onChange();
    }
}
