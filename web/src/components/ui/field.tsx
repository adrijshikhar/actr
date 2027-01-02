/** What Input, Select and Textarea share. */
export type FieldSize =
  | 'small'
  | 'medium'
  | 'large'
  // old names, remove when no view uses them
  | 'default'
  | 'phone';

const SMALL = 'label-14 h-8 rounded-md';
const LARGE = 'copy-16 h-10 rounded-lg';

const FIELD_SIZE_CLASS: Record<FieldSize, string> = {
  small: SMALL,
  medium: 'label-14 h-9 rounded-md',
  large: LARGE,
  default: SMALL,
  phone: LARGE,
};

export function fieldSizeClass(size: FieldSize = 'medium'): string {
  return FIELD_SIZE_CLASS[size];
}

export function FieldError({ id, error }: { id?: string; error?: string }) {
  if (!error) return null;
  return (
    <p id={id} className="label-13 mt-2 text-red-900">
      {error}
    </p>
  );
}
