import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './App';
import { finishLoginFromAddress } from './lib/session';
import './index.css';

void finishLoginFromAddress().finally(() => {
  ReactDOM.createRoot(document.getElementById('root')!).render(
    <React.StrictMode>
      <App />
    </React.StrictMode>
  );
});
