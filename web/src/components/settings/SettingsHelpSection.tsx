import { ExternalLink } from 'lucide-react';
import { ActionLink } from '@/components/ui/card';
import { CommandBox } from '@/components/ui/controls';
import { useOtherServer } from '@/components/ui/server-title';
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
  { name: 'Install the background service', command: 'actr runner install' },
  { name: 'Start the daemon', command: 'actr runner start' },
  { name: 'Send jobs to this computer', caption: 'Add this to the workflow file.', command: 'runs-on: self-hosted' },
];

/** For another server the caption says where the command has to run. */
function captionFor({ command, caption }: (typeof STEPS)[number], other: string): string | undefined {
  if (!other) return caption;
  if (command === 'actr register') return `For a second repository, see Documentation. Run this on ${other}, in the folder of the repository:`;
  return command.startsWith('actr runner') ? `Run this on ${other}:` : caption;
}

function Command({ command, isPhone }: { command: string; isPhone: boolean }) {
  return <CommandBox command={command} size={isPhone ? 'default' : 'small'} className={isPhone ? 'w-full' : 'w-[260px]'} />;
}

function StepNumber({ value }: { value: number }) {
  return (
    <span className="label-12 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border text-gray-900">
      {value}
    </span>
  );
}

function ExternalRow({ href, label }: { href: string; label: string }) {
  return (
    <div className="py-1">
      {/* The highlight reaches past the text, which stays in line with the other rows. */}
      <a
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        className="group label-14 hit-44 -mx-3 flex min-h-10 items-center justify-between gap-3 rounded-md px-3 font-medium text-gray-1000 transition-colors duration-150 hover:bg-gray-100 active:bg-gray-200"
      >
        <span>{label}</span>
        <ExternalLink className="h-4 w-4 shrink-0 text-gray-900 group-hover:text-gray-1000" aria-hidden="true" />
      </a>
    </div>
  );
}

export function SettingsHelpSection({ onOpenRunners, isPhone = false }: SettingsHelpSectionProps) {
  const other = useOtherServer();
  return (
    <>
      <Group title="Get started">
        {STEPS.map((step, index) => (
          <Row key={step.command} name={step.name} caption={captionFor(step, other)} lead={<StepNumber value={index + 1} />} stack={isPhone}>
            <Command command={step.command} isPhone={isPhone} />
          </Row>
        ))}
      </Group>
      <Group title="Something is wrong?">
        <Row name="A job stays queued" caption="All slots are in use, no runner has its labels, or the daemon is stopped.">
          <ActionLink label="Runners" onClick={onOpenRunners} className={cn(isPhone && 'min-h-10')} />
        </Row>
        <Row name={`Check ${other || 'this computer'}`} caption="Looks for Git and Node.js." stack={isPhone}>
          <Command command="actr doctor" isPhone={isPhone} />
        </Row>
        <ExternalRow href={DOCS_URL} label="Documentation" />
        <ExternalRow href={REPORT_URL} label="Report a problem" />
      </Group>
    </>
  );
}
