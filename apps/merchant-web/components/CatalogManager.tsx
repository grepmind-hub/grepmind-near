'use strict';
'use client';

import React, { useEffect, useState } from 'react';
import { CatalogPack, ProductItem, ProductWrite, ServiceItem } from '../lib/types';
import { Plus, Search, Check, X, Package, Wrench, UploadCloud, Image as ImageIcon, Loader2, Pencil } from 'lucide-react';
import { uploadMerchantImage } from '../lib/api';

interface CatalogManagerProps {
  businessId: string;
  allowPacks: boolean;
  allowDietary: boolean;
  products: ProductItem[];
  services: ServiceItem[];
  onAddProduct: (product: ProductWrite) => Promise<void>;
  onUpdateProduct: (product: ProductItem, input: ProductWrite) => Promise<void>;
  onAddService: (service: { name: string; description: string; indicative_price_min: number; is_active: boolean }) => void;
  onUpdateService: (service: ServiceItem, input: { name: string; description: string; indicative_price_min: number; is_active: boolean }) => void;
  onToggleService: (service: ServiceItem) => void;
  onToggleProductStock: (product: ProductItem) => void;
  onDeleteProduct: (product: ProductItem) => void;
  onDeleteService: (service: ServiceItem) => void;
}

export const CatalogManager: React.FC<CatalogManagerProps> = ({
  businessId,
  allowPacks,
  allowDietary,
  products,
  services,
  onAddProduct,
  onUpdateProduct,
  onAddService,
  onUpdateService,
  onToggleService,
  onToggleProductStock,
  onDeleteProduct,
  onDeleteService,
}) => {
  const [activeTab, setActiveTab] = useState<'products' | 'services'>('products');
  const [gstOptions, setGstOptions] = useState<number[]>([]);
  useEffect(() => {
    const abort = new AbortController();
    fetch('/api/v1/platform/gst-rate-options', { signal: abort.signal })
      .then((response) => response.ok ? response.json() : null)
      .then((body) => { if (body) setGstOptions(body.data); }).catch(() => {});
    return () => abort.abort();
  }, []);
  const [searchQuery, setSearchQuery] = useState('');
  const [isAddProductOpen, setIsAddProductOpen] = useState(false);
  const [isAddServiceOpen, setIsAddServiceOpen] = useState(false);
  const [editingProduct, setEditingProduct] = useState<ProductItem | null>(null);
  const [packs, setPacks] = useState<CatalogPack[]>([]);
  const [packsChanged, setPacksChanged] = useState(false);
  const [finite, setFinite] = useState(false);
  const [savingProduct, setSavingProduct] = useState(false);
  const [productError, setProductError] = useState('');
  const [editingService, setEditingService] = useState<ServiceItem | null>(null);

  // New product form state
  const [newProductName, setNewProductName] = useState('');
  const [newProductPrice, setNewProductPrice] = useState('');
  const [newProductStock, setNewProductStock] = useState('in_stock');
  const [newProductDescription, setNewProductDescription] = useState('');
  const [uploadedImageUrl, setUploadedImageUrl] = useState('');
  const [gstRateBps, setGstRateBps] = useState('0');
  const [customGstMode, setCustomGstMode] = useState(false);
  const [customGstPercent, setCustomGstPercent] = useState('');
  const [isUploadingImage, setIsUploadingImage] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);

  // New service form state
  const [newServiceName, setNewServiceName] = useState('');
  const [newServicePrice, setNewServicePrice] = useState('');
  const [newServiceDescription, setNewServiceDescription] = useState('');

  const filteredProducts = products.filter(
    (p) =>
      [p.name, p.productCode, p.barcode].some(value => value?.toLowerCase().includes(searchQuery.toLowerCase()))
  );

  const filteredServices = services.filter((s) =>
    s.name.toLowerCase().includes(searchQuery.toLowerCase())
  );

  const handleCreateProduct = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!newProductName || !newProductPrice) return;
    const form = new FormData(e.currentTarget);
    const field = (name: string) => String(form.get(name) ?? '').trim();
    const number = (name: string) => field(name) ? Number(field(name)) : null;
    const input: ProductWrite = {
      name: newProductName,
      price: parseFloat(newProductPrice),
      stock_status: newProductStock,
      is_published: form.has('published'),
      inventory_mode: finite ? 'finite' : 'untracked',
      available_quantity: finite ? number('quantity') : null,
      ...(field('unit') ? { unit_label: field('unit') } : {}),
      mrp: number('mrp'),
      gst_rate_bps: customGstMode
        ? Math.max(0, Math.min(10000, Math.round((parseFloat(customGstPercent) || 0) * 100)))
        : (parseInt(gstRateBps, 10) || 0),
      barcode: field('barcode'),
      grocery_category: field('grocery_category'),
      ...(allowDietary ? { dietary_type: field('dietary_type') } : {}),
      ...(packsChanged ? { packs, updated_at: editingProduct?.updatedAt } : {}),
      description: newProductDescription,
      image_url: uploadedImageUrl || editingProduct?.imageUrl,
    };
    setProductError('');
    setSavingProduct(true);
    try {
      if (editingProduct) await onUpdateProduct(editingProduct, input);
      else await onAddProduct(input);
    } catch (reason) {
      setProductError(reason instanceof Error ? reason.message : 'Could not save the product.');
      return;
    } finally {
      setSavingProduct(false);
    }
    setEditingProduct(null);
    setNewProductName('');
    setPacks([]); setPacksChanged(false); setFinite(false);
    setNewProductPrice('');
    setNewProductDescription('');
    setUploadedImageUrl('');
    setUploadError(null);
    setIsAddProductOpen(false);
  };

  const handleCreateService = (e: React.FormEvent) => {
    e.preventDefault();
    if (!newServiceName || !newServicePrice) return;
    const input = {
      name: newServiceName,
      indicative_price_min: parseFloat(newServicePrice),
      description: newServiceDescription,
      is_active: editingService?.isActive ?? true,
    };
    if (editingService) onUpdateService(editingService, input); else onAddService(input);
    setEditingService(null);
    setNewServiceName('');
    setNewServicePrice('');
    setNewServiceDescription('');
    setIsAddServiceOpen(false);
  };

  return (
    <div className="space-y-6">
      {/* Catalog Header & Add Buttons */}
      <div className="flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-4 rounded-2xl border border-borderMuted bg-surface p-4 shadow-sm">
        {/* Toggle between Products and Services */}
        <div className="flex items-center space-x-1.5 rounded-xl bg-background p-1 border border-borderMuted">
          <button
            onClick={() => setActiveTab('products')}
            className={`flex items-center space-x-2 rounded-lg px-4 py-1.5 text-xs font-bold transition-all ${
              activeTab === 'products'
                ? 'bg-surface text-primary shadow-sm'
                : 'text-slateText-secondary hover:text-slateText-main'
            }`}
          >
            <Package className="h-4 w-4" />
            <span>Retail Products ({products.length})</span>
          </button>
          <button
            onClick={() => setActiveTab('services')}
            className={`flex items-center space-x-2 rounded-lg px-4 py-1.5 text-xs font-bold transition-all ${
              activeTab === 'services'
                ? 'bg-surface text-primary shadow-sm'
                : 'text-slateText-secondary hover:text-slateText-main'
            }`}
          >
            <Wrench className="h-4 w-4" />
            <span>Service Packages ({services.length})</span>
          </button>
        </div>

        {/* Search bar & Action Button */}
        <div className="flex items-center space-x-3">
          <div className="relative">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-slateText-muted" />
            <input
              type="text"
              placeholder={`Search ${activeTab}...`}
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="w-48 sm:w-64 rounded-xl border border-borderMuted bg-background pl-9 pr-3 py-1.5 text-xs font-medium text-slateText-main placeholder:text-slateText-muted focus:border-primary focus:outline-none focus:ring-1 focus:ring-primary"
            />
          </div>

          {activeTab === 'products' ? (
            <button
              onClick={() => {
                setEditingProduct(null); setNewProductName(''); setNewProductPrice(''); setNewProductStock('in_stock');
                setNewProductDescription(''); setUploadedImageUrl(''); setProductError(''); setUploadError(null);
                setGstRateBps('0'); setCustomGstMode(false); setCustomGstPercent('');
                setPacks([]); setPacksChanged(false); setFinite(false); setIsAddProductOpen(true);
              }}
              className="flex items-center space-x-1.5 rounded-xl bg-primary px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-primary-dark transition-colors"
            >
              <Plus className="h-4 w-4" />
              <span>Add Product</span>
            </button>
          ) : (
            <button
              onClick={() => { setEditingService(null); setNewServiceName(''); setNewServicePrice(''); setNewServiceDescription(''); setIsAddServiceOpen(true); }}
              className="flex items-center space-x-1.5 rounded-xl bg-primary px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-primary-dark transition-colors"
            >
              <Plus className="h-4 w-4" />
              <span>Add Service</span>
            </button>
          )}
        </div>
      </div>

      {/* Products Tab Grid */}
      {activeTab === 'products' && (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-4">
          {filteredProducts.map((p) => (
            <div
              key={p.id}
              className="flex flex-col justify-between rounded-2xl border border-borderMuted bg-surface p-4 shadow-card hover:shadow-cardHover transition-all"
            >
              <div>
                {p.imageUrl && <img src={p.imageUrl} alt={p.name} className="mb-3 h-36 w-full rounded-xl object-cover"/>}
                {/* Header: Category & Stock Switch */}
                <div className="flex items-center justify-between">
                  <span className="rounded-lg bg-slate-100 px-2.5 py-0.5 text-[10px] font-bold text-slateText-secondary uppercase tracking-wider">
                    Product
                  </span>
                  <button
                    onClick={() => onToggleProductStock(p)}
                    className={`flex items-center space-x-1 rounded-full px-2 py-0.5 text-[10px] font-bold transition-colors ${
                      p.stockStatus === 'in_stock'
                        ? 'bg-emerald-50 text-emerald-700 border border-emerald-200'
                        : 'bg-rose-50 text-rose-700 border border-rose-200'
                    }`}
                  >
                    <span className={`h-1.5 w-1.5 rounded-full ${p.stockStatus === 'in_stock' ? 'bg-emerald-500' : 'bg-rose-500'}`} />
                    <span>{p.stockStatus.replace('_', ' ')}</span>
                  </button>
                </div>

                {/* Product Name & Description */}
                <h4 className="mt-3 text-sm font-bold text-slateText-main line-clamp-1">{p.name}</h4>
                <p className="mt-1 text-xs text-slateText-secondary line-clamp-2 leading-relaxed">
                  {p.description}
                </p>
              </div>

              {/* Price Row */}
              <div className="mt-4 pt-3 border-t border-borderMuted flex items-baseline justify-between">
                <div>
                  <div className="flex items-baseline space-x-2">
                    <span className="text-base font-black text-slateText-main">
                      ₹{p.price}
                    </span>
                    {p.gstRateBps != null && p.gstRateBps > 0 && (
                      <span className="rounded-md bg-amber-50 px-1.5 py-0.5 text-[10px] font-bold text-amber-800 border border-amber-200">
                        GST {Number((p.gstRateBps / 100).toFixed(2))}%
                      </span>
                    )}
                  </div>
                </div>

                <button
                  onClick={() => onToggleProductStock(p)}
                  className="rounded-lg border border-borderMuted px-2.5 py-1 text-[11px] font-semibold text-slateText-secondary hover:bg-slate-50 transition-colors"
                >
                  {p.stockStatus === 'in_stock' ? 'Mark Out of Stock' : 'Mark In Stock'}
                </button>
                <button aria-label={`Edit ${p.name}`} onClick={() => {
                  const bps = p.gstRateBps ?? 0;
                  const presets = Array.from(new Set([0, 500, 1200, 1800, 2800, 4000, ...gstOptions]));
                  setEditingProduct(p); setPacks(p.packs ?? []); setPacksChanged(false); setFinite(p.inventoryMode === 'finite');
                  setNewProductName(p.name); setNewProductPrice(String(p.price)); setNewProductDescription(p.description);
                  setNewProductStock(p.stockStatus); setUploadedImageUrl(p.imageUrl || '');
                  if (presets.includes(bps)) {
                    setCustomGstMode(false); setGstRateBps(String(bps)); setCustomGstPercent('');
                  } else {
                    setCustomGstMode(true); setGstRateBps(String(bps)); setCustomGstPercent(String(bps / 100));
                  }
                  setIsAddProductOpen(true);
                }} className="ml-2 rounded-lg border border-borderMuted p-2 text-slateText-secondary hover:bg-blue-50 hover:text-primary"><Pencil size={14}/></button>
                <button onClick={() => onDeleteProduct(p)} className="ml-2 rounded-lg border border-rose-200 px-2.5 py-1 text-[11px] font-semibold text-rose-600 hover:bg-rose-50">Delete</button>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Services Tab Grid */}
      {activeTab === 'services' && (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          {filteredServices.map((s) => (
            <div
              key={s.id}
              className="flex flex-col justify-between rounded-2xl border border-borderMuted bg-surface p-5 shadow-card hover:shadow-cardHover transition-all"
            >
              <div>
                <div className="flex items-center justify-between">
                  <div className="flex items-center space-x-1.5 text-xs text-slateText-secondary font-semibold">
                    <Wrench className="h-3.5 w-3.5 text-primary" />
                    <span>{s.isActive ? 'Active service' : 'Paused service'}</span>
                  </div>
                </div>

                <h4 className="mt-2.5 text-sm font-bold text-slateText-main">{s.name}</h4>
                <p className="mt-1 text-xs text-slateText-secondary line-clamp-3 leading-relaxed">
                  {s.description}
                </p>
              </div>

              <div className="mt-4 pt-3 border-t border-borderMuted flex items-center justify-between">
                <div>
                  <div className="text-[10px] text-slateText-muted font-bold uppercase">Starting Rate</div>
                  <div className="text-base font-black text-slateText-main">From ₹{s.basePrice}</div>
                </div>
                <span className="rounded-xl bg-emerald-50 px-2.5 py-1 text-xs font-bold text-emerald-700">
                  {s.isActive ? 'Bookable Online' : 'Paused'}
                </span>
                <button onClick={() => onToggleService(s)} className="rounded-lg border border-borderMuted px-2.5 py-1 text-[11px] font-semibold text-slateText-secondary hover:bg-slate-50">{s.isActive ? 'Pause' : 'Activate'}</button>
                <button aria-label={`Edit ${s.name}`} onClick={() => { setEditingService(s); setNewServiceName(s.name); setNewServicePrice(String(s.basePrice)); setNewServiceDescription(s.description); setIsAddServiceOpen(true); }} className="ml-2 rounded-lg border border-borderMuted p-2 text-slateText-secondary hover:bg-blue-50 hover:text-primary"><Pencil size={14}/></button>
                <button onClick={() => onDeleteService(s)} className="ml-2 rounded-lg border border-rose-200 px-2.5 py-1 text-[11px] font-semibold text-rose-600 hover:bg-rose-50">Delete</button>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Modal: Add Product */}
      {isAddProductOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-sm p-4">
          <div className="w-full max-w-lg max-h-[92vh] overflow-y-auto rounded-2xl border border-borderMuted bg-surface p-6 shadow-2xl">
            <div className="flex items-center justify-between border-b border-borderMuted pb-3">
              <h3 className="text-sm font-bold text-slateText-main">{editingProduct ? 'Edit product' : 'Add Product to Store Catalog'}</h3>
              <button
                onClick={() => { setIsAddProductOpen(false); setEditingProduct(null); }}
                className="rounded-lg p-1 text-slateText-muted hover:bg-slate-100"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <form onSubmit={handleCreateProduct} className="mt-4 space-y-4">
              {productError && <p role="alert" className="text-sm text-red-700">{productError}</p>}
              <div>
                <label className="text-xs font-bold text-slateText-main">Product Title</label>
                <input
                  type="text"
                  required
                  placeholder="e.g. Havells 12W LED Recessed Panel Light"
                  value={newProductName}
                  onChange={(e) => setNewProductName(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-borderMuted bg-background px-3.5 py-2 text-xs text-slateText-main focus:border-primary focus:outline-none"
                />
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="text-xs font-bold text-slateText-main">Selling price (₹)</label>
                  <input
                    type="number"
                    required
                    min={0} step="0.01" placeholder="250"
                    value={newProductPrice}
                    onChange={(e) => setNewProductPrice(e.target.value)}
                    className="mt-1 w-full rounded-xl border border-borderMuted bg-background px-3.5 py-2 text-xs text-slateText-main focus:border-primary focus:outline-none"
                  />
                </div>
                <div>
                  <label className="text-xs font-bold text-slateText-main">Stock availability</label>
                  <select
                    value={newProductStock}
                    onChange={(e) => setNewProductStock(e.target.value)}
                    className="mt-1 w-full rounded-xl border border-borderMuted bg-background px-3.5 py-2 text-xs text-slateText-main focus:border-primary focus:outline-none"
                  >
                    <option value="in_stock">In stock</option>
                    <option value="out_of_stock">Out of stock</option>
                    <option value="limited">Limited</option>
                    <option value="unknown">Not specified</option>
                  </select>
                </div>
              </div>

              <div>
                <label className="text-xs font-bold text-slateText-main">Description / Specifications</label>
                <textarea
                  rows={3}
                  placeholder="Key features, warranty, brand details..."
                  value={newProductDescription}
                  onChange={(e) => setNewProductDescription(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-borderMuted bg-background px-3.5 py-2 text-xs text-slateText-main focus:border-primary focus:outline-none"
                />
              </div>

              {editingProduct?.productCode && <p className="text-xs text-slateText-secondary">Product code · {editingProduct.productCode}</p>}
              <div className="grid gap-3 sm:grid-cols-2 [&_label]:text-xs [&_input:not([type=checkbox])]:block [&_input:not([type=checkbox])]:w-full [&_input:not([type=checkbox])]:rounded-lg [&_input:not([type=checkbox])]:border [&_input:not([type=checkbox])]:p-2">
                <label>Unit<input name="unit" defaultValue={editingProduct?.unitLabel} maxLength={40} /></label>
                <label>MRP (₹)<input name="mrp" type="number" min={0} step="0.01" defaultValue={editingProduct?.mrp} /></label>
                <div className="sm:col-span-2 space-y-1.5">
                  <span className="block text-xs font-semibold text-slateText-main">GST Rate (%)</span>
                  <div className="flex flex-wrap gap-1.5">
                    {Array.from(new Set([0, 500, 1200, 1800, 2800, 4000, ...gstOptions]))
                      .sort((a, b) => a - b)
                      .map((bps) => {
                        const active = !customGstMode && gstRateBps === String(bps);
                        return (
                          <button
                            key={bps}
                            type="button"
                            onClick={() => { setCustomGstMode(false); setGstRateBps(String(bps)); }}
                            className={`rounded-lg px-2.5 py-1 text-xs font-bold border transition-colors ${
                              active
                                ? 'bg-primary text-white border-primary'
                                : 'bg-background text-slateText-main border-borderMuted hover:border-primary'
                            }`}
                          >
                            {bps === 0 ? '0% (Exempt)' : `${Number((bps / 100).toFixed(2))}%`}
                          </button>
                        );
                      })}
                    <button
                      type="button"
                      onClick={() => {
                        setCustomGstMode(true);
                        if (!customGstPercent && gstRateBps !== '0') {
                          setCustomGstPercent(String(Number(gstRateBps) / 100));
                        }
                      }}
                      className={`rounded-lg px-2.5 py-1 text-xs font-bold border transition-colors ${
                        customGstMode
                          ? 'bg-primary text-white border-primary'
                          : 'bg-background text-slateText-main border-borderMuted hover:border-primary'
                      }`}
                    >
                      Custom %
                    </button>
                  </div>
                  {customGstMode && (
                    <div className="flex items-center gap-2 pt-1">
                      <input
                        type="number"
                        min={0}
                        max={100}
                        step="0.01"
                        placeholder="Enter custom GST % (e.g. 3 or 12.5)"
                        value={customGstPercent}
                        onChange={(e) => setCustomGstPercent(e.target.value)}
                        className="w-48 rounded-lg border border-borderMuted bg-background p-2 text-xs text-slateText-main focus:border-primary focus:outline-none"
                      />
                      <span className="text-[11px] text-slateText-secondary">
                        = {Math.max(0, Math.min(10000, Math.round((parseFloat(customGstPercent) || 0) * 100)))} bps
                      </span>
                    </div>
                  )}
                </div>
                <label>Barcode<input name="barcode" defaultValue={editingProduct?.barcode} /></label>
                <label>Grocery category<input name="grocery_category" defaultValue={editingProduct?.groceryCategory} /></label>
                {allowDietary && <label>Dietary type <select name="dietary_type" defaultValue={editingProduct?.dietaryType ?? ''}>
                  <option value="">Unspecified</option><option value="veg">Vegetarian</option>
                  <option value="non_veg">Non-vegetarian</option><option value="egg">Egg</option><option value="vegan">Vegan</option>
                </select></label>}
                <label><input type="checkbox" checked={finite} onChange={(event) => setFinite(event.target.checked)} /> Track stock quantity</label>
                {finite && <label>Available quantity<input name="quantity" type="number" min={0} max={1000000} required defaultValue={editingProduct?.availableQuantity ?? 0} /></label>}
                <label><input type="checkbox" name="published" defaultChecked={editingProduct?.isPublished ?? true} /> Published</label>
              </div>
              {(allowPacks || packs.length > 0) && (
                <fieldset className="space-y-2 rounded-xl border border-borderMuted p-3 text-xs">
                  <legend className="font-semibold">Pack sizes</legend>
                  {packs.map((pack, index) => {
                    const update = (change: Partial<CatalogPack>) => {
                      setPacksChanged(true);
                      setPacks(items => items.map((item, i) => i === index ? { ...item, ...change } : item));
                    };
                    return <div key={pack.id ?? index} className="grid grid-cols-2 gap-2 [&_input]:block [&_input]:w-full [&_input]:rounded [&_input]:border [&_input]:p-1">
                      <label>Pack size<input required maxLength={40} value={pack.unit_label} onChange={event => update({ unit_label: event.target.value })} /></label>
                      <label>Pack price (₹)<input type="number" required min={0.01} step="0.01" value={pack.price} onChange={event => update({ price: Number(event.target.value) })} /></label>
                      <label>Pack MRP (₹)<input type="number" min={0} step="0.01" value={pack.mrp ?? ''} onChange={event => update({ mrp: event.target.value ? Number(event.target.value) : null })} /></label>
                      <label>Available packs<input type="number" min={0} max={1000000} value={pack.available_quantity ?? ''} onChange={event => update({ available_quantity: event.target.value ? Number(event.target.value) : null })} /></label>
                      <label>Stock status<select value={pack.stock_status} onChange={event => update({ stock_status: event.target.value })}>
                        <option value="in_stock">In stock</option><option value="out_of_stock">Out of stock</option><option value="limited">Limited</option><option value="unknown">Not specified</option>
                      </select></label>
                      <button type="button" className="text-rose-700" onClick={() => { setPacksChanged(true); setPacks(items => items.filter((_, i) => i !== index)); }}>Remove pack</button>
                    </div>;
                  })}
                  <button type="button" disabled={packs.length >= 12} className="font-semibold text-primary" onClick={() => {
                    setPacksChanged(true); setPacks(items => [...items, { unit_label: '', price: 0, stock_status: 'in_stock' }]);
                  }}>Add a pack size</button>
                </fieldset>
              )}
              {/* Product photo */}
              <div>
                <label className="text-xs font-bold text-slateText-main">Product Photo (Direct MinIO Upload)</label>
                <div className="mt-1.5 flex items-center gap-3">
                  <div className="relative flex h-20 w-20 flex-shrink-0 items-center justify-center rounded-xl border border-dashed border-borderMuted bg-background overflow-hidden">
                    {uploadedImageUrl ? (
                      <img
                        src={uploadedImageUrl}
                        alt="Product Preview"
                        className="h-full w-full object-cover"
                      />
                    ) : (
                      <ImageIcon className="h-6 w-6 text-slateText-muted" />
                    )}
                    {isUploadingImage && (
                      <div className="absolute inset-0 flex items-center justify-center bg-black/40">
                        <Loader2 className="h-5 w-5 animate-spin text-white" />
                      </div>
                    )}
                  </div>

                  <div className="flex-1">
                    <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-borderMuted bg-white px-3 py-1.5 text-xs font-semibold text-slateText-main shadow-xs hover:bg-slate-50 transition-colors">
                      <UploadCloud className="h-4 w-4 text-primary" />
                      <span>{uploadedImageUrl ? 'Replace Photo' : 'Upload from Device'}</span>
                      <input
                        type="file"
                        accept="image/png,image/jpeg,image/webp"
                        className="hidden"
                        onChange={async (e) => {
                          const file = e.target.files?.[0];
                          if (!file) return;
                          setIsUploadingImage(true);
                          setUploadError(null);
                          try {
                            const res = await uploadMerchantImage(businessId, 'product-image', file);
                            setUploadedImageUrl(res.url);
                          } catch (err: any) {
                            setUploadError(err.message || 'Upload failed');
                          } finally {
                            setIsUploadingImage(false);
                          }
                        }}
                      />
                    </label>
                    <p className="mt-1 text-[11px] text-slateText-muted">
                      Direct upload to MinIO S3 bucket (JPEG, PNG, WebP up to 10MB)
                    </p>
                    {uploadError && (
                      <p className="mt-1 text-[11px] font-semibold text-rose-600">{uploadError}</p>
                    )}
                    {uploadedImageUrl && (
                      <p className="mt-0.5 text-[11px] font-medium text-emerald-600 flex items-center gap-1">
                        <Check className="h-3 w-3" /> Stored in MinIO: {uploadedImageUrl}
                      </p>
                    )}
                  </div>
                </div>
              </div>

              <div className="flex items-center justify-end space-x-3 pt-3 border-t border-borderMuted">
                <button
                  type="button"
                  onClick={() => { setIsAddProductOpen(false); setEditingProduct(null); }}
                  className="rounded-xl px-4 py-2 text-xs font-semibold text-slateText-secondary hover:bg-slate-100"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={savingProduct || isUploadingImage}
                  className="rounded-xl bg-primary px-4 py-2 text-xs font-bold text-white shadow-sm hover:bg-primary-dark"
                >
                  {editingProduct ? 'Save product changes' : 'Save product'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Modal: Add Service */}
      {isAddServiceOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-sm p-4">
          <div className="w-full max-w-lg max-h-[92vh] overflow-y-auto rounded-2xl border border-borderMuted bg-surface p-6 shadow-2xl">
            <div className="flex items-center justify-between border-b border-borderMuted pb-3">
              <h3 className="text-sm font-bold text-slateText-main">{editingService ? 'Edit service' : 'Create Service Package'}</h3>
              <button
                onClick={() => { setIsAddServiceOpen(false); setEditingService(null); }}
                className="rounded-lg p-1 text-slateText-muted hover:bg-slate-100"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <form onSubmit={handleCreateService} className="mt-4 space-y-4">
              <div>
                <label className="text-xs font-bold text-slateText-main">Service Name</label>
                <input
                  type="text"
                  required
                  placeholder="e.g. Geyser Installation & Earthing Test"
                  value={newServiceName}
                  onChange={(e) => setNewServiceName(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-borderMuted bg-background px-3.5 py-2 text-xs text-slateText-main focus:border-primary focus:outline-none"
                />
              </div>

              <div>
                  <label className="text-xs font-bold text-slateText-main">Base Fee (₹)</label>
                  <input
                    type="number"
                    required
                    placeholder="399"
                    value={newServicePrice}
                    onChange={(e) => setNewServicePrice(e.target.value)}
                    className="mt-1 w-full rounded-xl border border-borderMuted bg-background px-3.5 py-2 text-xs text-slateText-main focus:border-primary focus:outline-none"
                  />
              </div>

              <div>
                <label className="text-xs font-bold text-slateText-main">Scope of Work Included</label>
                <textarea
                  rows={3}
                  placeholder="What is covered in this service rate? (e.g., bracket fitting, pressure testing)..."
                  value={newServiceDescription}
                  onChange={(e) => setNewServiceDescription(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-borderMuted bg-background px-3.5 py-2 text-xs text-slateText-main focus:border-primary focus:outline-none"
                />
              </div>

              <div className="flex items-center justify-end space-x-3 pt-3 border-t border-borderMuted">
                <button
                  type="button"
                  onClick={() => { setIsAddServiceOpen(false); setEditingService(null); }}
                  className="rounded-xl px-4 py-2 text-xs font-semibold text-slateText-secondary hover:bg-slate-100"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  className="rounded-xl bg-primary px-4 py-2 text-xs font-bold text-white shadow-sm hover:bg-primary-dark"
                >
                  {editingService ? 'Save service changes' : 'Publish Service'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
};
