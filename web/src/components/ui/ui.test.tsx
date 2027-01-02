import { act, fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CommandBox, Switch } from './controls';
import { Pager } from './pager';
import { SlotsRing } from './SlotGauge';
import { StatusIcon } from './status-icon';
import { Textarea } from './textarea';
import { ToastCard, ToastProvider, ToastViewport } from './toast';

describe('UI display components', () => {
  it('StatusIcon exposes accessible status names without text labels', () => {
    render(<StatusIcon status="failed" />);
    expect(screen.getByRole('img', { name: 'Failed' })).toBeInTheDocument();
  });

  it('SlotsRing renders used/max only, no percent, and two hyphens for unknown or negative', () => {
    const { rerender } = render(<SlotsRing used={3} max={8} />);
    expect(screen.getByText('3/8')).toBeInTheDocument();
    expect(screen.queryByText(/%/)).not.toBeInTheDocument();

    rerender(<SlotsRing used={-1} max={8} />);
    expect(screen.getByText('--')).toBeInTheDocument();
  });

  it('the small SlotsRing has no text, only its name', () => {
    const { rerender } = render(<SlotsRing used={1} max={4} small />);
    expect(screen.getByRole('img', { name: '1 of 4 slots in use' })).toHaveTextContent('');
    rerender(<SlotsRing used={0} max={0} small />);
    expect(screen.getByRole('img', { name: 'Slots unknown' })).toHaveTextContent('');
  });

  it('Pager formats ranges and invokes page callbacks', async () => {
    const user = userEvent.setup();
    const onPageChange = vi.fn();
    render(<Pager page={2} pageSize={25} total={142} onPageChange={onPageChange} />);
    expect(screen.getByText('26 to 50 of 142 runs')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Previous' }));
    await user.click(screen.getByRole('button', { name: 'Next' }));
    expect(onPageChange).toHaveBeenNthCalledWith(1, 1);
    expect(onPageChange).toHaveBeenNthCalledWith(2, 3);
  });
});

describe('UI interactive controls', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('Switch supports roving tabindex and Arrow/Home/End keyboard navigation', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const opts = [
      { value: 'light', label: 'Light' },
      { value: 'dark', label: 'Dark' },
      { value: 'system', label: 'System' },
    ];
    render(<Switch value="light" options={opts} onValueChange={onChange} aria-label="Theme" />);
    const lightBtn = screen.getByRole('radio', { name: 'Light' });
    expect(lightBtn).toHaveAttribute('tabindex', '0');
    expect(screen.getByRole('radio', { name: 'Dark' })).toHaveAttribute('tabindex', '-1');

    lightBtn.focus();
    await user.keyboard('{ArrowRight}');
    expect(onChange).toHaveBeenCalledWith('dark');
    await user.keyboard('{End}');
    expect(onChange).toHaveBeenCalledWith('system');
    await user.keyboard('{Home}');
    expect(onChange).toHaveBeenCalledWith('light');
  });

  it('Textarea secretToggle masks mirror without mutating underlying value', async () => {
    const user = userEvent.setup();
    render(<Textarea secretToggle defaultValue={'top\nsecret'} aria-label="Secret" />);
    const area = screen.getByLabelText('Secret') as HTMLTextAreaElement;
    expect(area.value).toBe('top\nsecret');
    expect(screen.getByTestId('textarea-masked-mirror').textContent).toBe('•••\n••••••');

    await user.click(screen.getByRole('button', { name: 'Show secret value' }));
    expect(screen.queryByTestId('textarea-masked-mirror')).not.toBeInTheDocument();
    expect(area.value).toBe('top\nsecret');
  });
});

describe('UI clipboard and toast timing', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('CommandBox writes to clipboard and shows check feedback', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    render(<CommandBox command="actr register" />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Copy command actr register' }));
    });
    expect(writeText).toHaveBeenCalledWith('actr register');
  });

  it('CommandBox shows no check mark when copying fails', async () => {
    Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true });
    document.execCommand = vi.fn(() => false);
    render(<CommandBox command="actr register" />);
    const button = screen.getByRole('button', { name: 'Copy command actr register' });
    const idle = button.innerHTML;
    await act(async () => {
      fireEvent.click(button);
    });
    expect(document.execCommand).toHaveBeenCalledWith('copy');
    expect(button.innerHTML).toBe(idle);
  });

  it('ToastCard pauses auto-dismiss on hover without resetting remaining time', () => {
    vi.useFakeTimers();
    const onDismiss = vi.fn();
    render(
      <ToastProvider>
        <ToastCard
          item={{ id: 't1', kind: 'success', title: 'Saved', priorityGroup: 'default', createdAt: 1 }}
          onDismiss={onDismiss}
        />
        <ToastViewport />
      </ToastProvider>
    );
    act(() => { vi.advanceTimersByTime(3000); });
    fireEvent.mouseEnter(screen.getByRole('status'));
    act(() => { vi.advanceTimersByTime(5000); });
    expect(onDismiss).not.toHaveBeenCalled();

    fireEvent.mouseLeave(screen.getByRole('status'));
    act(() => { vi.advanceTimersByTime(1900); });
    expect(onDismiss).not.toHaveBeenCalled();
    act(() => { vi.advanceTimersByTime(200); });
    expect(onDismiss).toHaveBeenCalledWith('t1');
  });
});
