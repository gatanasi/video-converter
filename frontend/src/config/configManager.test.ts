import { describe, expect, it, vi } from 'vitest';
import configManager from './configManager';
import apiService from '../api/apiService';

describe('loadServerConfig', () => {
    it('remembers how large an upload may be', async () => {
        const config = { defaultDriveFolderId: 'folder', maxUploadSizeBytes: 1000 };
        vi.spyOn(apiService, 'getServerConfig')
            .mockResolvedValueOnce(config)
            .mockRejectedValueOnce(new Error('Offline'));

        expect(configManager.maxUploadSizeBytes).toBeUndefined();
        await expect(configManager.loadServerConfig()).resolves.toEqual(config);
        expect(configManager.maxUploadSizeBytes).toBe(1000);
        await expect(configManager.loadServerConfig()).rejects.toThrow('Offline');
        expect(configManager.maxUploadSizeBytes).toBe(1000);
    });
});

describe('extractFolderId', () => {
    it('extracts the ID from a Drive folder URL', () => {
        expect(
            configManager.extractFolderId('https://drive.google.com/drive/folders/1AbC_dEf-123?usp=sharing')
        ).toBe('1AbC_dEf-123');
    });

    it('extracts the ID from a legacy folderview URL', () => {
        expect(
            configManager.extractFolderId('https://drive.google.com/folderview?id=1AbC_dEf-123')
        ).toBe('1AbC_dEf-123');
    });

    it('accepts a bare folder ID', () => {
        expect(configManager.extractFolderId(' 1AbC_dEf-123 ')).toBe('1AbC_dEf-123');
    });

    it('returns an empty string for invalid input', () => {
        expect(configManager.extractFolderId('')).toBe('');
        expect(configManager.extractFolderId('not a folder id!')).toBe('');
    });
});
