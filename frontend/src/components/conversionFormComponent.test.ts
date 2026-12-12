import { beforeEach, describe, expect, it } from 'vitest';
import { loadPage } from '../test/loadPage';
import { ConversionFormComponent } from './conversionFormComponent';

describe('ConversionFormComponent', () => {
    let container: HTMLFieldSetElement;
    let component: ConversionFormComponent;
    let button: HTMLButtonElement;

    beforeEach(() => {
        loadPage();
        container = document.querySelector('#conversion-options-section')!;
        button = container.querySelector('#convert-btn')!;
        component = new ConversionFormComponent(container);
    });

    it('uses a disabled action and the existing default options until a video is selected', () => {
        expect(container.querySelector('legend')?.textContent).toBe('Video and output settings');
        expect(button.disabled).toBe(true);
        expect(button.textContent).toContain('Convert to MOV');
        expect(component.getConversionOptions()).toEqual({
            targetFormat: 'mov',
            quality: 'default',
            reverseVideo: false,
            removeSound: true,
        });
    });

    it('reflects the output choice in the action and keeps API values unchanged', () => {
        const format = container.querySelector<HTMLSelectElement>('#target-format')!;
        component.setSelectionCount(1);
        format.value = 'mp4';
        format.dispatchEvent(new Event('change'));
        container.querySelector<HTMLSelectElement>('#conversion-quality')!.value = 'high';
        container.querySelector<HTMLInputElement>('#reverse-video')!.checked = true;
        container.querySelector<HTMLInputElement>('#remove-sound')!.checked = false;

        expect(button.disabled).toBe(false);
        expect(button.textContent).toContain('Convert to MP4');
        expect(component.getConversionOptions()).toEqual({
            targetFormat: 'mp4',
            quality: 'high',
            reverseVideo: true,
            removeSound: false,
        });
    });

    it('locks settings while submitting and restores the current batch count and format', () => {
        component.setSelectionCount(3);
        component.setBusy('Starting…');
        component.setSelectionCount(2);
        expect(button.matches(':disabled')).toBe(true);
        expect(button.textContent).toContain('Starting…');
        component.setBusy(null);
        expect(button.matches(':disabled')).toBe(false);
        expect(button.textContent).toContain('Convert 2 to MOV');
        component.setSelectionCount(0);
        expect(button.disabled).toBe(true);
    });
});
