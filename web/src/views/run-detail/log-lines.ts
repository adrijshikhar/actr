import type * as React from 'react';
import { formatClockTime, type LogTimeMode } from '@/lib/format';

export interface AnsiSegment {
  text: string;
  style?: React.CSSProperties;
}

export type LogLineKind = 'normal' | 'group' | 'success' | 'error';

export interface ParsedLogLine {
  timestampDesktop: string | null;
  timestampPhone: string | null;
  kind: LogLineKind;
  segments: AnsiSegment[];
  plainMessage: string;
}

const ANSI_REGEX = /(?:\u001b|\\033|\\e)\[([0-9;]*)([a-zA-Z])/g;
const LEADING_TS_REGEX = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2}))(?: |\t|$)/;

const ANSI_FG_MAP: Record<number, string> = {
  30: 'var(--actr-muted-text)',
  31: 'var(--actr-err)',
  32: 'var(--actr-ok)',
  33: 'var(--actr-warn)',
  34: 'var(--actr-accent-text)',
  35: 'var(--actr-chart-net)',
  36: 'var(--actr-accent-text)',
  37: 'var(--actr-fg)',
  90: 'var(--actr-chart-axis)',
  91: 'var(--actr-err)',
  92: 'var(--actr-ok)',
  93: 'var(--actr-warn)',
  94: 'var(--actr-accent-text)',
  95: 'var(--actr-chart-net)',
  96: 'var(--actr-accent-text)',
  97: 'var(--actr-heading)',
};

const ANSI_BG_MAP: Record<number, string> = {
  40: 'var(--actr-secondary)',
  41: 'var(--actr-err-bg)',
  42: 'var(--actr-ok-bg)',
  43: 'var(--actr-warn-bg)',
  44: 'var(--actr-selection)',
  45: 'var(--actr-secondary)',
  46: 'var(--actr-selection)',
  47: 'var(--actr-muted)',
};

export function stripAnsi(str: string): string {
  return str.replace(/\r/g, '').replace(ANSI_REGEX, '');
}

function isValidByte(n: number): boolean {
  return Number.isInteger(n) && n >= 0 && n <= 255;
}

function parseSgrCodes(paramStr: string): number[] {
  if (!paramStr) return [0];
  return paramStr.split(';').map((part) => {
    if (part === '') return 0;
    const n = Number(part);
    return Number.isInteger(n) ? n : 0;
  });
}

function ansi256ToColor(code: number): string | undefined {
  if (!isValidByte(code)) return undefined;
  if (code < 16) {
    return ANSI_FG_MAP[code < 8 ? 30 + code : 90 + (code - 8)] || 'var(--actr-fg)';
  }
  if (code <= 231) {
    const idx = code - 16;
    const r = Math.floor(idx / 36);
    const g = Math.floor((idx % 36) / 6);
    const b = idx % 6;
    const ch = (v: number) => (v ? v * 40 + 55 : 0);
    return `rgb(${ch(r)}, ${ch(g)}, ${ch(b)})`;
  }
  const gray = Math.min(255, (code - 232) * 10 + 8);
  return `rgb(${gray}, ${gray}, ${gray})`;
}

interface StyleState {
  bold: boolean;
  dim: boolean;
  italic: boolean;
  underline: boolean;
  color?: string;
  bgColor?: string;
}

function buildStyle(s: StyleState): React.CSSProperties | undefined {
  if (!s.bold && !s.dim && !s.italic && !s.underline && !s.color && !s.bgColor) return undefined;
  return {
    color: s.color,
    backgroundColor: s.bgColor,
    fontWeight: s.bold ? 600 : undefined,
    opacity: s.dim ? 0.65 : undefined,
    fontStyle: s.italic ? 'italic' : undefined,
    textDecoration: s.underline ? 'underline' : undefined,
  };
}

function stepSgrSequence(
  codes: number[],
  onCode?: (code: number) => void,
  onExtendedColor?: (isBg: boolean, color: string) => void
): boolean {
  let hasRed = false;
  for (let i = 0; i < codes.length; i++) {
    const c = codes[i];
    if ((c === 38 || c === 48) && codes[i + 1] === 2 && i + 4 < codes.length) {
      const r = codes[i + 2];
      const g = codes[i + 3];
      const b = codes[i + 4];
      if (isValidByte(r) && isValidByte(g) && isValidByte(b)) {
        onExtendedColor?.(c === 48, `rgb(${r}, ${g}, ${b})`);
      }
      i += 4;
      continue;
    }
    if ((c === 38 || c === 48) && codes[i + 1] === 5 && i + 2 < codes.length) {
      const color = ansi256ToColor(codes[i + 2]);
      if (color) onExtendedColor?.(c === 48, color);
      i += 2;
      continue;
    }
    if (c === 31 || c === 91) hasRed = true;
    onCode?.(c);
  }
  return hasRed;
}

function applyBasicSgrCode(c: number, state: StyleState): void {
  if (c === 0) {
    state.bold = false;
    state.dim = false;
    state.italic = false;
    state.underline = false;
    state.color = undefined;
    state.bgColor = undefined;
  } else if (c === 1) state.bold = true;
  else if (c === 2) state.dim = true;
  else if (c === 3) state.italic = true;
  else if (c === 4) state.underline = true;
  else if (c === 22) { state.bold = false; state.dim = false; }
  else if (c === 23) state.italic = false;
  else if (c === 24) state.underline = false;
  else if (c === 39) state.color = undefined;
  else if (c === 49) state.bgColor = undefined;
  else if (ANSI_FG_MAP[c]) state.color = ANSI_FG_MAP[c];
  else if (ANSI_BG_MAP[c]) state.bgColor = ANSI_BG_MAP[c];
}

