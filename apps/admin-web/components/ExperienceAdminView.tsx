'use client';

import { useEffect, useState } from 'react';
import { Sparkles, RefreshCw } from 'lucide-react';
import { api } from '@/lib/api';

/**
 * Phase 8C.9 — Customer Experience admin.
 * Overview aggregates, Featured Collections, Recommendation settings,
 * Sponsored placements (maker-checker), Search aliases, and aggregate
 * Engagement Analytics. Home Feed/Banner management lives in App UI
 * Control; Offers in Offers & Promos; feedback/disputes in Reports.
 */

const panel = 'space-y-4 rounded-2xl border border-slate-200 bg-white p-4';
const field = 'w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm';
const labelCls = 'block text-xs font-semibold text-slate-600 mb-1';
const primaryBtn =
  'inline-flex items-center gap-1.5 rounded-lg bg-[#0F766E] px-3 py-2 text-sm font-semibold text-white disabled:opacity-50';
const ghostBtn =
  'inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 disabled:opacity-50';

function apiErrorMessage(err: unknown, fallback: string): string {
  const e = err as { response?: { data?: { error?: { message?: string }; message?: string } } };
  return e?.response?.data?.error?.message ?? e?.response?.data?.message ?? fallback;
}

function fmtDate(iso?: string | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString('en-IN', { dateStyle: 'medium', timeStyle: 'short' });
}

type SubTab = 'overview' | 'collections' | 'recommendations' | 'sponsored' | 'aliases' | 'analytics';

const SUBTABS: { id: SubTab; label: string }[] = [
  { id: 'overview', label: 'Overview' },
  { id: 'collections', label: 'Collections' },
  { id: 'recommendations', label: 'Recommendations' },
  { id: 'sponsored', label: 'Sponsored' },
  { id: 'aliases', label: 'Search Aliases' },
  { id: 'analytics', label: 'Engagement Analytics' },
];

