import { FormEvent, useEffect, useState } from "react";
import { AlertTriangle, Camera, CheckCircle2, Clock, Lock, ShieldCheck, WifiOff } from "lucide-react";
import { apiFetch, CueItem, formatMoney, formatTime } from "../api";
import { PrivacyBadge } from "../components/PrivacyBadge";

// 1. Zero-Login Mobile Receipt Drop Form (/drop/:token)
export function ReceiptDropView({ token }: { token: string }) {
  const [info, setInfo] = useState<{
    event_name: string;
    currency: string;
    label: string;
    buckets: Array<{ id: string; name: string }>;
  } | null>(null);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [receiptFile, setReceiptFile] = useState<File | null>(null);
  const [result, setResult] = useState<{
    entry_id: string;
    status: string;
    duplicate_warning: boolean;
    status_path: string;
  } | null>(null);

  const [form, setForm] = useState({
    merchant: "",
    amount: "",
    bucket_id: "",
    memo: "",
    submitter_name: "",
    submitter_email: "",
    payout_details: "",
  });

  useEffect(() => {
    apiFetch<{
      event_name: string;
      currency: string;
      label: string;
      buckets: Array<{ id: string; name: string }>;
    }>(`/api/v1/drop/${token}`)
      .then((res) => {
        setInfo(res);
        if (res.buckets[0]) {
          setForm((f) => ({ ...f, bucket_id: res.buckets[0].id }));
        }
      })
      .catch((e) => setError(e.message));
  }, [token]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError("");
    try {
      const fd = new FormData();
      Object.entries(form).forEach(([k, v]) => fd.append(k, v));
      if (receiptFile) fd.append("receipt", receiptFile);
      const res = await apiFetch<{
        entry_id: string;
        status: string;
        duplicate_warning: boolean;
        status_path: string;
      }>(`/api/v1/drop/${token}/submit`, { method: "POST", body: fd });
      setResult(res);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setSubmitting(false);
    }
  }

  if (error && !info) {
    return (
      <div className="min-h-screen flex items-center justify-center p-5 bg-stone-50">
        <div className="max-w-md w-full bg-white rounded-2xl border border-stone-200 p-6 text-center">
          <h1 className="text-lg font-semibold">Receipt Drop Link Unavailable</h1>
          <p className="text-sm text-stone-600 mt-2">{error}</p>
        </div>
      </div>
    );
  }

  if (result) {
    const fullStatusUrl = `${window.location.origin}${result.status_path}`;
    return (
      <div className="min-h-screen bg-[#f7f9f7] flex items-center justify-center p-5">
        <div className="max-w-md w-full bg-white rounded-3xl border border-stone-200 p-7 shadow-sm space-y-4">
          <div className="h-12 w-12 rounded-2xl bg-emerald-50 text-emerald-700 flex items-center justify-center">
            <CheckCircle2 className="h-6 w-6" />
          </div>
          <h1 className="text-xl font-bold text-stone-900">Receipt Dropped!</h1>
          <p className="text-sm text-stone-600">
            Your claim is now in the Treasurer's inbox. Bookmark your private status link below so you can check when it gets approved and paid.
          </p>
          {result.duplicate_warning && (
            <div className="rounded-xl bg-amber-50 border border-amber-200 p-3 text-xs text-amber-800 flex items-start gap-2">
              <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" />
              <span>Heads up: this receipt photo looks similar to an earlier upload. The Treasurer will verify it.</span>
            </div>
          )}
          <div className="rounded-xl bg-stone-50 border border-stone-200 p-3">
            <div className="text-xs font-medium text-stone-500">Your Private Reimbursement Status Link</div>
            <a href={result.status_path} className="text-sm font-medium text-emerald-700 break-all hover:underline mt-1 block">
              {fullStatusUrl}
            </a>
          </div>
          <button
            onClick={() => {
              setResult(null);
              setReceiptFile(null);
              setForm((f) => ({ ...f, merchant: "", amount: "", memo: "" }));
            }}
            className="w-full py-2.5 rounded-xl bg-emerald-700 text-white text-sm font-medium hover:bg-emerald-800"
          >
            Drop Another Receipt
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-[#f7f9f7] py-8 px-4">
      <div className="max-w-md mx-auto bg-white rounded-3xl border border-stone-200 p-6 shadow-sm space-y-5">
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-emerald-700">Greenroom Receipt Drop</span>
            <PrivacyBadge level="finance" compact />
          </div>
          <h1 className="text-xl font-bold text-stone-900">{info?.event_name || "Loading..."}</h1>
          <p className="text-xs text-stone-500">
            No login needed. Your receipt photo and payout details go strictly to the Treasurer &amp; Organizer—never to the public Event Page.
          </p>
        </div>

        {error && <div className="rounded-xl bg-red-50 border border-red-200 text-red-700 p-3 text-xs">{error}</div>}

        <form onSubmit={onSubmit} className="space-y-4">
          <label className="block border-2 border-dashed border-stone-300 rounded-2xl p-5 text-center cursor-pointer hover:border-emerald-500 bg-stone-50/70">
            <Camera className="h-6 w-6 mx-auto text-emerald-700 mb-1.5" />
            <div className="text-sm font-medium text-stone-800">
              {receiptFile ? receiptFile.name : "Snap or Upload Receipt Photo / PDF"}
            </div>
            <div className="text-xs text-stone-500 mt-0.5">PNG, JPG, WebP, or PDF (max 10 MB)</div>
            <input
              type="file"
              accept="image/*,application/pdf"
              capture="environment"
              className="hidden"
              onChange={(e) => setReceiptFile(e.target.files?.[0] || null)}
            />
          </label>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-stone-700 mb-1">Merchant / Store *</label>
              <input
                required
                placeholder="e.g., SliceLab Pizza"
                value={form.merchant}
                onChange={(e) => setForm({ ...form, merchant: e.target.value })}
                className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-stone-700 mb-1">Amount ({info?.currency || "USD"}) *</label>
              <input
                required
                type="number"
                step="0.01"
                min="0.01"
                placeholder="24.50"
                value={form.amount}
                onChange={(e) => setForm({ ...form, amount: e.target.value })}
                className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-stone-700 mb-1">Budget Bucket</label>
            <select
              value={form.bucket_id}
              onChange={(e) => setForm({ ...form, bucket_id: e.target.value })}
              className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm bg-white"
            >
              {info?.buckets.map((b) => (
                <option key={b.id} value={b.id}>{b.name}</option>
              ))}
            </select>
          </div>

          <div>
            <label className="block text-xs font-medium text-stone-700 mb-1">What was this for?</label>
            <input
              placeholder="e.g., Water bottles for check-in desk"
              value={form.memo}
              onChange={(e) => setForm({ ...form, memo: e.target.value })}
              className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-stone-700 mb-1">Your Name *</label>
              <input
                required
                placeholder="Alex Rivera"
                value={form.submitter_name}
                onChange={(e) => setForm({ ...form, submitter_name: e.target.value })}
                className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-stone-700 mb-1">Email (optional)</label>
              <input
                type="email"
                placeholder="alex@club.org"
                value={form.submitter_email}
                onChange={(e) => setForm({ ...form, submitter_email: e.target.value })}
                className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-stone-700 mb-1">How should we reimburse you? (UPI / Bank / Venmo / Cash)</label>
            <input
              required
              placeholder="e.g., alex@okhdfc or Zelle 555-0192"
              value={form.payout_details}
              onChange={(e) => setForm({ ...form, payout_details: e.target.value })}
              className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
          </div>

          <button
            disabled={submitting}
            type="submit"
            className="w-full py-3 rounded-xl bg-emerald-700 text-white text-sm font-semibold hover:bg-emerald-800 disabled:opacity-50"
          >
            {submitting ? "Uploading securely..." : "Submit Reimbursement Claim"}
          </button>
        </form>
      </div>
    </div>
  );
}

// 2. Private Volunteer Claim Status Link (/claim/:token)
export function ClaimStatusView({ token }: { token: string }) {
  const [data, setData] = useState<{
    event_name: string;
    merchant: string;
    memo: string;
    amount_cents: number;
    currency: string;
    status: string;
    submitter_name: string;
    payment_reference?: string;
    submitted_at: string;
    approved_at?: string;
    paid_at?: string;
  } | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    apiFetch<typeof data>(`/api/v1/claim-status/${token}`)
      .then((res) => setData(res))
      .catch((e) => setError(e.message));
  }, [token]);

  if (error) {
    return (
      <div className="min-h-screen flex items-center justify-center p-5 bg-stone-50">
        <div className="max-w-md w-full bg-white rounded-2xl border p-6 text-center text-sm text-stone-600">{error}</div>
      </div>
    );
  }
  if (!data) {
    return <div className="min-h-screen flex items-center justify-center text-stone-500">Checking claim status...</div>;
  }

  const steps = [
    { key: "new", label: "Submitted" },
    { key: "approved", label: "Approved" },
    { key: "paid", label: "Paid" },
  ];
  const activeIdx = data.status === "paid" ? 2 : data.status === "approved" ? 1 : 0;

  return (
    <div className="min-h-screen bg-[#f7f9f7] flex items-center justify-center p-5">
      <div className="max-w-md w-full bg-white rounded-3xl border border-stone-200 p-7 shadow-sm space-y-5">
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold text-emerald-700 uppercase">Reimbursement Status</span>
          <PrivacyBadge level="finance" compact />
        </div>
        <div>
          <div className="text-xs text-stone-500">{data.event_name}</div>
          <h1 className="text-xl font-bold text-stone-900 mt-0.5">{data.merchant}</h1>
          <div className="text-2xl font-bold text-emerald-700 mt-1">{formatMoney(data.amount_cents, data.currency)}</div>
          {data.memo && <p className="text-sm text-stone-600 mt-1">{data.memo}</p>}
        </div>

        {data.status === "needs_better_photo" ? (
          <div className="rounded-xl bg-amber-50 border border-amber-200 p-4 text-sm text-amber-900">
            <strong>Needs Better Photo:</strong> The Treasurer couldn't read the receipt clearly. Please drop a sharper photo or reach out to your event lead.
          </div>
        ) : (
          <div className="flex items-center justify-between pt-2">
            {steps.map((s, idx) => (
              <div key={s.key} className="flex-1 text-center">
                <div
                  className={`mx-auto h-7 w-7 rounded-full flex items-center justify-center text-xs font-bold ${
                    idx <= activeIdx ? "bg-emerald-700 text-white" : "bg-stone-100 text-stone-400"
                  }`}
                >
                  {idx + 1}
                </div>
                <div className={`text-xs mt-1 font-medium ${idx <= activeIdx ? "text-stone-900" : "text-stone-400"}`}>
                  {s.label}
                </div>
              </div>
            ))}
          </div>
        )}

        {data.payment_reference && (
          <div className="rounded-xl bg-emerald-50 border border-emerald-200 p-3 text-xs text-emerald-900 flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 shrink-0" />
            <span>Payout Reference / UTR: <strong>{data.payment_reference}</strong></span>
          </div>
        )}
      </div>
    </div>
  );
}

