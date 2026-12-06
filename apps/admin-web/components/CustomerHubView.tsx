'use client';

import { useEffect, useRef, useState, type ReactNode } from 'react';
import { ArrowLeft, Search, UsersRound, X } from 'lucide-react';
import { isAxiosError } from 'axios';
import { api } from '@/lib/api';

type RecordRow = { id: string } & Record<string, unknown>;
type Customer = RecordRow & { name: string | null; phone: string; email: string | null; status: string; language: string; created_at: string; updated_at: string };
type CustomerProfile = Customer & {
  active_orders: number;
  open_service_requests: number;
  open_reports: number;
  latest_activity: { at: string; section: Section } | null;
};
type Page<T> = { data: T[]; meta: { offset: number; limit: number; has_more: boolean } };
type Column = [key: string, label: string, render?: (row: RecordRow) => ReactNode];

const date = new Intl.DateTimeFormat('en-IN', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Kolkata' });

function valueText(value: unknown): string {
  if (typeof value === 'string') return value || '—';
  if (typeof value === 'number') return String(value);
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  return '—';
}

function dateColumn(key: string, label: string): Column {
  return [key, label, (row) => {
    const value = row[key];
    return typeof value === 'string' ? <time dateTime={value}>{date.format(new Date(value))}</time> : '—';
  }];
}

function money(amount: unknown, currency: unknown) {
  if (typeof amount !== 'number') return '—';
  return typeof currency === 'string' && /^[A-Z]{3}$/.test(currency)
    ? new Intl.NumberFormat('en-IN', { style: 'currency', currency }).format(amount)
    : amount.toFixed(2);
}

function orderItems(row: RecordRow) {
  const items = row.items as { name: string; quantity: number; variant?: string; unit_price: number }[] | undefined;
  return items?.length ? <ul className="min-w-36 space-y-1">
    {items.map((item, index) => <li key={index}>{item.name}{item.variant ? ` · ${item.variant}` : ''} × {item.quantity} <span className="text-slate-600">({money(item.unit_price, row.currency)} each)</span></li>)}
  </ul> : '—';
}

const sections = {
  orders: { title: 'Orders & bookings', columns: [
    ['reference', 'Reference'], ['business', 'Merchant'], ['type', 'Type'], ['status', 'Status'],
    ['items', 'Items', orderItems], ['total', 'Total', (row) => money(row.total, row.currency)],
    ['fulfillment', 'Fulfillment'], ['payment_method', 'Payment method'], ['payment_status', 'Payment status'],
    dateColumn('reserved_for', 'Reserved for (IST)'), dateColumn('created_at', 'Placed (IST)'),
  ] },
  'saved-businesses': { title: 'Saved businesses', note: 'Customer bookmarks are stored for businesses and service providers. Product-level saves are unavailable.', columns: [
    ['business', 'Business'], ['category', 'Category'], ['locality', 'Locality'], ['city', 'City'],
    ['status', 'Listing status'], dateColumn('created_at', 'Saved (IST)'),
  ] },
  'service-requests': { title: 'Service requests', columns: [
    ['business', 'Provider'], ['service', 'Service'], ['description', 'Request'], ['status', 'Status'],
    dateColumn('requested_for', 'Requested for (IST)'), dateColumn('created_at', 'Submitted (IST)'),
  ] },
  reports: { title: 'Reports', columns: [
    ['target_type', 'Reported item type'], ['reason', 'Reason'], ['status', 'Status'], ['resolution', 'Resolution'],
    dateColumn('created_at', 'Reported (IST)'), dateColumn('resolved_at', 'Resolved (IST)'),
  ] },
  notifications: { title: 'Notification history', note: 'Shows in-app notifications recorded for this account. Push delivery is unverified.', columns: [
    ['title', 'Notification'], ['event_type', 'Event'],
    ['is_read', 'Read status', (row) => row.is_read === true ? 'Read' : 'Unread'],
    ['order_reference', 'Related record', (row) => {
      const related = [
        typeof row.order_reference === 'string' && row.order_reference ? `Order ${row.order_reference}` : '',
        typeof row.service_request_id === 'string' && row.service_request_id ? `Service request ${row.service_request_id}` : '',
      ].filter(Boolean);
      return related.length ? related.join(' · ') : '—';
    }],
    dateColumn('created_at', 'Recorded (IST)'),
  ] },
  searches: { title: 'Recorded searches', note: 'Shows unserved-area searches linked to this account. General search history is unavailable.', columns: [
    ['query', 'Search term'], ['locality', 'Locality'], ['city', 'City'], dateColumn('created_at', 'Recorded (IST)'),
  ] },
  addresses: { title: 'Saved address areas', columns: [
    ['label', 'Label'], ['locality', 'Locality'], ['city', 'City'], ['state', 'State'],
    ['postal_code', 'PIN code'], ['is_default', 'Default'], dateColumn('updated_at', 'Updated (IST)'),
  ] },
} satisfies Record<string, { title: string; note?: string; columns: Column[] }>;

type Section = keyof typeof sections;
type ActivityFilters = { status: string; from: string; to: string };

const emptyActivityFilters: ActivityFilters = { status: '', from: '', to: '' };
const openActivityStatus = '__open';
const configuration: Partial<Record<Section, { statuses: string[]; openLabel: string; dateLabel: string }>> = {
  orders: {
    statuses: ['placed', 'accepted', 'confirmed', 'preparing', 'ready_for_pickup', 'out_for_delivery', 'delivered', 'completed', 'rejected', 'cancelled', 'returned'],
    openLabel: 'Active orders', dateLabel: 'Order placed date',
  },
  'service-requests': {
    statuses: ['requested', 'accepted', 'in_progress', 'rescheduled', 'completed', 'declined', 'cancelled'],
    openLabel: 'Open service requests', dateLabel: 'Request submitted date',
  },
  reports: {
    statuses: ['open', 'action_taken', 'dismissed'],
    openLabel: 'Unresolved reports', dateLabel: 'Report filed date',
  },
};

function useHubData<T>(path: string | null, offset?: number, search = '', { status, from, to }: ActivityFilters = emptyActivityFilters) {
  const [attempt, setAttempt] = useState(0);
  const key = JSON.stringify([path, offset, search, status, from, to, attempt]);
  const [result, setResult] = useState<{ key: string; data?: T; error?: number | true }>();
  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    void api.get<T>(path, {
      params: {
        offset,
        filter: status === openActivityStatus ? 'open' : undefined,
        status: status === openActivityStatus ? undefined : status || undefined,
        from: from || undefined,
        to: to || undefined,
      },
      headers: search ? { 'X-Admin-Customer-Search': encodeURIComponent(search) } : undefined,
      signal: controller.signal,
    }).then(({ data }) => {
      if (!controller.signal.aborted) setResult({ key, data });
    }).catch((error: unknown) => {
      if (!controller.signal.aborted) setResult({ key, error: isAxiosError(error) ? error.response?.status ?? true : true });
    });
    return () => controller.abort();
  }, [key, path, offset, search, status, from, to]);
  return {
    loading: result?.key !== key,
    data: result?.key === key ? result.data : undefined,
    error: result?.key === key ? result.error : undefined,
    retry: () => setAttempt((n) => n + 1),
  };
}

