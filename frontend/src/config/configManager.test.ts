import { describe, expect, it } from 'vitest';
import configManager from './configManager';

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
