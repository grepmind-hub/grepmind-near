'use client';

import { isAxiosError } from 'axios';
import Image from 'next/image';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import {
  api, createAdminMerchantProduct, getAdminMerchantProducts, updateAdminMerchantProduct, uploadMerchantProductImage,
  type AdminMerchantProduct, type MerchantStockStatus, type NewMerchantProduct, type MerchantProductPack, type MerchantDietaryType,
} from '@/lib/api';

const stockLabels: Record<MerchantStockStatus, string> = {
  unknown: 'Unknown', in_stock: 'In stock', out_of_stock: 'Out of stock', limited: 'Limited',
};
const dietaryLabels: Record<MerchantDietaryType | '', string> = {
  '': 'Not specified', veg: 'Vegetarian', non_veg: 'Non-vegetarian', egg: 'Contains egg', vegan: 'Vegan',
};

const input = 'mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm';
const secondary = 'rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold disabled:opacity-50';

export function MerchantProductCatalog({ businessId, category, onCatalogSaved }: { businessId: string; category?: string; onCatalogSaved: () => void }) {
  const allowPacks = ['grocery', 'supermarket', 'kirana'].includes(category ?? '');
  const isFood = ['food', 'restaurant', 'cafe', 'bakery'].includes(category ?? '');
  const [offset, setOffset] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [page, setPage] = useState<Awaited<ReturnType<typeof getAdminMerchantProducts>>>();
  const [loadError, setLoadError] = useState('');
  const [editing, setEditing] = useState<AdminMerchantProduct>();
  const [adding, setAdding] = useState(false);
  const [savedMessage, setSavedMessage] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    getAdminMerchantProducts(businessId, offset, controller.signal).then((result) => {
      if (!controller.signal.aborted) setPage(result);
    }).catch((error: unknown) => {
      if (controller.signal.aborted) return;
      setLoadError(isAxiosError(error) && error.response?.status === 403
        ? 'You do not have access to this catalog.' : 'Could not load the product catalog.');
    });
    return () => controller.abort();
  }, [businessId, offset, refresh]);

  function loadPage(nextOffset: number) {
    setEditing(undefined);
    setAdding(false);
    setPage(undefined);
    setLoadError('');
    setSavedMessage('');
    if (nextOffset === offset) setRefresh((value) => value + 1);
    else setOffset(nextOffset);
  }

  function onSaved(product: AdminMerchantProduct) {
    if (adding) {
      loadPage(0);
      setSavedMessage(`Added ${product.name}.`);
      onCatalogSaved();
      return;
    }
    setPage((current) => current && {
      ...current, data: current.data.map((item) => item.id === product.id ? product : item),
    });
    setEditing(undefined);
    setSavedMessage(`Saved ${product.name}.`);
    onCatalogSaved();
  }

  const pageSize = typeof page?.meta.limit === 'number' ? page.meta.limit : 50;
  return <section className="space-y-4 px-5 py-5 sm:px-8" aria-label="Merchant product catalog">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h3 className="text-lg font-bold">Product Catalog</h3>
      <button type="button" disabled={!page || adding || !!editing}
        onClick={() => { setSavedMessage(''); setAdding(true); }}
        className="rounded-lg bg-teal-800 px-4 py-2 text-sm font-semibold text-white disabled:opacity-50">Add product</button>
    </div>
    {savedMessage && <p role="status" className="rounded-lg bg-teal-50 px-3 py-2 text-sm text-teal-900">{savedMessage}</p>}
    {(adding || editing) && <ProductEditor allowPacks={allowPacks} isFood={isFood} key={editing?.id ?? 'new'} businessId={businessId} product={editing} onSaved={onSaved}
      onCancel={() => { setAdding(false); setEditing(undefined); }} onReload={() => loadPage(offset)} />}
    {loadError && <div role="alert" className="flex items-center gap-3 text-sm text-rose-800">
      {loadError}<button type="button" onClick={() => loadPage(offset)} className={secondary}>Retry</button>
    </div>}
    {!page && !loadError && <p role="status" className="text-sm text-slate-600">Loading products…</p>}
    {page && page.data.length === 0 && <p className="rounded-xl border border-slate-200 bg-white p-4 text-sm text-slate-600">
      {offset === 0 ? 'This merchant has no products.' : 'There are no products on this page.'}
    </p>}
    {!!page?.data.length && <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white">
      <table aria-label="Merchant products" className="w-full text-left text-sm">
        <thead className="bg-slate-100 text-slate-700"><tr>
          <th scope="col" className="p-3">Product</th>
          <th scope="col" className="p-3">Price</th>
          <th scope="col" className="p-3">Stock</th>
          <th scope="col" className="p-3">Visibility</th>
          <th scope="col" className="p-3">Action</th>
        </tr></thead>
        <tbody className="divide-y divide-slate-200">{page.data.map((product) => <tr key={product.id}>
          <th scope="row" className="p-3 font-medium">
            {product.name}
            {product.product_code && <span className="block text-xs text-slate-600">{product.product_code}</span>}
            {isFood && <span className="block text-xs text-slate-600">{dietaryLabels[product.dietary_type ?? '']}</span>}
          </th>
          <td className="whitespace-nowrap p-3">{product.price === null ? '—' : new Intl.NumberFormat('en-IN', {
            style: 'currency', currency: product.currency,
          }).format(product.price)}</td>
          <td className="p-3">{stockLabels[product.stock_status]}{product.inventory_mode === 'finite' && ` · ${product.available_quantity}`}</td>
          <td className="p-3">{product.is_published ? 'Published' : 'Hidden'}</td>
          <td className="p-3"><button type="button" disabled={adding || !!editing} aria-label={`Edit ${product.name}`}
            onClick={() => { setSavedMessage(''); setEditing(product); }} className={secondary}>Edit</button></td>
        </tr>)}</tbody>
      </table>
    </div>}
    {page && (offset > 0 || page.meta.has_more === true) && <div className="flex justify-end gap-2">
      <button type="button" disabled={offset === 0 || adding || !!editing} onClick={() => loadPage(Math.max(0, offset - pageSize))} className={secondary}>Previous</button>
      <button type="button" disabled={page.meta.has_more !== true || adding || !!editing} onClick={() => loadPage(offset + pageSize)} className={secondary}>Next</button>
    </div>}
  </section>;
}

