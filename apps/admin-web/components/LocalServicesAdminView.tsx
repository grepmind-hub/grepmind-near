'use client';

import React, { useEffect, useState } from 'react';
import {
  AlertCircle,
  BarChart3,
  CalendarClock,
  CheckCircle2,
  FileText,
  RefreshCw,
  ShieldCheck,
  Star,
  Users,
  Wrench,
} from 'lucide-react';
import {
  getLocalServicesOverview,
  getLocalServicesRequests,
  getLocalServicesQuotations,
  getLocalServicesReviews,
  getLocalServicesProfessionals,
  getServiceCategories,
  createServiceCategory,
  updateServiceCategory,
  type LocalServicesOverview,
  type AdminServiceRequest,
  type AdminServiceQuotation,
  type AdminServiceReview,
  type AdminServiceProfessional,
  type ServiceCategory,
  type ServiceCategoryInput,
} from '@/lib/api';

const REQUEST_STATUS_FILTERS = [
  'all',
  'requested',
  'accepted',
  'scheduled',
  'rescheduled',
  'professional_travelling',
  'arrived',
  'inspection_completed',
  'quotation_submitted',
  'quotation_approved',
  'in_progress',
  'completed',
  'no_show',
  'disputed',
  'cancelled',
  'declined',
];

const QUOTE_STATUS_FILTERS = ['all', 'draft', 'submitted', 'approved', 'rejected', 'expired', 'superseded'];

function statusLabel(status: string) {
  return status.replaceAll('_', ' ');
}

function statusPill(status: string) {
  const base = 'inline-flex rounded-full px-2.5 py-1 text-[11px] font-bold capitalize';
  if (status === 'completed' || status === 'approved') return `${base} bg-emerald-50 text-emerald-700 border border-emerald-200`;
  if (status === 'disputed' || status === 'rejected') return `${base} bg-rose-50 text-rose-700 border border-rose-200`;
  if (status === 'requested' || status === 'submitted') return `${base} bg-amber-50 text-amber-700 border border-amber-200`;
  if (status === 'cancelled' || status === 'declined' || status === 'no_show') return `${base} bg-slate-100 text-slate-600 border border-slate-200`;
  return `${base} bg-blue-50 text-blue-700 border border-blue-200`;
}

function errorMessage(reason: unknown, fallback: string) {
  const maybe = reason as { response?: { data?: { error?: { message?: string } } }; message?: string };
  return maybe?.response?.data?.error?.message || maybe?.message || fallback;
}

