import { useEffect, useState } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { COMMANDS, COMMAND_FIELDS, FIELDS, type CommandName } from '../api/orquestacion-de-saga-idempotente-con-goroutines-en-go122-y-chi-client';
import type { AppDispatch, RootState } from '../store/store';
import { executeCommand, loadOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItems } from '../store/orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiSlice';

/** The columns of the table: the first fields the commands write. */
const COLUMNS = FIELDS.slice(0, 6);
/** Every field a command takes, once: the inputs of the form. */
const INPUTS = [...new Map(Object.values(COMMAND_FIELDS).flat().map(f => [f.name, f])).values()];

export function OrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiPanel() {
  const dispatch = useDispatch<AppDispatch>();
  const { events, items, status, error } = useSelector((s: RootState) => s.orquestacionDeSagaIdempotenteConGoroutinesEnGo122YChi);
  const [aggregateId, setAggregateId] = useState('');
  const [form, setForm] = useState<Record<string, string>>({});

  useEffect(() => {
    void dispatch(loadOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItems());
  }, [dispatch]);

  /** The command's own fields that were filled in, as its payload. */
  async function run(command: CommandName) {
    const payload = Object.fromEntries(COMMAND_FIELDS[command].filter(f => form[f.name] !== undefined && form[f.name] !== '').map(f => [f.name, form[f.name]]));
    const result = await dispatch(executeCommand({ id: aggregateId, command, payload }));
    if (executeCommand.fulfilled.match(result)) void dispatch(loadOrquestacionDeSagaIdempotenteConGoroutinesEnGo122YChiItems());
  }

  function select(id: string) {
    const item = items.find(i => i.id === id);
    setAggregateId(id);
    setForm(Object.fromEntries(FIELDS.filter(n => item?.[n] !== undefined).map(n => [n, String(item?.[n])])));
  }

  return (
    <section aria-label="Orquestación de Saga Idempotente con Goroutines en Go 1.22 y chi">
      <h1>Orquestación de Saga Idempotente con Goroutines en Go 1.22 y chi</h1>
      <label>
        Aggregate id
        <input value={aggregateId} onChange={e => setAggregateId(e.target.value)} />
      </label>
      <button type="button" onClick={() => { setAggregateId(crypto.randomUUID()); setForm({}); }}>New</button>
      {INPUTS.map(field => (
        <label key={field.name}>
          {field.name}
          {field.rules.includes('required') && <span> *</span>}
          <input data-test={`field-${field.name}`} value={form[field.name] ?? ''} onChange={e => setForm({ ...form, [field.name]: e.target.value })} />
        </label>
      ))}
      {COMMANDS.map(command => (
        <button key={command} disabled={!aggregateId || status === 'loading'} onClick={() => void run(command)}>
          {command}
        </button>
      ))}
      {error && <p role="alert">{error}</p>}
      <table aria-label="items">
        <thead>
          <tr>
            <th>id</th>
            {COLUMNS.map(c => <th key={c}>{c}</th>)}
          </tr>
        </thead>
        <tbody>
          {items.map(item => (
            <tr key={item.id} data-test={`item-${item.id}`} onClick={() => select(item.id)}>
              <td>{item.id}</td>
              {COLUMNS.map(c => <td key={c}>{String(item[c] ?? '')}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
      <ul aria-label="events">
        {events.map(e => (
          <li key={`${e.aggregateId}-${e.version}`}>
            {e.type} v{e.version}
          </li>
        ))}
      </ul>
    </section>
  );
}
