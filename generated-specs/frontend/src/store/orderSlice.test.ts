import { describe, expect, it, vi } from 'vitest';
import { createAppStore } from './store';
import { executeCommand, loadOrderItems } from './orderSlice';
import type { OrderClient } from '../api/order-client';

describe('order slice', () => {
  it('records the event returned by the backend', async () => {
    const result = { type: 'OrderConfirmed', aggregateId: 'agg-1', version: 1 };
    const client = { execute: vi.fn().mockResolvedValue(result) } as unknown as OrderClient;
    const store = createAppStore({ order: client });

    await store.dispatch(executeCommand({ id: 'agg-1', command: 'confirm_order' }));

    expect(store.getState().order).toEqual({ events: [result], items: [], total: 0, status: 'idle', error: null });
  });

  it('loads the items the API reads', async () => {
    const client = { list: vi.fn().mockResolvedValue({ items: [{ id: 'agg-1', state: 'PENDING', version: 1 }], page: 1, size: 20, total: 1 }) } as unknown as OrderClient;
    const store = createAppStore({ order: client });

    await store.dispatch(loadOrderItems());

    expect(store.getState().order.items.map(i => i.id)).toEqual(['agg-1']);
    expect(store.getState().order.total).toBe(1);
  });

  it('keeps the error message when the command fails', async () => {
    const client = { execute: vi.fn().mockRejectedValue(new Error('Command id is required')) } as unknown as OrderClient;
    const store = createAppStore({ order: client });

    await store.dispatch(executeCommand({ id: 'agg-1', command: 'confirm_order' }));

    expect(store.getState().order.status).toBe('failed');
    expect(store.getState().order.error).toBe('Command id is required');
  });
});
