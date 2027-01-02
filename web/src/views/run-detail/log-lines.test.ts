import { describe, expect, it } from 'vitest';
import { formatClockTime } from '@/lib/format';
import { parseAnsiLine, parseLogLine } from './log-lines';

describe('parseLogLine', () => {
  it('formats the leading timestamp as a clock time', () => {
    const raw = '2027-01-01T13:59:12Z Verified Go version: 1.27.4';
    const utcParsed = parseLogLine(raw, 'utc');
    expect(utcParsed.time).toBe('13:59:12');
    expect(utcParsed.plainMessage).toBe('Verified Go version: 1.27.4');
    expect(parseLogLine(raw, 'local').time).toBe(formatClockTime('2027-01-01T13:59:12Z', 'local'));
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
    expect(segments[0]?.style?.color).toBe('var(--ds-red-900)');
  });
  it('keeps truecolor component values separate from error detection', () => {
    const parsed = parseLogLine('\u001b[38;2;31;90;100mcolor sample\u001b[0m', 'utc');
    expect(parsed.kind).toBe('normal');
    expect(parseAnsiLine('\u001b[38;2;31;90;100mcolor sample')[0]?.style?.color).toBe('rgb(31, 90, 100)');
    expect(parseAnsiLine('\u001b[38;2;360;90;100minvalid color')[0]?.style?.color).toBeUndefined();
  });


  it('puts the text of a coloured check line at the same place as other lines', () => {
    const line = parseLogLine('\u001b[32m✓\u001b[0m  sandbox ready', 'utc');
    expect(line.mark).toBe('check');
    expect(line.segments.map((seg) => seg.text).join('')).toBe('sandbox ready');
  });
});
