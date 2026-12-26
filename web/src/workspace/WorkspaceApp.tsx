import { FormEvent, useCallback, useEffect, useState } from "react";
import {
  AlertTriangle,
  Archive,
  CalendarClock,
  Check,
  CheckCircle2,
  ClipboardCopy,
  CopyPlus,
  Download,
  ExternalLink,
  FileText,
  FolderOpen,
  Globe,
  Home,
  Link2,
  Lock,
  LogOut,
  Monitor,
  Plus,
  Receipt,
  ShieldCheck,
  Sparkles,
  Users,
  Wallet,
} from "lucide-react";
import {
  apiFetch,
  CapabilityLink,
  CueItem,
  DocRecord,
  DocTemplate,
  EventRecord,
  FinanceEntry,
  FinanceSummary,
  formatMoney,
  formatTime,
  PrepTodo,
  Role,
  SafetyCheck,
  TeamMember,
  User,
} from "../api";
import { PrivacyBadge } from "../components/PrivacyBadge";

type NavTab = "home" | "timeline" | "docs" | "money" | "team" | "event-page";

interface OverviewData {
  event: EventRecord;
  membership: TeamMember;
  todos_total: number;
  todos_completed: number;
  cue_count: number;
  docs_count: number;
  finance_summary: FinanceSummary;
  published: { is_live: boolean; version: number; published_at: string; public_path: string };
  needs_attention: Array<{ kind: string; title: string; tab: NavTab }>;
}

const BUCKET_LABELS: Record<PrepTodo["bucket"], string> = {
  month_before: "Month Before",
  this_week: "This Week",
  day_before: "Day Before",
  after_event: "After Event",
};

const FOLDERS = ["All", "Venue & Safety", "Vendors", "Volunteers", "Sponsors", "General"];

export function WorkspaceApp() {
  const [user, setUser] = useState<User | null>(null);
  const [events, setEvents] = useState<EventRecord[]>([]);
  const [activeEventId, setActiveEventId] = useState<string>("");
  const [tab, setTab] = useState<NavTab>("home");
  const [loadingAuth, setLoadingAuth] = useState(true);
  const [toast, setToast] = useState<string>("");

  // Workspace data
  const [overview, setOverview] = useState<OverviewData | null>(null);
  const [todos, setTodos] = useState<PrepTodo[]>([]);
  const [cues, setCues] = useState<CueItem[]>([]);
  const [docs, setDocs] = useState<DocRecord[]>([]);
  const [templates, setTemplates] = useState<DocTemplate[]>([]);
  const [entries, setEntries] = useState<FinanceEntry[]>([]);
  const [team, setTeam] = useState<TeamMember[]>([]);
  const [links, setLinks] = useState<CapabilityLink[]>([]);
  const [safety, setSafety] = useState<SafetyCheck | null>(null);

  const notify = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast(""), 3500);
  };

  const loadSession = useCallback(async () => {
    setLoadingAuth(true);
    try {
      const me = await apiFetch<{ user: User; events: EventRecord[] }>("/api/v1/auth/me");
      setUser(me.user);
      setEvents(me.events);
      if (me.events.length > 0 && !activeEventId) {
        setActiveEventId(me.events[0].id);
      }
    } catch {
      setUser(null);
    } finally {
      setLoadingAuth(false);
    }
  }, [activeEventId]);

  useEffect(() => {
    loadSession();
  }, [loadSession]);

  const loadEventData = useCallback(async (eventId: string) => {
    if (!eventId) return;
    try {
      const [ov, td, cu, dc, tpl, fin, tm, lnk, pv] = await Promise.all([
        apiFetch<OverviewData>(`/api/v1/workspace/events/${eventId}`),
        apiFetch<PrepTodo[]>(`/api/v1/workspace/events/${eventId}/todos`),
        apiFetch<CueItem[]>(`/api/v1/workspace/events/${eventId}/cue`),
        apiFetch<DocRecord[]>(`/api/v1/workspace/events/${eventId}/docs`),
        apiFetch<DocTemplate[]>(`/api/v1/workspace/templates/docs`),
        apiFetch<FinanceEntry[]>(`/api/v1/finance/events/${eventId}/entries`),
        apiFetch<TeamMember[]>(`/api/v1/workspace/events/${eventId}/team`),
        apiFetch<CapabilityLink[]>(`/api/v1/workspace/events/${eventId}/links`),
        apiFetch<SafetyCheck>(`/api/v1/workspace/events/${eventId}/publish/preview`),
      ]);
      setOverview(ov);
      setTodos(td);
      setCues(cu);
      setDocs(dc);
      setTemplates(tpl);
      setEntries(fin);
      setTeam(tm);
      setLinks(lnk);
      setSafety(pv);
    } catch (e) {
      notify((e as Error).message);
    }
  }, []);

  useEffect(() => {
    if (user && activeEventId) {
      loadEventData(activeEventId);
    }
  }, [user, activeEventId, loadEventData]);

  async function demoSignIn(role: Role) {
    try {
      await apiFetch("/api/v1/auth/demo-login", {
        method: "POST",
        body: JSON.stringify({ role }),
      });
      await loadSession();
      notify(`Signed in as ${role.charAt(0).toUpperCase() + role.slice(1)}`);
    } catch (e) {
      notify((e as Error).message);
    }
  }

  async function signOut() {
    await apiFetch("/api/v1/auth/logout", { method: "POST" });
    setUser(null);
    setOverview(null);
    setActiveEventId("");
  }

  if (loadingAuth) {
    return <div className="min-h-screen flex items-center justify-center text-stone-500">Opening Greenroom...</div>;
  }

  if (!user) {
    return <AuthScreen onSignedIn={loadSession} onDemoLogin={demoSignIn} />;
  }

  const role = overview?.membership.role || "helper";
  const ev = overview?.event;
  const canPublish = role === "organizer";
  const canApproveFinance = role === "organizer" || role === "treasurer";

  const navItems: Array<{ id: NavTab; label: string; icon: typeof Home }> = [
    { id: "home", label: "Home", icon: Home },
    { id: "timeline", label: "Timeline", icon: CalendarClock },
    { id: "docs", label: "Docs", icon: FileText },
    { id: "money", label: "Money", icon: Wallet },
    { id: "team", label: "Team", icon: Users },
    { id: "event-page", label: "Event Page", icon: Globe },
  ];

  return (
    <div className="min-h-screen flex flex-col md:flex-row bg-[#f7f9f7] text-stone-900">
      {/* Sidebar: Calm Six-Item Navigation */}
      <aside className="w-full md:w-64 shrink-0 bg-white border-b md:border-b-0 md:border-r border-stone-200 flex flex-col justify-between p-4">
        <div className="space-y-5">
          <div>
            <div className="flex items-center gap-2.5 px-2">
              <div className="h-8 w-8 rounded-xl bg-emerald-700 text-white flex items-center justify-center font-bold text-sm">
                G
              </div>
              <div>
                <div className="font-bold text-stone-900 leading-tight">Greenroom</div>
                <div className="text-[11px] text-stone-500">Backstage Event OS</div>
              </div>
            </div>

            {events.length > 0 && (
              <div className="mt-4">
                <label className="block text-[11px] font-medium text-stone-400 px-2 mb-1 uppercase tracking-wider">
                  Active Event
                </label>
                <select
                  value={activeEventId}
                  onChange={(e) => setActiveEventId(e.target.value)}
                  className="w-full rounded-xl border border-stone-200 bg-stone-50 px-3 py-2 text-sm font-medium text-stone-800"
                >
                  {events.map((e) => (
                    <option key={e.id} value={e.id}>{e.name}</option>
                  ))}
                </select>
              </div>
            )}
          </div>

          <nav className="flex md:flex-col gap-1 overflow-x-auto">
            {navItems.map((item) => {
              const Icon = item.icon;
              const active = tab === item.id;
              return (
                <button
                  key={item.id}
                  onClick={() => setTab(item.id)}
                  className={`flex items-center gap-2.5 px-3 py-2.5 rounded-xl text-sm font-medium transition whitespace-nowrap ${
                    active
                      ? "bg-emerald-50 text-emerald-800 border border-emerald-200/70"
                      : "text-stone-600 hover:bg-stone-50 hover:text-stone-900"
                  }`}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  {item.label}
                </button>
              );
            })}
          </nav>
        </div>

        {/* Bottom: Active Human Role + Quick Demo Switcher */}
        <div className="pt-4 mt-4 border-t border-stone-100 space-y-3">
          <div className="px-2">
            <div className="text-xs font-semibold text-stone-900">{user.display_name}</div>
            <div className="text-[11px] text-stone-500 capitalize">
              Team Role: <span className="font-semibold text-emerald-700">{role}</span>
            </div>
          </div>
          <div className="bg-stone-50 rounded-xl p-2 border border-stone-200/70">
            <div className="text-[10px] font-semibold uppercase tracking-wider text-stone-400 px-1 mb-1.5">
              Try Another Role
            </div>
            <div className="grid grid-cols-3 gap-1">
              {(["organizer", "treasurer", "helper"] as Role[]).map((r) => (
                <button
                  key={r}
                  onClick={() => demoSignIn(r)}
                  className={`text-[11px] py-1 rounded-lg font-medium capitalize ${
                    role === r ? "bg-emerald-700 text-white" : "bg-white border border-stone-200 text-stone-600 hover:bg-stone-100"
                  }`}
                >
                  {r}
                </button>
              ))}
            </div>
          </div>
          <button
            onClick={signOut}
            className="w-full flex items-center justify-center gap-1.5 text-xs text-stone-500 hover:text-stone-900 py-1.5"
          >
            <LogOut className="h-3.5 w-3.5" /> Sign Out
          </button>
        </div>
      </aside>

      {/* Main Content Canvas */}
      <main className="flex-1 p-5 md:p-8 max-w-6xl w-full mx-auto space-y-6">
        {toast && (
          <div className="fixed bottom-5 right-5 z-50 rounded-2xl bg-stone-900 text-white px-4 py-3 text-sm shadow-lg flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 text-emerald-400" />
            {toast}
          </div>
        )}

        {!overview || !ev ? (
          <div className="rounded-2xl bg-white border border-stone-200 p-8 text-center text-stone-500">
            Loading workspace...
          </div>
        ) : (
          <>
            {tab === "home" && (
              <HomeView
                overview={overview}
                canPublish={canPublish}
                onJump={setTab}
                onNotify={notify}
                onStageChange={async (stage) => {
                  await apiFetch(`/api/v1/workspace/events/${ev.id}`, {
                    method: "PATCH",
                    body: JSON.stringify({ stage }),
                  });
                  await loadEventData(ev.id);
                  notify(`Event moved to ${stage}`);
                }}
              />
            )}

            {tab === "timeline" && (
              <TimelineView
                eventId={ev.id}
                todos={todos}
                cues={cues}
                canCascade={canPublish}
                onRefresh={() => loadEventData(ev.id)}
                onNotify={notify}
              />
            )}

            {tab === "docs" && (
              <DocsView
                eventId={ev.id}
                docs={docs}
                templates={templates}
                canPublish={canPublish}
                onRefresh={() => loadEventData(ev.id)}
                onNotify={notify}
              />
            )}

            {tab === "money" && (
              <MoneyView
                event={ev}
                role={role}
                summary={overview.finance_summary}
                entries={entries}
                canApprove={canApproveFinance}
                onRefresh={() => loadEventData(ev.id)}
                onNotify={notify}
              />
            )}

            {tab === "team" && (
              <TeamAndWrapUpView
                event={ev}
                members={team}
                links={links}
                canManage={canPublish}
                canExport={canApproveFinance}
                onRefresh={() => loadEventData(ev.id)}
                onCloned={async (newEv) => {
                  await loadSession();
                  setActiveEventId(newEv.id);
                  setTab("home");
                  notify(`Cloned "${newEv.name}" cleanly with zero past receipts or PII!`);
                }}
                onNotify={notify}
              />
            )}

            {tab === "event-page" && (
              <EventPageView
                event={ev}
                published={overview.published}
                safety={safety}
                canPublish={canPublish}
                onRefresh={() => loadEventData(ev.id)}
                onNotify={notify}
              />
            )}
          </>
        )}
      </main>
    </div>
  );
}

