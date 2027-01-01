import { ChevronLeft, ChevronRight } from 'lucide-react';
import { Button } from './button';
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
  const summary = total === 0 ? `0 of 0 ${itemLabel}` : `${start} to ${end} of ${total} ${itemLabel}`;

  return (
    <div
      className={cn(
        'flex h-[57px] items-center justify-between border-t border-actr-border px-4 text-[11px] leading-[16px] text-actr-muted-text tabular-nums select-none',
        className
      )}
    >
      <span>{summary}</span>
      <div className="flex items-center gap-2">
        <span>Page {safePage} of {totalPages}</span>
        <div className="flex items-center gap-1">
          <Button
            variant="outline"
            size="icon"
            className="h-11 w-11 md:h-8 md:w-8"
            aria-label="Previous"
            disabled={safePage <= 1}
            onClick={() => onPageChange(safePage - 1)}
          >
            <ChevronLeft className="h-4 w-4" aria-hidden="true" />
          </Button>
          <Button
            variant="outline"
            size="icon"
            className="h-11 w-11 md:h-8 md:w-8"
            aria-label="Next"
            disabled={safePage >= totalPages}
            onClick={() => onPageChange(safePage + 1)}
          >
            <ChevronRight className="h-4 w-4" aria-hidden="true" />
          </Button>
        </div>
      </div>
    </div>
  );
}
