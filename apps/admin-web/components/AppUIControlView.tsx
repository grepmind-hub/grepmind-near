'use client';

import { useEffect, useState } from 'react';
import { ArrowDown, ArrowUp, Plus } from 'lucide-react';
import { api, getAdminMerchantProducts, getAllBusinesses, getOffers, getServiceLocations, type Business, type Offer, type ServiceLocation } from '@/lib/api';
import { Button } from '@/components/ui/button';

const sectionNames: Record<string, string> = {
  slides: 'Home slides', doctors: 'Doctors near you', offers: 'Offers near you',
  new: 'New near you', open: 'Open now', services: 'Services near you',
};
const categoryNames: Record<string, string> = {
  food: 'Food', grocery: 'Grocery', medicines: 'Medicines', doctors: 'Doctors',
  cab_auto: 'Cab & Auto', services: 'Services', electronics: 'Electronics', shops: 'Shops',
  fashion: 'Fashion', hotels_stays: 'Hotels & Stays', fitness_wellness: 'Fitness & Wellness',
  beauty_salon: 'Beauty & Salon', automobile: 'Automobile', education: 'Education',
  home_furniture: 'Home & Furniture', events_catering: 'Events & Catering',
  agriculture: 'Agriculture', construction: 'Construction',
};
const field = 'w-full rounded-lg border border-slate-300 bg-white px-3 py-2';
const panel = 'space-y-4 rounded-2xl border border-slate-200 bg-white p-4';
type Section = { key: string; visible: boolean; limit: number; hide_empty: boolean };
type Category = { key: string; label: string };
type Slide = {
  id: string; image_url: string; alt: string; size: 'compact' | 'standard';
  fit: 'cover' | 'contain'; placement: 'home' | 'below_categories'; starts_at: string;
  ends_at: string; locality_ids: string[]; target_kind: string; target_id: string;
  paused: boolean; sponsored: boolean;
};
type Config = {
  sections: Section[]; categories: Category[]; slides: Slide[];
  autoplay_seconds: number;
};
type ConfigRecord = { revision: number; draft: Config; published: Config | null; previous: Config | null };
type Action = 'save' | 'publish' | 'restore';

function istInput(iso: string) {
  if (!iso) return '';
  return new Date(Date.parse(iso) + 330 * 60_000).toISOString().slice(0, 16);
}

function move<T>(rows: T[], index: number, delta: number) {
  const reordered = [...rows];
  const other = index + delta;
  if (other >= 0 && other < rows.length) {
    [reordered[index], reordered[other]] = [reordered[other], reordered[index]];
  }
  return reordered;
}

function OrderButtons({ index, count, onMove }: {
  index: number; count: number; onMove: (delta: number) => void;
}) {
  return <div className="flex gap-1">
    <Button size="sm" variant="outline" aria-label="Move up" disabled={index === 0} onClick={() => onMove(-1)}><ArrowUp size={16} /></Button>
    <Button size="sm" variant="outline" aria-label="Move down" disabled={index === count - 1} onClick={() => onMove(1)}><ArrowDown size={16} /></Button>
  </div>;
}