// --- Sign In Screen ---
function AuthScreen({
  onSignedIn,
  onDemoLogin,
}: {
  onSignedIn: () => Promise<void>;
  onDemoLogin: (role: Role) => Promise<void>;
}) {
  const [email, setEmail] = useState("maya@hackvalley.org");
  const [password, setPassword] = useState("greenroom");
  const [error, setError] = useState("");

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      await apiFetch("/api/v1/auth/login", {
        method: "POST",
        body: JSON.stringify({ email, password }),
      });
      await onSignedIn();
    } catch (err) {
      setError((err as Error).message);
    }
  }

  return (
    <div className="min-h-screen bg-[#f5f8f5] flex items-center justify-center p-5">
      <div className="max-w-md w-full bg-white rounded-3xl border border-stone-200 p-8 shadow-sm space-y-6">
        <div className="space-y-2">
          <div className="h-11 w-11 rounded-2xl bg-emerald-700 text-white flex items-center justify-center font-bold text-lg">
            G
          </div>
          <h1 className="text-2xl font-bold text-stone-900">Welcome to Greenroom</h1>
          <p className="text-sm text-stone-600">
            The calm backstage workspace for your event—docs, Cue schedules, receipts, and your live Event Page in one place.
          </p>
        </div>

        <div className="rounded-2xl bg-emerald-50/70 border border-emerald-200/80 p-4 space-y-2.5">
          <div className="text-xs font-semibold text-emerald-900">
            Instant Tour: HackValley 2026 Sample Workspace
          </div>
          <p className="text-xs text-emerald-800/80">
            Jump straight in as any of the three human roles to see Greenroom's privacy boundaries in action:
          </p>
          <div className="grid grid-cols-3 gap-2">
            {(["organizer", "treasurer", "helper"] as Role[]).map((r) => (
              <button
                key={r}
                onClick={() => onDemoLogin(r)}
                className="py-2 rounded-xl bg-emerald-700 text-white text-xs font-semibold capitalize hover:bg-emerald-800"
              >
                {r}
              </button>
            ))}
          </div>
        </div>

        <form onSubmit={onSubmit} className="space-y-3 pt-2 border-t border-stone-100">
          {error && <div className="rounded-xl bg-red-50 text-red-700 p-2.5 text-xs">{error}</div>}
          <div>
            <label className="block text-xs font-medium text-stone-600 mb-1">Email</label>
            <input
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-stone-600 mb-1">Password</label>
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
          </div>
          <button type="submit" className="w-full py-2.5 rounded-xl bg-stone-900 text-white text-sm font-medium hover:bg-stone-800">
            Sign In
          </button>
        </form>
      </div>
    </div>
  );
}