function ProductEditor({ businessId, allowPacks, isFood, product, onSaved, onCancel, onReload }: {
  allowPacks: boolean;
  isFood: boolean;
  businessId: string;
  product?: AdminMerchantProduct;
  onSaved: (product: AdminMerchantProduct) => void;
  onCancel: () => void;
  onReload: () => void;
}) {
  const [saving, setSaving] = useState(false);
  const [packs, setPacks] = useState(() => (product?.packs ?? []).map((pack) => ({ ...pack, editorId: pack.id ?? crypto.randomUUID() })));
  const [packsChanged, setPacksChanged] = useState(false);

  function changePack(index: number, update: Partial<MerchantProductPack>) {
    setPacksChanged(true);
    setPacks((current) => current.map((pack, position) => position === index ? { ...pack, ...update } : pack));
  }
  const [error, setError] = useState('');
  const [reloadRequired, setReloadRequired] = useState(false);
  const [retryCreation, setRetryCreation] = useState(false);
  const [inventoryMode, setInventoryMode] = useState(product?.inventory_mode ?? 'untracked');
  const creation = useRef<{ key: string; data: NewMerchantProduct } | undefined>(undefined);
  const [photo, setPhoto] = useState<{ file: File; preview: string }>();
  const [photoError, setPhotoError] = useState('');
  const uploadedPhoto = useRef<{ file: File; url: string } | undefined>(undefined);
  const tracked = inventoryMode === 'finite';
  const title = product ? `Edit ${product.name}` : 'Add product';

  useEffect(() => {
    return () => { if (photo) URL.revokeObjectURL(photo.preview); };
  }, [photo]);

  function selectPhoto(file?: File) {
    setPhotoError('');
    setPhoto(undefined);
    uploadedPhoto.current = undefined;
    if (!file) return;
    if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) || !file.size || file.size >= 10 * 1024 * 1024) {
      setPhotoError('Choose a JPEG, PNG, or WebP image under 10 MB.');
      return;
    }
    setPhoto({ file, preview: URL.createObjectURL(file) });
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (saving || reloadRequired) return;
    const form = new FormData(event.currentTarget);
    const name = String(form.get('name')).trim();
    const description = String(form.get('description'));
    const price = form.get('price') === '' ? undefined : Number(form.get('price'));
    const mrpRaw = form.get('mrp');
    const mrp = mrpRaw === '' || mrpRaw === null ? null : Number(mrpRaw);
    const unitLabel = String(form.get('unit_label') ?? '').trim();
    const hsnSac = String(form.get('hsn_sac_code') ?? '').trim();
    const gstBpsRaw = form.get('gst_rate_bps');
    const gstBps = gstBpsRaw === '' || gstBpsRaw === null ? null : Number(gstBpsRaw);
    const isTaxInclusive = form.get('is_tax_inclusive') === 'on';
    const stock = form.get('stock') as MerchantStockStatus;
    const quantity = Number(form.get('quantity'));
    const published = form.get('published') === 'on';
    const dietary = isFood ? form.get('dietary_type') as MerchantDietaryType | '' : undefined;
    const packPayload = packsChanged ? packs.map((pack) => ({
      id: pack.id, updated_at: pack.updated_at, unit_label: pack.unit_label.trim(), price: pack.price,
      mrp: pack.mrp, available_quantity: pack.available_quantity, stock_status: pack.stock_status,
    })) : undefined;
    if (packPayload && (new Set(packPayload.map((pack) => pack.unit_label.toLowerCase())).size !== packPayload.length ||
        packPayload.some((pack) => !pack.unit_label || pack.price <= 0 || (pack.mrp != null && pack.mrp < pack.price)))) {
      setError('Use unique pack sizes and a selling price no greater than the regular price.');
      return;
    }
    setSaving(true);
    setError('');
    try {
      if (!product) {
        if (!retryCreation || !creation.current) {
          if (photo && uploadedPhoto.current?.file !== photo.file) {
            try {
              uploadedPhoto.current = { file: photo.file, url: await uploadMerchantProductImage(businessId, photo.file) };
            } catch (failure) {
              const message = isAxiosError(failure) ? failure.response?.data?.error?.message : undefined;
              setError(typeof message === 'string' ? message : 'The image upload did not complete. Try uploading it again.');
              return;
            }
          }
          creation.current = {
            key: creation.current?.key ?? crypto.randomUUID(),
            data: {
              name, description, price, mrp, ...(unitLabel && { unit_label: unitLabel }), ...(gstBps != null && { gst_rate_bps: gstBps }),
              inventory_mode: inventoryMode, is_published: published,
              image_url: photo ? uploadedPhoto.current?.url : undefined,
              packs: packPayload,
              ...(dietary && { dietary_type: dietary }),
              ...(tracked ? { available_quantity: quantity } : { stock_status: stock }),
            },
          };
        }
        const created = await createAdminMerchantProduct(businessId, creation.current.key, creation.current.data);
        // Apply product-level HSN/SAC and GST tax rule when both fields are supplied.
        if (hsnSac && gstBps != null) {
          await api.post(`/admin/products/${created.id}/tax`, {
            hsn_sac_code: hsnSac,
            gst_rate_bps: gstBps,
            is_tax_inclusive: isTaxInclusive,
          }).catch(() => {});
        }
        onSaved(created);
        return;
      }
      const updated = await updateAdminMerchantProduct(businessId, product.id, {
        updated_at: product.updated_at,
        packs: packPayload,
        ...(dietary !== undefined && dietary !== (product.dietary_type ?? '') && { dietary_type: dietary }),
        ...(name !== product.name && { name }),
        ...(description !== product.description && { description }),
        ...(price !== undefined && price !== product.price && { price }),
        ...(mrp !== (product.mrp ?? null) && { mrp }),
        ...(unitLabel !== (product.unit_label ?? '') && { unit_label: unitLabel }),
        ...(gstBps !== (product.gst_rate_bps ?? null) && { gst_rate_bps: gstBps }),
        ...(!tracked && stock !== product.stock_status && { stock_status: stock }),
        ...(tracked && quantity !== product.available_quantity && { available_quantity: quantity }),
        ...(published !== product.is_published && { is_published: published }),
      });
      if (hsnSac && gstBps != null) {
        // Sync product-level HSN/SAC and GST tax rule after saving catalog fields.
        await api.post(`/admin/products/${updated.id}/tax`, {
          hsn_sac_code: hsnSac,
          gst_rate_bps: gstBps,
          is_tax_inclusive: isTaxInclusive,
        }).catch(() => {});
      }
      onSaved(updated);
    } catch (failure) {
      const status = isAxiosError<{ error?: { message?: string } }>(failure) ? failure.response?.status : undefined;
      if (!product && creation.current && (status === undefined || status >= 500)) {
        setRetryCreation(true);
        setError('The save could not be confirmed. Retry this request to check or complete the same creation.');
      } else if (status === 409 || status === 404 || status === undefined || status >= 500) {
        setReloadRequired(true);
        setError(status === 409 && product ? 'This product changed while you were editing. Reload to see the latest values.'
          : 'The save could not be confirmed. Reload the catalog to check the product before retrying.');
      } else {
        if (status === 400) setRetryCreation(false);
        setError(isAxiosError(failure) && typeof failure.response?.data?.error?.message === 'string'
          ? failure.response.data.error.message : 'Unable to save this product.');
      }
    } finally {
      setSaving(false);
    }
  }

  return <form aria-label={title} onSubmit={(event) => void save(event)}
    className="space-y-3 rounded-xl border border-teal-200 bg-white p-4">
    <h4 className="font-bold">{title}</h4>
    {product?.product_code && <p className="text-sm text-slate-600">Product code · {product.product_code}</p>}
    <fieldset disabled={saving || reloadRequired || retryCreation} className="space-y-3">
      <label className="block text-sm font-medium">Product name<input autoFocus name="name" defaultValue={product?.name} required minLength={2} maxLength={100} className={input} /></label>
      <label className="block text-sm font-medium">Description<textarea name="description" defaultValue={product?.description} maxLength={2000} rows={3} className={input} /></label>
      {isFood && <label className="block text-sm font-medium">Dietary type
        <select name="dietary_type" className={input} aria-label="Dietary type" defaultValue={product?.dietary_type ?? ''}>
          {Object.entries(dietaryLabels).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
        </select>
      </label>}
      {!product && <div className="space-y-2">
        <label htmlFor="merchant-product-photo" className="block text-sm font-medium">Product image</label>
        <input id="merchant-product-photo" type="file" accept="image/jpeg,image/png,image/webp"
          onChange={(event) => { selectPhoto(event.target.files?.[0]); event.target.value = ''; }}
          className={input} aria-describedby="merchant-product-photo-help" />
        <p id="merchant-product-photo-help" className="text-xs text-slate-600">JPEG, PNG, or WebP under 10 MB.</p>
        {photoError && <div className="flex flex-wrap items-center gap-2">
          <p role="alert" className="text-sm text-rose-800">{photoError}</p>
          <button type="button" onClick={() => selectPhoto()} className={secondary}>Clear image selection</button>
        </div>}
        {photo && <div className="flex flex-wrap items-center gap-3">
          <Image src={photo.preview} alt="Selected product image" width={96} height={96} unoptimized className="h-24 w-24 rounded-lg object-cover" />
          <span className="max-w-[12rem] break-words text-sm">{photo.file.name}</span>
          <button type="button" onClick={() => selectPhoto()} className={secondary}>Remove image</button>
        </div>}
      </div>}
      {!product && <div>
        <label htmlFor="product-inventory-mode" className="block text-sm font-medium">Inventory tracking</label>
        <select id="product-inventory-mode" value={inventoryMode}
        onChange={(event) => setInventoryMode(event.target.value === 'finite' ? 'finite' : 'untracked')} className={input}>
          <option value="untracked">Stock status only</option><option value="finite">Track available quantity</option>
        </select>
      </div>}
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="block text-sm font-medium">Selling price ({product?.currency ?? 'INR'})<input type="number" name="price" defaultValue={product?.price ?? ''} required={product?.price != null} min={0} max={9999999999.99} step={0.01} className={input} /></label>
        <label className="block text-sm font-medium">Regular price / MRP (optional)<input type="number" name="mrp" defaultValue={product?.mrp ?? ''} min={0} max={9999999999.99} step={0.01} className={input} /></label>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="block text-sm font-medium">Unit / Pack label (e.g. Plate, 1 kg)<input type="text" name="unit_label" defaultValue={product?.unit_label ?? ''} maxLength={40} placeholder="Plate / 1 kg / 500 ml" className={input} /></label>
        {tracked
          ? <label className="block text-sm font-medium">Available quantity<input type="number" name="quantity" defaultValue={product?.available_quantity ?? ''} required min={0} max={1000000} step={1} className={input} /></label>
          : <label className="block text-sm font-medium">Stock status<select name="stock" defaultValue={product?.stock_status ?? 'unknown'} className={input}>
              {Object.entries(stockLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select></label>}
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        <label className="block text-sm font-medium">HSN / SAC Code<input type="text" name="hsn_sac_code" maxLength={12} placeholder="e.g. 996331" className={input} /></label>
        <label className="block text-sm font-medium">GST Rate (bps, e.g. 500 = 5%)<input type="number" name="gst_rate_bps" defaultValue={product?.gst_rate_bps ?? ''} min={0} max={4000} step={100} placeholder="0 / 500 / 1200 / 1800" className={input} /></label>
        <label className="flex items-center gap-2 pt-6 text-sm font-medium"><input type="checkbox" name="is_tax_inclusive" defaultChecked />Tax-inclusive</label>
      </div>
      {(allowPacks || !!product?.packs?.length) && <section className="space-y-2 border-t border-slate-200 pt-3" aria-label="Pack sizes">
        <h5 className="font-semibold">Pack sizes</h5>
        {packs.map((pack, index) => <div key={pack.editorId} className="grid gap-2 rounded-lg border border-slate-200 p-3 sm:grid-cols-2">
          <label>Pack size<input className={input} required maxLength={40} placeholder="2 kg" value={pack.unit_label} onChange={(event) => changePack(index, { unit_label: event.target.value })} /></label>
          <label>Selling price (₹)<input className={input} required type="number" min={0.01} max={9999999999.99} step={0.01} value={pack.price || ''} onChange={(event) => changePack(index, { price: Number(event.target.value) })} /></label>
          <label>Regular price (₹), optional<input className={input} type="number" min={0.01} max={9999999999.99} step={0.01} value={pack.mrp ?? ''} onChange={(event) => changePack(index, { mrp: event.target.value ? Number(event.target.value) : null })} /></label>
          <label>Available packs, optional<input className={input} type="number" min={0} max={1000000} step={1} value={pack.available_quantity ?? ''} onChange={(event) => changePack(index, { available_quantity: event.target.value ? Number(event.target.value) : null })} /></label>
          {pack.available_quantity == null && <label>Stock status<select className={input} value={pack.stock_status} onChange={(event) => changePack(index, { stock_status: event.target.value as MerchantStockStatus })}>{Object.entries(stockLabels).map(([key, text]) => <option value={key} key={key}>{text}</option>)}</select></label>}
          <button type="button" className={secondary} onClick={() => { setPacksChanged(true); setPacks(packs.filter((_, position) => position !== index)); }}>Remove pack size</button>
        </div>)}
        <button type="button" className={secondary} disabled={packs.length >= 12} onClick={() => {
          setPacksChanged(true);
          setPacks([...packs, { editorId: crypto.randomUUID(), unit_label: '', price: 0, stock_status: 'in_stock' }]);
        }}>Add pack size</button>
      </section>}
      <label className="flex items-center gap-2 text-sm font-medium"><input type="checkbox" name="published" defaultChecked={product?.is_published ?? false} />Published in customer catalog</label>
    </fieldset>
    {error && <p role="alert" className="text-sm text-rose-800">{error}</p>}
    <div className="flex flex-wrap justify-end gap-2">
      <button type="button" disabled={saving} onClick={onCancel} className={secondary}>Cancel</button>
      {reloadRequired
        ? <button type="button" onClick={onReload} className={secondary}>Reload catalog</button>
        : <button type="submit" disabled={saving || !!photoError} className="rounded-lg bg-teal-800 px-4 py-2 text-sm font-semibold text-white disabled:opacity-50">{saving ? 'Saving…' : retryCreation ? 'Retry creation' : product ? 'Save changes' : 'Create product'}</button>}
    </div>
  </form>;
}
