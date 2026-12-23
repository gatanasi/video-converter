/**
 * Defines shared TypeScript types and interfaces for the frontend application.
 */
export type ConversionQuality = 'default' | 'high' | 'fast';

export interface ConversionOptions {
    targetFormat: string;
    quality: ConversionQuality;
    reverseVideo: boolean;
    removeSound: boolean;
}

export interface DriveConversionRequest extends ConversionOptions {
    fileId: string;
    fileName: string;
}

export interface ConversionResponse {
    success: boolean;
    message?: string;
    error?: string;
    conversionId?: string;
}

/** The last three are final. See State in backend/internal/conversion/job.go. */
export type ConversionState =
    'queued' | 'downloading' | 'running' | 'finalizing' | 'done' | 'failed' | 'aborted';

export interface ConversionStatus {
    id: string;
    state: ConversionState;
    progress: number;
    error?: string;
    format: string;
    quality?: ConversionQuality;
    downloadUrl?: string;
    fileName?: string;
}

export interface Container {
    container: HTMLElement;
    messageContainer: HTMLElement;
}

export interface ActiveConversionsContainer extends Container {
    onConversionComplete?: () => void;
}

export interface VideoListContainer extends Container {
    onSelectVideos?: (selectedVideos: Video[]) => void;
}

export interface ServerConfig {
    defaultDriveFolderId: string;
    maxUploadSizeBytes: number;
}

export interface FileInfo {
    name: string;
    size: number;
    modTime: string; // ISO 8601 string
    url: string;
}

export interface Video {
    id: string;
    name: string;
    size?: number;
    mimeType?: string;
    modifiedTime?: string; // ISO 8601 string
}
