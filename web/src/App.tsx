import { AuthPage } from './pages/AuthPage';
import { LoadTestPage } from './pages/LoadTestPage';
import { WsLoadTestPage } from './pages/WsLoadTestPage';
import { GoHttpLoadTestPage } from './pages/GoHttpLoadTestPage';
import { MessageBurstPage } from './pages/MessageBurstPage';

export function App() {
  if (window.location.pathname.replace(/\/$/, '') === '/loadtest/messages') return <MessageBurstPage />;
  if (window.location.pathname.replace(/\/$/, '') === '/loadtest/ws') return <WsLoadTestPage />;
  if (window.location.pathname.replace(/\/$/, '') === '/loadtest/browser') return <LoadTestPage />;
  if (window.location.pathname.replace(/\/$/, '') === '/loadtest') return <GoHttpLoadTestPage />;
  return <AuthPage />;
}

export default App;
