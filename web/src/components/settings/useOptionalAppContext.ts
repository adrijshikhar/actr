import { useAppContext } from '@/context/AppContext';

/** The sections also render without the provider (tests of the dialog). */
export function useOptionalAppContext() {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}
