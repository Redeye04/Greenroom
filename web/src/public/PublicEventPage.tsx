import { useEffect, useState } from "react";
import { Calendar, ExternalLink, MapPin, Monitor, Receipt, Sparkles, Users } from "lucide-react";
import { apiFetch, formatMoney, formatTime, PublicSnapshot } from "../api";

export function PublicEventPage({ slug, kiosk = false }: { slug: string; kiosk?: boolean }) {
  const [snap, setSnap] = useState<PublicSnapshot | null>(null);
  const [version, setVersion] = useState<number>(1);
  const [error, setError] = useState<string>("");

  useEffect(() => {
    apiFetch<{ snapshot: PublicSnapshot; version: number }>(`/api/v1/public/${slug}`)
      .then((res) => {
        setSnap(res.snapshot);
        setVersion(res.version);
      })
      .catch((e) => setError(e.message));
  }, [slug]);

  if (error) {
    return (
      <div className="min-h-screen flex items-center justify-center p-6 bg-stone-50">
        <div className="max-w-md w-full rounded-2xl border border-stone-200 bg-white p-8 text-center shadow-sm">
          <p className="text-sm font-medium text-emerald-700 mb-2">Greenroom Event Page</p>
          <h1 className="text-xl font-semibold text-stone-900">Curtain Not Lifted Yet</h1>
          <p className="text-sm text-stone-600 mt-2">{error}</p>
          <a href="/" className="mt-6 inline-block text-sm font-medium text-emerald-700 hover:underline">
            ← Back to Greenroom Workspace
          </a>
        </div>
      </div>
    );
  }

  if (!snap) {
    return <div className="min-h-screen flex items-center justify-center text-stone-500">Loading event page...</div>;
  }

  const accent = snap.theme.accent_color || "#15803d";

  // Live Kiosk "Now & Next" Screen for Venue TVs & Projectors
  if (kiosk) {
    const items = snap.schedule || [];
    const liveItem = items.find((i) => i.status === "live") || items[0];
    const nextIdx = liveItem ? items.findIndex((i) => i.id === liveItem.id) + 1 : 0;
    const upNext = items.slice(nextIdx, nextIdx + 3);
    return (
      <div className="min-h-screen bg-stone-950 text-white p-8 md:p-14 flex flex-col justify-between">
        <div className="flex items-center justify-between border-b border-stone-800 pb-6">
          <div>
            <span className="text-xs uppercase tracking-widest text-emerald-400 font-semibold">Live Venue Display · Now &amp; Next</span>
            <h1 className="text-3xl md:text-5xl font-bold mt-1">{snap.event.name}</h1>
          </div>
          <a
            href={`/p/${slug}`}
            className="text-xs px-3 py-1.5 rounded-full border border-stone-700 text-stone-300 hover:bg-stone-800"
          >
            Exit Kiosk
          </a>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8 my-8 flex-1 items-center">
          <div className="lg:col-span-2 rounded-3xl p-8 md:p-12 border border-emerald-500/40 bg-emerald-950/30">
            <span className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-emerald-500/20 text-emerald-300 text-sm font-semibold">
              <span className="h-2.5 w-2.5 rounded-full bg-emerald-400 animate-pulse" />
              HAPPENING NOW
            </span>
            {liveItem ? (
              <>
                <h2 className="text-4xl md:text-6xl font-bold mt-4 leading-tight">{liveItem.title}</h2>
                <p className="text-xl text-stone-300 mt-4">{liveItem.public_description}</p>
                <div className="mt-6 flex flex-wrap gap-4 text-lg text-emerald-300 font-medium">
                  <span>{formatTime(liveItem.starts_at)} ({liveItem.duration_minutes} min)</span>
                  <span>·</span>
                  <span>{liveItem.room}</span>
                  {liveItem.speaker && (
                    <>
                      <span>·</span>
                      <span>{liveItem.speaker}</span>
                    </>
                  )}
                </div>
              </>
            ) : (
              <p className="text-2xl text-stone-400 mt-4">No schedule sessions published yet.</p>
            )}
          </div>

          <div className="space-y-4">
            <h3 className="text-sm uppercase tracking-wider text-stone-400 font-semibold">Up Next</h3>
            {upNext.map((item) => (
              <div key={item.id} className="rounded-2xl bg-stone-900 border border-stone-800 p-5">
                <div className="text-sm text-emerald-400 font-medium">
                  {formatTime(item.starts_at)} · {item.room}
                </div>
                <div className="text-xl font-semibold mt-1">{item.title}</div>
                {item.speaker && <div className="text-sm text-stone-400 mt-1">{item.speaker}</div>}
              </div>
            ))}
          </div>
        </div>

        <div className="flex items-center justify-between text-sm text-stone-500 border-t border-stone-800 pt-4">
          <span>{snap.event.venue_name} {snap.event.city && `· ${snap.event.city}`}</span>
          <span>Powered by Greenroom Open Event Spec v{snap.spec_version}</span>
        </div>
      </div>
    );
  }

  const themeBg =
    snap.theme.preset === "vibrant"
      ? "bg-gradient-to-b from-amber-50/70 via-white to-emerald-50/40"
      : snap.theme.preset === "minimal"
      ? "bg-white"
      : "bg-[#f6f8f6]";

  return (
    <div className={`min-h-screen ${themeBg} text-stone-900`}>
      <div className="max-w-4xl mx-auto px-5 py-10 space-y-8">
        {/* Top bar */}
        <div className="flex items-center justify-between text-xs text-stone-500">
          <a href="/" className="hover:text-stone-900 font-medium">← Backstage Workspace</a>
          <div className="flex items-center gap-3">
            <a
              href={`/p/${slug}/kiosk`}
              className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-white border border-stone-200 hover:border-stone-300 text-stone-700 font-medium"
            >
              <Monitor className="h-3.5 w-3.5" />
              Kiosk "Now &amp; Next"
            </a>
            <span>Published v{version}</span>
          </div>
        </div>

        {/* Hero */}
        <header
          className="rounded-3xl bg-white border border-stone-200 p-8 md:p-10 shadow-sm"
          style={{ borderTopWidth: "6px", borderTopColor: accent }}
        >
          <span
            className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full text-xs font-semibold uppercase tracking-wide"
            style={{ backgroundColor: `${accent}18`, color: accent }}
          >
            <Sparkles className="h-3.5 w-3.5" />
            {snap.event.stage}
          </span>
          <h1 className="text-3xl md:text-4xl font-bold tracking-tight text-stone-900 mt-4">{snap.event.name}</h1>
          {snap.event.tagline && <p className="text-lg text-stone-600 mt-2">{snap.event.tagline}</p>}

          <div className="mt-6 flex flex-wrap gap-5 text-sm text-stone-700">
            {snap.event.starts_at && (
              <div className="flex items-center gap-2">
                <Calendar className="h-4 w-4 text-stone-400" />
                <span>{new Date(snap.event.starts_at).toLocaleDateString(undefined, { dateStyle: "long" })}</span>
              </div>
            )}
            {snap.event.venue_name && (
              <div className="flex items-center gap-2">
                <MapPin className="h-4 w-4 text-stone-400" />
                <span>
                  {snap.event.venue_name}
                  {snap.event.city ? `, ${snap.event.city}` : ""}
                </span>
              </div>
            )}
          </div>

          {snap.event.description && <p className="mt-5 text-stone-700 leading-relaxed">{snap.event.description}</p>}

          {(snap.event.external_links?.discord || snap.event.external_links?.devpost) && (
            <div className="mt-6 flex flex-wrap gap-3">
              {snap.event.external_links.discord && (
                <a
                  href={snap.event.external_links.discord}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl text-sm font-medium text-white shadow-sm"
                  style={{ backgroundColor: accent }}
                >
                  Join Community Discord <ExternalLink className="h-3.5 w-3.5" />
                </a>
              )}
              {snap.event.external_links.devpost && (
                <a
                  href={snap.event.external_links.devpost}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl text-sm font-medium border border-stone-200 bg-white hover:bg-stone-50"
                >
                  Submit on Devpost <ExternalLink className="h-3.5 w-3.5" />
                </a>
              )}
            </div>
          )}
        </header>

        {/* Announcements */}
        {snap.announcements && snap.announcements.length > 0 && (
          <section className="space-y-3">
            <h2 className="text-lg font-semibold text-stone-900">Latest Announcements</h2>
            {snap.announcements.map((a) => (
              <div key={a.id} className="rounded-2xl bg-white border border-stone-200 p-5">
                <div className="font-semibold text-stone-900">{a.title}</div>
                <p className="text-sm text-stone-600 mt-1">{a.body}</p>
              </div>
            ))}
          </section>
        )}

        {/* Public Schedule (Cue) */}
        {snap.schedule && snap.schedule.length > 0 && (
          <section className="space-y-3">
            <h2 className="text-lg font-semibold text-stone-900">Event Schedule</h2>
            <div className="space-y-2.5">
              {snap.schedule.map((item) => (
                <div key={item.id} className="rounded-2xl bg-white border border-stone-200 p-5 flex flex-col md:flex-row md:items-start gap-4">
                  <div className="md:w-36 shrink-0">
                    <div className="text-sm font-semibold text-stone-900">{formatTime(item.starts_at)}</div>
                    <div className="text-xs text-stone-500">{item.duration_minutes} min · {item.room}</div>
                  </div>
                  <div className="flex-1">
                    <div className="font-semibold text-stone-900">{item.title}</div>
                    {item.speaker && <div className="text-xs text-stone-500 mt-0.5">{item.speaker}</div>}
                    {item.public_description && <p className="text-sm text-stone-600 mt-1.5">{item.public_description}</p>}
                  </div>
                </div>
              ))}
            </div>
          </section>
        )}

        {/* Public Docs & FAQs */}
        {snap.public_docs && snap.public_docs.length > 0 && (
          <section className="space-y-3">
            <h2 className="text-lg font-semibold text-stone-900">Guide &amp; FAQs</h2>
            {snap.public_docs.map((d) => (
              <div key={d.id} className="rounded-2xl bg-white border border-stone-200 p-6">
                <div className="text-xs font-medium text-stone-500 uppercase tracking-wide">{d.folder}</div>
                <h3 className="text-base font-semibold text-stone-900 mt-0.5">{d.title}</h3>
                <pre className="mt-3 text-sm text-stone-700 whitespace-pre-wrap font-sans leading-relaxed">{d.body_markdown}</pre>
              </div>
            ))}
          </section>
        )}

        {/* Hosts */}
        {snap.hosts && snap.hosts.length > 0 && (
          <section className="space-y-3">
            <h2 className="text-lg font-semibold text-stone-900 flex items-center gap-2">
              <Users className="h-4 w-4 text-stone-400" />
              Organizing Team
            </h2>
            <div className="grid sm:grid-cols-2 gap-3">
              {snap.hosts.map((h, i) => (
                <div key={i} className="rounded-2xl bg-white border border-stone-200 p-4">
                  <div className="font-semibold text-stone-900">{h.display_name}</div>
                  <div className="text-xs font-medium text-emerald-700 mt-0.5">{h.role_label}</div>
                  {h.bio && <p className="text-xs text-stone-600 mt-1.5">{h.bio}</p>}
                </div>
              ))}
            </div>
          </section>
        )}

        {/* Optional Transparent Budget (Sanitized summary ONLY) */}
        {snap.transparent_budget && (
          <section className="space-y-3">
            <h2 className="text-lg font-semibold text-stone-900 flex items-center gap-2">
              <Receipt className="h-4 w-4 text-stone-400" />
              Transparent Budget
            </h2>
            <div className="rounded-2xl bg-white border border-stone-200 p-6 space-y-4">
              <div className="flex flex-wrap gap-6 text-sm">
                <div>
                  <div className="text-stone-500 text-xs">Total Budget</div>
                  <div className="text-lg font-semibold">
                    {formatMoney(snap.transparent_budget.total_budget_cents, snap.transparent_budget.currency)}
                  </div>
                </div>
                <div>
                  <div className="text-stone-500 text-xs">Total Spent</div>
                  <div className="text-lg font-semibold text-emerald-700">
                    {formatMoney(snap.transparent_budget.total_spent_cents, snap.transparent_budget.currency)}
                  </div>
                </div>
              </div>
              <div className="divide-y divide-stone-100 border-t border-stone-100 pt-2">
                {snap.transparent_budget.sanitized_entries.map((row, idx) => (
                  <div key={idx} className="py-2.5 flex items-center justify-between text-sm">
                    <div>
                      <span className="font-medium text-stone-900">{row.merchant}</span>
                      <span className="text-stone-500"> · {row.category}</span>
                      {row.memo && <div className="text-xs text-stone-500">{row.memo}</div>}
                    </div>
                    <div className="font-medium text-stone-800">{formatMoney(row.amount_cents, row.currency)}</div>
                  </div>
                ))}
              </div>
              <p className="text-xs text-stone-400">
                Sanitized public ledger only. Volunteer names, receipts, and payout details remain strictly private in Finance Only.
              </p>
            </div>
          </section>
        )}

        <footer className="text-center text-xs text-stone-400 pt-6">
          Published with Greenroom · Open Event Spec v{snap.spec_version}
        </footer>
      </div>
    </div>
  );
}
