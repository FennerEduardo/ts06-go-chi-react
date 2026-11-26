import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Provider } from 'react-redux';
import { createAppStore } from '../store/store';
import { OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel } from './OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel';
import type { OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient } from '../api/orquestacion-de-saga-idempotente-con-goroutines-en-go122-y-chi-client';

const emptyPage = { items: [], page: 1, size: 20, total: 0 };

describe('OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel', () => {
  it('executes a command and lists the resulting event', async () => {
    const client = { execute: vi.fn().mockResolvedValue({ type: 'ProcessOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiCompleted', aggregateId: 'agg-1', version: 1 }), list: vi.fn().mockResolvedValue(emptyPage) } as unknown as OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient;
    render(
      <Provider store={createAppStore({ orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi: client })}>
        <OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel />
      </Provider>
    );

    await userEvent.type(screen.getByLabelText('Aggregate id'), 'agg-1');
    await userEvent.click(screen.getByRole('button', { name: 'process_orquestacion_de_saga_idempotente_con_goroutines_en_go122_y_chi' }));

    expect(await screen.findByText('ProcessOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiCompleted v1')).toBeInTheDocument();
    expect(client.execute).toHaveBeenCalledWith('agg-1', 'process_orquestacion_de_saga_idempotente_con_goroutines_en_go122_y_chi', expect.any(Object), expect.objectContaining({ idempotencyKey: expect.any(String) }));
  });

  it('shows the items the API reads', async () => {
    const client = { list: vi.fn().mockResolvedValue({ items: [{ id: 'agg-9', state: 'PENDING', version: 2 }], page: 1, size: 20, total: 1 }) } as unknown as OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient;
    render(
      <Provider store={createAppStore({ orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi: client })}>
        <OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel />
      </Provider>
    );
    expect(await screen.findByText('agg-9')).toBeInTheDocument();
  });

  it('disables commands until an aggregate id is entered', () => {
    render(
      <Provider store={createAppStore({ orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi: { execute: vi.fn(), list: vi.fn().mockResolvedValue(emptyPage) } as unknown as OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient })}>
        <OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel />
      </Provider>
    );
    expect(screen.getByRole('button', { name: 'process_orquestacion_de_saga_idempotente_con_goroutines_en_go122_y_chi' })).toBeDisabled();
  });
});