const control = 'min-h-10 rounded-lg border bg-white px-3 text-sm font-semibold text-slate-800 disabled:opacity-50';

function HubTable<T extends RecordRow>({ result, columns, caption, empty, onPage, onSelect, actionLabel = 'View customer' }: {
  result: ReturnType<typeof useHubData<Page<T>>>;
  columns: Column[];
  caption: string;
  empty: string;
  onPage: (offset: number) => void;
  onSelect?: (row: T) => void;
  actionLabel?: string;
}) {
  if (result.loading) return <p role="status" className="rounded-xl border bg-white p-4 text-sm">Loading records…</p>;
  if (result.error || !result.data) return <div role="alert" className="flex items-center gap-3 rounded-xl border border-rose-200 bg-rose-50 p-3 text-sm text-rose-800">
    Unable to load records. <button className={control} type="button" onClick={result.retry}>Retry</button>
  </div>;
  const { data, meta } = result.data;
  return <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white">
    {data.length ? <div className="overflow-x-auto"><table className="w-full text-left text-sm">
      <caption className="sr-only">{caption}</caption>
      <thead className="bg-slate-50 text-slate-700"><tr>{columns.map(([key, label]) => <th scope="col" className="px-4 py-3" key={key}>{label}</th>)}{onSelect && <th scope="col" className="px-4 py-3">Action</th>}</tr></thead>
      <tbody className="divide-y divide-slate-100">{data.map((row) => <tr key={row.id}>
        {columns.map(([key, , render]) => <td className="max-w-xs break-words px-4 py-3 align-top" key={key}>{render ? render(row) : valueText(row[key])}</td>)}
        {onSelect && <td className="whitespace-nowrap px-4 py-3"><button type="button" className={control} onClick={() => onSelect(row)}>{actionLabel}</button></td>}
      </tr>)}</tbody>
    </table></div> : <p className="p-5 text-sm text-slate-600">{empty}</p>}
    {(meta.offset > 0 || meta.has_more) && <nav aria-label={`${caption} pages`} className="flex flex-wrap items-center justify-between gap-2 border-t p-3">
      <span className="text-sm text-slate-600">Page {Math.floor(meta.offset / meta.limit) + 1}</span>
      <div className="flex gap-2">
        <button type="button" className={control} disabled={meta.offset === 0} onClick={() => onPage(Math.max(0, meta.offset - meta.limit))}>Previous</button>
        <button type="button" className={control} disabled={!meta.has_more} onClick={() => onPage(meta.offset + meta.limit)}>Next</button>
      </div>
    </nav>}
  </div>;
}

