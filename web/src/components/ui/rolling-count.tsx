import { SlidingNumber } from '@animate-ui/react/primitives/texts/sliding-number';

/** For counts only: the digits that change roll, `--` for null, nothing moves on first load. */
export function RollingCount({ value }: { value: number | null }) {
  if (value === null || !Number.isFinite(value)) return <>--</>;
  return <SlidingNumber number={value} initiallyStable />;
}
