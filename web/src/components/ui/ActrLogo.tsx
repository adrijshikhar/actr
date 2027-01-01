import { cn } from '@/lib/utils';

const RIBBON_PATH =
  'M13.75 6.57H18.25L23.4 15.49H18.9L16 10.47L9.88 21.07H11.39L13.75 19.71H18.25L21.01 21.3L19.06 24.68L16 22.91L11.64 25.43H7.14L5 21.73Z';
const CHEVRON_PATH =
  'M19.76 16.99H24.26L27 21.73L24.86 25.43H20.36L22.5 21.73Z';

export interface ActrLogoProps {
  kind?: 'mark' | 'lockup';
  size?: number;
  className?: string;
}

export function ActrLogo({ kind = 'mark', size = 28, className }: ActrLogoProps) {
  const safeSize = Math.max(16, size);
  const mark = (
    <svg
      width={safeSize}
      height={safeSize}
      viewBox="0 0 32 32"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      role="img"
      aria-label="actr"
      className="flex-shrink-0 select-none text-actr-heading"
    >
      <path d={RIBBON_PATH} fill="currentColor" />
      <path d={CHEVRON_PATH} className="fill-actr-accent" />
    </svg>
  );

  if (kind === 'mark') {
    return <span className={cn('inline-flex items-center', className)}>{mark}</span>;
  }

  return (
    <span className={cn('inline-flex items-center gap-2.5 min-w-0 select-none', className)}>
      {mark}
      <span className="text-[14px] leading-[20px] font-semibold tracking-tight text-actr-heading">
        actr
      </span>
      <span className="text-[12px] leading-[16px] font-medium text-actr-muted-text bg-actr-muted px-1.5 py-0.5 rounded-actr-sm flex-shrink-0">
        web
      </span>
    </span>
  );
}
