import { describe, expect, it } from 'vitest';
import { formatClockTime } from '@/lib/format';
import { parseAnsiLine, parseLogLine } from './log-lines';

describe('parseLogLine', () => {
  it('formats leading UTC timestamp for desktop and phone', () => {
    const raw = '2027-01-01T13:59:12Z Verified Go version: 1.27.4';
    const utcParsed = parseLogLine(raw, 'utc');
    expect(utcParsed.timestampDesktop).toBe('2027-01-01T13:59:12Z');
    expect(utcParsed.timestampPhone).toBe('13:59:12');
    expect(utcParsed.plainMessage).toBe('Verified Go version: 1.27.4');

    const localParsed = parseLogLine(raw, 'local');
    expect(localParsed.timestampPhone).toBe(formatClockTime('2027-01-01T13:59:12Z', 'local'));
    expect(localParsed.timestampDesktop).toContain(localParsed.timestampPhone!);
  });

  it('classifies failed lines and subsequent Go test error detail lines as error', () => {
    const failHeader = parseLogLine('2027-01-01T13:27:26Z --- FAIL: TestDeadlock (165.20s)', 'utc');
    expect(failHeader.kind).toBe('error');

    const detail = parseLogLine('2027-01-01T13:27:26Z     integration_test.go:189: context deadline exceeded', 'utc', true);
    expect(detail.kind).toBe('error');

    const exitLine = parseLogLine('2027-01-01T13:30:00Z FAIL: exit status 1', 'utc');
    expect(exitLine.kind).toBe('error');
  });

  it('classifies group and success lines and maps ANSI codes to CSS variables', () => {
    const groupLine = parseLogLine('\u001b[1;34m##[group]Set up job\u001b[0m', 'utc');
    expect(groupLine.kind).toBe('group');

    const okLine = parseLogLine('\u001b[32m✓ Toolchain ready\u001b[0m', 'utc');
    expect(okLine.kind).toBe('success');

    const segments = parseAnsiLine('\u001b[31merror\u001b[0m');
    expect(segments[0]?.style?.color).toBe('var(--actr-err)');
  });
  it('keeps truecolor component values separate from error detection', () => {
    const parsed = parseLogLine('\u001b[38;2;31;90;100mcolor sample\u001b[0m', 'utc');
    expect(parsed.kind).toBe('normal');
    expect(parseAnsiLine('\u001b[38;2;31;90;100mcolor sample')[0]?.style?.color).toBe('rgb(31, 90, 100)');
    expect(parseAnsiLine('\u001b[38;2;360;90;100minvalid color')[0]?.style?.color).toBeUndefined();
  });

});
