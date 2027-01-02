import * as React from 'react';
import { Search, SlidersHorizontal } from 'lucide-react';
import { Button, IconButton } from '@/components/ui/button';
import { Drawer } from '@/components/ui/drawer';
import { Input } from '@/components/ui/input';
import { Chip, OptionGroup } from '@/components/ui/phone';
import { LEVEL_OPTIONS, type Level } from './logFormat';

interface PhoneLogToolsProps {
  placeholder: string;
  search: string;
  onSearch: (q: string) => void;
  level: '' | Level;
  onLevel: (level: '' | Level) => void;
  /** Only the runner log has it. */
  runner?: { value: string; names: string[]; onChange: (runner: string) => void };
  title: string;
  /** Text of the button that closes the drawer. */
  showLabel: string;
  onClear: () => void;
}

function Chips({ level, onLevel, runner }: Pick<PhoneLogToolsProps, 'level' | 'onLevel' | 'runner'>) {
  if (!level && !runner?.value) return null;
  return (
    <div className="flex flex-wrap gap-2 px-4 pb-3">
      {level && <Chip onRemove={() => onLevel('')}>{LEVEL_OPTIONS.find((option) => option.value === level)!.label}</Chip>}
      {runner?.value && <Chip onRemove={() => runner.onChange('')}>{runner.value}</Chip>}
    </div>
  );
}

/** Search, filter button, chips and the filter drawer. */
export function PhoneLogTools(props: PhoneLogToolsProps) {
  const { placeholder, search, onSearch, level, onLevel, runner, title, showLabel, onClear } = props;
  const [open, setOpen] = React.useState(false);
  return (
    <div className="shrink-0">
      <div className="flex items-center gap-2 px-4 py-3">
        <Input type="search" sizeVariant="large" aria-label={placeholder} placeholder={placeholder} value={search}
          onChange={(event) => onSearch(event.target.value)} leadingIcon={<Search className="size-4" aria-hidden="true" />} />
        <IconButton label="Filters" icon={SlidersHorizontal} size="phone" onClick={() => setOpen(true)} />
      </div>
      <Chips level={level} onLevel={onLevel} runner={runner} />
      <Drawer open={open} onOpenChange={setOpen} title={title} footer={
        <>
          <Button variant="secondary" size="large" onClick={onClear}>Clear</Button>
          <Button size="large" onClick={() => setOpen(false)}>{showLabel}</Button>
        </>
      }>
        <OptionGroup label="Level" value={level} options={LEVEL_OPTIONS} onValueChange={onLevel} />
        {runner && (
          <OptionGroup label="Runner" value={runner.value} onValueChange={runner.onChange}
            options={[{ value: '', label: 'All runners' }, ...[...runner.names, 'daemon'].map((name) => ({ value: name, label: name }))]} />
        )}
      </Drawer>
    </div>
  );
}
