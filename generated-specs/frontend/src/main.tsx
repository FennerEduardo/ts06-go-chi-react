import { StrictMode, Suspense, lazy, useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { Provider } from 'react-redux';
import { currentSession, onSessionChange } from './api/auth';
import { SignInPanel } from './components/SignInPanel';
import { createAppStore } from './store/store';

const PANELS = {
  'orquestacion-de-saga-idempotente-con-goroutines-en-go122-y-chi': { label: "Orquestación de Saga Idempotente con Goroutines en Go 1.22 y chi", Component: lazy(() => import('./components/OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel').then(m => ({ default: m.OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel }))) }
} as const;
type PanelId = keyof typeof PANELS;

function App() {
  const [active, setActive] = useState<PanelId>(Object.keys(PANELS)[0] as PanelId);
  const [signedIn, setSignedIn] = useState(() => Boolean(currentSession()));
  useEffect(() => onSessionChange(session => setSignedIn(Boolean(session))), []);
  const ActivePanel = PANELS[active].Component;
  return (
    <>
      <SignInPanel />
      {signedIn ? (
        <div>
          <nav aria-label="Aggregates">
            {(Object.keys(PANELS) as PanelId[]).map(id => (
              <button key={id} type="button" onClick={() => setActive(id)}>{PANELS[id].label}</button>
            ))}
          </nav>
          <Suspense fallback={<p>Loading…</p>}>
            <ActivePanel />
          </Suspense>
        </div>
      ) : null}
    </>
  );
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Provider store={createAppStore()}>
      <App />
    </Provider>
  </StrictMode>
);
