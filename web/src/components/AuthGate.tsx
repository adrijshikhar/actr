import React, { useState } from 'react';
import { Eye, EyeOff, Lock, AlertCircle, ArrowRight } from 'lucide-react';
import { ActrLogo } from '@/components/ui/ActrLogo';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { ApiError, exchangeAuthToken, type StatusResponse } from '@/lib/api';

export interface AuthGateProps {
  onAuthenticated: (status: StatusResponse) => void;
  initialError?: string | null;
}

export function AuthGate({ onAuthenticated, initialError = null }: AuthGateProps) {
  const [token, setToken] = useState('');
  const [showToken, setShowToken] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(initialError);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = token.trim();
    if (!trimmed) {
      setError('Enter the access token configured on the actr daemon.');
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      const status = await exchangeAuthToken(trimmed);
      onAuthenticated(status);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setError('Invalid access token. Check your actr configuration and try again.');
      } else {
        setError(err instanceof Error ? err.message : 'Unable to authenticate with actr daemon.');
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen bg-background text-foreground flex items-center justify-center p-4">
      <div className="w-full max-w-sm rounded-geist border border-border-strong bg-surface-1 shadow-2xl overflow-hidden">
        <div className="px-6 pt-6 pb-4 border-b border-border flex items-center gap-3">
          <ActrLogo size={36} showGlow={false} />
          <div>
            <h1 className="text-[18px] leading-6 font-semibold tracking-tight text-foreground">
              actr dashboard
            </h1>
            <p className="text-[12px] text-muted-foreground">
              Token authentication required
            </p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="p-6 space-y-4">
          <div className="space-y-1.5">
            <label
              htmlFor="actr-auth-token"
              className="flex items-center gap-1.5 text-[13px] font-medium text-foreground"
            >
              <Lock className="w-3.5 h-3.5 text-muted-foreground" />
              <span>Access Token</span>
            </label>
            <div className="relative">
              <Input
                id="actr-auth-token"
                type={showToken ? 'text' : 'password'}
                value={token}
                onChange={(e) => {
                  setToken(e.target.value);
                  if (error) setError(null);
                }}
                placeholder="Paste bearer token…"
                autoComplete="current-password"
                autoFocus
                disabled={submitting}
                aria-invalid={error ? 'true' : undefined}
                className="pr-9 font-mono"
              />
              <button
                type="button"
                onClick={() => setShowToken((prev) => !prev)}
                aria-label={showToken ? 'Hide token' : 'Show token'}
                className="absolute right-2 top-1/2 -translate-y-1/2 p-1 rounded text-muted-foreground hover:text-foreground cursor-pointer"
              >
                {showToken ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>
            <p className="text-[12px] text-muted-foreground">
              Exchanged once for an <code className="inline-code">HttpOnly</code> session cookie.
            </p>
          </div>

          {error && (
            <div
              role="alert"
              className="flex items-start gap-2 rounded-geist border border-status-err/40 bg-status-err-bg px-3 py-2 text-[12px] text-status-err"
            >
              <AlertCircle className="w-4 h-4 flex-shrink-0 mt-0.5" />
              <span>{error}</span>
            </div>
          )}

          <Button
            type="submit"
            variant="primary"
            disabled={submitting}
            className="w-full justify-center"
          >
            <span>{submitting ? 'Authenticating…' : 'Unlock Dashboard'}</span>
            {!submitting && <ArrowRight className="w-3.5 h-3.5" />}
          </Button>
        </form>
      </div>
    </div>
  );
}
