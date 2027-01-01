import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './App';
import { ThemeProvider } from '@/lib/theme';
import { ErrorBoundary } from '@/components/ui/ErrorBoundary';
import './index.css';

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <ThemeProvider>
      <ErrorBoundary fallbackTitle="Dashboard crashed">
        <App />
      </ErrorBoundary>
    </ThemeProvider>
  </React.StrictMode>
);
