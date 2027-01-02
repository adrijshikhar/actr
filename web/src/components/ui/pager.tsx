import { ChevronLeft } from '@/components/animate-ui/icons/chevron-left';
import { ChevronRight } from '@/components/animate-ui/icons/chevron-right';
import { IconButton } from './button';
import { RollingCount } from './rolling-count';
import { cn } from '@/lib/utils';

export interface PagerProps {
  page: number;
  pageSize: number;
  total: number;
  itemLabel?: string;
  onPageChange: (nextPage: number) => void;
  className?: string;
}

export function Pager({ page, pageSize, total, itemLabel = 'runs', onPageChange, className }: PagerProps) {
  const totalPages = Math.max(1, Math.ceil(total / pageSize));
  const safePage = Math.max(1, Math.min(page, totalPages));
  const start = total === 0 ? 0 : (safePage - 1) * pageSize + 1;
  const end = Math.min(safePage * pageSize, total);
  const range = total === 0 ? '0 of ' : `${start} to ${end} of `;

  return (
    <div
      className={cn(
        'label-13 flex h-10 shrink-0 select-none items-center justify-between border-t px-4 pb-px tabular-nums text-gray-900',
        className
      )}
    >
      <span>{range}<RollingCount value={total} /> {itemLabel}</span>
      <div className="flex items-center gap-4">
        <span>Page {safePage} of {totalPages}</span>
        <div className="flex items-center gap-2">
          <IconButton size="tiny" label="Previous" icon={ChevronLeft} disabled={safePage <= 1} onClick={() => onPageChange(safePage - 1)} />
          <IconButton size="tiny" label="Next" icon={ChevronRight} disabled={safePage >= totalPages} onClick={() => onPageChange(safePage + 1)} />
        </div>
      </div>
    </div>
  );
}
