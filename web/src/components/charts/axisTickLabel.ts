export function axisTickLabel(value: string): string {
  return value.replaceAll(' ', '\u00a0');
}
