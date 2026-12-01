'use client';

import { useEffect, useState } from 'react';
import { RotateCw, ZoomIn, ZoomOut } from 'lucide-react';
import { api } from '@/lib/api';

const imageTypes = ['image/jpeg', 'image/jpg', 'image/png', 'image/webp'];
const controlStyle = 'inline-flex min-h-9 items-center gap-1.5 rounded-lg border bg-white px-2 text-xs font-semibold disabled:opacity-50';

export function ImagePreview({ url, label, onError }: { url: string; label: string; onError: () => void }) {
  const [zoom, setZoom] = useState(1);
  const [rotation, setRotation] = useState(0);
  const [dimensions, setDimensions] = useState<{ width: number; height: number }>();
  const sideways = rotation % 180 !== 0;
  const aspect = dimensions
    ? (sideways ? dimensions.height / dimensions.width : dimensions.width / dimensions.height)
    : 1;

  return <div className="space-y-2">
    <div className="document-preview-scroll max-h-72 overflow-auto rounded-xl bg-slate-100">
      <div className="document-preview-frame relative mx-auto" style={{ width: `${zoom * 100}%`, maxWidth: `${21 * zoom * aspect}rem`, aspectRatio: aspect }}>
        {/* Object URL is loaded through the authenticated Admin API. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={url} alt={label} onError={onError} onLoad={(event) => {
          const { naturalWidth, naturalHeight } = event.currentTarget;
          if (naturalWidth && naturalHeight) setDimensions({ width: naturalWidth, height: naturalHeight });
        }} className="application-photo absolute left-1/2 top-1/2 max-h-none max-w-none object-contain"
          style={{ width: sideways ? `${100 / aspect}%` : '100%', maxHeight: 'none', translate: '-50% -50%', rotate: `${rotation}deg` }} />
      </div>
    </div>
    <div className="application-controls flex flex-wrap items-center gap-2" role="group" aria-label={`${label} preview controls`}>
      <button type="button" className={controlStyle} disabled={zoom <= 1} onClick={() => setZoom(zoom - 0.5)}><ZoomOut size={14} /> Zoom out</button>
      <button type="button" className={controlStyle} disabled={zoom >= 3} onClick={() => setZoom(zoom + 0.5)}><ZoomIn size={14} /> Zoom in</button>
      <button type="button" className={controlStyle} onClick={() => setRotation((rotation + 90) % 360)}><RotateCw size={14} /> Rotate</button>
    </div>
  </div>;
}

export function RiderDocumentPreview({ id, label, contentType, loadOnDemand = false }: { id: string; label: string; contentType: string; loadOnDemand?: boolean }) {
  const [open, setOpen] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [preview, setPreview] = useState<{ url: string; mime: string }>();
  const [error, setError] = useState(false);
  const isPdf = contentType === 'application/pdf';
  const supported = imageTypes.includes(contentType) || isPdf;
  const shouldLoad = supported && (open || (!isPdf && !loadOnDemand));

  useEffect(() => {
    if (!shouldLoad) return;
    const controller = new AbortController();
    let url: string | undefined;
    void api.get<Blob>(`/admin/rider-documents/${encodeURIComponent(id)}/content`, { responseType: 'blob', signal: controller.signal })
      .then(({ data }) => {
        if (controller.signal.aborted) return;
        if (data.type !== contentType) throw new Error('Unexpected document type');
        url = URL.createObjectURL(data);
        setPreview({ url, mime: data.type });
      })
      .catch(() => {
        if (!controller.signal.aborted) setError(true);
      });
    return () => {
      controller.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [id, contentType, shouldLoad, attempt]);

  if (!supported) return <p className="text-xs text-slate-600">This file format cannot be previewed.</p>;
  if (!shouldLoad) return <button type="button" className={controlStyle} onClick={() => setOpen(true)}>{isPdf ? 'Preview PDF' : 'Preview file'}</button>;
  if (error) return <p role="alert" className="text-xs text-rose-700">Preview unavailable. <button type="button" className="font-semibold underline" onClick={() => {
    setError(false);
    setPreview(undefined);
    setAttempt((value) => value + 1);
  }}>Retry</button></p>;
  if (!preview) return <p role="status" className="text-xs text-slate-600">Loading preview…</p>;
  if (preview.mime === 'application/pdf') {
    return <object data={preview.url} type="application/pdf" aria-label={label} className="h-[28rem] w-full rounded-lg border">
      <p className="p-3 text-sm text-slate-600">This browser cannot display the inline PDF.</p>
    </object>;
  }
  return <ImagePreview url={preview.url} label={label} onError={() => setError(true)} />;
}
