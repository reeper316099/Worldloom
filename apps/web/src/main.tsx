import '@fontsource-variable/inter';
import '@fontsource-variable/literata';
import '@fontsource-variable/sora';
import '@fontsource-variable/outfit';
import './tokens.css';
import './skins.css';
import './components.css';
import './styles.css';
import './shell.css';
import './screens.css';
import './atmosphere.css';
import './kit.css';
import './motion.css';
import { createRoot } from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { App } from './App';
import { initDesktop, runSmoke } from './desktop';
import { api } from './api';

const qc = new QueryClient({ defaultOptions: { queries: { staleTime: 2000, retry: (n, err) => n < 2 && (err as { status?: number }).status === 0, retryDelay: 800, refetchOnWindowFocus: true, refetchOnReconnect: true } } });
void initDesktop().finally(() => {
  createRoot(document.getElementById('root')!).render(
    <QueryClientProvider client={qc}>
      <App />
    </QueryClientProvider>,
  );
  setTimeout(() => void runSmoke(api), 500);
});
