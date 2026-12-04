BEGIN;

-- The order tax snapshot already references the immutable checkout snapshot.
-- Keeping terms on that checkout avoids copying or backfilling historical orders.
CREATE TABLE public.checkout_commercial_terms (
    checkout_tax_snapshot_id UUID PRIMARY KEY REFERENCES public.checkout_tax_snapshots(id) ON DELETE RESTRICT,
    effective_at TIMESTAMPTZ NOT NULL,
    commission_policy_id UUID REFERENCES public.merchant_commission_policies(id) ON DELETE RESTRICT,
    commission_policy_version INTEGER,
    commission_type TEXT,
    commission_rate BIGINT,
    commercial_commission_policy_id UUID REFERENCES public.commercial_policies(id) ON DELETE RESTRICT,
    commercial_rate_bps BIGINT,
    commercial_flat_minor BIGINT,
    commission_gst_bps BIGINT,
    delivery_policy_id UUID REFERENCES public.commercial_policies(id) ON DELETE RESTRICT,
    platform_fee_policy_id UUID REFERENCES public.commercial_policies(id) ON DELETE RESTRICT,
    handling_fee_policy_id UUID REFERENCES public.commercial_policies(id) ON DELETE RESTRICT,
    CHECK (num_nonnulls(commission_policy_id,commission_policy_version,commission_type,commission_rate) IN (0,4)),
    CHECK (commission_policy_version > 0 AND commission_rate >= 0 AND commission_type IN ('percentage_bps','fixed_minor')),
    CHECK (num_nonnulls(commercial_commission_policy_id,commercial_rate_bps,commercial_flat_minor,commission_gst_bps) IN (0,4)),
    CHECK (commercial_rate_bps BETWEEN 0 AND 10000 AND commercial_flat_minor >= 0 AND commission_gst_bps BETWEEN 0 AND 4000)
);
CREATE TRIGGER checkout_commercial_terms_immutable
    BEFORE UPDATE OR DELETE ON public.checkout_commercial_terms
    FOR EACH ROW EXECUTE FUNCTION public.protect_immutable_tax_snapshot();

GRANT SELECT, INSERT ON public.checkout_commercial_terms TO abashyaka_api;

COMMIT;
