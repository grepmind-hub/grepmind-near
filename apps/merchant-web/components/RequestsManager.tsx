'use strict';
'use client';

import React, { useState } from 'react';
import { ServiceRequest, TeamMember } from '../lib/types';
import { RescheduleAppointment } from './RescheduleAppointment';
import { QuotationForm } from './QuotationForm';
import {
  uploadMediaFile,
  postCompletionEvidence,
  assignServiceTechnician,
  unassignServiceTechnician,
  fetchMerchantMembers,
} from '../lib/api';
import { CalendarClock, Phone, CheckCircle, Clock, XCircle, Search, Check, UserPlus, Camera } from 'lucide-react';

interface RequestsManagerProps {
  requests: ServiceRequest[];
  team?: TeamMember[];
  onUpdateStatus: (requestId: string, newStatus: ServiceRequest['status']) => void;
  onRescheduled: () => Promise<void>;
  onChanged?: () => Promise<void>;
}

const workingStatuses = [
  'accepted',
  'scheduled',
  'professional_travelling',
  'arrived',
  'inspection_completed',
  'quotation_approved',
  'in_progress',
];

export const RequestsManager: React.FC<RequestsManagerProps> = ({
  requests,
  team = [],
  onUpdateStatus,
  onRescheduled,
  onChanged,
}) => {
  const [filterStatus, setFilterStatus] = useState<string>('all');
  const [searchQuery, setSearchQuery] = useState<string>('');
  const [rescheduling, setRescheduling] = useState<string>();
  const [quotationFor, setQuotationFor] = useState<ServiceRequest>();
  const [completionFor, setCompletionFor] = useState<ServiceRequest>();
  const [assignFor, setAssignFor] = useState<ServiceRequest>();

  const filteredRequests = requests.filter((r) => {
    const matchesFilter = filterStatus === 'all' || r.status === filterStatus;
    const matchesSearch =
      r.customerName.toLowerCase().includes(searchQuery.toLowerCase()) ||
      r.serviceName.toLowerCase().includes(searchQuery.toLowerCase()) ||
      r.customerPhone.includes(searchQuery);
    return matchesFilter && matchesSearch;
  });

  const getStatusBadge = (status: ServiceRequest['status']) => {
    switch (status) {
      case 'requested':
        return (
          <span className="inline-flex items-center space-x-1 rounded-full bg-amber-50 px-2.5 py-1 text-xs font-bold text-amber-700 border border-amber-200">
            <Clock className="h-3.5 w-3.5" />
            <span>New Request</span>
          </span>
        );
      case 'accepted':
        return (
          <span className="inline-flex items-center space-x-1 rounded-full bg-blue-50 px-2.5 py-1 text-xs font-bold text-blue-700 border border-blue-200">
            <Check className="h-3.5 w-3.5" />
            <span>Booking Confirmed</span>
          </span>
        );
      case 'scheduled':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-teal-50 px-2.5 py-1 text-xs font-bold text-teal-700 border border-teal-200"><Clock className="h-3.5 w-3.5"/><span>Scheduled</span></span>;
      case 'professional_travelling':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-sky-50 px-2.5 py-1 text-xs font-bold text-sky-700 border border-sky-200"><Clock className="h-3.5 w-3.5"/><span>On the way</span></span>;
      case 'arrived':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-cyan-50 px-2.5 py-1 text-xs font-bold text-cyan-700 border border-cyan-200"><Check className="h-3.5 w-3.5"/><span>Arrived</span></span>;
      case 'inspection_completed':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-violet-50 px-2.5 py-1 text-xs font-bold text-violet-700 border border-violet-200"><Check className="h-3.5 w-3.5"/><span>Inspection done</span></span>;
      case 'quotation_submitted':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-amber-50 px-2.5 py-1 text-xs font-bold text-amber-700 border border-amber-200"><Clock className="h-3.5 w-3.5"/><span>Quote submitted</span></span>;
      case 'quotation_approved':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-emerald-50 px-2.5 py-1 text-xs font-bold text-emerald-700 border border-emerald-200"><Check className="h-3.5 w-3.5"/><span>Quote approved</span></span>;
      case 'quotation_rejected':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-rose-50 px-2.5 py-1 text-xs font-bold text-rose-700 border border-rose-200"><XCircle className="h-3.5 w-3.5"/><span>Quote rejected</span></span>;
      case 'rescheduled':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-indigo-50 px-2.5 py-1 text-xs font-bold text-indigo-700 border border-indigo-200"><Clock className="h-3.5 w-3.5"/><span>Rescheduled</span></span>;
      case 'in_progress':
        return (
          <span className="inline-flex items-center space-x-1 rounded-full bg-purple-50 px-2.5 py-1 text-xs font-bold text-purple-700 border border-purple-200">
            <Clock className="h-3.5 w-3.5" />
            <span>Work In Progress</span>
          </span>
        );
      case 'completed':
        return (
          <span className="inline-flex items-center space-x-1 rounded-full bg-emerald-50 px-2.5 py-1 text-xs font-bold text-emerald-700 border border-emerald-200">
            <CheckCircle className="h-3.5 w-3.5" />
            <span>Completed</span>
          </span>
        );
      case 'declined':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-rose-50 px-2.5 py-1 text-xs font-bold text-rose-700 border border-rose-200"><XCircle className="h-3.5 w-3.5"/><span>Declined</span></span>;
      case 'no_show':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-slate-100 px-2.5 py-1 text-xs font-bold text-slate-700 border border-slate-200"><XCircle className="h-3.5 w-3.5"/><span>No-show</span></span>;
      case 'disputed':
        return <span className="inline-flex items-center space-x-1 rounded-full bg-orange-50 px-2.5 py-1 text-xs font-bold text-orange-700 border border-orange-200"><XCircle className="h-3.5 w-3.5"/><span>Disputed</span></span>;
      case 'cancelled':
        return (
          <span className="inline-flex items-center space-x-1 rounded-full bg-rose-50 px-2.5 py-1 text-xs font-bold text-rose-700 border border-rose-200">
            <XCircle className="h-3.5 w-3.5" />
            <span>Cancelled</span>
          </span>
        );
      default:
        return <span className="inline-flex items-center space-x-1 rounded-full bg-slate-100 px-2.5 py-1 text-xs font-bold text-slate-700 border border-slate-200"><span>{String(status).replaceAll('_', ' ')}</span></span>;
    }
  };

  const actionButtonClass =
    'rounded-xl border border-borderMuted bg-background px-3 py-1.5 text-xs font-bold text-slateText-main shadow-sm hover:bg-slate-100 transition-colors';
  const primaryButtonClass =
    'rounded-xl bg-primary px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-primary-dark transition-colors';

  return (
    <div className="space-y-6">
      {/* Top Controls: Search & Status Filters */}
      <div className="flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-4 rounded-2xl border border-borderMuted bg-surface p-4 shadow-sm">
        {/* Search input */}
        <div className="relative flex-1">
          <Search className="absolute left-3.5 top-1/2 -translate-y-1/2 h-4 w-4 text-slateText-muted" />
          <input
            type="text"
            placeholder="Search customer name, phone, or service..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="w-full rounded-xl border border-borderMuted bg-background pl-10 pr-4 py-2 text-xs font-medium text-slateText-main placeholder:text-slateText-muted focus:border-primary focus:outline-none focus:ring-1 focus:ring-primary"
          />
        </div>

        {/* Status Filter Chips */}
        <div className="flex items-center space-x-1.5 overflow-x-auto pb-1 sm:pb-0 custom-scrollbar">
          {['all', 'requested', 'accepted', 'scheduled', 'in_progress', 'rescheduled', 'quotation_submitted', 'declined', 'cancelled', 'completed'].map((status) => (
            <button
              key={status}
              onClick={() => setFilterStatus(status)}
              className={`rounded-xl px-3 py-1.5 text-xs font-semibold whitespace-nowrap capitalize transition-colors ${
                filterStatus === status
                  ? 'bg-primary text-white shadow-sm'
                  : 'bg-background text-slateText-secondary hover:bg-slate-100 hover:text-slateText-main'
              }`}
            >
              {status === 'all' ? 'All Bookings' : status.replaceAll('_', ' ')}
            </button>
          ))}
        </div>
      </div>

      {/* Requests List */}
      {filteredRequests.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-borderMuted bg-surface p-12 text-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-100 text-slateText-muted mb-3">
            <CalendarClock className="h-6 w-6" />
          </div>
          <h3 className="text-sm font-bold text-slateText-main">No Service Bookings Found</h3>
          <p className="mt-1 text-xs text-slateText-secondary max-w-sm">
            {searchQuery
              ? `No requests match "${searchQuery}". Try clearing search.`
              : `There are currently no ${filterStatus !== 'all' ? filterStatus : ''} customer bookings for this business.`}
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4">
          {filteredRequests.map((req) => (
            <div
              key={req.id}
              className="rounded-2xl border border-borderMuted bg-surface p-5 shadow-card hover:shadow-cardHover transition-all"
            >
              <div className="flex flex-col md:flex-row md:items-start justify-between gap-4">
                {/* Left: Customer & Service Info */}
                <div className="space-y-2.5">
                  <div className="flex items-center space-x-3">
                    <span className="text-sm font-black text-slateText-main">{req.serviceName}</span>
                    {getStatusBadge(req.status)}
                    <span className="text-[11px] text-slateText-muted">• {req.createdAt}</span>
                  </div>

                  <p className="text-xs text-slateText-secondary leading-relaxed bg-background p-3 rounded-xl border border-borderMuted/60">
                    &ldquo;{req.description}&rdquo;
                  </p>

                  <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 gap-3 text-xs text-slateText-main">
                    <div className="flex items-center space-x-2">
                      <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-blue-50 text-primary">
                        <CalendarClock className="h-3.5 w-3.5" />
                      </div>
                      <div>
                        <div className="text-[10px] text-slateText-muted uppercase font-bold">Slot Requested</div>
                        <div className="font-semibold">{req.requestedFor ? new Date(req.requestedFor).toLocaleString() : 'Not scheduled'}</div>
                      </div>
                    </div>

                    <div className="flex items-center space-x-2">
                      <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-50 text-emerald-600">
                        <Phone className="h-3.5 w-3.5" />
                      </div>
                      <div>
                        <div className="text-[10px] text-slateText-muted uppercase font-bold">Customer Phone</div>
                        <a href={`tel:${req.customerPhone}`} className="font-semibold hover:underline text-primary">
                          {req.customerPhone} ({req.customerName})
                        </a>
                      </div>
                    </div>

                  </div>

                  {(
                    req.referenceCode ||
                    (req.quotationTotalMinor || 0) > 0 ||
                    req.assignedMemberId ||
                    (req.completionEvidenceUrls?.length || 0) > 0
                  ) && (
                    <div className="flex flex-wrap gap-1.5">
                      {req.referenceCode && (
                        <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slateText-main">Ref {req.referenceCode}</span>
                      )}
                      {(req.quotationTotalMinor || 0) > 0 && (
                        <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-700">
                          Quote ₹{Math.round((req.quotationTotalMinor || 0) / 100)}
                        </span>
                      )}
                      {req.assignedMemberId && (
                        <span className="rounded-full bg-blue-50 px-2 py-0.5 text-[11px] font-semibold text-blue-700">
                          Tech: {req.assignedMemberName || 'Technician'}
                        </span>
                      )}
                      {(req.completionEvidenceUrls?.length || 0) > 0 && (
                        <span className="rounded-full bg-purple-50 px-2 py-0.5 text-[11px] font-semibold text-purple-700">
                          Evidence {req.completionEvidenceUrls?.length}
                        </span>
                      )}
                    </div>
                  )}

                  {(['accepted', 'scheduled', 'rescheduled'].includes(req.status)) && (
                    <button type="button" className="text-xs font-semibold text-primary"
                      onClick={() => setRescheduling(rescheduling === req.id ? undefined : req.id)}>
                      {rescheduling === req.id ? 'Cancel reschedule' : 'Reschedule appointment'}
                    </button>
                  )}
                  {rescheduling === req.id && (['accepted', 'scheduled', 'rescheduled'].includes(req.status)) && (
                    <RescheduleAppointment request={req} onComplete={async () => { setRescheduling(undefined); await onRescheduled(); }} />
                  )}
                </div>

                {/* Right: Actions & Pricing */}
                <div className="flex flex-row md:flex-col items-center md:items-end justify-between md:justify-start gap-3 border-t md:border-t-0 md:border-l border-borderMuted pt-3 md:pt-0 md:pl-5 shrink-0">
                  <div className="text-left md:text-right">
                    <div className="text-[10px] font-bold text-slateText-muted uppercase">Estimated Fee</div>
                    <div className="text-lg font-black text-slateText-main">
                      {typeof req.priceEstimate === 'number' ? `₹${req.priceEstimate}` : (req.quotationTotalMinor ? `₹${Math.round(req.quotationTotalMinor / 100)}` : 'Not set')}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center justify-end gap-2">
                    {req.status === 'requested' && (
                      <>
                        <button
                          onClick={() => onUpdateStatus(req.id, 'accepted')}
                          className="rounded-xl bg-primary px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-primary-dark transition-colors"
                        >
                          Accept Booking
                        </button>
                        <button
                          onClick={() => onUpdateStatus(req.id, 'declined')}
                          className="rounded-xl border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-bold text-rose-700 hover:bg-rose-100 transition-colors"
                        >
                          Decline
                        </button>
                      </>
                    )}

                    {req.status === 'accepted' || req.status === 'scheduled' ? (
                      <>
                        <button onClick={() => onUpdateStatus(req.id, 'professional_travelling')} className={actionButtonClass}>On the way</button>
                        <button onClick={() => onUpdateStatus(req.id, 'in_progress')} className="rounded-xl bg-purple-600 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-purple-700 transition-colors">Start Service</button>
                        <button onClick={() => onUpdateStatus(req.id, 'no_show')} className={actionButtonClass}>No-show</button>
                      </>
                    ) : null}

                    {req.status === 'rescheduled' && (
                      <>
                        <button onClick={() => onUpdateStatus(req.id, 'scheduled')} className={primaryButtonClass}>Accept new time</button>
                        <button onClick={() => onUpdateStatus(req.id, 'cancelled')} className="rounded-xl border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-bold text-rose-700 hover:bg-rose-100 transition-colors">Cancel</button>
                      </>
                    )}

                    {req.status === 'professional_travelling' && (
                      <>
                        <button onClick={() => onUpdateStatus(req.id, 'arrived')} className={primaryButtonClass}>Arrived</button>
                        <button onClick={() => onUpdateStatus(req.id, 'no_show')} className={actionButtonClass}>No-show</button>
                      </>
                    )}

                    {req.status === 'arrived' && (
                      <>
                        <button onClick={() => onUpdateStatus(req.id, 'inspection_completed')} className={primaryButtonClass}>Inspection done</button>
                        <button onClick={() => onUpdateStatus(req.id, 'in_progress')} className="rounded-xl bg-purple-600 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-purple-700 transition-colors">Start Service</button>
                        <button onClick={() => onUpdateStatus(req.id, 'no_show')} className={actionButtonClass}>No-show</button>
                      </>
                    )}

                    {req.status === 'inspection_completed' && (
                      <>
                        <button onClick={() => setQuotationFor(req)} className={primaryButtonClass}>Create quotation</button>
                        <button onClick={() => onUpdateStatus(req.id, 'in_progress')} className="rounded-xl bg-purple-600 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-purple-700 transition-colors">Start Service</button>
                      </>
                    )}

                    {req.status === 'quotation_submitted' && (
                      <>
                        <span className="rounded-xl bg-amber-50 px-3 py-1.5 text-xs font-bold text-amber-700 border border-amber-200">Awaiting customer approval</span>
                        <button onClick={() => setQuotationFor(req)} className={actionButtonClass}>View quote</button>
                      </>
                    )}

                    {req.status === 'quotation_approved' && (
                      <button onClick={() => onUpdateStatus(req.id, 'in_progress')} className="rounded-xl bg-purple-600 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-purple-700 transition-colors">Start Service</button>
                    )}

                    {req.status === 'quotation_rejected' && (
                      <>
                        <button onClick={() => setQuotationFor(req)} className={primaryButtonClass}>Revise quotation</button>
                      </>
                    )}

                    {req.status === 'in_progress' && (
                      <button
                        onClick={() => setCompletionFor(req)}
                        className="rounded-xl bg-emerald-600 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-emerald-700 transition-colors"
                      >
                          Mark complete
                      </button>
                    )}

                    {workingStatuses.includes(req.status) && (
                      <button
                        onClick={() => setAssignFor(req)}
                        className="inline-flex items-center gap-1 rounded-xl border border-borderMuted bg-background px-3 py-1.5 text-xs font-bold text-slateText-main shadow-sm hover:bg-slate-100 transition-colors"
                      >
                        <UserPlus className="h-3.5 w-3.5" /> Assign technician
                      </button>
                    )}

                    {req.status === 'completed' && (
                      <span className="flex items-center space-x-1 text-xs font-bold text-emerald-600">
                        <CheckCircle className="h-4 w-4" />
                        <span>Job Completed</span>
                      </span>
                    )}
                  </div>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {quotationFor && (
        <QuotationForm
          request={quotationFor}
          onClose={() => setQuotationFor(undefined)}
          onSaved={async () => { await onChanged?.(); }}
        />
      )}
      {completionFor && (
        <CompletionEvidenceForm
          request={completionFor}
          onClose={() => setCompletionFor(undefined)}
          onCompleted={async () => {
            await onChanged?.();
            setCompletionFor(undefined);
          }}
        />
      )}
      {assignFor && (
        <AssignTechnicianForm
          request={assignFor}
          team={team}
          onClose={() => setAssignFor(undefined)}
          onAssigned={async () => {
            await onChanged?.();
            setAssignFor(undefined);
          }}
        />
      )}
    </div>
  );
};

function CompletionEvidenceForm({ request, onClose, onCompleted }: {
  request: ServiceRequest;
  onClose: () => void;
  onCompleted: () => Promise<void>;
}) {
  const [urls, setUrls] = useState<string[]>([]);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);

  async function onFiles(files: FileList | null) {
    if (!files?.length) return;
    setUploading(true);
    setError('');
    try {
      const uploaded: string[] = [];
      for (const file of Array.from(files)) {
        const media = await uploadMediaFile(file, 'general');
        const url = media.url || media.public_url;
        if (url) uploaded.push(url);
      }
      setUrls((prev) => [...prev, ...uploaded].slice(0, 6));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Photo upload failed.');
    } finally {
      setUploading(false);
    }
  }

  async function complete() {
    if (pending || !urls.length) return;
    setPending(true);
    setError('');
    try {
      await postCompletionEvidence(request.id, request.businessId, urls);
      await onCompleted();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Unable to record completion evidence.');
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-slate-900/50 sm:items-center sm:p-6" role="dialog" aria-modal="true" aria-label={`Completion evidence for ${request.customerName}`}>
      <div className="w-full max-w-lg rounded-t-2xl bg-surface p-5 shadow-xl sm:rounded-2xl">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h3 className="text-base font-black text-slateText-main">Completion evidence · {request.customerName}</h3>
            <p className="mt-1 text-xs text-slateText-muted">Add photos of the completed work before marking the request complete.</p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg border border-borderMuted px-2.5 py-1 text-xs font-semibold text-slateText-secondary hover:bg-slate-100">Close</button>
        </div>

        <div className="mt-4 space-y-3">
          {urls.length === 0 ? (
            <p className="text-xs text-slateText-muted">No evidence photos yet.</p>
          ) : (
            <div className="flex flex-wrap gap-2">
              {urls.map((url, index) => (
                <span key={`${url}-${index}`} className="inline-flex items-center gap-2 rounded-full bg-emerald-50 px-3 py-1.5 text-xs font-semibold text-emerald-700 border border-emerald-200">
                  Photo {index + 1}
                  <button type="button" aria-label={`Remove photo ${index + 1}`} onClick={() => setUrls((prev) => prev.filter((_, i) => i !== index))} className="text-rose-600">×</button>
                </span>
              ))}
            </div>
          )}

          <label className="inline-flex cursor-pointer items-center gap-2 rounded-xl border border-primary px-4 py-2 text-sm font-bold text-primary hover:bg-blue-50">
            <Camera className="h-4 w-4" />
            {uploading ? 'Uploading…' : 'Add photos'}
            <input type="file" accept="image/png,image/jpeg,image/webp" multiple className="hidden" disabled={uploading || pending} onChange={(e) => void onFiles(e.target.files)} />
          </label>

          {error && <p role="alert" className="rounded-lg bg-rose-50 px-3 py-2 text-xs font-semibold text-rose-700">{error}</p>}

          <div className="flex flex-wrap gap-2 pt-1">
            <button type="button" disabled={!urls.length || pending || uploading} onClick={() => void complete()} className="rounded-xl bg-emerald-600 px-4 py-2 text-sm font-bold text-white shadow-sm hover:bg-emerald-700 disabled:opacity-60">
              {pending ? 'Completing…' : 'Mark complete'}
            </button>
            <button type="button" onClick={onClose} className="rounded-xl border border-borderMuted px-4 py-2 text-sm font-bold text-slateText-main hover:bg-slate-100">Cancel</button>
          </div>
        </div>
      </div>
    </div>
  );
}

function AssignTechnicianForm({ request, team, onClose, onAssigned }: {
  request: ServiceRequest;
  team: TeamMember[];
  onClose: () => void;
  onAssigned: () => Promise<void>;
}) {
  const [members, setMembers] = useState<TeamMember[]>(team);
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);

  React.useEffect(() => {
    let active = true;
    fetchMerchantMembers(request.businessId)
      .then((result) => {
        if (!active) return;
        const rows = (result.members || []).map((m: any) => ({
          id: m.id,
          businessId: m.business_id || request.businessId,
          userId: m.user_id || m.id,
          name: m.display_name || m.name || 'Team member',
          phone: m.phone_e164 || m.phone || '',
          role: m.role || 'staff',
          status: m.status || 'active',
          createdAt: m.created_at || '',
        }));
        if (rows.length) setMembers(rows);
      })
      .catch((reason) => {
        if (active) setError(reason instanceof Error ? reason.message : 'Unable to load team members.');
      });
    return () => { active = false; };
  }, [request.businessId]);

  async function assign(memberId: string) {
    if (pending) return;
    setPending(true);
    setError('');
    try {
      await assignServiceTechnician(request.id, request.businessId, memberId);
      await onAssigned();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Unable to assign technician.');
    } finally {
      setPending(false);
    }
  }

  async function unassign() {
    if (pending) return;
    setPending(true);
    setError('');
    try {
      await unassignServiceTechnician(request.id, request.businessId);
      await onAssigned();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Unable to clear technician.');
    } finally {
      setPending(false);
    }
  }

  const activeMembers = members.filter((m) => m.status === 'active');

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-slate-900/50 sm:items-center sm:p-6" role="dialog" aria-modal="true" aria-label={`Assign technician for ${request.customerName}`}>
      <div className="w-full max-w-lg rounded-t-2xl bg-surface p-5 shadow-xl sm:rounded-2xl">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h3 className="text-base font-black text-slateText-main">Assign technician · {request.customerName}</h3>
            <p className="mt-1 text-xs text-slateText-muted">Choose the owner or team member responsible for this job.</p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg border border-borderMuted px-2.5 py-1 text-xs font-semibold text-slateText-secondary hover:bg-slate-100">Close</button>
        </div>

        {request.assignedMemberId && (
          <div className="mt-4 flex items-center justify-between gap-3 rounded-xl bg-blue-50 px-3 py-2.5">
            <p className="text-xs font-semibold text-slateText-main">Currently assigned: {request.assignedMemberName || request.assignedMemberId}</p>
            <button type="button" disabled={pending} onClick={() => void unassign()} className="rounded-lg border border-borderMuted bg-white px-2.5 py-1 text-xs font-bold text-slateText-main disabled:opacity-60">Unassign</button>
          </div>
        )}

        <div className="mt-4 space-y-2">
          <h4 className="text-sm font-bold text-slateText-main">Team members</h4>
          {activeMembers.length === 0 ? (
            <p className="text-xs text-slateText-muted">No team members found.</p>
          ) : (
            activeMembers.map((member) => {
              const assigned = member.userId === request.assignedMemberId;
              return (
                <div key={member.id} className="flex items-center justify-between gap-3 rounded-xl border border-borderMuted px-3 py-2.5">
                  <div className="min-w-0">
                    <p className="truncate text-sm font-semibold text-slateText-main">{member.name}</p>
                    <p className="text-xs text-slateText-muted">{member.phone} · {member.role}</p>
                  </div>
                  {assigned ? (
                    <span className="rounded-full bg-blue-100 px-2.5 py-1 text-[11px] font-bold text-blue-700">Assigned</span>
                  ) : (
                    <button type="button" disabled={pending} onClick={() => void assign(member.userId)} className="rounded-lg bg-primary px-3 py-1.5 text-xs font-bold text-white hover:bg-primary-dark disabled:opacity-60">Assign</button>
                  )}
                </div>
              );
            })
          )}
        </div>

        {error && <p role="alert" className="mt-3 rounded-lg bg-rose-50 px-3 py-2 text-xs font-semibold text-rose-700">{error}</p>}
      </div>
    </div>
  );
}
