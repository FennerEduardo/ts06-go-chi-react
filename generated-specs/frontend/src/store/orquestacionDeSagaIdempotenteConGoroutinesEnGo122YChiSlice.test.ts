import { describe, expect, it, vi } from 'vitest';
import { createAppStore } from './store';
import { executeCommand, loadOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItems } from './orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiSlice';
import type { OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient } from '../api/orquestacion-de-saga-idempotente-con-goroutines-en-go122-y-chi-client';

describe('orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi slice', () => {
  it('records the event returned by the backend', async () => {
    const result = { type: 'ProcessOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiCompleted', aggregateId: 'agg-1', version: 1 };
    const client = { execute: vi.fn().mockResolvedValue(result) } as unknown as OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient;
    const store = createAppStore({ orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi: client });

    await store.dispatch(executeCommand({ id: 'agg-1', command: 'process_orquestacion_de_saga_idempotente_con_goroutines_en_go122_y_chi' }));

    expect(store.getState().orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi).toEqual({ events: [result], items: [], total: 0, status: 'idle', error: null });
  });

  it('loads the items the API reads', async () => {
    const client = { list: vi.fn().mockResolvedValue({ items: [{ id: 'agg-1', state: 'PENDING', version: 1 }], page: 1, size: 20, total: 1 }) } as unknown as OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient;
    const store = createAppStore({ orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi: client });

    await store.dispatch(loadOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItems());

    expect(store.getState().orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi.items.map(i => i.id)).toEqual(['agg-1']);
    expect(store.getState().orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi.total).toBe(1);
  });

  it('keeps the error message when the command fails', async () => {
    const client = { execute: vi.fn().mockRejectedValue(new Error('Command id is required')) } as unknown as OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient;
    const store = createAppStore({ orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi: client });

    await store.dispatch(executeCommand({ id: 'agg-1', command: 'process_orquestacion_de_saga_idempotente_con_goroutines_en_go122_y_chi' }));

    expect(store.getState().orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi.status).toBe('failed');
    expect(store.getState().orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi.error).toBe('Command id is required');
  });
});
