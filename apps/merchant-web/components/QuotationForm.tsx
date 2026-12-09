'use client';

import { useEffect, useState, type FormEvent } from 'react';
import { fetchRequestQuotations, createServiceQuotation, updateServiceQuotation, submitServiceQuotation } from '../lib/api';
import type { QuotationLineInput, QuotationPayload, ServiceRequest } from '../lib/types';

const LINE_TYPES: { value: string; label: string }[] = [
  { value: 'visit_charge', label: 'Visit charge' },
  { value: 'labour', label: 'Labour' },
  { value: 'material', label: 'Material' },
  { value: 'spare_part', label: 'Spare part' },
  { value: 'optional_service', label: 'Optional service' },
  { value: 'other', label: 'Other' },
  { value: 'tax', label: 'Tax' },
];

const PAYMENT_DISCLOSURE =
  'Pay directly to the professional. Additional repair costs require your approval.';

function emptyLine(): QuotationLineInput {
  return { line_type: 'labour', description: '', quantity: 1, unit_amount_minor: 0, is_optional: false };
}

export function QuotationForm({ request, onClose, onSaved }: {
  request: ServiceRequest;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [lines, setLines] = useState<QuotationLineInput[]>([emptyLine()]);
  const [estimatedDuration, setEstimatedDuration] = useState('');
  const [notes, setNotes] = useState('');
  const [existing, setExisting] = useState<QuotationPayload | null>(null);
  const [loadError, setLoadError] = useState('');
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    fetchRequestQuotations(request.id)
      .then((quotes) => {
        if (!active) return;
        const latest = quotes?.[0];
        if (latest) setExisting(latest);
        if (latest?.lines?.length) {
          setLines(
            latest.lines.map((l) => ({
              line_type: l.line_type,
              description: l.description,
              quantity: Number(l.quantity || 1),
              unit_amount_minor: Number(l.unit_amount_minor || 0),
              is_optional: Boolean(l.is_optional),
            })),
          );
          setEstimatedDuration(latest.estimated_duration_mins ? String(latest.estimated_duration_mins) : '');
          setNotes(latest.notes || '');
        }
      })
      .catch((reason) => {
        if (!active) return;
        setLoadError(reason instanceof Error ? reason.message : 'Unable to load existing quotation.');
      })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [request.id]);

  const quoteStatus = existing?.status || '';
  const viewOnly = quoteStatus === 'submitted' || quoteStatus === 'approved';
  const editingQuoteId = quoteStatus === 'draft' ? existing?.id : undefined;
  const totalMinor = lines.reduce(
    (sum, l) => sum + Math.round((Number(l.quantity) || 0) * (Number(l.unit_amount_minor) || 0)),
    0,
  );

  function updateLine(index: number, patch: Partial<QuotationLineInput>) {
    setLines((prev) => prev.map((line, i) => (i === index ? { ...line, ...patch } : line)));
  }

  async function save(submit: boolean, event?: FormEvent) {
    event?.preventDefault();
    if (pending || viewOnly) return;
    if (!lines.length) { setError('Add at least one line item.'); return; }
    for (const line of lines) {
      if (!line.description.trim()) { setError('Every line needs a description.'); return; }
      if (!(Number(line.quantity) > 0)) { setError('Quantities must be greater than zero.'); return; }
      if (!(Number(line.unit_amount_minor) >= 0)) { setError('Amounts cannot be negative.'); return; }
    }
    setPending(true);
    setError('');
    const payload = {
      lines: lines.map((l, i) => ({
        line_type: l.line_type,
        description: l.description.trim(),
        quantity: Number(l.quantity),
        unit_amount_minor: Math.round(Number(l.unit_amount_minor)),
        is_optional: Boolean(l.is_optional),
        sort_order: i + 1,
      })),
      estimated_duration_mins: estimatedDuration.trim() ? Number(estimatedDuration) : null,
      notes: notes.trim() || undefined,
      submit,
    };
    try {
      if (editingQuoteId) {
        await updateServiceQuotation(editingQuoteId, payload);
        if (submit) await submitServiceQuotation(editingQuoteId);
      } else {
        await createServiceQuotation(request.id, payload);
      }
      await onSaved();
      onClose();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Unable to save quotation.');
    } finally {
      setPending(false);
    }
  }

  const inputClass =
    'w-full rounded-lg border border-borderMuted bg-background px-2.5 py-1.5 text-xs text-slateText-main focus:border-primary focus:outline-none';

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-slate-900/50 p-0 sm:items-center sm:p-6" role="dialog" aria-modal="true" aria-label={`Quotation for ${request.customerName}`}>
      <form
        onSubmit={(e) => void save(false, e)}
        className="max-h-[92vh] w-full max-w-2xl overflow-y-auto rounded-t-2xl bg-surface p-5 shadow-xl sm:rounded-2xl"
      >
        <div className="flex items-start justify-between gap-3">
          <div>
            <h3 className="text-base font-black text-slateText-main">Service quotation · {request.customerName}</h3>
            <p className="mt-0.5 text-xs text-slateText-muted">
              {request.referenceCode ? `Ref ${request.referenceCode}` : `Request ${request.id.slice(0, 8)}`}
            </p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg border border-borderMuted px-2.5 py-1 text-xs font-semibold text-slateText-secondary hover:bg-slate-100">Close</button>
        </div>

        {loading && <p role="status" className="mt-4 text-sm text-slateText-muted">Loading quotations…</p>}
        {loadError && <p role="alert" className="mt-4 rounded-lg bg-amber-50 px-3 py-2 text-xs font-semibold text-amber-800">{loadError}. You can still create a new quotation.</p>}

        <div className="mt-5 space-y-3">
          <div className="flex items-center justify-between">
            <h4 className="text-sm font-bold text-slateText-main">Line items</h4>
            {!viewOnly && (
              <button
                type="button"
                onClick={() => setLines((prev) => [...prev, emptyLine()])}
                className="rounded-lg border border-primary px-2.5 py-1 text-xs font-semibold text-primary hover:bg-blue-50"
              >
                Add line
              </button>
            )}
          </div>
          {lines.map((line, index) => (
            <div key={index} className="rounded-xl border border-borderMuted p-3">
              <div className="flex items-center justify-between gap-2">
                <select
                  aria-label={`Line ${index + 1} type`}
                  value={line.line_type}
                  disabled={viewOnly || pending}
                  onChange={(e) => updateLine(index, { line_type: e.target.value })}
                  className="w-36 rounded-lg border border-borderMuted bg-background px-2 py-1.5 text-xs text-slateText-main"
                >
                  {LINE_TYPES.map((t) => <option key={t.value} value={t.value}>{t.label}</option>)}
                </select>
                {!viewOnly && lines.length > 1 && (
                  <button
                    type="button"
                    aria-label={`Remove line ${index + 1}`}
                    onClick={() => setLines((prev) => prev.filter((_, i) => i !== index))}
                    className="rounded-lg border border-rose-200 bg-rose-50 px-2 py-1 text-xs font-semibold text-rose-700 hover:bg-rose-100"
                  >
                    Remove
                  </button>
                )}
              </div>
              <div className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-[1fr_80px_110px]">
                <input
                  aria-label={`Line ${index + 1} description`}
                  placeholder="Description"
                  value={line.description}
                  disabled={viewOnly || pending}
                  onChange={(e) => updateLine(index, { description: e.target.value })}
                  className={inputClass}
                />
                <input
                  aria-label={`Line ${index + 1} quantity`}
                  type="number"
                  min="0"
                  step="any"
                  placeholder="Qty"
                  value={String(line.quantity)}
                  disabled={viewOnly || pending}
                  onChange={(e) => updateLine(index, { quantity: Number(e.target.value) })}
                  className={inputClass}
                />
                <input
                  aria-label={`Line ${index + 1} amount per unit in minor units`}
                  type="number"
                  min="0"
                  step="1"
                  placeholder="₹/unit (minor units)"
                  value={String(line.unit_amount_minor)}
                  disabled={viewOnly || pending}
                  onChange={(e) => updateLine(index, { unit_amount_minor: Number(e.target.value) })}
                  className={inputClass}
                />
              </div>
              <label className="mt-2 flex items-center gap-2 text-xs text-slateText-secondary">
                <input
                  type="checkbox"
                  checked={Boolean(line.is_optional)}
                  disabled={viewOnly || pending}
                  onChange={(e) => updateLine(index, { is_optional: e.target.checked })}
                />
                Optional line
              </label>
            </div>
          ))}

          {!viewOnly && (
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <input
                aria-label="Estimated duration in minutes"
                placeholder="Estimated duration (minutes)"
                value={estimatedDuration}
                disabled={pending}
                onChange={(e) => setEstimatedDuration(e.target.value)}
                className={inputClass}
              />
              <input
                aria-label="Quotation notes"
                placeholder="Notes (optional)"
                value={notes}
                disabled={pending}
                onChange={(e) => setNotes(e.target.value)}
                className={inputClass}
              />
            </div>
          )}

          <p className="text-sm text-slateText-main">
            <span className="font-bold">Total: </span>
            <span className="text-base font-black">₹{Math.round(totalMinor / 100)}</span>
            <span className="ml-2 text-[11px] text-slateText-muted">({totalMinor} minor units)</span>
          </p>
          <p className="text-[11px] leading-relaxed text-slateText-muted">{existing?.payment_disclosure || PAYMENT_DISCLOSURE}</p>

          {viewOnly && (
            <p className="text-sm font-bold capitalize text-slateText-main">
              Status: {quoteStatus.replaceAll('_', ' ')}
            </p>
          )}
          {error && <p role="alert" className="rounded-lg bg-rose-50 px-3 py-2 text-xs font-semibold text-rose-700">{error}</p>}

          {!viewOnly && (
            <div className="flex flex-wrap gap-2 pt-1">
              <button type="submit" disabled={pending || loading} className="rounded-xl border border-primary px-4 py-2 text-sm font-bold text-primary hover:bg-blue-50 disabled:opacity-60">
                {pending ? 'Saving…' : 'Save draft'}
              </button>
              <button
                type="button"
                disabled={pending || loading}
                onClick={() => void save(true)}
                className="rounded-xl bg-primary px-4 py-2 text-sm font-bold text-white shadow-sm hover:bg-primary-dark disabled:opacity-60"
              >
                {pending ? 'Saving…' : 'Submit to customer'}
              </button>
            </div>
          )}
        </div>
      </form>
    </div>
  );
}
