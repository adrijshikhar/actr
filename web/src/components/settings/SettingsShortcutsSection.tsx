import type * as React from 'react';
import { Keycap } from '@/components/ui/controls';
import { Group, Row } from './SettingsRows';

function Shortcut({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <Row name={label}>
      <div className="flex items-center gap-1">{children}</div>
    </Row>
  );
}

export function SettingsShortcutsSection() {
  return (
    <>
      <Group title="Everywhere">
        <Shortcut label="Open Help"><Keycap>?</Keycap></Shortcut>
        <Shortcut label="Close a dialog, the search or full screen"><Keycap>Esc</Keycap></Shortcut>
      </Group>
      <div>
        <Group title="Run logs">
          <Shortcut label="Search"><Keycap kind="command" /><Keycap>F</Keycap></Shortcut>
          <Shortcut label="Next match"><Keycap>Enter</Keycap></Shortcut>
          <Shortcut label="Previous match"><Keycap>Shift</Keycap><Keycap>Enter</Keycap></Shortcut>
          <Shortcut label="Full screen"><Keycap>Z</Keycap></Shortcut>
        </Group>
        <p className="copy-13 border-t pt-3 text-gray-900">On Windows and Linux, use Ctrl for the first key.</p>
      </div>
    </>
  );
}