export function AppUIControlView() {
  const [record, setRecord] = useState<ConfigRecord | null>(null);
  const [config, setConfig] = useState<Config | null>(null);
  const [areas, setAreas] = useState<ServiceLocation[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [category, setCategory] = useState('');
  const [previewArea, setPreviewArea] = useState('');
  const [previewDark, setPreviewDark] = useState(false);
  const [previewWide, setPreviewWide] = useState(false);
  const [previewTime, setPreviewTime] = useState(() => istInput(new Date().toISOString()));

  async function load() {
    setBusy(true);
    setError('');
    try {
      const [response, localities] = await Promise.all([
        api.get<{ data: ConfigRecord }>('/admin/app-ui/home'),
        getServiceLocations(),
      ]);
      setRecord(response.data.data);
      setConfig(response.data.data.draft);
      setAreas(localities.filter((area) => area.is_active && area.merchant_discovery_enabled));
    } catch {
      setError('Unable to load Home settings. Try again.');
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    let mounted = true;
    queueMicrotask(() => { if (mounted) void load(); });
    return () => { mounted = false; };
  }, []);

  function updateSlide(id: string, patch: Partial<Slide>) {
    setConfig((current) => current && ({
      ...current, slides: current.slides.map((slide) => slide.id === id ? { ...slide, ...patch } : slide),
    }));
  }

  async function upload(id: string, file: File) {
    setBusy(true);
    setError('');
    const form = new FormData();
    form.append('file', file);
    try {
      const result = await api.post<{ data: { url: string } }>('/admin/app-ui/home/banner-images', form, {
        headers: { 'Content-Type': 'multipart/form-data' },
      });
      updateSlide(id, { image_url: result.data.data.url });
    } catch {
      setError('Upload failed. Choose a JPEG, PNG, or WebP smaller than 10 MB.');
    } finally {
      setBusy(false);
    }
  }

  async function submit(action: Action) {
    if (!record || !config) return;
    setBusy(true);
    setMessage('');
    setError('');
    try {
      const response = await api.put<{ data: ConfigRecord }>('/admin/app-ui/home', {
        revision: record.revision, config, action,
      });
      setRecord(response.data.data);
      setConfig(response.data.data.draft);
      setMessage({ save: 'Draft saved.', publish: 'Home configuration published.', restore: 'Previous Home configuration restored.' }[action]);
    } catch (failure) {
      const errorResponse = failure as { response?: { data?: { error?: { message?: string } }; status?: number } };
      setError(errorResponse.response?.data?.error?.message ?? 'Unable to apply Home settings.');
    } finally {
      setBusy(false);
    }
  }

  if (!config || !record) return <section className={panel}>
    <h1 className="text-xl font-semibold">App UI Control</h1>
    {error ? <><p role="alert">{error}</p><Button onClick={() => void load()}>Retry</Button></> : <p>Loading Home settings…</p>}
  </section>;

  const time = Date.parse(`${previewTime}:00+05:30`);
  const previewSlides = config.slides.filter((slide) =>
    !slide.paused && slide.image_url && Date.parse(slide.starts_at) <= time &&
    time < Date.parse(slide.ends_at) && (!slide.locality_ids.length || slide.locality_ids.includes(previewArea)),
  );
  const unused = Object.keys(categoryNames).filter((key) => !config.categories.some((item) => item.key === key));

  return <div className="space-y-4 text-sm">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 className="text-xl font-semibold">App UI Control</h1>
        <p className="text-slate-600">Customer Home · Revision {record.revision}</p>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" disabled={busy} onClick={() => void submit('save')}>Save draft</Button>
        <Button disabled={busy} onClick={() => void submit('publish')}>Publish Home</Button>
        <Button variant="outline" disabled={busy || !record.previous} onClick={() => void submit('restore')}>Restore previous</Button>
      </div>
    </div>
    {message && <p role="status">{message}</p>}
    {error && <div className="flex items-center gap-3"><p role="alert" className="text-red-700">{error}</p><Button variant="outline" size="sm" onClick={() => void load()}>Reload</Button></div>}
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(320px,420px)]">
      <fieldset disabled={busy} className="min-w-0 space-y-4">
        <section className={panel}>
          <h2 className="font-semibold">Home sections</h2>
          {config.sections.map((section, index) => <div className="flex flex-wrap items-center gap-3" key={section.key}>
            <OrderButtons index={index} count={config.sections.length} onMove={(delta) => setConfig({ ...config, sections: move(config.sections, index, delta) })} />
            <label className="min-w-32"><input type="checkbox" checked={section.visible}
              onChange={(event) => setConfig({ ...config, sections: config.sections.map((item) => item.key === section.key ? { ...item, visible: event.target.checked } : item) })} /> {sectionNames[section.key]}</label>
            {section.key !== 'doctors' && <label>Max cards <input className="w-16 rounded border px-2 py-1" type="number" min={1} max={20} value={section.limit}
              onChange={(event) => setConfig({ ...config, sections: config.sections.map((item) => item.key === section.key ? { ...item, limit: Number(event.target.value) } : item) })} /></label>}
            {!['slides', 'doctors'].includes(section.key) && <label><input type="checkbox" checked={section.hide_empty}
              onChange={(event) => setConfig({ ...config, sections: config.sections.map((item) => item.key === section.key ? { ...item, hide_empty: event.target.checked } : item) })} /> Hide when empty</label>}
          </div>)}
        </section>
        <section className={panel}>
          <h2 className="font-semibold">Category shortcuts</h2>
          {config.categories.map((item, index) => <div key={item.key} className="flex items-center gap-2">
            <OrderButtons index={index} count={config.categories.length} onMove={(delta) => setConfig({ ...config, categories: move(config.categories, index, delta) })} />
            <input className={field} aria-label={`${categoryNames[item.key]} label`} maxLength={24} placeholder={categoryNames[item.key]} value={item.label}
              onChange={(event) => setConfig({ ...config, categories: config.categories.map((entry) => entry.key === item.key ? { ...entry, label: event.target.value } : entry) })} />
            <Button variant="outline" onClick={() => setConfig({ ...config, categories: config.categories.filter((entry) => entry.key !== item.key) })}>Remove</Button>
          </div>)}
          {unused.length > 0 && <div className="flex gap-2">
            <select className={field} aria-label="Category to add" value={category} onChange={(event) => setCategory(event.target.value)}>
              <option value="">Choose category</option>{unused.map((key) => <option key={key} value={key}>{categoryNames[key]}</option>)}
            </select>
            <Button disabled={!unused.includes(category)} onClick={() => { setConfig({ ...config, categories: [...config.categories, { key: category, label: '' }] }); setCategory(''); }}>Add</Button>
          </div>}
        </section>
        <section className={panel}>
          <div className="flex items-center justify-between">
            <h2 className="font-semibold">Home slides</h2>
            <Button variant="outline" disabled={config.slides.length >= 20} onClick={() => setConfig({
              ...config, slides: [...config.slides, {
                id: crypto.randomUUID(), image_url: '', alt: '', size: 'standard', fit: 'cover',
                placement: 'home', starts_at: new Date().toISOString(), ends_at: '',
                locality_ids: [], target_kind: 'none', target_id: '', paused: false, sponsored: false,
              }],
            })}><Plus size={16} /> Add slide</Button>
          </div>
          <label className="block">Slide playback
            <select className={field} value={config.autoplay_seconds} onChange={(event) => setConfig({ ...config, autoplay_seconds: Number(event.target.value) })}>
              <option value={0}>Swipe only</option>
              {Array.from({ length: 27 }, (_, index) => index + 4).map((seconds) => <option key={seconds} value={seconds}>{seconds} seconds per slide</option>)}
            </select>
          </label>
          {config.slides.map((slide, index) => <section key={slide.id} className={panel}>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="font-medium">{slide.alt || 'New slide'}</h3>
              <OrderButtons index={index} count={config.slides.length} onMove={(delta) => setConfig({ ...config, slides: move(config.slides, index, delta) })} />
              <Button variant="outline" onClick={() => setConfig({ ...config, slides: config.slides.filter((item) => item.id !== slide.id) })}>Remove</Button>
            </div>
            <label className="block">Banner image <input type="file" className={field} accept="image/jpeg,image/png,image/webp" onChange={(event) => {
              const file = event.target.files?.[0];
              if (file) void upload(slide.id, file);
            }} /></label>
            {slide.image_url && <p className="text-slate-600">Image uploaded</p>}
            <label className="block">Image description <input className={field} maxLength={160} value={slide.alt} onChange={(event) => updateSlide(slide.id, { alt: event.target.value })} /></label>
            <div className="grid gap-2 sm:grid-cols-2">
              <label>Size <select className={field} aria-label="Size" value={slide.size} onChange={(event) => updateSlide(slide.id, { size: event.target.value as Slide['size'] })}><option value="compact">Compact · 3:1</option><option value="standard">Standard · 2:1</option></select></label>
              <label>Image crop <select className={field} value={slide.fit} onChange={(event) => updateSlide(slide.id, { fit: event.target.value as Slide['fit'] })}><option value="cover">Fill and crop</option><option value="contain">Show whole image</option></select></label>
              <label>Starts (IST) <input className={field} type="datetime-local" value={istInput(slide.starts_at)} onChange={(event) => updateSlide(slide.id, { starts_at: event.target.value && `${event.target.value}:00+05:30` })} /></label>
              <label>Ends (IST) <input className={field} type="datetime-local" value={istInput(slide.ends_at)} onChange={(event) => updateSlide(slide.id, { ends_at: event.target.value && `${event.target.value}:00+05:30` })} /></label>
              <label>Placement <select className={field} value={slide.placement} onChange={(event) => updateSlide(slide.id, { placement: event.target.value as Slide['placement'] })}><option value="home">Home slides section</option><option value="below_categories">Always below category row</option></select></label>
              <label>Tap action <select className={field} value={slide.target_kind} onChange={(event) => updateSlide(slide.id, { target_kind: event.target.value, target_id: '' })}>
                <option value="none">Display only</option><option value="category">Category</option><option value="merchant">Merchant</option><option value="product">Product</option><option value="offer">Offer</option><option value="doctors">Doctors directory</option>
              </select></label>
              {slide.target_kind === 'category' && <label>Destination category <select className={field} value={slide.target_id} onChange={(event) => updateSlide(slide.id, { target_id: event.target.value })}><option value="">Choose</option>{Object.entries(categoryNames).map(([key, label]) => <option key={key} value={key}>{label}</option>)}</select></label>}
              {['merchant', 'product', 'offer'].includes(slide.target_kind) && <DestinationPicker
                key={slide.target_kind} kind={slide.target_kind} id={slide.target_id}
                onSelect={(id) => updateSlide(slide.id, { target_id: id })}
              />}
            </div>
            <label className="block">Service areas (empty means all)
              <select multiple className={field} aria-label="Service areas (empty means all)" value={slide.locality_ids} onChange={(event) => updateSlide(slide.id, { locality_ids: Array.from(event.target.selectedOptions, (option) => option.value) })}>
                {areas.map((area) => <option key={area.id} value={area.id}>{area.name}, {area.district_name}</option>)}
              </select>
            </label>
            <div className="flex flex-wrap gap-4">
              <label><input type="checkbox" checked={slide.paused} onChange={(event) => updateSlide(slide.id, { paused: event.target.checked })} /> Paused when published</label>
              <label><input type="checkbox" checked={slide.sponsored} onChange={(event) => updateSlide(slide.id, { sponsored: event.target.checked })} /> Sponsored</label>
            </div>
          </section>)}
        </section>
      </fieldset>
      <aside className={panel + ' h-fit xl:sticky xl:top-4'}>
        <h2 className="font-semibold">Draft preview</h2>
        <label className="block">Service area <select className={field} aria-label="Service area" value={previewArea} onChange={(event) => setPreviewArea(event.target.value)}><option value="">All-area slides</option>{areas.map((area) => <option key={area.id} value={area.id}>{area.name}</option>)}</select></label>
        <label className="block">Preview time (IST) <input className={field} type="datetime-local" value={previewTime} onChange={(event) => setPreviewTime(event.target.value)} /></label>
        <div className="flex gap-4">
          <label><input type="checkbox" checked={previewDark} onChange={(event) => setPreviewDark(event.target.checked)} /> Dark mode</label>
          <label><input type="checkbox" checked={previewWide} onChange={(event) => setPreviewWide(event.target.checked)} /> Wide phone</label>
        </div>
        <div className={`mx-auto space-y-3 rounded-2xl p-3 ${previewWide ? 'w-full' : 'max-w-[300px]'} ${previewDark ? 'bg-slate-900 text-white' : 'bg-slate-100 text-slate-900'}`}>
          <div className="font-medium">Location and search</div>
          <div className="flex gap-2 overflow-auto whitespace-nowrap">{config.categories.map((item) => <span key={item.key}>{item.label || categoryNames[item.key]}</span>)}</div>
          {config.sections.find((section) => section.key === 'slides')?.visible && <BannerPreview slides={previewSlides.filter((slide) => slide.placement === 'below_categories')} />}
          {config.sections.filter((section) => section.visible).map((section) => section.key === 'slides'
            ? <BannerPreview key={section.key} slides={previewSlides.filter((slide) => slide.placement === 'home').slice(0, section.limit)} />
            : <div className="rounded-lg border border-slate-400 p-2" key={section.key}>{sectionNames[section.key]}</div>)}
        </div>
      </aside>
    </div>
  </div>;
}

