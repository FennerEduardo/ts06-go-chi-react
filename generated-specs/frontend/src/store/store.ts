import { configureStore } from '@reduxjs/toolkit';
import type { OrderClient } from '../api/order-client';
import { defaultClient as defaultOrderClient, orderReducer } from './orderSlice';

/** One API client per feature of the service (each slice uses its own). */
export interface AppClients {
  order: OrderClient;
}

export function createAppStore(clients: Partial<AppClients> = {}) {
  const extraArgument: { clients: AppClients } = {
    clients: {
      order: clients.order ?? defaultOrderClient(),
    }
  };
  return configureStore({
    reducer: { order: orderReducer },
    middleware: getDefault => getDefault({ thunk: { extraArgument } })
  });
}

export type AppStore = ReturnType<typeof createAppStore>;
export type RootState = ReturnType<AppStore['getState']>;
export type AppDispatch = AppStore['dispatch'];
