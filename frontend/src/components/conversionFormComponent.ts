import { ConversionOptions, ConversionQuality } from '../types';
import { setLiveText } from '../utils/utils';

/** Keep the visible action and the submitted options tied to the same native controls. */
export class ConversionFormComponent {
    private readonly format: HTMLSelectElement;
    private readonly quality: HTMLSelectElement;
    private readonly reverse: HTMLInputElement;
    private readonly mute: HTMLInputElement;
    private readonly button: HTMLButtonElement;
    private readonly label: HTMLElement;
    private count = 0;

    constructor(private readonly fields: HTMLFieldSetElement) {
        this.format = fields.querySelector('#target-format')!;
        this.quality = fields.querySelector('#conversion-quality')!;
        this.reverse = fields.querySelector('#reverse-video')!;
        this.mute = fields.querySelector('#remove-sound')!;
        this.button = fields.querySelector('#convert-btn')!;
        this.label = this.button.querySelector('span')!;
        this.format.addEventListener('change', () => this.updateAction());
        this.updateAction();
    }

    setSelectionCount(count: number): void {
        this.count = count;
        this.updateAction();
    }

    setBusy(message: string | null): void {
        this.fields.disabled = message !== null;
        if (message) setLiveText(this.label, message);
        else this.updateAction();
    }

    private updateAction(): void {
        if (this.fields.disabled) return;
        this.button.disabled = this.count === 0;
        const quantity = this.count > 1 ? ` ${this.count}` : '';
        setLiveText(this.label, `Convert${quantity} to ${this.format.value.toUpperCase()}`);
    }

    getConversionOptions(): ConversionOptions {
        return {
            targetFormat: this.format.value,
            quality: this.quality.value as ConversionQuality,
            reverseVideo: this.reverse.checked,
            removeSound: this.mute.checked,
        };
    }
}