// 3. Offline-Ready Crew Cue Sheet (/crew/:token)
export function CrewCueView({ token }: { token: string }) {
  const cacheKey = `greenroom_crew_cue_${token}`;
  const [data, setData] = useState<{
    event_name: string;
    venue_name: string;
    label: string;
    updated_at: string;
    cue: CueItem[];
  } | null>(null);
  const [offline, setOffline] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    apiFetch<typeof data>(`/api/v1/crew/${token}`)
      .then((res) => {
        if (res) {
          setData(res);
          localStorage.setItem(cacheKey, JSON.stringify(res));
          setOffline(false);
        }
      })
      .catch((e) => {
        const cached = localStorage.getItem(cacheKey);
        if (cached) {
          setData(JSON.parse(cached));
          setOffline(true);
        } else {
          setError(e.message);
        }
      });
  }, [token, cacheKey]);

  if (error) {
    return (
      <div className="min-h-screen flex items-center justify-center p-5 bg-stone-50">
        <div className="max-w-md w-full bg-white rounded-2xl border p-6 text-center text-sm text-stone-600">{error}</div>
      </div>
    );
  }
  if (!data) {
    return <div className="min-h-screen flex items-center justify-center text-stone-500">Loading Crew Cue Sheet...</div>;
  }

  return (
    <div className="min-h-screen bg-stone-950 text-stone-100 py-6 px-4">
      <div className="max-w-lg mx-auto space-y-4">
        <div className="flex items-center justify-between">
          <div>
            <span className="text-xs font-semibold uppercase tracking-wider text-emerald-400">Crew Cue Sheet</span>
            <h1 className="text-xl font-bold mt-0.5">{data.event_name}</h1>
            <p className="text-xs text-stone-400">{data.venue_name} · Saved offline automatically</p>
          </div>
          <span className="inline-flex items-center gap-1 rounded-full bg-stone-800 border border-stone-700 px-2.5 py-1 text-xs text-stone-300">
            <Lock className="h-3 w-3" /> Team Only
          </span>
        </div>

        {offline && (
          <div className="rounded-xl bg-amber-950/70 border border-amber-700/60 p-3 text-xs text-amber-200 flex items-center gap-2">
            <WifiOff className="h-4 w-4 shrink-0" />
            <span>Offline mode — showing last synced Crew Cue Sheet.</span>
          </div>
        )}

        <div className="space-y-3">
          {data.cue.map((item) => (
            <div key={item.id} className="rounded-2xl bg-stone-900 border border-stone-800 p-4 space-y-2">
              <div className="flex items-center justify-between text-xs">
                <span className="font-semibold text-emerald-400 flex items-center gap-1">
                  <Clock className="h-3.5 w-3.5" />
                  {formatTime(item.starts_at)} ({item.duration_minutes}m) · {item.room}
                </span>
                {item.is_anchor && (
                  <span className="px-2 py-0.5 rounded-full bg-rose-500/20 text-rose-300 text-[10px] font-semibold">
                    FIXED ANCHOR
                  </span>
                )}
              </div>
              <div className="font-semibold text-base text-white">{item.title}</div>
              {item.public_description && <p className="text-xs text-stone-400">{item.public_description}</p>}
              {item.crew_note && (
                <div className="rounded-xl bg-amber-500/10 border border-amber-500/30 p-3 text-xs text-amber-200">
                  <div className="font-semibold text-amber-300 mb-0.5">Crew Note (Never Public)</div>
                  {item.crew_note}
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
