import * as React from 'react';
import { AnimateIcon } from '@animate-ui/react/icons';
import { EyeOff } from 'lucide-react';
import { Eye } from '@/components/animate-ui/icons/eye';
import { cn } from '@/lib/utils';
import { FieldError, type FieldSize } from './field';

export interface TextareaProps extends React.TextareaHTMLAttributes<HTMLTextAreaElement> {
  error?: string;
  sizeVariant?: FieldSize;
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

const isLargeField = (size?: FieldSize) => size === 'large' || size === 'phone';

function getTextareaClassName(
  large: boolean,
  secretToggle: boolean,
  useNativeMask: boolean,
  useMirrorMask: boolean,
  className?: string
) {
  return cn(
    'field min-h-[96px] w-full resize-y px-[11px] py-2',
    large ? 'copy-16 rounded-lg' : 'copy-14 rounded-md',
    secretToggle && 'pr-14 md:pr-9',
    useNativeMask && '[-webkit-text-security:disc]',
    useMirrorMask &&
      'relative z-10 bg-transparent font-mono text-transparent caret-gray-1000 selection:bg-blue-200 selection:text-transparent',
    className
  );
}

export function SecretEyeButton({ isMasked, onClick, what = 'secret value', className }: {
  isMasked: boolean;
  onClick: () => void;
  what?: string;
  className?: string;
}) {
  return (
    <AnimateIcon animateOnHover asChild>
    <button
      type="button"
      onClick={onClick}
      aria-label={`${isMasked ? 'Show' : 'Hide'} ${what}`}
      className={cn(
        'absolute right-1.5 top-1.5 z-20 inline-flex h-11 w-11 cursor-pointer items-center justify-center rounded-md text-gray-900 hover:bg-gray-100 hover:text-gray-1000 md:h-7 md:w-7',
        className
      )}
    >
      {isMasked ? <Eye size={16} strokeWidth={1.5} /> : <EyeOff size={16} strokeWidth={1.5} />}
    </button>
    </AnimateIcon>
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
  ({ className, error, sizeVariant, secretToggle = false, masked, onMaskedChange, id, value, defaultValue, onChange, onScroll, ...props }, ref) => {
    const fallbackId = React.useId();
    const fieldId = id ?? fallbackId;
    const errorId = error ? `${fieldId}-error` : undefined;
    const mirrorRef = React.useRef<HTMLDivElement | null>(null);
    const s = useMaskedTextareaState({ secretToggle, masked, onMaskedChange, value, defaultValue });

    return (
      <div className="w-full">
        <div className={cn('relative rounded-md', s.useMirrorMask && 'bg-background-100')}>
          {s.useMirrorMask && (
            <div
              ref={mirrorRef}
              aria-hidden="true"
              data-testid="textarea-masked-mirror"
              className={cn(
                'pointer-events-none absolute inset-0 overflow-hidden whitespace-pre-wrap wrap-break-word px-3 py-[9px] pr-14 font-mono text-gray-1000 md:pr-9',
                isLargeField(sizeVariant) ? 'copy-16' : 'copy-14'
              )}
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
            className={getTextareaClassName(isLargeField(sizeVariant), secretToggle, s.useNativeMask, s.useMirrorMask, className)}
            {...props}
          />
          {secretToggle && <SecretEyeButton isMasked={s.isMasked} onClick={s.toggle} />}
        </div>
        <FieldError id={errorId} error={error} />
      </div>
    );
  }
);
Textarea.displayName = 'Textarea';

export { Textarea };