const accountColumns: Column[] = [
  ['name', 'Customer'], ['phone', 'Phone'], ['email', 'Email'], ['status', 'Status'],
  ['language', 'Language'], dateColumn('created_at', 'Registered (IST)'),
];
const profileColumns: Column[] = [...accountColumns.slice(1), ['id', 'Customer ID'], dateColumn('updated_at', 'Updated (IST)')];

export function CustomerHubView({ initialCustomerId, onPaymentTracking }: {
  initialCustomerId?: string;
  onPaymentTracking?: (orderId: string, customerId: string) => void;
}) {
  const [draft, setDraft] = useState('');
  const [search, setSearch] = useState('');
  const [offset, setOffset] = useState(0);
  const [selectedId, setSelectedId] = useState(initialCustomerId);
  const [section, setSection] = useState<Section>('orders');
  const [sectionOffset, setSectionOffset] = useState(0);
  const [activityDraft, setActivityDraft] = useState(emptyActivityFilters);
  const [activityFilters, setActivityFilters] = useState(emptyActivityFilters);
  const [order, setOrder] = useState<RecordRow>();
  const profilePath = selectedId ? `/admin/customer-hub/${encodeURIComponent(selectedId)}` : null;
  const directory = useHubData<Page<Customer>>(selectedId ? null : '/admin/customer-hub', offset, search);
  const profile = useHubData<{ data: CustomerProfile }>(profilePath);
  const selected = profile.data?.data;
  const latest = selected?.latest_activity;
  const records = useHubData<Page<RecordRow>>(selected && profilePath ? `${profilePath}/${section}` : null, sectionOffset, '', activityFilters);
  const active: { title: string; note?: string; columns: Column[] } = sections[section];
  const activityConfiguration = configuration[section];
  const filtersApplied = !!(activityFilters.status || activityFilters.from || activityFilters.to);
  const hasDraft = !!(activityDraft.status || activityDraft.from || activityDraft.to);
  function applyActivityFilters(filters: ActivityFilters) {
    setSectionOffset(0);
    setActivityFilters(filters);
  }
  function showSection(next: Section, onlyOpen = false) {
    setSection(next);
    const filters = onlyOpen ? { ...emptyActivityFilters, status: openActivityStatus } : emptyActivityFilters;
    setActivityDraft(filters);
    applyActivityFilters(filters);
  }

  return <section className="space-y-5 text-slate-900">
    <header>
      <h1 className="flex items-center gap-2 text-2xl font-bold"><UsersRound size={22} className="text-teal-800" aria-hidden /> Customer Hub</h1>
      <p className="mt-1 text-sm text-slate-600">Registered customers and their account activity.</p>
    </header>
    {selectedId ? <>
      <button type="button" className={`inline-flex items-center gap-2 ${control}`} onClick={() => setSelectedId(undefined)}><ArrowLeft size={16} aria-hidden /> Back to customers</button>
      {profile.loading ? <p role="status">Loading customer profile…</p> : !selected
        ? <p role="alert" className="text-sm text-rose-800">Unable to load the customer. <button type="button" className={control} onClick={profile.retry}>Retry</button></p>
        : <>
      <div className="rounded-2xl border bg-white p-4">
        <h2 className="text-lg font-bold">{selected.name || 'Customer account'}</h2>
        <dl className="mt-3 grid gap-3 text-sm sm:grid-cols-2 xl:grid-cols-4">
          {profileColumns.map(([key, label, render]) =>
            <div key={key} className="min-w-0 break-words"><dt className="text-slate-600">{label}</dt><dd className="font-medium">{render ? render(selected) : valueText(selected[key])}</dd></div>
          )}
        </dl>
      </div>
      <div role="group" className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4" aria-label="Customer summary">
        {([
          ['orders', 'Active orders', selected.active_orders],
          ['service-requests', 'Open service requests', selected.open_service_requests],
          ['reports', 'Unresolved reports', selected.open_reports],
        ] as const).map(([key, title, count]) => <button type="button" key={key}
          className="rounded-xl border bg-white p-3 text-left hover:border-teal-600" onClick={() => showSection(key, true)}>
          <span className="block text-sm text-slate-600">{title}</span><span className="mt-1 block text-xl font-bold">{count}</span>
        </button>)}
        <div className="rounded-xl border bg-white p-3 text-sm">
          <p className="text-slate-600">Latest recorded activity (IST)</p>
          {latest ? <button type="button" className="mt-1 text-left font-semibold text-teal-800 underline"
            onClick={() => showSection(latest.section)}>{sections[latest.section].title} · {date.format(new Date(latest.at))}</button>
            : <p className="mt-1">No activity recorded.</p>}
        </div>
      </div>
      <div role="group" aria-label="Customer activity sections" className="flex flex-wrap gap-2">
        {(Object.keys(sections) as Section[]).map((item) => <button key={item} type="button" aria-pressed={item === section}
          className={`min-h-10 rounded-lg border px-3 text-sm font-semibold ${item === section ? 'border-teal-800 bg-teal-800 text-white' : 'bg-white text-slate-800'}`}
          onClick={() => showSection(item)}>{sections[item].title}</button>)}
      </div>
      {active.note && <p className="text-sm text-slate-600">{active.note}</p>}
      {activityConfiguration && <form aria-label="Activity filters" className="rounded-xl border bg-white p-3" onSubmit={(event) => {
        event.preventDefault();
        if (activityDraft.from && activityDraft.to && activityDraft.from > activityDraft.to) return;
        applyActivityFilters(activityDraft);
      }}>
        <p className="mb-2 text-sm text-slate-600">{activityConfiguration.dateLabel} (IST)</p>
        <div className="flex flex-wrap items-end gap-2">
          <label className="grid gap-1 text-sm font-medium">Status
            <select className={control} value={activityDraft.status} onChange={(event) => setActivityDraft({ ...activityDraft, status: event.target.value })}>
              <option value="">All statuses</option>
              {section !== 'reports' || activityDraft.status === openActivityStatus
                ? <option value={openActivityStatus}>{activityConfiguration.openLabel}</option> : null}
              {activityConfiguration.statuses.map((status) => <option key={status} value={status}>{label(status)}</option>)}
            </select>
          </label>
          <label className="grid gap-1 text-sm font-medium">From (IST)
            <input className={control} type="date" min="0001-01-01" max={activityDraft.to || '9999-12-31'} value={activityDraft.from}
              onChange={(event) => setActivityDraft({ ...activityDraft, from: event.target.value })} />
          </label>
          <label className="grid gap-1 text-sm font-medium">To (IST)
            <input className={control} type="date" min={activityDraft.from || '0001-01-01'} max="9999-12-31" value={activityDraft.to}
              onChange={(event) => setActivityDraft({ ...activityDraft, to: event.target.value })} />
          </label>
          <button type="submit" className={control}>Apply filters</button>
          {(filtersApplied || hasDraft) && <button type="button" className={control} onClick={() => {
            setActivityDraft(emptyActivityFilters);
            applyActivityFilters(emptyActivityFilters);
          }}>Clear filters</button>}
        </div>
      </form>}
      <HubTable result={records} columns={active.columns} caption={active.title} empty={filtersApplied ? 'No records match these filters.' : 'No records in this section.'} onPage={setSectionOffset}
        actionLabel="View order" onSelect={section === 'orders' ? setOrder : undefined} />
      {order && profilePath && <CustomerOrderDialog path={`${profilePath}/orders/${encodeURIComponent(order.id)}`} order={order}
        onClose={() => setOrder(undefined)} onPaymentTracking={onPaymentTracking ? () => onPaymentTracking(order.id, selected.id) : undefined} />}
      </>}
    </> : <>
      <form role="search" aria-label="Search registered customers" className="flex flex-wrap gap-2" onSubmit={(event) => {
        event.preventDefault();
        setOffset(0);
        setSearch(draft.trim());
      }}>
        <label className="flex min-h-10 w-full items-center gap-2 rounded-lg border bg-white px-3 sm:max-w-sm">
          <Search size={16} className="text-slate-500" aria-hidden />
          <span className="sr-only">Search by name, phone, email or ID</span>
          <input type="search" className="min-w-0 flex-1 text-sm" maxLength={120} autoComplete="off"
            placeholder="Name, phone, email or ID" value={draft} onChange={(event) => setDraft(event.target.value)} />
        </label>
        <button className={control} type="submit">Search</button>
        {search && <button className={control} type="button" onClick={() => { setDraft(''); setSearch(''); setOffset(0); }}>Clear filter</button>}
      </form>
      <HubTable result={directory} columns={accountColumns} caption="Registered customers" empty="No customers match this view." onPage={setOffset}
        onSelect={(customer) => { setSelectedId(customer.id); showSection('orders'); }} />
    </>}
  </section>;
}

