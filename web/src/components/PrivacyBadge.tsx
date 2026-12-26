import { Globe, Lock, ShieldCheck } from "lucide-react";

export type PrivacyLevel = "team" | "finance" | "public";

const STYLES: Record<PrivacyLevel, { label: string; cls: string; icon: typeof Lock }> = {
  team: {
    label: "Team Only",
    cls: "bg-slate-100 text-slate-700 border-slate-200",
    icon: Lock,
  },
  finance: {
    label: "Finance Only",
    cls: "bg-amber-50 text-amber-800 border-amber-200",
    icon: ShieldCheck,
  },
  public: {
    label: "On Event Page",
    cls: "bg-emerald-50 text-emerald-800 border-emerald-200",
    icon: Globe,
  },
};

export function PrivacyBadge({ level, compact = false }: { level: PrivacyLevel; compact?: boolean }) {
  const cfg = STYLES[level];
  const Icon = cfg.icon;
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-full border font-medium ${cfg.cls} ${
        compact ? "px-2 py-0.5 text-[11px]" : "px-2.5 py-0.5 text-xs"
      }`}
    >
      <Icon className={compact ? "h-3 w-3" : "h-3.5 w-3.5"} />
      {cfg.label}
    </span>
  );
}