// --- 1. HOME COMMAND CENTER ---
function HomeView({
  overview,
  canPublish,
  onJump,
  onNotify,
  onStageChange,
}: {
  overview: OverviewData;
  canPublish: boolean;
  onJump: (t: NavTab) => void;
  onNotify: (m: string) => void;
  onStageChange: (s: EventRecord["stage"]) => Promise<void>;
}) {
  const { event, finance_summary, published, needs_attention } = overview;
  const origin = window.location.origin;
  const daysUntil = event.starts_at
    ? Math.max(0, Math.ceil((new Date(event.starts_at).getTime() - Date.now()) / (1000 * 60 * 60 * 24)))
    : null;

  const copyLink = (label: string, path: string) => {
    navigator.clipboard?.writeText(origin + path);
    onNotify(`Copied ${label} link`);
  };

  const progressPct = overview.todos_total > 0 ? Math.round((overview.todos_completed / overview.todos_total) * 100) : 0;

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="rounded-3xl bg-white border border-stone-200 p-6 md:p-7 flex flex-col md:flex-row md:items-center justify-between gap-4 shadow-sm">
        <div>
          <div className="flex items-center gap-2 flex-wrap">
            <PrivacyBadge level="team" compact />
            {published.is_live && <PrivacyBadge level="public" compact />}
            {daysUntil !== null && (
              <span className="text-xs font-medium text-stone-500">· {daysUntil} days until doors open</span>
            )}
          </div>
          <h1 className="text-2xl md:text-3xl font-bold text-stone-900 mt-2">{event.name}</h1>
          <p className="text-sm text-stone-600 mt-1">{event.venue_name} {event.city && `· ${event.city}`}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <label className="text-xs text-stone-500">Stage:</label>
          <select
            disabled={!canPublish}
            value={event.stage}
            onChange={(e) => onStageChange(e.target.value as EventRecord["stage"])}
            className="rounded-xl border border-stone-200 bg-stone-50 px-3 py-2 text-sm font-semibold capitalize"
          >
            <option value="planning">Planning</option>
            <option value="ready">Ready</option>
            <option value="live">Live</option>
            <option value="wrapped">Wrapped</option>
            <option value="archived">Archived</option>
          </select>
        </div>
      </div>

      {/* One-Tap Copy Chips */}
      <div className="grid sm:grid-cols-3 gap-3">
        <div className="rounded-2xl bg-white border border-stone-200 p-4 flex items-center justify-between gap-3">
          <div>
            <div className="text-xs text-stone-500">Public Event Page</div>
            <a href={published.public_path} target="_blank" rel="noreferrer" className="text-sm font-semibold text-emerald-700 hover:underline flex items-center gap-1">
              /p/{event.slug} <ExternalLink className="h-3.5 w-3.5" />
            </a>
          </div>
          <button
            onClick={() => copyLink("Event Page", published.public_path)}
            className="p-2 rounded-xl bg-stone-50 hover:bg-stone-100 border border-stone-200"
            title="Copy Event Page link"
          >
            <ClipboardCopy className="h-4 w-4 text-stone-600" />
          </button>
        </div>

        <div className="rounded-2xl bg-white border border-stone-200 p-4 flex items-center justify-between gap-3">
          <div>
            <div className="text-xs text-stone-500">Volunteer Receipt Drop</div>
            <a href="/drop/demo-drop-hackvalley-2026" target="_blank" rel="noreferrer" className="text-sm font-semibold text-amber-800 hover:underline flex items-center gap-1">
              Zero-Login Form <ExternalLink className="h-3.5 w-3.5" />
            </a>
          </div>
          <button
            onClick={() => copyLink("Receipt Drop", "/drop/demo-drop-hackvalley-2026")}
            className="p-2 rounded-xl bg-stone-50 hover:bg-stone-100 border border-stone-200"
            title="Copy Receipt Drop link"
          >
            <ClipboardCopy className="h-4 w-4 text-stone-600" />
          </button>
        </div>

        <div className="rounded-2xl bg-white border border-stone-200 p-4 flex items-center justify-between gap-3">
          <div>
            <div className="text-xs text-stone-500">Offline Crew Cue Sheet</div>
            <a href="/crew/demo-crew-hackvalley-2026" target="_blank" rel="noreferrer" className="text-sm font-semibold text-stone-800 hover:underline flex items-center gap-1">
              Day-Of Run Sheet <ExternalLink className="h-3.5 w-3.5" />
            </a>
          </div>
          <button
            onClick={() => copyLink("Crew Cue", "/crew/demo-crew-hackvalley-2026")}
            className="p-2 rounded-xl bg-stone-50 hover:bg-stone-100 border border-stone-200"
            title="Copy Crew Cue link"
          >
            <ClipboardCopy className="h-4 w-4 text-stone-600" />
          </button>
        </div>
      </div>

      {/* Metrics Row */}
      <div className="grid sm:grid-cols-3 gap-4">
        <div className="rounded-2xl bg-white border border-stone-200 p-5">
          <div className="text-xs text-stone-500 font-medium">Prep Progress</div>
          <div className="text-2xl font-bold mt-1">{progressPct}%</div>
          <div className="w-full h-2 rounded-full bg-stone-100 mt-2 overflow-hidden">
            <div className="h-full bg-emerald-600 rounded-full" style={{ width: `${progressPct}%` }} />
          </div>
          <div className="text-xs text-stone-500 mt-2">
            {overview.todos_completed} of {overview.todos_total} prep to-dos done
          </div>
        </div>

        <div className="rounded-2xl bg-white border border-stone-200 p-5">
          <div className="text-xs text-stone-500 font-medium">Budget Remaining</div>
          <div className="text-2xl font-bold mt-1 text-emerald-700">
            {formatMoney(finance_summary.remaining_cents, finance_summary.currency)}
          </div>
          <div className="text-xs text-stone-500 mt-2">
            Spent {formatMoney(finance_summary.total_spent_cents, finance_summary.currency)} of{" "}
            {formatMoney(finance_summary.total_allocated_cents, finance_summary.currency)}
          </div>
        </div>

        <div className="rounded-2xl bg-white border border-stone-200 p-5">
          <div className="text-xs text-stone-500 font-medium">Backstage Readiness</div>
          <div className="text-2xl font-bold mt-1">{overview.cue_count} Cue Slots</div>
          <div className="text-xs text-stone-500 mt-2">
            {overview.docs_count} docs filed · Public page {published.is_live ? `live (v${published.version})` : "draft"}
          </div>
        </div>
      </div>

      {/* Needs Attention Inbox */}
      <div className="rounded-2xl bg-white border border-stone-200 p-6 space-y-3">
        <h2 className="text-base font-semibold text-stone-900">Needs Attention</h2>
        {needs_attention.length === 0 ? (
          <p className="text-sm text-stone-500">Everything looks calm and on track.</p>
        ) : (
          <div className="space-y-2">
            {needs_attention.map((item, idx) => (
              <button
                key={idx}
                onClick={() => onJump(item.tab)}
                className="w-full text-left rounded-xl border border-stone-200/80 hover:border-emerald-300 bg-stone-50/50 px-4 py-3 flex items-center justify-between transition"
              >
                <span className="text-sm font-medium text-stone-800">{item.title}</span>
                <span className="text-xs font-semibold text-emerald-700">Open →</span>
              </button>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

// --- 2. DUAL TIMELINES (Prep To-Dos + Event-Day Cue with Delay Cascade) ---
function TimelineView({
  eventId,
  todos,
  cues,
  canCascade,
  onRefresh,
  onNotify,
}: {
  eventId: string;
  todos: PrepTodo[];
  cues: CueItem[];
  canCascade: boolean;
  onRefresh: () => Promise<void>;
  onNotify: (m: string) => void;
}) {
  const [sub, setSub] = useState<"cue" | "todos">("cue");
  const [newTodoTitle, setNewTodoTitle] = useState("");
  const [newTodoBucket, setNewTodoBucket] = useState<PrepTodo["bucket"]>("this_week");
  const [newCue, setNewCue] = useState({
    title: "",
    room: "Main Stage",
    starts_at: new Date().toISOString().slice(0, 16),
    duration_minutes: 30,
    public_description: "",
    crew_note: "",
    is_anchor: false,
  });
  const [cascadeResult, setCascadeResult] = useState<string>("");

  async function addTodo(e: FormEvent) {
    e.preventDefault();
    if (!newTodoTitle.trim()) return;
    await apiFetch(`/api/v1/workspace/events/${eventId}/todos`, {
      method: "POST",
      body: JSON.stringify({ title: newTodoTitle, bucket: newTodoBucket }),
    });
    setNewTodoTitle("");
    await onRefresh();
    onNotify("Prep to-do added");
  }

  async function toggleTodo(t: PrepTodo) {
    await apiFetch(`/api/v1/workspace/events/${eventId}/todos/${t.id}`, {
      method: "PATCH",
      body: JSON.stringify({ ...t, completed: !t.completed }),
    });
    await onRefresh();
  }

  async function addCue(e: FormEvent) {
    e.preventDefault();
    if (!newCue.title.trim()) return;
    const iso = new Date(newCue.starts_at).toISOString();
    await apiFetch(`/api/v1/workspace/events/${eventId}/cue`, {
      method: "POST",
      body: JSON.stringify({ ...newCue, starts_at: iso }),
    });
    setNewCue({ ...newCue, title: "", public_description: "", crew_note: "" });
    await onRefresh();
    onNotify("Cue slot added");
  }

  async function shiftCue(cueId: string, deltaMinutes: number) {
    const res = await apiFetch<{ changes: Array<{ title: string; skipped: boolean; reason?: string }> }>(
      `/api/v1/workspace/events/${eventId}/cue/${cueId}/cascade`,
      {
        method: "POST",
        body: JSON.stringify({ delta_minutes: deltaMinutes, dry_run: false }),
      }
    );
    const shifted = res.changes.filter((c) => !c.skipped).length;
    const protectedAnchors = res.changes.filter((c) => c.skipped).map((c) => c.title);
    const msg =
      `Shifted ${shifted} session(s) by ${deltaMinutes > 0 ? "+" : ""}${deltaMinutes} min` +
      (protectedAnchors.length > 0 ? ` · Protected fixed anchor: ${protectedAnchors.join(", ")}` : "");
    setCascadeResult(msg);
    await onRefresh();
    onNotify(msg);
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-stone-900">Timeline</h1>
          <p className="text-sm text-stone-500">Dual linked timelines: Prep To-Dos before the event, and Event-Day Cue minute by minute.</p>
        </div>
        <div className="inline-flex rounded-xl bg-white border border-stone-200 p-1">
          <button
            onClick={() => setSub("cue")}
            className={`px-3.5 py-1.5 rounded-lg text-sm font-medium ${sub === "cue" ? "bg-emerald-700 text-white" : "text-stone-600"}`}
          >
            Event-Day Cue ({cues.length})
          </button>
          <button
            onClick={() => setSub("todos")}
            className={`px-3.5 py-1.5 rounded-lg text-sm font-medium ${sub === "todos" ? "bg-emerald-700 text-white" : "text-stone-600"}`}
          >
            Prep To-Dos ({todos.length})
          </button>
        </div>
      </div>

      {sub === "cue" ? (
        <div className="space-y-4">
          {cascadeResult && (
            <div className="rounded-xl bg-emerald-50 border border-emerald-200 px-4 py-3 text-sm text-emerald-900">
              {cascadeResult}
            </div>
          )}

          {cues.map((c) => (
            <div key={c.id} className="rounded-2xl bg-white border border-stone-200 p-5 space-y-3 shadow-sm">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2.5 flex-wrap">
                  <span className="text-sm font-bold text-emerald-800 bg-emerald-50 px-2.5 py-1 rounded-lg">
                    {formatTime(c.starts_at)} · {c.duration_minutes}m
                  </span>
                  <span className="text-xs font-medium text-stone-500">{c.room}</span>
                  {c.is_anchor && (
                    <span className="text-xs font-semibold px-2 py-0.5 rounded-full bg-rose-50 text-rose-700 border border-rose-200">
                      Fixed Anchor
                    </span>
                  )}
                </div>
                {canCascade && (
                  <div className="flex items-center gap-1.5">
                    <button
                      onClick={() => shiftCue(c.id, 15)}
                      className="text-xs px-2.5 py-1 rounded-lg border border-stone-200 hover:bg-stone-50 font-medium"
                      title="Delay this session & downstream slots without moving Fixed Anchors"
                    >
                      Delay +15m
                    </button>
                    <button
                      onClick={() => shiftCue(c.id, -15)}
                      className="text-xs px-2.5 py-1 rounded-lg border border-stone-200 hover:bg-stone-50 font-medium"
                    >
                      Pull -15m
                    </button>
                  </div>
                )}
              </div>

              <div className="font-semibold text-base text-stone-900">{c.title}</div>

              <div className="grid md:grid-cols-2 gap-3">
                <div className="rounded-xl bg-emerald-50/40 border border-emerald-200/70 p-3">
                  <div className="mb-1"><PrivacyBadge level="public" compact /></div>
                  <p className="text-sm text-stone-700">{c.public_description || "No public description yet."}</p>
                </div>
                <div className="rounded-xl bg-slate-50 border border-slate-200 p-3">
                  <div className="mb-1"><PrivacyBadge level="team" compact /></div>
                  <p className="text-sm text-slate-700">{c.crew_note || "No backstage crew note."}</p>
                </div>
              </div>
            </div>
          ))}

          {/* Add Cue Slot */}
          <form onSubmit={addCue} className="rounded-2xl bg-white border border-stone-200 p-5 space-y-3">
            <h3 className="text-sm font-semibold text-stone-900">Add Cue Slot</h3>
            <div className="grid sm:grid-cols-3 gap-3">
              <input
                required
                placeholder="Session title"
                value={newCue.title}
                onChange={(e) => setNewCue({ ...newCue, title: e.target.value })}
                className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
              <input
                type="datetime-local"
                value={newCue.starts_at}
                onChange={(e) => setNewCue({ ...newCue, starts_at: e.target.value })}
                className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
              <input
                placeholder="Room (e.g., Main Stage)"
                value={newCue.room}
                onChange={(e) => setNewCue({ ...newCue, room: e.target.value })}
                className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
            </div>
            <div className="grid sm:grid-cols-2 gap-3">
              <input
                placeholder="Public Description (shown On Event Page)"
                value={newCue.public_description}
                onChange={(e) => setNewCue({ ...newCue, public_description: e.target.value })}
                className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
              <input
                placeholder="Crew Note (strictly Team Only — never published)"
                value={newCue.crew_note}
                onChange={(e) => setNewCue({ ...newCue, crew_note: e.target.value })}
                className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
              />
            </div>
            <div className="flex items-center justify-between">
              <label className="flex items-center gap-2 text-xs text-stone-600">
                <input
                  type="checkbox"
                  checked={newCue.is_anchor}
                  onChange={(e) => setNewCue({ ...newCue, is_anchor: e.target.checked })}
                />
                Protect as Fixed Anchor time (cannot be shifted by delay cascade)
              </label>
              <button type="submit" className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-700 text-white text-sm font-medium hover:bg-emerald-800">
                <Plus className="h-4 w-4" /> Add Cue
              </button>
            </div>
          </form>
        </div>
      ) : (
        <div className="space-y-4">
          <form onSubmit={addTodo} className="rounded-2xl bg-white border border-stone-200 p-4 flex flex-wrap gap-2">
            <input
              required
              placeholder="Add a prep to-do..."
              value={newTodoTitle}
              onChange={(e) => setNewTodoTitle(e.target.value)}
              className="flex-1 min-w-48 rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
            <select
              value={newTodoBucket}
              onChange={(e) => setNewTodoBucket(e.target.value as PrepTodo["bucket"])}
              className="rounded-xl border border-stone-200 px-3 py-2 text-sm bg-white"
            >
              {Object.entries(BUCKET_LABELS).map(([k, lbl]) => (
                <option key={k} value={k}>{lbl}</option>
              ))}
            </select>
            <button type="submit" className="px-4 py-2 rounded-xl bg-emerald-700 text-white text-sm font-medium">
              Add Task
            </button>
          </form>

          {(Object.keys(BUCKET_LABELS) as PrepTodo["bucket"][]).map((bucket) => {
            const list = todos.filter((t) => t.bucket === bucket);
            return (
              <div key={bucket} className="rounded-2xl bg-white border border-stone-200 p-5 space-y-2.5">
                <div className="flex items-center justify-between">
                  <h3 className="text-sm font-semibold text-stone-900">{BUCKET_LABELS[bucket]}</h3>
                  <PrivacyBadge level="team" compact />
                </div>
                {list.length === 0 ? (
                  <p className="text-xs text-stone-400">No tasks in this bucket.</p>
                ) : (
                  list.map((t) => (
                    <label key={t.id} className="flex items-center gap-3 py-1.5 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={t.completed}
                        onChange={() => toggleTodo(t)}
                        className="h-4 w-4 rounded accent-emerald-700"
                      />
                      <span className={`text-sm flex-1 ${t.completed ? "line-through text-stone-400" : "text-stone-800"}`}>
                        {t.title}
                      </span>
                      {t.owner_name && <span className="text-xs text-stone-500">{t.owner_name}</span>}
                    </label>
                  ))
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

// --- 3. DOCS FILING CABINET & STARTER TEMPLATES ---
function DocsView({
  eventId,
  docs,
  templates,
  canPublish,
  onRefresh,
  onNotify,
}: {
  eventId: string;
  docs: DocRecord[];
  templates: DocTemplate[];
  canPublish: boolean;
  onRefresh: () => Promise<void>;
  onNotify: (m: string) => void;
}) {
  const [folder, setFolder] = useState("All");
  const [selected, setSelected] = useState<DocRecord | null>(docs[0] || null);
  const [draftBody, setDraftBody] = useState(docs[0]?.body_markdown || "");
  const [draftTitle, setDraftTitle] = useState(docs[0]?.title || "");
  const [draftVis, setDraftVis] = useState<"team" | "public">(docs[0]?.visibility || "team");
  const [showTemplates, setShowTemplates] = useState(false);

  useEffect(() => {
    if (selected) {
      const fresh = docs.find((d) => d.id === selected.id);
      if (fresh) {
        setSelected(fresh);
        setDraftBody(fresh.body_markdown);
        setDraftTitle(fresh.title);
        setDraftVis(fresh.visibility);
      }
    } else if (docs[0]) {
      setSelected(docs[0]);
      setDraftBody(docs[0].body_markdown);
      setDraftTitle(docs[0].title);
      setDraftVis(docs[0].visibility);
    }
  }, [docs]);

  const filtered = folder === "All" ? docs : docs.filter((d) => d.folder === folder);

  async function saveDoc() {
    if (!selected) return;
    await apiFetch(`/api/v1/workspace/events/${eventId}/docs/${selected.id}`, {
      method: "PATCH",
      body: JSON.stringify({
        title: draftTitle,
        folder: selected.folder,
        body_markdown: draftBody,
        visibility: draftVis,
      }),
    });
    await onRefresh();
    onNotify("Doc saved (new version recorded)");
  }

  async function createFromTemplate(tpl: DocTemplate) {
    const created = await apiFetch<DocRecord>(`/api/v1/workspace/events/${eventId}/docs`, {
      method: "POST",
      body: JSON.stringify({
        folder: tpl.folder,
        title: tpl.title,
        body_markdown: tpl.body_markdown,
        visibility: canPublish ? tpl.visibility : "team",
      }),
    });
    setShowTemplates(false);
    await onRefresh();
    setSelected(created);
    onNotify(`Added "${tpl.title}" from Starter Templates`);
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-stone-900">Docs</h1>
          <p className="text-sm text-stone-500">Shared filing cabinet with version history and built-in starter templates.</p>
        </div>
        <button
          onClick={() => setShowTemplates(!showTemplates)}
          className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-700 text-white text-sm font-medium hover:bg-emerald-800"
        >
          <Sparkles className="h-4 w-4" /> Starter Templates
        </button>
      </div>

      {showTemplates && (
        <div className="rounded-2xl bg-emerald-50/60 border border-emerald-200 p-5 space-y-3">
          <div className="text-sm font-semibold text-emerald-950">Pick a Starter Template to add to your event:</div>
          <div className="grid sm:grid-cols-2 lg:grid-cols-3 gap-3">
            {templates.map((t) => (
              <button
                key={t.key}
                onClick={() => createFromTemplate(t)}
                className="text-left rounded-xl bg-white border border-emerald-200/80 p-4 hover:shadow-sm transition"
              >
                <div className="text-xs font-medium text-emerald-700">{t.folder}</div>
                <div className="font-semibold text-sm text-stone-900 mt-0.5">{t.title}</div>
                <p className="text-xs text-stone-500 mt-1">{t.summary}</p>
              </button>
            ))}
          </div>
        </div>
      )}

      {/* Folder pills */}
      <div className="flex flex-wrap gap-1.5">
        {FOLDERS.map((f) => (
          <button
            key={f}
            onClick={() => setFolder(f)}
            className={`px-3 py-1.5 rounded-full text-xs font-medium border ${
              folder === f ? "bg-stone-900 text-white border-stone-900" : "bg-white text-stone-600 border-stone-200"
            }`}
          >
            {f}
          </button>
        ))}
      </div>

      <div className="grid lg:grid-cols-3 gap-5">
        <div className="space-y-2">
          {filtered.map((d) => (
            <button
              key={d.id}
              onClick={() => {
                setSelected(d);
                setDraftTitle(d.title);
                setDraftBody(d.body_markdown);
                setDraftVis(d.visibility);
              }}
              className={`w-full text-left rounded-2xl border p-4 transition ${
                selected?.id === d.id
                  ? "bg-white border-emerald-500 shadow-sm"
                  : "bg-white/70 border-stone-200 hover:bg-white"
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-[11px] font-medium text-stone-500 flex items-center gap-1">
                  <FolderOpen className="h-3 w-3" /> {d.folder}
                </span>
                <PrivacyBadge level={d.visibility === "public" ? "public" : "team"} compact />
              </div>
              <div className="font-semibold text-sm text-stone-900 mt-1.5">{d.title}</div>
              <div className="text-[11px] text-stone-400 mt-1">v{d.version} · edited by {d.updated_by}</div>
            </button>
          ))}
        </div>

        <div className="lg:col-span-2 rounded-2xl bg-white border border-stone-200 p-5 space-y-4">
          {selected ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <input
                  value={draftTitle}
                  onChange={(e) => setDraftTitle(e.target.value)}
                  className="text-lg font-bold text-stone-900 border-b border-transparent focus:border-emerald-500 outline-none flex-1"
                />
                <div className="flex items-center gap-2">
                  <select
                    disabled={!canPublish}
                    value={draftVis}
                    onChange={(e) => setDraftVis(e.target.value as "team" | "public")}
                    className="rounded-xl border border-stone-200 px-3 py-1.5 text-xs font-medium bg-stone-50"
                  >
                    <option value="team">Team Only</option>
                    <option value="public">On Event Page</option>
                  </select>
                  <button
                    onClick={saveDoc}
                    className="px-4 py-1.5 rounded-xl bg-emerald-700 text-white text-xs font-semibold hover:bg-emerald-800"
                  >
                    Save Doc
                  </button>
                </div>
              </div>
              <textarea
                rows={14}
                value={draftBody}
                onChange={(e) => setDraftBody(e.target.value)}
                className="w-full rounded-xl border border-stone-200 p-3.5 text-sm font-mono leading-relaxed focus:outline-none focus:border-emerald-500"
              />
            </>
          ) : (
            <div className="text-sm text-stone-500 py-10 text-center">Select a document or create one from Starter Templates.</div>
          )}
        </div>
      </div>
    </div>
  );
}

// --- 4. MONEY, RECEIPTS & AUDIT PACKET (Finance Only) ---
function MoneyView({
  event,
  role,
  summary,
  entries,
  canApprove,
  onRefresh,
  onNotify,
}: {
  event: EventRecord;
  role: Role;
  summary: FinanceSummary;
  entries: FinanceEntry[];
  canApprove: boolean;
  onRefresh: () => Promise<void>;
  onNotify: (m: string) => void;
}) {
  const [showAdd, setShowAdd] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [form, setForm] = useState({
    bucket_id: summary.buckets[0]?.id || "",
    kind: role === "helper" ? "reimbursable" : "reimbursable",
    merchant: "",
    memo: "",
    amount: "",
    payout_details: "",
  });

  async function submitEntry(e: FormEvent) {
    e.preventDefault();
    const fd = new FormData();
    Object.entries(form).forEach(([k, v]) => fd.append(k, v));
    if (file) fd.append("receipt", file);
    await apiFetch(`/api/v1/finance/events/${event.id}/entries`, { method: "POST", body: fd });
    setShowAdd(false);
    setFile(null);
    setForm({ ...form, merchant: "", memo: "", amount: "" });
    await onRefresh();
    onNotify("Ledger entry saved in Finance Only");
  }

  async function setStatus(entryId: string, status: FinanceEntry["status"]) {
    let ref = "";
    if (status === "paid") {
      ref = window.prompt("Enter payment / UTR / wire reference number (optional):") || "";
    }
    await apiFetch(`/api/v1/finance/events/${event.id}/entries/${entryId}/status`, {
      method: "PATCH",
      body: JSON.stringify({ status, payment_reference: ref }),
    });
    await onRefresh();
    onNotify(`Marked claim as ${status.replace(/_/g, " ")}`);
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-2xl font-bold text-stone-900">Money</h1>
            <PrivacyBadge level="finance" />
          </div>
          <p className="text-sm text-stone-500 mt-0.5">
            Track budgets, vendor bills, and volunteer reimbursements—without touching bank custody.
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <button
            onClick={() => setShowAdd(!showAdd)}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-700 text-white text-sm font-medium hover:bg-emerald-800"
          >
            <Plus className="h-4 w-4" /> Record Expense
          </button>
          {canApprove && (
            <a
              href={`/api/v1/finance/events/${event.id}/audit-packet.zip`}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-stone-900 text-white text-sm font-medium hover:bg-stone-800"
            >
              <Download className="h-4 w-4" /> Audit Packet (PDF + ZIP)
            </a>
          )}
        </div>
      </div>

      {role === "helper" && (
        <div className="rounded-2xl bg-amber-50 border border-amber-200 p-4 text-sm text-amber-900 flex items-center gap-2.5">
          <ShieldCheck className="h-5 w-5 shrink-0 text-amber-700" />
          <span>
            <strong>Finance Only protection active:</strong> As a Helper, you see only your own submitted reimbursement claims. Other volunteers' receipts and UPI/bank details are hidden.
          </span>
        </div>
      )}

      {/* Budget Buckets */}
      <div className="grid sm:grid-cols-2 lg:grid-cols-4 gap-3">
        {summary.buckets.map((b) => {
          const barColor =
            b.alert_level === "red" ? "bg-rose-600" : b.alert_level === "amber" ? "bg-amber-500" : "bg-emerald-600";
          return (
            <div key={b.id} className="rounded-2xl bg-white border border-stone-200 p-4 space-y-2">
              <div className="flex items-center justify-between text-xs">
                <span className="font-semibold text-stone-800">{b.name}</span>
                <span className={b.alert_level === "red" ? "text-rose-600 font-bold" : "text-stone-500"}>
                  {b.burn_pct}%
                </span>
              </div>
              <div className="w-full h-2 rounded-full bg-stone-100 overflow-hidden">
                <div className={`h-full rounded-full ${barColor}`} style={{ width: `${Math.min(100, b.burn_pct)}%` }} />
              </div>
              <div className="text-xs text-stone-500">
                {formatMoney(b.spent_cents, summary.currency)} / {formatMoney(b.allocated_cents, summary.currency)}
              </div>
            </div>
          );
        })}
      </div>

      {/* Add Expense Drawer */}
      {showAdd && (
        <form onSubmit={submitEntry} className="rounded-2xl bg-white border border-emerald-200 p-5 space-y-3 shadow-sm">
          <h3 className="text-sm font-semibold text-stone-900">Record Vendor Bill or Volunteer Reimbursement</h3>
          <div className="grid sm:grid-cols-3 gap-3">
            <input
              required
              placeholder="Merchant / Vendor"
              value={form.merchant}
              onChange={(e) => setForm({ ...form, merchant: e.target.value })}
              className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
            <input
              required
              type="number"
              step="0.01"
              min="0.01"
              placeholder={`Amount (${event.currency})`}
              value={form.amount}
              onChange={(e) => setForm({ ...form, amount: e.target.value })}
              className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
            <select
              value={form.bucket_id}
              onChange={(e) => setForm({ ...form, bucket_id: e.target.value })}
              className="rounded-xl border border-stone-200 px-3 py-2 text-sm bg-white"
            >
              {summary.buckets.map((b) => (
                <option key={b.id} value={b.id}>{b.name}</option>
              ))}
            </select>
          </div>
          <div className="grid sm:grid-cols-3 gap-3">
            <select
              disabled={role === "helper"}
              value={form.kind}
              onChange={(e) => setForm({ ...form, kind: e.target.value })}
              className="rounded-xl border border-stone-200 px-3 py-2 text-sm bg-white"
            >
              <option value="reimbursable">Volunteer Reimbursement</option>
              <option value="committed">Committed Vendor Quote / Invoice</option>
            </select>
            <input
              placeholder="Short memo"
              value={form.memo}
              onChange={(e) => setForm({ ...form, memo: e.target.value })}
              className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
            <input
              placeholder="Payout UPI / Bank / Invoice #"
              value={form.payout_details}
              onChange={(e) => setForm({ ...form, payout_details: e.target.value })}
              className="rounded-xl border border-stone-200 px-3 py-2 text-sm"
            />
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <input
              type="file"
              accept="image/*,application/pdf"
              onChange={(e) => setFile(e.target.files?.[0] || null)}
              className="text-xs text-stone-600"
            />
            <button type="submit" className="px-4 py-2 rounded-xl bg-emerald-700 text-white text-sm font-medium">
              Save Entry
            </button>
          </div>
        </form>
      )}

      {/* Ledger List */}
      <div className="rounded-2xl bg-white border border-stone-200 divide-y divide-stone-100">
        {entries.length === 0 ? (
          <div className="p-8 text-center text-sm text-stone-500">No ledger entries visible for your role yet.</div>
        ) : (
          entries.map((entry) => (
            <div key={entry.id} className="p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-4">
              <div className="space-y-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-semibold text-stone-900">{entry.merchant}</span>
                  <span className="text-xs px-2 py-0.5 rounded-full bg-stone-100 text-stone-600 capitalize">
                    {entry.kind}
                  </span>
                  <span className="text-xs text-stone-500">· {entry.bucket_name}</span>
                  <StatusPill status={entry.status} />
                  {entry.missing_receipt && (
                    <span className="text-[11px] px-2 py-0.5 rounded-full bg-amber-50 text-amber-800 border border-amber-200 flex items-center gap-1">
                      <AlertTriangle className="h-3 w-3" /> Missing Receipt
                    </span>
                  )}
                  {entry.duplicate_of_id && (
                    <span className="text-[11px] px-2 py-0.5 rounded-full bg-rose-50 text-rose-700 border border-rose-200">
                      Possible Duplicate Receipt
                    </span>
                  )}
                </div>
                {entry.memo && <div className="text-sm text-stone-600">{entry.memo}</div>}
                <div className="text-xs text-stone-500 flex flex-wrap gap-3">
                  <span>By: {entry.submitter_name}</span>
                  {entry.payout_details && <span>Payout: <strong>{entry.payout_details}</strong></span>}
                  {entry.payment_reference && <span>Ref/UTR: <strong>{entry.payment_reference}</strong></span>}
                  {entry.has_receipt && (
                    <a
                      href={`/api/v1/finance/events/${event.id}/entries/${entry.id}/receipt`}
                      target="_blank"
                      rel="noreferrer"
                      className="text-emerald-700 hover:underline inline-flex items-center gap-1 font-medium"
                    >
                      <Receipt className="h-3 w-3" /> View Proof
                    </a>
                  )}
                </div>
              </div>

              <div className="flex items-center gap-3 shrink-0">
                <div className="text-lg font-bold text-stone-900">{formatMoney(entry.amount_cents, entry.currency)}</div>
                {canApprove && entry.status !== "paid" && (
                  <div className="flex items-center gap-1.5">
                    {entry.status !== "approved" && (
                      <button
                        onClick={() => setStatus(entry.id, "approved")}
                        className="px-2.5 py-1.5 rounded-lg bg-emerald-700 text-white text-xs font-medium hover:bg-emerald-800"
                      >
                        Approve
                      </button>
                    )}
                    {entry.status === "new" && (
                      <button
                        onClick={() => setStatus(entry.id, "needs_better_photo")}
                        className="px-2.5 py-1.5 rounded-lg border border-amber-300 text-amber-800 text-xs font-medium hover:bg-amber-50"
                      >
                        Better Photo
                      </button>
                    )}
                    <button
                      onClick={() => setStatus(entry.id, "paid")}
                      className="px-2.5 py-1.5 rounded-lg bg-stone-900 text-white text-xs font-medium hover:bg-stone-800"
                    >
                      Mark Paid
                    </button>
                  </div>
                )}
              </div>
            </div>
          ))
        )}
      </div>
    </div>
  );
}

function StatusPill({ status }: { status: FinanceEntry["status"] }) {
  const map = {
    new: "bg-sky-50 text-sky-700 border-sky-200",
    needs_better_photo: "bg-amber-50 text-amber-800 border-amber-200",
    approved: "bg-indigo-50 text-indigo-700 border-indigo-200",
    paid: "bg-emerald-50 text-emerald-800 border-emerald-200",
  };
  return (
    <span className={`text-[11px] font-semibold px-2 py-0.5 rounded-full border capitalize ${map[status]}`}>
      {status.replace(/_/g, " ")}
    </span>
  );
}

// --- 5. TEAM, CAPABILITY LINKS & WRAP-UP / CLONE FOR NEXT YEAR ---
function TeamAndWrapUpView({
  event,
  members,
  links,
  canManage,
  canExport,
  onRefresh,
  onCloned,
  onNotify,
}: {
  event: EventRecord;
  members: TeamMember[];
  links: CapabilityLink[];
  canManage: boolean;
  canExport: boolean;
  onRefresh: () => Promise<void>;
  onCloned: (newEv: EventRecord) => Promise<void>;
  onNotify: (m: string) => void;
}) {
  const [newLinkUrl, setNewLinkUrl] = useState("");
  const [cloneName, setCloneName] = useState(`${event.name} (Next Year)`);

  async function mintLink(kind: "receipt_drop" | "crew_cue") {
    const res = await apiFetch<{ path: string }>(`/api/v1/workspace/events/${event.id}/links`, {
      method: "POST",
      body: JSON.stringify({
        kind,
        label: kind === "receipt_drop" ? "Volunteer Receipt Drop" : "Event-Day Crew Cue Sheet",
      }),
    });
    const full = `${window.location.origin}${res.path}`;
    setNewLinkUrl(full);
    navigator.clipboard?.writeText(full);
    await onRefresh();
    onNotify("New mobile link created & copied");
  }

  async function revokeLink(linkId: string) {
    await apiFetch(`/api/v1/workspace/events/${event.id}/links/${linkId}`, { method: "DELETE" });
    await onRefresh();
    onNotify("Mobile link revoked immediately");
  }

  async function cloneEvent(e: FormEvent) {
    e.preventDefault();
    const cloned = await apiFetch<EventRecord>(`/api/v1/workspace/events/${event.id}/clone`, {
      method: "POST",
      body: JSON.stringify({ name: cloneName }),
    });
    await onCloned(cloned);
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-stone-900">Team &amp; Handoff</h1>
        <p className="text-sm text-stone-500">Three human roles, revocable phone links, and zero-PII Clone for Next Year.</p>
      </div>

      {/* Team Roles */}
      <div className="rounded-2xl bg-white border border-stone-200 p-6 space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold text-stone-900">Team Roles</h2>
          <PrivacyBadge level="team" compact />
        </div>
        <div className="divide-y divide-stone-100">
          {members.map((m) => (
            <div key={m.id} className="py-3 flex flex-wrap items-center justify-between gap-2">
              <div>
                <div className="font-semibold text-sm text-stone-900">{m.display_name}</div>
                <div className="text-xs text-stone-500">{m.role_label || m.role} · {m.email}</div>
              </div>
              <div className="flex items-center gap-2">
                {m.show_on_event_page && <PrivacyBadge level="public" compact />}
                <span className="px-2.5 py-1 rounded-full bg-stone-100 text-stone-700 text-xs font-semibold capitalize">
                  {m.role}
                </span>
              </div>
            </div>
          ))}
        </div>
      </div>

      {/* Zero-Login Mobile Links */}
      <div className="rounded-2xl bg-white border border-stone-200 p-6 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold text-stone-900 flex items-center gap-2">
              <Link2 className="h-4 w-4 text-emerald-700" /> Revocable Mobile Links
            </h2>
            <p className="text-xs text-stone-500">Share phone-ready links without forcing volunteers to create accounts.</p>
          </div>
          {canExport && (
            <div className="flex gap-2">
              <button
                onClick={() => mintLink("receipt_drop")}
                className="px-3 py-1.5 rounded-xl bg-amber-600 text-white text-xs font-semibold hover:bg-amber-700"
              >
                + Receipt Drop Link
              </button>
              <button
                onClick={() => mintLink("crew_cue")}
                className="px-3 py-1.5 rounded-xl bg-stone-900 text-white text-xs font-semibold hover:bg-stone-800"
              >
                + Crew Cue Link
              </button>
            </div>
          )}
        </div>

        {newLinkUrl && (
          <div className="rounded-xl bg-emerald-50 border border-emerald-200 p-3 text-xs text-emerald-900">
            <strong>Fresh Link Created (shown once — copied to clipboard):</strong>
            <div className="mt-1 font-mono break-all">{newLinkUrl}</div>
          </div>
        )}

        <div className="divide-y divide-stone-100">
          {links.map((l) => (
            <div key={l.id} className="py-3 flex items-center justify-between gap-3 text-sm">
              <div>
                <div className="font-medium text-stone-900">{l.label}</div>
                <div className="text-xs text-stone-500">
                  {l.kind === "receipt_drop" ? "Receipt Drop" : "Crew Cue Sheet"} · hint: {l.token_hint}
                </div>
              </div>
              {l.revoked_at ? (
                <span className="text-xs text-rose-600 font-medium">Revoked</span>
              ) : (
                canManage && (
                  <button
                    onClick={() => revokeLink(l.id)}
                    className="text-xs px-2.5 py-1 rounded-lg border border-rose-200 text-rose-700 hover:bg-rose-50"
                  >
                    Revoke
                  </button>
                )
              )}
            </div>
          ))}
        </div>
      </div>

      {/* Wrap Up & Institutional Handoff */}
      <div className="grid md:grid-cols-2 gap-5">
        <form onSubmit={cloneEvent} className="rounded-2xl bg-white border border-emerald-200 p-6 space-y-3">
          <div className="flex items-center gap-2 text-emerald-800 font-semibold">
            <CopyPlus className="h-5 w-5" /> Clone for Next Year
          </div>
          <p className="text-xs text-stone-600 leading-relaxed">
            Copies all Docs, Prep To-Dos (reset to unchecked), Cue schedule skeleton, Budget Buckets, and Event Page layout into a fresh event—<strong>while guaranteeing zero past receipts, payout UPI/bank details, or attendee PII carry over.</strong>
          </p>
          <input
            required
            disabled={!canManage}
            value={cloneName}
            onChange={(e) => setCloneName(e.target.value)}
            className="w-full rounded-xl border border-stone-200 px-3 py-2 text-sm"
          />
          <button
            disabled={!canManage}
            type="submit"
            className="w-full py-2.5 rounded-xl bg-emerald-700 text-white text-sm font-semibold hover:bg-emerald-800 disabled:opacity-40"
          >
            Clone Cleanly for Next Edition
          </button>
        </form>

        <div className="rounded-2xl bg-white border border-stone-200 p-6 space-y-3 flex flex-col justify-between">
          <div className="space-y-2">
            <div className="flex items-center gap-2 text-stone-900 font-semibold">
              <Archive className="h-5 w-5 text-stone-700" /> Zero-Lock-In Workspace Export
            </div>
            <p className="text-xs text-stone-600 leading-relaxed">
              Download your entire event anytime as portable Markdown docs, CSV timelines, CSV ledger, standalone HTML, and Open Event Spec JSON inside one ZIP archive.
            </p>
          </div>
          {canExport ? (
            <a
              href={`/api/v1/workspace/events/${event.id}/export.zip`}
              className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-xl bg-stone-900 text-white text-sm font-semibold hover:bg-stone-800"
            >
              <Download className="h-4 w-4" /> Export Full Workspace (.zip)
            </a>
          ) : (
            <div className="text-xs text-stone-400">Available to Organizers and Treasurers.</div>
          )}
        </div>
      </div>
    </div>
  );
}

// --- 6. EVENT PAGE ("LIFT THE CURTAIN") ---
function EventPageView({
  event,
  published,
  safety,
  canPublish,
  onRefresh,
  onNotify,
}: {
  event: EventRecord;
  published: OverviewData["published"];
  safety: SafetyCheck | null;
  canPublish: boolean;
  onRefresh: () => Promise<void>;
  onNotify: (m: string) => void;
}) {
  const [sections, setSections] = useState(event.publish_sections);
  const [theme, setTheme] = useState(event.theme);
  const [lifting, setLifting] = useState(false);

  useEffect(() => {
    setSections(event.publish_sections);
    setTheme(event.theme);
  }, [event]);

  async function savePreferences(nextSections = sections, nextTheme = theme) {
    setSections(nextSections);
    setTheme(nextTheme);
    if (!canPublish) return;
    await apiFetch(`/api/v1/workspace/events/${event.id}`, {
      method: "PATCH",
      body: JSON.stringify({ publish_sections: nextSections, theme: nextTheme }),
    });
    await onRefresh();
  }

  async function liftCurtain() {
    setLifting(true);
    try {
      const res = await apiFetch<{ version: number }>(`/api/v1/workspace/events/${event.id}/publish/lift`, {
        method: "POST",
      });
      await onRefresh();
      onNotify(`Curtain lifted! Public Event Page v${res.version} is live.`);
    } catch (e) {
      onNotify((e as Error).message);
    } finally {
      setLifting(false);
    }
  }

  const toggleItems: Array<{ key: keyof EventRecord["publish_sections"]; label: string; desc: string }> = [
    { key: "show_about", label: "Banner & About", desc: "Event title, tagline, and overview." },
    { key: "show_venue", label: "Date & Venue", desc: "Dates, hall name, and city." },
    { key: "show_schedule", label: "Public Cue Schedule", desc: "Public descriptions only—Crew Notes stay backstage." },
    { key: "show_hosts", label: "Hosts & Team", desc: "Public display names only—zero emails." },
    { key: "show_docs", label: "Public Docs & FAQs", desc: "Only docs marked On Event Page." },
    { key: "show_announcements", label: "Announcements", desc: "Public event updates." },
    { key: "show_budget", label: "Transparent Budget", desc: "Sanitized merchant/amount totals only—proofs & UPI stay locked." },
  ];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-2xl font-bold text-stone-900">Event Page</h1>
            <PrivacyBadge level="public" />
          </div>
          <p className="text-sm text-stone-500 mt-0.5">
            Choose which backstage sections cross the Curtain. Every publish compiles a strict allowlist snapshot.
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <a
            href={published.public_path}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-white border border-stone-200 text-sm font-medium hover:bg-stone-50"
          >
            Open Live Page <ExternalLink className="h-4 w-4" />
          </a>
          <a
            href={`${published.public_path}/kiosk`}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-white border border-stone-200 text-sm font-medium hover:bg-stone-50"
          >
            <Monitor className="h-4 w-4" /> Live Kiosk
          </a>
          <a
            href={`/api/v1/workspace/events/${event.id}/publish/static.html`}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-white border border-stone-200 text-sm font-medium hover:bg-stone-50"
          >
            <Download className="h-4 w-4" /> Static HTML
          </a>
        </div>
      </div>

      <div className="grid lg:grid-cols-2 gap-6">
        {/* Left: Field-level toggles + Theme */}
        <div className="space-y-5">
          <div className="rounded-2xl bg-white border border-stone-200 p-5 space-y-3">
            <h2 className="text-sm font-semibold text-stone-900">Sections On Event Page</h2>
            {toggleItems.map((item) => (
              <label key={item.key} className="flex items-start justify-between gap-3 py-2 border-b last:border-b-0 border-stone-100 cursor-pointer">
                <div>
                  <div className="text-sm font-medium text-stone-900">{item.label}</div>
                  <div className="text-xs text-stone-500">{item.desc}</div>
                </div>
                <input
                  type="checkbox"
                  disabled={!canPublish}
                  checked={sections[item.key]}
                  onChange={(e) => savePreferences({ ...sections, [item.key]: e.target.checked }, theme)}
                  className="h-4 w-4 mt-1 accent-emerald-700"
                />
              </label>
            ))}
          </div>

          <div className="rounded-2xl bg-white border border-stone-200 p-5 space-y-3">
            <h2 className="text-sm font-semibold text-stone-900">Look &amp; Theme</h2>
            <div className="grid grid-cols-3 gap-2">
              {(["clean", "vibrant", "minimal"] as const).map((preset) => (
                <button
                  key={preset}
                  disabled={!canPublish}
                  onClick={() => savePreferences(sections, { ...theme, preset })}
                  className={`py-2 rounded-xl text-xs font-semibold capitalize border ${
                    theme.preset === preset
                      ? "bg-emerald-700 text-white border-emerald-700"
                      : "bg-stone-50 text-stone-700 border-stone-200"
                  }`}
                >
                  {preset}
                </button>
              ))}
            </div>
            <div className="flex items-center gap-3 pt-1">
              <label className="text-xs text-stone-600">Accent Color:</label>
              <input
                type="color"
                disabled={!canPublish}
                value={theme.accent_color || "#15803d"}
                onChange={(e) => savePreferences(sections, { ...theme, accent_color: e.target.value })}
                className="h-8 w-12 rounded cursor-pointer border border-stone-200"
              />
            </div>
          </div>
        </div>

        {/* Right: Calm Pre-Publish Safety Check & Lift the Curtain CTA */}
        <div className="rounded-3xl bg-white border border-emerald-200 p-6 shadow-sm flex flex-col justify-between space-y-5">
          <div className="space-y-4">
            <div>
              <span className="text-xs font-semibold uppercase tracking-wider text-emerald-700">Pre-Publish Safety Check</span>
              <h2 className="text-xl font-bold text-stone-900 mt-1">Ready to Lift the Curtain?</h2>
              <p className="text-xs text-stone-500 mt-1">
                Review exactly what goes onto your public Event Page and what stays locked backstage.
              </p>
            </div>

            {safety && (
              <>
                <div className="rounded-2xl bg-emerald-50/70 border border-emerald-200 p-4 space-y-2">
                  <div className="text-xs font-semibold text-emerald-900 flex items-center gap-1.5">
                    <Globe className="h-3.5 w-3.5" /> Going Live (On Event Page)
                  </div>
                  <ul className="space-y-1 text-xs text-emerald-900/90">
                    {safety.going_live.map((line, i) => (
                      <li key={i} className="flex items-start gap-1.5">
                        <Check className="h-3.5 w-3.5 shrink-0 mt-0.5 text-emerald-700" />
                        <span>{line}</span>
                      </li>
                    ))}
                  </ul>
                </div>

                <div className="rounded-2xl bg-slate-50 border border-slate-200 p-4 space-y-2">
                  <div className="text-xs font-semibold text-slate-800 flex items-center gap-1.5">
                    <Lock className="h-3.5 w-3.5" /> Staying Hidden Backstage
                  </div>
                  <ul className="space-y-1 text-xs text-slate-700">
                    {safety.staying_hidden.map((line, i) => (
                      <li key={i} className="flex items-start gap-1.5">
                        <ShieldCheck className="h-3.5 w-3.5 shrink-0 mt-0.5 text-slate-500" />
                        <span>{line}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              </>
            )}
          </div>

          <button
            disabled={!canPublish || lifting}
            onClick={liftCurtain}
            className="w-full py-3.5 rounded-2xl bg-emerald-700 text-white text-sm font-semibold hover:bg-emerald-800 disabled:opacity-40 shadow-sm"
          >
            {lifting
              ? "Compiling Public Snapshot..."
              : canPublish
              ? `Lift the Curtain (Publish v${(published.version || 0) + 1})`
              : "Organizer Role Required to Lift the Curtain"}
          </button>
        </div>
      </div>
    </div>
  );
}
