import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './index.css';
import { App } from './App';
import { ErrorBoundary } from './components/ErrorBoundary';
import { NetworkBanner } from './components/NetworkBanner';
import { SplashScreen } from './components/SplashScreen';

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ErrorBoundary>
      <SplashScreen />
      <NetworkBanner />
      <App />
    </ErrorBoundary>
  </StrictMode>,
);
