import React, { useRef, useId } from 'react';
import { X } from 'lucide-react';
import { cn } from '@/lib/utils';
import { useFocusTrap } from '@/lib/a11y';
import { Button } from './button';

export interface ModalDialogProps {
  open: boolean;
  onClose: () => void;
  title: string;
  description?: string;
  children: React.ReactNode;
  footer?: React.ReactNode;
  className?: string;
  closeDisabled?: boolean;
}

export function ModalDialog({
  open,
  onClose,
  title,
  description,
  children,
  footer,
  className,
  closeDisabled = false,
}: ModalDialogProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const titleId = useId();
  const descId = useId();

  useFocusTrap(open, containerRef, () => {
    if (!closeDisabled) onClose();
  });

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/65 backdrop-blur-sm"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget && !closeDisabled) {
          onClose();
        }
      }}
    >
      <div
        ref={containerRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descId : undefined}
        tabIndex={-1}
        className={cn(
          'w-full max-w-md rounded-geist bg-surface-1 border border-border-strong shadow-2xl overflow-hidden',
          className
        )}
      >
        <div className="flex items-start justify-between gap-3 px-4 py-3.5 border-b border-border">
          <div className="min-w-0">
            <h2 id={titleId} className="text-[16px] leading-[22px] font-semibold text-foreground">
              {title}
            </h2>
            {description && (
              <p id={descId} className="text-[13px] leading-5 text-foreground-secondary mt-0.5">
                {description}
              </p>
            )}
          </div>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={onClose}
            disabled={closeDisabled}
            aria-label="Close dialog"
            className="flex-shrink-0 -mr-1 -mt-0.5"
          >
            <X className="w-4 h-4" />
          </Button>
        </div>

        <div className="p-4">{children}</div>

        {footer && (
          <div className="flex items-center justify-end gap-2 px-4 py-3 border-t border-border bg-surface-2">
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}