export default function LocalServicesAdminView({ tab }: { tab: 'local-services' | 'local-service-requests' | 'local-service-quotations' | 'local-service-review-moderation' }) {
  const [overview, setOverview] = useState<LocalServicesOverview | null>(null);
  const [requests, setRequests] = useState<AdminServiceRequest[]>([]);
  const [quotations, setQuotations] = useState<AdminServiceQuotation[]>([]);
  const [reviews, setReviews] = useState<AdminServiceReview[]>([]);
  const [professionals, setProfessionals] = useState<AdminServiceProfessional[]>([]);
  const [categories, setCategories] = useState<ServiceCategory[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [requestStatus, setRequestStatus] = useState('all');
  const [quoteStatus, setQuoteStatus] = useState('all');
  const [query, setQuery] = useState('');

  const load = React.useCallback(async (signal?: AbortSignal) => {
    try {
      const [ov, reqs, quotes, revs, pros, cats] = await Promise.all([
        getLocalServicesOverview(signal),
        getLocalServicesRequests(requestStatus, signal),
        getLocalServicesQuotations(quoteStatus, signal),
        getLocalServicesReviews(signal),
        getLocalServicesProfessionals(signal),
        getServiceCategories(true, signal),
      ]);
      if (signal?.aborted) return;
      setOverview(ov);
      setRequests(reqs);
      setQuotations(quotes);
      setReviews(revs);
      setProfessionals(pros);
      setCategories(cats);
    } catch (reason) {
      if (!signal?.aborted) setError(errorMessage(reason, 'Unable to load Local Services data.'));
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [requestStatus, quoteStatus]);

  const refresh = React.useCallback(() => {
    setLoading(true);
    setError('');
    void load();
  }, [load]);

  useEffect(() => {
    const controller = new AbortController();
    queueMicrotask(() => { if (!controller.signal.aborted) void load(controller.signal); });
    return () => controller.abort();
  }, [load]);

  const filteredRequests = React.useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return requests;
    return requests.filter((r) =>
      `${r.reference_code} ${r.business_name} ${r.customer_name} ${r.customer_phone} ${r.description} ${r.service_category_slug}`.toLowerCase().includes(q),
    );
  }, [requests, query]);

  const maxCategoryCount = Math.max(1, ...(overview?.requests_by_category.map((c) => c.count) || [1]));

  return (
    <section className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-xs font-semibold uppercase tracking-[.16em] text-[#2457D6]">Local Services operations</p>
          <h1 className="mt-1 text-2xl font-bold tracking-tight text-[#172033]">Local Services</h1>
          <p className="mt-1 text-sm text-[#667085]">Monitor service requests, quotations, professionals and reviews across all businesses.</p>
        </div>
        <button onClick={refresh} className="inline-flex min-h-10 items-center gap-2 rounded-xl border border-[#D0D5DD] bg-white px-3 text-xs font-semibold text-[#344054] hover:bg-[#F9FAFB]">
          <RefreshCw className="h-4 w-4" /> Refresh
        </button>
      </div>

      {error && (
        <div role="alert" className="flex items-center justify-between gap-3 rounded-2xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <span className="flex items-center gap-2"><AlertCircle className="h-4 w-4" />{error}</span>
          <button onClick={refresh} className="rounded-lg bg-white px-3 py-1.5 text-xs font-bold text-rose-700 border border-rose-200">Retry</button>
        </div>
      )}

      {tab === 'local-services' && (
        <>
          {loading && <p role="status" className="rounded-2xl border border-dashed border-[#D0D9E5] bg-white px-6 py-14 text-center text-sm text-[#667085]">Loading Local Services overview…</p>}
          {!loading && !error && overview && (
            <>
              <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
                <KpiCard icon={Wrench} label="Total requests" value={overview.total_requests} helper={`${overview.active_requests} active now`} />
                <KpiCard icon={CheckCircle2} label="Completed" value={overview.completed_requests} helper={`${overview.disputed_requests} disputed · ${overview.no_show_requests} no-show`} />
                <KpiCard icon={FileText} label="Quotations" value={overview.total_quotations} helper={`${overview.quotations_awaiting} awaiting customer approval`} />
                <KpiCard icon={Users} label="Professionals" value={overview.professionals} helper={`${overview.reviews_count} reviews · avg ${overview.reviews_average ?? '—'}`} />
              </div>

              <div className="grid gap-5 xl:grid-cols-[1.4fr_.9fr]">
                <section className="rounded-2xl border border-[#E4EAF2] bg-white p-5 shadow-sm">
                  <h2 className="flex items-center gap-2 text-sm font-bold text-[#172033]"><BarChart3 className="h-4 w-4 text-[#2457D6]" /> Requests by service category</h2>
                  <div className="mt-4 space-y-3">
                    {overview.requests_by_category.length === 0 ? (
                      <p className="text-sm text-[#667085]">No service requests yet.</p>
                    ) : (
                      overview.requests_by_category.map((row) => (
                        <div key={row.category}>
                          <div className="flex items-center justify-between text-xs">
                            <span className="font-semibold capitalize text-[#344054]">{statusLabel(row.category)}</span>
                            <span className="font-bold text-[#172033]">{row.count}</span>
                          </div>
                          <div className="mt-1 h-2 overflow-hidden rounded-full bg-[#EAEEF4]">
                            <div className="h-full rounded-full bg-[#2457D6]" style={{ width: `${Math.max(4, Math.round((row.count / maxCategoryCount) * 100))}%` }} />
                          </div>
                        </div>
                      ))
                    )}
                  </div>
                </section>

                <section className="rounded-2xl border border-[#E4EAF2] bg-white p-5 shadow-sm">
                  <h2 className="text-sm font-bold text-[#172033]">Service category master</h2>
                  <p className="mt-1 text-xs text-[#667085]">Trades under the existing <code>services</code> parent. {categories.length} categories loaded.</p>
                  <CategoryMaster categories={categories} onSaved={refresh} />
                </section>
              </div>

              <section className="rounded-2xl border border-[#E4EAF2] bg-white p-5 shadow-sm">
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-bold text-[#172033]">Professional registry</h2>
                  <span className="text-xs text-[#667085]">{professionals.length} profiles</span>
                </div>
                {professionals.length === 0 ? (
                  <p className="mt-3 text-sm text-[#667085]">No professional profiles yet.</p>
                ) : (
                  <div className="mt-3 overflow-x-auto">
                    <table className="w-full text-left text-sm">
                      <thead>
                        <tr className="border-b border-[#E4EAF2] text-xs uppercase tracking-wide text-[#98A2B3]">
                          <th className="py-2 pr-3 font-semibold">Business</th>
                          <th className="py-2 pr-3 font-semibold">Provider type</th>
                          <th className="py-2 pr-3 font-semibold">Verification</th>
                          <th className="py-2 pr-3 font-semibold">Radius</th>
                          <th className="py-2 font-semibold">Status</th>
                        </tr>
                      </thead>
                      <tbody>
                        {professionals.map((p) => (
                          <tr key={p.id} className="border-b border-[#F2F4F7]">
                            <td className="py-2.5 pr-3">
                              <span className="block font-semibold text-[#172033]">{p.business_name}</span>
                              <span className="text-xs text-[#667085]">{p.city} · {statusLabel(p.category_slug)}</span>
                            </td>
                            <td className="py-2.5 pr-3 capitalize">{statusLabel(p.provider_type)}</td>
                            <td className="py-2.5 pr-3"><span className={statusPill(p.verification_status)}>{statusLabel(p.verification_status)}</span></td>
                            <td className="py-2.5 pr-3">{Math.round(p.service_radius_m / 1000)} km</td>
                            <td className="py-2.5">{p.accepts_requests ? 'Accepting requests' : 'Paused'} · {p.status}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </section>
            </>
          )}
        </>
      )}

      {tab === 'local-service-requests' && (
        <section className="rounded-2xl border border-[#E4EAF2] bg-white p-5 shadow-sm">
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="flex items-center gap-2 text-sm font-bold text-[#172033]"><CalendarClock className="h-4 w-4 text-[#2457D6]" /> Appointments &amp; active jobs</h2>
            <input aria-label="Search requests" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search ref, business, customer or phone" className="h-10 min-w-[220px] flex-1 rounded-xl border border-[#E4E7EC] bg-[#FAFBFD] px-3 text-sm outline-none focus:border-blue-300 focus:ring-2 focus:ring-blue-100" />
          </div>
          <div className="mt-3 flex flex-wrap gap-1.5">
            {REQUEST_STATUS_FILTERS.map((s) => (
              <button key={s} onClick={() => { if (s !== requestStatus) { setLoading(true); setError(''); setRequestStatus(s); } }} className={`rounded-lg px-2.5 py-1.5 text-xs font-semibold capitalize ${requestStatus === s ? 'bg-[#2457D6] text-white' : 'bg-[#F2F4F7] text-[#475467] hover:bg-[#EAEEF4]'}`}>{statusLabel(s)}</button>
            ))}
          </div>
          {loading ? (
            <p role="status" className="mt-4 text-sm text-[#667085]">Loading requests…</p>
          ) : filteredRequests.length === 0 ? (
            <p className="mt-4 text-sm text-[#667085]">No service requests match this filter.</p>
          ) : (
            <div className="mt-4 space-y-3">
              {filteredRequests.map((r) => (
                <article key={r.id} className="rounded-xl border border-[#E4EAF2] p-4">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-black text-[#172033]">{r.business_name}</span>
                    <span className={statusPill(r.status)}>{statusLabel(r.status)}</span>
                    {r.reference_code && <span className="text-xs font-semibold text-[#667085]">Ref {r.reference_code}</span>}
                    <span className="text-xs capitalize text-[#98A2B3]">{statusLabel(r.service_category_slug)}</span>
                  </div>
                  <p className="mt-2 text-sm text-[#475467]">{r.description}</p>
                  <p className="mt-1 text-xs text-[#667085]">
                    {r.customer_name} · {r.customer_phone} · {r.city}
                    {r.requested_for ? ` · requested ${new Date(r.requested_for).toLocaleString()}` : ''}
                  </p>
                  {(r.assigned_member_name || r.completion_evidence_urls.length > 0) && (
                    <p className="mt-1 text-xs font-semibold text-[#344054]">
                      {r.assigned_member_name ? `Technician: ${r.assigned_member_name}` : ''}
                      {r.assigned_member_name && r.completion_evidence_urls.length ? ' · ' : ''}
                      {r.completion_evidence_urls.length ? `${r.completion_evidence_urls.length} evidence photo(s)` : ''}
                    </p>
                  )}
                  {r.cancel_reason && <p className="mt-1 text-xs text-[#667085]">Cancel reason: {r.cancel_reason}</p>}
                  {r.dispute_reason && <p className="mt-1 text-xs text-rose-700">Dispute: {r.dispute_reason}</p>}
                </article>
              ))}
            </div>
          )}
        </section>
      )}

      {tab === 'local-service-quotations' && (
        <section className="rounded-2xl border border-[#E4EAF2] bg-white p-5 shadow-sm">
          <h2 className="flex items-center gap-2 text-sm font-bold text-[#172033]"><FileText className="h-4 w-4 text-[#2457D6]" /> Quotations</h2>
          <div className="mt-3 flex flex-wrap gap-1.5">
            {QUOTE_STATUS_FILTERS.map((s) => (
              <button key={s} onClick={() => { if (s !== quoteStatus) { setLoading(true); setError(''); setQuoteStatus(s); } }} className={`rounded-lg px-2.5 py-1.5 text-xs font-semibold capitalize ${quoteStatus === s ? 'bg-[#2457D6] text-white' : 'bg-[#F2F4F7] text-[#475467] hover:bg-[#EAEEF4]'}`}>{statusLabel(s)}</button>
            ))}
          </div>
          {loading ? (
            <p role="status" className="mt-4 text-sm text-[#667085]">Loading quotations…</p>
          ) : quotations.length === 0 ? (
            <p className="mt-4 text-sm text-[#667085]">No quotations match this filter.</p>
          ) : (
            <div className="mt-4 overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead>
                  <tr className="border-b border-[#E4EAF2] text-xs uppercase tracking-wide text-[#98A2B3]">
                    <th className="py-2 pr-3 font-semibold">Reference</th>
                    <th className="py-2 pr-3 font-semibold">Business</th>
                    <th className="py-2 pr-3 font-semibold">Version</th>
                    <th className="py-2 pr-3 font-semibold">Status</th>
                    <th className="py-2 pr-3 font-semibold">Total</th>
                    <th className="py-2 font-semibold">Updated</th>
                  </tr>
                </thead>
                <tbody>
                  {quotations.map((q) => (
                    <tr key={q.id} className="border-b border-[#F2F4F7]">
                      <td className="py-2.5 pr-3 font-semibold text-[#172033]">{q.reference_code || q.request_id.slice(0, 8)}</td>
                      <td className="py-2.5 pr-3">{q.business_name}</td>
                      <td className="py-2.5 pr-3">v{q.version}</td>
                      <td className="py-2.5 pr-3"><span className={statusPill(q.status)}>{statusLabel(q.status)}</span></td>
                      <td className="py-2.5 pr-3 font-semibold">₹{Math.round(q.total_minor / 100)} <span className="text-[11px] font-normal text-[#98A2B3]">({q.currency})</span></td>
                      <td className="py-2.5 text-xs text-[#667085]">{new Date(q.approved_at || q.rejected_at || q.submitted_at || q.created_at || '').toLocaleString()}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {tab === 'local-service-review-moderation' && (
        <section className="rounded-2xl border border-[#E4EAF2] bg-white p-5 shadow-sm">
          <h2 className="flex items-center gap-2 text-sm font-bold text-[#172033]"><Star className="h-4 w-4 text-[#2457D6]" /> Reviews &amp; ratings</h2>
          <p className="mt-1 flex items-center gap-1.5 text-xs text-[#667085]"><ShieldCheck className="h-3.5 w-3.5 text-[#0F766E]" /> One review per completed request. Customer identity is never exposed here.</p>
          {loading ? (
            <p role="status" className="mt-4 text-sm text-[#667085]">Loading reviews…</p>
          ) : reviews.length === 0 ? (
            <p className="mt-4 text-sm text-[#667085]">No reviews yet.</p>
          ) : (
            <div className="mt-4 space-y-3">
              {reviews.map((review) => (
                <article key={review.id} className="rounded-xl border border-[#E4EAF2] p-4">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="inline-flex items-center gap-1 text-sm font-bold text-[#172033]"><Star className="h-4 w-4 text-amber-500" />{review.rating}/5</span>
                    <span className="text-xs font-semibold text-[#667085]">{review.business_name}</span>
                    {review.reference_code && <span className="text-xs text-[#98A2B3]">Ref {review.reference_code}</span>}
                    {review.created_at && <span className="text-xs text-[#98A2B3]">{new Date(review.created_at).toLocaleString()}</span>}
                  </div>
                  {review.comment && <p className="mt-2 text-sm text-[#475467]">{review.comment}</p>}
                </article>
              ))}
            </div>
          )}
        </section>
      )}
    </section>
  );
}

function KpiCard({ icon: Icon, label, value, helper }: { icon: React.ComponentType<{ className?: string }>; label: string; value: number; helper: string }) {
  return (
    <article className="rounded-2xl border border-[#E4EAF2] bg-white p-5 shadow-sm">
      <div className="flex items-start justify-between">
        <div>
          <p className="text-sm font-medium text-[#667085]">{label}</p>
          <p className="mt-1 text-3xl font-black tracking-tight text-[#172033]">{value}</p>
        </div>
        <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-blue-50 text-[#2457D6]"><Icon className="h-5 w-5" /></span>
      </div>
      <p className="mt-2 text-xs text-[#98A2B3]">{helper}</p>
    </article>
  );
}

const ALL_MODES = ['doorstep', 'workshop', 'business_location', 'urgent'];
const ALL_PRICING = ['fixed', 'visit_charge', 'hourly', 'unit', 'quotation', 'appointment'];

function CategoryMaster({ categories, onSaved }: { categories: ServiceCategory[]; onSaved: () => void }) {
  const [editing, setEditing] = useState<ServiceCategory | null>(null);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);

  async function save(input: ServiceCategoryInput) {
    setPending(true);
    setError('');
    try {
      if (editing?.id) {
        await updateServiceCategory(editing.id, input);
      } else {
        await createServiceCategory(input);
      }
      setEditing(null);
      setCreating(false);
      onSaved();
    } catch (reason) {
      setError(errorMessage(reason, 'Unable to save category.'));
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="mt-4">
      <div className="flex items-center justify-between">
        <p className="text-xs font-semibold text-[#667085]">{categories.filter((c) => c.is_active).length} active · {categories.length} total</p>
        <button onClick={() => { setEditing(null); setCreating(true); }} className="rounded-lg bg-[#123D36] px-3 py-1.5 text-xs font-bold text-white hover:bg-[#0F766E]">New category</button>
      </div>
      {error && <p role="alert" className="mt-3 rounded-lg bg-rose-50 px-3 py-2 text-xs font-semibold text-rose-700">{error}</p>}
      <div className="mt-3 max-h-72 space-y-2 overflow-y-auto pr-1">
        {categories.map((c) => (
          <div key={c.id} className="flex items-center justify-between gap-2 rounded-xl border border-[#E4EAF2] px-3 py-2">
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold text-[#172033]">{c.name} {!c.is_active && <span className="text-[11px] font-bold text-slate-500">(inactive)</span>}</p>
              <p className="truncate text-xs text-[#98A2B3]">{c.slug} · {c.verification_required ? 'verification required' : 'no verification'} · v{c.sort_order}</p>
            </div>
            <button onClick={() => { setEditing(c); setCreating(false); }} className="shrink-0 rounded-lg border border-[#D0D5DD] px-2.5 py-1 text-xs font-bold text-[#344054] hover:bg-[#F9FAFB]">Edit</button>
          </div>
        ))}
        {categories.length === 0 && <p className="text-sm text-[#667085]">No categories yet.</p>}
      </div>
      {(creating || editing) && (
        <CategoryForm
          initial={editing}
          pending={pending}
          error={error}
          onCancel={() => { setEditing(null); setCreating(false); }}
          onSave={(input) => void save(input)}
        />
      )}
    </div>
  );
}

function CategoryForm({ initial, pending, error, onCancel, onSave }: {
  initial: ServiceCategory | null;
  pending: boolean;
  error: string;
  onCancel: () => void;
  onSave: (input: ServiceCategoryInput) => void;
}) {
  const [slug, setSlug] = useState(initial?.slug || '');
  const [name, setName] = useState(initial?.name || '');
  const [nameOr, setNameOr] = useState(initial?.name_or || '');
  const [iconName, setIconName] = useState(initial?.icon_name || 'handyman');
  const [description, setDescription] = useState(initial?.description || '');
  const [modes, setModes] = useState<string[]>(initial?.service_modes?.length ? initial.service_modes : ['doorstep']);
  const [pricing, setPricing] = useState<string[]>(initial?.pricing_models?.length ? initial.pricing_models : ['fixed']);
  const [verificationRequired, setVerificationRequired] = useState(Boolean(initial?.verification_required));
  const [isActive, setIsActive] = useState(initial ? Boolean(initial.is_active) : true);
  const [sortOrder, setSortOrder] = useState(String(initial?.sort_order ?? 100));

  function toggle(list: string[], setList: (v: string[]) => void, value: string) {
    setList(list.includes(value) ? list.filter((v) => v !== value) : [...list, value]);
  }

  const inputClass = 'w-full rounded-lg border border-[#D0D5DD] bg-white px-2.5 py-1.5 text-sm outline-none focus:border-blue-300 focus:ring-2 focus:ring-blue-100';

  return (
    <form
      className="mt-3 space-y-2 rounded-xl border border-[#E4EAF2] bg-[#F7F8FA] p-3"
      onSubmit={(e) => {
        e.preventDefault();
        onSave({
          slug,
          name,
          name_or: nameOr,
          icon_name: iconName,
          description,
          service_modes: modes,
          pricing_models: pricing,
          verification_required: verificationRequired,
          is_active: isActive,
          sort_order: Number(sortOrder) || 0,
        });
      }}
    >
      <p className="text-xs font-bold uppercase tracking-wide text-[#98A2B3]">{initial ? 'Edit category' : 'New category'}</p>
      <div className="grid grid-cols-2 gap-2">
        <input aria-label="Category slug" placeholder="slug (e.g. electrician)" value={slug} disabled={Boolean(initial) || pending} onChange={(e) => setSlug(e.target.value)} required className={inputClass} />
        <input aria-label="Category name" placeholder="Name" value={name} disabled={pending} onChange={(e) => setName(e.target.value)} required className={inputClass} />
        <input aria-label="Name in Odia" placeholder="Name (Odia, optional)" value={nameOr} disabled={pending} onChange={(e) => setNameOr(e.target.value)} className={inputClass} />
        <input aria-label="Icon name" placeholder="Icon name" value={iconName} disabled={pending} onChange={(e) => setIconName(e.target.value)} className={inputClass} />
      </div>
      <input aria-label="Category description" placeholder="Description" value={description} disabled={pending} onChange={(e) => setDescription(e.target.value)} className={inputClass} />
      <fieldset>
        <legend className="text-xs font-semibold text-[#475467]">Service modes</legend>
        <div className="mt-1 flex flex-wrap gap-2">
          {ALL_MODES.map((m) => (
            <label key={m} className="flex items-center gap-1 text-xs capitalize text-[#475467]">
              <input type="checkbox" checked={modes.includes(m)} disabled={pending} onChange={() => toggle(modes, setModes, m)} /> {statusLabel(m)}
            </label>
          ))}
        </div>
      </fieldset>
      <fieldset>
        <legend className="text-xs font-semibold text-[#475467]">Pricing models</legend>
        <div className="mt-1 flex flex-wrap gap-2">
          {ALL_PRICING.map((m) => (
            <label key={m} className="flex items-center gap-1 text-xs capitalize text-[#475467]">
              <input type="checkbox" checked={pricing.includes(m)} disabled={pending} onChange={() => toggle(pricing, setPricing, m)} /> {statusLabel(m)}
            </label>
          ))}
        </div>
      </fieldset>
      <div className="flex flex-wrap items-center gap-4">
        <label className="flex items-center gap-1.5 text-xs font-semibold text-[#475467]"><input type="checkbox" checked={verificationRequired} disabled={pending} onChange={(e) => setVerificationRequired(e.target.checked)} /> Verification required</label>
        <label className="flex items-center gap-1.5 text-xs font-semibold text-[#475467]"><input type="checkbox" checked={isActive} disabled={pending} onChange={(e) => setIsActive(e.target.checked)} /> Active</label>
        <input aria-label="Sort order" type="number" value={sortOrder} disabled={pending} onChange={(e) => setSortOrder(e.target.value)} className="w-24 rounded-lg border border-[#D0D5DD] px-2 py-1.5 text-sm" />
      </div>
      {error && <p role="alert" className="text-xs font-semibold text-rose-700">{error}</p>}
      <div className="flex gap-2">
        <button type="submit" disabled={pending} className="rounded-lg bg-[#123D36] px-3 py-1.5 text-xs font-bold text-white disabled:opacity-60">{pending ? 'Saving…' : 'Save category'}</button>
        <button type="button" onClick={onCancel} className="rounded-lg border border-[#D0D5DD] bg-white px-3 py-1.5 text-xs font-bold text-[#344054]">Cancel</button>
      </div>
    </form>
  );
}
