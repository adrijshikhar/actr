import { ExternalLink } from 'lucide-react';
import { ActionLink } from '@/components/ui/card';
import { CommandBox } from '@/components/ui/controls';
import { cn } from '@/lib/utils';
import { Group, Row } from './SettingsRows';

export interface SettingsHelpSectionProps {
  onOpenRunners: () => void;
  isPhone?: boolean;
}

const DOCS_URL = 'https://github.com/adrijshikhar/actr#readme';
const REPORT_URL = 'https://github.com/adrijshikhar/actr/issues/new';

const STEPS = [
  { name: 'Connect a repository', caption: 'Run this in its folder. For a second repository, see Documentation.', command: 'actr register' },
  { name: 'Install the background service', command: 'actr service install' },
  { name: 'Start the daemon', command: 'actr service start' },
  { name: 'Send jobs to this computer', caption: 'Add this to the workflow file.', command: 'runs-on: self-hosted' },
];

function Command({ command, isPhone }: { command: string; isPhone: boolean }) {
  return <CommandBox command={command} size={isPhone ? 'default' : 'small'} className={isPhone ? 'w-full' : 'w-[260px]'} />;
}

function StepNumber({ value }: { value: number }) {
  return (
    <span className="label-12 flex h-5 w-5 flex-shrink-0 items-center justify-center rounded-full border text-gray-900">
      {value}
    </span>
  );
}

function ExternalRow({ href, label }: { href: string; label: string }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="label-14 flex min-h-12 items-center justify-between gap-3 font-medium text-gray-1000 hover:bg-gray-100"
    >
      <span>{label}</span>
      <ExternalLink className="h-4 w-4 flex-shrink-0 text-gray-900" aria-hidden="true" />
    </a>
  );
}

export function SettingsHelpSection({ onOpenRunners, isPhone = false }: SettingsHelpSectionProps) {
  return (
    <>
      <Group title="Get started">
        {STEPS.map((step, index) => (
          <Row key={step.command} name={step.name} caption={step.caption} lead={<StepNumber value={index + 1} />} stack={isPhone}>
            <Command command={step.command} isPhone={isPhone} />
          </Row>
        ))}
      </Group>
      <Group title="Something is wrong?">
        <Row name="A job stays queued" caption="All slots are in use, no runner has its labels, or the daemon is stopped.">
          <ActionLink label="Runners" onClick={onOpenRunners} className={cn(isPhone && 'min-h-10')} />
        </Row>
        <Row name="Check this computer" caption="Looks for Git and Node.js." stack={isPhone}>
          <Command command="actr doctor" isPhone={isPhone} />
        </Row>
        <ExternalRow href={DOCS_URL} label="Documentation" />
        <ExternalRow href={REPORT_URL} label="Report a problem" />
      </Group>
    </>
  );
}
