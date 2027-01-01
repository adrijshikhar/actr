import type React from 'react';

export interface AnsiSegment {
  text: string;
  className?: string;
  style?: React.CSSProperties;
}

const FG_CLASS_MAP: Record<number, string> = {
  30: 'ansi-fg-black',
  31: 'ansi-fg-red',
  32: 'ansi-fg-green',
  33: 'ansi-fg-yellow',
  34: 'ansi-fg-blue',
  35: 'ansi-fg-magenta',
  36: 'ansi-fg-cyan',
  37: 'ansi-fg-white',
  90: 'ansi-fg-bright-black',
  91: 'ansi-fg-bright-red',
  92: 'ansi-fg-bright-green',
  93: 'ansi-fg-bright-yellow',
  94: 'ansi-fg-bright-blue',
  95: 'ansi-fg-bright-magenta',
  96: 'ansi-fg-bright-cyan',
  97: 'ansi-fg-bright-white',
};

const BG_CLASS_MAP: Record<number, string> = {
  40: 'ansi-bg-black',
  41: 'ansi-bg-red',
  42: 'ansi-bg-green',
  43: 'ansi-bg-yellow',
  44: 'ansi-bg-blue',
  45: 'ansi-bg-magenta',
  46: 'ansi-bg-cyan',
  47: 'ansi-bg-white',
  100: 'ansi-bg-black',
  101: 'ansi-bg-red',
  102: 'ansi-bg-green',
  103: 'ansi-bg-yellow',
  104: 'ansi-bg-blue',
  105: 'ansi-bg-magenta',
  106: 'ansi-bg-cyan',
  107: 'ansi-bg-white',
};

function clampRgb(n: number): number {
  return Math.max(0, Math.min(255, Number.isFinite(n) ? Math.round(n) : 0));
}

function ansi256ToRgb(code: number): string {
  if (code >= 16 && code <= 231) {
    const idx = code - 16;
    const r = Math.floor(idx / 36);
    const g = Math.floor((idx % 36) / 6);
    const b = idx % 6;
    return `rgb(${r ? r * 40 + 55 : 0}, ${g ? g * 40 + 55 : 0}, ${b ? b * 40 + 55 : 0})`;
  }
  const gray = clampRgb((code - 232) * 10 + 8);
  return `rgb(${gray}, ${gray}, ${gray})`;
}

/**
 * Strips ANSI color and control escape sequences.
 */
export function stripAnsi(str: string): string {
  return str.replace(/\r/g, '').replace(/(?:\u001b|\\033|\\e)\[[0-9;]*[a-zA-Z]/g, '');
}

/**
 * Parses a single line containing ANSI escape sequences into theme-aware CSS-class segments.
 */
export function parseAnsiLine(rawLine: string): AnsiSegment[] {
  if (!rawLine) return [{ text: '' }];

  const line = rawLine.replace(/\r/g, '');
  const regex = /(?:\u001b|\\033|\\e)\[([0-9;]*)([a-zA-Z])/g;
  const segments: AnsiSegment[] = [];
  let lastIndex = 0;

  let bold = false;
  let dim = false;
  let italic = false;
  let underline = false;
  let fgClass: string | undefined;
  let bgClass: string | undefined;
  let fgCustom: string | undefined;
  let bgCustom: string | undefined;

  const pushSegment = (text: string) => {
    if (!text) return;
    const classes: string[] = [];
    if (fgClass) classes.push(fgClass);
    if (bgClass) classes.push(bgClass);
    if (bold) classes.push('font-semibold');
    if (dim) classes.push('opacity-65');
    if (italic) classes.push('italic');
    if (underline) classes.push('underline');

    const style: React.CSSProperties | undefined =
      fgCustom || bgCustom ? { color: fgCustom, backgroundColor: bgCustom } : undefined;

    segments.push({
      text,
      className: classes.length > 0 ? classes.join(' ') : undefined,
      style,
    });
  };

  let match: RegExpExecArray | null;
  while ((match = regex.exec(line)) !== null) {
    if (match.index > lastIndex) {
      pushSegment(line.substring(lastIndex, match.index));
    }

    if (match[2] === 'm') {
      const codeStr = match[1];
      const codes = codeStr ? codeStr.split(';').map((c) => parseInt(c, 10)) : [0];

      for (let i = 0; i < codes.length; i++) {
        const code = Number.isNaN(codes[i]) ? 0 : codes[i];
        if (code === 0) {
          bold = false;
          dim = false;
          italic = false;
          underline = false;
          fgClass = undefined;
          bgClass = undefined;
          fgCustom = undefined;
          bgCustom = undefined;
        } else if (code === 1) {
          bold = true;
        } else if (code === 2) {
          dim = true;
        } else if (code === 3) {
          italic = true;
        } else if (code === 4) {
          underline = true;
        } else if (code === 22) {
          bold = false;
          dim = false;
        } else if (code === 23) {
          italic = false;
        } else if (code === 24) {
          underline = false;
        } else if (code === 39) {
          fgClass = undefined;
          fgCustom = undefined;
        } else if (code === 49) {
          bgClass = undefined;
          bgCustom = undefined;
        } else if (FG_CLASS_MAP[code]) {
          fgClass = FG_CLASS_MAP[code];
          fgCustom = undefined;
        } else if (BG_CLASS_MAP[code]) {
          bgClass = BG_CLASS_MAP[code];
          bgCustom = undefined;
        } else if (code === 38 && codes[i + 1] === 5 && codes[i + 2] !== undefined) {
          const idx = Math.max(0, Math.min(255, codes[i + 2]));
          if (idx < 16) {
            fgClass = FG_CLASS_MAP[idx < 8 ? 30 + idx : 90 + (idx - 8)];
            fgCustom = undefined;
          } else {
            fgClass = undefined;
            fgCustom = ansi256ToRgb(idx);
          }
          i += 2;
        } else if (code === 48 && codes[i + 1] === 5 && codes[i + 2] !== undefined) {
          const idx = Math.max(0, Math.min(255, codes[i + 2]));
          if (idx < 16) {
            bgClass = BG_CLASS_MAP[idx < 8 ? 40 + idx : 100 + (idx - 8)];
            bgCustom = undefined;
          } else {
            bgClass = undefined;
            bgCustom = ansi256ToRgb(idx);
          }
          i += 2;
        } else if (code === 38 && codes[i + 1] === 2 && codes[i + 4] !== undefined) {
          fgClass = undefined;
          fgCustom = `rgb(${clampRgb(codes[i + 2])}, ${clampRgb(codes[i + 3])}, ${clampRgb(codes[i + 4])})`;
          i += 4;
        } else if (code === 48 && codes[i + 1] === 2 && codes[i + 4] !== undefined) {
          bgClass = undefined;
          bgCustom = `rgb(${clampRgb(codes[i + 2])}, ${clampRgb(codes[i + 3])}, ${clampRgb(codes[i + 4])})`;
          i += 4;
        }
      }
    }

    lastIndex = regex.lastIndex;
  }

  if (lastIndex < line.length) {
    pushSegment(line.substring(lastIndex));
  }

  return segments.length > 0 ? segments : [{ text: '' }];
}
