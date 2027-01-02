import * as React from 'react';
import { UnencryptedNote } from '@/components/shell/UnencryptedNote';
import { ActrLogo } from '@/components/ui/ActrLogo';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { SecretEyeButton } from '@/components/ui/textarea';
import { useIsPhone } from '@/context/useToastController';
import { ApiError, fetchHealth } from '@/lib/api';
import { logIn } from '@/lib/session';
import { cn } from '@/lib/utils';

/** True when the server says that a key typed here would travel unencrypted. */
function useUnencryptedHealth(): boolean {
  const [unencrypted, setUnencrypted] = React.useState(false);
  React.useEffect(() => {
    const controller = new AbortController();
    fetchHealth(controller.signal).then(
      (health) => setUnencrypted(health.unencrypted === true),
      () => {} // No answer, no note.
    );
    return () => controller.abort();
  }, []);
  return unencrypted;
}

export function LoginPage({ onDone }: { onDone: () => void }) {
  const size = useIsPhone() ? 'large' : 'medium';
  const [key, setKey] = React.useState('');
  const [masked, setMasked] = React.useState(true);
  const [pending, setPending] = React.useState(false);
  const [error, setError] = React.useState<string>();
  const unencrypted = useUnencryptedHealth();

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (pending || !key.trim()) return;
    setPending(true);
    setError(undefined);
    try {
      await logIn(key.trim());
      onDone();
    } catch (err) {
      setPending(false);
      if (!(err instanceof ApiError)) setError('No answer. Is the server switched on?');
      else setError(err.code === 'wrong_key' ? 'This key does not work here.' : err.message);
    }
  };

  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-6 bg-background-200 p-4">
      <div className="flex items-center gap-3">
        <span aria-hidden="true" className="flex h-8 w-8 items-center justify-center rounded-lg border bg-background-100">
          <ActrLogo size={15} />
        </span>
        <span className="heading-16 text-gray-1000">actr</span>
      </div>
      <Card className="w-full max-w-[360px] md:p-4">
        <form onSubmit={(e) => void handleSubmit(e)} noValidate className="flex flex-col gap-4">
          <div>
            <h1 className="heading-16 text-gray-1000">Log in to actr</h1>
            <p className="label-13-mono mt-1 break-all text-gray-900">{window.location.host}</p>
          </div>
          {unencrypted && <UnencryptedNote />}
          <div>
            <label htmlFor="access-key" className="label-13 mb-2 block text-gray-900">Access key</label>
            <Input
              id="access-key"
              type={masked ? 'password' : 'text'}
              autoComplete="current-password"
              autoCapitalize="off"
              spellCheck={false}
              sizeVariant={size}
              value={key}
              readOnly={pending}
              onChange={(e) => setKey(e.target.value)}
              error={error}
              className="pr-11 md:pr-9"
              trailingElement={
                <SecretEyeButton
                  what="access key"
                  isMasked={masked}
                  onClick={() => setMasked(!masked)}
                  className="static h-9 w-9 md:h-7 md:w-7"
                />
              }
            />
            <p className={cn('label-13 text-gray-900', error ? 'mt-1' : 'mt-2')}>
              Lost it? Run <code className="label-13-mono whitespace-nowrap">actr keys list</code>, then{' '}
              <code className="label-13-mono whitespace-nowrap">actr keys rotate &lt;name&gt;</code> on that computer.
            </p>
          </div>
          <Button type="submit" size={size} className="w-full" pending={pending} pendingLabel="Logging in…">
            Log in
          </Button>
        </form>
      </Card>
    </main>
  );
}
