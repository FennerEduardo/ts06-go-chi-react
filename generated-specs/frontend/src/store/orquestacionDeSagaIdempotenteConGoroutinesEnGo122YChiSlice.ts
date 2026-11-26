import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { CommandName, CommandResult, createOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient, OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient, OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItem, Page } from '../api/orquestacion-de-saga-idempotente-con-goroutines-en-go122-y-chi-client';

export interface OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiState {
  events: CommandResult[];
  items: OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItem[];
  total: number;
  status: 'idle' | 'loading' | 'failed';
  error: string | null;
}

const initialState: OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiState = { events: [], items: [], total: 0, status: 'idle', error: null };

/** Reads the tenant's Orquestación de Saga Idempotente con Goroutines en Go 1.22 y chi aggregates (the List query). */
export const loadOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItems = createAsyncThunk<Page<OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItem>, Record<string, string> | undefined, { extra: { clients: { orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi: OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient } } }>(
  'orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi/load',
  (filters, { extra }) => extra.clients.orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi.list(filters ?? {})
);

export interface ExecuteArgs {
  id: string;
  command: CommandName;
  payload?: Record<string, unknown>;
}

export const executeCommand = createAsyncThunk<CommandResult, ExecuteArgs, { extra: { clients: { orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi: OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient } } }>(
  'orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi/execute',
  ({ id, command, payload }, { extra }) => extra.clients.orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi.execute(id, command, payload, { idempotencyKey: crypto.randomUUID() })
);

const orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiSlice = createSlice({
  name: 'orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi',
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
      .addCase(loadOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItems.fulfilled, (state, action) => {
        state.items = action.payload.items;
        state.total = action.payload.total;
      })
      .addCase(loadOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItems.rejected, (state, action) => {
        state.error = action.error.message ?? 'Request failed';
      });
  }
});

export const orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiReducer = orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiSlice.reducer;
export const defaultClient = () => createOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiClient({ baseUrl: import.meta.env.VITE_API_URL ?? '' });
