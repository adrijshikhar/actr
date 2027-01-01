import { useAppContext, type AppContextValue } from '@/context/AppContext';

/**
 * Reads AppContext when rendered inside AppProvider and returns null in standalone unit tests.
 */
export function useOptionalAppContext(): AppContextValue | null {
  try {
    return useAppContext();
  } catch {
    return null;
  }
}
