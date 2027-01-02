import { ToastStack } from '@/components/ui/toast';
import { useAppContext } from '@/context/AppContext';
import { useRunFailureToasts, type UseRunFailureToastsOptions } from './useRunFailureToasts';

export interface AppToastViewportProps {
  toastOptions?: UseRunFailureToastsOptions;
}

export function AppToastViewport({ toastOptions }: AppToastViewportProps) {
  const { visibleToasts, dismissToast } = useAppContext();
  useRunFailureToasts(toastOptions);

  return <ToastStack items={visibleToasts} onDismiss={dismissToast} />;
}
