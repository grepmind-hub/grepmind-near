'use client';

import { useState } from 'react';
import { Loader2, ShieldAlert, Star, X } from 'lucide-react';
import { api, apiErrorMessage } from '@/lib/api';
import { useAppUI } from '@/lib/store';

export function RateReviewModal({
  requestId,
  title,
  businessName,
  isHealthcare = false,
  onClose,
  onSubmitted,
}: {
  requestId: string;
  title: string;
  businessName?: string;
  isHealthcare?: boolean;
  onClose: () => void;
  onSubmitted: (requestId: string) => void;
}) {
  const { t, toast } = useAppUI();
  const [rating, setRating] = useState(5);
  const [hoverRating, setHoverRating] = useState(0);
  const [comment, setComment] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (rating < 1 || rating > 5) {
      setError(t('Please select 1 to 5 stars.', 'ଦୟାକରି ୧ ରୁ ୫ ଷ୍ଟାର୍ ବାଛନ୍ତୁ।'));
      return;
    }
    setSubmitting(true);
    setError('');
    try {
      await api.post(`/requests/${requestId}/review`, {
        rating,
        comment: comment.trim(),
      });
      toast(t('Thank you! Your review has been submitted.', 'ଧନ୍ୟବାଦ! ଆପଣଙ୍କ ମତାମତ ସେଭ୍ ହୋଇଛି।'), 'success');
      onSubmitted(requestId);
      onClose();
    } catch (err) {
      const msg = apiErrorMessage(err, t('Could not submit review.', 'ମତାମତ ପଠାଯାଇପାରିଲା ନାହିଁ।'));
      setError(msg);
    } finally {
      setSubmitting(false);
    }
  }

  const activeStars = hoverRating || rating;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-label={t('Rate & Review', 'ମତାମତ ଦିଅନ୍ତୁ')}
      onClick={onClose}
    >
      <form
        className="animate-scale-in w-full max-w-md rounded-3xl border border-teal-100 bg-white p-6 shadow-2xl dark:border-slate-700 dark:bg-[#0F1E2E]"
        onClick={(e) => e.stopPropagation()}
        onSubmit={(e) => void handleSubmit(e)}
      >
        <div className="flex items-start justify-between gap-2">
          <div>
            <h2 className="text-lg font-extrabold text-slate-900 dark:text-white">
              {t('Rate & Review', 'ମତାମତ ଦିଅନ୍ତୁ')}
            </h2>
            <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
              {title}
              {businessName ? ` · ${businessName}` : ''}
            </p>
          </div>
          <button
            type="button"
            aria-label="Close review modal"
            onClick={onClose}
            className="rounded-full p-1.5 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <X size={18} />
          </button>
        </div>

        {/* Interactive 5-Star Selector */}
        <div className="mt-5 flex items-center justify-center gap-2">
          {[1, 2, 3, 4, 5].map((star) => (
            <button
              key={star}
              type="button"
              aria-label={`${star} star${star > 1 ? 's' : ''}`}
              onMouseEnter={() => setHoverRating(star)}
              onMouseLeave={() => setHoverRating(0)}
              onClick={() => setRating(star)}
              className="rounded-full p-1 transition-transform hover:scale-110 active:scale-95"
            >
              <Star
                size={30}
                className={
                  star <= activeStars
                    ? 'fill-amber-400 text-amber-400'
                    : 'text-slate-300 dark:text-slate-600'
                }
              />
            </button>
          ))}
        </div>
        <p className="mt-1 text-center text-xs font-bold text-teal dark:text-teal-300">
          {rating} / 5
        </p>

        {isHealthcare && (
          <p className="mt-3 flex items-start gap-2 rounded-xl border border-sky-200 bg-sky-50/70 px-3 py-2 text-[11px] font-medium text-sky-900 dark:border-sky-800/40 dark:bg-sky-950/30 dark:text-sky-200">
            <ShieldAlert size={14} className="mt-0.5 shrink-0 text-sky-600" />
            <span>
              {t(
                'For your privacy, please do not include personal medical diagnoses or sensitive health details.',
                'ଆପଣଙ୍କ ଗୋପନୀୟତା ପାଇଁ ଦୟାକରି ବ୍ୟକ୍ତିଗତ ସ୍ୱାସ୍ଥ୍ୟ କିମ୍ବା ରୋଗ ବିଷୟରେ ଲେଖନ୍ତୁ ନାହିଁ।',
              )}
            </span>
          </p>
        )}

        <label className="mt-4 block">
          <div className="mb-1 flex items-center justify-between text-xs font-bold text-slate-600 dark:text-slate-300">
            <span>{t('Your experience (optional)', 'ଆପଣଙ୍କ ଅନୁଭୂତି (ଇଚ୍ଛାଧୀନ)')}</span>
            <span className="font-normal text-slate-400">{comment.length}/1000</span>
          </div>
          <textarea
            rows={3}
            maxLength={1000}
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder={t(
              'Share service punctuality, quality or cleanliness…',
              'ସେବାର ଗୁଣବତ୍ତା ଏବଂ ସମୟାନୁବର୍ତ୍ତିତା ବିଷୟରେ ଲେଖନ୍ତୁ…',
            )}
            className="w-full rounded-2xl border border-slate-200 bg-slate-50 p-3 text-sm text-slate-900 outline-none focus:border-teal focus:bg-white dark:border-slate-700 dark:bg-[#09131E] dark:text-white"
          />
        </label>

        {error && (
          <p className="mt-3 rounded-xl border border-rose-200 bg-rose-50 px-3 py-2 text-xs font-semibold text-rose-700 dark:border-rose-900/50 dark:bg-rose-950/40 dark:text-rose-200">
            {error}
          </p>
        )}

        <div className="mt-5 flex gap-2">
          <button
            type="button"
            onClick={onClose}
            className="rounded-full border border-slate-200 px-4 py-2.5 text-xs font-bold text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
          >
            {t('Cancel', 'ବାତିଲ୍')}
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="metallic-btn flex-1 rounded-full py-2.5 text-sm font-extrabold text-white disabled:opacity-50"
          >
            {submitting ? <Loader2 size={16} className="mx-auto animate-spin" /> : t('Submit Review', 'ମତାମତ ପଠାନ୍ତୁ')}
          </button>
        </div>
      </form>
    </div>
  );
}