function applySgrCodes(codes: number[], state: StyleState): void {
  stepSgrSequence(
    codes,
    (c) => applyBasicSgrCode(c, state),
    (isBg, color) => {
      if (isBg) state.bgColor = color;
      else state.color = color;
    }
  );
}

function hasRedAnsiSgr(rawLine: string): boolean {
  const regex = new RegExp(ANSI_REGEX.source, 'g');
  let match: RegExpExecArray | null;
  while ((match = regex.exec(rawLine)) !== null) {
    if (match[2] === 'm' && stepSgrSequence(parseSgrCodes(match[1]))) {
      return true;
    }
  }
  return false;
}

export function parseAnsiLine(rawLine: string): AnsiSegment[] {
  if (!rawLine) return [{ text: '' }];
  const line = rawLine.replace(/\r/g, '');
  const regex = new RegExp(ANSI_REGEX.source, 'g');
  const segments: AnsiSegment[] = [];
  const state: StyleState = { bold: false, dim: false, italic: false, underline: false };
  let lastIndex = 0;

  let match: RegExpExecArray | null;
  while ((match = regex.exec(line)) !== null) {
    if (match.index > lastIndex) {
      const text = line.substring(lastIndex, match.index);
      if (text) segments.push({ text, style: buildStyle(state) });
    }
    if (match[2] === 'm') {
      applySgrCodes(parseSgrCodes(match[1]), state);
    }
    lastIndex = regex.lastIndex;
  }

  if (lastIndex < line.length) {
    segments.push({ text: line.substring(lastIndex), style: buildStyle(state) });
  }
  return segments.length > 0 ? segments : [{ text: '' }];
}

export function formatLogTimestamp(iso: string, mode: LogTimeMode): { desktop: string; phone: string } {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return { desktop: iso, phone: iso };
  }
  const pad = (n: number) => String(n).padStart(2, '0');
  const phone = formatClockTime(date, mode);
  if (mode === 'utc') {
    const y = date.getUTCFullYear();
    const m = pad(date.getUTCMonth() + 1);
    const d = pad(date.getUTCDate());
    return { desktop: `${y}-${m}-${d}T${phone}Z`, phone };
  }
  const y = date.getFullYear();
  const m = pad(date.getMonth() + 1);
  const d = pad(date.getDate());
  return { desktop: `${y}-${m}-${d} ${phone}`, phone };
}

function stripLeadingTimestampFromRaw(rawLine: string, tsLength: number): string {
  const regex = new RegExp(ANSI_REGEX.source, 'g');
  let plainSeen = 0;
  let pos = 0;
  let match: RegExpExecArray | null;

  while (plainSeen < tsLength && (match = regex.exec(rawLine)) !== null) {
    const chunkLen = match.index - pos;
    if (plainSeen + chunkLen >= tsLength) {
      const cut = pos + (tsLength - plainSeen);
      return rawLine.slice(cut).replace(/^(?:(?:\u001b|\\033|\\e)\[[0-9;]*[a-zA-Z])*\s?/, '');
    }
    plainSeen += chunkLen;
    pos = regex.lastIndex;
  }
  const cut = pos + (tsLength - plainSeen);
  return rawLine.slice(cut).replace(/^(?:(?:\u001b|\\033|\\e)\[[0-9;]*[a-zA-Z])*\s?/, '');
}

export function isErrorLogText(cleanMessage: string, rawLine: string, prevWasFailHeader = false): boolean {
  if (hasRedAnsiSgr(rawLine)) return true;
  const trimmed = cleanMessage.trim();
  if (!trimmed) return false;
  if (/^(?:##\[error\]|---\s*FAIL:|FAIL(?:\s|:|$)|Error:|ERR:|FATAL:|panic:|✗)/i.test(trimmed)) {
    return true;
  }
  if (/\bexit status [1-9]\d*\b/i.test(trimmed)) return true;
  if (prevWasFailHeader && /^\s*\S+:\d+:/.test(cleanMessage)) return true;
  return false;
}

export function parseLogLine(
  rawLine: string,
  mode: LogTimeMode,
  prevWasFailHeader = false
): ParsedLogLine {
  const normalizedRaw = rawLine.replace(/\r/g, '');
  const clean = stripAnsi(normalizedRaw);
  const tsMatch = clean.match(LEADING_TS_REGEX);
  let timestampDesktop: string | null = null;
  let timestampPhone: string | null = null;
  let messageRaw = normalizedRaw;
  let plainMessage = clean;

  if (tsMatch) {
    const formatted = formatLogTimestamp(tsMatch[1], mode);
    timestampDesktop = formatted.desktop;
    timestampPhone = formatted.phone;
    plainMessage = clean.slice(tsMatch[0].length);
    messageRaw = stripLeadingTimestampFromRaw(normalizedRaw, tsMatch[1].length);
  }

  let kind: LogLineKind = 'normal';
  if (isErrorLogText(plainMessage, normalizedRaw, prevWasFailHeader)) {
    kind = 'error';
  } else if (/^\s*##\[(?:group|endgroup)\]/.test(plainMessage)) {
    kind = 'group';
  } else if (/^\s*(?:✓|---\s*PASS:)/.test(plainMessage)) {
    kind = 'success';
  }

  return {
    timestampDesktop,
    timestampPhone,
    kind,
    segments: parseAnsiLine(messageRaw),
    plainMessage,
  };
}