export function ExperienceAdminView() {
  const [tab, setTab] = useState<SubTab>('overview');
  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3">
        <Sparkles className="h-6 w-6 text-[#0F766E]" />
        <div>
          <h2 className="text-xl font-bold text-slate-900">Customer Experience</h2>
          <p className="text-sm text-slate-500">
            Personalization, discovery collections, sponsored placements and aggregate engagement insight.
          </p>
        </div>
      </div>
      <div className="flex flex-wrap gap-2">
        {SUBTABS.map((t) => (
          <button
            key={t.id}
            onClick={() => setTab(t.id)}
            className={`rounded-full px-3.5 py-1.5 text-sm font-semibold ${
              tab === t.id ? 'bg-[#123D36] text-white' : 'border border-slate-300 bg-white text-slate-700'
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>
      {tab === 'overview' && <OverviewPanel />}
      {tab === 'collections' && <CollectionsPanel />}
      {tab === 'recommendations' && <RecommendationsPanel />}
      {tab === 'sponsored' && <SponsoredPanel />}
      {tab === 'aliases' && <AliasesPanel />}
      {tab === 'analytics' && <AnalyticsPanel />}
    </div>
  );
}

type OverviewData = {
  saved_items_total: number;
  follows_total: number;
  collections_active: number;
  collections_total: number;
  sponsored_active: number;
  aliases_active: number;
  recommendations_enabled: boolean;
  preferences_total: number;
  opted_out_users: number;
  events_7d_total: number;
  events_by_type_7d: Record<string, number>;
};

function OverviewPanel() {
  const [data, setData] = useState<OverviewData | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  async function load() {
    setLoading(true);
    setError('');
    try {
      const res = await api.get<{ data: OverviewData }>('/admin/experience/overview');
      setData(res.data.data);
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not load experience overview.'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    // Defer the fetch tick so loaders don't setState synchronously in-effect.
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, []);

  if (loading) return <div className={panel}>Loading overview…</div>;
  if (error || !data) {
    return (
      <div className={panel}>
        <p className="text-sm text-rose-700">{error || 'No data.'}</p>
        <button className={ghostBtn} onClick={() => void load()}>
          <RefreshCw size={14} /> Retry
        </button>
      </div>
    );
  }

  const stats: [string, string][] = [
    ['Saved items', String(data.saved_items_total)],
    ['Follows', String(data.follows_total)],
    ['Active collections', `${data.collections_active} / ${data.collections_total}`],
    ['Sponsored live now', String(data.sponsored_active)],
    ['Active search aliases', String(data.aliases_active)],
    ['Recommendations', data.recommendations_enabled ? 'Enabled' : 'Disabled'],
    ['Preference profiles', String(data.preferences_total)],
    ['Opted out of personalization', String(data.opted_out_users)],
    ['Engagement events (7d)', String(data.events_7d_total)],
  ];

  return (
    <div className={panel}>
      <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
        {stats.map(([label, value]) => (
          <div key={label} className="rounded-xl border border-slate-200 bg-slate-50 p-3">
            <p className="text-[11px] font-semibold uppercase tracking-wide text-slate-500">{label}</p>
            <p className="mt-1 text-xl font-bold text-slate-900">{value}</p>
          </div>
        ))}
      </div>
      <div>
        <h3 className="mb-2 text-sm font-bold text-slate-800">Events by type (7 days, aggregate)</h3>
        {Object.keys(data.events_by_type_7d).length === 0 ? (
          <p className="text-sm text-slate-500">No engagement events recorded in the last 7 days.</p>
        ) : (
          <table className="w-full text-sm">
            <tbody>
              {Object.entries(data.events_by_type_7d).map(([type, count]) => (
                <tr key={type} className="border-t border-slate-100">
                  <td className="py-1.5 text-slate-700">{type}</td>
                  <td className="py-1.5 text-right font-semibold text-slate-900">{count}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

type Collection = {
  id: string;
  title: string;
  subtitle: string;
  category_slug: string;
  city: string | null;
  sort_order: number;
  image_url: string;
  is_active: boolean;
};

const emptyCollectionForm = {
  title: '',
  subtitle: '',
  category_slug: 'food',
  city: '',
  sort_order: '0',
  image_url: '',
  is_active: true,
};

function CollectionsPanel() {
  const [items, setItems] = useState<Collection[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [form, setForm] = useState(emptyCollectionForm);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function load() {
    setLoading(true);
    setError('');
    try {
      const res = await api.get<{ data: Collection[] }>('/admin/experience/collections');
      setItems(res.data.data ?? []);
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not load collections.'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    // Defer the fetch tick so loaders don't setState synchronously in-effect.
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, []);

  async function save() {
    setSaving(true);
    setError('');
    const payload = {
      title: form.title.trim(),
      subtitle: form.subtitle.trim(),
      category_slug: form.category_slug.trim(),
      city: form.city.trim() === '' ? null : form.city.trim(),
      sort_order: Number(form.sort_order) || 0,
      image_url: form.image_url.trim(),
      is_active: form.is_active,
    };
    try {
      if (editingId) {
        await api.patch(`/admin/experience/collections/${editingId}`, payload);
      } else {
        await api.post('/admin/experience/collections', payload);
      }
      setForm(emptyCollectionForm);
      setEditingId(null);
      await load();
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not save the collection.'));
    } finally {
      setSaving(false);
    }
  }

  async function remove(id: string) {
    if (!window.confirm('Delete this collection? It will stop appearing on Explore immediately.')) return;
    try {
      await api.delete(`/admin/experience/collections/${id}`);
      await load();
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not delete the collection.'));
    }
  }

  function startEdit(c: Collection) {
    setEditingId(c.id);
    setForm({
      title: c.title,
      subtitle: c.subtitle,
      category_slug: c.category_slug,
      city: c.city ?? '',
      sort_order: String(c.sort_order),
      image_url: c.image_url ?? '',
      is_active: c.is_active,
    });
  }

  return (
    <div className="space-y-4">
      <div className={panel}>
        <h3 className="text-sm font-bold text-slate-800">{editingId ? 'Edit collection' : 'New collection'}</h3>
        {error && <p className="rounded-lg bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</p>}
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label>
            <span className={labelCls}>Title</span>
            <input className={field} value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} />
          </label>
          <label>
            <span className={labelCls}>Category slug (e.g. food, grocery, services, doctors)</span>
            <input className={field} value={form.category_slug} onChange={(e) => setForm({ ...form, category_slug: e.target.value })} />
          </label>
          <label className="md:col-span-2">
            <span className={labelCls}>Subtitle</span>
            <input className={field} value={form.subtitle} onChange={(e) => setForm({ ...form, subtitle: e.target.value })} />
          </label>
          <label>
            <span className={labelCls}>City (blank = all)</span>
            <input className={field} value={form.city} onChange={(e) => setForm({ ...form, city: e.target.value })} placeholder="Jajpur" />
          </label>
          <label>
            <span className={labelCls}>Sort order</span>
            <input className={field} type="number" value={form.sort_order} onChange={(e) => setForm({ ...form, sort_order: e.target.value })} />
          </label>
          <label className="md:col-span-2">
            <span className={labelCls}>Image URL (optional)</span>
            <input className={field} value={form.image_url} onChange={(e) => setForm({ ...form, image_url: e.target.value })} />
          </label>
        </div>
        <label className="flex items-center gap-2 text-sm text-slate-700">
          <input
            type="checkbox"
            checked={form.is_active}
            onChange={(e) => setForm({ ...form, is_active: e.target.checked })}
          />
          Active (visible on Explore when it has eligible places)
        </label>
        <div className="flex gap-2">
          <button className={primaryBtn} disabled={saving || form.title.trim() === ''} onClick={() => void save()}>
            {saving ? 'Saving…' : editingId ? 'Save changes' : 'Create collection'}
          </button>
          {editingId && (
            <button
              className={ghostBtn}
              onClick={() => {
                setEditingId(null);
                setForm(emptyCollectionForm);
              }}
            >
              Cancel edit
            </button>
          )}
        </div>
      </div>
      <div className={panel}>
        <h3 className="text-sm font-bold text-slate-800">All collections</h3>
        {loading ? (
          <p className="text-sm text-slate-500">Loading…</p>
        ) : items.length === 0 ? (
          <p className="text-sm text-slate-500">No collections yet.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-200 text-left text-xs uppercase text-slate-500">
                  <th className="py-2 pr-3">Title</th>
                  <th className="py-2 pr-3">Slug</th>
                  <th className="py-2 pr-3">City</th>
                  <th className="py-2 pr-3">Sort</th>
                  <th className="py-2 pr-3">Active</th>
                  <th className="py-2">Actions</th>
                </tr>
              </thead>
              <tbody>
                {items.map((c) => (
                  <tr key={c.id} className="border-b border-slate-100">
                    <td className="py-2 pr-3 font-semibold text-slate-800">{c.title}</td>
                    <td className="py-2 pr-3 text-slate-600">{c.category_slug}</td>
                    <td className="py-2 pr-3 text-slate-600">{c.city ?? 'All'}</td>
                    <td className="py-2 pr-3 text-slate-600">{c.sort_order}</td>
                    <td className="py-2 pr-3 text-slate-600">{c.is_active ? 'Yes' : 'No'}</td>
                    <td className="py-2">
                      <div className="flex gap-2">
                        <button className={ghostBtn} onClick={() => startEdit(c)}>Edit</button>
                        <button className={ghostBtn} onClick={() => void remove(c.id)}>Delete</button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}

type Weights = { preference: number; distance: number; popularity: number; affinity: number; review: number };

function RecommendationsPanel() {
  const [weights, setWeights] = useState<Weights>({ preference: 30, distance: 20, popularity: 20, affinity: 20, review: 10 });
  const [enabled, setEnabled] = useState(true);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [savedMsg, setSavedMsg] = useState('');

  async function load() {
    setLoading(true);
    try {
      const res = await api.get<{ data: { weights: Weights; enabled: boolean } }>('/admin/experience/recommendation-settings');
      setWeights(res.data.data.weights);
      setEnabled(res.data.data.enabled);
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not load recommendation settings.'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    // Defer the fetch tick so loaders don't setState synchronously in-effect.
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, []);

  async function save() {
    setSaving(true);
    setError('');
    setSavedMsg('');
    try {
      await api.patch('/admin/experience/recommendation-settings', { weights, enabled });
      setSavedMsg('Recommendation settings saved.');
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not save recommendation settings.'));
    } finally {
      setSaving(false);
    }
  }

  if (loading) return <div className={panel}>Loading settings…</div>;
  const rows: [keyof Weights, string][] = [
    ['preference', 'Preference (favorite categories)'],
    ['distance', 'Distance decay'],
    ['popularity', 'Local popularity'],
    ['affinity', 'Interaction affinity'],
    ['review', 'Review quality'],
  ];
  return (
    <div className={panel}>
      <h3 className="text-sm font-bold text-slate-800">Recommendation ranking weights (0–100 each)</h3>
      <p className="text-sm text-slate-500">
        Eligibility always runs before ranking. Sponsored placements are managed separately and never enter organic ranking.
      </p>
      {error && <p className="rounded-lg bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</p>}
      {savedMsg && <p className="rounded-lg bg-emerald-50 px-3 py-2 text-sm text-emerald-700">{savedMsg}</p>}
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        {rows.map(([key, label]) => (
          <label key={key}>
            <span className={labelCls}>{label}</span>
            <input
              className={field}
              type="number"
              min={0}
              max={100}
              value={weights[key]}
              onChange={(e) => setWeights({ ...weights, [key]: Number(e.target.value) || 0 })}
            />
          </label>
        ))}
      </div>
      <label className="flex items-center gap-2 text-sm text-slate-700">
        <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
        Recommendation engine enabled (disabling empties personalized rails; sponsored unaffected)
      </label>
      <button className={primaryBtn} disabled={saving} onClick={() => void save()}>
        {saving ? 'Saving…' : 'Save settings'}
      </button>
    </div>
  );
}

type Sponsored = {
  id: string;
  entity_type: string;
  entity_id: string;
  business_id: string | null;
  starts_at: string;
  ends_at: string;
  is_active: boolean;
  created_by: string;
  approved_by: string | null;
  created_at: string;
};

function SponsoredPanel() {
  const [items, setItems] = useState<Sponsored[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [busyId, setBusyId] = useState('');
  const [form, setForm] = useState({
    entity_type: 'business',
    entity_id: '',
    business_id: '',
    starts_at: '',
    ends_at: '',
  });

  async function load() {
    setLoading(true);
    setError('');
    try {
      const res = await api.get<{ data: Sponsored[] }>('/admin/experience/sponsored');
      setItems(res.data.data ?? []);
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not load sponsored placements.'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    // Defer the fetch tick so loaders don't setState synchronously in-effect.
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, []);

  async function create() {
    setError('');
    try {
      await api.post('/admin/experience/sponsored', {
        entity_type: form.entity_type,
        entity_id: form.entity_id.trim(),
        business_id: form.business_id.trim() === '' ? null : form.business_id.trim(),
        starts_at: new Date(form.starts_at).toISOString(),
        ends_at: new Date(form.ends_at).toISOString(),
      });
      setForm({ entity_type: 'business', entity_id: '', business_id: '', starts_at: '', ends_at: '' });
      await load();
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not create placement.'));
    }
  }

  async function patch(id: string, body: Record<string, unknown>) {
    setBusyId(id);
    setError('');
    try {
      await api.patch(`/admin/experience/sponsored/${id}`, body);
      await load();
    } catch (err) {
      setError(apiErrorMessage(err, 'Action failed.'));
    } finally {
      setBusyId('');
    }
  }

  return (
    <div className="space-y-4">
      <div className={panel}>
        <h3 className="text-sm font-bold text-slate-800">New sponsored placement</h3>
        <p className="text-sm text-slate-500">
          Maker–checker: the creator cannot approve their own placement. A second admin must approve before activation.
        </p>
        {error && <p className="rounded-lg bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</p>}
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label>
            <span className={labelCls}>Entity type</span>
            <select className={field} value={form.entity_type} onChange={(e) => setForm({ ...form, entity_type: e.target.value })}>
              <option value="business">Business</option>
              <option value="product">Product</option>
              <option value="service">Service</option>
            </select>
          </label>
          <label>
            <span className={labelCls}>Entity ID</span>
            <input className={field} value={form.entity_id} onChange={(e) => setForm({ ...form, entity_id: e.target.value })} />
          </label>
          <label>
            <span className={labelCls}>Business ID (optional)</span>
            <input className={field} value={form.business_id} onChange={(e) => setForm({ ...form, business_id: e.target.value })} />
          </label>
          <div className="grid grid-cols-2 gap-3">
            <label>
              <span className={labelCls}>Starts</span>
              <input className={field} type="datetime-local" value={form.starts_at} onChange={(e) => setForm({ ...form, starts_at: e.target.value })} />
            </label>
            <label>
              <span className={labelCls}>Ends</span>
              <input className={field} type="datetime-local" value={form.ends_at} onChange={(e) => setForm({ ...form, ends_at: e.target.value })} />
            </label>
          </div>
        </div>
        <button
          className={primaryBtn}
          disabled={form.entity_id.trim() === '' || form.starts_at === '' || form.ends_at === ''}
          onClick={() => void create()}
        >
          Create draft placement
        </button>
      </div>
      <div className={panel}>
        <h3 className="text-sm font-bold text-slate-800">Placements</h3>
        {loading ? (
          <p className="text-sm text-slate-500">Loading…</p>
        ) : items.length === 0 ? (
          <p className="text-sm text-slate-500">No sponsored placements yet.</p>
        ) : (
          <div className="space-y-2">
            {items.map((p) => (
              <div key={p.id} className="flex flex-wrap items-center gap-3 rounded-xl border border-slate-200 px-3 py-2">
                <div className="min-w-48 flex-1">
                  <p className="text-sm font-semibold text-slate-800">
                    {p.entity_type} · {p.entity_id}
                  </p>
                  <p className="text-xs text-slate-500">
                    {fmtDate(p.starts_at)} → {fmtDate(p.ends_at)}
                  </p>
                </div>
                <span className={`rounded-full px-2 py-0.5 text-[11px] font-bold ${p.is_active ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-100 text-slate-600'}`}>
                  {p.is_active ? 'Active' : 'Inactive'}
                </span>
                <span className={`rounded-full px-2 py-0.5 text-[11px] font-bold ${p.approved_by ? 'bg-teal-50 text-teal-800' : 'bg-amber-100 text-amber-800'}`}>
                  {p.approved_by ? 'Approved' : 'Pending approval'}
                </span>
                {!p.approved_by && (
                  <button className={ghostBtn} disabled={busyId === p.id} onClick={() => void patch(p.id, { approve: true })}>
                    Approve
                  </button>
                )}
                {p.approved_by && (
                  <button
                    className={ghostBtn}
                    disabled={busyId === p.id}
                    onClick={() => void patch(p.id, { is_active: !p.is_active })}
                  >
                    {p.is_active ? 'Deactivate' : 'Activate'}
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

type SearchAlias = {
  id: string;
  term: string;
  locale: string;
  canonical: string;
  weight: number;
  is_active: boolean;
};

function AliasesPanel() {
  const [items, setItems] = useState<SearchAlias[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [form, setForm] = useState({ term: '', locale: 'en', canonical: '', weight: '100' });

  async function load() {
    setLoading(true);
    setError('');
    try {
      const res = await api.get<{ data: SearchAlias[] }>('/admin/search/aliases');
      setItems(res.data.data ?? []);
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not load search aliases.'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    // Defer the fetch tick so loaders don't setState synchronously in-effect.
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, []);

  async function create() {
    setError('');
    try {
      await api.post('/admin/search/aliases', {
        term: form.term.trim(),
        locale: form.locale,
        canonical: form.canonical.trim(),
        weight: Number(form.weight) || 100,
        is_active: true,
      });
      setForm({ term: '', locale: 'en', canonical: '', weight: '100' });
      await load();
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not create alias.'));
    }
  }

  async function toggle(item: SearchAlias) {
    setError('');
    try {
      await api.patch(`/admin/search/aliases/${item.id}`, { is_active: !item.is_active });
      await load();
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not update alias.'));
    }
  }

  return (
    <div className="space-y-4">
      <div className={panel}>
        <h3 className="text-sm font-bold text-slate-800">New search alias</h3>
        <p className="text-sm text-slate-500">English, Odia and Romanized terms expand searches to a canonical term.</p>
        {error && <p className="rounded-lg bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</p>}
        <div className="grid grid-cols-1 gap-3 md:grid-cols-4">
          <label>
            <span className={labelCls}>Term (as typed)</span>
            <input className={field} value={form.term} onChange={(e) => setForm({ ...form, term: e.target.value })} placeholder="daktar" />
          </label>
          <label>
            <span className={labelCls}>Locale</span>
            <select className={field} value={form.locale} onChange={(e) => setForm({ ...form, locale: e.target.value })}>
              <option value="en">English</option>
              <option value="or">Odia</option>
              <option value="romanized">Romanized Odia</option>
            </select>
          </label>
          <label>
            <span className={labelCls}>Canonical term</span>
            <input className={field} value={form.canonical} onChange={(e) => setForm({ ...form, canonical: e.target.value })} placeholder="doctor" />
          </label>
          <label>
            <span className={labelCls}>Weight</span>
            <input className={field} type="number" value={form.weight} onChange={(e) => setForm({ ...form, weight: e.target.value })} />
          </label>
        </div>
        <button className={primaryBtn} disabled={form.term.trim() === '' || form.canonical.trim() === ''} onClick={() => void create()}>
          Create alias
        </button>
      </div>
      <div className={panel}>
        <h3 className="text-sm font-bold text-slate-800">Aliases</h3>
        {loading ? (
          <p className="text-sm text-slate-500">Loading…</p>
        ) : items.length === 0 ? (
          <p className="text-sm text-slate-500">No aliases yet.</p>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-slate-200 text-left text-xs uppercase text-slate-500">
                <th className="py-2 pr-3">Term</th>
                <th className="py-2 pr-3">Locale</th>
                <th className="py-2 pr-3">Canonical</th>
                <th className="py-2 pr-3">Weight</th>
                <th className="py-2 pr-3">Active</th>
                <th className="py-2">Action</th>
              </tr>
            </thead>
            <tbody>
              {items.map((a) => (
                <tr key={a.id} className="border-b border-slate-100">
                  <td className="py-2 pr-3 font-semibold text-slate-800">{a.term}</td>
                  <td className="py-2 pr-3 text-slate-600">{a.locale}</td>
                  <td className="py-2 pr-3 text-slate-600">{a.canonical}</td>
                  <td className="py-2 pr-3 text-slate-600">{a.weight}</td>
                  <td className="py-2 pr-3 text-slate-600">{a.is_active ? 'Yes' : 'No'}</td>
                  <td className="py-2">
                    <button className={ghostBtn} onClick={() => void toggle(a)}>
                      {a.is_active ? 'Deactivate' : 'Activate'}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

type AnalyticsData = {
  days: number;
  series: { date: string; counts: Record<string, number>; total: number }[];
  totals_by_type: Record<string, number>;
  top_search_terms: { term: string; count: number }[];
};

function AnalyticsPanel() {
  const [days, setDays] = useState(7);
  const [data, setData] = useState<AnalyticsData | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  async function load(nextDays: number) {
    setLoading(true);
    setError('');
    try {
      const res = await api.get<{ data: AnalyticsData }>('/admin/experience/analytics', {
        params: { days: nextDays },
      });
      setData(res.data.data);
    } catch (err) {
      setError(apiErrorMessage(err, 'Could not load analytics.'));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    const t = setTimeout(() => void load(7), 0);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const maxTotal = data?.series.reduce((m, p) => Math.max(m, p.total), 0) ?? 0;

  return (
    <div className={panel}>
      <div className="flex flex-wrap items-center gap-3">
        <h3 className="text-sm font-bold text-slate-800">Engagement analytics (aggregate only)</h3>
        <span className="flex-1" />
        <label className="text-xs font-semibold text-slate-600">
          Window{' '}
          <select
            className="ml-1 rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-sm"
            value={days}
            onChange={(e) => {
              const next = Number(e.target.value);
              setDays(next);
              void load(next);
            }}
          >
            <option value={7}>7 days</option>
            <option value={14}>14 days</option>
            <option value={30}>30 days</option>
          </select>
        </label>
      </div>
      {error && <p className="rounded-lg bg-rose-50 px-3 py-2 text-sm text-rose-700">{error}</p>}
      {loading ? (
        <p className="text-sm text-slate-500">Loading analytics…</p>
      ) : !data ? (
        <p className="text-sm text-slate-500">No data.</p>
      ) : (
        <>
          <div>
            <h4 className="mb-2 text-xs font-bold uppercase tracking-wide text-slate-500">Daily events</h4>
            {data.series.length === 0 ? (
              <p className="text-sm text-slate-500">No events in this window.</p>
            ) : (
              <div className="flex items-end gap-1.5 overflow-x-auto pb-1">
                {data.series.map((p) => (
                  <div key={p.date} className="flex min-w-8 flex-col items-center gap-1">
                    <span className="text-[10px] font-semibold text-slate-600">{p.total}</span>
                    <div
                      className="w-6 rounded-t bg-[#0F766E]"
                      style={{ height: `${maxTotal > 0 ? Math.max(6, Math.round((p.total / maxTotal) * 96)) : 6}px` }}
                      title={`${p.date}: ${p.total}`}
                    />
                    <span className="text-[9px] text-slate-400">{p.date.slice(5)}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <h4 className="mb-2 text-xs font-bold uppercase tracking-wide text-slate-500">Totals by type</h4>
              {Object.keys(data.totals_by_type).length === 0 ? (
                <p className="text-sm text-slate-500">—</p>
              ) : (
                <table className="w-full text-sm">
                  <tbody>
                    {Object.entries(data.totals_by_type).map(([type, count]) => (
                      <tr key={type} className="border-t border-slate-100">
                        <td className="py-1.5 text-slate-700">{type}</td>
                        <td className="py-1.5 text-right font-semibold text-slate-900">{count}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
            <div>
              <h4 className="mb-2 text-xs font-bold uppercase tracking-wide text-slate-500">Top search terms</h4>
              {data.top_search_terms.length === 0 ? (
                <p className="text-sm text-slate-500">—</p>
              ) : (
                <table className="w-full text-sm">
                  <tbody>
                    {data.top_search_terms.map((t) => (
                      <tr key={t.term} className="border-t border-slate-100">
                        <td className="py-1.5 text-slate-700">{t.term}</td>
                        <td className="py-1.5 text-right font-semibold text-slate-900">{t.count}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
}
