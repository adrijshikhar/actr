import * as React from 'react';
import {
  createToastQueueState,
  dismissToast as dismissQueueToast,
  enqueueToast,
  selectVisibleToasts,
  setDialogOpen as setQueueDialogOpen,
  type ToastItemInput,
} from '@/lib/toast-queue';

export function useIsPhone(): boolean {
  const [isPhone, setIsPhone] = React.useState(() =>
    typeof window !== 'undefined' ? window.innerWidth < 768 : false
  );

  React.useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return;
    const mq = window.matchMedia('(max-width: 767px)');
    const update = () => setIsPhone(mq.matches);
    update();
    mq.addEventListener('change', update);
    return () => mq.removeEventListener('change', update);
  }, []);

  return isPhone;
}

export function useToastController(anyDialogOpen: boolean, isPhone: boolean) {
  const [queue, setQueue] = React.useState(() => createToastQueueState(false));

  React.useEffect(() => {
    setQueue((prev) => setQueueDialogOpen(prev, anyDialogOpen));
  }, [anyDialogOpen]);

  const pushToast = React.useCallback((toast: ToastItemInput) => {
    setQueue((prev) => enqueueToast(prev, toast));
  }, []);

  const dismissToast = React.useCallback((id: string) => {
    setQueue((prev) => dismissQueueToast(prev, id));
  }, []);

  const visibleToasts = React.useMemo(
    () => selectVisibleToasts(queue, isPhone),
    [queue, isPhone]
  );

  return { visibleToasts, pushToast, dismissToast };
}