function BannerPreview({ slides }: { slides: Slide[] }) {
  return <div className="space-y-2">
    {slides.map((slide) => <div key={slide.id} className="relative overflow-hidden rounded-xl">
      {/* Preview intentionally displays the uploaded image with the selected crop. */}
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src={slide.image_url} alt={slide.alt} className="w-full" style={{ aspectRatio: slide.size === 'compact' ? '3 / 1' : '2 / 1', objectFit: slide.fit }} />
      {slide.sponsored && <span className="absolute bottom-2 right-2 rounded bg-slate-900 px-2 text-xs text-white">Sponsored</span>}
    </div>)}
  </div>;
}

function DestinationPicker({ id, kind, onSelect }: {
  id: string; kind: string; onSelect: (id: string) => void;
}) {
  const [businesses, setBusinesses] = useState<Business[]>([]);
  const [offers, setOffers] = useState<Offer[]>([]);
  const [shop, setShop] = useState('');
  const [options, setOptions] = useState<{ merchant: string; offset: number; more: boolean; items: { id: string; name: string }[] }>();
  const [productsLoading, setProductsLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    const load = kind === 'offer'
      ? getOffers('published').then((rows) => { if (active) setOffers(rows); })
      : getAllBusinesses('approved').then((rows) => { if (active) setBusinesses(rows); });
    void load.catch(() => { if (active) setError('Unable to load destination choices.'); });
    return () => { active = false; };
  }, [kind]);

  async function loadCatalog(merchant: string, append: boolean) {
    const offset = append ? options?.offset ?? 0 : 0;
    setProductsLoading(true);
    setError('');
    try {
      const page = await getAdminMerchantProducts(merchant, offset, new AbortController().signal);
      const items = page.data.filter((product) => product.is_published);
      setOptions({
        merchant, offset: offset + page.data.length,
        items: append ? [...(options?.items ?? []), ...items] : items,
        more: page.meta.has_more === true,
      });
    } catch {
      setError('Unable to load this merchant’s catalog.');
    } finally {
      setProductsLoading(false);
    }
  }

  const products = options?.merchant === shop ? options : undefined;
  const destinations = kind === 'offer'
    ? offers.map((offer) => ({ id: offer.id, name: `${offer.title} · ${offer.business_name}` }))
    : kind === 'merchant' ? businesses : products?.items ?? [];
  return <div className="space-y-2 sm:col-span-2">
    {kind === 'product' && <label className="block">Product merchant
      <select className={field} value={shop} disabled={productsLoading} onChange={(event) => {
        const merchant = event.target.value;
        setShop(merchant);
        onSelect('');
        if (merchant) void loadCatalog(merchant, false);
      }}>
        <option value="">Choose merchant</option>
        {businesses.map((business) => <option value={business.id} key={business.id}>{business.name}</option>)}
      </select>
    </label>}
    <label className="block">Destination {kind}
      <select className={field} disabled={productsLoading} value={id} onChange={(event) => onSelect(event.target.value)}>
        <option value="">Choose {kind}</option>
        {id && !destinations.some((destination) => destination.id === id) && <option value={id}>Current selection</option>}
        {destinations.map((destination) => <option value={destination.id} key={destination.id}>{destination.name}</option>)}
      </select>
    </label>
    {products?.more && <Button variant="outline" size="sm" disabled={productsLoading} onClick={() => void loadCatalog(shop, true)}>More products</Button>}
    {error && <p role="alert" className="text-red-700">{error}</p>}
  </div>;
}
