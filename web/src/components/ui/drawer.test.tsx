import * as React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, expect, it, vi } from 'vitest';
import { AppShell } from '@/components/shell/AppShell';
import { AppProvider, useAppContext } from '@/context/AppContext';
import { Drawer } from './drawer';

afterEach(() => { vi.unstubAllGlobals(); });

function Page() {
  const { pushToast } = useAppContext();
  const [open, setOpen] = React.useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>Filters</button>
      <Drawer open={open} onOpenChange={setOpen} title="Filter runs">
        <button type="button" onClick={() => pushToast({ id: 't', kind: 'success', title: 'Secret saved' })}>Push</button>
      </Drawer>
    </>
  );
}

it('holds a message back until the drawer is closed', async () => {
  vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {})));
  const user = userEvent.setup();
  render(<AppProvider><AppShell><Page /></AppShell></AppProvider>);
  await user.click(screen.getByRole('button', { name: 'Filters' }));
  await user.click(screen.getByRole('button', { name: 'Push' }));
  expect(screen.queryByText('Secret saved')).not.toBeInTheDocument();
  await user.keyboard('{Escape}');
  expect(await screen.findByText('Secret saved')).toBeInTheDocument();
});
