'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import { Download, FileText, RefreshCw } from 'lucide-react';

type BillingDoc = {
  id: string;
  order_id: string;
  order_source: string;
  issuer_type: string;
  document_type: string;
  original_document_id?: string;
  financial_year: string;
  document_number: string;
  supplier_legal_name: string;
  supplier_gstin?: string;
  place_of_supply_state: string;
  taxable_total_minor: number;
  cgst_minor: number;
  sgst_minor: number;
  igst_minor: number;
  total_tax_minor: number;
  grand_total_minor: number;
  is_synthetic_qa: boolean;
  status: string;
  pdf_status: string;
  issued_at: string;
};

type InvoiceSeries = {
  id: string;
  supplier_key: string;
  document_type: string;
  financial_year: string;
  prefix: string;
  next_sequence: number;
};

type AdminOrderRow = {
  id: string;
  reference_code: string;
  created_at: string;
  status: string;
  payment_method: string;
  payment_status: string;
  item_total: number;
  delivery_fee: number;
  tax_amount: number;
  grand_total: number;
  currency: string;
  customer_name: string;
  customer_phone: string;
  delivery_address: string;
  merchant_name: string;
  rider_name: string;
  delivery_state: string;
  items_summary: string;
  invoice_id: string;
  invoice_number: string;
};

const paise = (m: number) => `₹${(m / 100).toFixed(2)}`;