type OrderDetails = { reference: string; business: string; status: string; type: string; created_at: string; events: {
  id: string; status: string; event_kind: string; created_at: string;
}[] };
type DeliveryDetails = {
  state: string; execution_state: string;
  events: { id: string; event_type: string; to_state: string; created_at: string }[];
  exceptions: { id: string; exception_type: string; state: string; created_at: string; resolved_at: string | null }[];
  return_receipt: { received_at: string; inventory_disposition: string; finalized_at: string | null } | null;
};
const label = (value: string) => value.replaceAll('_', ' ');

function CustomerOrderDialog({ path, order, onClose, onPaymentTracking }: {
  path: string;
  order: RecordRow;
  onClose: () => void;
  onPaymentTracking?: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const history = useHubData<{ data: OrderDetails }>(path);
  const delivery = useHubData<{ data: DeliveryDetails | null }>(order.fulfillment === 'delivery' ? `${path}/delivery` : null);
  const details = history.data?.data;
  const dispatch = delivery.data?.data;
  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  return <dialog ref={dialog} aria-labelledby="customer-order-title" onCancel={(event) => { event.preventDefault(); onClose(); }}
    className="m-auto max-h-[90vh] w-[calc(100%-2rem)] max-w-2xl space-y-4 overflow-auto rounded-2xl border bg-white p-5 shadow-xl backdrop:bg-slate-950/50">
    <header className="flex items-start justify-between gap-3">
      <div><h2 id="customer-order-title" className="text-xl font-bold">Order {valueText(order.reference)}</h2>
        <p className="text-sm text-slate-600">{valueText(order.business)} · {money(order.total, order.currency)}</p></div>
      <button type="button" className="rounded-lg p-2" onClick={onClose} aria-label="Close order details"><X size={19} /></button>
    </header>
    <section className="rounded-xl border p-3">
      <h3 className="font-semibold">Order timeline (IST)</h3>
      {history.loading ? <p role="status" className="text-sm">Loading order history…</p> : !details
        ? <p role="alert" className="text-sm">Unable to load order history. <button type="button" className={control} onClick={history.retry}>Retry</button></p>
        : <>
          <p className="mt-2 text-sm capitalize">Current status · {label(details.status)}</p>
          {details.events.length ? <ol className="mt-2 space-y-1 text-sm">{details.events.map((event) =>
            <li key={event.id}><time dateTime={event.created_at}>{date.format(new Date(event.created_at))}</time> · {label(event.status)}{event.event_kind === 'history_snapshot' ? ' (recorded snapshot)' : ''}</li>)}</ol>
            : <p className="mt-2 text-sm text-slate-600">No fulfillment events recorded.</p>}
          {details.events.length === 100 && <p className="mt-2 text-sm text-slate-600">Showing the 100 most recent fulfillment entries.</p>}
        </>}
    </section>
    {order.fulfillment === 'delivery' && <section className="space-y-2 rounded-xl border p-3 text-sm">
      <h3 className="font-semibold">Delivery and returns (IST)</h3>
      {delivery.loading ? <p role="status">Loading delivery history…</p> : delivery.error === 403 ? <p>Delivery operator access is required.</p>
        : delivery.error ? <p role="alert">Unable to load delivery details. <button type="button" className={control} onClick={delivery.retry}>Retry</button></p>
        : !dispatch ? <p>No delivery job recorded.</p> : <>
          <p>Dispatch · {label(dispatch.state)}. Delivery · {label(dispatch.execution_state)}.</p>
          {!!dispatch.events.length && <ol className="space-y-1">{dispatch.events.map((event) => <li key={event.id}>{date.format(new Date(event.created_at))} · {label(event.event_type)} · {label(event.to_state)}</li>)}</ol>}
          <h4 className="font-semibold">Exceptions</h4>
          {dispatch.exceptions.length ? <ul className="space-y-1">{dispatch.exceptions.map((item) => <li key={item.id}>{date.format(new Date(item.created_at))} · {label(item.exception_type)} · {label(item.state)}{item.resolved_at ? ` · resolved ${date.format(new Date(item.resolved_at))}` : ''}</li>)}</ul>
            : <p>No exceptions recorded.</p>}
          <h4 className="font-semibold">Return receipt</h4>
          {dispatch.return_receipt ? <p>Received {date.format(new Date(dispatch.return_receipt.received_at))} · {label(dispatch.return_receipt.inventory_disposition)} · {dispatch.return_receipt.finalized_at ? `finalized ${date.format(new Date(dispatch.return_receipt.finalized_at))}` : 'awaiting finalization'}</p>
            : <p>No return receipt recorded.</p>}
        </>}
    </section>}
    {onPaymentTracking && <button type="button" className={control} onClick={onPaymentTracking}>Open payment and refund tracking</button>}
  </dialog>;
}
