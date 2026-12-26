export type Role = "organizer" | "treasurer" | "helper";

export interface User {
  id: string;
  email: string;
  display_name: string;
}

export interface PublishSections {
  show_about: boolean;
  show_venue: boolean;
  show_schedule: boolean;
  show_hosts: boolean;
  show_docs: boolean;
  show_announcements: boolean;
  show_budget: boolean;
  show_sponsors: boolean;
  show_rsvp: boolean;
}

export interface ThemeConfig {
  preset: "clean" | "vibrant" | "minimal";
  accent_color: string;
  custom_domain?: string;
}

export interface EventRecord {
  id: string;
  slug: string;
  name: string;
  tagline: string;
  description: string;
  stage: "planning" | "ready" | "live" | "wrapped" | "archived";
  starts_at: string;
  ends_at: string;
  timezone: string;
  venue_name: string;
  venue_address: string;
  city: string;
  currency: string;
  external_links: {
    discord?: string;
    devpost?: string;
    luma?: string;
    website?: string;
  };
  theme: ThemeConfig;
  publish_sections: PublishSections;
  my_role?: Role;
}

export interface PrepTodo {
  id: string;
  event_id: string;
  bucket: "month_before" | "this_week" | "day_before" | "after_event";
  title: string;
  owner_name: string;
  due_date: string;
  completed: boolean;
  linked_doc_id: string;
}

export interface CueItem {
  id: string;
  event_id: string;
  title: string;
  public_description: string;
  crew_note: string;
  room: string;
  track: string;
  speaker: string;
  starts_at: string;
  duration_minutes: number;
  is_anchor: boolean;
  status: "scheduled" | "live" | "done" | "delayed";
}

export interface DocRecord {
  id: string;
  event_id: string;
  folder: string;
  title: string;
  body_markdown: string;
  visibility: "team" | "public";
  version: number;
  updated_by: string;
  updated_at: string;
}

export interface DocTemplate {
  key: string;
  folder: string;
  title: string;
  visibility: "team" | "public";
  summary: string;
  body_markdown: string;
}

export interface BudgetBucket {
  id: string;
  name: string;
  allocated_cents: number;
  spent_cents: number;
  committed_cents: number;
  warn_pct: number;
  burn_pct: number;
  alert_level: "ok" | "amber" | "red";
}

export interface FinanceSummary {
  currency: string;
  total_allocated_cents: number;
  total_spent_cents: number;
  total_committed_cents: number;
  total_reimbursable_cents: number;
  remaining_cents: number;
  pending_approval_count: number;
  missing_receipt_count: number;
  duplicate_warning_count: number;
  buckets: BudgetBucket[];
}

export interface FinanceEntry {
  id: string;
  bucket_id: string;
  bucket_name: string;
  kind: "committed" | "reimbursable";
  merchant: string;
  memo: string;
  amount_cents: number;
  currency: string;
  status: "new" | "needs_better_photo" | "approved" | "paid";
  submitter_name: string;
  submitter_email: string;
  payout_details: string;
  receipt_filename: string;
  has_receipt: boolean;
  missing_receipt: boolean;
  duplicate_of_id: string;
  payment_reference: string;
  incurred_on: string;
  approved_by: string;
}

export interface TeamMember {
  id: string;
  user_id: string;
  email: string;
  display_name: string;
  role: Role;
  role_label: string;
  bio: string;
  show_on_event_page: boolean;
}

export interface CapabilityLink {
  id: string;
  kind: "receipt_drop" | "crew_cue";
  label: string;
  token_hint: string;
  created_by: string;
  revoked_at: string;
  created_at: string;
}

export interface SafetyCheck {
  going_live: string[];
  staying_hidden: string[];
  hidden_crew_notes: number;
  hidden_team_docs: number;
  hidden_finance_proofs: number;
  preview_snapshot: PublicSnapshot;
}

export interface PublicSnapshot {
  spec_version: string;
  generated_at: string;
  event: {
    id: string;
    slug: string;
    name: string;
    tagline?: string;
    description?: string;
    stage: string;
    starts_at?: string;
    ends_at?: string;
    venue_name?: string;
    venue_address?: string;
    city?: string;
    currency?: string;
    external_links?: { discord?: string; devpost?: string; luma?: string; website?: string };
  };
  theme: ThemeConfig;
  sections: PublishSections;
  schedule?: Array<{
    id: string;
    title: string;
    public_description?: string;
    room?: string;
    track?: string;
    speaker?: string;
    starts_at: string;
    ends_at?: string;
    duration_minutes: number;
    status?: string;
  }>;
  hosts?: Array<{ display_name: string; role_label: string; bio?: string }>;
  public_docs?: Array<{ id: string; title: string; folder: string; body_markdown: string; updated_at: string }>;
  announcements?: Array<{ id: string; title: string; body: string; published_at: string }>;
  transparent_budget?: {
    currency: string;
    total_budget_cents: number;
    total_spent_cents: number;
    buckets: Array<{ name: string; allocated_cents: number; spent_cents: number }>;
    sanitized_entries: Array<{
      category: string;
      merchant: string;
      amount_cents: number;
      currency: string;
      memo: string;
      date: string;
    }>;
  };
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: "include",
    ...init,
    headers: {
      ...(init?.body instanceof FormData ? {} : { "Content-Type": "application/json" }),
      ...(init?.headers || {}),
    },
  });
  const text = await res.text();
  let data: unknown = {};
  try {
    data = text ? JSON.parse(text) : {};
  } catch {
    data = { error: text };
  }
  if (!res.ok) {
    const errMsg = (data as { error?: string })?.error || `Request failed (${res.status})`;
    throw new Error(errMsg);
  }
  return data as T;
}

export function formatMoney(cents: number, currency = "USD"): string {
  const val = (cents / 100).toLocaleString(undefined, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  return `${currency} ${val}`;
}

export function formatTime(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}
