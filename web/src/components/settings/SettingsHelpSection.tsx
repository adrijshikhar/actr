import * as React from 'react';
import { ArrowRight, ExternalLink } from 'lucide-react';
import { CommandCopy } from '@/components/ui/controls';
import { cn } from '@/lib/utils';

export interface SettingsHelpSectionProps {
  onOpenRunners: () => void;
  isPhone?: boolean;
}

const DOCS_URL = 'https://github.com/adrijshikhar/actr#readme';
const REPORT_URL = 'https://github.com/adrijshikhar/actr/issues/new';

function HelpRow({
  title,
  caption,
  control,
}: {
  title: string;
  caption?: string;
  control: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-2">
      <div className="min-w-0 flex-1">
        <div className="text-[13px] leading-[20px] font-medium text-actr-heading">{title}</div>
        {caption && <div className="text-[12px] leading-[16px] text-actr-muted-text">{caption}</div>}
      </div>
      <div className="flex-shrink-0">{control}</div>
    </div>
  );
}

function GetStartedGroup() {
  return (
    <div className="space-y-2">
      <h4 className="text-[13px] leading-[20px] font-semibold text-actr-heading">Get started</h4>
      <div className="divide-y divide-actr-border rounded-actr border border-actr-border">
        <HelpRow
          title="1. Connect a repository"
          caption="Run this in its folder. For a second repository, see Documentation."
          control={<CommandCopy command="actr register" />}
        />
        <HelpRow title="2. Install the background service" control={<CommandCopy command="actr service install" />} />
        <HelpRow title="3. Start the daemon" control={<CommandCopy command="actr service start" />} />
        <HelpRow
          title="4. Send jobs to this computer"
          caption="Add this to the workflow file."
          control={<CommandCopy command="runs-on: self-hosted" />}
        />
      </div>
    </div>
  );
}

function TroubleshootingGroup({ onOpenRunners, isPhone }: { onOpenRunners: () => void; isPhone: boolean }) {
  return (
    <div className="space-y-2">
      <h4 className="text-[13px] leading-[20px] font-semibold text-actr-heading">Something is wrong?</h4>
      <div className="divide-y divide-actr-border rounded-actr border border-actr-border">
        <HelpRow
          title="A job stays queued"
          caption="All slots are in use, no runner has its labels, or the daemon is stopped."
          control={
            <button
              type="button"
              onClick={onOpenRunners}
              className={cn(
                'inline-flex items-center gap-1 rounded-actr-sm text-[13px] leading-[20px] font-medium text-actr-accent-text hover:underline cursor-pointer',
                'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface',
                isPhone && 'min-h-[44px] px-1'
              )}
            >
              <span>Runners</span>
              <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          }
        />
        <HelpRow title="Check this computer" caption="Looks for Git and Node.js." control={<CommandCopy command="actr doctor" />} />
      </div>
    </div>
  );
}

function HelpExternalLinks({ isPhone }: { isPhone: boolean }) {
  const linkClass = cn(
    'inline-flex items-center gap-1 rounded-actr-sm text-[13px] leading-[20px] font-medium text-actr-accent-text hover:underline',
    'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface',
    isPhone && 'min-h-[44px]'
  );
  return (
    <div className="flex flex-wrap items-center gap-4 pt-1">
      <a href={DOCS_URL} target="_blank" rel="noopener noreferrer" className={linkClass}>
        <span>Documentation</span>
        <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
      </a>
      <a href={REPORT_URL} target="_blank" rel="noopener noreferrer" className={linkClass}>
        <span>Report a problem</span>
        <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
      </a>
    </div>
  );
}

export function SettingsHelpSection({ onOpenRunners, isPhone = false }: SettingsHelpSectionProps) {
  return (
    <section aria-labelledby="settings-help-heading" className="space-y-4">
      <h3 id="settings-help-heading" className="text-[15px] leading-[22px] font-semibold text-actr-heading">
        Help
      </h3>
      <GetStartedGroup />
      <TroubleshootingGroup onOpenRunners={onOpenRunners} isPhone={isPhone} />
      <HelpExternalLinks isPhone={isPhone} />
    </section>
  );
}