export function BillingInvoicesView() {
  const [tab, setTab] = useState<'all' | 'tax_invoice' | 'bill_of_supply' | 'commercial_bill' | 'credit_note' | 'series' | 'orders'>('orders');
  const [docs, setDocs] = useState<BillingDoc[]>([]);
  const [series, setSeries] = useState<InvoiceSeries[]>([]);
  const [orders, setOrders] = useState<AdminOrderRow[]>([]);
  const [orderIdFilter, setOrderIdFilter] = useState('');
  const [customerFilter, setCustomerFilter] = useState('');
  const [dateFilter, setDateFilter] = useState('');
  const [search, setSearch] = useState('');
  const [fyFilter, setFyFilter] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [dRes, sRes, oRes] = await Promise.all([
        api.get<{ data: BillingDoc[] }>('/admin/finance/billing/documents'),
        api.get<{ data: InvoiceSeries[] }>('/admin/finance/billing/series'),
        api.get<{ data: AdminOrderRow[] }>('/admin/orders', {
          params: {
            ...(orderIdFilter.trim() ? { order_id: orderIdFilter.trim() } : {}),
            ...(customerFilter.trim() ? { customer_name: customerFilter.trim() } : {}),
            ...(dateFilter ? { date: dateFilter } : {}),
          },
        }),
      ]);
      setDocs(dRes.data.data ?? []);
      setSeries(sRes.data.data ?? []);
      setOrders(oRes.data.data ?? []);
    } catch {
      setError('Could not load billing documents, orders, or invoice series.');
    } finally {
      setLoading(false);
    }
  }, [orderIdFilter, customerFilter, dateFilter]);

  useEffect(() => {
    queueMicrotask(() => { void load(); });
  }, [load]);

  async function downloadPDF(doc: BillingDoc) {
    try {
      const res = await api.get(`/admin/finance/billing/documents/${doc.id}/pdf`, { responseType: 'blob' });
      const url = window.URL.createObjectURL(new Blob([res.data], { type: 'application/pdf' }));
      const a = document.createElement('a');
      a.href = url;
      a.download = `${doc.document_number.replaceAll('/', '-')}.pdf`;
      a.click();
      window.URL.revokeObjectURL(url);
      await load();
    } catch {
      setError('Authorized PDF download failed.');
    }
  }

  const filteredDocs = docs.filter((d) => {
    if (tab !== 'all' && tab !== 'series' && d.document_type !== tab) return false;
    if (fyFilter && d.financial_year !== fyFilter) return false;
    if (search.trim()) {
      const q = search.trim().toLowerCase();
      return d.document_number.toLowerCase().includes(q) || d.order_id.toLowerCase().includes(q) || d.supplier_legal_name.toLowerCase().includes(q);
    }
    return true;
  });

  const fys = Array.from(new Set(docs.map((d) => d.financial_year)));

  return (
    <div className="space-y-6">
      <div className="rounded-2xl border border-[#D7E6E4] bg-white p-6 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <p className="text-xs font-bold uppercase tracking-wider text-[#0F766E]">Finance &amp; Taxation · Stage 2</p>
            <h2 className="mt-1 text-2xl font-bold text-[#172033]">Billing &amp; Invoices</h2>
            <p className="mt-1 text-sm text-[#475467]">
              Supplier-specific invoices, bills of supply, commercial bills, credit notes, FY series, and private PDF downloads.
            </p>
          </div>
          <button
            type="button"
            onClick={() => void load()}
            disabled={loading}
            className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-[#D0D5DD] bg-white px-4 text-sm font-semibold text-[#123D36] hover:bg-[#F7F8FA]"
          >
            <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} /> Refresh
          </button>
        </div>

        <div className="mt-5 flex flex-wrap gap-2 border-t border-[#E4E7EC] pt-4">
          {[
            { id: 'orders', label: 'Date-Wise Orders' },
            { id: 'all', label: 'All Documents' },
            { id: 'tax_invoice', label: 'Tax Invoices' },
            { id: 'bill_of_supply', label: 'Bills of Supply' },
            { id: 'commercial_bill', label: 'Commercial Bills' },
            { id: 'credit_note', label: 'Credit Notes' },
            { id: 'series', label: 'Invoice Series' },
          ].map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id as typeof tab)}
              className={`min-h-10 rounded-xl px-4 text-sm font-semibold transition ${
                tab === item.id ? 'bg-[#00545B] text-white' : 'bg-[#F2F4F7] text-[#344054] hover:bg-[#E4E7EC]'
              }`}
            >
              {item.label}
            </button>
          ))}
        </div>
      </div>

      {error && <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800">{error}</div>}

      {tab === 'orders' ? (
        <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5 space-y-4">
          <div className="flex flex-wrap items-center gap-3">
            <input
              value={orderIdFilter}
              onChange={(e) => setOrderIdFilter(e.target.value)}
              placeholder="Filter by Order ID / Ref…"
              className="rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
            />
            <input
              value={customerFilter}
              onChange={(e) => setCustomerFilter(e.target.value)}
              placeholder="Filter by Customer Name…"
              className="rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
            />
            <input
              type="date"
              value={dateFilter}
              onChange={(e) => setDateFilter(e.target.value)}
              className="rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
            />
            <button
              type="button"
              onClick={() => void load()}
              className="rounded-xl bg-[#00545B] px-4 py-2 text-sm font-semibold text-white hover:bg-[#123D36]"
            >
              Apply Filters
            </button>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
                <tr>
                  <th className="py-2 pr-3">Timestamp</th>
                  <th className="py-2 pr-3">Order ID</th>
                  <th className="py-2 pr-3">Customer Info</th>
                  <th className="py-2 pr-3">Order Details</th>
                  <th className="py-2 pr-3">Price</th>
                  <th className="py-2 pr-3">Payment</th>
                  <th className="py-2 pr-3">Merchant</th>
                  <th className="py-2 pr-3">Rider</th>
                  <th className="py-2">Invoice</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F2F4F7]">
                {orders.map((o) => (
                  <tr key={o.id}>
                    <td className="py-2.5 pr-3 text-xs text-[#475467] whitespace-nowrap">
                      {new Date(o.created_at).toLocaleString('en-IN')}
                    </td>
                    <td className="py-2.5 pr-3 font-mono text-xs font-semibold text-[#172033]">
                      <div>{o.reference_code || o.id.slice(0, 8)}</div>
                      <div className="text-[11px] font-normal text-[#667085]">{o.status}</div>
                    </td>
                    <td className="py-2.5 pr-3 text-xs">
                      <div className="font-semibold text-[#172033]">{o.customer_name || '—'}</div>
                      <div className="text-[#475467]">{o.customer_phone}</div>
                      <div className="max-w-[200px] truncate text-[#667085]" title={o.delivery_address}>{o.delivery_address}</div>
                    </td>
                    <td className="py-2.5 pr-3 text-xs max-w-[180px] truncate" title={o.items_summary}>
                      {o.items_summary || '—'}
                    </td>
                    <td className="py-2.5 pr-3 text-xs whitespace-nowrap">
                      <div className="font-bold text-[#172033]">₹{o.grand_total.toFixed(2)}</div>
                      <div className="text-[11px] text-[#667085]">Tax: ₹{o.tax_amount.toFixed(2)}</div>
                    </td>
                    <td className="py-2.5 pr-3 text-xs">
                      <div className="font-medium">{o.payment_method || '—'}</div>
                      <div className="text-[11px] text-[#667085]">{o.payment_status}</div>
                    </td>
                    <td className="py-2.5 pr-3 text-xs">{o.merchant_name}</td>
                    <td className="py-2.5 pr-3 text-xs">
                      <div>{o.rider_name || 'Unassigned'}</div>
                      {o.delivery_state && <div className="text-[11px] text-[#667085]">{o.delivery_state}</div>}
                    </td>
                    <td className="py-2.5 text-xs">
                      {o.invoice_id ? (
                        <button
                          type="button"
                          onClick={() => void downloadPDF({ id: o.invoice_id, document_number: o.invoice_number || o.reference_code } as BillingDoc)}
                          className="inline-flex items-center gap-1 rounded-lg border border-[#D0D5DD] px-2.5 py-1 font-semibold text-[#00545B] hover:bg-[#F7F8FA]"
                        >
                          <Download className="h-3.5 w-3.5" /> View PDF
                        </button>
                      ) : (
                        <button
                          type="button"
                          onClick={async () => {
                            try {
                              await api.post(`/admin/finance/billing/orders/${o.id}/issue`);
                              await load();
                            } catch {
                              setError('Unable to issue invoice for this order (ensure tax snapshot exists).');
                            }
                          }}
                          className="rounded-lg bg-[#F2F4F7] px-2.5 py-1 font-semibold text-[#344054] hover:bg-[#E4E7EC]"
                        >
                          Issue Invoice
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
                {orders.length === 0 && (
                  <tr><td colSpan={9} className="py-6 text-center text-[#667085]">No orders match the current filters.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      ) : tab === 'series' ? (
        <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5 overflow-x-auto">
          <h3 className="mb-3 text-base font-bold text-[#172033]">Financial-Year Invoice Series ({series.length})</h3>
          <table className="w-full text-left text-sm">
            <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
              <tr>
                <th className="py-2 pr-3">Supplier Key</th>
                <th className="py-2 pr-3">Document Type</th>
                <th className="py-2 pr-3">FY</th>
                <th className="py-2 pr-3">Prefix</th>
                <th className="py-2">Next Sequence</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F2F4F7]">
              {series.map((s) => (
                <tr key={s.id}>
                  <td className="py-2.5 pr-3 font-mono text-xs">{s.supplier_key}</td>
                  <td className="py-2.5 pr-3">{s.document_type}</td>
                  <td className="py-2.5 pr-3">{s.financial_year}</td>
                  <td className="py-2.5 pr-3 font-semibold">{s.prefix}</td>
                  <td className="py-2.5">{s.next_sequence}</td>
                </tr>
              ))}
              {series.length === 0 && <tr><td colSpan={5} className="py-6 text-center text-[#667085]">No invoice series allocated yet.</td></tr>}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="rounded-2xl border border-[#E4E7EC] bg-white p-5 space-y-4 overflow-x-auto">
          <div className="flex flex-wrap gap-3">
            <input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search document #, order ID, or supplier..."
              className="min-w-64 flex-1 rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
            />
            <select value={fyFilter} onChange={(e) => setFyFilter(e.target.value)} className="rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm">
              <option value="">All Financial Years</option>
              {fys.map((fy) => <option key={fy} value={fy}>{fy}</option>)}
            </select>
          </div>

          <table className="w-full text-left text-sm">
            <thead className="border-b border-[#E4E7EC] text-xs uppercase text-[#667085]">
              <tr>
                <th className="py-2 pr-3">Document #</th>
                <th className="py-2 pr-3">Type / Issuer</th>
                <th className="py-2 pr-3">Supplier</th>
                <th className="py-2 pr-3">Taxable</th>
                <th className="py-2 pr-3">Tax</th>
                <th className="py-2 pr-3">Total</th>
                <th className="py-2 pr-3">PDF</th>
                <th className="py-2">Action</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F2F4F7]">
              {filteredDocs.map((d) => (
                <tr key={d.id}>
                  <td className="py-2.5 pr-3 font-mono text-xs font-semibold text-[#172033]">
                    {d.document_number}
                    {d.is_synthetic_qa && <span className="ml-2 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] text-amber-900">QA</span>}
                  </td>
                  <td className="py-2.5 pr-3 text-[#475467]">{d.document_type} · {d.issuer_type}</td>
                  <td className="py-2.5 pr-3">{d.supplier_legal_name}</td>
                  <td className="py-2.5 pr-3">{paise(d.taxable_total_minor)}</td>
                  <td className="py-2.5 pr-3">{paise(d.total_tax_minor)}</td>
                  <td className="py-2.5 pr-3 font-semibold">{paise(d.grand_total_minor)}</td>
                  <td className="py-2.5 pr-3"><span className="rounded-full bg-[#F2F4F7] px-2 py-0.5 text-xs">{d.pdf_status}</span></td>
                  <td className="py-2.5">
                    <button
                      type="button"
                      onClick={() => void downloadPDF(d)}
                      className="inline-flex items-center gap-1 text-xs font-semibold text-[#0F766E] hover:underline"
                    >
                      <Download className="h-3.5 w-3.5" /> PDF
                    </button>
                  </td>
                </tr>
              ))}
              {filteredDocs.length === 0 && (
                <tr>
                  <td colSpan={8} className="py-8 text-center text-[#667085]">
                    <FileText className="mx-auto mb-2 h-6 w-6 text-[#98A2B3]" />
                    No billing documents found.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
