import { afterEach, describe, expect, it, vi } from 'vitest';
import { copyText } from './copy';

// jsdom has no execCommand; the fake records what a real browser would copy.
function fakeExecCommand(result: boolean) {
  const seen = { text: '', parent: null as Element | null };
  document.execCommand = vi.fn(() => {
    const field = document.activeElement as HTMLTextAreaElement;
    seen.text = field.value.slice(field.selectionStart, field.selectionEnd);
    seen.parent = field.parentElement;
    return result;
  });
  return seen;
}
const setClipboard = (value: unknown) => Object.defineProperty(navigator, 'clipboard', { value, configurable: true });

describe('copyText', () => {
  afterEach(() => {
    document.body.innerHTML = '';
    setClipboard(undefined);
  });

  it('uses navigator.clipboard when it is there', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    setClipboard({ writeText });
    await expect(copyText('abc')).resolves.toBe(true);
    expect(writeText).toHaveBeenCalledWith('abc');
  });

  it('copies without navigator.clipboard from a field inside the dialog, then gives the focus back', async () => {
    setClipboard(undefined);
    document.body.innerHTML = '<div role="dialog"><button>Copy</button></div>';
    const button = document.querySelector('button')!;
    button.focus();
    const seen = fakeExecCommand(true);
    await expect(copyText('one\ntwo')).resolves.toBe(true);
    expect(seen.text).toBe('one\ntwo');
    expect(seen.parent).toBe(button.parentElement);
    expect(document.querySelector('textarea')).toBeNull();
    expect(button).toHaveFocus();
  });

  it('stays inside a dialog that has the focus itself', async () => {
    setClipboard(undefined);
    document.body.innerHTML = '<div role="dialog" tabindex="-1"></div>';
    const dialog = document.querySelector('div')!;
    dialog.focus();
    const seen = fakeExecCommand(true);
    await copyText('abc');
    expect(seen.parent).toBe(dialog);
  });

  it('says false when both ways fail', async () => {
    setClipboard({ writeText: vi.fn().mockRejectedValue(new Error('denied')) });
    fakeExecCommand(false);
    await expect(copyText('abc')).resolves.toBe(false);
    expect(document.querySelector('textarea')).toBeNull();
  });
});
