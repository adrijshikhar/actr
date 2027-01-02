import { cn } from '@/lib/utils';

const BODY_PATH = 'M1 0H4V1H1ZM4 1H5V4H4V3H1V2H4ZM0 3H1V4H0ZM1 4H4V5H1Z';
const PIXEL_PATH = 'M4 4H5V5H4Z';

export interface ActrLogoProps {
  kind?: 'mark' | 'lockup';
  size?: number;
  className?: string;
}

export function ActrLogo({ kind = 'mark', size = 20, className }: ActrLogoProps) {
  // A multiple of 5 keeps every pixel of the 5×5 mark sharp.
  const sharpSize = Math.max(15, Math.floor(size / 5) * 5);
  const mark = (
    <svg
      width={sharpSize}
      height={sharpSize}
      viewBox="0 0 5 5"
      role="img"
      aria-label="actr"
      className="shrink-0"
    >
      <path d={BODY_PATH} className="fill-gray-1000" />
      <path d={PIXEL_PATH} className="fill-blue-700" />
    </svg>
  );
  return (
    <span className={cn('inline-flex min-w-0 select-none items-center gap-3', className)}>
      {kind === 'lockup' ? (
        // One px more right and below: the mark is heavier on its right side.
        <span className="flex h-8 w-8 shrink-0 rounded-lg border border-gray-500 bg-background-100 pl-[7px] pt-[7px]">{mark}</span>
      ) : mark}
      {kind === 'lockup' && <span className="heading-16 text-gray-1000">actr</span>}
    </span>
  );
}
