import * as React from 'react';
import { Keycap } from '@/components/ui/controls';

function ShortcutRow({ label, keys }: { label: string; keys: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-3 px-4 py-2">
      <span className="text-[13px] leading-[20px] font-medium text-actr-heading">{label}</span>
      <div className="flex items-center gap-1 flex-shrink-0">{keys}</div>
    </div>
  );
}

export function SettingsShortcutsSection() {
  return (
    <section aria-labelledby="settings-shortcuts-heading" className="space-y-4">
      <h3 id="settings-shortcuts-heading" className="text-[15px] leading-[22px] font-semibold text-actr-heading">
        Shortcuts
      </h3>

      <div className="space-y-2">
        <h4 className="text-[13px] leading-[20px] font-semibold text-actr-heading">Everywhere</h4>
        <div className="divide-y divide-actr-border rounded-actr border border-actr-border">
          <ShortcutRow label="Open Help" keys={<Keycap>?</Keycap>} />
          <ShortcutRow label="Close a dialog, the search or full screen" keys={<Keycap>Esc</Keycap>} />
        </div>
      </div>

      <div className="space-y-2">
        <h4 className="text-[13px] leading-[20px] font-semibold text-actr-heading">Run logs</h4>
        <div className="divide-y divide-actr-border rounded-actr border border-actr-border">
          <ShortcutRow
            label="Search"
            keys={
              <>
                <Keycap kind="command" />
                <Keycap>F</Keycap>
              </>
            }
          />
          <ShortcutRow label="Next match" keys={<Keycap>Enter</Keycap>} />
          <ShortcutRow
            label="Previous match"
            keys={
              <>
                <Keycap>Shift</Keycap>
                <Keycap>Enter</Keycap>
              </>
            }
          />
          <ShortcutRow label="Full screen" keys={<Keycap>Z</Keycap>} />
        </div>
      </div>

      <p className="text-[12px] leading-[16px] text-actr-muted-text">
        On Windows and Linux, use Ctrl for the first key.
      </p>
    </section>
  );
}
