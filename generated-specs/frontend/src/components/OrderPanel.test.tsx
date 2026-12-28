import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Provider } from 'react-redux';
import { createAppStore } from '../store/store';
import { OrderPanel } from './OrderPanel';
import type { OrderClient } from '../api/order-client';

const emptyPage = { items: [], page: 1, size: 20, total: 0 };

describe('OrderPanel', () => {
  it('executes a command and lists the resulting event', async () => {
    const client = { execute: vi.fn().mockResolvedValue({ type: 'OrderConfirmed', aggregateId: 'agg-1', version: 1 }), list: vi.fn().mockResolvedValue(emptyPage) } as unknown as OrderClient;
    render(
      <Provider store={createAppStore({ order: client })}>
        <OrderPanel />
      </Provider>
    );

    await userEvent.type(screen.getByLabelText('Aggregate id'), 'agg-1');
    await userEvent.click(screen.getByRole('button', { name: 'confirm_order' }));

    expect(await screen.findByText('OrderConfirmed v1')).toBeInTheDocument();
    expect(client.execute).toHaveBeenCalledWith('agg-1', 'confirm_order', expect.any(Object), expect.objectContaining({ idempotencyKey: expect.any(String) }));
  });

  it('shows the items the API reads', async () => {
    const client = { list: vi.fn().mockResolvedValue({ items: [{ id: 'agg-9', state: 'PENDING', version: 2 }], page: 1, size: 20, total: 1 }) } as unknown as OrderClient;
    render(
      <Provider store={createAppStore({ order: client })}>
        <OrderPanel />
      </Provider>
    );
    expect(await screen.findByText('agg-9')).toBeInTheDocument();
  });

  it('disables commands until an aggregate id is entered', () => {
    render(
      <Provider store={createAppStore({ order: { execute: vi.fn(), list: vi.fn().mockResolvedValue(emptyPage) } as unknown as OrderClient })}>
        <OrderPanel />
      </Provider>
    );
    expect(screen.getByRole('button', { name: 'confirm_order' })).toBeDisabled();
  });
});
