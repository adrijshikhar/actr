import * as React from 'react';
import { Eye, EyeOff } from 'lucide-react';
import { cn } from '@/lib/utils';

export interface TextareaProps extends React.TextareaHTMLAttributes<HTMLTextAreaElement> {
  error?: string;
  secretToggle?: boolean;
  masked?: boolean;
  onMaskedChange?: (masked: boolean) => void;
}

function supportsWebkitTextSecurity(): boolean {
  return (
    typeof CSS !== 'undefined' &&
    typeof CSS.supports === 'function' &&
    CSS.supports('-webkit-text-security', 'disc')
  );
}

function maskSecretText(text: string): string {
  return text.replace(/[^\r\n]/g, '•');
}

function getTextareaClassName(
  hasError: boolean,
  secretToggle: boolean,
  useNativeMask: boolean,
  useMirrorMask: boolean,
  className?: string
) {
  return cn(
    'min-h-[80px] w-full rounded-actr border px-2.5 py-2 text-[13px] leading-[20px] transition-colors duration-150 resize-y',
    'focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50',
    secretToggle && 'pr-14 md:pr-9',
    useNativeMask && '[-webkit-text-security:disc]',
    useMirrorMask
      ? 'relative z-10 bg-transparent font-mono text-transparent caret-actr-fg placeholder:text-actr-muted-text selection:bg-actr-selection selection:text-transparent'
      : 'bg-actr-secondary text-actr-fg placeholder:text-actr-muted-text',
    hasError
      ? 'border-actr-err-solid ring-1 ring-inset ring-actr-err-solid'
      : 'border-actr-input hover:border-actr-muted-text focus-visible:border-actr-accent focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-actr-accent',
    className
  );
}

function SecretEyeButton({ isMasked, onClick }: { isMasked: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={isMasked ? 'Show secret value' : 'Hide secret value'}
      className="absolute right-1.5 top-1.5 z-20 inline-flex h-11 w-11 md:h-7 md:w-7 items-center justify-center rounded-actr-sm text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-secondary cursor-pointer"
    >
      {isMasked ? <Eye className="h-4 w-4" /> : <EyeOff className="h-4 w-4" />}
    </button>
  );
}

function useMaskedTextareaState(props: {
  secretToggle: boolean;
  masked?: boolean;
  onMaskedChange?: (masked: boolean) => void;
  value?: TextareaProps['value'];
  defaultValue?: TextareaProps['defaultValue'];
}) {
  const [internalMasked, setInternalMasked] = React.useState(true);
  const [uncontrolledValue, setUncontrolledValue] = React.useState(() =>
    props.defaultValue !== undefined ? String(props.defaultValue) : ''
  );
  const isMasked = props.masked ?? internalMasked;
  const nativeSupported = React.useMemo(() => supportsWebkitTextSecurity(), []);
  const useNativeMask = props.secretToggle && isMasked && nativeSupported;
  const useMirrorMask = props.secretToggle && isMasked && !nativeSupported;
  const rawValue = props.value !== undefined ? String(props.value) : uncontrolledValue;
  const toggle = () =>
    props.onMaskedChange ? props.onMaskedChange(!isMasked) : setInternalMasked(!isMasked);

  return { isMasked, useNativeMask, useMirrorMask, rawValue, setUncontrolledValue, toggle };
}

const Textarea = React.forwardRef<HTMLTextAreaElement, TextareaProps>(
  ({ className, error, secretToggle = false, masked, onMaskedChange, id, value, defaultValue, onChange, onScroll, ...props }, ref) => {
    const fallbackId = React.useId();
    const fieldId = id ?? fallbackId;
    const errorId = error ? `${fieldId}-error` : undefined;
    const mirrorRef = React.useRef<HTMLDivElement | null>(null);
    const s = useMaskedTextareaState({ secretToggle, masked, onMaskedChange, value, defaultValue });

    return (
      <div className="w-full">
        <div className={cn('relative rounded-actr', s.useMirrorMask && 'bg-actr-secondary')}>
          {s.useMirrorMask && (
            <div
              ref={mirrorRef}
              aria-hidden="true"
              data-testid="textarea-masked-mirror"
              className="pointer-events-none absolute inset-0 overflow-hidden whitespace-pre-wrap break-words px-2.5 py-2 pr-14 md:pr-9 font-mono text-[13px] leading-[20px] text-actr-fg"
            >
              {maskSecretText(s.rawValue)}
            </div>
          )}
          <textarea
            ref={ref}
            id={fieldId}
            value={value}
            defaultValue={defaultValue}
            onChange={(e) => { if (value === undefined) s.setUncontrolledValue(e.target.value); onChange?.(e); }}
            onScroll={(e) => { if (mirrorRef.current) mirrorRef.current.scrollTop = e.currentTarget.scrollTop; onScroll?.(e); }}
            aria-invalid={Boolean(error) || undefined}
            aria-describedby={errorId}
            className={getTextareaClassName(Boolean(error), secretToggle, s.useNativeMask, s.useMirrorMask, className)}
            {...props}
          />
          {secretToggle && <SecretEyeButton isMasked={s.isMasked} onClick={s.toggle} />}
        </div>
        {error && <p id={errorId} className="mt-1 text-[12px] leading-[16px] text-actr-err">{error}</p>}
      </div>
    );
  }
);
Textarea.displayName = 'Textarea';

export { Textarea };
