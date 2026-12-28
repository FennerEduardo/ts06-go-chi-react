import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { CommandName, CommandResult, createOrderClient, OrderClient, OrderItem, Page } from '../api/order-client';

export interface OrderState {
  events: CommandResult[];
  items: OrderItem[];
  total: number;
  status: 'idle' | 'loading' | 'failed';
  error: string | null;
}

const initialState: OrderState = { events: [], items: [], total: 0, status: 'idle', error: null };

/** Reads the tenant's Pedidos con saga idempotente aggregates (the List query). */
export const loadOrderItems = createAsyncThunk<Page<OrderItem>, Record<string, string> | undefined, { extra: { clients: { order: OrderClient } } }>(
  'order/load',
  (filters, { extra }) => extra.clients.order.list(filters ?? {})
);

export interface ExecuteArgs {
  id: string;
  command: CommandName;
  payload?: Record<string, unknown>;
}

export const executeCommand = createAsyncThunk<CommandResult, ExecuteArgs, { extra: { clients: { order: OrderClient } } }>(
  'order/execute',
  ({ id, command, payload }, { extra }) => extra.clients.order.execute(id, command, payload, { idempotencyKey: crypto.randomUUID() })
);

const orderSlice = createSlice({
  name: 'order',
  initialState,
  reducers: {},
  extraReducers: builder => {
    builder
      .addCase(executeCommand.pending, state => {
        state.status = 'loading';
        state.error = null;
      })
      .addCase(executeCommand.fulfilled, (state, action) => {
        state.status = 'idle';
        state.events.push(action.payload);
      })
      .addCase(executeCommand.rejected, (state, action) => {
        state.status = 'failed';
        state.error = action.error.message ?? 'Request failed';
      })
      .addCase(loadOrderItems.fulfilled, (state, action) => {
        state.items = action.payload.items;
        state.total = action.payload.total;
      })
      .addCase(loadOrderItems.rejected, (state, action) => {
        state.error = action.error.message ?? 'Request failed';
      });
  }
});

export const orderReducer = orderSlice.reducer;
export const defaultClient = () => createOrderClient({ baseUrl: import.meta.env.VITE_API_URL ?? '' });
